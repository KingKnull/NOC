package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func queryEvidenceFixture() (Object, map[string]string, time.Time, time.Time) {
	start := time.Date(2026, 11, 12, 12, 0, 0, 123000000, time.UTC)
	end := start.Add(time.Hour)
	scope := map[string]string{"workspace_id": "workspace-a", "connector_id": "collector-a", "asset_id": "asset-a", "site": "Tripoli DC"}
	labels := Object{"__name__": "telegraf_cpu_usage_idle", "cpu": "cpu-total"}
	for key, value := range scope {
		labels[key] = value
	}
	series := Object{"metric": labels, "values": []any{[]any{float64(start.UnixMilli()) / 1000, "0"}, []any{float64(end.UnixMilli()) / 1000, "75.25"}}}
	return Object{"status": "success", "data": Object{"resultType": "matrix", "result": []any{series}}}, scope, start, end
}

func TestCollectorQueryEvidenceRejectsMalformedAndForeignResults(t *testing.T) {
	cases := map[string]func(Object){
		"missing data":      func(o Object) { delete(o, "data") },
		"null data":         func(o Object) { o["data"] = nil },
		"unsuccessful":      func(o Object) { o["status"] = "error" },
		"partial":           func(o Object) { o["isPartial"] = true },
		"warning":           func(o Object) { o["warnings"] = []string{"partial result from unavailable shard"} },
		"unknown envelope":  func(o Object) { o["untrusted"] = "store-secret" },
		"wrong result type": func(o Object) { o["data"].(Object)["resultType"] = "vector" },
		"null result":       func(o Object) { o["data"].(Object)["result"] = nil },
		"missing result":    func(o Object) { delete(o["data"].(Object), "result") },
	}
	seriesCases := map[string]func(Object){
		"missing metric":      func(o Object) { delete(o, "metric") },
		"missing scope":       func(o Object) { delete(o["metric"].(Object), "site") },
		"foreign workspace":   func(o Object) { o["metric"].(Object)["workspace_id"] = "workspace-b" },
		"foreign connector":   func(o Object) { o["metric"].(Object)["connector_id"] = "collector-b" },
		"foreign asset":       func(o Object) { o["metric"].(Object)["asset_id"] = "asset-b" },
		"foreign site":        func(o Object) { o["metric"].(Object)["site"] = "Benghazi" },
		"wrong metric":        func(o Object) { o["metric"].(Object)["__name__"] = "telegraf_mem_used" },
		"unapproved label":    func(o Object) { o["metric"].(Object)["store_password"] = "store-secret" },
		"null resource label": func(o Object) { o["metric"].(Object)["cpu"] = nil },
		"nonstring label":     func(o Object) { o["metric"].(Object)["cpu"] = 0 },
		"oversized label":     func(o Object) { o["metric"].(Object)["cpu"] = strings.Repeat("x", 257) },
		"control label":       func(o Object) { o["metric"].(Object)["cpu"] = "cpu\nsecret" },
		"null values":         func(o Object) { o["values"] = nil },
		"empty values":        func(o Object) { o["values"] = []any{} },
		"short point":         func(o Object) { o["values"].([]any)[0] = []any{1794484800.123} },
		"extra point field":   func(o Object) { o["values"].([]any)[0] = []any{1794484800.123, "0", "secret"} },
		"null timestamp":      func(o Object) { o["values"].([]any)[0].([]any)[0] = nil },
		"string timestamp":    func(o Object) { o["values"].([]any)[0].([]any)[0] = "1794484800.123" },
		"old timestamp":       func(o Object) { o["values"].([]any)[0].([]any)[0] = 1 },
		"future timestamp":    func(o Object) { o["values"].([]any)[1].([]any)[0] = 9999999999 },
		"numeric value":       func(o Object) { o["values"].([]any)[0].([]any)[1] = 0 },
		"null value":          func(o Object) { o["values"].([]any)[0].([]any)[1] = nil },
		"NaN":                 func(o Object) { o["values"].([]any)[0].([]any)[1] = "NaN" },
		"infinity":            func(o Object) { o["values"].([]any)[0].([]any)[1] = "+Inf" },
		"non-numeric":         func(o Object) { o["values"].([]any)[0].([]any)[1] = "unknown" },
		"unordered":           func(o Object) { points := o["values"].([]any); points[0], points[1] = points[1], points[0] },
		"duplicate point":     func(o Object) { points := o["values"].([]any); points[1] = points[0] },
		"point budget": func(o Object) {
			point := o["values"].([]any)[0]
			points := []any{}
			for range 62 {
				points = append(points, point)
			}
			o["values"] = points
		},
	}
	for name, change := range seriesCases {
		cases[name] = func(o Object) { change(o["data"].(Object)["result"].([]any)[0].(Object)) }
	}
	cases["duplicate series"] = func(o Object) {
		data := o["data"].(Object)
		first := data["result"].([]any)[0]
		data["result"] = []any{first, first}
	}
	cases["series budget"] = func(o Object) {
		data := o["data"].(Object)
		first := data["result"].([]any)[0]
		rows := []any{}
		for range maxTelemetryQuerySeries + 1 {
			rows = append(rows, first)
		}
		data["result"] = rows
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			body, scope, start, end := queryEvidenceFixture()
			change(body)
			result, err := collectorQueryEvidence(Marshal(body), "telegraf_cpu_usage_idle", scope, start, end, 60)
			if err == nil || result != nil || strings.Contains(err.Error(), "secret") {
				t.Fatal("invalid store evidence exported", string(result), err)
			}
		})
	}
	good, scope, start, end := queryEvidenceFixture()
	for _, raw := range []string{
		strings.Replace(string(Marshal(good)), `"workspace_id":"workspace-a"`, `"workspace_id":"workspace-b","workspace_id":"workspace-a"`, 1),
		strings.Replace(string(Marshal(good)), `"status":"success"`, `"status":"error","status":"success"`, 1),
		strings.Replace(string(Marshal(good)), `"status":"success"`, `"status":"error","Status":"success"`, 1),
		strings.Replace(string(Marshal(good)), `"status":"success"`, `"status":"success","isPartial":true,"IsPartial":false`, 1),
		strings.Replace(string(Marshal(good)), `"resultType":"matrix"`, `"resultType":"vector","ResultType":"matrix"`, 1),
		string(Marshal(good)) + `{}`,
		strings.Repeat(" ", maxTelemetryQueryBytes) + string(Marshal(good)),
	} {
		if result, err := collectorQueryEvidence(json.RawMessage(raw), "telegraf_cpu_usage_idle", scope, start, end, 60); err == nil || result != nil {
			t.Fatal("ambiguous or oversized JSON exported")
		}
	}
}

func TestCollectorQueryEvidencePreservesZeroAndAbsence(t *testing.T) {
	body, scope, start, end := queryEvidenceFixture()
	body["stats"] = Object{"secret_store_query": "store-secret"}
	body["infos"] = []string{"store-secret"}
	result, err := collectorQueryEvidence(Marshal(body), "telegraf_cpu_usage_idle", scope, start, end, 60)
	if err != nil || strings.Contains(string(result), "secret") || !strings.Contains(string(result), `"0"`) {
		t.Fatal("valid zero lost or store metadata leaked", string(result), err)
	}
	body["data"].(Object)["result"] = []any{}
	result, err = collectorQueryEvidence(Marshal(body), "telegraf_cpu_usage_idle", scope, start, end, 60)
	if err != nil || !strings.Contains(string(result), `"result":[]`) || strings.Contains(string(result), `"values"`) {
		t.Fatal("absent data became a synthetic measurement", string(result), err)
	}
}

func TestCollectorQueryEvidenceAcceptsDeclaredBudgetBoundary(t *testing.T) {
	body, scope, start, end := queryEvidenceFixture()
	rows := []any{}
	for index := range maxTelemetryQuerySeries {
		labels := Object{"__name__": "telegraf_cpu_usage_idle", "cpu": fmt.Sprint(index)}
		for key, value := range scope {
			labels[key] = value
		}
		points := []any{}
		for minute := range 61 {
			points = append(points, []any{float64(start.Add(time.Duration(minute)*time.Minute).UnixMilli()) / 1000, "0"})
		}
		rows = append(rows, Object{"metric": labels, "values": points})
	}
	body["data"].(Object)["result"] = rows
	result, err := collectorQueryEvidence(Marshal(body), "telegraf_cpu_usage_idle", scope, start, end, 60)
	if err != nil || result == nil {
		t.Fatal("valid maximum query rejected", err)
	}
}

func TestCollectorTelemetryDoesNotExportUnverifiedStoreEvidence(t *testing.T) {
	f, connector, _ := telegrafFixture(t)
	connector = approveTelegraf(t, f, proposeTelegraf(t, f, connector))
	now := f.store.Clock()
	f.store.Clock = func() time.Time { return now }
	store := &testTelemetryStore{}
	f.s.Telemetry = store
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/telemetry?metric=telegraf_cpu_usage_idle"
	before := f.do("GET", strings.Split(path, "?")[0], nil, 0, true).Body.String()
	for _, raw := range []string{
		`{"status":"success"}`,
		`{"status":"success","data":{"resultType":"matrix","result":[]},"warnings":["store-secret"]}`,
		`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"__name__":"telegraf_cpu_usage_idle","workspace_id":"foreign-secret"},"values":[[1,"0"]]}]}}`,
	} {
		store.Response = json.RawMessage(raw)
		response := f.do("GET", path, nil, 0, true)
		if response.Code != 503 || strings.Contains(response.Body.String(), "secret") || strings.Contains(response.Body.String(), `"series"`) {
			t.Fatal("unverified evidence exported", response.Code, response.Body.String())
		}
	}
	store.Response = nil
	if response := f.do("GET", path, nil, 0, true); response.Code != 200 || !strings.Contains(response.Body.String(), `"result":[]`) {
		t.Fatal("verified empty result rejected", response.Code, response.Body.String())
	}
	labels := Object{"__name__": "telegraf_cpu_usage_idle", "workspace_id": CoreWorkspace, "connector_id": f.connector, "asset_id": f.asset, "site": Str(connector, "site"), "cpu": "cpu-total"}
	series := Object{"metric": labels, "values": []any{[]any{float64(now.UnixMilli()) / 1000, "0"}}}
	body := Object{"status": "success", "data": Object{"resultType": "matrix", "result": []any{series}}, "stats": Object{"store_query": "store-secret"}}
	store.Response = Marshal(body)
	if response := f.do("GET", path, nil, 0, true); response.Code != 200 || !strings.Contains(response.Body.String(), `"0"`) || strings.Contains(response.Body.String(), "secret") {
		t.Fatal("valid scoped zero lost or metadata leaked", response.Code, response.Body.String())
	}
	foreign := Clone(series)
	foreign["metric"].(map[string]any)["workspace_id"] = "foreign-secret"
	body["data"].(Object)["result"] = []any{series, foreign}
	store.Response = Marshal(body)
	if response := f.do("GET", path, nil, 0, true); response.Code != 503 || strings.Contains(response.Body.String(), `"series"`) || strings.Contains(response.Body.String(), "secret") {
		t.Fatal("mixed-scope result partially exported", response.Code, response.Body.String())
	}
	if after := f.do("GET", strings.Split(path, "?")[0], nil, 0, true).Body.String(); before != after {
		t.Fatal("read-only failed query changed collector health")
	}
}

func TestCollectorTelemetryRechecksAuthorityAndBindingAfterQuery(t *testing.T) {
	cases := []struct {
		name   string
		status int
		change func(*testing.T, *fixture)
	}{
		{"site grant withdrawn", 404, func(t *testing.T, f *fixture) {
			f.auth.mu.Lock()
			defer f.auth.mu.Unlock()
			f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
		}},
		{"user disabled", 401, func(t *testing.T, f *fixture) {
			f.auth.mu.Lock()
			defer f.auth.mu.Unlock()
			user := f.auth.Users[f.user.ID]
			user.Active = false
			f.auth.Users[f.user.ID] = user
		}},
		{"session revoked", 401, func(t *testing.T, f *fixture) {
			f.auth.mu.Lock()
			defer f.auth.mu.Unlock()
			delete(f.auth.Sessions, HashToken(f.cookie.Value))
		}},
		{"approved configuration replaced", 412, func(t *testing.T, f *fixture) {
			if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				row, err := tx.Get(context.Background(), "connectors", f.connector)
				if err != nil {
					return err
				}
				definition := monitoringProfile(row, "collector_config")
				definition["revision"] = Num(definition, "revision") + 1
				definition["definition_hash"] = collectorDefinitionHash(definition)
				row["collector_config"] = definition
				return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
			}); err != nil {
				t.Fatal(err)
			}
		}},
		{"collector disabled", 412, func(t *testing.T, f *fixture) {
			if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				row, err := tx.Get(context.Background(), "connectors", f.connector)
				if err != nil {
					return err
				}
				row["state"] = "disabled"
				return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
			}); err != nil {
				t.Fatal(err)
			}
		}},
		{"asset source binding changed", 404, func(t *testing.T, f *fixture) {
			if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				row, err := tx.Get(context.Background(), "assets", f.asset)
				if err != nil {
					return err
				}
				row["source_id"] = "replacement-source"
				return tx.Put(context.Background(), "assets", row, Num(row, "version"))
			}); err != nil {
				t.Fatal(err)
			}
		}},
		{"unapproved proposal stays pending", 200, func(t *testing.T, f *fixture) {
			if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				row, err := tx.Get(context.Background(), "connectors", f.connector)
				if err != nil {
					return err
				}
				row["collector_candidate"] = Object{"reason": "Pending future revision"}
				return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
			}); err != nil {
				t.Fatal(err)
			}
		}},
		{"ordinary heartbeat update", 200, func(t *testing.T, f *fixture) {
			if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				row, err := tx.Get(context.Background(), "connectors", f.connector)
				if err != nil {
					return err
				}
				row["last_seen"] = Stamp(tx.now)
				return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
			}); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			f, source, _ := telegrafFixture(t)
			approveTelegraf(t, f, proposeTelegraf(t, f, source))
			store := &testTelemetryStore{QueryHook: func() { scenario.change(t, f) }}
			f.s.Telemetry = store
			path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/telemetry?metric=telegraf_cpu_usage_idle"
			response := f.do("GET", path, nil, 0, true)
			if store.Selector == "" || response.Code != scenario.status {
				t.Fatal("query completion did not recheck state", response.Code, response.Body.String())
			}
			if scenario.status != 200 && strings.Contains(response.Body.String(), `"series"`) {
				t.Fatal("stale evidence exported after authority/binding change")
			}
		})
	}
}
