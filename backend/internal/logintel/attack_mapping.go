package logintel

import (
	_ "embed"
	"encoding/json"
)

// Reference metadata is intentionally separate from authored rule definitions:
// catalogue taxonomy updates must not rewrite definition hashes or old evidence.
//
//go:embed attack_mappings.json
var attackMappingJSON []byte

type AttackTechnique struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Tactics []string `json:"tactics"`
}

type AttackMapping struct {
	Framework    string            `json:"framework"`
	Version      string            `json:"version"`
	SourceCommit string            `json:"source_commit"`
	CatalogueID  string            `json:"catalogue_id"`
	Status       string            `json:"status"`
	Note         string            `json:"note"`
	Techniques   []AttackTechnique `json:"techniques"`
}

type attackRegistryData struct {
	Framework    string                     `json:"framework"`
	Version      string                     `json:"version"`
	SourceCommit string                     `json:"source_commit"`
	Techniques   map[string]AttackTechnique `json:"techniques"`
	Rules        map[string]struct {
		Status       string   `json:"status"`
		TechniqueIDs []string `json:"technique_ids"`
		Note         string   `json:"note"`
	} `json:"rules"`
}

var attackRegistry = func() attackRegistryData {
	var registry attackRegistryData
	if err := json.Unmarshal(attackMappingJSON, &registry); err != nil {
		panic("invalid embedded ATT&CK reference registry: " + err.Error())
	}
	return registry
}()

// CatalogueAttackMapping returns an isolated snapshot; callers cannot mutate
// the shared reference registry through returned slices. Unknown/custom rules
// have no inferred mapping. Callers retain explicit catalogue attribution.
func CatalogueAttackMapping(id string) *AttackMapping {
	reference, ok := attackRegistry.Rules[id]
	if !ok {
		return nil
	}
	mapping := &AttackMapping{Framework: attackRegistry.Framework, Version: attackRegistry.Version,
		SourceCommit: attackRegistry.SourceCommit, CatalogueID: id, Status: reference.Status,
		Note: reference.Note, Techniques: []AttackTechnique{}}
	for _, techniqueID := range reference.TechniqueIDs {
		technique := attackRegistry.Techniques[techniqueID]
		technique.Tactics = append([]string{}, technique.Tactics...)
		mapping.Techniques = append(mapping.Techniques, technique)
	}
	return mapping
}

type MappedCatalogueRule struct {
	Rule
	MITREAttack *AttackMapping `json:"mitre_attack"`
}

func CatalogueWithAttackMappings() []MappedCatalogueRule {
	rules := Catalogue()
	result := make([]MappedCatalogueRule, 0, len(rules))
	for _, rule := range rules {
		result = append(result, MappedCatalogueRule{Rule: rule, MITREAttack: CatalogueAttackMapping(rule.ID)})
	}
	return result
}
