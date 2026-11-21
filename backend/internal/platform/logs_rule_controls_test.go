package platform

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

func TestLogRuleWorkerFreezesCatalogueAttackReference(t *testing.T) {
	f, _ := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	now := time.Now().UTC().Truncate(time.Minute)
	f.store.Clock = func() time.Time { return now }
	rule := logReliabilityRule(t, f, source)
	logReliabilityChange(t, f, "rule", Str(rule, "id"), func(row Object) { row["catalogue_id"] = "LIN-AUTH-001" })
	rule = logReliabilityRecord(t, f, "rule", Str(rule, "id"))
	response := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "event_id": "attack-mapping-fixture", "event": Object{
		"timestamp": Stamp(now.Add(-time.Minute)), "hostname": "server01", "message": "Failed password for analyst from 192.0.2.9 port 22 ssh2"}})
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	var detections []Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		detections, err = tx.logPage(context.Background(), "detection", "", "", Membership{ID: CoreWorkspace}, 100)
		return err
	}); err != nil || len(detections) != 1 {
		t.Fatal("expected one retained finding", len(detections), err)
	}
	var finding logintel.Detection
	if json.Unmarshal(Marshal(detections[0]["detection"]), &finding) != nil || finding.MITREAttack == nil ||
		finding.MITREAttack.CatalogueID != "LIN-AUTH-001" || finding.MITREAttack.Techniques[0].ID != "T1110.001" || finding.MITREAttack.SourceCommit == "" {
		t.Fatalf("finding lost mapping provenance: %+v", finding)
	}
}

func TestLogRuleEnableDisableAndReenablePreserveIndependentReview(t *testing.T) {
	f, _ := newLogsFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/logs"
	entry := logintel.CatalogueWithAttackMappings()[0]
	response := f.do("POST", base+"/rules", Object{"definition": entry.Rule, "catalogue_id": entry.ID, "site": ""}, 0, true)
	if response.Code != 201 {
		t.Fatal(response.Code, response.Body.String())
	}
	rule := decodeObject(t, response)
	path := base + "/rules/" + Str(rule, "id")
	reviewer, cookie := logsReviewer(t, f)
	reason := Object{"reason": "reviewed synthetic component configuration"}
	// A different reviewer cannot activate an untested draft.
	if response = logDoAs(f, reviewer, cookie, "POST", path+"/enable", reason, Num(rule, "version")); response.Code != 400 {
		t.Fatal("untested activation", response.Code, response.Body.String())
	}
	now := time.Now().UTC()
	response = f.do("POST", path+"/test", Object{"from": Stamp(now.Add(-5 * time.Minute)), "to": Stamp(now)}, Num(rule, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	rule = decodeObject(t, f.do("GET", path, nil, 0, true))
	if response = f.do("POST", path+"/enable", reason, Num(rule, "version"), true); response.Code != 403 {
		t.Fatal("self approval", response.Code, response.Body.String())
	}
	response = logDoAs(f, reviewer, cookie, "POST", path+"/enable", reason, Num(rule, "version"))
	if response.Code != 200 {
		t.Fatal("independent activation", response.Code, response.Body.String())
	}
	rule = decodeObject(t, response)
	response = f.do("POST", path+"/disable", reason, Num(rule, "version"), true)
	if response.Code != 200 {
		t.Fatal("disable", response.Code, response.Body.String())
	}
	rule = decodeObject(t, response)
	response = logDoAs(f, reviewer, cookie, "POST", path+"/enable", reason, Num(rule, "version"))
	if response.Code != 200 || Str(decodeObject(t, response), "state") != "enabled" {
		t.Fatal("reenable", response.Code, response.Body.String())
	}
	// Mapping data is a reference annotation, not a new authored configuration field.
	response = f.do("POST", base+"/rules", Object{"definition": entry, "site": ""}, 0, true)
	if response.Code != 400 {
		t.Fatal("accepted read-only annotation as authored definition", response.Code)
	}
	response = f.do("GET", base+"/catalogue", nil, 0, true)
	var catalogue struct {
		Items []logintel.MappedCatalogueRule `json:"items"`
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &catalogue) != nil || len(catalogue.Items) != 33 || catalogue.Items[0].MITREAttack == nil {
		t.Fatal("catalogue omitted reference mapping", response.Code)
	}
}
