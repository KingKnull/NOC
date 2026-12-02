package telegraf

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/influxdata/telegraf/logger"
	_ "github.com/influxdata/telegraf/plugins/inputs/file"
	_ "github.com/influxdata/telegraf/plugins/outputs/file"
	_ "github.com/influxdata/telegraf/plugins/parsers/influx"
	_ "github.com/influxdata/telegraf/plugins/processors/override"
	_ "github.com/influxdata/telegraf/plugins/serializers/influx"
)

func fixtureConfig(t *testing.T) ([]byte, string, string) {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "fixture.influx"), filepath.Join(dir, "observed.influx")
	if err := os.WriteFile(input, []byte("aether_fixture value=42i\n"), 0600); err != nil {
		t.Fatal(err)
	}
	data := []byte(fmt.Sprintf("[agent]\n interval=\"20ms\"\n flush_interval=\"20ms\"\n round_interval=false\n [[inputs.file]]\n files=[%q]\n data_format=\"influx\"\n [[outputs.file]]\n files=[%q]\n data_format=\"influx\"\n", input, output))
	return data, output, dir
}

func TestValidationDoesNotOpenLiveWALOrOutput(t *testing.T) {
	data, output, dir := fixtureConfig(t)
	wal := filepath.Join(dir, "must-not-be-created")
	data = []byte(strings.Replace(string(data), "[agent]", "[agent]\n buffer_strategy=\"disk\"\n buffer_directory="+fmt.Sprintf("%q", wal), 1))
	if err := Validate(data); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{wal, output} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("validation touched operational path %s: %v", path, err)
		}
	}
}

func TestValidationRejectsInvalidOrIncompleteConfig(t *testing.T) {
	for name, data := range map[string]string{
		"empty": "", "secret_syntax": "password = \"private-value\n", "no_plugins": "[agent]\ninterval=\"1s\"",
		"unknown_plugin": "[[inputs.aether_nonexistent]]\n[[outputs.file]]",
		"zero_interval":  "[agent]\ninterval=\"0s\"\n[[inputs.file]]\nfiles=[\"fixture\"]\n[[outputs.file]]",
	} {
		t.Run(name, func(t *testing.T) {
			err := Validate([]byte(data))
			if err == nil {
				t.Fatal("invalid configuration passed")
			}
			if strings.Contains(err.Error(), "private-value") {
				t.Fatal("config value leaked in returned error")
			}
		})
	}
}

func TestNativeTelegrafPipelineCollectsAndStops(t *testing.T) {
	data, output, _ := fixtureConfig(t)
	if err := Validate(data); err != nil {
		t.Fatal(err)
	}
	runner, err := New(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { logger.CloseLogging() })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case err := <-done:
			t.Fatalf("runtime exited before collection: %v", err)
		case <-deadline.C:
			cancel()
			<-done
			t.Fatal("native output was not observed")
		case <-poll.C:
			raw, _ := os.ReadFile(output)
			if !strings.Contains(string(raw), "aether_fixture") || !strings.Contains(string(raw), "value=42i") {
				continue
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("native runtime did not stop")
			}
			stats := runner.Stats()
			if len(stats.Inputs) != 1 || len(stats.Outputs) != 1 || stats.Inputs[0].Metrics < 1 || stats.Outputs[0].Metrics < 1 {
				t.Fatalf("missing measured counters: %+v", stats)
			}
			return
		}
	}
}

func TestReadConfigUsesBoundedRegularFile(t *testing.T) {
	data, _, dir := fixtureConfig(t)
	path := filepath.Join(dir, "agent.conf")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadConfig(path)
	if err != nil || string(got) != string(data) {
		t.Fatalf("config read: %v", err)
	}
	if _, err := ReadConfig(dir); err == nil {
		t.Fatal("accepted directory as configuration")
	}
	if _, err := ReadConfig(""); err == nil {
		t.Fatal("accepted missing configuration path")
	}
	f, err := os.Create(filepath.Join(dir, "oversized"))
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(MaxConfigBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := ReadConfig(f.Name()); err == nil {
		t.Fatal("accepted oversized configuration")
	}
}

func TestHealthSnapshotPreservesNativeTimingWindows(t *testing.T) {
	data, _, _ := fixtureConfig(t)
	runner, err := New(data)
	if err != nil {
		t.Fatal(err)
	}
	input := runner.cfg.Inputs[0].GatherTime
	output := runner.cfg.Outputs[0].WriteTime
	initial := runner.Stats()
	if initial.Inputs[0].DurationNS != nil || initial.Outputs[0].DurationNS != nil {
		t.Fatal("health fabricated timing before any native observation")
	}
	input.Incr(10)
	output.Incr(100)
	_ = runner.Stats()
	input.Incr(30)
	output.Incr(300)
	if got := input.Get(); got != 20 {
		t.Errorf("health consumed the native gather averaging window: got %d, want 20", got)
	}
	if got := output.Get(); got != 200 {
		t.Errorf("health consumed the native write averaging window: got %d, want 200", got)
	}
	latest := runner.Stats()
	if latest.Inputs[0].DurationNS == nil || *latest.Inputs[0].DurationNS != 30 || latest.Outputs[0].DurationNS == nil || *latest.Outputs[0].DurationNS != 300 {
		t.Fatalf("health did not retain the measured last durations: %+v", latest)
	}
}

func TestAetherWALReplaysQueuedMetricAfterRuntimeRestart(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "metric.influx")
	buffer := filepath.Join(dir, "wal")
	caPath := filepath.Join(dir, "noc-ca.pem")
	const timestamp = int64(1700000000123456789)
	const token = "fixture-bearer-credential-not-production"
	const path = "/api/v1/ingest/11111111-1111-4111-8111-111111111111/telegraf"
	if err := os.WriteFile(input, []byte(fmt.Sprintf("aether_fixture value=42i %d\n", timestamp)), 0600); err != nil {
		t.Fatal(err)
	}

	var available atomic.Bool
	var accepted atomic.Int32
	var receivedMu sync.Mutex
	var received [][]int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != path || r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "fixture request did not match the NOC contract", http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 256*1024+1))
		if err != nil || len(body) > 256*1024 {
			http.Error(w, "invalid fixture body", http.StatusBadRequest)
			return
		}
		var batch struct {
			Metrics []struct {
				Timestamp int64 `json:"timestamp"`
			} `json:"metrics"`
		}
		if err := json.Unmarshal(body, &batch); err != nil {
			http.Error(w, "invalid fixture JSON", http.StatusBadRequest)
			return
		}
		times := make([]int64, 0, len(batch.Metrics))
		for _, metric := range batch.Metrics {
			times = append(times, metric.Timestamp)
		}
		receivedMu.Lock()
		received = append(received, times)
		receivedMu.Unlock()
		if !available.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		accepted.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}

	configData := []byte(fmt.Sprintf(`[agent]
 interval = "200ms"
 precision = "1ns"
 flush_interval = "20ms"
 round_interval = false
 metric_batch_size = 10
 buffer_strategy = "disk_write_through"
 buffer_directory = %q
 buffer_disk_sync = true

[[inputs.file]]
 files = [%q]
 data_format = "influx"

[[processors.override]]
 [processors.override.tags]
  noc_config_revision = "%s"

[[outputs.aether]]
 url = %q
 token = %q
 tls_ca = %q
 timeout = "1s"
 compression = "identity"
`, buffer, input, strings.Repeat("a", 64), server.URL+path, token, caPath))
	if err := Validate(configData); err != nil {
		t.Fatal(err)
	}

	start := func() (*Runtime, context.CancelFunc, <-chan error) {
		t.Helper()
		runner, err := New(configData)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- runner.Run(ctx) }()
		return runner, cancel, done
	}
	stop := func(cancel context.CancelFunc, done <-chan error) {
		t.Helper()
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Telegraf runtime did not stop")
		}
	}
	await := func(condition func() bool, message string) {
		t.Helper()
		deadline := time.NewTimer(5 * time.Second)
		defer deadline.Stop()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			if condition() {
				return
			}
			select {
			case <-deadline.C:
				t.Fatal(message)
			case <-ticker.C:
			}
		}
	}

	first, cancelFirst, doneFirst := start()
	await(func() bool {
		stats := first.Stats()
		return len(stats.Outputs) == 1 && stats.Outputs[0].QueuedMetrics > 0 && stats.Outputs[0].WireAttempts > 0
	}, "first runtime did not retain a metric after the backend refusal")
	if first.Stats().Outputs[0].LastAcknowledgedAt != nil {
		t.Fatal("503 response was reported as an acknowledgement")
	}
	if err := os.WriteFile(input, nil, 0600); err != nil {
		t.Fatal(err)
	}
	stop(cancelFirst, doneFirst)

	receivedMu.Lock()
	if len(received) == 0 || len(received[0]) == 0 || received[0][0] != timestamp {
		receivedMu.Unlock()
		t.Fatalf("outage request did not contain the expected original timestamp: %v", received)
	}
	receivedMu.Unlock()
	available.Store(true)

	second, cancelSecond, doneSecond := start()
	await(func() bool {
		stats := second.Stats()
		return len(stats.Outputs) == 1 && stats.Outputs[0].QueuedMetrics == 0 && stats.Outputs[0].LastAcknowledgedAt != nil
	}, "restarted runtime did not replay and acknowledge the WAL metric")
	stop(cancelSecond, doneSecond)

	receivedMu.Lock()
	defer receivedMu.Unlock()
	if len(received) < 2 || len(received[len(received)-1]) != 1 || received[len(received)-1][0] != timestamp || accepted.Load() == 0 {
		t.Fatalf("restart did not replay the original metric exactly as queued: requests=%v accepted=%d", received, accepted.Load())
	}
}

func TestAetherWALSurvivesAgentProcessCrash(t *testing.T) {
	if configPath := os.Getenv("AETHER_WAL_PROCESS_CONFIG"); configPath != "" {
		data, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatal("read process fixture config")
		}
		runner, err := New(data)
		if err != nil {
			t.Fatal("initialize process fixture runtime")
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- runner.Run(ctx) }()
		stopPath := os.Getenv("AETHER_WAL_PROCESS_STOP")
		if stopPath != "" {
			go func() {
				ticker := time.NewTicker(10 * time.Millisecond)
				defer ticker.Stop()
				for {
					if _, err := os.Stat(stopPath); err == nil {
						cancel()
						return
					}
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
					}
				}
			}()
		}
		if marker := os.Getenv("AETHER_WAL_PROCESS_ACK"); marker != "" {
			deadline := time.NewTimer(10 * time.Second)
			ticker := time.NewTicker(10 * time.Millisecond)
			defer deadline.Stop()
			defer ticker.Stop()
			for {
				stats := runner.Stats()
				if len(stats.Outputs) == 1 && stats.Outputs[0].QueuedMetrics == 0 && stats.Outputs[0].LastAcknowledgedAt != nil {
					if err := os.WriteFile(marker, []byte(stats.Outputs[0].LastAcknowledgedAt.UTC().Format(time.RFC3339Nano)), 0600); err != nil {
						t.Fatal("write acknowledgement marker")
					}
					break
				}
				select {
				case err := <-done:
					if err != nil {
						t.Fatal("run process fixture runtime", err)
					}
					t.Fatal("runtime stopped before the queued metric was acknowledged")
				case <-deadline.C:
					t.Fatal("runtime did not acknowledge the queued metric")
				case <-ticker.C:
				}
			}
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal("run process fixture runtime", err)
		}
		return
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "metric.influx")
	buffer := filepath.Join(dir, "wal")
	configPath := filepath.Join(dir, "aether-agent.conf")
	caPath := filepath.Join(dir, "noc-ca.pem")
	ackPath := filepath.Join(dir, "acknowledged.txt")
	stopPath := filepath.Join(dir, "stop-runtime")
	const timestamp = int64(1700000000123456789)
	const token = "fixture-bearer-credential-not-production"
	const path = "/api/v1/ingest/11111111-1111-4111-8111-111111111111/telegraf"
	if err := os.WriteFile(input, []byte(fmt.Sprintf("aether_fixture value=42i %d\n", timestamp)), 0600); err != nil {
		t.Fatal(err)
	}

	var available atomic.Bool
	var requests atomic.Int32
	var accepted atomic.Int32
	var receivedMu sync.Mutex
	var received [][]int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != path || r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "fixture request did not match the NOC contract", http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 256*1024+1))
		if err != nil || len(body) > 256*1024 {
			http.Error(w, "invalid fixture body", http.StatusBadRequest)
			return
		}
		var batch struct {
			Metrics []struct {
				Timestamp int64             `json:"timestamp"`
				Tags      map[string]string `json:"tags"`
			} `json:"metrics"`
		}
		if err := json.Unmarshal(body, &batch); err != nil {
			http.Error(w, "invalid fixture JSON", http.StatusBadRequest)
			return
		}
		times := make([]int64, 0, len(batch.Metrics))
		for _, metric := range batch.Metrics {
			if metric.Tags["noc_config_revision"] != strings.Repeat("a", 64) {
				http.Error(w, "fixture metric lost its approved revision", http.StatusBadRequest)
				return
			}
			times = append(times, metric.Timestamp)
		}
		receivedMu.Lock()
		received = append(received, times)
		receivedMu.Unlock()
		requests.Add(1)
		if !available.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		accepted.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`[agent]
 interval = "200ms"
 precision = "1ns"
 flush_interval = "20ms"
 round_interval = false
 metric_batch_size = 10
 buffer_strategy = "disk_write_through"
 buffer_directory = %q
 buffer_disk_sync = true

[[inputs.file]]
 files = [%q]
 data_format = "influx"

[[processors.override]]
 [processors.override.tags]
  noc_config_revision = "%s"

[[outputs.aether]]
 url = %q
 token = %q
 tls_ca = %q
 timeout = "1s"
 compression = "identity"
`, buffer, input, strings.Repeat("a", 64), server.URL+path, token, caPath)
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Validate([]byte(config)); err != nil {
		t.Fatal(err)
	}

	start := func() *exec.Cmd {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestAetherWALSurvivesAgentProcessCrash$")
		cmd.Env = append(os.Environ(), "AETHER_WAL_PROCESS_CONFIG="+configPath, "AETHER_WAL_PROCESS_ACK="+ackPath, "AETHER_WAL_PROCESS_STOP="+stopPath)
		if err := cmd.Start(); err != nil {
			t.Fatal("start runtime process", err)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		})
		return cmd
	}
	await := func(condition func() bool, message string) {
		t.Helper()
		deadline := time.NewTimer(8 * time.Second)
		defer deadline.Stop()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			if condition() {
				return
			}
			select {
			case <-deadline.C:
				t.Fatal(message)
			case <-ticker.C:
			}
		}
	}

	first := start()
	await(func() bool { return requests.Load() >= 1 }, "first process did not transmit telemetry during the outage")
	if err := os.WriteFile(input, nil, 0600); err != nil {
		t.Fatal(err)
	}
	await(func() bool { return requests.Load() >= 2 }, "first process did not retain and retry telemetry during the outage")
	if err := first.Process.Kill(); err != nil {
		t.Fatal("crash first runtime process", err)
	}
	if err := first.Wait(); err == nil {
		t.Fatal("forced process termination unexpectedly reported a clean exit")
	}
	available.Store(true)

	second := start()
	await(func() bool { _, err := os.Stat(ackPath); return accepted.Load() > 0 && err == nil }, "restarted process did not replay WAL telemetry and confirm acknowledgement")
	if err := os.WriteFile(stopPath, []byte("stop"), 0600); err != nil {
		t.Fatal("request graceful shutdown", err)
	}
	if err := second.Wait(); err != nil {
		t.Fatal("restarted runtime process did not stop cleanly", err)
	}

	receivedMu.Lock()
	defer receivedMu.Unlock()
	containsTimestamp := func(values []int64) bool {
		for _, value := range values {
			if value == timestamp {
				return true
			}
		}
		return false
	}
	if len(received) < 3 || !containsTimestamp(received[0]) || !containsTimestamp(received[len(received)-1]) {
		t.Fatalf("crash/restart did not preserve the same queued metric: requests=%v", received)
	}
}
