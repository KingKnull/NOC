package dbschema

import (
	"strconv"
	"strings"
	"testing"

	"noc.local/platform/db"
)

func TestDeclaredCheckpointBridgesRejectDowngradeAndUnknownVersions(t *testing.T) {
	for source := 0; source <= Current+2; source++ {
		for target := 0; target <= Current+2; target++ {
			want := source >= 18 && source <= Current && target >= source && target <= Current
			if CheckpointCompatible(source, target) != want {
				t.Fatalf("checkpoint bridge %d -> %d: expected %v", source, target, want)
			}
		}
	}
}

func TestCurrentSchemaMatchesCompleteEmbeddedMigrationSet(t *testing.T) {
	entries, err := db.Migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	versions := map[int]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, err := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0])
		if err != nil || versions[version] || version < 1 || version > Current {
			t.Fatalf("migration %s is outside the supported schema contract", entry.Name())
		}
		versions[version] = true
	}
	for version := 1; version <= Current; version++ {
		if !versions[version] {
			t.Fatalf("missing migration %d", version)
		}
	}
}
