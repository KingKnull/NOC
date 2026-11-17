package evidence

import (
	"fmt"
	"noc.local/platform/internal/dbschema"
	"sort"
)

type Batch struct {
	SnapshotID     string `json:"snapshot_id"`
	ConnectorID    string `json:"connector_id"`
	Index          int64  `json:"batch_index"`
	PayloadHash    string `json:"payload_hash"`
	ItemCount      int64  `json:"item_count"`
	CompactedRunID string `json:"compacted_run_id"`
}
type Target struct {
	DatabaseSchema        int                 `json:"database_schema"`
	InstallationID        string              `json:"installation_id"`
	WorkspaceID           string              `json:"workspace_id"`
	WorkspaceState        string              `json:"workspace_state"`
	BeforeRecoveryVersion int64               `json:"before_recovery_version"`
	BeforeRecoveryState   string              `json:"before_recovery_state"`
	Cursor                int64               `json:"cursor"`
	Members               []Member            `json:"members"`
	Credentials           []Credential        `json:"credentials"`
	Policies              []Record            `json:"policies"`
	Holds                 []Record            `json:"holds"`
	Runs                  []Record            `json:"runs"`
	History               []Record            `json:"history"`
	Ledger                []Record            `json:"ledger"`
	Batches               []Batch             `json:"batches"`
	Targets               map[string][]string `json:"targets"`
	TopologyConnectors    []TopologyConnector `json:"topology_connectors,omitempty"`
	TopologyObservers     []TopologyObserver  `json:"topology_observers,omitempty"`
}
type Action struct {
	Kind        string   `json:"kind"`
	ID          string   `json:"id"`
	SiteScope   []string `json:"site_scope,omitempty"`
	Role        string   `json:"role,omitempty"`
	RunID       string   `json:"run_id,omitempty"`
	BatchIndex  *int64   `json:"batch_index,omitempty"`
	ConnectorID string   `json:"connector_id,omitempty"`
}
type Plan struct {
	SchemaVersion           int      `json:"schema_version"`
	Mode                    string   `json:"mode"`
	ApplySupported          bool     `json:"apply_supported"`
	Compatible              bool     `json:"compatible"`
	CheckpointHash          string   `json:"checkpoint_hash"`
	PayloadHash             string   `json:"payload_hash"`
	CaptureID               string   `json:"capture_id"`
	InstallationID          string   `json:"installation_id"`
	WorkspaceID             string   `json:"workspace_id"`
	TargetCursor            int64    `json:"target_cursor"`
	Blockers                []string `json:"blockers"`
	Actions                 []Action `json:"actions"`
	AbsentDeletedBatches    int      `json:"absent_deleted_batches"`
	AlreadyCompactedBatches int      `json:"already_compacted_batches"`
}

// BuildPlan is deterministic and read-only. A compatible plan is not proof that
// restored data or access has been reconciled, and never authorizes startup.
func BuildPlan(v Verified, t Target) (Plan, error) {
	p := v.Payload
	if err := p.Validate(); err != nil {
		return Plan{}, err
	}
	if !digestPattern.MatchString(v.EnvelopeSHA256) || !digestPattern.MatchString(v.PayloadSHA256) {
		return Plan{}, fmt.Errorf("verified checkpoint fingerprints required")
	}
	raw, err := Canonical(p)
	if err != nil || Hash(raw) != v.PayloadSHA256 {
		return Plan{}, fmt.Errorf("verified payload changed")
	}
	out := Plan{SchemaVersion: 1, Mode: "dry_run_only", ApplySupported: false, CheckpointHash: v.EnvelopeSHA256, PayloadHash: v.PayloadSHA256, CaptureID: p.CaptureID, InstallationID: p.InstallationID, WorkspaceID: p.Workspace.ID, TargetCursor: t.Cursor, Blockers: []string{}, Actions: []Action{}}
	if !RecoverySchemaCompatible(p.DatabaseSchema, t.DatabaseSchema) || t.InstallationID != p.InstallationID || t.WorkspaceID != p.Workspace.ID {
		return out, fmt.Errorf("restore target schema/installation/workspace mismatch")
	}
	if t.Cursor > p.SourceCursor {
		out.Blockers = append(out.Blockers, "target_is_newer_than_checkpoint")
	}
	if t.BeforeRecoveryVersion > p.Workspace.Version {
		out.Blockers = append(out.Blockers, "target_workspace_version_is_newer_than_checkpoint")
	}
	if t.BeforeRecoveryVersion == p.Workspace.Version && t.BeforeRecoveryState != "" && t.BeforeRecoveryState != p.Workspace.State {
		out.Blockers = append(out.Blockers, "target_workspace_same_version_state_differs")
	}
	if !in(t.WorkspaceState, "suspended", "archived") {
		out.Blockers = append(out.Blockers, "target_workspace_is_not_inactive")
	}
	if err := planTopology(p, t, &out); err != nil {
		return out, err
	}
	sourceControls := map[string][]Record{"policies": p.Policies, "holds": p.Holds, "runs": p.Runs}
	targetControls := map[string][]Record{"policies": t.Policies, "holds": t.Holds, "runs": t.Runs}
	immutableFields := map[string][]string{
		"policies": {"definition", "definition_hash", "base_policy_id", "requester_id"},
		"holds":    {"target_kind", "target_id", "reason", "case_ref", "placed_by"},
		"runs":     {"manifest", "manifest_hash", "policy_id", "policy_version", "requester_id"},
	}
	for _, section := range []string{"policies", "holds", "runs"} {
		source := map[string]Record{}
		for _, r := range sourceControls[section] {
			source[Text(r, "id")] = r
		}
		for _, r := range targetControls[section] {
			s := source[Text(r, "id")]
			if s == nil || Number(r, "version") > Number(s, "version") {
				out.Blockers = append(out.Blockers, section+"_has_uncaptured_newer_control")
				continue
			}
			if Number(r, "version") == Number(s, "version") {
				a, _ := Canonical(Project(section, r))
				b, _ := Canonical(s)
				if string(a) != string(b) {
					out.Blockers = append(out.Blockers, section+"_same_version_evidence_differs")
				}
			} else {
				for _, key := range immutableFields[section] {
					a, _ := Canonical(r[key])
					b, _ := Canonical(s[key])
					if string(a) != string(b) {
						out.Blockers = append(out.Blockers, section+"_immutable_evidence_differs")
					}
				}
			}
		}
	}
	sourceLedger := map[int64]Record{}
	for _, r := range p.Ledger {
		sourceLedger[Number(r, "sequence")] = r
	}
	seenSeq := map[int64]bool{}
	for _, r := range t.Ledger {
		seq := Number(r, "sequence")
		s := sourceLedger[seq]
		a, _ := Canonical(Project("ledger", r))
		b, _ := Canonical(s)
		if seenSeq[seq] || s == nil || string(a) != string(b) {
			out.Blockers = append(out.Blockers, "restored_deletion_ledger_is_not_checkpoint_prefix")
		}
		seenSeq[seq] = true
	}
	for i := int64(1); i <= int64(len(t.Ledger)); i++ {
		if !seenSeq[i] {
			out.Blockers = append(out.Blockers, "restored_deletion_ledger_has_gap")
		}
	}
	sourceHistory := map[int64]Record{}
	for _, r := range p.History {
		sourceHistory[Number(r, "sequence")] = r
	}
	seenHistory := map[int64]bool{}
	for _, r := range t.History {
		seq := Number(r, "sequence")
		s := sourceHistory[seq]
		a, _ := Canonical(Project("history", r))
		b, _ := Canonical(s)
		if seenHistory[seq] || s == nil || string(a) != string(b) {
			out.Blockers = append(out.Blockers, "restored_retention_history_is_not_checkpoint_prefix")
		}
		seenHistory[seq] = true
	}
	for i := int64(1); i <= int64(len(t.History)); i++ {
		if !seenHistory[i] {
			out.Blockers = append(out.Blockers, "restored_retention_history_has_gap")
		}
	}
	sourceMembers := map[string]Member{}
	for _, m := range p.Members {
		sourceMembers[m.UserID] = m
	}
	seenMembers := map[string]bool{}
	for _, m := range t.Members {
		if !UUID.MatchString(m.UserID) || seenMembers[m.UserID] || !digestPattern.MatchString(m.IdentityHash) || !in(m.Role, "admin", "lead", "engineer", "operator", "auditor", "viewer") {
			return out, fmt.Errorf("invalid target membership baseline")
		}
		seenMembers[m.UserID] = true
		s, present := sourceMembers[m.UserID]
		if !present || !s.Active || s.IdentityHash != m.IdentityHash || !m.Active {
			out.Actions = append(out.Actions, Action{Kind: "revoke_membership", ID: m.UserID})
			continue
		}
		role := commonRole(m.Role, s.Role)
		sites, overlap := commonSites(m.Sites, s.Sites)
		if !overlap {
			out.Actions = append(out.Actions, Action{Kind: "revoke_membership", ID: m.UserID})
			continue
		}
		a, _ := Canonical(m.Sites)
		b, _ := Canonical(sites)
		if role != m.Role || string(a) != string(b) {
			out.Actions = append(out.Actions, Action{Kind: "restrict_membership", ID: m.UserID, Role: role, SiteScope: sites})
		}
	}
	for _, c := range t.Credentials {
		if !UUID.MatchString(c.ConnectorID) {
			return out, fmt.Errorf("invalid target connector baseline")
		}
		if c.Active {
			out.Actions = append(out.Actions, Action{Kind: "revoke_restored_credential", ID: c.ConnectorID})
		}
	}
	targets := map[string]map[string]bool{}
	for kind, ids := range t.Targets {
		targets[kind] = map[string]bool{}
		for _, id := range ids {
			targets[kind][id] = true
		}
	}
	for _, h := range p.Holds {
		if Text(h, "state") == "released" {
			continue
		}
		kind, id := Text(h, "target_kind"), Text(h, "target_id")
		if kind != "workspace" && !targets[kind][id] {
			out.Blockers = append(out.Blockers, "protected_target_missing:"+kind+":"+id)
		}
		out.Actions = append(out.Actions, Action{Kind: "carry_protective_hold", ID: Text(h, "id")})
	}
	batches := map[string]Batch{}
	for _, b := range t.Batches {
		key := fmt.Sprintf("%s:%d", b.SnapshotID, b.Index)
		if _, exists := batches[key]; exists {
			return out, fmt.Errorf("duplicate target batch")
		}
		if !UUID.MatchString(b.SnapshotID) || !UUID.MatchString(b.ConnectorID) || b.Index < 0 || b.Index > 249 || b.ItemCount < 0 || b.ItemCount > 100 || !digestPattern.MatchString(b.PayloadHash) {
			return out, fmt.Errorf("invalid target batch proof")
		}
		batches[key] = b
	}
	runs := map[string]Record{}
	for _, r := range p.Runs {
		runs[Text(r, "id")] = r
	}
	seenBatches := map[string]bool{}
	for _, ledger := range p.Ledger {
		run := runs[Text(ledger, "run_id")]
		for _, s := range array(nested(run, "manifest"), "snapshots") {
			for _, r := range array(s, "batches") {
				index := Number(r, "batch_index")
				key := fmt.Sprintf("%s:%d", Text(s, "snapshot_id"), index)
				if seenBatches[key] {
					return out, fmt.Errorf("checkpoint compacts one batch more than once")
				}
				seenBatches[key] = true
				b, present := batches[key]
				if !present {
					out.AbsentDeletedBatches++
					continue
				}
				if b.ConnectorID != Text(s, "connector_id") || b.PayloadHash != Text(r, "payload_hash") || b.ItemCount != Number(r, "item_count") {
					out.Blockers = append(out.Blockers, "restored_payload_proof_differs:"+key)
					continue
				}
				if b.CompactedRunID != "" {
					if b.CompactedRunID != Text(run, "id") {
						out.Blockers = append(out.Blockers, "restored_compaction_run_differs:"+key)
					} else {
						out.AlreadyCompactedBatches++
					}
					continue
				}
				copy := index
				out.Actions = append(out.Actions, Action{Kind: "reapply_inventory_compaction", ID: Text(s, "snapshot_id"), RunID: Text(run, "id"), BatchIndex: &copy})
			}
		}
	}
	sort.Slice(out.Actions, func(i, j int) bool {
		a, b := out.Actions[i], out.Actions[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		if a.BatchIndex != nil && b.BatchIndex != nil {
			return *a.BatchIndex < *b.BatchIndex
		}
		return a.RunID < b.RunID
	})
	sort.Strings(out.Blockers)
	unique := []string{}
	for _, b := range out.Blockers {
		if len(unique) == 0 || unique[len(unique)-1] != b {
			unique = append(unique, b)
		}
	}
	out.Blockers = unique
	out.Compatible = len(out.Blockers) == 0
	return out, nil
}

// Schemas 019–021 add fencing, imports and admission metadata without changing
// schema-018 retention proofs. Full backup restore uses an exact schema match.
func RecoverySchemaCompatible(source, target int) bool {
	return dbschema.CheckpointCompatible(source, target)
}
func commonRole(a, b string) string {
	if a == b {
		return a
	}
	if a == "auditor" || b == "auditor" {
		other := a
		if a == "auditor" {
			other = b
		}
		if other == "admin" {
			return "auditor"
		}
		return "viewer"
	}
	rank := map[string]int{"viewer": 0, "operator": 1, "engineer": 2, "lead": 3, "admin": 4}
	if rank[a] < rank[b] {
		return a
	}
	return b
}
func commonSites(a, b []string) ([]string, bool) {
	if len(a) == 0 {
		out := append([]string{}, b...)
		sort.Strings(out)
		return out, true
	}
	if len(b) == 0 {
		out := append([]string{}, a...)
		sort.Strings(out)
		return out, true
	}
	allowed := map[string]bool{}
	for _, s := range b {
		allowed[s] = true
	}
	out := []string{}
	for _, s := range a {
		if allowed[s] {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out, len(out) > 0
}

// DeletedBatches enumerates only authenticated prior deletion proofs. Recovery
// inspection uses these exact composite keys rather than scanning raw staging.
func DeletedBatches(p Payload) ([]Batch, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	out := []Batch{}
	seen := map[string]bool{}
	for _, r := range p.Runs {
		if Text(r, "state") != "executed" {
			continue
		}
		for _, s := range array(nested(r, "manifest"), "snapshots") {
			for _, b := range array(s, "batches") {
				key := fmt.Sprintf("%s:%d", Text(s, "snapshot_id"), Number(b, "batch_index"))
				if seen[key] {
					return nil, fmt.Errorf("duplicate historical batch deletion")
				}
				seen[key] = true
				out = append(out, Batch{SnapshotID: Text(s, "snapshot_id"), ConnectorID: Text(s, "connector_id"), Index: Number(b, "batch_index"), PayloadHash: Text(b, "payload_hash"), ItemCount: Number(b, "item_count"), CompactedRunID: Text(r, "id")})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SnapshotID != out[j].SnapshotID {
			return out[i].SnapshotID < out[j].SnapshotID
		}
		return out[i].Index < out[j].Index
	})
	return out, nil
}
