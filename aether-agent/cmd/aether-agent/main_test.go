//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/influxdata/telegraf/internal/aether/state"
	"github.com/influxdata/telegraf/internal/aether/supervisor"
)

func TestVersionAndRegisteredCollectorList(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"collectors", "list"}} {
		var out, errOut bytes.Buffer
		if err := execute(context.Background(), args, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(out.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		if args[0] == "version" && (value["product"] != "Aether Atlas NOC Agent" || value["upstream_provenance"] != "unverified imported snapshot") {
			t.Fatal(value)
		}
		if args[0] == "collectors" && (len(value["inputs"].([]any)) == 0 || len(value["outputs"].([]any)) == 0) {
			t.Fatal("empty compiled registry")
		}
	}
}

func TestStatusSeparatesRetainedRunningSnapshotFromCurrentLease(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	producer, err := store.Producer()
	if err != nil {
		t.Fatal(err)
	}
	health := supervisor.Health{SchemaVersion: 1, ProducerID: producer.ProducerID, State: "running", UpdatedAt: time.Now().UTC().Add(-time.Minute), Readiness: "unknown", Enrollment: "not_enrolled"}
	if err = store.WriteHealth(health); err != nil {
		t.Fatal(err)
	}
	lease, err := store.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	for _, held := range []bool{true, false} {
		if !held {
			lease.Close()
		}
		before, _ := os.ReadDir(dir)
		var out, errOut bytes.Buffer
		if err = execute(context.Background(), []string{"status", "--state-dir", dir}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		var value struct {
			Lease  bool              `json:"runtime_lease_held"`
			Fresh  bool              `json:"snapshot_fresh"`
			Health supervisor.Health `json:"retained_health"`
		}
		if err = json.Unmarshal(out.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		if value.Lease != held || value.Fresh || value.Health.State != "running" || value.Health.Readiness != "unknown" {
			t.Fatalf("status forged current runtime/health: %+v", value)
		}
		after, _ := os.ReadDir(dir)
		if len(before) != len(after) {
			t.Fatal("status created state")
		}
	}
}

func TestValidateIsExplicitAndDoesNotEnroll(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.conf")
	data := "[[inputs.file]]\nfiles=[\"not-read-during-parse\"]\ndata_format=\"influx\"\n[[outputs.file]]\ndata_format=\"influx\"\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := execute(context.Background(), []string{"validate", "--config", path}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"operational_validation":"not_run"`) {
		t.Fatal(out.String())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatal("parse created enrollment or state")
	}
}

func TestCLIRejectsUnimplementedAndAmbiguousCommands(t *testing.T) {
	for _, args := range [][]string{{"enroll"}, {"discover"}, {"run"}, {"validate"}, {"version", "extra"}, {"collectors", "list", "extra"}, {"status", "--config", "not-supported"}} {
		var out, errOut bytes.Buffer
		if err := execute(context.Background(), args, &out, &errOut); err == nil {
			t.Fatalf("accepted invalid/unimplemented command %v", args)
		}
	}
}
