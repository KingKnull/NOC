package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"noc.local/platform/internal/sentinelrecords"
)

func TestRecordClientActualTLSReceiptsRetainImmutableHeadOnUnconfirmedResponses(t *testing.T) {
	f := newTLSFixture(t)
	var mu sync.Mutex
	mode := ""
	originals := [][]byte{}
	f.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/records") {
			f.handle(w, r)
			return
		}
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.PeerCertificates) == 0 {
			http.Error(w, "verified client TLS required", 401)
			return
		}
		if r.URL.Path != "/api/v1/sentinel/"+testWorkspace+"/agents/"+testAgent+"/records" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Agent-ID") != "" {
			t.Error("record transport used wrong route/authority")
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, sentinelrecords.MaxBytes+1))
		var request sentinelrecords.Request
		if err != nil || DecodeStrictJSON(raw, &request, sentinelrecords.MaxBytes) != nil || sentinelrecords.Validate(request) != nil {
			http.Error(w, "invalid typed record", 400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		originals = append(originals, append([]byte(nil), raw...))
		receipt := sentinelrecords.Receipt{ProtocolVersion: 1, Format: request.Format, Category: request.Category, Stream: request.Stream, EventID: request.EventID, AgentID: request.AgentID, ProducerID: request.ProducerID, Sequence: request.Sequence, SHA256: sentinelrecords.Hash(raw), ReceiptID: testAsset, State: "accepted"}
		switch mode {
		case "lost":
			w.WriteHeader(503)
			return
		case "partial":
			io.WriteString(w, `{"state":"accepted"`)
			return
		case "duplicate":
			io.WriteString(w, `{"state":"accepted","state":"accepted"}`)
			return
		case "unknown":
			io.WriteString(w, `{"unknown":true}`)
			return
		case "category":
			receipt.Category = "metrics"
		case "stream":
			receipt.Stream = "metrics"
		case "producer":
			receipt.ProducerID = testAsset
		case "hash":
			receipt.SHA256 = strings.Repeat("0", 64)
		case "sequence":
			receipt.Sequence = "2"
		case "redirect":
			w.Header().Set("Location", "https://127.0.0.1:1/unapproved")
			w.WriteHeader(307)
			return
		}
		json.NewEncoder(w).Encode(receipt)
	})
	client, identity := f.enrolledClient(t)
	cfg := queueTestConfig(t)
	q, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, identity.CertificateSHA256, identity.History())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	request, err := q.Enqueue(context.Background(), recordLocalObservation())
	if err != nil {
		t.Fatal(err)
	}
	head, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"lost", "partial", "duplicate", "unknown", "category", "stream", "producer", "hash", "sequence", "redirect"} {
		t.Run(scenario, func(t *testing.T) {
			mu.Lock()
			mode = scenario
			mu.Unlock()
			if delivered, err := client.DeliverRecord(context.Background(), q); err == nil || delivered || q.Stats().Events != 1 {
				t.Fatal("unconfirmed response deleted typed original", err)
			}
			pending, err := q.Peek()
			if err != nil || pending.Request.EventID != request.EventID || pending.SHA256 != head.SHA256 || !bytes.Equal(pending.Canonical, head.Canonical) {
				t.Fatal("retry changed typed original", err)
			}
		})
	}
	mu.Lock()
	mode = ""
	mu.Unlock()
	if delivered, err := client.DeliverRecord(context.Background(), q); err != nil || !delivered || q.Stats().Events != 0 {
		t.Fatal("matching durable record receipt not applied", err)
	}
	if delivered, err := client.DeliverRecord(context.Background(), q); err != nil || delivered {
		t.Fatal("empty record queue reported delivery", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, raw := range originals {
		if !bytes.Equal(raw, head.Canonical) {
			t.Fatal("retry rewrote captured original")
		}
	}
}
