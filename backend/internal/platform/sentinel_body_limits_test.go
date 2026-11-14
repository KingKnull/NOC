package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
)

func TestSentinelEnrolledLogBatchAboveDefaultBodyLimit(t *testing.T) {
	x := newEnrolledLogsFixture(t)
	line := append(bytes.Repeat([]byte("fixture-only-large-log "), 2500), '\n')
	// Four real file records produce a valid native JSON batch above256KiB;
	// individual originals stay below64KiB and the batch below1MiB.
	if err := os.WriteFile(x.path, bytes.Repeat(line, 4), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := logcollector.Open(x.options)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	reader, err := logcollector.NewFileReader(store, x.local.Logs.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if count, err := reader.Poll(context.Background(), time.Now(), 8); err != nil || count != 4 {
		t.Fatalf("fixture file capture=%d error=%v", count, err)
	}
	events, err := store.Pending(8)
	if err != nil || len(events) != 4 {
		t.Fatal("fixture queue", len(events), err)
	}
	wire := []LogInput{}
	for _, event := range events {
		wire = append(wire, logInputFromEvent(event))
	}
	size := len(Marshal(Object{"source_id": x.options.SourceID, "events": wire}))
	if size <= 262144 || size >= 1<<20 {
		t.Fatalf("fixture envelope=%d", size)
	}
	ids, err := x.client.SendLogs(context.Background(), events)
	if err != nil || len(ids) != len(events) {
		t.Fatalf("valid large native batch unconfirmed: accepted=%d error=%v", len(ids), err)
	}
	for _, event := range events {
		id := logcollector.ReceiptID(CoreWorkspace, x.options.SourceID, event.EventID)
		original, err := x.f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id)
		raw, decodeErr := base64.StdEncoding.DecodeString(original.RawBase64)
		if err != nil || decodeErr != nil || !bytes.Equal(raw, line) {
			t.Fatal("large original differed", err, decodeErr)
		}
	}
}
