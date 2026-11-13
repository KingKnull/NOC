package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"noc.local/platform/internal/evidence"
	"strings"
	"sync"
	"testing"
	"time"
)

func (f *fixture) evidenceBaseline(t *testing.T) {
	t.Helper()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		if tx.mem.EvidenceCredentials == nil {
			tx.mem.EvidenceCredentials = map[string][]Object{}
		}
		tx.mem.EvidenceCredentials[CoreWorkspace] = []Object{{"connector_id": f.connector, "active": false, "token_hash": "excluded-private-token"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func sourceResponse(t *testing.T, r *httptest.ResponseRecorder) evidence.Source {
	t.Helper()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	source, err := evidence.ParseSource(r.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return source
}
func TestEvidenceCaptureFullRetainedChainPositiveProjectionAndIndependentSignature(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	batch := f.oldRetentionInventory(t, at)
	f.retentionPolicy(t, owner, at.Add(48*time.Hour))
	run := f.retentionRun(t, batch.SnapshotID)
	restore := f.asUser(t, owner)
	run = f.retentionAct(t, "runs", run, "approve")
	f.retentionAct(t, "runs", run, "execute")
	restore()
	f.evidenceBaseline(t)
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, p := range tx.mem.Rows[CoreWorkspace]["retention_policies"] {
			p["credential_token"] = "excluded-future-private"
		}
		return nil
	})
	r := f.keyed(retentionPath("checkpoints"), Object{"reason": "Protected current recovery proof"}, 0, ID())
	source := sourceResponse(t, r)
	if len(source.Payload.Ledger) != 1 || len(source.Payload.Runs) != 1 || len(source.Payload.Policies) != 1 || len(source.Payload.History) < 4 || len(source.Payload.Members) != 2 {
		t.Fatal("partial capture", source)
	}
	for _, secret := range []string{"excluded-private-token", "excluded-future-private", "Discovered switch", "secondary@local"} {
		if strings.Contains(r.Body.String(), secret) {
			t.Fatal("structured secret in capture", secret)
		}
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	sealed, err := evidence.Seal(source, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verified, err := evidence.Verify(sealed, pub, evidence.Hash(sealed), time.Now())
	if err != nil || verified.Payload.CaptureID != source.Payload.CaptureID {
		t.Fatal(err)
	}
	down := f.do("GET", retentionPath("checkpoints")+"/"+source.Payload.CaptureID, nil, 0, true)
	read := sourceResponse(t, down)
	if read.PayloadSHA256 != source.PayloadSHA256 {
		t.Fatal("stored checkpoint changed")
	}
}
func TestEvidenceCaptureConcurrentRetryAndRevokedDownload(t *testing.T) {
	f := newFixture(t)
	f.evidenceBaseline(t)
	key := ID()
	responses := make(chan *httptest.ResponseRecorder, 6)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses <- f.keyed(retentionPath("checkpoints"), Object{"reason": "One durable source capture"}, 0, key)
		}()
	}
	wg.Wait()
	close(responses)
	id := ""
	for r := range responses {
		source := sourceResponse(t, r)
		if id != "" && id != source.Payload.CaptureID {
			t.Fatal("retried capture changed identity")
		}
		id = source.Payload.CaptureID
	}
	f.store.mu.Lock()
	n := len(f.store.mem.EvidenceCheckpoints)
	f.store.mu.Unlock()
	if n != 1 {
		t.Fatal("duplicate checkpoint", n)
	}
	r := f.keyed(retentionPath("checkpoints"), Object{"reason": "Changed request"}, 0, key)
	if r.Code != 409 {
		t.Fatal("changed-content retry", r.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	r = f.keyed(retentionPath("checkpoints"), Object{"reason": "One durable source capture"}, 0, key)
	if r.Code != 403 {
		t.Fatal("revoked cache returned source", r.Code)
	}
	r = f.do("GET", retentionPath("checkpoints")+"/"+id, nil, 0, true)
	if r.Code != 403 {
		t.Fatal("revoked download", r.Code)
	}
}
func TestEvidenceCaptureRejectsPartialHistoryAndRollsBackSourceCacheAudit(t *testing.T) {
	f := newFixture(t)
	f.evidenceBaseline(t)
	ctx := context.Background()
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		tx.mem.Rows[CoreWorkspace]["retention_entries"] = map[string]Object{ID(): {"id": ID(), "sequence": 2, "actor_id": f.user.ID, "recorded_at": Stamp(tx.now)}}
		return nil
	})
	f.store.mu.Lock()
	beforeAudit := len(f.store.mem.Audit[CoreWorkspace])
	beforeCache := len(f.store.mem.Mutations)
	f.store.mu.Unlock()
	r := f.keyed(retentionPath("checkpoints"), Object{"reason": "Incomplete source must not seal"}, 0, ID())
	if r.Code != 400 {
		t.Fatal(r.Code, r.Body.String())
	}
	f.store.mu.Lock()
	n, a, c := len(f.store.mem.EvidenceCheckpoints), len(f.store.mem.Audit[CoreWorkspace]), len(f.store.mem.Mutations)
	f.store.mu.Unlock()
	if n != 0 || a != beforeAudit || c != beforeCache {
		t.Fatal("failed source capture committed", n, a, c)
	}
}
func TestEvidenceCaptureInactiveReadAuditAndOwnerRoleBoundaries(t *testing.T) {
	f := newFixture(t)
	f.evidenceBaseline(t)
	f.transitionWorkspace(t, "suspended", 1)
	source := sourceResponse(t, f.keyed(retentionPath("checkpoints"), Object{"reason": "Inactive retained baseline"}, 0, ID()))
	owner := f.retentionAdmin(t)
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Role = "auditor"
	f.auth.mu.Unlock()
	restore := f.asUser(t, owner)
	down := f.do("GET", retentionPath("checkpoints")+"/"+source.Payload.CaptureID, nil, 0, true)
	if down.Code != 200 {
		t.Fatal("auditor cannot inspect retained checkpoint", down.Code)
	}
	r := f.keyed(retentionPath("checkpoints"), Object{"reason": "Auditor cannot assert current source"}, 0, ID())
	restore()
	if r.Code != 403 {
		t.Fatal("auditor created checkpoint", r.Code)
	}
	raw, _ := json.Marshal(source)
	if _, err := evidence.ParseSource(raw); err != nil {
		t.Fatal(err)
	}
}
