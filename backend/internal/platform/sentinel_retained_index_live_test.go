package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSentinelRetainedLogIndexCompletion(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_RETAINED_INDEX") != "disposable-lab" {
		t.Skip("explicit disposable PostgreSQL17/native/VictoriaLogs health lab required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	sourceDir := os.Getenv("NOC_TEST_SENTINEL_RETAINED_DATA")
	if !filepath.IsAbs(sourceDir) || filepath.Clean(sourceDir) != sourceDir {
		t.Fatal("explicit retained owned data directory required")
	}
	store, err := Open(ctx, Config{DatabaseURL: os.Getenv("NOC_TEST_RUNTIME_URL")})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Pool.Close()
	vlBinary := os.Getenv("NOC_TEST_VICTORIALOGS_BINARY")
	if !filepath.IsAbs(vlBinary) {
		t.Fatal("actual VictoriaLogs executable required")
	}
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_LOGS_URL", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(sourceDir, "originals"), Key: bytes.Repeat([]byte{5}, 32), MaxBytes: 128 << 20, MaxEvents: 30000})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	vlOrigin := "http://" + listener.Addr().String()
	listener.Close()
	password := strings.Repeat("disposable-log-secret-", 2)
	passwordPath := filepath.Join(dir, "vl.password")
	os.WriteFile(passwordPath, []byte(password), 0600)
	vlLog, err := os.OpenFile(filepath.Join(dir, "vl.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	vl := exec.CommandContext(ctx, vlBinary, "-httpListenAddr="+strings.TrimPrefix(vlOrigin, "http://"), "-storageDataPath="+filepath.Join(sourceDir, "vl-data"), "-retentionPeriod=1d", "-httpAuth.username=noc", "-httpAuth.password=file://"+passwordPath, "-memory.allowedBytes=67108864")
	vl.Stdout, vl.Stderr = vlLog, vlLog
	if err = vl.Start(); err != nil {
		t.Fatal(err)
	}
	vlDone := make(chan error, 1)
	go func() { vlDone <- vl.Wait(); vlLog.Close() }()
	defer func() {
		vl.Process.Signal(syscall.SIGTERM)
		select {
		case <-vlDone:
		case <-time.After(5 * time.Second):
			vl.Process.Kill()
			<-vlDone
		}
	}()
	backend, err := logintel.NewVictoriaLogs(vlOrigin, password, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Client.CloseIdleConnections()
	deadline := time.Now().Add(10 * time.Second)
	for !backend.Health(ctx).Available {
		if time.Now().After(deadline) {
			t.Fatal("actual VictoriaLogs readiness failed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	server.Logs = &LogRuntime{Journal: journal, Backend: backend}

	var reference map[string]string
	raw, err := os.ReadFile(filepath.Join(sourceDir, "expected-originals-base64.json"))
	if err != nil || json.Unmarshal(raw, &reference) != nil || len(reference) != 15640 {
		t.Fatal("complete retained byte-safe reference required", err)
	}
	receipts := []Object{}
	cursor := ""
	for {
		var page []Object
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var e error
			page, e = tx.logPage(ctx, "receipt", "", cursor, Membership{}, 1000)
			return e
		}); err != nil {
			t.Fatal(err)
		}
		receipts = append(receipts, page...)
		if len(page) < 1000 {
			break
		}
		cursor = Str(page[len(page)-1], "id")
	}
	if len(receipts) != 15640 {
		t.Fatal("restored receipt census", len(receipts))
	}
	seen := map[string]bool{}
	counts := map[string]int{}
	var site, sourceID string
	for _, r := range receipts {
		id := Str(r, "id")
		original, err := journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, id)
		if err != nil {
			t.Fatal(err)
		}
		input, ok := reference[original.RawBase64]
		if !ok || seen[original.RawBase64] {
			t.Fatal("restored original missing/foreign/changed/duplicated", id)
		}
		decoded, err := base64.StdEncoding.DecodeString(original.RawBase64)
		if err != nil || logcollector.Hash(decoded) != original.RawSHA256 {
			t.Fatal("original hash", id)
		}
		var meta LogCollectorMetadata
		if json.Unmarshal([]byte(fmt.Sprint(original.IngestionMetadata["collector_metadata"])), &meta) != nil || meta.InputID != input || meta.Sentinel == nil || meta.Sentinel.Validate() != nil {
			t.Fatal("original provenance", id)
		}
		if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			source, e := tx.logGet(ctx, "source", Str(r, "source_id"))
			if e != nil {
				return e
			}
			site = Str(source, "site")
			sourceID = Str(source, "id")
			return tx.sentinelLogOriginalAuthority(ctx, source, original)
		}); err != nil {
			t.Fatal("restored current native authority", err)
		}
		seen[original.RawBase64] = true
		counts[input]++
	}
	if len(counts) != 23 {
		t.Fatal("complete input scope", counts)
	}
	for _, n := range counts {
		if n != 680 {
			t.Fatal("input census", counts)
		}
	}
	t.Log("all15640 restored originals/receipts/current authority match byte-safe reference")
	start := time.Now()
	for offset := 0; offset < len(receipts); offset += logReceiptBatchSize {
		if err := server.indexLogReceipts(ctx, CoreWorkspace, receipts[offset:min(offset+logReceiptBatchSize, len(receipts))]); err != nil {
			t.Fatal("retained actual index completion", err)
		}
		if offset%1000 == 0 {
			t.Logf("checked/reconciled %d/%d receipt index states", offset, len(receipts))
		}
	}
	for i, r := range receipts {
		id := Str(r, "id")
		got, err := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{site}}, id)
		if err != nil || got.EventID != id || got.RawBase64 != "" {
			t.Fatal("actual index visibility/protection", id, err)
		}
		if i%3000 == 0 {
			t.Logf("verified %d/%d actual index identities", i, len(receipts))
		}
	}
	id := Str(receipts[0], "id")
	if _, err := backend.Get(ctx, logintel.Scope{WorkspaceID: LabWorkspace}, id); err == nil {
		t.Fatal("foreign workspace index access")
	}
	if _, err := backend.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace, Sites: []string{"foreign"}}, id); err == nil {
		t.Fatal("foreign site index access")
	}
	var super, bypass, owner bool
	if err := store.Pool.QueryRow(ctx, "SELECT rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user").Scan(&super, &bypass); err != nil || super || bypass {
		t.Fatal("restored runtime role isolation", err)
	}
	if err := store.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_class WHERE relname='sentinel_agents' AND relowner=(SELECT oid FROM pg_roles WHERE rolname=current_user))").Scan(&owner); err != nil || owner {
		t.Fatal("restored runtime schema ownership", err)
	}
	t.Log("SENTINEL_RETAINED_INDEX_EVIDENCE " + string(Marshal(Object{"originals": len(seen), "receipts": len(receipts), "input_counts": counts, "source_id": sourceID, "actual_index_identities": len(receipts), "index_seconds": time.Since(start).Seconds(), "runtime_nonowner": true, "reference_sha256": fileSHA256ForSentinel(t, filepath.Join(sourceDir, "expected-originals-base64.json")), "scope": "restored actual owned SQL dataset/retained originals/restarted actual VL/current authority; separate from FAILED native full-case003; not fresh native or production qualification"})))
}
