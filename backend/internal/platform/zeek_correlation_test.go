package platform

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"noc.local/platform/internal/zeekintel"
)

func otherSensorBody() zeekintel.SensorProposal {
	body := zeekSensorBody()
	body.SensorKey = "sensor-2"
	body.Name = "Edge tap"
	body.Site = "Edge"
	return body
}

// TestZeekCorrelationCountsSensorsAndNeverInventsCoverage correlates two real
// sensors' retained evidence. The point is not that flows match: it is that the
// platform says exactly how many sensors saw each flow, keeps one-sensor flows
// visible, and reports what it had to exclude.
func TestZeekCorrelationCountsSensorsAndNeverInventsCoverage(t *testing.T) {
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
	for index, body := range []zeekintel.SensorProposal{zeekSensorBody(), otherSensorBody()} {
		if r := post(base+"/sensors", "corr-sensor-"+string(rune('a'+index)), body); r.Code != 201 {
			t.Fatal(r.Code, r.Body.String())
		}
	}

	scriptHash := zeekintel.ScriptHash(zeekSensorBody().Scripts)
	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Second).Format(time.RFC3339)
	to := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	session := func(uid, origin, respond, service, state string) zeekintel.Session {
		return zeekintel.Session{UID: uid, Origin: origin, Respond: respond, Service: service,
			State: state, Bytes: 100, Packets: 2}
	}

	// Each sensor gets a run with one shared five-tuple, plus a flow only it saw.
	type runCase struct {
		sensor string
		runKey string
		key    string
		shared string
	}
	for _, item := range []runCase{
		{sensor: "sensor-1", runKey: "corr-run-1", key: "corr-run-key-1", shared: "Ca1"},
		{sensor: "sensor-2", runKey: "corr-run-2", key: "corr-run-key-2", shared: "Cb1"},
	} {
		run := zeekRunBody(scriptHash, from, to,
			zeekintel.Packets{State: "measured", Total: 1000, Dropped: 5}, []string{"core-a:eth1"})
		run.SensorKey = item.sensor
		run.RunKey = item.runKey
		w := post(base+"/runs", item.key, run)
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		var receipt Object
		if err := json.Unmarshal(w.Body.Bytes(), &receipt); err != nil {
			t.Fatal(err)
		}
		observation := zeekintel.Observation{SensorKey: item.sensor, RunKey: item.runKey, Epoch: 1,
			State: zeekintel.ObservedFinal, ObservedAt: to, WindowFrom: from, WindowTo: to,
			Sessions: []zeekintel.Session{
				session(item.shared, "192.0.2.10", "192.0.2.20", "http", zeekintel.SeenTerminal),
				// One flow each sensor alone observed: it must stay visible and
				// must not be promoted to a correlation.
				session("only-"+item.sensor, "198.51.100."+item.sensor[len(item.sensor)-1:], "198.51.100.9",
					"dns", zeekintel.SeenTerminal),
			},
			Reason: "Hourly analysis run"}
		if w := post(base+"/runs/"+Str(receipt, "id")+"/observations", item.key+"-epoch", observation); w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
	}

	r := f.do("GET", base+"/correlation?deployment=prod-core", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	var answer Object
	if err := json.Unmarshal(r.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	// Two shared sightings from two sensors, plus two single-sensor flows.
	if Num(answer, "multi_sensor") != 1 || Num(answer, "single_sensor") != 2 {
		t.Fatalf("one shared flow and two solo flows: %s", r.Body.String())
	}
	if answer["cross_deployment"] != false {
		t.Fatal("one deployment is not a cross-deployment answer")
	}
	flows := answer["flows"].([]any)
	if len(flows) != 3 {
		t.Fatalf("three flows: %d", len(flows))
	}
	for _, raw := range flows {
		flow := Object(raw.(map[string]any))
		if Num(flow, "sensor_count") < 1 {
			t.Fatalf("every flow names at least one sensor: %v", flow)
		}
		// A bare UID never appears as the flow's identity.
		if len(Str(flow, "flow_key")) < 5 || Str(flow, "flow_key")[0:4] != "zfc-" {
			t.Fatalf("flow keys are derived: %v", flow["flow_key"])
		}
		if Num(flow, "sensor_count") == 2 && len(flow["sightings"].([]any)) != 2 {
			t.Fatalf("a shared flow carries both sightings: %v", flow)
		}
	}

	// A window that overlaps nothing is an honest empty answer, not an error and
	// not coverage of zero traffic.
	future := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	r = f.do("GET", base+"/correlation?deployment=prod-core&window_from="+future+"&window_to="+
		time.Now().UTC().Add(49*time.Hour).Truncate(time.Second).Format(time.RFC3339), nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	var empty Object
	if err := json.Unmarshal(r.Body.Bytes(), &empty); err != nil {
		t.Fatal(err)
	}
	if len(empty["flows"].([]any)) != 0 || len(empty["sensors"].([]any)) != 0 {
		t.Fatalf("nothing observed in that window: %s", r.Body.String())
	}
	// A half-specified or backwards window is refused rather than guessed.
	if r = f.do("GET", base+"/correlation?window_from="+from, nil, 0, true); r.Code != 400 {
		t.Fatalf("a half window must be refused: %d", r.Code)
	}
	if r = f.do("GET", base+"/correlation?window_from="+to+"&window_to="+from, nil, 0, true); r.Code != 400 {
		t.Fatalf("a backwards window must be refused: %d", r.Code)
	}
}

// TestZeekCorrelationExcludesTruncatedObservations proves a truncated session
// list is never counted. Counting it would understate how many sensors saw a
// flow, which is the one number correlation exists to get right.
func TestZeekCorrelationExcludesTruncatedObservations(t *testing.T) {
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
	if r := post(base+"/sensors", "trunc-sensor", zeekSensorBody()); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	scriptHash := zeekintel.ScriptHash(zeekSensorBody().Scripts)
	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Second).Format(time.RFC3339)
	to := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	w := post(base+"/runs", "trunc-run", zeekRunBody(scriptHash, from, to,
		zeekintel.Packets{State: "measured", Total: 100, Dropped: 1}, []string{"core-a:eth1"}))
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var receipt Object
	if err := json.Unmarshal(w.Body.Bytes(), &receipt); err != nil {
		t.Fatal(err)
	}
	observation := zeekintel.Observation{SensorKey: "sensor-1", RunKey: "run-1", Epoch: 1,
		State: zeekintel.ObservedFinal, ObservedAt: to, WindowFrom: from, WindowTo: to,
		Truncated: true,
		Sessions: []zeekintel.Session{{UID: "T1", Origin: "192.0.2.10", Respond: "192.0.2.20",
			Service: "http", State: zeekintel.SeenTerminal, Bytes: 10, Packets: 1}},
		Reason: "Hourly analysis run"}
	if w := post(base+"/runs/"+Str(receipt, "id")+"/observations", "trunc-epoch", observation); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	r := f.do("GET", base+"/correlation?deployment=prod-core", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	var answer Object
	if err := json.Unmarshal(r.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if len(answer["flows"].([]any)) != 0 {
		t.Fatalf("a truncated observation must not contribute flows: %s", r.Body.String())
	}
}
