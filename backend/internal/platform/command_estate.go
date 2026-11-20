package platform

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

// Narrow projection shared by the SQL and memory paths. Never transfer raw
// collector configuration, profile reasons, narratives or credentials.
func commandEstateProjection(row Object) Object {
	out := Object{}
	for _, field := range []string{"id", "name", "type", "site", "state", "owner", "service", "last_seen", "updated_at", "connector_id", "source_id", "kind"} {
		out[field] = Str(row, field)
	}
	profile := monitoringProfile(row, "monitoring_profile")
	out["monitoring_profile"] = Object{"checks": profile["checks"], "revision": profile["revision"], "activated_at": profile["activated_at"], "collector_definition_hash": profile["collector_definition_hash"]}
	out["collector_config"] = Object{"max_age_seconds": monitoringProfile(row, "collector_config")["max_age_seconds"]}
	return out
}

func commandEstateSQL(table string) string {
	shared := "false"
	if sharedReadTable(table) {
		shared = "true"
	}
	parts := []string{"'id',r.id::text", "'monitoring_profile',jsonb_build_object('checks',r.data#>'{monitoring_profile,checks}','revision',r.data#>'{monitoring_profile,revision}','activated_at',r.data#>'{monitoring_profile,activated_at}','collector_definition_hash',r.data#>'{monitoring_profile,collector_definition_hash}')", "'collector_config',jsonb_build_object('max_age_seconds',r.data#>'{collector_config,max_age_seconds}')"}
	for _, field := range []string{"name", "type", "site", "state", "owner", "service", "last_seen", "updated_at", "connector_id", "source_id", "kind"} {
		parts = append(parts, "'"+field+"',r.data->>'"+field+"'")
	}
	return "SELECT jsonb_build_object(" + strings.Join(parts, ",") + ") FROM " + table + " r WHERE r.workspace_id=$1 AND (cardinality($2::text[])=0 OR r.data->>'site'=ANY($2::text[]) OR (" + shared + " AND coalesce(r.data->>'site','')='')) ORDER BY r.id LIMIT $3"
}

func (t *Tx) commandEstateRows(ctx context.Context, table string, m Membership) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		sites := m.Sites
		if sites == nil {
			sites = []string{}
		}
		rows, err := t.sql.Query(ctx, commandEstateSQL(table), t.WS, sites, reportRowLimit+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var row Object
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			if err = json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, commandEstateProjection(row))
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	} else {
		page, err := t.Page(ctx, table, PageOptions{Limit: 200, AllowedSites: m.Sites})
		for err == nil {
			for _, row := range page.Items {
				out = append(out, commandEstateProjection(row))
			}
			if len(out) > reportRowLimit || page.NextCursor == "" {
				break
			}
			page, err = t.Page(ctx, table, PageOptions{Limit: 200, Cursor: page.NextCursor, AllowedSites: m.Sites})
		}
		if err != nil {
			return nil, err
		}
	}
	if len(out) > reportRowLimit {
		return nil, errReportLimit
	}
	return out, nil
}

func commandCollectorBudget(row Object) time.Duration {
	config := monitoringProfile(row, "collector_config")
	v := Num(config, "max_age_seconds")
	fractional := false
	if n, ok := config["max_age_seconds"].(float64); ok {
		fractional = n != float64(v)
	}
	if Str(row, "kind") == "telegraf" && !fractional && v >= 120 && v <= 86400 {
		return time.Duration(v) * time.Second
	}
	return 120 * time.Second
}

func commandAssetHealth(row Object, coverage string, bound bool, now time.Time) string {
	if !bound || telemetryFreshness(row, now, 5*time.Minute) != "current" {
		return "unknown"
	}
	switch Str(row, "state") {
	case "healthy":
		if coverage == "covered" {
			return "healthy"
		}
	case "degraded":
		return "degraded"
	case "critical":
		return "critical"
	case "down", "unavailable", "unreachable":
		return "unavailable"
	}
	return "unknown"
}

func (t *Tx) commandEstate(ctx context.Context, m Membership) (Object, error) {
	collections := map[string][]Object{}
	for _, table := range []string{"assets", "connectors", "services"} {
		rows, err := t.commandEstateRows(ctx, table, m)
		if errors.Is(err, errReportLimit) {
			return Object{"status": "unavailable", "reason": "Estate exceeds the 2,000-record scoped aggregate budget. Attention totals remain available; inspect a narrower authorized site scope.", "limit": reportRowLimit}, nil
		}
		if err != nil {
			return nil, err
		}
		collections[table] = rows
	}
	evidence, err := t.reportCheckEvidence(ctx, collections["assets"])
	if errors.Is(err, errReportLimit) {
		return Object{"status": "unavailable", "reason": "Check evidence exceeds the bounded aggregate budget.", "limit": reportRowLimit}, nil
	}
	if err != nil {
		return nil, err
	}
	health := Object{"healthy": 0, "degraded": 0, "critical": 0, "unknown": 0, "unavailable": 0}
	coverage := Object{"profiled_assets": 0, "unprofiled_assets": 0, "covered_assets": 0, "expected_checks": 0, "current_checks": 0, "states": Object{}}
	collectors := Object{"total": len(collections["connectors"]), "connected": 0, "disconnected": 0, "stale": 0, "unseen": 0, "unverified": 0, "disabled": 0}
	known := map[string]Object{}
	for _, row := range collections["connectors"] {
		known[Str(row, "id")] = row
		state := Str(row, "state")
		freshness := telemetryFreshness(row, t.now, commandCollectorBudget(row))
		bucket := "unverified"
		switch {
		case state == "disabled":
			bucket = "disabled"
		case state == "disconnected" || state == "offline" || state == "down" || state == "error":
			bucket = "disconnected"
		case freshness == "never_observed" || state == "awaiting_approval":
			bucket = "unseen"
		case freshness == "stale":
			bucket = "stale"
		case freshness == "current" && state == "connected":
			bucket = "connected"
		}
		collectors[bucket] = Num(collectors, bucket) + 1
	}
	assets := []Object{}
	types := Object{}
	for _, row := range collections["assets"] {
		view := coverageView(row, evidence[Str(row, "id")], t.now)
		status := Str(view, "status")
		key := "profiled_assets"
		if status == "unprofiled" {
			key = "unprofiled_assets"
		}
		coverage[key] = Num(coverage, key) + 1
		if status == "covered" {
			coverage["covered_assets"] = Num(coverage, "covered_assets") + 1
		}
		for _, field := range []string{"expected_checks", "current_checks"} {
			coverage[field] = Num(coverage, field) + Num(view, field)
		}
		states := coverage["states"].(Object)
		for _, check := range view["checks"].([]Object) {
			key := Str(check, "coverage_state")
			states[key] = Num(states, key) + 1
		}
		connector := known[Str(row, "connector_id")]
		bound := connector != nil && Str(row, "source_id") != "" && Str(connector, "state") == "connected" && (Str(connector, "site") == "" || Str(connector, "site") == Str(row, "site"))
		state := commandAssetHealth(row, status, bound, t.now)
		health[state] = Num(health, state) + 1
		typeName := Str(row, "type")
		if typeName == "" {
			typeName = "Unclassified"
		}
		types[typeName] = Num(types, typeName) + 1
		item := Object{"id": Str(row, "id"), "kind": "assets", "name": Str(row, "name"), "type": typeName, "site": Str(row, "site"), "owner": Str(row, "owner"), "service": Str(row, "service"), "state": state, "observed_state": Str(row, "state"), "last_seen": Str(row, "last_seen"), "freshness": telemetryFreshness(row, t.now, 5*time.Minute), "coverage_state": status}
		assets = append(assets, item)
	}
	rank := map[string]int{"critical": 0, "unavailable": 1, "degraded": 2, "unknown": 3, "healthy": 4}
	sort.Slice(assets, func(i, j int) bool {
		a, b := assets[i], assets[j]
		if rank[Str(a, "state")] != rank[Str(b, "state")] {
			return rank[Str(a, "state")] < rank[Str(b, "state")]
		}
		return Str(a, "id") < Str(b, "id")
	})
	if len(assets) > 6 {
		assets = assets[:6]
	}
	services := []Object{}
	for _, row := range collections["services"] {
		services = append(services, Object{"id": Str(row, "id"), "kind": "services", "name": Str(row, "name"), "state": Str(row, "state"), "site": Str(row, "site"), "owner": Str(row, "owner"), "last_seen": Str(row, "last_seen"), "updated_at": Str(row, "updated_at")})
	}
	sort.Slice(services, func(i, j int) bool {
		order := map[string]int{"down": 0, "degraded": 1, "unknown": 2, "": 2, "healthy": 3}
		a, b := services[i], services[j]
		if order[Str(a, "state")] != order[Str(b, "state")] {
			return order[Str(a, "state")] < order[Str(b, "state")]
		}
		return Str(a, "id") < Str(b, "id")
	})
	if len(services) > 6 {
		services = services[:6]
	}
	return Object{"status": "available", "asset_total": len(collections["assets"]), "service_total": len(collections["services"]), "health": health, "coverage": coverage, "collectors": collectors, "types": types, "assets": assets, "services": services, "limit": reportRowLimit, "definition": "Health: current event-fed availability (300s), verified enabled collector binding; healthy also requires all approved periodic checks current. Missing/stale evidence is unknown. Down/unreachable is confirmed unavailable. Coverage counts periodic checks, not historical uptime or service availability. Collector buckets use approved Telegraf age or 120s. Services are recorded context; investigate approved dependencies and service-level evidence."}, nil
}
