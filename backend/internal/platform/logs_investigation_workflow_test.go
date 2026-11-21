package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

// Actual HTTP handlers and encrypted journal; application DB and search are
// disposable in-memory fixtures. This is not installed-store qualification.
func TestLogManualHostIncidentEvidenceWorkflow(t *testing.T) {
	f, backend := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	base := "/api/v1/workspaces/" + CoreWorkspace
	start := time.Now().UTC().Add(-time.Minute)
	raw := "Failed password for root from 192.0.2.2 port 22 ssh2 password=fixture-secret"
	if w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "event_id": "manual-investigation", "raw_message": raw}); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	params := url.Values{"q": {`asset_id:"` + f.asset + `"`}, "from": {Stamp(start)}, "to": {Stamp(time.Now().UTC().Add(time.Minute))}, "limit": {"100"}}
	search := f.do("GET", base+"/logs/search?"+params.Encode(), nil, 0, true)
	var result logintel.SearchResult
	if search.Code != 200 || json.Unmarshal(search.Body.Bytes(), &result) != nil || len(result.Events) != 1 {
		t.Fatal(search.Code, search.Body.String())
	}
	id := result.Events[0].EventID
	if result.Events[0].AssetID != f.asset || bytes.Contains(search.Body.Bytes(), []byte("fixture-secret")) {
		t.Fatal("host search lost identity or exposed original", search.Body.String())
	}
	original := f.do("GET", base+"/logs/events/"+id+"/original", nil, 0, true)
	if original.Code != 200 {
		t.Fatal(original.Code, original.Body.String())
	}
	decoded, err := base64.StdEncoding.DecodeString(Str(decodeObject(t, original), "raw_base64"))
	if err != nil || !bytes.Equal(decoded, []byte(raw)) {
		t.Fatal("authorized original differs", err)
	}
	created := f.do("POST", base+"/incidents", Object{"summary": "Manual host log investigation", "priority": "P3", "site": Str(source, "site")}, 0, true)
	if created.Code != 201 {
		t.Fatal(created.Code, created.Body.String())
	}
	incident := decodeObject(t, created)
	linkPath := base + "/logs/investigations/" + Str(incident, "id") + "/link"
	body := Object{"event_ids": []string{id}, "reason": "Operator reviewed the host evidence"}
	if stale := f.do("POST", linkPath, body, Num(incident, "version")+1, true); stale.Code != 412 {
		t.Fatal("stale incident version accepted", stale.Code, stale.Body.String())
	}
	if linked := f.do("POST", linkPath, body, Num(incident, "version"), true); linked.Code != 200 {
		t.Fatal(linked.Code, linked.Body.String())
	}
	timeline := f.do("GET", base+"/logs/investigations/"+Str(incident, "id"), nil, 0, true)
	if timeline.Code != 200 || !bytes.Contains(timeline.Body.Bytes(), []byte(id)) || !bytes.Contains(timeline.Body.Bytes(), []byte("Log evidence linked")) {
		t.Fatal(timeline.Code, timeline.Body.String())
	}
	preserveBody := Object{"incident_id": Str(incident, "id"), "event_ids": []string{id}, "reason": "Preserve reviewed host original", "custody_reference": "fixture-case"}
	acquired := f.do("POST", base+"/logs/evidence", preserveBody, 0, true)
	if acquired.Code != 201 {
		t.Fatal(acquired.Code, acquired.Body.String())
	}
	proof := decodeObject(t, acquired)
	if err := f.s.Logs.Journal.Delete(context.Background(), CoreWorkspace, id); err != nil {
		t.Fatal(err)
	}
	download := f.do("GET", base+"/logs/evidence/"+Str(proof, "id")+"/download", nil, 0, true)
	if download.Code != 200 {
		t.Fatal(download.Code, download.Body.String())
	}
	bundle, err := logintel.ParseEvidence(download.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = logintel.VerifyEvidence(bundle, Str(proof, "manifest_sha256")); err != nil {
		t.Fatal(err)
	}
	// Permission revocation must win over every retained browser reference.
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID] = []Membership{{ID: CoreWorkspace, Name: "Core", Role: "viewer", State: "active", Sites: []string{Str(source, "site")}}}
	f.auth.mu.Unlock()
	for _, path := range []string{base + "/logs/events/" + id + "/original", base + "/logs/evidence/" + Str(proof, "id") + "/download"} {
		if w := f.do("GET", path, nil, 0, true); w.Code != 403 {
			t.Fatal("viewer accessed protected bytes", path, w.Code, w.Body.String())
		}
	}
	if w := f.do("POST", base+"/logs/evidence", preserveBody, 0, true); w.Code != 403 {
		t.Fatal("viewer acquired evidence", w.Code, w.Body.String())
	}
	backend.mu.Lock()
	backend.fail = true
	backend.mu.Unlock()
	if w := f.do("GET", base+"/logs/search?"+params.Encode(), nil, 0, true); w.Code != 503 {
		t.Fatal("search outage became a successful empty result", w.Code, w.Body.String())
	}
}
