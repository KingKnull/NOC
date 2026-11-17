package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"syscall"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/neighborcapture"
	"noc.local/platform/internal/neighbordelivery"
)

var errArguments = errors.New("neighbor_arguments_invalid")
var errCapture = errors.New("neighbor_capture_unavailable")

type captureFunc func(context.Context, neighborcapture.Options) (neighborcapture.Result, error)

const usage = "Usage: noc-neighbor-capture <capture|drain|run|status> --config /absolute/private/config.json\n" +
	"capture: retain one finite passive capture locally\n" +
	"drain: attempt queued batches over verified HTTPS\n" +
	"run: execute configured finite capture and drain cycles\n" +
	"status: inspect retained and pending metadata\n" +
	"Acknowledged original records remain retained. Credentials are read only from the protected configured file.\n"

func execute(ctx context.Context, args []string, output io.Writer, capture captureFunc) (err error) {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help") {
		_, err = io.WriteString(output, usage)
		return err
	}
	if len(args) < 1 || args[0] != "capture" && args[0] != "drain" && args[0] != "run" && args[0] != "status" {
		return errArguments
	}
	flags := flag.NewFlagSet("noc-neighbor-capture", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("config", "", "Absolute protected local JSON configuration path")
	parseErr := flags.Parse(args[1:])
	if errors.Is(parseErr, flag.ErrHelp) {
		_, err = io.WriteString(output, usage)
		return err
	}
	if parseErr != nil || flags.NArg() != 0 || *path == "" {
		return errArguments
	}
	cfg, err := neighbordelivery.LoadConfig(*path)
	if err != nil {
		return err
	}
	spool, err := neighbordelivery.OpenSpool(cfg.SpoolOptions())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, spool.Close()) }()
	encoder := json.NewEncoder(output)
	if args[0] == "status" {
		stats, e := spool.Stats()
		if e != nil {
			return e
		}
		return encoder.Encode(stats)
	}
	var sender *neighbordelivery.Sender
	if args[0] == "drain" || args[0] == "run" {
		sender, err = neighbordelivery.NewSender(cfg.Destination, cfg.Identity())
		if err != nil {
			return err
		}
		defer sender.Close()
	}
	if args[0] == "drain" {
		stats, e := sender.Deliver(ctx, spool, cfg.DrainLimit)
		if encodeErr := encoder.Encode(stats); encodeErr != nil {
			return encodeErr
		}
		return e
	}
	cycles := 1
	if args[0] == "run" {
		cycles = cfg.RunCycles
	}
	for i := 0; i < cycles; i++ {
		if ctx.Err() != nil {
			return errCapture
		}
		id, e := logcollector.NewID()
		if e != nil {
			return errCapture
		}
		opts := cfg.CaptureOptions(id)
		result, e := capture(ctx, opts)
		if e != nil {
			// Finalized diagnostics contain bounded local counters and fixed
			// accounting reasons, never original frames or external errors.
			// Pre-open failures have no finalized stats and keep empty output.
			if result.Stats.StopReason != "" {
				failed := struct {
					State             string                `json:"state"`
					Scope             string                `json:"scope"`
					Capture           neighborcapture.Stats `json:"capture"`
					APIConfirmed      bool                  `json:"api_confirmed"`
					OriginalsRetained bool                  `json:"originals_retained"`
				}{State: "failed", Scope: "failed_capture", Capture: result.Stats}
				if encodeErr := encoder.Encode(failed); encodeErr != nil {
					return errors.Join(errCapture, encodeErr)
				}
			}
			return errCapture
		}
		record, e := spool.Enqueue(opts, result)
		if e != nil {
			return e
		}
		status := struct {
			State             string                `json:"state"`
			BatchID           string                `json:"batch_id"`
			Observations      int                   `json:"observations"`
			Capture           neighborcapture.Stats `json:"capture"`
			APIConfirmed      bool                  `json:"api_confirmed"`
			OriginalsRetained bool                  `json:"originals_retained"`
		}{State: "queued", BatchID: record.BatchID, Observations: len(result.Batch.Observations), Capture: result.Stats, APIConfirmed: false, OriginalsRetained: true}
		if e = encoder.Encode(status); e != nil {
			return e
		}
		if sender != nil {
			stats, e := sender.Deliver(ctx, spool, cfg.DrainLimit)
			if encodeErr := encoder.Encode(stats); encodeErr != nil {
				return encodeErr
			}
			if e != nil {
				return e
			}
		}
	}
	return nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := execute(ctx, os.Args[1:], os.Stdout, neighborcapture.Capture); err != nil {
		// Do not emit input paths, tokens, untrusted frames or server bodies.
		code := "neighbor_operation_failed"
		for _, known := range []error{errArguments, errCapture, neighbordelivery.ErrConfig, neighbordelivery.ErrIntegrity, neighbordelivery.ErrConcurrent, neighbordelivery.ErrCapacity, neighbordelivery.ErrUnconfirmed, neighbordelivery.ErrReceipt} {
			if errors.Is(err, known) {
				code = known.Error()
				break
			}
		}
		_, _ = io.WriteString(os.Stderr, code+"\n")
		os.Exit(1)
	}
}
