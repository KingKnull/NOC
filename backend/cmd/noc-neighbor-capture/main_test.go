package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/neighborcapture"
	"noc.local/platform/internal/neighbordelivery"
	"noc.local/platform/internal/topology"
)

func cliConfig(t *testing.T, origin string) (neighbordelivery.Config, string) {
	t.Helper()
	dir, err := os.MkdirTemp("/var/tmp", "noc-neighbor-cli-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	profile := topology.Definition{SchemaVersion: 1, ConnectorID: "30000000-0000-4000-8000-000000000001", ObserverAssetID: "40000000-0000-4000-8000-000000000001", Site: "Lab", LocalChassis: []topology.Identity{{Kind: "local", Value: "configured-observer"}}, Protocols: []string{"lldp"}, FreshnessSeconds: 300, MaxObservationAgeSeconds: 86400}
	raw, _ := json.Marshal(topology.Object(profile))
	c := neighbordelivery.Config{SchemaVersion: 1, WorkspaceID: "10000000-0000-4000-8000-000000000001", ProfileID: "20000000-0000-4000-8000-000000000001", ProfileVersion: 2, Profile: profile, ProfileHash: evidence.Hash(raw), Binding: neighborcapture.Binding{InterfaceName: "fixture0", LocalChassis: profile.LocalChassis[0], LocalPort: topology.Identity{Kind: "interface_name", Value: "configured-port"}}, CaptureSeconds: 1, MaxFrames: 100, MaxBytes: 64 << 10, MaxFrameBytes: 9216, RunCycles: 2, DrainLimit: 10, SpoolDirectory: filepath.Join(dir, "spool"), SpoolMaxRecords: 20, SpoolMaxBytes: 8 << 20, Destination: neighbordelivery.Destination{Origin: origin, CredentialFile: filepath.Join(dir, "credential"), TimeoutSeconds: 2}}
	return c, filepath.Join(dir, "config.json")
}

// This injected finite empty capture tests command orchestration only. Production
// main always supplies the native passive Capture, never a configurable fixture.
func emptyCapture(_ context.Context, o neighborcapture.Options) (neighborcapture.Result, error) {
	end := time.Now().UTC()
	r := neighborcapture.Result{StartedAt: end.Add(-time.Millisecond), EndedAt: end, Batch: topology.Batch{SchemaVersion: 1, BatchID: o.BatchID, ProfileHash: o.ProfileHash, ObservedAt: end, Complete: false, Observations: []topology.Observation{}}, Frames: []neighborcapture.FrameEvidence{}, Stats: neighborcapture.Stats{SocketAccounting: neighborcapture.SocketAccountingUnknown, SocketAccountReason: "reader_unavailable", StopReason: "duration"}}
	return r, r.Validate(o)
}

func TestHelpAndInvalidArgumentsRequireNoConfigOrNetwork(t *testing.T) {
	never := func(context.Context, neighborcapture.Options) (neighborcapture.Result, error) {
		t.Fatal("argument handling invoked capture")
		return neighborcapture.Result{}, nil
	}
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {"capture", "--help"}, {"drain", "-h"}} {
		var out bytes.Buffer
		if err := execute(context.Background(), args, &out, never); err != nil || !strings.Contains(out.String(), "Usage:") || strings.Contains(out.String(), "secret") {
			t.Fatal("safe help unavailable", args, err)
		}
	}
	for _, args := range [][]string{nil, {"unknown"}, {"capture"}, {"capture", "--token", "secret-token"}, {"run", "--config", "a", "unexpected-secret"}} {
		var out bytes.Buffer
		if err := execute(context.Background(), args, &out, never); !errors.Is(err, errArguments) || strings.Contains(out.String(), "secret") {
			t.Fatal("invalid arguments leaked or executed", args, err)
		}
	}
}

func TestCaptureQueueDrainAndFiniteRunUseActualHTTPS(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wire, _ := io.ReadAll(r.Body)
		var batch topology.Batch
		_ = json.Unmarshal(wire, &batch)
		requests.Add(1)
		if batch.Complete || r.Header.Get("Authorization") != "Bearer fixture-only-protected-credential-123456" {
			t.Error("incorrect real delivery binding")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(202)
		_ = json.NewEncoder(w).Encode(neighbordelivery.Receipt{BatchID: batch.BatchID, ReceivedAt: time.Now().UTC(), AcceptedCount: len(batch.Observations), ProfileHash: batch.ProfileHash, PayloadHash: evidence.Hash(wire)})
	}))
	defer server.Close()
	c, path := cliConfig(t, server.URL)
	c.Destination.CAFile = filepath.Join(filepath.Dir(path), "ca.pem")
	if err := os.WriteFile(c.Destination.CAFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.Destination.CredentialFile, []byte("fixture-only-protected-credential-123456\n"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(c)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := execute(context.Background(), []string{"capture", "--config", path}, &output, emptyCapture); err != nil || requests.Load() != 0 || !strings.Contains(output.String(), `"api_confirmed":false`) {
		t.Fatal("capture falsely claimed network acceptance", err, output.String())
	}
	output.Reset()
	if err := execute(context.Background(), []string{"drain", "--config", path}, &output, emptyCapture); err != nil || requests.Load() != 1 || !strings.Contains(output.String(), `"confirmed":1`) {
		t.Fatal("drain failed actual protected HTTPS", err, output.String())
	}
	var captures int
	fn := func(ctx context.Context, o neighborcapture.Options) (neighborcapture.Result, error) {
		captures++
		return emptyCapture(ctx, o)
	}
	output.Reset()
	if err := execute(context.Background(), []string{"run", "--config", path}, &output, fn); err != nil || captures != 2 || requests.Load() != 3 {
		t.Fatal("finite run did not obey configured bound", captures, requests.Load(), err)
	}
	output.Reset()
	if err := execute(context.Background(), []string{"status", "--config", path}, &output, fn); err != nil || requests.Load() != 3 || !strings.Contains(output.String(), `"acknowledged":3`) || !strings.Contains(output.String(), `"pending":0`) {
		t.Fatal("status lost retained originals or contacted server", err, output.String())
	}
	if strings.Contains(output.String(), "credential-123456") {
		t.Fatal("credential entered console output")
	}
}

func TestCaptureErrorIsRedactedAndReleasesSpool(t *testing.T) {
	c, path := cliConfig(t, "https://atlas.example")
	raw, _ := json.Marshal(c)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := execute(context.Background(), []string{"capture", "--config", path}, &out, func(context.Context, neighborcapture.Options) (neighborcapture.Result, error) {
		return neighborcapture.Result{}, errors.New("untrusted secret-token packet content")
	})
	if !errors.Is(err, errCapture) || strings.Contains(err.Error(), "secret") || out.Len() != 0 {
		t.Fatal("capture failure exposed untrusted details", err)
	}
	spool, err := neighbordelivery.OpenSpool(c.SpoolOptions())
	if err != nil {
		t.Fatal("failed capture leaked spool lock", err)
	}
	defer spool.Close()
	stats, err := spool.Stats()
	if err != nil || stats.Records != 0 {
		t.Fatal("failed capture published false batch", err)
	}
}

func diagnosticKernel(result neighborcapture.Result, state string) *neighborcapture.KernelStats {
	received, dropped := uint64(17), uint64(3)
	k := &neighborcapture.KernelStats{SchemaVersion: 1, State: state, CounterBits: 32, WindowStartedAt: result.StartedAt, WindowEndedAt: result.EndedAt, ReceiveBufferBytes: 262144}
	switch state {
	case "measured":
		k.Received, k.Dropped = &received, &dropped
	case "unsupported":
		k.Reason = "packet_statistics_unsupported"
	case "unavailable":
		k.Reason = "packet_statistics_read_failed"
	}
	return k
}

func TestStatusSummarizesRetainedLegacyAndKernelWithoutNetwork(t *testing.T) {
	c, path := cliConfig(t, "https://atlas.example")
	raw, _ := json.Marshal(c)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"legacy", "measured", "unsupported"} {
		var output bytes.Buffer
		capture := func(ctx context.Context, o neighborcapture.Options) (neighborcapture.Result, error) {
			result, err := emptyCapture(ctx, o)
			if err != nil {
				return result, err
			}
			if state != "legacy" {
				result.Stats.Kernel = diagnosticKernel(result, state)
			}
			return result, result.Validate(o)
		}
		if err := execute(context.Background(), []string{"capture", "--config", path}, &output, capture); err != nil || !strings.Contains(output.String(), `"api_confirmed":false`) {
			t.Fatal("finite capture failed or falsely claimed receipt", state, err)
		}
		if state != "legacy" && !strings.Contains(output.String(), `"state":"`+state+`"`) {
			t.Fatal("capture output lost measured/unknown kernel state", output.String())
		}
	}
	never := func(context.Context, neighborcapture.Options) (neighborcapture.Result, error) {
		t.Fatal("status attempted capture")
		return neighborcapture.Result{}, nil
	}
	var output bytes.Buffer
	if err := execute(context.Background(), []string{"status", "--config", path}, &output, never); err != nil {
		t.Fatal("private status required absent credentials/network", err)
	}
	var stats neighbordelivery.Stats
	if err := json.Unmarshal(output.Bytes(), &stats); err != nil || stats.Records != 3 || stats.Pending != 3 || stats.KernelAccounting.MeasuredRecords != 1 || stats.KernelAccounting.UnsupportedRecords != 1 || stats.KernelAccounting.LegacyUnknownRecords != 1 || stats.KernelAccounting.UnavailableRecords != 0 || stats.KernelAccounting.MeasuredSocketReceived != 17 || stats.KernelAccounting.MeasuredSocketDropped != 3 {
		t.Fatal("CLI status fabricated or omitted retained accounting", stats, err)
	}
	if stats.KernelAccounting.Scope != "retained_local_captures" || stats.KernelAccounting.CounterSemantics != "observed_uint32_modulo_socket_samples_may_wrap" {
		t.Fatal("CLI status omitted sample scope and modulo uncertainty", stats)
	}
}

func TestFailedCaptureRevealsKernelDiagnosticsWithoutEnqueueOrFalseSuccess(t *testing.T) {
	for _, scenario := range []struct{ name, state, stop, command string }{
		{"canceled-measured", "measured", "context", "capture"},
		{"read-failure-unsupported", "unsupported", "error", "run"},
		{"accounting-failure-unavailable", "unavailable", "accounting_error", "run"},
		{"legacy-failed-unknown", "legacy", "error", "capture"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			c, path := cliConfig(t, "https://atlas.example")
			raw, _ := json.Marshal(c)
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			var captureAttempts int
			capture := func(ctx context.Context, o neighborcapture.Options) (neighborcapture.Result, error) {
				captureAttempts++
				result, err := emptyCapture(ctx, o)
				if err != nil {
					return result, err
				}
				if scenario.state != "legacy" {
					result.Stats.Kernel = diagnosticKernel(result, scenario.state)
				}
				result.Stats.StopReason = scenario.stop
				result.Frames = []neighborcapture.FrameEvidence{{RawFrame: []byte("untrusted-secret-frame")}}
				return result, errors.New("untrusted-secret-error-and-token")
			}
			if err := execute(context.Background(), []string{scenario.command, "--config", path}, &output, capture); !errors.Is(err, errCapture) || strings.Contains(err.Error(), "secret") || captureAttempts != 1 {
				t.Fatal("failed capture reported success or leaked error", err)
			}
			var failed struct {
				State             string                `json:"state"`
				Scope             string                `json:"scope"`
				Capture           neighborcapture.Stats `json:"capture"`
				APIConfirmed      bool                  `json:"api_confirmed"`
				OriginalsRetained bool                  `json:"originals_retained"`
			}
			if err := json.Unmarshal(output.Bytes(), &failed); err != nil || failed.State != "failed" || failed.Scope != "failed_capture" || failed.APIConfirmed || failed.OriginalsRetained || failed.Capture.StopReason != scenario.stop || strings.Contains(output.String(), "secret") || strings.Contains(output.String(), "raw_frame") || strings.Contains(output.String(), "workspace_id") {
				t.Fatal("failed diagnostic leaked data or claimed retention/receipt", output.String(), err)
			}
			if scenario.state == "legacy" {
				if failed.Capture.Kernel != nil {
					t.Fatal("legacy failed accounting was fabricated")
				}
			} else if failed.Capture.Kernel == nil || failed.Capture.Kernel.State != scenario.state {
				t.Fatal("failed capture lost explicit accounting state", failed.Capture)
			}
			spool, err := neighbordelivery.OpenSpool(c.SpoolOptions())
			if err != nil {
				t.Fatal("failed capture leaked spool lock", err)
			}
			defer spool.Close()
			stats, err := spool.Stats()
			if err != nil || stats.Records != 0 || stats.Pending != 0 || stats.KernelAccounting.MeasuredRecords != 0 || stats.KernelAccounting.UnavailableRecords != 0 {
				t.Fatal("failed capture contributed retained accounting", stats, err)
			}
		})
	}
}
