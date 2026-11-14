package dbschema

import (
	"sort"
	"strconv"
	"strings"
	"testing"

	"noc.local/platform/db"
)

func TestCurrentMigrationSetRejectsGapsDuplicatesAndUnknownVersions(t *testing.T) {
	complete := make([]int, Current)
	for index := range complete {
		complete[index] = index + 1
	}
	if err := ValidateCurrentVersions(complete); err != nil {
		t.Fatal(err)
	}
	changed := func(index, value int) []int {
		versions := append([]int{}, complete...)
		versions[index] = value
		sort.Ints(versions)
		return versions
	}
	for name, versions := range map[string][]int{
		"empty":                             nil,
		"missing latest":                    complete[:Current-1],
		"future":                            append(append([]int{}, complete...), Current+1),
		"zero hides missing migration":      changed(0, 0),
		"negative hides missing migration":  changed(0, -1),
		"duplicate hides missing migration": changed(1, 1),
		"unsupported replaces latest":       changed(Current-1, Current+1),
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateCurrentVersions(versions); err == nil {
				t.Fatal("unsupported/incomplete migration set accepted")
			}
		})
	}
	// Both historical aggregate checks pass even though migration 1 is absent.
	misleading := changed(0, 0)
	if len(misleading) != Current || misleading[len(misleading)-1] != Current {
		t.Fatal("fixture no longer demonstrates misleading count/maximum")
	}
	if err := ValidateCurrentVersions(misleading); err == nil {
		t.Fatal("matching count/maximum concealed a missing migration")
	}
}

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
