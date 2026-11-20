package platform

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCommandCenterEstateHealthCoverageAndConfigurationFence(t *testing.T) {
	f := newFixture(t)
	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	f.store.Clock = func() time.Time { return now }
	connector := NewObject(now, Object{"name": "Current collector", "kind": "telegraf", "state": "connected", "site": "Tripoli DC", "last_seen": Stamp(now), "collector_config": Object{"max_age_seconds": 180, "settings": Object{"password": "private-estate-marker"}}})
	profile := Object{"revision": 1, "activated_at": Stamp(now.Add(-time.Hour)), "checks": []ExpectedCheck{{Key: "availability:sample", MaxAgeSeconds: 180}}, "collector_definition_hash": "current-configuration", "reason": "private-estate-marker"}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		tx.mem.CheckObservations = map[string]map[string]Object{}
		for _, table := range Tables {
			tx.mem.Rows[CoreWorkspace][table] = map[string]Object{}
		}
		if err := tx.Put(context.Background(), "connectors", connector, 0); err != nil {
			return err
		}
		for i, input := range []struct {
			state           string
			age             time.Duration
			coverage        bool
			hash            string
			disabledBinding bool
		}{
			{"healthy", time.Minute, true, "current-configuration", false},
			{"healthy", time.Minute, false, "", false},
			{"healthy", time.Minute, true, "old-configuration", false},
			{"down", time.Minute, false, "", false},
			{"critical", time.Minute, false, "", false},
			{"degraded", time.Minute, false, "", false},
			{"healthy", 6 * time.Minute, true, "current-configuration", false},
			{"down", 6 * time.Minute, false, "", false},
			{"healthy", time.Minute, true, "current-configuration", true},
		} {
			row := NewObject(now, Object{"name": fmt.Sprintf("Estate asset %d", i), "type": "server", "site": "Tripoli DC", "state": input.state, "last_seen": Stamp(now.Add(-input.age)), "connector_id": Str(connector, "id"), "source_id": fmt.Sprint(i), "monitoring_profile": profile, "evidence": Object{"secret": "private-estate-marker"}})
			if input.disabledBinding {
				row["connector_id"] = "missing-binding"
			}
			if err := tx.Put(context.Background(), "assets", row, 0); err != nil {
				return err
			}
			if input.coverage {
				tx.mem.CheckObservations[CoreWorkspace+":"+Str(row, "id")] = map[string]Object{"availability:sample": {"observed_at": Stamp(now), "sampled_at": Stamp(now), "status": "observed", "collector_definition_hash": input.hash}}
			}
		}
		hidden := NewObject(now, Object{"name": "Hidden estate asset", "type": "server", "site": "Benghazi", "state": "critical", "last_seen": Stamp(now)})
		if err := tx.Put(context.Background(), "assets", hidden, 0); err != nil {
			return err
		}
		return tx.Put(context.Background(), "services", NewObject(now, Object{"record_type": "service", "name": "Shared service context", "site": "", "state": "healthy", "owner": "Service owner"}), 0)
	}); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/command-center", nil, 0, true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	result := decodeObject(t, response)
	estate := monitoringProfile(result, "estate")
	health := monitoringProfile(estate, "health")
	coverage := monitoringProfile(estate, "coverage")
	for key, want := range map[string]int64{"healthy": 1, "degraded": 1, "critical": 1, "unknown": 5, "unavailable": 1} {
		if Num(health, key) != want {
			t.Fatal(key, health)
		}
	}
	if Num(estate, "asset_total") != 9 || Num(estate, "service_total") != 1 || Num(coverage, "expected_checks") != 9 || Num(coverage, "current_checks") != 3 {
		t.Fatal(estate)
	}
	if Num(monitoringProfile(coverage, "states"), "before_collector_configuration") != 1 {
		t.Fatal("configuration drift became covered", coverage)
	}
	for _, secret := range []string{"private-estate-marker", "Hidden estate asset", `"collector_config":`, "current-configuration", "old-configuration"} {
		if strings.Contains(response.Body.String(), secret) {
			t.Fatal("projection leaked", secret)
		}
	}
}

func TestCommandCenterEstateScanOverflowRetainsFullAttention(t *testing.T) {
	f := newFixture(t)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		tx.mem.Rows[CoreWorkspace]["assets"] = map[string]Object{}
		for i := 0; i < reportRowLimit+1; i++ {
			row := NewObject(tx.now, Object{"name": "Bounded estate fixture", "site": "Tripoli DC", "state": "unknown"})
			if err := tx.Put(context.Background(), "assets", row, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/command-center", nil, 0, true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	result := decodeObject(t, response)
	estate := monitoringProfile(result, "estate")
	if Str(estate, "status") != "unavailable" || estate["health"] != nil || estate["asset_total"] != nil || result["groups"] == nil {
		t.Fatal("partial totals or missing attention", result)
	}
}

func TestCommandCenterNewAttentionGroupsAndCollectorBudgets(t *testing.T) {
	now := time.Now().UTC()
	rows := commandFixtureRows(now)
	for _, source := range commandSources() {
		wanted, ok := map[string]int{"active_incidents": 2, "critical_unacknowledged": 3, "monitoring_failures": 0}[source.key]
		if !ok {
			continue
		}
		count := 0
		for _, row := range rows[source.table] {
			if source.match(row, now) {
				count++
			}
		}
		if count != wanted {
			t.Fatal(source.key, count, wanted)
		}
	}
	for _, input := range []struct {
		value any
		want  time.Duration
	}{{180, 180 * time.Second}, {180.5, 120 * time.Second}, {"180", 120 * time.Second}, {86400, 24 * time.Hour}, {99999, 120 * time.Second}} {
		if got := commandCollectorBudget(Object{"kind": "telegraf", "collector_config": Object{"max_age_seconds": input.value}}); got != input.want {
			t.Fatal(input.value, got)
		}
	}
}
