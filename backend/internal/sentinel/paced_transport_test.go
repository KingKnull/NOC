package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

// This is a real TLS socket with explicit test receipts, not an installed store.
func TestPacedTransportSlowSampleRestartAndControlProgress(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	var received []byte
	f := newTLSFixtureWithHandler(t, func(f *tlsFixture) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/sentinel/"+testWorkspace+"/agents/"+testAgent+"/samples" {
				f.handle(w, r)
				return
			}
			if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
				http.Error(w, "test mTLS required", 401)
				return
			}
			once.Do(func() { close(started) })
			raw, err := io.ReadAll(io.LimitReader(r.Body, MaxSampleBytes+1))
			var request SampleRequest
			if err != nil || DecodeStrictJSON(raw, &request, MaxSampleBytes) != nil || ValidateSampleRequest(request) != nil {
				http.Error(w, "test incomplete sample", 400)
				return
			}
			f.mu.Lock()
			received = append([]byte(nil), raw...)
			f.mu.Unlock()
			json.NewEncoder(w).Encode(SampleReceipt{State: "accepted", EventID: request.EventID,
				SHA256: PayloadSHA256(raw), ReceiptID: testSource, ReceivedAt: time.Now().UTC()})
		})
	})
	_, identity := f.enrolledClient(t)
	cfg := f.config
	cfg.MaxBytesPerSecond, cfg.RequestTimeout = 1024, Duration(time.Second)
	client, err := NewClient(cfg, identity)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	queueConfig := queueTestConfig(t)
	queue, err := OpenOutbox(queueConfig, testAgent, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	sample := validLocalSample()
	sample.Measurements = nil
	for n := 0; n < 16; n++ {
		sample.Measurements = append(sample.Measurements, Measurement{Name: fmt.Sprintf("system.test.counter_%02d", n),
			Kind: "counter", Unit: "bytes", Value: "18446744073709551615", Source: "memory", CounterState: "boot_unknown"})
	}
	if err = queue.Publish(context.Background(), sample); err != nil {
		t.Fatal(err)
	}
	before, err := queue.Next()
	if err != nil || before == nil {
		t.Fatal("missing original", err)
	}
	if err = queue.Close(); err != nil {
		t.Fatal(err)
	}
	queue, err = OpenOutbox(queueConfig, testAgent, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer queue.Close()
	pending, err := queue.Next()
	if err != nil || pending == nil || !bytes.Equal(before.Canonical, pending.Canonical) || pending.SHA256 != before.SHA256 || len(pending.Canonical) < 2500 {
		t.Fatal("restart changed bounded original", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	type result struct {
		receipt SampleReceipt
		err     error
	}
	done := make(chan result, 1)
	begin := time.Now()
	go func() { receipt, err := client.Send(ctx, pending); done <- result{receipt, err} }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("upload did not enter real mTLS handler")
	}
	heartbeat, err := client.Heartbeat(ctx, HeartbeatRequest{ProtocolVersion: ProtocolVersion,
		ProducerID: queue.ProducerID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1",
		AppliedConfigSHA256: f.managedHash, Queue: queue.Stats()})
	if err != nil || heartbeat.State != "active" {
		t.Fatalf("heartbeat blocked by paced telemetry: %+v %v", heartbeat, err)
	}
	if _, _, err = client.Configuration(ctx); err != nil {
		t.Fatal("configuration blocked by paced telemetry", err)
	}
	if queue.Stats().Events != 1 {
		t.Fatal("control progress removed unacknowledged original")
	}
	select {
	case result := <-done:
		if result.err != nil {
			t.Fatal("valid low-bandwidth original cannot drain", result.err)
		}
		if err = queue.Acknowledge(pending, result.receipt); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("paced sample exceeded bounded wall time")
	}
	f.mu.Lock()
	exact := bytes.Equal(received, before.Canonical)
	f.mu.Unlock()
	if !exact || queue.Stats().Events != 0 || time.Since(begin) < 2*time.Second {
		t.Fatal("exact receipt, queue removal or rate bound not preserved")
	}
	t.Logf("explicit mTLS fixture receipt: bytes=%d elapsed=%s rate=1024 network_budget=1s, restarted original/hash and control progress preserved", len(before.Canonical), time.Since(begin))
}

func TestPacedTransportStalledResponsesRetainOriginal(t *testing.T) {
	for _, mode := range []string{"headers", "body", "early_body"} {
		t.Run(mode, func(t *testing.T) {
			f := newTLSFixtureWithHandler(t, func(f *tlsFixture) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/api/v1/sentinel/"+testWorkspace+"/agents/"+testAgent+"/samples" {
						f.handle(w, r)
						return
					}
					if mode != "early_body" {
						io.Copy(io.Discard, r.Body)
					}
					if mode != "headers" {
						w.Header().Set("Content-Type", "application/json")
						io.WriteString(w, `{"state":`)
						w.(http.Flusher).Flush()
					}
					select {
					case <-r.Context().Done():
					case <-time.After(3 * time.Second):
					}
				})
			})
			_, identity := f.enrolledClient(t)
			cfg := f.config
			cfg.RequestTimeout = Duration(time.Second)
			if mode == "early_body" {
				cfg.MaxBytesPerSecond = 1024
			}
			client, err := NewClient(cfg, identity)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			queue, err := OpenOutbox(queueTestConfig(t), testAgent, identity.CertificateSHA256)
			if err != nil {
				t.Fatal(err)
			}
			defer queue.Close()
			if err = queue.Publish(context.Background(), validLocalSample()); err != nil {
				t.Fatal(err)
			}
			pending, err := queue.Next()
			if err != nil {
				t.Fatal(err)
			}
			begin := time.Now()
			if _, err = client.Send(context.Background(), pending); err == nil || time.Since(begin) > 2200*time.Millisecond {
				t.Fatal("stalled network response escaped network budget", err, time.Since(begin))
			}
			retained, err := queue.Next()
			if err != nil || retained == nil || !bytes.Equal(pending.Canonical, retained.Canonical) || queue.Stats().Events != 1 {
				t.Fatal("stalled response lost original", err)
			}
		})
	}
}

func TestPacedTransportContentionCancellationAndRetry(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var requests int
	f := newTLSFixtureWithHandler(t, func(f *tlsFixture) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/sentinel/"+testWorkspace+"/agents/"+testAgent+"/samples" {
				f.handle(w, r)
				return
			}
			raw, err := io.ReadAll(r.Body)
			var request SampleRequest
			if err != nil || DecodeStrictJSON(raw, &request, MaxSampleBytes) != nil {
				http.Error(w, "test sample", 400)
				return
			}
			f.mu.Lock()
			requests++
			f.mu.Unlock()
			once.Do(func() { close(entered) })
			select {
			case <-release:
				json.NewEncoder(w).Encode(SampleReceipt{State: "accepted", EventID: request.EventID,
					SHA256: PayloadSHA256(raw), ReceiptID: testSource, ReceivedAt: time.Now().UTC()})
			case <-r.Context().Done():
			}
		})
	})
	client, identity := f.enrolledClient(t)
	queue, err := OpenOutbox(queueTestConfig(t), testAgent, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer queue.Close()
	if err = queue.Publish(context.Background(), validLocalSample()); err != nil {
		t.Fatal(err)
	}
	pending, err := queue.Next()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := client.Send(ctx, pending); done <- err }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first request did not start")
	}
	short, stopShort := context.WithTimeout(context.Background(), 100*time.Millisecond)
	_, err = client.Send(short, pending)
	stopShort()
	if err == nil {
		t.Fatal("second telemetry request bypassed occupied slot")
	}
	if _, _, err = client.Configuration(context.Background()); err != nil {
		t.Fatal("occupied telemetry slot blocked control", err)
	}
	f.mu.Lock()
	count := requests
	f.mu.Unlock()
	if count != 1 {
		t.Fatal("concurrent telemetry bypassed request bound", count)
	}
	cancel()
	if err = <-done; err == nil {
		t.Fatal("cancelled request was acknowledged")
	}
	retained, err := queue.Next()
	if err != nil || retained == nil || !bytes.Equal(retained.Canonical, pending.Canonical) {
		t.Fatal("cancelled or busy request changed original", err)
	}
	close(release)
	receipt, err := client.Send(context.Background(), retained)
	if err != nil || queue.Acknowledge(retained, receipt) != nil || queue.Stats().Events != 0 {
		t.Fatal("slot was not released for exact retry", err)
	}
}

func TestPacedTransportStalledSocketWriteIsBounded(t *testing.T) {
	release := make(chan struct{})
	f := newTLSFixtureWithHandler(t, func(f *tlsFixture) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/test-unread-upload" {
				f.handle(w, r)
				return
			}
			// Do not drain this synthetic transport body into server memory.
			select {
			case <-release:
			case <-time.After(4 * time.Second):
			}
		})
	})
	client, _ := f.enrolledClient(t)
	client.config.RequestTimeout = Duration(time.Second)
	client.transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, address)
		if err == nil {
			err = conn.(*net.TCPConn).SetWriteBuffer(1024)
			if err != nil {
				conn.Close()
			}
		}
		return conn, err
	}
	client.transport.CloseIdleConnections()
	begin := time.Now()
	var response SampleReceipt
	err := client.telemetryRequest(context.Background(), "/test-unread-upload", bytes.Repeat([]byte{'x'}, MaxSampleBytes), &response, 16<<10)
	close(release)
	if err == nil || time.Since(begin) > 2*time.Second {
		t.Fatal("blocked TLS socket write exceeded finite network/wall bounds", err, time.Since(begin))
	}
}
