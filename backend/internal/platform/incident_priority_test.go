package platform

import (
	"context"
	"net/http"
	"net/url"
	"testing"
)

func TestIncidentPriorityExactEnumAndRejectedRequestAtomicity(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace
	for _, kind := range []string{"incidents", "runbooks"} {
		t.Run(kind, func(t *testing.T) {
			body := Object{"summary": "Priority validation fixture", "priority": "P2", "site": "Tripoli DC"}
			if kind == "runbooks" {
				body["record_type"], body["name"], body["content"] = "incident_template", "Priority validation fixture", "Investigate and verify restoration."
			}
			for _, priority := range []string{"P1", "P2", "P3", "P4"} {
				body["priority"] = priority
				r := f.do(http.MethodPost, base+"/"+kind, body, 0, true)
				if r.Code != http.StatusCreated || Str(decodeObject(t, r), "priority") != priority {
					t.Fatal("valid priority rejected or changed", priority, r.Code, r.Body.String())
				}
			}
			counts := func() [4]int {
				var result [4]int
				if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					for i, table := range []string{"incidents", "runbooks"} {
						rows, err := tx.All(context.Background(), table)
						if err != nil {
							return err
						}
						result[i] = len(rows)
					}
					result[2], result[3] = len(tx.mem.Audit[CoreWorkspace]), len(tx.mem.Changes[CoreWorkspace])
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				return result
			}
			before := counts()
			for _, priority := range []any{"P1 P2", "P2 P3", "P3 P4", "P1 P2 P3 P4", "P0", "P5", "p1", " P1", "P1 ", "P1\n", "", " ", 1, nil, []string{"P1", "P2"}} {
				body["priority"] = priority
				r := f.do(http.MethodPost, base+"/"+kind, body, 0, true)
				if r.Code != http.StatusBadRequest {
					t.Fatalf("invalid priority %v accepted: %d %s", priority, r.Code, r.Body.String())
				}
				if after := counts(); after != before {
					t.Fatal("invalid request changed incident/template/audit records", priority, before, after)
				}
			}
		})
	}
}

func TestIncidentPriorityQueueAndSharedViewRejectMultipleValues(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/incidents?priority="
	for _, priority := range []string{"P1 P2", "P2 P3", "P3 P4", "P1 P2 P3 P4", "P0", "P5", "p1", " P1", "P1 ", "P1\n"} {
		r := f.do(http.MethodGet, base+url.QueryEscape(priority), nil, 0, true)
		if r.Code != http.StatusBadRequest {
			t.Fatal("invalid queue priority accepted", priority, r.Code)
		}
		definition := SharedViewDefinition{SchemaVersion: 1, View: "incidents", Filter: "incident|open|" + priority + "|me", Sort: "priority", PanelWidth: 420, Density: "compact"}
		if err := definition.validate(); err == nil {
			t.Fatal("invalid shared-view priority accepted", priority)
		}
	}
}
