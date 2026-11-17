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
