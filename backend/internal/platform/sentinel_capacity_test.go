package platform

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
)

func TestSentinelCapacityAccountingAuthenticatedPersistenceAndRegressions(t *testing.T) {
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
	q, err := sentinel.OpenOutbox(sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "queue"), MaxBytes: 8 << 20, MaxEvents: 1}, issued.AgentID, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	sample := sentinelLocalSample()
	sample.ConfigSHA256 = configuration.SHA256
	if _, err = q.Enqueue(context.Background(), sample); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Enqueue(context.Background(), sample); err != sentinel.ErrQueueCapacity {
		t.Fatal(err)
	}
	request := sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: q.ProducerID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: configuration.SHA256, Queue: q.Stats()}
	if _, err = client.Heartbeat(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if err = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		agent, err := tx.sentinelGet(context.Background(), "sentinel_agents", issued.AgentID)
		if err != nil {
			return err
		}
		var stored sentinel.QueueStats
		if err := json.Unmarshal(Marshal(agent["reported_queue"]), &stored); err != nil {
			return err
		}
		if stored.CapacityAccounting == nil || stored.CapacityAccounting.RejectedSamplesLowerBound != "1" || stored.CapacityAccounting.Uncertain {
			t.Fatal("authenticated metric refusal not persisted", stored)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	baseline := *request.Queue.CapacityAccounting
	for _, change := range []func(*sentinel.CapacityAccounting){
		func(a *sentinel.CapacityAccounting) { a.RejectedSamplesLowerBound = "01" },
		func(a *sentinel.CapacityAccounting) {
			a.RejectedSamplesLowerBound = "0"
			a.RejectedValuesLowerBound = "0"
			a.LastRejectionAt = nil
		},
		func(a *sentinel.CapacityAccounting) { a.Since = a.Since.Add(time.Second) },
		func(a *sentinel.CapacityAccounting) { a.Since = time.Now().UTC().Add(time.Hour) },
	} {
		bad := request
		a := baseline
		change(&a)
		bad.Queue.CapacityAccounting = &a
		if _, err = client.Heartbeat(context.Background(), bad); err == nil {
			t.Fatal("malformed/regressing/undisclosed baseline accepted", a)
		}
	}
	bad := request
	bad.Queue.CapacityAccounting = nil
	if _, err = client.Heartbeat(context.Background(), bad); err == nil {
		t.Fatal("accounting concealed after reported refusal")
	}
	gap := baseline
	gap.Uncertain = true
	gap.UncleanRestarts = "1"
	request.Queue.CapacityAccounting = &gap
	if _, err = client.Heartbeat(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	request.Queue.CapacityAccounting = &baseline
	if _, err = client.Heartbeat(context.Background(), request); err == nil {
		t.Fatal("gap disclosure cleared")
	}
}
