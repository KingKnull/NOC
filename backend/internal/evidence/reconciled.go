package evidence

import (
	"fmt"
	"noc.local/platform/internal/dbschema"
	"sort"
)

// ReconciledMetadata checks current facts, rather than the existence of a past
// application receipt. It verifies metadata/authority, not full held contents.
func ReconciledMetadata(v Verified, t Target, membershipEnabled map[string]bool) error {
	if _, err := v.AuthenticatedCheckpoint(); err != nil {
		return err
	}
	p := v.Payload
	if t.InstallationID != p.InstallationID || t.DatabaseSchema != dbschema.Current || t.WorkspaceID != p.Workspace.ID || t.Cursor < 0 || t.Cursor > p.SourceCursor || (t.WorkspaceState != "suspended" && t.WorkspaceState != "archived") {
		return fmt.Errorf("current recovery target identity/cursor/state differs")
	}
	if err := reconciledTopology(p, t); err != nil {
		return err
	}
	for _, pair := range [][2][]Record{{p.Policies, t.Policies}, {p.Holds, t.Holds}, {p.Runs, t.Runs}, {p.History, t.History}, {p.Ledger, t.Ledger}} {
		a, e1 := reconciledRecords(pair[0])
		b, e2 := reconciledRecords(pair[1])
		if e1 != nil || e2 != nil || string(a) != string(b) {
			return fmt.Errorf("current retention controls/history/ledger are not exactly reconciled")
		}
	}
	members := map[string]Member{}
	for _, m := range p.Members {
		members[m.UserID] = m
	}
	seen := map[string]bool{}
	for _, m := range t.Members {
		physical, exists := membershipEnabled[m.UserID]
		if !exists || !UUID.MatchString(m.UserID) || seen[m.UserID] || !digestPattern.MatchString(m.IdentityHash) || !in(m.Role, "admin", "lead", "engineer", "operator", "auditor", "viewer") {
			return fmt.Errorf("incomplete/duplicate current physical membership baseline")
		}
		seen[m.UserID] = true
		if !m.Active {
			if physical {
				return fmt.Errorf("inactive identity retains an enabled restored membership")
			}
			continue
		}
		signed, exists := members[m.UserID]
		if !physical || !exists || !signed.Active || m.IdentityHash != signed.IdentityHash || commonRole(m.Role, signed.Role) != m.Role {
			return fmt.Errorf("current membership exceeds signed access authority")
		}
		sites := append([]string{}, m.Sites...)
		sort.Strings(sites)
		for i, site := range sites {
			if site == "" || (i > 0 && sites[i-1] == site) {
				return fmt.Errorf("invalid current site scope")
			}
		}
		common, overlap := commonSites(sites, signed.Sites)
		a, e1 := Canonical(sites)
		b, e2 := Canonical(common)
		if e1 != nil || e2 != nil || !overlap || string(a) != string(b) {
			return fmt.Errorf("current membership exceeds signed site scope")
		}
	}
	if len(seen) != len(membershipEnabled) {
		return fmt.Errorf("current physical membership census differs")
	}
	credentials := map[string]bool{}
	for _, c := range t.Credentials {
		if !UUID.MatchString(c.ConnectorID) || credentials[c.ConnectorID] || c.Active {
			return fmt.Errorf("current restored credential is active/invalid/duplicate")
		}
		credentials[c.ConnectorID] = true
	}
	for _, h := range p.Holds {
		if Text(h, "state") == "released" || Text(h, "target_kind") == "workspace" {
			continue
		}
		found := false
		for _, id := range t.Targets[Text(h, "target_kind")] {
			if id == Text(h, "target_id") {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("currently protected target is missing")
		}
	}
	expected, err := DeletedBatches(p)
	if err != nil {
		return err
	}
	actual := map[string]Batch{}
	for _, b := range t.Batches {
		key := fmt.Sprintf("%s:%d", b.SnapshotID, b.Index)
		if _, exists := actual[key]; exists {
			return fmt.Errorf("duplicate current compaction proof")
		}
		actual[key] = b
	}
	for _, b := range expected {
		a, exists := actual[fmt.Sprintf("%s:%d", b.SnapshotID, b.Index)]
		if !exists {
			continue
		}
		if a.ConnectorID != b.ConnectorID || a.PayloadHash != b.PayloadHash || a.ItemCount != b.ItemCount || a.CompactedRunID != b.CompactedRunID {
			return fmt.Errorf("original signed compaction is not currently reconciled")
		}
	}
	return nil
}

func reconciledRecords(records []Record) ([]byte, error) {
	ordered := append([]Record{}, records...)
	sort.Slice(ordered, func(i, j int) bool { return Text(ordered[i], "id") < Text(ordered[j], "id") })
	return Canonical(ordered)
}
