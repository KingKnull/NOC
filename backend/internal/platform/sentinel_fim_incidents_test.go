package platform

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fimIncidentInput(id string) Object {
	return Object{"expected_version": 1, "basis_snapshot_id": id, "summary": "Investigate explicit fixture changes", "priority": "P3", "reason": "Operator decision; fixture metadata only"}
}
func fimIncidentReady(t *testing.T) (*fimEndpointFixture, string, string) {
	t.Helper()
	x := fimEndpoint(t)
	at := time.Now().UTC()
	first, _, _ := x.send(t, fimTestSnapshot(x.policy, fimTestFiles()), at)
	x.review(t, first.EventID, "Independent fixture baseline", 1, 200)
	files := fimTestFiles()
	files[0].SHA256 = strings.Repeat("d", 64)
	second, _, _ := x.send(t, fimTestSnapshot(x.policy, files), at.Add(time.Second))
	return x, first.EventID, second.EventID
}
func (x *fimEndpointFixture) incident(t *testing.T, snapshot string, body Object, key string, status int) Object {
	t.Helper()
	r := x.f.keyed(x.base()+"/file-integrity/"+snapshot+"/incidents", body, 0, key)
	if r.Code != status {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func TestSentinelFIMIncidentAtomicOriginalReferenceAndExactRetry(t *testing.T) {
	x, basis, snapshot := fimIncidentReady(t)
	ctx := context.Background()
	body := fimIncidentInput(basis)
	key := ID()
	result := x.incident(t, snapshot, body, key, 200)
	ref := result["reference"].(map[string]any)
	incident := result["incident"].(map[string]any)
	id := Str(Object(incident), "id")
	if Str(Object(ref), "snapshot_id") != snapshot || Str(Object(ref), "basis_snapshot_id") != basis || Num(Object(ref), "changed_path_count") != 1 || Str(Object(incident), "state") != "open" || Str(Object(incident), "owner_id") != x.f.user.ID {
		t.Fatal("incident source/ownership differs", result)
	}
	for _, forbidden := range []string{"/etc/aether", "atlas-config", "\"files\"", "\"before\"", "\"after\""} {
		if strings.Contains(string(Marshal(result)), forbidden) {
			t.Fatal("source path/content copied into incident", forbidden)
		}
	}
	var before Object
	var audits, changes int
	if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		before, _ = tx.Get(ctx, "incidents", id)
		audits, changes = len(tx.mem.Audit[CoreWorkspace]), len(tx.mem.Changes[CoreWorkspace])
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	x.review(t, snapshot, "Later independent baseline review", 1, 200)
	retry := x.incident(t, snapshot, body, key, 200)
	if retry["replayed"] != true || Str(Object(retry["incident"].(map[string]any)), "id") != id {
		t.Fatal("lost reply created another incident", retry)
	}
	if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		now, _ := tx.Get(ctx, "incidents", id)
		if string(Marshal(before)) != string(Marshal(now)) {
			t.Fatal("retry rewrote current incident")
		}
		if len(tx.mem.Audit[CoreWorkspace]) != audits+2 || len(tx.mem.Changes[CoreWorkspace]) != changes+2 {
			t.Fatal("retry appended audit/change")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	changed := Clone(body)
	changed["reason"] = "Changed request must conflict"
	x.incident(t, snapshot, changed, key, 409)
	x.incident(t, snapshot, body, ID(), 200) // Same comparison deduplicates even a fresh browser key.
	x.f.do("POST", x.base()+"/revoke", Object{"reason": "Fixture scope revoked"}, 0, true)
	x.incident(t, snapshot, body, key, 401)
}
func TestSentinelFIMIncidentRejectsMissingStaleIncompleteAndUnauthorizedBasis(t *testing.T) {
	x, basis, snapshot := fimIncidentReady(t)
	for name, mutate := range map[string]func(Object){"no basis": func(o Object) { o["basis_snapshot_id"] = "" }, "own basis": func(o Object) { o["basis_snapshot_id"] = snapshot }, "unknown basis": func(o Object) { o["basis_snapshot_id"] = ID() }, "wrong version": func(o Object) { o["expected_version"] = 5 }, "empty reason": func(o Object) { o["reason"] = " " }, "bad priority": func(o Object) { o["priority"] = "Critical" }, "content input": func(o Object) { o["file_contents"] = "forbidden" }} {
		t.Run(name, func(t *testing.T) {
			body := fimIncidentInput(basis)
			mutate(body)
			expected := 400
			if name == "unknown basis" {
				expected = 404
			}
			if name == "wrong version" {
				expected = 412
			}
			x.incident(t, snapshot, body, ID(), expected)
		})
	}
	x.incident(t, snapshot, fimIncidentInput(basis), "", 400)
	for _, priority := range []string{"", "P1 P2", "P2 P3 P4", " P3", "P4 "} {
		body := fimIncidentInput(basis)
		body["priority"] = priority
		x.incident(t, snapshot, body, ID(), 400)
	}
	// No source mutation is inferred from an incomplete snapshot.
	files := fimTestFiles()
	files[0].State, files[0].Reason = "unreadable", "permission_denied"
	files[0].Device, files[0].Inode, files[0].Size, files[0].UID, files[0].GID, files[0].LinkCount, files[0].Mode, files[0].ModifiedAt, files[0].ChangedAt, files[0].SHA256 = "", "", "", "", "", "", "", "", "", ""
	partial := fimTestSnapshot(x.policy, files)
	partial.State, partial.Reason, partial.SourceGeneration = "partial", "sources_partial", ""
	p, _, _ := x.send(t, partial, time.Now().UTC().Add(2*time.Second))
	x.incident(t, p.EventID, fimIncidentInput(basis), ID(), 400)
	x.incident(t, basis, fimIncidentInput(basis), ID(), 400)
	body := fimIncidentInput(basis)
	r := x.f.do("POST", x.base()+"/file-integrity/"+snapshot+"/incidents", body, 0, false)
	if r.Code != 401 {
		t.Fatal("anonymous mutation allowed", r.Code)
	}
	request := httptest.NewRequest("POST", x.base()+"/file-integrity/"+snapshot+"/incidents", bytes.NewReader(Marshal(body)))
	request.Header.Set("Origin", "http://noc.test")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(x.f.cookie)
	r = httptest.NewRecorder()
	x.f.s.ServeHTTP(r, request)
	if r.Code != 403 {
		t.Fatal("CSRF omitted", r.Code)
	}
	x.f.auth.mu.Lock()
	old := x.f.auth.Memberships[x.f.user.ID][0]
	changed := old
	changed.Role = "operator"
	x.f.auth.Memberships[x.f.user.ID][0] = changed
	x.f.auth.mu.Unlock()

	x.incident(t, snapshot, body, ID(), 403)
}

func TestSentinelFIMIncidentRetryRechecksCurrentAuthorityAndBothOriginals(t *testing.T) {
	for _, test := range []struct {
		name, table, field string
		basis              bool
		value              any
		status             int
	}{
		{"observation original mismatch", "sentinel_fim_snapshots", "file_count", false, 99, 401},
		{"baseline original mismatch", "sentinel_fim_snapshots", "file_count", true, 99, 401},
		{"observation substituted configuration actor", "sentinel_fim_snapshots", "configuration_approved_by", false, "reviewer", 401},
		{"baseline substituted configuration actor", "sentinel_fim_snapshots", "configuration_proposed_by", true, "reviewer", 401},
		{"observation source detached", "sentinel_fim_snapshots", "source_id", false, ID(), 404},
		{"baseline source detached", "sentinel_fim_snapshots", "source_id", true, ID(), 400},
		{"asset site moved", "assets", "site", false, "Other fixture site", 401},
		{"source disabled", "connectors", "state", false, "disabled", 401},
		{"incident site moved", "incidents", "site", false, "Other fixture site", 404},
	} {
		t.Run(test.name, func(t *testing.T) {
			x, basis, snapshot := fimIncidentReady(t)
			ctx := context.Background()
			body, key := fimIncidentInput(basis), ID()
			created := x.incident(t, snapshot, body, key, 200)
			incidentID := Str(Object(created["incident"].(map[string]any)), "id")
			var incidentBefore Object
			var audits, changes, mutations int
			if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				id := snapshot
				if test.basis {
					id = basis
				}
				if test.table == "assets" {
					id = x.f.asset
				}
				if test.table == "connectors" {
					agent, err := tx.sentinelGet(ctx, "sentinel_agents", x.agent)
					if err != nil {
						return err
					}
					id = Str(agent, "source_id")
				}
				if test.table == "incidents" {
					id = incidentID
				}
				var row Object
				var err error
				if sentinelTable(test.table) {
					row, err = tx.sentinelGet(ctx, test.table, id)
				} else {
					row, err = tx.Get(ctx, test.table, id)
				}
				if err != nil {
					return err
				}
				row[test.field] = test.value
				if test.value == "reviewer" {
					row[test.field] = x.reviewer.ID
				}
				if sentinelTable(test.table) {
					err = tx.sentinelPut(ctx, test.table, row, Num(row, "version"))
				} else {
					err = tx.Put(ctx, test.table, row, Num(row, "version"))
				}
				if err != nil {
					return err
				}
				incidentBefore, err = tx.Get(ctx, "incidents", incidentID)
				audits, changes, mutations = len(tx.mem.Audit[CoreWorkspace]), len(tx.mem.Changes[CoreWorkspace]), len(tx.mem.Mutations)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			x.incident(t, snapshot, body, key, test.status)
			if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				incident, err := tx.Get(ctx, "incidents", incidentID)
				if err != nil {
					return err
				}
				if !bytes.Equal(Marshal(incident), Marshal(incidentBefore)) || len(tx.mem.Audit[CoreWorkspace]) != audits || len(tx.mem.Changes[CoreWorkspace]) != changes || len(tx.mem.Mutations) != mutations {
					t.Fatal("denied retry mutated committed incident/audit/change/cache")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, actor := range []string{"baseline reviewer", "configuration approver", "requesting engineer"} {
		t.Run(actor, func(t *testing.T) {
			x, basis, snapshot := fimIncidentReady(t)
			body, key := fimIncidentInput(basis), ID()
			x.incident(t, snapshot, body, key, 200)
			id, expected := x.reviewer.ID, 404
			if actor == "configuration approver" {
				id = x.approver
			}
			if actor == "requesting engineer" {
				id, expected = x.f.user.ID, 403
			}
			x.f.auth.mu.Lock()
			member := x.f.auth.Memberships[id][0]
			member.Role = "operator"
			x.f.auth.Memberships[id][0] = member
			x.f.auth.mu.Unlock()
			x.incident(t, snapshot, body, key, expected)
		})
	}
}

func TestSentinelFIMIncidentFirstCreationRejectsAdvancedBasisAndParentDrift(t *testing.T) {
	x, basis, snapshot := fimIncidentReady(t)
	files := fimTestFiles()
	files[0].SHA256 = strings.Repeat("e", 64)
	third, _, _ := x.send(t, fimTestSnapshot(x.policy, files), time.Now().UTC().Add(2*time.Second))
	x.review(t, third.EventID, "Newer independent fixture baseline", 1, 200)
	x.incident(t, snapshot, fimIncidentInput(basis), ID(), 412)
	files[0].ParentInode = "999"
	changed, _, _ := x.send(t, fimTestSnapshot(x.policy, files), time.Now().UTC().Add(3*time.Second))
	x.incident(t, changed.EventID, fimIncidentInput(third.EventID), ID(), 400)
}
