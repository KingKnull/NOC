package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

var catalogFields = []string{"technical_owner_id", "business_owner_id", "support_hours", "timezone", "criticality", "description", "impact_definitions_json", "urgency_definitions_json", "priority_matrix_json", "review_due_at", "reason"}
var priorityLevels = []string{"high", "medium", "low"}

func strictStrings(decoder *json.Decoder, fields []string, max int) (Object, error) {
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, fmt.Errorf("invalid policy object")
	}
	known := map[string]bool{}
	for _, key := range fields {
		known[key] = true
	}
	out := Object{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("invalid policy object")
		}
		key, ok := token.(string)
		if !ok || !known[key] {
			return nil, fmt.Errorf("invalid policy field")
		}
		if _, found := out[key]; found {
			return nil, fmt.Errorf("invalid duplicate policy field")
		}
		var value string
		if decoder.Decode(&value) != nil || strings.TrimSpace(value) == "" || len(value) > max || strings.ContainsRune(value, 0) {
			return nil, fmt.Errorf("invalid policy value")
		}
		out[key] = strings.TrimSpace(value)
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') || len(out) != len(fields) {
		return nil, fmt.Errorf("invalid incomplete policy object")
	}
	return out, nil
}
func policyEOF(decoder *json.Decoder) bool { var value any; return decoder.Decode(&value) == io.EOF }
func parsePriorityDimensions(text string) (Object, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	result, err := strictStrings(decoder, priorityLevels, 1600)
	if err != nil {
		return nil, err
	}
	if !policyEOF(decoder) {
		return nil, fmt.Errorf("invalid trailing policy content")
	}
	return result, nil
}
func parsePriorityMatrix(text string) ([]Object, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('[') {
		return nil, fmt.Errorf("invalid priority matrix")
	}
	rows := []Object{}
	seen := map[string]int{}
	for decoder.More() {
		if len(rows) >= 9 {
			return nil, fmt.Errorf("invalid priority matrix size")
		}
		row, err := strictStrings(decoder, []string{"impact", "urgency", "priority"}, 16)
		if err != nil {
			return nil, err
		}
		impact, urgency, priority := Str(row, "impact"), Str(row, "urgency"), Str(row, "priority")
		key := impact + ":" + urgency
		if !levelValid(impact) || !levelValid(urgency) || len(priority) != 2 || priority[0] != 'P' || priority[1] < '1' || priority[1] > '4' || seen[key] != 0 {
			return nil, fmt.Errorf("invalid priority matrix cell")
		}
		seen[key] = int(priority[1] - '0')
		rows = append(rows, row)
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim(']') || len(rows) != 9 || !policyEOF(decoder) {
		return nil, fmt.Errorf("invalid incomplete priority matrix")
	}
	for i, impact := range priorityLevels {
		for j, urgency := range priorityLevels {
			rank := seen[impact+":"+urgency]
			if i < 2 && rank > seen[priorityLevels[i+1]+":"+urgency] || j < 2 && rank > seen[impact+":"+priorityLevels[j+1]] {
				return nil, fmt.Errorf("invalid priority matrix; increasing impact or urgency cannot reduce priority")
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return Str(rows[i], "impact")+Str(rows[i], "urgency") < Str(rows[j], "impact")+Str(rows[j], "urgency")
	})
	return rows, nil
}
func levelValid(level string) bool          { return level == "high" || level == "medium" || level == "low" }
func catalogSnapshot(service Object) Object { return monitoringProfile(service, "service_catalog") }
func catalogQualified(catalog Object, now time.Time) bool {
	definition := monitoringProfile(catalog, "definition")
	due, err := time.Parse(time.RFC3339Nano, Str(definition, "review_due_at"))
	return Str(catalog, "state") == "approved" && err == nil && now.Before(due) && Str(catalog, "definition_hash") == HashToken(string(Marshal(definition)))
}
func serviceManageable(m Membership, service Object) bool {
	return visible(m, service) && (Str(service, "site") != "" || len(m.Sites) == 0)
}
func (t *Tx) catalogOwners(ctx context.Context, service, definition Object) (Object, Object, error) {
	technical, err := t.PagingMember(ctx, Str(definition, "technical_owner_id"), Str(service, "site"))
	if err != nil {
		return nil, nil, err
	}
	business, err := t.PagingMember(ctx, Str(definition, "business_owner_id"), Str(service, "site"))
	if err != nil {
		return nil, nil, err
	}
	if !allowed(Membership{Role: Str(business, "role")}, "approve") {
		return nil, nil, fmt.Errorf("invalid business owner; select an authorized lead or administrator")
	}
	return technical, business, nil
}
func (t *Tx) recordCatalog(ctx context.Context, service Object, p Principal, kind string, catalog Object) error {
	entry := Object{"id": ID(), "service_id": Str(service, "id"), "service_version": Num(service, "version") + 1, "kind": kind, "site": Str(service, "site"), "actor_id": p.ID, "actor": p.Name, "at": Stamp(t.now), "catalog": Clone(catalog)}
	if t.sql != nil {
		_, err := t.sql.Exec(ctx, "INSERT INTO service_catalog_entries(workspace_id,id,service_id,service_version,data) VALUES($1,$2,$3,$4,$5)", t.WS, Str(entry, "id"), Str(service, "id"), Num(entry, "service_version"), Marshal(entry))
		if err != nil {
			return err
		}
	} else {
		if t.mem.ServiceCatalogEntries == nil {
			t.mem.ServiceCatalogEntries = map[string][]Object{}
		}
		t.mem.ServiceCatalogEntries[t.WS] = append(t.mem.ServiceCatalogEntries[t.WS], Clone(entry))
	}
	return t.Audit(ctx, p.Name, "service.catalog_"+kind, Str(service, "id"), Object{"revision": Num(catalog, "revision"), "definition_hash": Str(catalog, "definition_hash"), "business_owner_id": Str(monitoringProfile(catalog, "definition"), "business_owner_id")})
}
func (t *Tx) applyCatalogAction(ctx context.Context, service Object, p Principal, m Membership, action string, body Object) error {
	if !serviceManageable(m, service) {
		return ErrNotFound
	}
	switch action {
	case "catalog-propose":
		if err := required(body, "technical_owner_id", "business_owner_id", "support_hours", "timezone", "criticality", "impact_definitions_json", "urgency_definitions_json", "priority_matrix_json", "review_due_at", "reason"); err != nil {
			return err
		}
		for key, max := range map[string]int{"support_hours": 1000, "timezone": 128, "description": 4000, "reason": 4000} {
			if len(Str(body, key)) > max || strings.ContainsRune(Str(body, key), 0) {
				return fmt.Errorf("invalid catalogue field %s", key)
			}
		}
		if Str(body, "criticality") != "critical" && Str(body, "criticality") != "high" && Str(body, "criticality") != "medium" && Str(body, "criticality") != "low" {
			return fmt.Errorf("invalid service criticality")
		}
		if _, err := time.LoadLocation(Str(body, "timezone")); err != nil || Str(body, "timezone") == "Local" {
			return fmt.Errorf("invalid IANA support timezone")
		}
		due, err := time.Parse(time.RFC3339Nano, Str(body, "review_due_at"))
		if err != nil || !due.After(t.now) || due.After(t.now.Add(366*24*time.Hour)) {
			return fmt.Errorf("invalid catalogue review deadline")
		}
		impact, err := parsePriorityDimensions(Str(body, "impact_definitions_json"))
		if err != nil {
			return err
		}
		urgency, err := parsePriorityDimensions(Str(body, "urgency_definitions_json"))
		if err != nil {
			return err
		}
		matrix, err := parsePriorityMatrix(Str(body, "priority_matrix_json"))
		if err != nil {
			return err
		}
		definition := Object{"technical_owner_id": Str(body, "technical_owner_id"), "business_owner_id": Str(body, "business_owner_id"), "support_hours": Str(body, "support_hours"), "timezone": Str(body, "timezone"), "criticality": Str(body, "criticality"), "description": Str(body, "description"), "impact_definitions": impact, "urgency_definitions": urgency, "priority_matrix": matrix, "review_due_at": Stamp(due)}
		technical, business, err := t.catalogOwners(ctx, service, definition)
		if err != nil {
			return err
		}
		definition["technical_owner"], definition["business_owner"] = Str(technical, "name"), Str(business, "name")
		definition = Clone(definition)
		if Num(service, "catalog_sequence") >= 5000 {
			return fmt.Errorf("invalid catalogue revision capacity")
		}
		catalog := Object{"revision": Num(service, "catalog_sequence") + 1, "definition": definition, "definition_hash": HashToken(string(Marshal(definition))), "state": "proposed", "requested_by": p.ID, "requester": p.Name, "requested_at": Stamp(t.now), "reason": Str(body, "reason")}
		service["catalog_candidate"], service["catalog_sequence"] = catalog, Num(catalog, "revision")
		return t.recordCatalog(ctx, service, p, "proposed", catalog)
	case "catalog-approve":
		catalog := monitoringProfile(service, "catalog_candidate")
		if len(catalog) == 0 {
			return ErrConflict
		}
		if Str(catalog, "requested_by") == p.ID {
			return ErrSeparation
		}
		definition := monitoringProfile(catalog, "definition")
		if p.ID != Str(definition, "business_owner_id") {
			return ErrNotFound
		}
		if _, _, err := t.catalogOwners(ctx, service, definition); err != nil {
			return err
		}
		catalog = Clone(catalog)
		catalog["state"] = "approved"
		if !catalogQualified(catalog, t.now) {
			return ErrConflict
		}
		catalog["approved_by"], catalog["approved_at"] = p.ID, Stamp(t.now)
		service["service_catalog"] = catalog
		delete(service, "catalog_candidate")
		service["owner"], service["criticality"], service["description"] = definition["technical_owner"], definition["criticality"], definition["description"]
		return t.recordCatalog(ctx, service, p, "approved", catalog)
	case "catalog-retire":
		catalog := catalogSnapshot(service)
		if Str(catalog, "state") != "approved" {
			return ErrConflict
		}
		if required(body, "reason") != nil || len(Str(body, "reason")) > 4000 {
			return fmt.Errorf("invalid catalogue retirement reason")
		}
		catalog = Clone(catalog)
		catalog["state"], catalog["retirement_reason"], catalog["retired_by"], catalog["retired_at"] = "retired", Str(body, "reason"), p.ID, Stamp(t.now)
		service["service_catalog"] = catalog
		return t.recordCatalog(ctx, service, p, "retired", catalog)
	}
	return ErrNotFound
}

func (t *Tx) serviceLinkReadAuthority(ctx context.Context, m Membership, link Object) (Object, Object, error) {
	asset, err := t.Get(ctx, "assets", Str(link, "asset_id"))
	if err != nil {
		return nil, nil, err
	}
	service, err := t.Get(ctx, "services", Str(link, "service_id"))
	if err != nil {
		return nil, nil, err
	}
	if !visible(m, asset) || !visible(m, service) {
		return nil, nil, ErrNotFound
	}
	return asset, service, nil
}
func (t *Tx) serviceLinkAuthority(ctx context.Context, m Membership, link Object) (Object, Object, error) {
	asset, service, err := t.serviceLinkReadAuthority(ctx, m, link)
	if err != nil {
		return nil, nil, err
	}
	if Str(service, "site") != "" && Str(asset, "site") != Str(service, "site") {
		return nil, nil, ErrConflict
	}
	return asset, service, nil
}
func (t *Tx) createServiceLink(ctx context.Context, p Principal, m Membership, body Object) (Object, error) {
	fields, err := cleanFields(body, "asset_id", "service_id", "reason")
	if err != nil {
		return nil, err
	}
	if err = required(fields, "asset_id", "service_id", "reason"); err != nil {
		return nil, err
	}
	if len(Str(fields, "reason")) > 4000 || strings.ContainsRune(Str(fields, "reason"), 0) {
		return nil, fmt.Errorf("invalid relationship reason")
	}
	asset, service, err := t.serviceLinkAuthority(ctx, m, fields)
	if err != nil {
		return nil, err
	}
	if _, err = t.serviceLinkPair(ctx, Str(asset, "id"), Str(service, "id"), "approved"); err == nil {
		return nil, ErrConflict
	} else if err != ErrNotFound {
		return nil, err
	}
	if _, err = t.serviceLinkPair(ctx, Str(asset, "id"), Str(service, "id"), "proposed"); err == nil {
		return nil, ErrConflict
	} else if err != ErrNotFound {
		return nil, err
	}
	live := int64(0)
	if t.sql != nil {
		if err = t.sql.QueryRow(ctx, "SELECT count(*) FROM asset_service_links WHERE workspace_id=$1 AND asset_id=$2 AND data->>'state' IN ('proposed','approved')", t.WS, Str(asset, "id")).Scan(&live); err != nil {
			return nil, err
		}
	} else {
		for _, link := range t.mem.Rows[t.WS]["asset_service_links"] {
			if Str(link, "asset_id") == Str(asset, "id") && Str(link, "state") != "retired" {
				live++
			}
		}
	}
	if live >= 32 {
		return nil, fmt.Errorf("invalid relationship budget; maximum 32 live links per asset")
	}
	return NewObject(t.now, Object{"record_type": "asset_service_link", "asset_id": Str(asset, "id"), "service_id": Str(service, "id"), "asset_name": Str(asset, "name"), "service_name": Str(service, "name"), "name": Str(asset, "name") + " → " + Str(service, "name"), "site": Str(asset, "site"), "state": "proposed", "reason": Str(fields, "reason"), "requested_by": p.ID, "requester": p.Name}), nil
}

func (t *Tx) serviceLinkPair(ctx context.Context, asset, service, state string) (Object, error) {
	if t.sql == nil {
		return t.Find(ctx, "asset_service_links", Object{"asset_id": asset, "service_id": service, "state": state})
	}
	var raw []byte
	err := t.sql.QueryRow(ctx, "SELECT data FROM asset_service_links WHERE workspace_id=$1 AND asset_id=$2 AND service_id=$3 AND data->>'state' IN ('proposed','approved') AND data->>'state'=$4", t.WS, asset, service, state).Scan(&raw)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var link Object
	err = json.Unmarshal(raw, &link)
	return link, err
}
func (t *Tx) applyServiceLink(ctx context.Context, link Object, p Principal, m Membership, action string, body Object) error {
	if _, _, err := t.serviceLinkReadAuthority(ctx, m, link); err != nil {
		return err
	}
	switch action {
	case "approve":
		if Str(link, "state") != "proposed" {
			return ErrConflict
		}
		if Str(link, "requested_by") == p.ID {
			return ErrSeparation
		}
		if _, _, err := t.serviceLinkAuthority(ctx, m, link); err != nil {
			return err
		}
		link["state"], link["approved_by"], link["approved_at"] = "approved", p.ID, Stamp(t.now)
	case "retire":
		if Str(link, "state") == "retired" {
			return ErrConflict
		}
		if required(body, "reason") != nil || len(Str(body, "reason")) > 4000 || strings.ContainsRune(Str(body, "reason"), 0) {
			return fmt.Errorf("invalid relationship retirement reason")
		}
		link["state"], link["retired_by"], link["retired_at"], link["retirement_reason"] = "retired", p.ID, Stamp(t.now), Str(body, "reason")
	default:
		return ErrNotFound
	}
	return nil
}

func (t *Tx) priorityServiceAuthority(ctx context.Context, incident Object, m Membership, body Object) (Object, error) {
	service, err := t.Get(ctx, "services", Str(body, "service_id"))
	if err != nil {
		return nil, err
	}
	if !visible(m, service) || Str(service, "site") != "" && Str(service, "site") != Str(incident, "site") {
		return nil, ErrNotFound
	}
	if id := Str(incident, "alert_id"); id != "" {
		alert, err := t.Get(ctx, "alerts", id)
		if err != nil {
			return nil, err
		}
		if !visible(m, alert) {
			return nil, ErrNotFound
		}
		link, err := t.serviceLinkPair(ctx, Str(alert, "asset_id"), Str(service, "id"), "approved")
		if err != nil {
			return nil, err
		}
		if !visible(m, link) {
			return nil, ErrNotFound
		}
		if _, _, err = t.serviceLinkAuthority(ctx, m, link); err != nil {
			return nil, err
		}
	}
	return service, nil
}
func (t *Tx) assessIncidentPriority(ctx context.Context, incident Object, p Principal, m Membership, body Object) error {
	if err := required(body, "service_id", "catalog_revision", "catalog_definition_hash", "impact", "urgency", "evidence"); err != nil {
		return err
	}
	if len(Str(body, "evidence")) > 4000 || strings.ContainsRune(Str(body, "evidence"), 0) || !levelValid(Str(body, "impact")) || !levelValid(Str(body, "urgency")) {
		return fmt.Errorf("invalid impact/urgency assessment")
	}
	if Str(incident, "state") == "closed" || Str(incident, "state") == "resolved" {
		return ErrConflict
	}
	service, err := t.priorityServiceAuthority(ctx, incident, m, body)
	if err != nil {
		return err
	}
	catalog := catalogSnapshot(service)
	if !catalogQualified(catalog, t.now) || strconv.FormatInt(Num(catalog, "revision"), 10) != Str(body, "catalog_revision") || Str(catalog, "definition_hash") != Str(body, "catalog_definition_hash") {
		return ErrConflict
	}
	definition := monitoringProfile(catalog, "definition")
	if _, _, err = t.catalogOwners(ctx, service, definition); err != nil {
		return err
	}
	rows, err := parsePriorityMatrix(string(Marshal(definition["priority_matrix"])))
	if err != nil {
		return err
	}
	priority := ""
	for _, row := range rows {
		if Str(row, "impact") == Str(body, "impact") && Str(row, "urgency") == Str(body, "urgency") {
			priority = Str(row, "priority")
		}
	}
	if priority == "" {
		return ErrConflict
	}
	assessment := Object{"service_id": Str(service, "id"), "service_name": Str(service, "name"), "catalog_revision": Num(catalog, "revision"), "catalog_definition_hash": Str(catalog, "definition_hash"), "impact": Str(body, "impact"), "urgency": Str(body, "urgency"), "priority": priority, "evidence": Str(body, "evidence"), "assessed_by": p.ID, "assessor": p.Name, "assessed_at": Stamp(t.now)}
	previous := Object{"priority": incident["priority"], "service": incident["service"], "assessment": incident["priority_assessment"]}
	incident["priority"], incident["service"], incident["priority_assessment"] = priority, Str(service, "name"), assessment
	timeline, _ := incident["timeline"].([]any)
	incident["timeline"] = append(timeline, Object{"action": "Priority assessed as " + priority, "author": p.Name, "at": Stamp(t.now), "assessment": Clone(assessment)})
	return t.Audit(ctx, p.Name, "incident.priority_assessed", Str(incident, "id"), Object{"previous": previous, "assessment": assessment})
}

func (s *Server) serviceRelationships(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	parent := "assets"
	if strings.HasSuffix(r.Pattern, "/components") {
		parent = "services"
	}
	limit := 50
	if text := r.URL.Query().Get("limit"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > 100 {
			problem(w, 400, "invalid_request", "Relationship limit must be 1–100.")
			return
		}
		limit = n
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		record, err := t.Get(r.Context(), parent, r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, record) {
			return ErrNotFound
		}
		options := PageOptions{Limit: limit, Cursor: r.URL.Query().Get("cursor"), AllowedSites: m.Sites}
		if parent == "assets" {
			options.AssetID = Str(record, "id")
		} else {
			options.ServiceID = Str(record, "id")
		}
		page, err := t.Page(r.Context(), "asset_service_links", options)
		if err != nil {
			return err
		}
		rows := []Object{}
		for _, link := range page.Items {
			asset, service, err := t.serviceLinkReadAuthority(r.Context(), m, link)
			if err == ErrNotFound {
				continue
			}
			if err != nil {
				return err
			}
			row := Clone(link)
			component := s.present(t, "assets", asset, m)
			row["component"] = Object{"id": component["id"], "name": component["name"], "state": component["state"], "last_seen": component["last_seen"], "site": component["site"], "freshness": component["freshness"], "observed_state": component["observed_state"]}
			row["service_name"] = Str(service, "name")
			row["scope_conflict"] = Str(service, "site") != "" && Str(service, "site") != Str(asset, "site")
			row["catalog_qualification_current"] = catalogQualified(catalogSnapshot(service), t.now)
			rows = append(rows, row)
		}
		result = Object{"as_of": Stamp(t.now), "items": rows, "next_cursor": page.NextCursor, "scope_limited": len(m.Sites) > 0, "definition": "Approved links identify potentially affected components. Component observations do not establish service availability, redundancy or business impact."}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) serviceCatalogHistory(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	before := int64(0)
	if text := r.URL.Query().Get("before_version"); text != "" {
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil || n < 1 {
			problem(w, 400, "invalid_request", "Invalid catalogue history cursor.")
			return
		}
		before = n
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		service, err := t.Get(r.Context(), "services", r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, service) {
			return ErrNotFound
		}
		entries := []Object{}
		sites := m.Sites
		if sites == nil {
			sites = []string{}
		}
		if t.sql != nil {
			rows, err := t.sql.Query(r.Context(), "SELECT data FROM service_catalog_entries WHERE workspace_id=$1 AND service_id=$2 AND ($3=0 OR service_version<$3) AND (cardinality($4::text[])=0 OR data->>'site'=ANY($4::text[]) OR coalesce(data->>'site','')='') ORDER BY service_version DESC LIMIT 51", t.WS, Str(service, "id"), before, sites)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var raw []byte
				if err = rows.Scan(&raw); err != nil {
					return err
				}
				var entry Object
				if err = json.Unmarshal(raw, &entry); err != nil {
					return err
				}
				entries = append(entries, entry)
			}
			if err = rows.Err(); err != nil {
				return err
			}
		} else {
			for _, entry := range t.mem.ServiceCatalogEntries[t.WS] {
				if Str(entry, "service_id") == Str(service, "id") && (before == 0 || Num(entry, "service_version") < before) {
					entries = append(entries, Clone(entry))
				}
			}
			sort.Slice(entries, func(i, j int) bool { return Num(entries[i], "service_version") > Num(entries[j], "service_version") })
		}
		// A shared service is readable; old site-scoped history still follows its
		// original scope and is not promoted to shared knowledge by a later move.
		visibleEntries := []Object{}
		for _, entry := range entries {
			scope := Clone(entry)
			scope["record_type"] = "service"
			if visible(m, scope) {
				visibleEntries = append(visibleEntries, entry)
			}
		}
		next := int64(0)
		if len(visibleEntries) > 50 {
			visibleEntries = visibleEntries[:50]
			next = Num(visibleEntries[49], "service_version")
		}
		result = Object{"as_of": Stamp(t.now), "items": visibleEntries, "next_before_version": next}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}
