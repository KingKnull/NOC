package platform

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
)

func TestSentinelReplayOutOfOrderTLSKeepsNewestSourceAndExactReceipts(t *testing.T) {
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	host := sentinelTLSHost(t, f.s, trust)
	_, token := sentinelEnrollmentFixture(t, f)
	cfg := sentinelEndpointConfig(t, host, trust)
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	issued, err := sentinel.Enroll(context.Background(), cfg, tokenFile, "native-lab-host")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := sentinel.LoadIdentity(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.Close()
	client, err := sentinel.NewClient(cfg, identity)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	configuration, _, err := client.Configuration(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	q, err := sentinel.OpenOutbox(sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "outbox"), MaxBytes: 8 << 20, MaxEvents: 10}, issued.AgentID, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	base := time.Now().UTC().Add(-time.Second).Truncate(time.Second)
	var pending [3]*sentinel.PendingSample
	var receipts [3]sentinel.SampleReceipt
	for i, fraction := range []time.Duration{0, 100 * time.Millisecond, 900 * time.Millisecond} {
		sample := sentinelLocalSample()
		sample.ObservedAt, sample.ConfigSHA256 = base.Add(fraction), configuration.SHA256
		r, err := q.Enqueue(context.Background(), sample)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := sentinel.CanonicalSampleBytes(r)
		if err != nil {
			t.Fatal(err)
		}
		pending[i] = &sentinel.PendingSample{Request: r, Canonical: raw, SHA256: sentinel.PayloadSHA256(raw)}
	}
	for _, i := range []int{2, 0, 1} {
		receipts[i], err = client.Send(context.Background(), pending[i])
		if err != nil {
			t.Fatal(err)
		}
		if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
			agent, err := tx.sentinelGet(context.Background(), "sentinel_agents", issued.AgentID)
			if err != nil {
				return err
			}
			if Str(agent, "last_sample_id") != pending[2].Request.EventID || Str(agent, "last_sample_at") != Stamp(pending[2].Request.Sample.ObservedAt) || Str(agent, "last_observed_at") != Stamp(pending[2].Request.Sample.ObservedAt) {
				t.Fatal("historical receipt regressed the newest source pair", agent)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		original, err := trust.runtime.Journal.Get(context.Background(), CoreWorkspace, issued.AgentID, pending[i].Request.EventID, pending[i].SHA256)
		if err != nil || !bytes.Equal(original, pending[i].Canonical) {
			t.Fatal("out-of-order acceptance changed the protected original", err)
		}
	}
	if duplicate, err := client.Send(context.Background(), pending[0]); err != nil || duplicate != receipts[0] {
		t.Fatal("historical duplicate changed its receipt", err)
	}
	if _, err = client.Heartbeat(context.Background(), sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: q.ProducerID(), ObservedAt: base, AppliedConfigRevision: "1", AppliedConfigSHA256: configuration.SHA256, Queue: q.Stats()}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		agent, err := tx.sentinelGet(context.Background(), "sentinel_agents", issued.AgentID)
		if err == nil && (Str(agent, "last_observed_at") != Stamp(pending[2].Request.Sample.ObservedAt) || Str(agent, "last_sample_id") != pending[2].Request.EventID) {
			t.Fatal("older heartbeat changed newest reported source clock")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Local deletion still uses each actual matching receipt, in public FIFO
	// inspection order, independently of the order accepted by the server.
	for i := range pending {
		head, err := q.Next()
		if err != nil || head.Request.EventID != pending[i].Request.EventID {
			t.Fatal("queue inspection order changed", err)
		}
		if err = q.Acknowledge(head, receipts[i]); err != nil {
			t.Fatal(err)
		}
	}
	if q.Stats().Events != 0 {
		t.Fatal("confirmed originals did not drain")
	}
}

func TestSentinelNewestSourceUsesNanosecondsAcrossSecondRollover(t *testing.T) {
	base := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	agent := Object{}
	for _, observed := range []time.Time{base.Add(999999999 * time.Nanosecond), base.Add(time.Second), base, base.Add(time.Nanosecond)} {
		sentinelAdvanceSample(agent, sentinel.SampleRequest{EventID: Stamp(observed), Sample: sentinel.Sample{Collection: sentinel.Collection{ObservedAt: observed}}})
	}
	if Str(agent, "last_sample_at") != Stamp(base.Add(time.Second)) || Str(agent, "last_sample_id") != Stamp(base.Add(time.Second)) || Str(agent, "last_observed_at") != Stamp(base.Add(time.Second)) {
		t.Fatal("source timestamp string order replaced chronology", agent)
	}
}
