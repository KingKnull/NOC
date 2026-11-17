package platform

import (
	"context"
	"encoding/json"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

// These real PostgreSQL snapshots test the complete raw connector comparator
// against the actual SQL evidence importer. The carried authority is explicitly
// the owner SQL fixture, not independent signing/physical publication custody.
func TestPhysicalTopologyOriginalOverlayLive(t *testing.T) {
	for _, changed := range []bool{false, true} {
		name := "no_op_preserves_unsorted_array"
		if changed {
			name = "newer_revocation_preserves_unknown_fields"
		}
		t.Run(name, func(t *testing.T) {
			r := newTopologyRecoverySQLFixture(t)
			f, ctx := r.f, r.f.lab.ctx
			exec := func(sql string, args ...any) {
				t.Helper()
				if _, err := f.lab.owner.Exec(ctx, sql, args...); err != nil {
					t.Fatal(err)
				}
			}
			exec(`ALTER TABLE connectors ADD COLUMN topology_recovery_lab_unknown jsonb NOT NULL DEFAULT '{"retained":"unknown physical column"}'::jsonb`)
			exec(`UPDATE connectors SET data=data||'{"unrepresented_original":{"nested":[null,"preserved"]}}'::jsonb WHERE workspace_id=$1 AND id=$2`, f.lab.scope[0], f.connector)
			if !changed {
				// Introduce a genuine second proposal so ID normalization cannot
				// accidentally count an array-order-only change as an import.
				p := Clone(r.profile())
				p["id"], p["state"], p["version"] = ID(), "proposed", 1
				delete(p, "approved_by")
				delete(p, "approved_at")
				p["history"] = []Object{{"action": "proposed", "actor_id": f.requester, "at": Stamp(f.at), "reason": p["reason"]}}
				profiles := []Object{Clone(r.profile()), p}
				sort.Slice(profiles, func(i, j int) bool { return Str(profiles[i], "id") > Str(profiles[j], "id") })
				exec(`UPDATE connectors SET data=data||jsonb_build_object('topology_profiles',$3::jsonb),version=version+1 WHERE workspace_id=$1 AND id=$2`, f.lab.scope[0], f.connector, Marshal(profiles))
				sort.Slice(profiles, func(i, j int) bool { return Str(profiles[i], "id") < Str(profiles[j], "id") })
				r.payload["topology_connectors"].([]Object)[0]["profiles"] = profiles
			} else {
				r.revoke()
			}
			var census []evidence.TopologyConnector
			if err := evidence.Strict(Marshal(r.payload["topology_connectors"]), &census); err != nil {
				t.Fatal(err)
			}
			payload := evidence.Payload{SchemaVersion: 2, TopologyConnectors: &census}
			reference, err := pgx.ConnectConfig(ctx, f.lab.owner.Config().Copy())
			if err != nil {
				t.Fatal(err)
			}
			defer reference.Close(context.Background())
			ref, err := reference.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
			if err != nil {
				t.Fatal(err)
			}
			defer ref.Rollback(ctx)
			// Pin original rows before the independently connected importer runs.
			original, err := recovery.FingerprintRows(ctx, ref, "connectors", `SELECT to_jsonb(t)::text FROM connectors t ORDER BY to_jsonb(t)::text COLLATE "C"`)
			if err != nil {
				t.Fatal(err)
			}
			target, err := f.lab.owner.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer target.Rollback(ctx)
			if err = r.carry(ctx, target); err != nil {
				t.Fatal(err)
			}
			receipt, err := r.apply(ctx, target)
			if err != nil {
				t.Fatal(err)
			}
			if err = physicalTopologyImportCounts(ctx, ref, f.lab.scope[0], payload, receipt); err != nil {
				t.Fatal(err)
			}
			cohort := []Object{{"workspace_id": f.lab.scope[0], "payload": payload, "evidence": receipt}}
			expected, err := recovery.FingerprintRows(ctx, ref, "connectors", physicalExpectedTopologyConnectorsSQL, Marshal(cohort))
			if err != nil {
				t.Fatal(err)
			}
			actual := func() recovery.TableProof {
				t.Helper()
				proof, err := recovery.FingerprintRows(ctx, target, "connectors", `SELECT to_jsonb(t)::text FROM connectors t ORDER BY to_jsonb(t)::text COLLATE "C"`)
				if err != nil {
					t.Fatal(err)
				}
				return proof
			}
			if actual() != expected || !changed && expected != original || changed && expected == original {
				t.Fatal("raw original connector overlay differs from actual SQL import")
			}
			// A receipt's self-reported count cannot bless the wrong baseline.
			bad := Clone(receipt)
			bad["topology_history_entries_imported"] = Num(bad, "topology_history_entries_imported") + 1
			if err := physicalTopologyImportCounts(ctx, ref, f.lab.scope[0], payload, bad); err == nil {
				t.Fatal("fabricated topology import count was accepted")
			}
			// Unknown physical columns and original JSON remain part of the
			// complete proof even though the signed vector does not project them.
			for _, sql := range []string{
				`UPDATE connectors SET topology_recovery_lab_unknown='null'::jsonb WHERE workspace_id=$1 AND id=$2`,
				`UPDATE connectors SET data=jsonb_set(data,'{unrepresented_original,nested}','[]'::jsonb) WHERE workspace_id=$1 AND id=$2`,
			} {
				if _, err := target.Exec(ctx, "SAVEPOINT original_fault"); err != nil {
					t.Fatal(err)
				}
				if _, err := target.Exec(ctx, sql, f.lab.scope[0], f.connector); err != nil {
					t.Fatal(err)
				}
				if actual() == expected {
					t.Fatal("changed unknown original field escaped full fingerprint")
				}
				if _, err := target.Exec(ctx, "ROLLBACK TO SAVEPOINT original_fault"); err != nil {
					t.Fatal(err)
				}
			}
			if actual() != expected {
				t.Fatal("restored originals did not regain exact fingerprint")
			}
			// Ensure the retained receipt is still serializable and no signing
			// qualification is inferred from this intentionally SQL-only fixture.
			if _, err := json.Marshal(receipt); err != nil || receipt["release_supported"] != false {
				t.Fatal("invalid or releasing evidence receipt", err)
			}
		})
	}
}
