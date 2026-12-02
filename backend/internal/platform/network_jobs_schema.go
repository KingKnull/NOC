package platform

import (
	"context"
	"fmt"
	"strings"

	"noc.local/platform/db"
)

// Check the exact trigger/helper bodies embedded with this binary, not merely
// a migration number. The dispatcher exports only eligible workspace IDs;
// each claim still re-enters normal workspace/actor/credential authorization.
func (s *Store) networkJobsReady(ctx context.Context) error {
	if s.Pool == nil {
		return nil
	}
	raw, err := db.Migrations.ReadFile("migrations/048_network_run_ownership.sql")
	if err != nil {
		return err
	}
	source := string(raw)
	body := func(marker string) string {
		start := strings.Index(source, marker)
		if start < 0 {
			return ""
		}
		rest := source[start+len(marker):]
		end := strings.Index(rest, marker)
		if end < 0 {
			return ""
		}
		return rest[:end]
	}
	job, ready := body("$job$"), body("$ready$")
	if job == "" || ready == "" {
		return fmt.Errorf("embedded network ownership contract unavailable")
	}
	var valid bool
	err = s.Pool.QueryRow(ctx, `SELECT
 EXISTS(SELECT 1 FROM pg_proc p WHERE p.oid=to_regprocedure('public.fence_network_job_048()') AND p.prosrc=$1 AND NOT p.prosecdef AND p.proconfig=ARRAY['search_path=pg_catalog, public'] AND NOT has_function_privilege(current_user,p.oid,'EXECUTE'))
 AND EXISTS(SELECT 1 FROM pg_proc p WHERE p.oid=to_regprocedure('public.network_ready_workspaces_048(integer)') AND p.prosrc=$2 AND p.prosecdef AND p.proconfig=ARRAY['search_path=pg_catalog, public'] AND has_function_privilege(current_user,p.oid,'EXECUTE'))
 AND (SELECT count(*)=2 FROM pg_trigger WHERE tgrelid IN ('public.snmp_runs'::regclass,'public.discovery_runs'::regclass) AND tgname='network_job_write_fence_048' AND tgfoid=to_regprocedure('public.fence_network_job_048()') AND tgtype=31 AND tgenabled IN ('O','A'))
 AND (SELECT count(*)=2 FROM pg_constraint WHERE conrelid IN ('public.snmp_runs'::regclass,'public.discovery_runs'::regclass) AND conname='network_run_state_048' AND contype='c' AND convalidated)
 AND (SELECT count(*)=2 FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid WHERE c.relname IN ('snmp_job_due_048','discovery_job_due_048') AND i.indrelid IN ('public.snmp_runs'::regclass,'public.discovery_runs'::regclass) AND i.indisvalid AND i.indisready AND i.indislive AND NOT i.indisunique AND i.indkey::text='0 1 2' AND i.indexprs IS NOT NULL AND i.indpred IS NOT NULL)`, job, ready).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("network run ownership/readiness is incompatible; apply matching migrations and runtime grants")
	}
	return nil
}
