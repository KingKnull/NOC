package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"noc.local/platform/internal/networkintel"
)

func networkWindow(r *http.Request, now time.Time) (time.Time, time.Time, error) {
	q := r.URL.Query()
	for k, v := range q {
		if (k != "window" && k != "to") || len(v) != 1 {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid shared network query")
		}
	}
	d := map[string]time.Duration{"": time.Hour, "15m": 15 * time.Minute, "1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour}[q.Get("window")]
	if d == 0 {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid network window")
	}
	to := now
	if q.Get("to") != "" {
		var err error
		to, err = time.Parse(time.RFC3339Nano, q.Get("to"))
		if err != nil || to.After(now) {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid network end time")
		}
	}
	return to.Add(-d), to, nil
}
func containsID(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

func (t *Tx) sourceNetworkSnapshot(ctx context.Context, source Object, m Membership, from, to time.Time) (Object, error) {
	p, err := t.networkSourceAuthority(ctx, source, &m)
	if err != nil {
		return nil, err
	}
	rows, err := t.networkReceipts(ctx, Str(source, "id"))
	if err != nil {
		return nil, err
	}
	if len(rows) > networkintel.RecordLimit {
		return nil, ErrConflict
	}
	type entry struct {
		r       networkintel.Record
		receipt Object
	}
	all := []entry{}
	admitted := []entry{}
	for _, receipt := range rows {
		if Str(receipt, "state") != "accepted" && Str(receipt, "state") != "indexed" && receipt["acceptance_committed"] != true {
			continue
		}
		if Str(monitoringProfile(receipt, "network_record"), "profile_hash") != networkintel.Hash(p) {
			continue
		}
		r, e := networkReceiptRecord(receipt, source, p, t.now)
		if e != nil {
			return nil, e
		}
		if Str(receipt, "raw_sha256") != Str(receipt, "payload_sha256") {
			return nil, ErrConflict
		}
		admitted = append(admitted, entry{r, receipt})
		at, _ := time.Parse(time.RFC3339Nano, r.ObservedAt)
		if !at.Before(from) && !at.After(to) {
			all = append(all, entry{r, receipt})
		}
	}
	sort.Slice(all, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339Nano, all[i].r.ObservedAt)
		b, _ := time.Parse(time.RFC3339Nano, all[j].r.ObservedAt)
		if a.Equal(b) {
			return Str(all[i].receipt, "id") < Str(all[j].receipt, "id")
		}
		return a.After(b)
	})
	items, joins, findings := []Object{}, []Object{}, []Object{}
	selected := map[string]networkintel.Record{}
	for _, e := range all {
		if e.r.Kind == "conn" {
			key := e.r.Protocol + ":" + e.r.DstPort
			if _, exists := selected[key]; !exists && len(selected) < 50 {
				selected[key] = e.r
			}
		}
	}
	histories := map[string][]string{}
	for _, e := range admitted {
		key := e.r.Protocol + ":" + e.r.DstPort
		latest, ok := selected[key]
		if !ok || e.r.Kind != "conn" {
			continue
		}
		at, _ := time.Parse(time.RFC3339Nano, e.r.ObservedAt)
		latestAt, _ := time.Parse(time.RFC3339Nano, latest.ObservedAt)
		if at.Before(latestAt) {
			histories[key] = append(histories[key], e.r.Fields["orig_bytes"])
		}
	}
	bestCount := -1
	baseline := Object{"cohort_protocol": "", "cohort_destination_port": "", "comparison": networkintel.Compare(nil, "", p.SamplingStatus)}
	keys := []string{}
	for key := range selected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		r := selected[key]
		history := histories[key]
		if len(history) > bestCount {
			baseline = Object{"cohort_protocol": r.Protocol, "cohort_destination_port": r.DstPort, "comparison": networkintel.Compare(history, r.Fields["orig_bytes"], p.SamplingStatus), "selection_note": "Among up to 50 observed cohorts, choose the cohort with most earlier comparable records; latest selected-window record uses origin bytes only."}
			bestCount = len(history)
		}
	}
	coverage := Object{"state": "no_records_in_window", "mode": p.Mode, "declared_paths": p.Paths, "observed_asset_ids": p.Assets, "reported_capture_drops": "", "loss_state": "unknown", "latest_record_at": "", "health_record_at": "", "measurement_note": "Declared observation paths are not proof of packet visibility. Offline analysis is not live sensor health. Missing capture counters cannot establish zero loss."}
	if len(all) > 0 {
		coverage["latest_record_at"] = all[0].r.ObservedAt
		coverage["state"] = "records_in_window"
		at, _ := time.Parse(time.RFC3339Nano, all[0].r.ObservedAt)
		if t.now.Sub(at) > time.Duration(p.FreshnessSeconds)*time.Second {
			coverage["state"] = "stale_records"
		}
		if p.Mode == "offline" {
			coverage["state"] = "offline_analysis"
		}
	}
	// Only 50 returned records can join, keeping the pairwise search bounded.
	for i, e := range all {
		if e.r.Kind == "stats" && Str(coverage, "health_record_at") == "" {
			coverage["health_record_at"] = e.r.ObservedAt
			if drops, ok := e.r.Fields["capture_drops"]; ok {
				coverage["reported_capture_drops"] = drops
				coverage["loss_state"] = "reported_counter"
			}
		}
		if i >= 50 {
			continue
		}
		item := Object{"receipt_id": Str(e.receipt, "id"), "network_sha256": Str(e.receipt, "network_sha256"), "record": e.r}
		items = append(items, item)
		if e.r.Kind == "alert" {
			id := logEventID(t.WS, Str(source, "id"), "network-finding:"+Str(e.receipt, "id"))
			f, e2 := t.logGet(ctx, "detection", id)
			if e2 != nil {
				return nil, e2
			}
			if Str(f, "origin") != "network_point" || Str(f, "network_sha256") != Str(e.receipt, "network_sha256") {
				return nil, ErrConflict
			}
			// Re-evaluate every explicit incident link's current site/audience.
			f = Clone(f)
			links := []Object{}
			for _, link := range objectRows(f, "incident_links") {
				inc, e := t.Get(ctx, "incidents", Str(link, "incident_id"))
				if e == nil && visible(m, inc) && Str(inc, "site") == Str(source, "site") && (Str(link, "audience") != "restricted" || allowed(m, "configure")) {
					links = append(links, link)
				}
			}
			f["incident_links"] = links
			findings = append(findings, f)
		}
	}
	for i, a := range all[:min(50, len(all))] {
		for j, b := range all[:min(50, len(all))] {
			if i != j && networkintel.Joins(a.r, b.r, p) {
				joins = append(joins, Object{"connection_receipt": Str(a.receipt, "id"), "metadata_receipt": Str(b.receipt, "id"), "uid": a.r.UID, "kind": b.r.Kind})
				if len(joins) == 50 {
					break
				}
			}
		}
		if len(joins) == 50 {
			break
		}
	}
	return Object{"source_id": Str(source, "id"), "name": Str(source, "name"), "site": Str(source, "site"), "engine": Str(source, "source_type"), "profile": p, "profile_hash": networkintel.Hash(p), "from": Stamp(from), "to": Stamp(to), "coverage": coverage, "items": items, "joins": joins, "findings": findings, "baseline": baseline, "total": len(all), "retained_records": len(rows), "record_limit": networkintel.RecordLimit, "more_available": len(all) > 50, "measurement_note": "Reviewed source/run/asset mapping; metadata associations are not causality or restoration proof. Findings are owned point observations and have no automatic paging, blocking or availability effects."}, nil
}

func (s *Server) sourceNetworkEvidence(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		current, e := t.sharedViewMembership(r.Context(), p, true)
		if e != nil || !allowed(current, "read") {
			return ErrNotFound
		}
		m = current
		from, to, e := networkWindow(r, t.now)
		if e != nil {
			return e
		}
		source, e := t.logGet(r.Context(), "source", r.PathValue("id"))
		if e != nil {
			return e
		}
		result, e = t.sourceNetworkSnapshot(r.Context(), source, m, from, to)
		return e
	})
	if err != nil {
		if strings.Contains(err.Error(), "invalid") {
			problem(w, 400, "invalid_query", err.Error())
		} else {
			failure(w, err)
		}
		return
	}
	respond(w, 200, result)
}

func (t *Tx) networkFlowSources(ctx context.Context) ([]Object, error) {
	out := []Object{}
	if t.sql != nil {
		rows, e := t.sql.Query(ctx, `SELECT data FROM connectors WHERE workspace_id=$1 AND data#>>'{collector_config,template}'='flow_ipfix' ORDER BY id LIMIT 21`, t.WS)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var b []byte
			var o Object
			if e = rows.Scan(&b); e != nil {
				return nil, e
			}
			if e = json.Unmarshal(b, &o); e != nil {
				return nil, e
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	for _, o := range t.mem.Rows[t.WS]["connectors"] {
		if Str(monitoringProfile(o, "collector_config"), "template") == "flow_ipfix" {
			out = append(out, Clone(o))
			if len(out) > 20 {
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	return out, nil
}
func (s *Server) responseNetwork(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var out Object
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		current, e := t.sharedViewMembership(ctx, p, true)
		if e != nil || !allowed(current, "read") {
			return ErrNotFound
		}
		m = current
		kind, id := r.PathValue("kind"), r.PathValue("id")
		if kind != "alerts" && kind != "incidents" {
			return ErrNotFound
		}
		row, e := t.Get(ctx, kind, id)
		if e != nil || !visible(m, row) {
			return ErrNotFound
		}
		from, to, e := networkWindow(r, t.now)
		if e != nil {
			return e
		}
		ids := []string{}
		groups := Object{}
		if kind == "alerts" {
			ids = append(ids, Str(row, "asset_id"))
		} else {
			group, e := t.responseRows(ctx, "alerts", "r.id::text=(SELECT i.data->>'alert_id' FROM incidents i WHERE i.workspace_id=$1 AND i.id::text=$4) OR "+responseLinkPredicate("$4", "r.id::text"), id, m, func(v Object) bool {
				return Str(v, "id") == Str(row, "alert_id") || t.responseLinked(ctx, id, Str(v, "id"), m)
			})
			if e != nil {
				return e
			}
			groups["alerts"] = group
			for _, a := range objectRows(group, "items") {
				ids = append(ids, Str(a, "asset_id"))
			}
		}
		assets := []Object{}
		assetIDs := []string{}
		moreAssets := false
		for _, id := range ids {
			if id == "" || containsID(assetIDs, id) {
				continue
			}
			a, e := t.Get(ctx, "assets", id)
			if e == ErrNotFound {
				continue
			}
			if e != nil {
				return e
			}
			if !visible(m, a) || Str(a, "site") != Str(row, "site") {
				continue
			}
			if len(assets) == 5 {
				moreAssets = true
				continue
			}
			assets = append(assets, Object{"id": id, "name": Str(a, "name"), "site": Str(a, "site")})
			assetIDs = append(assetIDs, id)
		}
		flows, sensors, probes := []Object{}, []Object{}, []Object{}
		flowSources, e := t.networkFlowSources(ctx)
		if e != nil {
			return e
		}
		for _, source := range flowSources[:min(20, len(flowSources))] {
			def := monitoringProfile(source, "collector_config")
			mapped, e := flowMappedAssets(monitoringProfile(def, "settings"))
			if e != nil {
				return e
			}
			mapped = append(mapped, Str(def, "asset_id"))
			match := false
			for _, a := range assetIDs {
				if containsID(mapped, a) {
					match = true
				}
			}
			if !match || !visible(m, source) {
				continue
			}
			if e = t.flowMappingAuthority(ctx, monitoringProfile(def, "settings"), Str(source, "site"), m); e != nil {
				continue
			}
			valid := true
			for _, field := range []string{"requested_by", "approved_by"} {
				member, e := t.sharedViewMembership(ctx, Principal{ID: Str(def, field)}, false)
				if e != nil || !allowed(member, "configure") || !visible(member, source) || t.flowMappingAuthority(ctx, monitoringProfile(def, "settings"), Str(source, "site"), member) != nil {
					valid = false
				}
			}
			if !valid {
				continue
			}
			snap, e := t.flowSnapshot(ctx, Str(source, "id"), m, from, to, "source", url.Values{})
			if e == ErrNotFound {
				continue
			}
			if e != nil {
				return e
			}
			snap["declared_observed_asset_ids"] = mapped
			flows = append(flows, snap)
		}
		sources, e := t.networkSources(ctx)
		if e != nil {
			return e
		}
		for _, source := range sources[:min(20, len(sources))] {
			profile, e := sourceNetworkProfile(source)
			if e != nil {
				continue
			}
			match := false
			for _, a := range assetIDs {
				if containsID(profile.Assets, a) {
					match = true
				}
			}
			if !match {
				continue
			}
			snap, e := t.sourceNetworkSnapshot(ctx, source, m, from, to)
			if e == ErrNotFound {
				continue
			}
			if e != nil {
				return e
			}
			sensors = append(sensors, snap)
		}
		// Retained stage history, bounded at 100 receipts per asset. Source clocks
		// select the shared interval; admission-order truncation stays explicit.
		for _, a := range assets {
			asset, e := t.Get(ctx, "assets", Str(a, "id"))
			if e != nil {
				return e
			}
			source, e := t.Get(ctx, "connectors", Str(asset, "connector_id"))
			if e == ErrNotFound {
				continue
			}
			if e != nil {
				return e
			}
			def := monitoringProfile(source, "collector_config")
			if !visible(m, source) || Str(def, "template") != "probe_service" {
				continue
			}
			_, _, _, e = t.collectorApprovedBinding(ctx, Str(source, "id"))
			if e == ErrNotFound || e == ErrConflict {
				continue
			}
			if e != nil {
				return e
			}
			h, e := t.coverageHistoryPage(ctx, Str(a, "id"), m, "", "", 100)
			if e != nil {
				return e
			}
			stages := []Object{}
			for _, entry := range objectRows(h, "items") {
				at, e := time.Parse(time.RFC3339Nano, Str(entry, "sampled_at"))
				diagnostic := monitoringProfile(entry, "diagnostic")
				if e == nil && !at.Before(from) && !at.After(to) && diagnostic != nil && Str(entry, "collector_definition_hash") == Str(def, "definition_hash") && serviceProbeEvidenceValid(diagnostic, def, at) {
					stages = append(stages, entry)
				}
			}
			probes = append(probes, Object{"asset_id": Str(a, "id"), "items": stages, "more_history_available": Str(h, "next_cursor") != ""})
		}
		out = Object{"workspace_id": m.ID, "record_id": id, "record_version": Num(row, "version"), "kind": kind, "as_of": Stamp(t.now), "from": Stamp(from), "to": Stamp(to), "assets": assets, "flows": flows, "sensors": sensors, "service_history": probes, "more_available": moreAssets || len(flowSources) > 20 || len(sources) > 20 || monitoringProfile(groups, "alerts")["more_available"] == true, "measurement_note": "Common source-clock interval for currently authorized related assets. Explicit reviewed observation mappings are declarations, not proven transaction identity. Missing evidence never proves zero traffic, recovery or complete visibility."}
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "invalid") {
			problem(w, 400, "invalid_query", err.Error())
		} else {
			failure(w, err)
		}
		return
	}
	respond(w, 200, out)
}
