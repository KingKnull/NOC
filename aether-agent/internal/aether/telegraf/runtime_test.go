package telegraf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/influxdata/telegraf/logger"
	_ "github.com/influxdata/telegraf/plugins/inputs/file"
	_ "github.com/influxdata/telegraf/plugins/outputs/file"
	_ "github.com/influxdata/telegraf/plugins/parsers/influx"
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
