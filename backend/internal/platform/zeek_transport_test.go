package platform

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/zeekintel"
)

// TestZeekSensorSubmitsOverSignedTransport is the TEL-024 M3 end-to-end proof: a
// sensor with no session and no CSRF token delivers one capture over real TLS 1.3,
// the platform retains the run and its opening observation together, and the
// receipt stream shows a contiguous sequence.
func TestZeekSensorSubmitsOverSignedTransport(t *testing.T) {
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

	// --- operator setup: sensor, then the public half of its key ----------
	if r := post(base+"/sensors", "ts-sensor", zeekSensorBody()); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	sensorAdmin := zeekSensorBody()
	scriptHash := zeekintel.ScriptHash(sensorAdmin.Scripts)
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enrolled := Object{"sensor_key": "sensor-1", "key_id": "sensor-1-key-1",
		"public_key": base64.StdEncoding.EncodeToString(public), "reason": "Core tap signing key"}
	if r := post(base+"/sensor-keys", "ts-key", enrolled); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	// A key never creates a sensor, and one key cannot be bound twice.
	if r := post(base+"/sensor-keys", "ts-key-ghost", Object{"sensor_key": "ghost", "key_id": "g-1",
		"public_key": base64.StdEncoding.EncodeToString(public), "reason": "ghost"}); r.Code != 400 {
		t.Fatal("a key for an unenrolled sensor must be refused", r.Code, r.Body.String())
	}

	// --- a real TLS 1.3 listener in front of the real handler -------------
	server := httptest.NewUnstartedServer(f.s)
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()

	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Second).Format(time.RFC3339)
	to := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	run := zeekRunBody(scriptHash, from, to,
		zeekintel.Packets{State: "measured", Total: 1000, Dropped: 5, CaptureLagSeconds: 30},
		[]string{"core-a:eth1"})
	run.RunKey = "signed-run-1"
	observation := zeekintel.Observation{SensorKey: "sensor-1", RunKey: "signed-run-1", Epoch: 1,
		State: zeekintel.ObservedLive, ObservedAt: to, WindowFrom: from, WindowTo: to,
		// A first sighting carries cumulative counters and no duration: it is by
		// definition not a closure, and the platform refuses a duration here.
		Sessions: []zeekintel.Session{{UID: "C1", Origin: "192.0.2.10", Respond: "192.0.2.20",
			Service: "http", State: zeekintel.SeenFirst, Bytes: 500, Packets: 6}},
		Reason: "Hourly analysis run"}

	seal := func(capture zeekSensorCapture, sequence int64, nonce string) []byte {
		t.Helper()
		payload, err := json.Marshal(capture)
		if err != nil {
			t.Fatal(err)
		}
		envelope, err := agentproof.Seal(agentproof.DomainZeek, "sensor-1", "sensor-1-key-1",
			"prod-core", zeekintel.ScriptSetRevision(scriptHash), scriptHash, sequence, nonce,
			time.Now().UTC(), 120*time.Second, payload, private)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	// --- the sensor submits with no cookie and no CSRF token --------------
	sendBody := func(body []byte, key string, client *http.Client, url string) *http.Response {
		t.Helper()
		request, err := http.NewRequest("POST", url+base+"/sensor-submissions", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", key)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	capture := zeekSensorCapture{Run: run, Observation: observation}
	nonce, err := agentproof.NewNonce(rand.Read)
	if err != nil {
		t.Fatal(err)
	}
	first := seal(capture, 1, nonce)
	response := sendBody(first, "ts-sub-1", server.Client(), server.URL)
	if response.StatusCode != 201 {
		detail := new(bytes.Buffer)
		_, _ = detail.ReadFrom(response.Body)
		t.Fatalf("signed sensor submission must be accepted: %d %s", response.StatusCode, detail.String())
	}
	response.Body.Close()

	// The run and its opening observation were retained together.
	r := f.do("GET", base+"/runs?limit=50", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	var runID string
	var listing Object
	if err := json.Unmarshal(r.Body.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	for _, raw := range listing["items"].([]any) {
		row := Object(raw.(map[string]any))
		if Str(row, "run_key") == "signed-run-1" {
			runID = Str(row, "id")
		}
	}
	if runID == "" {
		t.Fatal("the signed run must be retained", r.Body.String())
	}
	r = f.do("GET", base+"/runs/"+runID+"/observations", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	observations := r.Body.String()
	if !bytes.Contains([]byte(observations), []byte("C1")) {
		t.Fatal("the observation must be retained with its run:", observations)
	}

	// --- refusals that must not be silent --------------------------------
	// A replay of the exact bytes is refused even though it is byte-identical.
	if replay := sendBody(first, "ts-sub-2", server.Client(), server.URL); replay.StatusCode != 400 {
		t.Fatalf("a replayed sensor capture must be refused: %d", replay.StatusCode)
	}
	// A gap is refused, not skipped: the operator must see the lost submission.
	gapNonce, _ := agentproof.NewNonce(rand.Read)
	if skipped := sendBody(seal(capture, 3, gapNonce), "ts-sub-3", server.Client(), server.URL); skipped.StatusCode != 400 {
		t.Fatalf("a sequence gap must be refused: %d", skipped.StatusCode)
	}
	// An osquery envelope cannot be replayed here: the domains differ, so the
	// same key and host cannot cross evidence families.
	osqueryEnvelope, err := agentproof.Seal(agentproof.DomainOsquery, "sensor-1", "sensor-1-key-1",
		"prod-core", 1, scriptHash, 2, mustNonce(t), time.Now().UTC(), 120*time.Second, []byte(`{}`), private)
	if err != nil {
		t.Fatal(err)
	}
	crossBody, _ := json.Marshal(osqueryEnvelope)
	if crossed := sendBody(crossBody, "ts-sub-4", server.Client(), server.URL); crossed.StatusCode != 400 {
		t.Fatalf("an osquery envelope must not be accepted as a sensor capture: %d", crossed.StatusCode)
	}
	// Plain HTTP is refused before any proof is evaluated.
	plain := httptest.NewServer(f.s)
	defer plain.Close()
	if insecure := sendBody(seal(capture, 2, mustNonce(t)), "ts-sub-5", plain.Client(), plain.URL); insecure.StatusCode != 403 {
		t.Fatalf("an unencrypted sensor submission must be refused: %d", insecure.StatusCode)
	}

	// --- the accepted stream reports what arrived, in order --------------
	r = f.do("GET", base+"/sensor-submissions?sensor_key=sensor-1", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	stream := r.Body.String()
	if !bytes.Contains([]byte(stream), []byte(`"highest_sequence":1`)) ||
		!bytes.Contains([]byte(stream), []byte(`"missing_sequences":[]`)) {
		t.Fatal("the stream must show one contiguous sequence:", stream)
	}
}

func mustNonce(t *testing.T) string {
	t.Helper()
	nonce, err := agentproof.NewNonce(rand.Read)
	if err != nil {
		t.Fatal(err)
	}
	return nonce
}
