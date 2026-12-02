package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Compare the actual producer's advertised sources against both published
// acceptance/data declarations. This catches a registry/schema disagreement,
// rather than maintaining another hard-coded list of supported sources.
func TestDashboardPublishedSourcesCoverCurrentCapabilities(t *testing.T) {
	path := filepath.Join("..", "..", "..", "api", "openapi.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err = json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	at := func(keys ...string) any {
		var value any = document
		for _, key := range keys {
			object, ok := value.(map[string]any)
			if !ok {
				t.Fatalf("schema path is not an object at %q", key)
			}
			value, ok = object[key]
			if !ok {
				t.Fatalf("schema path is missing %q", key)
			}
		}
		return value
	}
	paths := [][]string{
		{"components", "schemas", "DashboardWidget", "properties", "source", "enum"},
		{"paths", "/api/v1/workspaces/{ws}/dashboards/{id}/data", "get", "responses", "200", "content", "application/json", "schema", "properties", "widgets", "items", "properties", "source", "enum"},
	}
	sources := map[string]bool{}
	for _, capability := range dashboardCapabilities()["capabilities"].([]Object) {
		for _, source := range capability["sources"].([]string) {
			sources[source] = true
		}
	}
	for _, path := range paths {
		values, ok := at(path...).([]any)
		if !ok {
			t.Fatalf("source declaration is not an enum: %v", path)
		}
		published := map[string]bool{}
		for _, value := range values {
			source, ok := value.(string)
			if !ok || published[source] || !sources[source] {
				t.Fatalf("invalid, duplicate or unsupported published source %v", value)
			}
			published[source] = true
		}
		for source := range sources {
			if !published[source] {
				t.Fatalf("actual registry source %q is missing from %v", source, path)
			}
		}
	}
}
