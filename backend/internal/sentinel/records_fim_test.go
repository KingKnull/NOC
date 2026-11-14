package sentinel

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

func TestRecordOutboxMixedCategoriesRestartRebindExactReceipt(t *testing.T) {
	ctx := context.Background()
	cfg := queueTestConfig(t)
	q := recordTestQueue(t, cfg)
	if _, err := q.Enqueue(ctx, recordLocalObservation()); err != nil {
		t.Fatal(err)
	}
	snapshot := sentinelrecords.FileIntegritySnapshot{HashAlgorithm: "sha256", PolicySHA256: strings.Repeat("a", 64), State: "complete", Files: []sentinelrecords.FIMEntry{{ID: "missing", Path: "/etc/explicit-fim-fixture", State: "missing", ParentDevice: "1", ParentInode: "2"}}}
	snapshot.SourceGeneration = sentinelrecords.FileIntegrityGeneration(snapshot)
	fim, err := q.Enqueue(ctx, sentinelrecords.Request{ConfigRevision: "1", ConfigSHA256: strings.Repeat("b", 64), ObservedAt: time.Now().UTC(), FileIntegrity: &snapshot})
	if err != nil || fim.Sequence != "2" || fim.Category != sentinelrecords.CategoryFIM {
		t.Fatal("mixed sequence differs", err)
	}
	bad := recordLocalObservation()
	bad.Category = sentinelrecords.CategoryFIM
	if _, err = q.Enqueue(ctx, bad); err == nil {
		t.Fatal("mismatched payload accepted")
	}
	old, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if old.Request.Category != sentinelrecords.CategorySoftware {
		t.Fatal("mixed FIFO bypassed software")
	}
	if err = q.Ack(recordAccepted(old)); err != nil {
		t.Fatal(err)
	}
	p, err := q.Peek()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(cfg.Directory, p.name))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("explicit-fim-fixture")) || bytes.Contains(p.Canonical, []byte(`"software"`)) {
		t.Fatal("FIM contents leaked or wrong payload serialized")
	}
	next := strings.Repeat("d", 64)
	if err = q.Rebind(next, []string{testFingerprint, next}); err != nil {
		t.Fatal(err)
	}
	q.Close()
	q, err = OpenRecordOutbox(cfg, testAgent, recordTestProducer, next, []string{testFingerprint, next})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	replay, err := q.Peek()
	if err != nil || !bytes.Equal(replay.Canonical, p.Canonical) || replay.Request.CertificateSHA256 != testFingerprint {
		t.Fatal("FIM historical original rewritten", err)
	}
	after, err := os.ReadFile(filepath.Join(cfg.Directory, p.name))
	if err != nil || !bytes.Equal(raw, after) {
		t.Fatal("FIM ciphertext rewritten", err)
	}
	receipt := recordAccepted(replay)
	wrong := receipt
	wrong.Category = sentinelrecords.CategorySoftware
	if q.Ack(wrong) == nil || q.Stats().Events != 1 {
		t.Fatal("wrong category authorized deletion")
	}
	if err = q.Ack(receipt); err != nil {
		t.Fatal(err)
	}
	q.Close()
	q, err = OpenRecordOutbox(cfg, testAgent, recordTestProducer, next, []string{testFingerprint, next})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err = q.Ack(receipt); err != nil {
		t.Fatal("FIM last receipt did not survive restart", err)
	}
	r, err := q.Enqueue(ctx, recordLocalObservation())
	if err != nil || r.Sequence != "3" || r.CertificateSHA256 != next {
		t.Fatal("mixed category next sequence/identity differs", err)
	}
}

func TestFileIntegrityRuntimeRealCaptureAndUnavailableHealth(t *testing.T) {
	for _, unavailable := range []bool{false, true} {
		t.Run(map[bool]string{false: "present", true: "unsupported"}[unavailable], func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "real-file")
			if unavailable {
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, []byte("explicit runtime fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			cfg := DefaultFileIntegrityConfig()
			cfg.Enabled = true
			cfg.Files = []FileIntegrityFile{{ID: "real-file", Path: path}}
			cfg.Interval = Duration(time.Second)
			cfg.Timeout = Duration(time.Second)
			queueConfig := queueTestConfig(t)
			queueConfig.MaxBytes, queueConfig.ReserveBytes = 8<<20, 1<<20
			q := recordTestQueue(t, queueConfig)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var got FIMHealth
			err := runFileIntegrity(ctx, cfg, 1, strings.Repeat("b", 64), q, func(h FIMHealth) { got = h; cancel() })
			if err != nil || got.Validate() != nil || got.FileCount != 1 || got.PolicySHA256 != cfg.ScopeSHA256() {
				t.Fatal("runtime health/capture invalid", err, got)
			}
			state := "captured"
			if unavailable {
				state = "unavailable"
			}
			if got.State != state {
				t.Fatal("coverage health differs", got)
			}
			p, err := q.Peek()
			if err != nil || p == nil || p.Request.Category != sentinelrecords.CategoryFIM || p.Request.FileIntegrity == nil {
				t.Fatal("runtime did not queue typed original", err)
			}
			if !unavailable && p.Request.FileIntegrity.Files[0].SHA256 != sentinelrecords.Hash([]byte("explicit runtime fixture")) {
				t.Fatal("real capture hash differs")
			}
		})
	}
}
