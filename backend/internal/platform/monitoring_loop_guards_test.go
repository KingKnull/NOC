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
	row := Object{"series": Object{"data": Object{"result": []any{Object{"metric": Object{"connector_id": "connector", "asset_id": "asset", "workspace_id": CoreWorkspace, "site": "Loop lab"}, "values": []any{[]any{1, "200"}, []any{2, "503"}}}}}}}
	if !monitoringLoopStoredValues(row, "connector", "asset") {
		t.Fatal("scoped failure/recovery sample evidence rejected")
	}
	if monitoringLoopStoredValues(row, "different", "asset") {
		t.Fatal("another connector's samples accepted")
	}
	row = Object{"series": Object{"data": Object{"result": []any{Object{"metric": Object{"connector_id": "connector", "asset_id": "asset", "workspace_id": CoreWorkspace, "site": "Loop lab"}, "values": []any{[]any{1, "200"}}}}}}}
	if monitoringLoopStoredValues(row, "connector", "asset") {
		t.Fatal("healthy-only evidence substituted for the failure/recovery loop")
	}
}
