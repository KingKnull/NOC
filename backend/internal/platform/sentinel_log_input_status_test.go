package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/sentinel"
)

func TestSentinelInputStatusTLSNegotiationPersistenceAndRejectedReportsPreserveState(t *testing.T) {
	x := newEnrolledLogsFixture(t)
	at := time.Now().UTC().Add(-time.Minute)
	h := &sentinel.LogHealth{ObservedAt: at, State: "idle", Queue: sentinel.QueueStats{MaxBytes: 8 << 20, MaxEvents: 100, State: "capacity"}, InputStates: map[string]string{"auth": "input_unavailable"}, InputStatus: &sentinel.LogInputStatus{Format: 1, Inputs: map[string]logcollector.InputObservation{"auth": logcollector.CompletedInputPoll(at, logcollector.ErrCapacity)}}}
	request := sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: ID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: "2", AppliedConfigSHA256: x.options.Sentinel.ConfigSHA256, Queue: sentinel.QueueStats{MaxBytes: 8 << 20, MaxEvents: 100, State: "ready"}, Logs: h}
	read := func() Object {
		t.Helper()
		var row Object
		if err := x.f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
			var err error
			row, err = tx.sentinelGet(context.Background(), "sentinel_agents", x.options.Sentinel.AgentID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return row
	}
	first, err := x.client.Heartbeat(context.Background(), request)
	if err != nil || first.LogInputStatusFormat != 1 {
		t.Fatal(first, err)
	}
	var saved sentinel.LogHealth
	if json.Unmarshal(Marshal(read()["reported_logs"]), &saved) != nil || saved.InputStatus != nil {
		t.Fatal("first body was not strict legacy")
	}
	if _, err = x.client.Heartbeat(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	before := read()
	if json.Unmarshal(Marshal(before["reported_logs"]), &saved) != nil || saved.InputStatus == nil || saved.InputStatus.Inputs["auth"].Issues[0] != "admission_backpressure" {
		t.Fatal("detailed report not persisted", saved)
	}
	response := x.f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+x.options.Sentinel.AgentID, nil, 0, true)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "admission_backpressure") {
		t.Fatal("operator status unavailable", response.Code)
	}
	ca, err := os.ReadFile(x.local.ControlPlane.ServerCAFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		t.Fatal("fixture CA")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{x.identity.Certificate}}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	path := x.local.ControlPlane.Origin + "/api/v1/sentinel/" + CoreWorkspace + "/agents/" + x.options.Sentinel.AgentID + "/heartbeat"
	post := func(query string, body any) (int, []byte) {
		t.Helper()
		req, err := http.NewRequest("POST", path+query, bytes.NewReader(Marshal(body)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
		if err != nil || len(raw) > 65536 {
			t.Fatal("bounded response", err)
		}
		return resp.StatusCode, raw
	}
	for name, change := range map[string]func(*sentinel.HeartbeatRequest){
		"stale report": func(r *sentinel.HeartbeatRequest) {
			r.Logs.ObservedAt = at.Add(-time.Second)
			o := r.Logs.InputStatus.Inputs["auth"]
			early := at.Add(-time.Second)
			o.ObservedAt = &early
			r.Logs.InputStatus.Inputs["auth"] = o
		},
		"same clock changed issue": func(r *sentinel.HeartbeatRequest) {
			r.Logs.InputStatus.Inputs["auth"] = logcollector.CompletedInputPoll(at, logcollector.ErrInputGap)
		},
		"same clock erases completed poll": func(r *sentinel.HeartbeatRequest) {
			r.Logs.InputStatus.Inputs["auth"] = logcollector.InputObservation{State: "pending"}
		},
		"missing approved input": func(r *sentinel.HeartbeatRequest) {
			r.Logs.InputStates = map[string]string{}
			r.Logs.InputStatus.Inputs = map[string]logcollector.InputObservation{}
		},
		"foreign input": func(r *sentinel.HeartbeatRequest) {
			r.Logs.InputStates["foreign"] = "input_unavailable"
			r.Logs.InputStatus.Inputs["foreign"] = logcollector.InputObservation{State: "pending"}
		},
		"unknown issue": func(r *sentinel.HeartbeatRequest) {
			o := r.Logs.InputStatus.Inputs["auth"]
			o.Issues = []string{"/private/secret"}
			r.Logs.InputStatus.Inputs["auth"] = o
		},
		"wrong summary":       func(r *sentinel.HeartbeatRequest) { r.Logs.InputStates["auth"] = "available" },
		"wrong producer":      func(r *sentinel.HeartbeatRequest) { r.ProducerID = ID() },
		"wrong configuration": func(r *sentinel.HeartbeatRequest) { r.AppliedConfigSHA256 = strings.Repeat("f", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			var bad sentinel.HeartbeatRequest
			if json.Unmarshal(Marshal(request), &bad) != nil {
				t.Fatal("copy")
			}
			change(&bad)
			code, _ := post("?log_input_status=1", bad)
			if code < 400 {
				t.Fatal("bad report accepted", code)
			}
			if !bytes.Equal(Marshal(read()), Marshal(before)) {
				t.Fatal("denied report mutated authority/contact")
			}
		})
	}
	for _, query := range []string{"", "?log_input_status=2", "?log_input_status=1&log_input_status=1", "?unknown=1", "?log_input_status=%zz"} {
		if code, _ := post(query, request); code != 400 {
			t.Fatal("unnegotiated or malformed request", query, code)
		}
		if !bytes.Equal(Marshal(read()), Marshal(before)) {
			t.Fatal("malformed report mutated state")
		}
	}
	legacy := request
	copy := *h
	copy.InputStatus = nil
	legacy.Logs = &copy
	code, raw := post("", legacy)
	if code != 200 || bytes.Contains(raw, []byte("log_input_status_format")) {
		t.Fatal("old-client response changed", code, string(raw))
	}
	var oldResponse struct {
		AgentID         string    `json:"agent_id"`
		State           string    `json:"state"`
		ReceivedAt      time.Time `json:"received_at"`
		DesiredRevision string    `json:"desired_config_revision"`
		DesiredHash     string    `json:"desired_config_sha256"`
	}
	if sentinel.DecodeStrictJSON(raw, &oldResponse, 16<<10) != nil {
		t.Fatal("strict older response rejected")
	}
}
