package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/platform"
	"os"
	"time"
)

func main() {
	queue := flag.String("queue", "", "Existing private stopped collector queue; never changed")
	source := flag.String("source", "", "Expected original source UUID")
	maximum := flag.Int("max-events", 100000, "Hard snapshot event limit")
	emit := flag.Bool("emit-originals", false, "Emit sensitive original records as JSONL to a private receiving pipe")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var visit func(logcollector.Event) error
	if *emit {
		encoder := json.NewEncoder(os.Stdout)
		visit = func(e logcollector.Event) error {
			observed, err := time.Parse(time.RFC3339Nano, e.ObservedAt)
			if err != nil {
				return err
			}
			metadata := platform.LogCollectorMetadata{Sentinel: e.Sentinel, InputID: e.InputID, InputGeneration: e.Generation,
				ObservedTimestamp: observed.UTC().Format(time.RFC3339Nano), Incomplete: e.Incomplete, IncompleteReason: e.Reason,
				CollectionMode: e.Mode, StartOffset: e.StartOffset, EndOffset: e.EndOffset, JournalCursor: e.Checkpoint.Cursor, JournalBootID: e.Checkpoint.BootID}
			canonical, err := json.Marshal(metadata)
			if err != nil {
				return err
			}
			return encoder.Encode(map[string]any{"event": e, "original_metadata_sha256": logcollector.Hash(canonical)})
		}
	}
	result, err := logcollector.SnapshotRetained(ctx, *queue, *source, *maximum, visit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Retained snapshot failed; queue preserved:", err)
		os.Exit(1)
	}
	if *emit {
		if err = json.NewEncoder(os.Stdout).Encode(map[string]any{"snapshot": result}); err != nil {
			os.Exit(1)
		}
	} else {
		_ = json.NewEncoder(os.Stdout).Encode(result)
	}
}
