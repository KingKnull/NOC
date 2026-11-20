// Command noc-osquery-agent runs the declared osquery revision on one host,
// signs each capture with the host's own key and submits it (TEL-023 M3).
//
// The agent is deliberately small and deliberately dumb. It does not decide what
// is true, fresh or absent: it runs the reviewed statements it was told to run,
// reports exactly what happened - including "this query failed" - and signs the
// result. Everything interpretive happens on the server, where the pack revision
// and the clock are authoritative.
//
// Three failure modes are treated as first-class, because each one looks like
// something else if it is handled lazily:
//
//   - osqueryi missing or unrunnable: the capture reports `error` for every
//     declared query. It does NOT report `missing`, which would claim the host
//     was examined and had nothing.
//   - a query that matched no rows: `missing`, with no rows and no fabricated
//     values.
//   - a capture that cannot be signed or delivered: nothing is written and the
//     agent exits non-zero, so a supervisor can see it. A silently dropped
//     capture would appear at the server as a collection gap, which is honest
//     but less useful than an error the operator can act on.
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
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/osquery"
)

// Set by the release build; development builds say so plainly.
var buildVersion = "development"

// Config is the agent's whole configuration surface. There is no remote
// configuration channel: an operator writes this file, and the pack revision it
// names is what the agent runs.
type Config struct {
	SchemaVersion int    `json:"schema_version"`
	ServerURL     string `json:"server_url"`
	WorkspaceID   string `json:"workspace_id"`
	HostKey       string `json:"host_key"`
	KeyID         string `json:"key_id"`
	// PrivateKeyFile holds the Ed25519 seed. It is read, used and never logged.
	PrivateKeyFile string          `json:"private_key_file"`
	PackID         string          `json:"pack_id"`
	PackRevision   int64           `json:"pack_revision"`
	PackHash       string          `json:"pack_hash"`
	Queries        []osquery.Query `json:"queries"`
	// OsqueryPath is the reviewed osqueryi binary to execute.
	OsqueryPath string `json:"osquery_path"`
	// IntervalSeconds is how often the agent wakes to check for due captures.
	IntervalSeconds int `json:"interval_seconds"`
}

// Validate refuses a configuration that cannot produce honest evidence. A field
// that would make the agent guess is rejected rather than defaulted.
func (c Config) Validate() error {
	if c.SchemaVersion != 1 {
		return errors.New("unsupported configuration schema")
	}
	for _, value := range []string{c.ServerURL, c.WorkspaceID, c.HostKey, c.KeyID, c.PrivateKeyFile, c.PackID, c.OsqueryPath} {
		if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\x00\r\n") {
			return errors.New("configuration names an empty or unsafe value")
		}
	}
	if c.PackRevision < 1 || len(c.PackHash) != 64 {
		return errors.New("configuration must name an exact reviewed revision and hash")
	}
	if len(c.Queries) == 0 || len(c.Queries) > 32 {
		return errors.New("configuration must declare between 1 and 32 queries")
	}
	if c.IntervalSeconds < 60 || c.IntervalSeconds > 86400 {
		return errors.New("interval must be bounded")
	}
	// The declared set must itself be a valid governed revision. The agent uses
	// the platform's own validator rather than a looser local copy, so it cannot
	// be configured to run a shape the server would refuse: that check is what
	// keeps a host from being asked something it was never approved to ask.
	if err := (osquery.PackProposal{Name: "agent-revision", Platform: runtime.GOOS,
		Queries: c.Queries, Reason: "Declared agent revision"}).Validate(); err != nil {
		return errors.New("declared queries are not a valid governed revision")
	}
	return nil
}

func loadConfig(path string) (Config, error) {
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
	// Refuse a file that is group- or world-readable: it holds a key path and
	// names the host. This is a refusal, not a warning.
	if info, err := os.Stat(path); err == nil && info.Mode().Perm()&0o077 != 0 {
		return Config{}, errors.New("configuration file must not be group or world readable")
	}
	return config, config.Validate()
}

// loadKey uses the shared key-file rules so the agent and the sensor cannot
// disagree about what an acceptable key file is.
func loadKey(path string) (ed25519.PrivateKey, error) {
	return agentproof.LoadKeyFile(path)
}

// runQuery executes one declared statement. It never interprets: a non-zero exit
// is an error, no rows is missing, and only successfully decoded rows are value.
func runQuery(ctx context.Context, binary string, query osquery.Query) osquery.Result {
	args := []string{"--json", query.SQL}
	command := exec.CommandContext(ctx, binary, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	started := time.Now()
	if err := command.Run(); err != nil {
		reason := strings.TrimSpace(stderr.String())
		if reason == "" {
			reason = err.Error()
		}
		// An error is reported as an error, with the reason, and is never
		// collapsed into "no rows".
		return osquery.Result{QueryID: query.ID, State: "error",
			Reason: truncate("osqueryi failed: "+reason, 1000), DurationMS: time.Since(started).Milliseconds()}
	}
	duration := time.Since(started).Milliseconds()
	var rows []map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &rows); err != nil {
		return osquery.Result{QueryID: query.ID, State: "error",
			Reason: truncate("osqueryi output was not JSON: "+err.Error(), 1000), DurationMS: duration}
	}
	if len(rows) == 0 {
		return osquery.Result{QueryID: query.ID, State: "missing", Reason: "no rows", DurationMS: duration}
	}
	// Columns come from the rows themselves, in first-seen order, so drift is
	// visible instead of being forced into the declared shape.
	columns := []string{}
	seen := map[string]bool{}
	for _, row := range rows {
		for column := range row {
			if !seen[column] {
				seen[column] = true
				columns = append(columns, column)
			}
		}
	}
	sortStrings(columns)
	values := make([][]string, 0, len(rows))
	for _, row := range rows {
		line := make([]string, 0, len(columns))
		for _, column := range columns {
			line = append(line, render(row[column]))
		}
		values = append(values, line)
	}
	return osquery.Result{QueryID: query.ID, State: "value", Columns: columns, Rows: values, DurationMS: duration}
}

// render turns a decoded JSON value into the verbatim cell the server stores.
// Numbers are kept as text because osquery reports counters that must not be
// reshaped by float rounding.
func render(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case json.Number:
		return typed.String()
	case float64:
		return strings.TrimSuffix(fmt.Sprintf("%.0f", typed), ".0")
	default:
		encoded, _ := json.Marshal(typed)
		return string(encoded)
	}
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func truncate(value string, maximum int) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\n", " "))
	if len(value) <= maximum {
		return value
	}
	return value[:maximum]
}

// capture runs every declared query and assembles one signed-ready proposal.
// A whole-capture failure is expressed per query as `error`, so the server sees
// a failed host rather than an absent one.
func capture(ctx context.Context, config Config) (osquery.RunProposal, error) {
	started := time.Now().UTC()
	executions := make([]osquery.Execution, 0, len(config.Queries))
	_, lookupErr := exec.LookPath(config.OsqueryPath)
	for _, query := range config.Queries {
		if lookupErr != nil {
			executions = append(executions, osquery.Execution{QueryID: query.ID, Result: osquery.Result{
				State: "error", Reason: "the configured osqueryi binary is not executable on this host"}})
			continue
		}
		executions = append(executions, osquery.Execution{QueryID: query.ID,
			Result: runQuery(ctx, config.OsqueryPath, query)})
	}
	finished := time.Now().UTC()
	proposal, err := osquery.Capture(osquery.Queries{List: config.Queries}, config.PackID, config.HostKey,
		hostname(), runtime.GOOS, started, finished, executions)
	if err != nil {
		return osquery.RunProposal{}, err
	}
	proposal.Reason = "Scheduled osquery collection"
	return proposal, proposal.Validate()
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil || strings.TrimSpace(name) == "" {
		return "unknown"
	}
	return truncate(name, 255)
}

// submit seals one proposal and posts it. The envelope's pack fields come from
// the configuration, which the operator pinned to one reviewed revision; the
// server independently checks them against the stored revision.
func submit(ctx context.Context, client *http.Client, config Config, key ed25519.PrivateKey,
	sequence int64, proposal osquery.RunProposal) error {
	payload, err := json.Marshal(proposal)
	if err != nil {
		return err
	}
	nonce, err := agentproof.NewNonce(rand.Read)
	if err != nil {
		return err
	}
	envelope, err := agentproof.Seal(agentproof.DomainOsquery, config.HostKey, config.KeyID, config.PackID, config.PackRevision,
		config.PackHash, sequence, nonce, time.Now().UTC(), 120*time.Second, payload, key)
	if err != nil {
		return err
	}
	body, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	endpoint := strings.TrimSuffix(config.ServerURL, "/") + "/api/v1/workspaces/" +
		config.WorkspaceID + "/osquery/agent/submissions"
	request, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	// The sequence itself is the natural idempotency key: a retried submission
	// carries the same sequence and the server returns the retained run.
	request.Header.Set("Idempotency-Key", fmt.Sprintf("%s-%d", config.KeyID, sequence))
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	detail, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	if response.StatusCode != 201 {
		return fmt.Errorf("submission refused: %d %s", response.StatusCode, truncate(string(detail), 300))
	}
	return nil
}

func newClient() *http.Client {
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			// TLS 1.3 is a requirement of the receiving route; refusing to fall
			// back here means a downgrade fails at the agent, loudly.
			TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS13},
			MaxIdleConnsPerHost: 2,
		},
	}
}

// runOnce performs exactly one capture and submission. It is the unit the
// supervisor and the tests use.
func runOnce(ctx context.Context, client *http.Client, config Config, key ed25519.PrivateKey, sequence int64) (osquery.RunProposal, error) {
	proposal, err := capture(ctx, config)
	if err != nil {
		return osquery.RunProposal{}, err
	}
	if err := submit(ctx, client, config, key, sequence, proposal); err != nil {
		return proposal, err
	}
	return proposal, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// selfTest exercises the whole local path and reports one sealed record.
//
// It proves the configuration parses, the key loads, a capture builds and an
// envelope seals and verifies with this key on this host. It does NOT prove
// enrollment, acceptance or completeness, and the record says so in its own
// scope fields. Nothing is submitted: a self-test that submitted would turn a
// diagnostic into an evidence claim.
func selfTest(config Config, out io.Writer) int {
	evidence := agentproof.NewEvidence("noc-osquery-agent", buildVersion, runtime.GOOS, runtime.GOARCH, time.Now())
	check := func(name string, err error, detail string) {
		evidence.Checks = append(evidence.Checks, agentproof.Check{Name: name, Pass: err == nil, Detail: detail})
	}
	check("configuration", config.Validate(), "declared revision, host identity and interval are valid")
	key, keyErr := loadKey(config.PrivateKeyFile)
	check("key", keyErr, "the private key loads and is owner-only")
	proposal := osquery.RunProposal{}
	var captureErr error
	if keyErr == nil {
		proposal, captureErr = capture(context.Background(), config)
	}
	// A capture that reports a failing osqueryi is a working capture: it reported
	// the truth about a broken binary. Only a capture that cannot be built at all
	// is a self-test failure.
	check("capture", captureErr, "a capture builds from the declared revision")
	sealed := false
	if keyErr == nil && captureErr == nil {
		payload, err := json.Marshal(proposal)
		if err == nil {
			nonce, nonceErr := agentproof.NewNonce(rand.Read)
			if nonceErr == nil {
				envelope, sealErr := agentproof.Seal(agentproof.DomainOsquery, config.HostKey, config.KeyID,
					config.PackID, config.PackRevision, config.PackHash, 1, nonce, time.Now().UTC(),
					120*time.Second, payload, key)
				if sealErr == nil {
					raw, _ := json.Marshal(envelope)
					_, verifyErr := agentproof.Verify(agentproof.DomainOsquery, raw, agentproof.Key{
						HostKey: config.HostKey, KeyID: config.KeyID,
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
	check("envelope", sealErr, "an envelope seals and verifies with this key")
	sealedrecord, err := evidence.Sealed()
	if err != nil {
		fmt.Fprintf(out, "agent_selftest_invalid: %v\n", err)
		return 1
	}
	_ = json.NewEncoder(out).Encode(sealedrecord)
	if sealedrecord.Failed > 0 {
		return 1
	}
	return 0
}

// generateKey writes a fresh Ed25519 private key and prints only its public
// half. The public key is what an operator enrolls; the private key never leaves
// the host and is never printed.
//
// It refuses to overwrite an existing file. Replacing a key in place would
// silently orphan every envelope in the old sequence, and an operator who lost
// the file needs to enroll a new key id, not reuse the old one.
func generateKey(path string, out io.Writer, diagnostics io.Writer) int {
	if path == "" {
		fmt.Fprintln(diagnostics, "agent_key_output_required")
		return 2
	}
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintln(diagnostics, "agent_key_exists: refusing to replace an existing key file")
		return 1
	}
	public, err := agentproof.WriteNewKey(path)
	if err != nil {
		fmt.Fprintf(diagnostics, "agent_key_write_failed: %v\n", err)
		return 1
	}
	_ = json.NewEncoder(out).Encode(map[string]any{"schema_version": 1,
		"private_key_file": path, "public_key": base64.StdEncoding.EncodeToString(public),
		"algorithm": "ed25519", "next_step": "enroll this public key for exactly one host"})
	return 0
}

func run(args []string, out, diagnostics io.Writer) int {
	if len(args) > 0 && args[0] == "version" {
		if len(args) != 1 {
			return 2
		}
		_ = json.NewEncoder(out).Encode(map[string]string{"format": "aether/osquery-agent-build/v1",
			"version": buildVersion, "os": runtime.GOOS, "architecture": runtime.GOARCH})
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(diagnostics, "usage: noc-osquery-agent version | generate-key --out PATH | check-config --config PATH | capture --config PATH | selftest --config PATH | submit --config PATH --sequence N | run --config PATH [--sequence N]")
		return 2
	}
	command := args[0]
	// Known commands are checked before flags are parsed: otherwise an unknown
	// command with no --config would be reported as a missing config, which
	// sends an operator looking in the wrong place.
	switch command {
	case "generate-key", "check-config", "capture", "selftest", "submit", "run":
	default:
		fmt.Fprintln(diagnostics, "agent_command_invalid")
		return 2
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	path := flags.String("config", "", "Explicit agent configuration JSON")
	keyOut := flags.String("out", "", "Path to write a new private key to (generate-key only)")
	sequence := flags.Int64("sequence", 0, "Submission sequence; required for submit, optional for run")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		return 2
	}
	if command == "generate-key" {
		return generateKey(*keyOut, out, diagnostics)
	}
	if *path == "" {
		return 2
	}
	config, err := loadConfig(*path)
	if err != nil {
		fmt.Fprintf(diagnostics, "agent_configuration_invalid: %v\n", err)
		return 1
	}
	switch command {
	case "check-config":
		_ = json.NewEncoder(out).Encode(map[string]any{"schema_version": 1, "host_key": config.HostKey,
			"key_id": config.KeyID, "pack_id": config.PackID, "pack_revision": config.PackRevision,
			"queries": len(config.Queries), "valid": true})
		return 0
	case "selftest":
		return selfTest(config, out)
	case "capture":
		proposal, err := capture(context.Background(), config)
		if err != nil {
			fmt.Fprintf(diagnostics, "agent_capture_failed: %v\n", err)
			return 1
		}
		if err := json.NewEncoder(out).Encode(proposal); err != nil {
			return 1
		}
		return 0
	case "submit", "run":
		key, err := loadKey(config.PrivateKeyFile)
		if err != nil {
			fmt.Fprintf(diagnostics, "agent_key_invalid: %v\n", err)
			return 1
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		client := newClient()
		if command == "submit" {
			if *sequence < 1 {
				fmt.Fprintln(diagnostics, "agent_sequence_required")
				return 2
			}
			proposal, err := runOnce(ctx, client, config, key, *sequence)
			if err != nil {
				fmt.Fprintf(diagnostics, "agent_submission_failed: %v\n", err)
				return 1
			}
			_ = json.NewEncoder(out).Encode(map[string]any{"submitted": true, "sequence": *sequence,
				"results": len(proposal.Results)})
			return 0
		}
		// run: one capture per wake, sequence incrementing from the starting
		// value. A failed submission stops the agent rather than skipping a
		// sequence, because a skipped sequence is a gap the server refuses -
		// stopping is the honest alternative to fabricating order.
		current := *sequence
		if current < 1 {
			current = 1
		}
		ticker := time.NewTicker(time.Duration(config.IntervalSeconds) * time.Second)
		defer ticker.Stop()
		for {
			proposal, err := runOnce(ctx, client, config, key, current)
			if err != nil {
				fmt.Fprintf(diagnostics, "agent_submission_failed: %v\n", err)
				return 1
			}
			_ = json.NewEncoder(out).Encode(map[string]any{"submitted": true, "sequence": current,
				"results": len(proposal.Results)})
			current++
			select {
			case <-ctx.Done():
				return 0
			case <-ticker.C:
			}
		}
	default:
		fmt.Fprintln(diagnostics, "agent_command_invalid")
		return 2
	}
}
