package platform

// Every interpolated fragment below is private, fixed SQL. Values retain the
// existing workspace/kind/state/limit/clock parameters. Classifying a clock as
// unknown never drops it: that row uses the original SQL casts in legacy work.
func logWorkQuery(kind string, limit int) string {
	const due = "public.log_work_clock_047(data->>'due_at')"
	const created = "public.log_work_clock_047(data->>'created_at')"
	const ready = "public.log_work_ready_047(data)"
	const scope = ` FROM log_records WHERE workspace_id=$1 AND kind=$2
 AND kind IN ('receipt','rule') AND data->>'state' IN ('staged','accepted','indexing','enabled')
 AND data->>'state'=ANY($3::text[])`
	canonical := scope + " AND " + due + " IS NOT NULL AND " + created + " IS NOT NULL"
	legacy := scope + " AND (" + due + " IS NULL OR " + created + " IS NULL)"
	// RLS can keep non-leakproof expression comparisons out of index bounds.
	// Read the first indexed ready instant, then compare it outside that scan.
	// This avoids scanning every future/fresh-staged row for an empty cohort.
	probe := "readiness AS MATERIALIZED (SELECT " + ready + " AS ready_at" + canonical + " ORDER BY " + ready + ",id LIMIT 1)"
	eligibleCanonical := canonical + ` AND COALESCE((SELECT ready_at<=$5 FROM readiness),false)` +
		" AND " + due + "<=$5 AND (data->>'state'<>'staged' OR " + created + "<=$5-interval '30 seconds')"
	eligibleLegacy := legacy + ` AND (data->>'due_at')::timestamptz<=$5
 AND (data->>'state'<>'staged' OR (data->>'created_at')::timestamptz<=$5-interval '30 seconds')`
	if kind != "receipt" || limit <= 1 {
		return "WITH " + probe +
			", canonical AS MATERIALIZED (SELECT id,data," + due + " AS due" + eligibleCanonical + " ORDER BY " + due + ",id LIMIT $4)," +
			` legacy AS MATERIALIZED (SELECT id,data,(data->>'due_at')::timestamptz AS due` + eligibleLegacy + ` ORDER BY (data->>'due_at')::timestamptz,id LIMIT $4)
 SELECT data FROM (SELECT * FROM canonical UNION ALL SELECT * FROM legacy) candidates ORDER BY due,id LIMIT $4`
	}
	// Each partition contributes at most one batch before the global merge.
	// Compute the actual global oldest set before excluding it from recent work,
	// preserving fairness and ties when canonical and legacy clocks interleave.
	return "WITH " + probe +
		", canonical_oldest AS MATERIALIZED (SELECT id,data," + due + " AS due" + eligibleCanonical + " ORDER BY " + due + ",id LIMIT $4/2)," +
		` legacy_oldest AS MATERIALIZED (SELECT id,data,(data->>'due_at')::timestamptz AS due` + eligibleLegacy + ` ORDER BY (data->>'due_at')::timestamptz,id LIMIT $4/2),
 oldest AS MATERIALIZED (
  SELECT * FROM (SELECT * FROM canonical_oldest UNION ALL SELECT * FROM legacy_oldest) candidates ORDER BY due,id LIMIT $4/2
 ),` +
		" canonical_recent AS MATERIALIZED (SELECT id,data," + created + " AS created" + eligibleCanonical +
		" AND id NOT IN (SELECT id FROM oldest) ORDER BY " + created + " DESC,id LIMIT $4-(SELECT count(*) FROM oldest))," +
		` legacy_recent AS MATERIALIZED (SELECT id,data,(data->>'created_at')::timestamptz AS created` + eligibleLegacy + `
  AND id NOT IN (SELECT id FROM oldest) ORDER BY (data->>'created_at')::timestamptz DESC,id LIMIT $4-(SELECT count(*) FROM oldest)
 ), recent AS (
  SELECT * FROM (SELECT * FROM canonical_recent UNION ALL SELECT * FROM legacy_recent) candidates
  ORDER BY created DESC,id LIMIT $4-(SELECT count(*) FROM oldest)
 ) SELECT data FROM oldest UNION ALL SELECT data FROM recent`
}
