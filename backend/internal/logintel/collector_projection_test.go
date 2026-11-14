package logintel

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCollectorProjectionProtectsExactOriginalProvenance(t *testing.T) {
	event := backendFixture("42345678-1234-1234-1234-123456789abc")
	event.IngestionMetadata["collector_metadata"] = `{"journal_cursor":"protected-cursor","start_offset":9007199254740993}`
	event.IngestionMetadata["collector_metadata_sha256"] = strings.Repeat("b", 64)
	event.IngestionMetadata["collection_mode"] = "backfill"
	envelope, err := searchEnvelope(event)
	if err != nil {
		t.Fatal(err)
	}
	projection := envelope["_aether_event"].(string)
	if strings.Contains(projection, "protected-cursor") || strings.Contains(projection, "9007199254740993") || !strings.Contains(projection, "collector_metadata_sha256") || !strings.Contains(projection, "backfill") {
		t.Fatal("projection leaked or lost collector provenance", projection)
	}
	if _, exists := event.IngestionMetadata["collector_metadata"]; !exists {
		t.Fatal("indexing mutated the original")
	}
	var restored Event
	if json.Unmarshal([]byte(projection), &restored) != nil || restored.RawBase64 != "" || restored.RawMessage != "" {
		t.Fatal("invalid searchable projection")
	}
}
