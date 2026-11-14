package platform

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func collectorDomainSnapshot(t *testing.T, f *fixture) []byte {
	t.Helper()
	var snapshot []byte
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		snapshot = Marshal(tx.mem)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func TestCollectorReplacementDuringStoreWriteCannotAdmitOldCoverage(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	store := &testTelemetryStore{}
	f.s.Telemetry = store
	// The old sample's permitted skew crosses the new approval clock. A
	// timestamp comparison alone cannot establish the accepting definition.
	batch := telegrafPayload(definition, now.Add(30*time.Second), true)
	store.WriteHook = func() {
		now = now.Add(time.Second)
		source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	}
	response := f.sendTelegraf(token, batch)
	if response.Code != 412 || store.Writes != 1 || len(store.Samples) == 0 {
		t.Fatal("replacement outcome lost stored-but-uncommitted semantics", response.Code, response.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Get(context.Background(), "assets", f.asset)
		if err != nil {
			return err
		}
		evidence, err := tx.checkEvidence(context.Background(), f.asset)
		if err != nil {
			return err
		}
		view := coverageView(asset, evidence, now.Add(35*time.Second))
		if Num(view, "current_checks") != 0 || len(evidence) != 0 || len(tx.mem.ObservationReceipts) != 0 {
			t.Fatal("old configuration published new-profile coverage despite failed ingress", view, evidence)
		}
		current, err := tx.Get(context.Background(), "connectors", f.connector)
		if err == nil && (Str(current, "last_seen") != "" || Str(current, "last_sample_at") != "") {
			t.Fatal("replaced admission changed connector clocks", current)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCollectorBindingChangesDuringStoreWriteRollbackAllOperationalEvidence(t *testing.T) {
	for _, change := range []string{"disabled", "asset source rebound", "site moved", "profile replaced", "credential generation changed", "credential hash changed", "credential revoked"} {
		t.Run(change, func(t *testing.T) {
			f, source, token := telegrafFixture(t)
			source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
			definition := monitoringProfile(source, "collector_config")
			approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
			now := approved.Add(time.Second)
			f.store.Clock = func() time.Time { return now }
			var afterChange []byte
			f.s.Telemetry = &testTelemetryStore{WriteHook: func() {
				if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					current, err := tx.Get(context.Background(), "connectors", f.connector)
					if err != nil {
						return err
					}
					asset, err := tx.Get(context.Background(), "assets", f.asset)
					if err != nil {
						return err
					}
					switch change {
					case "credential generation changed":
						// Domain commit can precede the dev credential-map update.
						current["credential_generation"] = Num(current, "credential_generation") + 1
					case "credential hash changed", "credential revoked":
						f.s.mu.Lock()
						if change == "credential revoked" {
							delete(f.s.credential, f.connector)
						} else {
							f.s.credential[f.connector] = struct{ WS, Hash string }{CoreWorkspace, HashToken(Token())}
						}
						f.s.mu.Unlock()
					case "disabled":
						current["state"] = "disabled"
					case "asset source rebound":
						asset["source_id"] = "different-source"
					case "site moved":
						current["site"], asset["site"] = "Benghazi", "Benghazi"
					case "profile replaced":
						profile := monitoringProfile(asset, "monitoring_profile")
						// Even unchanged check/policy hashes do not preserve the
						// snapshot when the independently approved revision changes.
						profile["revision"] = Num(profile, "revision") + 1
						asset["monitoring_profile"] = profile
					}
					if err := tx.Put(context.Background(), "connectors", current, Num(current, "version")); err != nil {
						return err
					}
					return tx.Put(context.Background(), "assets", asset, Num(asset, "version"))
				}); err != nil {
					t.Fatal(err)
				}
				afterChange = collectorDomainSnapshot(t, f)
			}}
			response := f.sendTelegraf(token, telegrafPayload(definition, now, true))
			if response.Code != 412 {
				t.Fatal(response.Code, response.Body.String())
			}
			if !bytes.Equal(afterChange, collectorDomainSnapshot(t, f)) {
				t.Fatal("rejected binding committed receipts, recovery, audit, metadata or cursor state")
			}
		})
	}
}

func TestCollectorCredentialRotationWithRepeatedClockFencesOldAdmission(t *testing.T) {
	f, source, _ := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/rotate-credential"
	rotate := func() string {
		response := f.do("POST", path, Object{}, Num(source, "version"), true)
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		source = decodeObject(t, response)
		return Str(source, "credential_token")
	}
	first := rotate()
	if first == "" {
		t.Fatal("rotation did not issue credential")
	}
	var second string
	var afterRotation []byte
	store := &testTelemetryStore{WriteHook: func() {
		second = rotate()
		afterRotation = collectorDomainSnapshot(t, f)
	}}
	f.s.Telemetry = store
	response := f.sendTelegraf(first, telegrafPayload(definition, now, true))
	if response.Code != 412 || Num(source, "credential_generation") != 2 {
		t.Fatal(response.Code, response.Body.String(), source)
	}
	if !bytes.Equal(afterRotation, collectorDomainSnapshot(t, f)) {
		t.Fatal("rotated credential admitted operational evidence")
	}
	store.WriteHook = nil
	if response := f.sendTelegraf(second, telegrafPayload(definition, now, true)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
}

func TestCollectorLegacyCoverageWithoutProvenanceCannotQualifyBoundProfile(t *testing.T) {
	now := time.Date(2026, 11, 12, 15, 0, 0, 0, time.UTC)
	profile := Object{"collector_definition_hash": "current", "activated_at": Stamp(now.Add(-time.Second))}
	sample := Object{"observed_at": Stamp(now), "sampled_at": Stamp(now), "status": "observed"}
	check := ExpectedCheck{Key: "telegraf:heartbeat", MaxAgeSeconds: 180}
	if got := checkCoverageStatus(profile, check, sample, now); got != "collector_configuration_unverified" {
		t.Fatal(got)
	}
	delete(profile, "collector_definition_hash")
	if got := checkCoverageStatus(profile, check, sample, now); got != "current" {
		t.Fatal("legacy source-neutral profile behavior changed", got)
	}
}

func TestCollectorSecondCoverageConflictRollsBackFirstRecovery(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = &testTelemetryStore{}
	if response := f.sendTelegraf(token, telegrafPayload(definition, now, true)); response.Code != 204 {
		t.Fatal(response.Code)
	}
	f.evaluateAlarms(t)
	now = now.Add(700 * time.Second)
	f.evaluateAlarms(t)
	now = now.Add(61 * time.Second)
	f.evaluateAlarms(t)
	if len(f.nativeAlarms(t)) != 2 {
		t.Fatal("gap alarms not established")
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		// A contradictory same-clock sample forces the second admission to
		// reject, after the heartbeat would otherwise recover its alarm.
		tx.mem.CheckObservations[CoreWorkspace+":"+f.asset]["telegraf:samples"] = Object{"observed_at": Stamp(now), "status": "error", "collector_definition_hash": Str(definition, "definition_hash")}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before := collectorDomainSnapshot(t, f)
	batch := telegrafPayload(definition, now, true)
	var reserved []byte
	store := f.s.Telemetry.(*testTelemetryStore)
	store.WriteHook = func() { reserved = collectorReservationSnapshot(t, f, before, batch, store) }
	response := f.sendTelegraf(token, batch)
	if response.Code != 409 {
		t.Fatal(response.Code, response.Body.String())
	}
	if len(reserved) == 0 || !bytes.Equal(reserved, collectorDomainSnapshot(t, f)) {
		t.Fatal("second coverage conflict committed first coverage/recovery evidence")
	}
	for _, alarm := range f.nativeAlarms(t) {
		if Str(alarm, "state") != "firing" {
			t.Fatal("failed admission reported observed recovery", alarm)
		}
	}
}

func TestCollectorNumericFailureRollsBackCoverageAndMetadata(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = &testTelemetryStore{}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		current["condition_policy"] = Object{"state": "active", "definition_hash": "invalid-policy"}
		return tx.Put(context.Background(), "connectors", current, Num(current, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	before := collectorDomainSnapshot(t, f)
	batch := telegrafPayload(definition, now, true)
	var reserved []byte
	store := f.s.Telemetry.(*testTelemetryStore)
	store.WriteHook = func() { reserved = collectorReservationSnapshot(t, f, before, batch, store) }
	response := f.sendTelegraf(token, batch)
	if response.Code != 412 {
		t.Fatal(response.Code, response.Body.String())
	}
	if len(reserved) == 0 || !bytes.Equal(reserved, collectorDomainSnapshot(t, f)) {
		t.Fatal("later numeric failure committed partial coverage evidence")
	}
}

func TestCollectorCoverageProvenanceSeparatesOldSkewAndNewDefinition(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	old := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(old, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = &testTelemetryStore{}
	if response := f.sendTelegraf(token, telegrafPayload(old, now.Add(30*time.Second), true)); response.Code != 204 {
		t.Fatal(response.Code)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		source, err = tx.Get(context.Background(), "connectors", f.connector)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	current := monitoringProfile(source, "collector_config")
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Get(context.Background(), "assets", f.asset)
		if err != nil {
			return err
		}
		evidence, err := tx.checkEvidence(context.Background(), f.asset)
		if err != nil {
			return err
		}
		view := coverageView(asset, evidence, now.Add(35*time.Second))
		if Num(view, "current_checks") != 0 || Num(view["states"].(Object), "before_collector_configuration") != 2 {
			t.Fatal("previous definition's skewed clock qualified replacement coverage", view)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	batch := telegrafPayload(current, now, true)
	if response := f.sendTelegraf(token, batch); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Get(context.Background(), "assets", f.asset)
		if err != nil {
			return err
		}
		evidence, err := tx.checkEvidence(context.Background(), f.asset)
		if err != nil {
			return err
		}
		if Num(coverageView(asset, evidence, now), "current_checks") != 2 {
			t.Fatal("old skew blocked new accepted coverage", evidence)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before := collectorDomainSnapshot(t, f)
	var reserved []byte
	store := f.s.Telemetry.(*testTelemetryStore)
	store.WriteHook = func() { reserved = collectorReservationSnapshot(t, f, before, batch, store) }
	if response := f.sendTelegraf(token, batch); response.Code != 204 {
		t.Fatal(response.Code)
	}
	if len(reserved) == 0 || !bytes.Equal(reserved, collectorDomainSnapshot(t, f)) {
		t.Fatal("duplicate replay rewrote operational evidence")
	}
	items := historyItems(t, f.history(t, ""))
	if len(items) != 4 {
		t.Fatal("duplicate changed history count", items)
	}
	for _, item := range items {
		expectedHash := Str(current, "definition_hash")
		if Num(item, "profile_revision") == 1 {
			expectedHash = Str(old, "definition_hash")
		}
		if Str(item, "collector_definition_hash") != expectedHash {
			t.Fatal("history lost accepting definition", item)
		}
	}
}

func TestCollectorPendingProposalPreservesApprovedAdmission(t *testing.T) {
	f, source, token := telegrafFixture(t)
	source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
	definition := monitoringProfile(source, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(definition, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = &testTelemetryStore{WriteHook: func() { source = proposeTelegraf(t, f, source) }}
	if response := f.sendTelegraf(token, telegrafPayload(definition, now, true)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		if len(monitoringProfile(current, "collector_candidate")) == 0 || Str(current, "last_sample_definition_hash") != Str(definition, "definition_hash") || len(tx.mem.ObservationReceipts) != 2 {
			t.Fatal("pending proposal blocked or replaced approved operational evidence", current)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
