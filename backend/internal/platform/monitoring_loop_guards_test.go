package platform

import "testing"

// These are safety/evidence checks for the acceptance harness. They exercise
// no live transport and cannot qualify any part of the installed workflow.
func TestMonitoringLoopDisposableTargetGuards(t *testing.T) {
	for _, raw := range []string{
		"", "postgres://admin@127.0.0.1:5432/production",
		"postgres://admin@192.0.2.1:5432/noc_acceptance_lab",
		"postgres://admin@localhost:5432/noc_acceptance_lab",
		"postgres://admin@127.0.0.1/noc_acceptance_lab",
		"postgres://admin@127.0.0.1:5432/noc_acceptance_lab?host=192.0.2.1",
		"postgres://admin@127.0.0.1:5432/noc_acceptance_lab?dbname=production",
		"postgres://admin@127.0.0.1:5432/noc_acceptance_lab?user=owner",
		"postgres://admin@127.0.0.1:5432/noc_acceptance_lab?service=prod",
		"postgres://admin@127.0.0.1:5432/noc_acceptance_lab?options=-c+role%3Downer",
		"postgres://admin@127.0.0.1:5432/noc_acceptance_lab#override",
	} {
		if _, err := monitoringLoopAdmin(raw); err == nil {
			t.Fatal("unsafe or ambiguous disposable database target accepted")
		}
	}
	if _, err := monitoringLoopAdmin("postgres://lab@127.0.0.1:5432/noc_acceptance_lab?sslmode=disable&connect_timeout=5"); err != nil {
		t.Fatal("explicit loopback disposable target rejected")
	}
	for _, raw := range []string{"", "http://192.0.2.1:8428", "http://localhost:8428", "http://127.0.0.1:8428/api", "http://noc:secret@127.0.0.1:8428", "http://127.0.0.1:8428?query=all"} {
		if _, err := monitoringLoopOrigin(raw); err == nil {
			t.Fatal("ambiguous/nonlocal telemetry target accepted")
		}
	}
}

func TestMonitoringLoopStoreEvidenceRequiresBothStatesAndExactScope(t *testing.T) {
	row := Object{"series": Object{"data": Object{"result": []any{Object{"metric": Object{"connector_id": "connector", "asset_id": "asset", "workspace_id": CoreWorkspace, "site": "Loop lab", "__name__": "telegraf_http_response_http_response_code", "host": "test-host"}, "values": []any{[]any{1, "200"}, []any{2, "503"}}}}}}}
	if !monitoringLoopStoredValues(row, "connector", "asset", map[string]string{"host": "test-host"}) {
		t.Fatal("scoped failure/recovery sample evidence rejected")
	}
	if monitoringLoopStoredValues(row, "different", "asset", map[string]string{"host": "test-host"}) {
		t.Fatal("another connector's samples accepted")
	}
	row = Object{"series": Object{"data": Object{"result": []any{Object{"metric": Object{"connector_id": "connector", "asset_id": "asset", "workspace_id": CoreWorkspace, "site": "Loop lab", "__name__": "telegraf_http_response_http_response_code", "host": "test-host"}, "values": []any{[]any{1, "200"}}}}}}}
	if monitoringLoopStoredValues(row, "connector", "asset", map[string]string{"host": "test-host"}) {
		t.Fatal("healthy-only evidence substituted for the failure/recovery loop")
	}
}

func TestMonitoringLoopStoreEvidenceCannotCombineDifferentResourcesOrInvalidPoints(t *testing.T) {
	identity := map[string]string{"host": "approved-host"}
	series := func(host, name string, values []any) Object {
		return Object{"metric": Object{"workspace_id": CoreWorkspace, "connector_id": "connector", "asset_id": "asset", "site": "Loop lab", "__name__": name, "host": host}, "values": values}
	}
	good := series("approved-host", "telegraf_http_response_http_response_code", []any{[]any{1, "503"}, []any{2, "200"}})
	for name, rows := range map[string][]any{
		"mixed resources":         {series("approved-host", "telegraf_http_response_http_response_code", []any{[]any{1, "503"}}), series("other-host", "telegraf_http_response_http_response_code", []any{[]any{2, "200"}})},
		"wrong field":             {series("approved-host", "telegraf_http_response_response_time", []any{[]any{1, "503"}, []any{2, "200"}})},
		"nonfinite":               {series("approved-host", "telegraf_http_response_http_response_code", []any{[]any{1, "503"}, []any{2, "NaN"}, []any{3, "200"}})},
		"duplicate clock":         {series("approved-host", "telegraf_http_response_http_response_code", []any{[]any{1, "503"}, []any{1, "200"}})},
		"malformed ignored point": {series("approved-host", "telegraf_http_response_http_response_code", []any{[]any{1, "503"}, []any{2, "bad"}, []any{3, "200"}})},
	} {
		t.Run(name, func(t *testing.T) {
			if monitoringLoopStoredValues(Object{"series": Object{"data": Object{"result": rows}}}, "connector", "asset", identity) {
				t.Fatal("unrelated or invalid store evidence accepted")
			}
		})
	}
	// Transient result/status labels can distinguish physical series while the
	// approved resource identity stays the same; that remains one probe resource.
	other := Clone(good)
	monitoringProfile(other, "metric")["result"] = "success"
	if !monitoringLoopStoredValues(Object{"series": Object{"data": Object{"result": []any{other}}}}, "connector", "asset", identity) {
		t.Fatal("supported transient result label broke exact resource identity")
	}
}
