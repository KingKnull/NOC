package logcollector

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeQueuePreservesProvenanceAcrossRevisionAndRejectsIdentityReuse(t *testing.T) {
	agent, _ := NewID()
	source, _ := NewID()
	generation, _ := NewID()
	opts := Options{Directory: filepath.Join(t.TempDir(), "queue"), SourceID: source, MaxBytes: 8 << 20, MaxEvents: 20, Sentinel: &SentinelProvenance{AgentID: agent, CertificateSHA256: strings.Repeat("a", 64), ConfigRevision: "1", ConfigSHA256: strings.Repeat("b", 64)}}
	store, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	p := Position{InputID: "auth", Generation: generation, Kind: "file", Path: "/var/log/auth.log"}
	if err = store.Begin(p, false); err != nil {
		t.Fatal(err)
	}
	p.Offset = 4
	event, err := store.Enqueue(context.Background(), []byte{'x', 0xff, '\r', '\n'}, p, 0, false, "", "live_recovery")
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	changed := *opts.Sentinel
	changed.ConfigRevision = "2"
	changed.ConfigSHA256 = strings.Repeat("c", 64)
	opts.Sentinel = &changed
	store, err = Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := store.Pending(8)
	if err != nil || len(pending) != 1 || pending[0].Sentinel.ConfigRevision != "1" || pending[0].Sentinel.ConfigSHA256 != event.Sentinel.ConfigSHA256 {
		t.Fatal("replay rewrote provenance", err)
	}
	store.Close()
	for _, identity := range []*SentinelProvenance{nil, {AgentID: source, CertificateSHA256: changed.CertificateSHA256, ConfigRevision: "2", ConfigSHA256: changed.ConfigSHA256}, {AgentID: agent, CertificateSHA256: strings.Repeat("d", 64), ConfigRevision: "2", ConfigSHA256: changed.ConfigSHA256}} {
		bad := opts
		bad.Sentinel = identity
		if reopened, err := Open(bad); !errors.Is(err, ErrIntegrity) {
			if reopened != nil {
				reopened.Close()
			}
			t.Fatal("identity replacement accepted", err)
		}
	}
	store, err = Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if store.Stats().QueuedEvents != 1 {
		t.Fatal("failed replacement erased backlog")
	}
}
