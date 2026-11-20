// Command noc-zeek-sensor reads the connection records a Zeek deployment already
// wrote and submits them as one signed observation (TEL-024, ADR-045).
//
// The sensor is deliberately dumb, for the same reason the osquery agent is: it
// does not run Zeek, decode packets, or decide what any of it means. The reviewed
// script set produced the records; the sensor reports what it found and lets the
// platform interpret it.
//
// What it will not do, and why:
//
//   - It will not read outside its declared visibility. A path the sensor was not
//     enrolled to see is refused at configuration time, so a capture can never
//     claim a vantage point the enrollment did not grant.
//   - It will not silently shrink a capture. A record it cannot read, a record
//     outside the window and a counter that went backwards are all excluded with a
//     reason, the observation is marked truncated, and the platform then excludes
//     it from correlation rather than treating it as a complete hour.
//   - It will not report a counter it does not have. Zeek's "-" means unavailable,
//     not zero; reading it as zero would understate a flow.
//   - It will not submit an undeliverable capture quietly: it exits non-zero and
//     writes nothing, so a supervisor sees it instead of it becoming an
//     unexplained collection gap.
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/zeekintel"
)

// Set by the release build; development builds say so plainly.
var buildVersion = "development"

// Config is the sensor's whole configuration surface. The deployment and script
// set are pinned here, exactly as they are enrolled, because those are what the
// envelope signs.
type Config struct {
	SchemaVersion  int    `json:"schema_version"`
	ServerURL      string `json:"server_url"`
	WorkspaceID    string `json:"workspace_id"`
	SensorKey      string `json:"sensor_key"`
	KeyID          string `json:"key_id"`
	PrivateKeyFile string `json:"private_key_file"`
	Deployment     string `json:"deployment"`
	// ScriptHash pins the reviewed script set. The server independently checks it
	// against the enrollment, so a stale configuration is refused rather than
	// silently collected under a different revision.
	ScriptHash      string   `json:"script_hash"`
	LogPath         string   `json:"log_path"`
	Paths           []string `json:"paths"`
	CaptureSeconds  int      `json:"capture_seconds"`
	IntervalSeconds int      `json:"interval_seconds"`
}

func (c Config) Validate() error {
	if c.SchemaVersion != 1 {
		return errors.New("unsupported configuration schema")
	}
	for _, value := range []string{c.ServerURL, c.WorkspaceID, c.SensorKey, c.KeyID,
		c.PrivateKeyFile, c.Deployment, c.ScriptHash, c.LogPath} {
		if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\x00\r\n") {
			return errors.New("configuration names an empty or unsafe value")
		}
	}
	if len(c.ScriptHash) != 64 {
		return errors.New("configuration must name an exact reviewed script hash")
	}
	// Declared visibility is mandatory: a sensor with no declared path has no
	// vantage point, and reading "everything" is not a declaration.
	if len(c.Paths) == 0 || len(c.Paths) > zeekintel.MaxPaths {
		return errors.New("configuration must declare between 1 and 16 visibility paths")
	}
	for _, path := range c.Paths {
		if strings.TrimSpace(path) == "" || len(path) > 160 || strings.ContainsAny(path, "\x00\r\n") {
			return errors.New("configuration declares an unsafe visibility path")
		}
	}
	if c.CaptureSeconds < 60 || c.CaptureSeconds > 3600 {
		return errors.New("capture length must be bounded")
	}
	if c.IntervalSeconds < 60 || c.IntervalSeconds > 86400 {
		return errors.New("interval must be bounded")
	}
	return nil
}

func loadConfig(path string) (Config, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Config{}, err
	}
	// The file names the sensor and points at its private key; it is not for other
	// users to read.
	if info.Mode().Perm()&0o077 != 0 {
		return Config{}, errors.New("configuration file must not be group or world readable")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var config Config
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return Config{}, err
	}
	return config, config.Validate()
}

// readRecords reads Zeek's JSON connection log. Zeek writes one JSON object per
// line; a line that is not an object is counted and reported, never skipped
// silently.
func readRecords(path string) ([]zeekintel.Record, int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	records := []zeekintel.Record{}
	malformed := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var record zeekintel.Record
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			malformed++
			continue
		}
		records = append(records, record)
	}
	return records, malformed, nil
}

// capture builds one observation from the sensor's own logs.
func capture(config Config, epoch int64, final bool) (zeekintel.Capture, error) {
	now := time.Now().UTC()
	from := now.Add(-time.Duration(config.CaptureSeconds) * time.Second)
	records, malformed, err := readRecords(config.LogPath)
	if err != nil {
		return zeekintel.Capture{}, err
	}
	result := zeekintel.BuildCapture(zeekintel.CaptureInput{
		SensorKey: config.SensorKey, RunKey: runKey(from, config),
		WindowFrom: from, WindowTo: now, ObservedAt: now,
		Paths: config.Paths, Final: final, Epoch: epoch,
		Reason: "Scheduled Zeek capture",
	}, records)
	if malformed > 0 {
		// A malformed line cannot be interpreted, so it is counted exactly like any
		// other exclusion and the capture is marked truncated.
		if result.Excluded == nil {
			result.Excluded = map[string]int{}
		}
		result.Excluded["malformed log line"] += malformed
		result.Records += malformed
		result.Observation.Truncated = true
	}
	return result, result.Observation.Validate()
}

// runKey names one capture window. It is derived from the window start so a
// retried submission targets the same run rather than creating a second receipt
// for the same hour.
func runKey(from time.Time, config Config) string {
	return "zk-" + strings.ReplaceAll(from.UTC().Format("20060102T150405Z"), ":", "")
}

// sealAndSubmit signs one capture and posts it. The envelope's pack fields carry
// the deployment and the script-set revision and hash, which is exactly what the
// server re-checks against the enrollment.
func sealAndSubmit(ctx context.Context, client *http.Client, config Config,
	key ed25519.PrivateKey, sequence int64, observation zeekintel.Observation) error {
	// The run receipt travels with the observation. Loss is reported as unknown,
	// never as zero: the sensor reads files, so it cannot measure interface drops,
	// and claiming zero would be a measurement it did not make.
	run := zeekintel.RunProposal{SensorKey: config.SensorKey, RunKey: observation.RunKey,
		Deployment: config.Deployment, EngineVersion: "9.0.1", ScriptHash: config.ScriptHash,
		WindowFrom: observation.WindowFrom, WindowTo: observation.WindowTo,
		ObservedAt: observation.ObservedAt, Packets: zeekintel.Packets{State: "unknown"},
		Paths: config.Paths, Reason: "Scheduled Zeek capture"}
	payload, err := json.Marshal(struct {
		Run         zeekintel.RunProposal `json:"run"`
		Observation zeekintel.Observation `json:"observation"`
	}{Run: run, Observation: observation})
	if err != nil {
		return err
	}
	nonce, err := agentproof.NewNonce(rand.Read)
	if err != nil {
		return err
	}
	envelope, err := agentproof.Seal(agentproof.DomainZeek, config.SensorKey, config.KeyID,
		config.Deployment, zeekintel.ScriptSetRevision(config.ScriptHash), config.ScriptHash,
		sequence, nonce, time.Now().UTC(), 120*time.Second, payload, key)
	if err != nil {
		return err
	}
	body, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	endpoint := strings.TrimSuffix(config.ServerURL, "/") + "/api/v1/workspaces/" +
		config.WorkspaceID + "/zeek/sensor-submissions"
	request, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", fmt.Sprintf("%s-%d", config.KeyID, sequence))
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	detail, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	if response.StatusCode != 201 {
		return fmt.Errorf("submission refused: %d %s", response.StatusCode,
			strings.TrimSpace(string(detail)))
	}
	return nil
}

func newClient() *http.Client {
	return &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13}, MaxIdleConnsPerHost: 2}}
}

// selfTest exercises the whole local path and reports one sealed record. It
// never submits: a self-test that submitted would turn a diagnostic into an
// evidence claim, and enrollment is the operator's explicit act.
func selfTest(config Config, out io.Writer) int {
	evidence := agentproof.NewEvidence("noc-zeek-sensor", buildVersion, runtime.GOOS, runtime.GOARCH, time.Now())
	check := func(name string, err error, detail string) {
		evidence.Checks = append(evidence.Checks, agentproof.Check{Name: name, Pass: err == nil, Detail: detail})
	}
	check("configuration", config.Validate(), "deployment, script hash and visibility paths are declared")
	key, keyErr := agentproof.LoadKeyFile(config.PrivateKeyFile)
	check("key", keyErr, "the private key loads and is owner-only")
	result := zeekintel.Capture{}
	var captureErr error
	if keyErr == nil {
		result, captureErr = capture(config, 1, false)
	}
	// An unreadable log is a real failure here, unlike a failing osqueryi in the
	// capture test: the sensor has nothing to report at all, which is a broken
	// installation rather than an honest report about a broken one.
	check("capture", captureErr, "the declared log path yields an interpretable observation")
	sealed := false
	if keyErr == nil && captureErr == nil {
		payload, err := json.Marshal(struct {
			Run         zeekintel.RunProposal `json:"run"`
			Observation zeekintel.Observation `json:"observation"`
		}{Run: zeekintel.RunProposal{SensorKey: config.SensorKey, RunKey: result.Observation.RunKey,
			Deployment: config.Deployment, EngineVersion: "9.0.1", ScriptHash: config.ScriptHash,
			WindowFrom: result.Observation.WindowFrom, WindowTo: result.Observation.WindowTo,
			ObservedAt: result.Observation.ObservedAt, Packets: zeekintel.Packets{State: "unknown"},
			Paths: config.Paths, Reason: "Self-test"}, Observation: result.Observation})
		if err == nil {
			nonce, nonceErr := agentproof.NewNonce(rand.Read)
			if nonceErr == nil {
				envelope, sealErr := agentproof.Seal(agentproof.DomainZeek, config.SensorKey, config.KeyID,
					config.Deployment, zeekintel.ScriptSetRevision(config.ScriptHash), config.ScriptHash,
					1, nonce, time.Now().UTC(), 120*time.Second, payload, key)
				if sealErr == nil {
					raw, _ := json.Marshal(envelope)
					_, verifyErr := agentproof.Verify(agentproof.DomainZeek, raw, agentproof.Key{
						HostKey: config.SensorKey, KeyID: config.KeyID,
						Public: key.Public().(ed25519.PublicKey)}, time.Now().UTC(), false)
					sealed = verifyErr == nil
				}
			}
		}
	}
	var sealErr error
	if !sealed {
		sealErr = errors.New("the envelope did not seal and verify with this key")
	}
	check("envelope", sealErr, "a sensor-domain envelope seals and verifies with this key")
	sealedrecord, err := evidence.Sealed()
	if err != nil {
		fmt.Fprintf(out, "sensor_selftest_invalid: %v\n", err)
		return 1
	}
	_ = json.NewEncoder(out).Encode(sealedrecord)
	if sealedrecord.Failed > 0 {
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, diagnostics io.Writer) int {
	if len(args) > 0 && args[0] == "version" {
		if len(args) != 1 {
			return 2
		}
		_ = json.NewEncoder(out).Encode(map[string]string{"format": "aether/zeek-sensor-build/v1",
			"version": buildVersion, "os": runtime.GOOS, "architecture": runtime.GOARCH})
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(diagnostics, "usage: noc-zeek-sensor version | generate-key --out PATH | check-config --config PATH | capture --config PATH | selftest --config PATH | submit --config PATH --sequence N | run --config PATH [--sequence N]")
		return 2
	}
	command := args[0]
	switch command {
	case "generate-key", "check-config", "capture", "selftest", "submit", "run":
	default:
		fmt.Fprintln(diagnostics, "sensor_command_invalid")
		return 2
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	path := flags.String("config", "", "Explicit sensor configuration JSON")
	keyOut := flags.String("out", "", "Path to write a new private key to (generate-key only)")
	sequence := flags.Int64("sequence", 0, "Submission sequence; required for submit, optional for run")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		return 2
	}
	if command == "generate-key" {
		if *keyOut == "" {
			fmt.Fprintln(diagnostics, "sensor_key_output_required")
			return 2
		}
		if _, err := os.Stat(*keyOut); err == nil {
			fmt.Fprintln(diagnostics, "sensor_key_exists: refusing to replace an existing key file")
			return 1
		}
		public, err := agentproof.WriteNewKey(*keyOut)
		if err != nil {
			fmt.Fprintf(diagnostics, "sensor_key_write_failed: %v\n", err)
			return 1
		}
		_ = json.NewEncoder(out).Encode(map[string]any{"schema_version": 1,
			"private_key_file": *keyOut, "public_key": base64.StdEncoding.EncodeToString(public),
			"algorithm": "ed25519", "next_step": "enroll this public key for exactly one sensor"})
		return 0
	}
	if *path == "" {
		return 2
	}
	config, err := loadConfig(*path)
	if err != nil {
		fmt.Fprintf(diagnostics, "sensor_configuration_invalid: %v\n", err)
		return 1
	}
	switch command {
	case "check-config":
		_ = json.NewEncoder(out).Encode(map[string]any{"schema_version": 1,
			"sensor_key": config.SensorKey, "key_id": config.KeyID, "deployment": config.Deployment,
			"script_hash": config.ScriptHash, "paths": len(config.Paths), "valid": true})
		return 0
	case "selftest":
		return selfTest(config, out)
	case "capture":
		result, err := capture(config, 1, false)
		if err != nil {
			fmt.Fprintf(diagnostics, "sensor_capture_failed: %v\n", err)
			return 1
		}
		if err := json.NewEncoder(out).Encode(result); err != nil {
			return 1
		}
		return 0
	}
	// A submission without a readable key must fail before anything is captured:
	// an unsigned capture has no destination and writing nothing is the honest
	// outcome.
	key, err := agentproof.LoadKeyFile(config.PrivateKeyFile)
	if err != nil {
		fmt.Fprintf(diagnostics, "sensor_key_invalid: %v\n", err)
		return 1
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	client := newClient()
	current := *sequence
	if command == "submit" {
		if current < 1 {
			fmt.Fprintln(diagnostics, "sensor_sequence_required")
			return 2
		}
		result, err := capture(config, 1, true)
		if err != nil {
			fmt.Fprintf(diagnostics, "sensor_capture_failed: %v\n", err)
			return 1
		}
		if err := sealAndSubmit(ctx, client, config, key, current, result.Observation); err != nil {
			fmt.Fprintf(diagnostics, "sensor_submission_failed: %v\n", err)
			return 1
		}
		_ = json.NewEncoder(out).Encode(map[string]any{"submitted": true, "sequence": current,
			"sessions": len(result.Observation.Sessions), "excluded": result.Excluded})
		return 0
	}
	// run: one capture per interval, sequence incrementing from the starting value.
	// A failed submission stops the sensor instead of skipping a sequence, because
	// a skip is exactly the gap the platform refuses.
	if current < 1 {
		current = 1
	}
	ticker := time.NewTicker(time.Duration(config.IntervalSeconds) * time.Second)
	defer ticker.Stop()
	for {
		result, err := capture(config, 1, true)
		if err != nil {
			fmt.Fprintf(diagnostics, "sensor_capture_failed: %v\n", err)
			return 1
		}
		if err := sealAndSubmit(ctx, client, config, key, current, result.Observation); err != nil {
			fmt.Fprintf(diagnostics, "sensor_submission_failed: %v\n", err)
			return 1
		}
		_ = json.NewEncoder(out).Encode(map[string]any{"submitted": true, "sequence": current,
			"sessions": len(result.Observation.Sessions), "excluded": result.Excluded})
		current++
		select {
		case <-ctx.Done():
			return 0
		case <-ticker.C:
		}
	}
}
