package logintel

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAttackCatalogueReferencesAreCompleteAndDoNotChangeRuleHashes(t *testing.T) {
	entries := CatalogueWithAttackMappings()
	if len(entries) != 33 || len(attackRegistry.Rules) != 33 {
		t.Fatal("every catalogue definition needs an explicit mapping disposition")
	}
	mapped, unmapped := 0, 0
	for i, entry := range entries {
		m := entry.MITREAttack
		if m == nil || m.CatalogueID != entry.ID || m.Version != "20.1" || len(m.SourceCommit) != 40 || m.Note == "" {
			t.Fatalf("missing reference provenance for %s: %+v", entry.ID, m)
		}
		if m.Status == "mapped" {
			mapped++
			if len(m.Techniques) == 0 {
				t.Fatal("mapped without technique", entry.ID)
			}
		} else if m.Status == "unmapped" && len(m.Techniques) == 0 {
			unmapped++
		} else {
			t.Fatal("invalid disposition", entry.ID)
		}
		for _, technique := range m.Techniques {
			expectedURL := "https://attack.mitre.org/techniques/" + strings.ReplaceAll(technique.ID, ".", "/")
			if technique.ID == "" || technique.Name == "" || len(technique.Tactics) == 0 || technique.URL != expectedURL {
				t.Fatal("invalid canonical technique", technique)
			}
		}
		if RuleHash(entry.Rule) != RuleHash(Catalogue()[i]) {
			t.Fatal("reference metadata changed authored definition hash")
		}
		raw, err := json.Marshal(entry.Rule)
		if err != nil || strings.Contains(string(raw), "mitre_attack") {
			t.Fatal("mapping entered authored rule definition", err)
		}
	}
	if mapped != 19 || unmapped != 14 || CatalogueAttackMapping("custom-rule") != nil {
		t.Fatal("unexpected mapping coverage", mapped, unmapped)
	}
	// ATT&CK20.1 replaced the old Impair Defenses IDs. Do not ship revoked
	// T1562 references or infer an impact technique from generic fault symptoms.
	for _, entry := range entries {
		for _, technique := range entry.MITREAttack.Techniques {
			if strings.HasPrefix(technique.ID, "T1562") {
				t.Fatal("revoked legacy technique", technique.ID)
			}
		}
		if strings.HasPrefix(entry.ID, "LIN-OPS-") && entry.MITREAttack.Status != "unmapped" {
			t.Fatal("general fault attributed to an attack", entry.ID)
		}
	}
}

func TestAttackMappingSnapshotsAreIndependent(t *testing.T) {
	first := CatalogueAttackMapping("LIN-AUTH-001")
	first.Techniques[0].Name = "changed"
	first.Techniques[0].Tactics[0] = "changed"
	again := CatalogueAttackMapping("LIN-AUTH-001")
	if again.Techniques[0].Name != "Password Guessing" || again.Techniques[0].Tactics[0] != "credential-access" {
		t.Fatal("caller mutated immutable registry")
	}
	data, err := json.Marshal(Detection{ID: "retained-finding", MITREAttack: again})
	var decoded Detection
	if err != nil || json.Unmarshal(data, &decoded) != nil || decoded.MITREAttack.SourceCommit != again.SourceCommit {
		t.Fatal("detection lost reference snapshot", err)
	}
}
