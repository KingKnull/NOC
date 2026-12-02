package platform

import (
	"context"
	"fmt"
	"strings"

	"noc.local/platform/db"
)

// Stored immutable keys must use the exact versioned implementation/settings
// that produced them. A body/volatility/settings change needs new functions and
// an explicit rebuild, not CREATE OR REPLACE behind an existing index.
func (s *Store) logWorkClocksReady(ctx context.Context) error {
	script, err := db.Migrations.ReadFile("migrations/047_log_work_clock_indexes.sql")
	if err != nil {
		return fmt.Errorf("log-work clock contract is unavailable")
	}
	for _, spec := range []struct {
		name, argument, argtype, tag string
		settings                     []string
	}{
		{"log_work_clock_047", "raw", "text", "$clock_body$", []string{"search_path=pg_catalog", "TimeZone=UTC", "DateStyle=ISO,YMD"}},
		{"log_work_ready_047", "document", "jsonb", "$ready_body$", []string{"search_path=pg_catalog", "TimeZone=UTC"}},
	} {
		parts := strings.Split(string(script), spec.tag)
		if len(parts) != 3 {
			return fmt.Errorf("log-work clock contract is unavailable")
		}
		var admitted bool
		err = s.Pool.QueryRow(ctx, `SELECT EXISTS(
 SELECT 1 FROM pg_proc p JOIN pg_language l ON l.oid=p.prolang
 WHERE p.oid=to_regprocedure($1) AND p.prosrc=$2 AND p.proconfig=$3::text[]
 AND p.pronargs=1 AND p.proargtypes[0]=$4::regtype AND p.proargnames=ARRAY[$5::text]
 AND p.prorettype='timestamptz'::regtype AND p.prokind='f' AND l.lanname='plpgsql'
 AND p.provolatile='i' AND p.proparallel='s' AND p.proisstrict AND NOT p.prosecdef AND NOT p.proretset
 AND has_function_privilege(current_user,p.oid,'EXECUTE')
 AND NOT EXISTS(SELECT 1 FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) a
  WHERE a.grantee=0 AND a.privilege_type='EXECUTE'))`,
			"public."+spec.name+"("+spec.argtype+")", parts[1], spec.settings, spec.argtype, spec.argument).Scan(&admitted)
		if err != nil {
			return err
		}
		if !admitted {
			return fmt.Errorf("log-work clock authority differs; apply the matching migrations and grants after reviewing stored index keys")
		}
	}
	var indexes int
	err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid
 JOIN pg_am am ON am.oid=c.relam WHERE i.indexrelid=ANY(ARRAY[
 to_regclass('public.log_work_due_047'),to_regclass('public.log_work_recent_047'),
 to_regclass('public.log_work_ready_047'),to_regclass('public.log_work_legacy_047')])
 AND i.indrelid='public.log_records'::regclass AND am.amname='btree' AND i.indisvalid AND i.indisready AND i.indislive
 AND NOT i.indisunique AND i.indpred IS NOT NULL`).Scan(&indexes)
	if err != nil {
		return err
	}
	if indexes != 4 {
		return fmt.Errorf("log-work indexes are incomplete; apply matching migrations")
	}
	return nil
}
