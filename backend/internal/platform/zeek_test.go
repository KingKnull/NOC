package platform

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"noc.local/platform/internal/zeekintel"
)

func zeekSensorBody() zeekintel.SensorProposal {
	return zeekintel.SensorProposal{
		SensorKey: "sensor-1", Name: "Core tap", Site: "Core", Deployment: "prod-core",
		EngineVersion: "9.0.1", Mode: "passive", Reason: "Enrolled passive sensor",
		Scripts: []zeekintel.Script{
			{Name: "local", Version: "1.2.0", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			{Name: "policy/atlas", Version: "2.0.1", SHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		},
		Paths: []string{"core-a:eth1", "core-a:eth2"},
	}
}

func zeekRunBody(scriptHash, from, to string, packets zeekintel.Packets, paths []string) zeekintel.RunProposal {
	return zeekintel.RunProposal{
		SensorKey: "sensor-1", RunKey: "run-1", Deployment: "prod-core", EngineVersion: "9.0.1",
		ScriptHash: scriptHash, WindowFrom: from, WindowTo: to,
		ObservedAt: to, Packets: packets, Paths: paths, Reason: "Hourly analysis run",
	}
}

func TestZeekWorkflowGovernsSensorsAndNeverFabricatesLoss(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/zeek"
	post := func(path, key string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://noc.test")
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(f.cookie)
		r.Header.Set("X-CSRF-Token", f.user.CSRF)
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		return w
	}

	// --- sensor enrollment with an immutable reviewed script set ----------
	r := post(base+"/sensors", "zeek-sensor-1", zeekSensorBody())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	sensor := decodeObject(t, r)
	if Str(sensor, "record_type") != "zeek_sensor" || Str(sensor, "state") != "enrolled" {
		t.Fatal("published sensor shape", sensor)
	}
	if len(Str(sensor, "script_hash")) != 64 || Str(sensor, "coverage") != "no_receipts" {
		t.Fatal("a sensor without receipts must say so, never imply health", sensor)
	}
	replay := post(base+"/sensors", "zeek-sensor-1", zeekSensorBody())
	if replay.Code != 201 || Str(decodeObject(t, replay), "id") != Str(sensor, "id") {
		t.Fatal("idempotent replay must retain one enrollment", replay.Code, replay.Body.String())
	}
	if r = post(base+"/sensors", "zeek-sensor-2", zeekSensorBody()); r.Code != 400 {
		t.Fatal("one key is one enrollment", r.Code, r.Body.String())
	}
	// An undeclared script (no digest) is not a reviewed script set.
	bad := zeekSensorBody()
	bad.Scripts[0].SHA256 = "not-a-digest"
	if r = post(base+"/sensors", "zeek-sensor-3", bad); r.Code != 400 {
		t.Fatal("unreviewed scripts must fail closed", r.Code, r.Body.String())
	}

	scriptHash := Str(sensor, "script_hash")
	from, to := "2026-11-17T10:00:00Z", "2026-11-17T11:00:00Z"

	// --- a receipt cannot claim a script set or path it was not enrolled with
	wrongScript := zeekRunBody("cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", from, to,
		zeekintel.Packets{State: "measured", Total: 1000, Dropped: 5}, []string{"core-a:eth1"})
	if r = post(base+"/runs", "zeek-run-0", wrongScript); r.Code != 400 {
		t.Fatal("a different script set must fail closed", r.Code, r.Body.String())
	}
	undeclared := zeekRunBody(scriptHash, from, to,
		zeekintel.Packets{State: "measured", Total: 1000, Dropped: 5}, []string{"core-a:eth9"})
	if r = post(base+"/runs", "zeek-run-0b", undeclared); r.Code != 400 {
		t.Fatal("a sensor cannot widen its own visibility", r.Code, r.Body.String())
	}

	// --- measured receipt -------------------------------------------------
	r = post(base+"/runs", "zeek-run-1", zeekRunBody(scriptHash, from, to,
		zeekintel.Packets{State: "measured", Total: 1000, Dropped: 5, CaptureLagSeconds: 30}, []string{"core-a:eth1"}))
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	if Str(run, "state") != "complete" || Str(run, "run_key") != "run-1" {
		t.Fatal("measured receipt shape", run)
	}
	packets := Object(run["packets"].(map[string]any))
	if Num(packets, "total") != 1000 || Num(packets, "dropped") != 5 || Num(packets, "per_mille") != 5 || Num(packets, "capture_lag_seconds") != 30 {
		t.Fatalf("measured loss must be exact: %v", packets)
	}
	if replay := post(base+"/runs", "zeek-run-1", zeekRunBody(scriptHash, from, to,
		zeekintel.Packets{State: "measured", Total: 1000, Dropped: 5, CaptureLagSeconds: 30}, []string{"core-a:eth1"})); replay.Code != 201 || Str(decodeObject(t, replay), "id") != Str(run, "id") {
		t.Fatal("receipt replay must return the retained evidence", replay.Code, replay.Body.String())
	}

	// --- unknown accounting stays unknown ---------------------------------
	unknown := zeekRunBody(scriptHash, "2026-11-17T11:00:00Z", "2026-11-17T12:00:00Z",
		zeekintel.Packets{State: "unknown"}, []string{"core-a:eth2"})
	unknown.RunKey = "run-2"
	if r = post(base+"/runs", "zeek-run-2", unknown); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	unknownRun := decodeObject(t, r)
	if Str(unknownRun, "state") != "unknown_loss" {
		t.Fatal("unmeasured loss is never complete", unknownRun)
	}
	unknownPackets := Object(unknownRun["packets"].(map[string]any))
	if _, ok := unknownPackets["per_mille"]; ok {
		t.Fatal("unknown loss must not carry a number", unknownPackets)
	}
	if _, ok := unknownPackets["total"]; ok {
		t.Fatal("unknown loss must not carry invented counters", unknownPackets)
	}
	// A replayed capture must use a new run key.
	duplicate := zeekRunBody(scriptHash, from, to, zeekintel.Packets{State: "unknown"}, []string{"core-a:eth1"})
	if r = post(base+"/runs", "zeek-run-3", duplicate); r.Code != 400 {
		t.Fatal("one run key per sensor", r.Code, r.Body.String())
	}

	// --- coverage reports exactly what was delivered ----------------------
	r = f.do("GET", base+"/sensors/"+Str(sensor, "id")+"/coverage?fresh_seconds=86400", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	coverage := Object(decodeObject(t, r)["coverage"].(map[string]any))
	if Num(coverage, "runs") != 2 || Num(coverage, "measured_runs") != 1 || Num(coverage, "unknown_runs") != 1 {
		t.Fatalf("coverage must count measured and unknown runs separately: %v", coverage)
	}
	if Num(coverage, "worst_per_mille") != 5 || Num(coverage, "max_capture_lag_seconds") != 30 {
		t.Fatalf("only measured loss may be quantified: %v", coverage)
	}
	if Str(coverage, "latest_window_to") != "2026-11-17T12:00:00Z" || Str(coverage, "visible_from") != "2026-11-17T10:00:00Z" {
		t.Fatalf("the visible window must be exact: %v", coverage)
	}
	// A budget smaller than the newest window makes the sensor stale.
	r = f.do("GET", base+"/sensors/"+Str(sensor, "id")+"/coverage?fresh_seconds=60", nil, 0, true)
	if Object(decodeObject(t, r)["coverage"].(map[string]any))["stale"] != true {
		t.Fatal("a window outside the freshness budget must read stale")
	}
	if r = f.do("GET", base+"/sensors/"+Str(sensor, "id")+"/coverage?fresh_seconds=1", nil, 0, true); r.Code != 400 {
		t.Fatal("an unbounded freshness budget must fail closed", r.Code, r.Body.String())
	}

	// --- namespaced session keys ------------------------------------------
	r = f.do("GET", base+"/session-keys?deployment=prod-core&sensor_key=sensor-1&run_key=run-1&uid=C1a2b3", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	first := decodeObject(t, r)
	if len(Str(first, "session_key")) != 36 || first["run_retained"] != true {
		t.Fatal("a retained run must resolve", first)
	}
	replayKey := decodeObject(t, f.do("GET", base+"/session-keys?deployment=prod-core&sensor_key=sensor-1&run_key=run-9&uid=C1a2b3", nil, 0, true))
	if Str(replayKey, "session_key") == Str(first, "session_key") {
		t.Fatal("a replay must never collide with the original analysis")
	}
	if replayKey["run_retained"] != false {
		t.Fatal("a key for an unretained run is not evidence")
	}
	if r = f.do("GET", base+"/session-keys?deployment=prod-core&sensor_key=sensor-1&run_key=run-1", nil, 0, true); r.Code != 400 {
		t.Fatal("a bare-UID lookup must fail closed", r.Code, r.Body.String())
	}

	// --- retirement is terminal -------------------------------------------
	r = f.do("POST", base+"/sensors/"+Str(sensor, "id")+"/retire", Object{"reason": "Sensor decommissioned"}, 0, true)
	if r.Code != 200 || Str(decodeObject(t, r), "state") != "retired" {
		t.Fatal("retirement must be recorded", r.Code, r.Body.String())
	}
	if r = f.do("POST", base+"/sensors/"+Str(sensor, "id")+"/retire", Object{"reason": "again"}, 0, true); r.Code != 400 {
		t.Fatal("a retired sensor cannot be retired twice", r.Code, r.Body.String())
	}
	retired := zeekRunBody(scriptHash, "2026-11-17T12:00:00Z", "2026-11-17T13:00:00Z", zeekintel.Packets{State: "unknown"}, []string{"core-a:eth1"})
	retired.RunKey = "run-4"
	if r = post(base+"/runs", "zeek-run-4", retired); r.Code != 400 {
		t.Fatal("a retired sensor cannot report", r.Code, r.Body.String())
	}
	// Retained receipts survive retirement and stay readable.
	r = f.do("GET", base+"/runs?limit", nil, 0, true)
	if r.Code != 200 || len(decodeObject(t, r)["items"].([]any)) != 2 {
		t.Fatal("retained receipts must survive retirement", r.Code, r.Body.String())
	}
}

// TestZeekObservationsFoldPeriodicInProgressEvidence exercises TEL-024 M2 end
// to end: an open window reported three times, a cumulative re-sighting that
// must not be counted twice, an omission that must not read as a closure, and
// a final epoch that closes the sequence exactly once.
func TestZeekObservationsFoldPeriodicInProgressEvidence(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/zeek"
	post := func(path, key string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://noc.test")
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(f.cookie)
		r.Header.Set("X-CSRF-Token", f.user.CSRF)
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		return w
	}
	r := post(base+"/sensors", "zeek-obs-sensor", zeekSensorBody())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	sensor := decodeObject(t, r)
	from, to := "2026-11-17T10:00:00Z", "2026-11-17T11:00:00Z"
	r = post(base+"/runs", "zeek-obs-run", zeekRunBody(Str(sensor, "script_hash"), from, to,
		zeekintel.Packets{State: "measured", Total: 1000, Dropped: 2, CaptureLagSeconds: 5}, []string{"core-a:eth1"}))
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	runID := Str(run, "id")

	observation := func(epoch int64, state, observed string, sessions ...zeekintel.Session) zeekintel.Observation {
		return zeekintel.Observation{SensorKey: "sensor-1", RunKey: "run-1", Epoch: epoch, State: state,
			ObservedAt: observed, WindowFrom: from, WindowTo: to, Sessions: sessions,
			Reason: "Periodic flush while the capture window is open"}
	}
	session := func(uid, state string, bytes, packets, duration int64) zeekintel.Session {
		return zeekintel.Session{UID: uid, Origin: "10.0.0.5", Respond: "10.0.0.9", Service: "http",
			State: state, Bytes: bytes, Packets: packets, Duration: duration}
	}

	// Epoch 1: two sessions seen for the first time.
	if r = post(base+"/runs/"+runID+"/observations", "zeek-obs-1", observation(1, zeekintel.ObservedLive,
		"2026-11-17T10:05:00Z", session("C1", zeekintel.SeenFirst, 100, 2, 0), session("C2", zeekintel.SeenFirst, 50, 1, 0))); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	first := decodeObject(t, r)
	if Str(first, "record_type") != "zeek_observation" || Num(first, "epoch") != 1 {
		t.Fatal("published observation shape", first)
	}
	// Epoch 2: C1 grew (cumulative, not a new session), C2 omitted entirely.
	if r = post(base+"/runs/"+runID+"/observations", "zeek-obs-2", observation(2, zeekintel.ObservedLive,
		"2026-11-17T10:10:00Z", session("C1", zeekintel.SeenCumulative, 400, 6, 0))); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	// Epoch 3: C1 terminates with its cumulative counters.
	if r = post(base+"/runs/"+runID+"/observations", "zeek-obs-3", observation(3, zeekintel.ObservedFinal,
		"2026-11-17T11:00:00Z", session("C1", zeekintel.SeenTerminal, 700, 9, 900))); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}

	// The stream is ordered by epoch and reports the omission as unreported.
	r = f.do("GET", base+"/runs/"+runID+"/observations", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	stream := decodeObject(t, r)
	items := stream["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("three retained epochs: %v", items)
	}
	for index, raw := range items {
		if Num(Object(raw.(map[string]any)), "epoch") != int64(index+1) {
			t.Fatalf("epochs are ordered by epoch, not arrival: %v", items)
		}
	}

	r = f.do("GET", base+"/runs/"+runID+"/projection", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	projection := Object(decodeObject(t, r)["projection"].(map[string]any))
	if Str(projection, "state") != "closed" || Num(projection, "epochs") != 3 {
		t.Fatalf("a final epoch closes the run: %v", projection)
	}
	if Num(projection, "distinct_sessions") != 2 {
		t.Fatalf("C1 re-reported is still one session: %v", projection)
	}
	if Num(projection, "closed_sessions") != 1 || Num(projection, "open_sessions") != 1 {
		t.Fatalf("only the terminal sighting closes a session: %v", projection)
	}
	if Num(projection, "unreported_sessions") != 1 {
		t.Fatalf("C2 is one session that was omitted: %v", projection)
	}
	if Num(projection, "unreported_sightings") != 2 {
		t.Fatalf("C2 was omitted from both remaining observations: %v", projection)
	}
	// C1 reaches 700/9 cumulative and C2 was seen once at 50/1, so the honest
	// total is their sum. Summing every report instead would give 1150/12.
	if Num(projection, "bytes_delta_total") != 750 || Num(projection, "packets_delta_total") != 10 {
		t.Fatalf("deltas must not double-count the cumulative re-sightings: %v", projection)
	}
	if Str(projection, "window_to") != to {
		t.Fatalf("a closed run reports the observed window end: %v", projection)
	}
	if limitations := Str(projection, "limitations"); limitations == "" {
		t.Fatal("the projection must carry its limitations")
	}

	// Ordering and uniqueness are enforced on write, not repaired on read.
	if r = post(base+"/runs/"+runID+"/observations", "zeek-obs-4", observation(4, zeekintel.ObservedLive,
		"2026-11-17T11:05:00Z")); r.Code != 400 {
		t.Fatal("a live epoch cannot follow the final one", r.Code, r.Body.String())
	}
	duplicate := observation(2, zeekintel.ObservedLive, "2026-11-17T10:11:00Z")
	if r = post(base+"/runs/"+runID+"/observations", "zeek-obs-5", duplicate); r.Code != 400 {
		t.Fatal("an epoch is retained at most once", r.Code, r.Body.String())
	}
	// A gap in the epoch sequence would mean lost observations, so it is refused.
	secondRun := zeekRunBody(Str(sensor, "script_hash"), "2026-11-17T12:00:00Z", "2026-11-17T13:00:00Z",
		zeekintel.Packets{State: "unknown"}, []string{"core-a:eth1"})
	// One run key per sensor: a second capture needs its own key, exactly as a
	// replayed capture does.
	secondRun.RunKey = "run-2"
	other := post(base+"/runs", "zeek-obs-run-2", secondRun)
	if other.Code != 201 {
		t.Fatal(other.Code, other.Body.String())
	}
	second := Str(decodeObject(t, other), "id")
	gapped := zeekintel.Observation{SensorKey: "sensor-1", RunKey: "run-2", Epoch: 2, State: zeekintel.ObservedLive,
		ObservedAt: "2026-11-17T12:05:00Z", WindowFrom: "2026-11-17T12:00:00Z", WindowTo: "2026-11-17T13:00:00Z",
		Reason: "Periodic flush"}
	if r = post(base+"/runs/"+second+"/observations", "zeek-obs-6", gapped); r.Code != 400 {
		t.Fatal("an epoch gap means lost observations and must be refused", r.Code, r.Body.String())
	}
	// A run with no observation is unobserved, never an idle window.
	r = f.do("GET", base+"/runs/"+second+"/projection", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	unobserved := decodeObject(t, r)
	if Str(unobserved, "state") != "unobserved" || unobserved["distinct_sessions"] != nil {
		t.Fatalf("no observation is unknown, not zero sessions: %v", unobserved)
	}
	// An observation cannot be attached to a different run key or widen the
	// receipted window.
	wrongRun := observation(1, zeekintel.ObservedLive, "2026-11-17T12:05:00Z")
	wrongRun.RunKey = "run-9"
	if r = post(base+"/runs/"+second+"/observations", "zeek-obs-7", wrongRun); r.Code != 400 {
		t.Fatal("an epoch belongs to exactly one receipted run", r.Code, r.Body.String())
	}
	widened := zeekintel.Observation{SensorKey: "sensor-1", RunKey: "run-2", Epoch: 1, State: zeekintel.ObservedLive,
		ObservedAt: "2026-11-17T12:05:00Z", WindowFrom: "2026-11-17T11:00:00Z", WindowTo: "2026-11-17T13:00:00Z",
		Reason: "Periodic flush"}
	if r = post(base+"/runs/"+second+"/observations", "zeek-obs-8", widened); r.Code != 400 {
		t.Fatal("a sensor cannot widen its receipted capture window", r.Code, r.Body.String())
	}
	// Retired sensors stop reporting entirely.
	if r = post(base+"/sensors/"+Str(sensor, "id")+"/retire", "zeek-obs-retire",
		Object{"reason": "Replaced by sensor-2"}); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	valid := zeekintel.Observation{SensorKey: "sensor-1", RunKey: "run-2", Epoch: 1, State: zeekintel.ObservedLive,
		ObservedAt: "2026-11-17T12:05:00Z", WindowFrom: "2026-11-17T12:00:00Z", WindowTo: "2026-11-17T13:00:00Z",
		Reason: "Periodic flush"}
	if r = post(base+"/runs/"+second+"/observations", "zeek-obs-9", valid); r.Code != 400 {
		t.Fatal("a retired sensor cannot append observations", r.Code, r.Body.String())
	}
}
