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
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/agentproof"
	"noc.local/platform/internal/osquery"
)

// TestOsqueryAgentEndToEndSubmitsRealCapture runs the actual agent capture path
// against the actual server routes, over a real TLS 1.3 listener. It is the
// closest thing to installed evidence this sandbox can produce: a real host
// identity, a real signed envelope, a real run row, and the projected host state
// that follows from it.
func TestOsqueryAgentEndToEndSubmitsRealCapture(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/osquery"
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

	// One governed revision and one enrolled host, as an operator would set up.
	r := post(base+"/packs", "e2e-pack", osqueryPackBody())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	pack := decodeObject(t, r)
	r = post(base+"/hosts", "e2e-host", osquery.HostProposal{HostKey: "host-e2e", Hostname: "lab-host-1",
		Platform: "linux", Reason: "Enrolled lab host"})
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	host := decodeObject(t, r)

	// The host's key pair. Only the public half is enrolled.
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if r = post(base+"/agent/keys", "e2e-key", Object{
		"host_key": "host-e2e", "key_id": "e2e-key-1",
		"public_key": base64.StdEncoding.EncodeToString(public),
		"reason":     "Lab host signing key"}); r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}

	// A real TLS 1.3 listener in front of the real handler: the route refuses
	// anything below TLS 1.3, so the test must speak it too.
	server := httptest.NewUnstartedServer(f.s)
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()

	// A stub osqueryi that returns one clean answer and one empty one.
	dir := t.TempDir()
	stub := filepath.Join(dir, "osqueryi")
	script := "#!/bin/sh\ncase \"$2\" in\n*deb_packages*) printf '[{\"name\":\"bash\",\"version\":\"5.2\"},{\"name\":\"zlib\",\"version\":\"1.3\"}]\\n' ;;\n*) printf '[]\\n' ;;\nesac\n"
	if err := os.WriteFile(stub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	queries := []osquery.Query{
		{ID: "packages", SQL: "SELECT name, version FROM deb_packages", Columns: []string{"name", "version"},
			Key: "name", Interval: 3600, Fresh: 1440},
		{ID: "listening", SQL: "SELECT port, address FROM listening_ports", Columns: []string{"port", "address"},
			Key: "port", Interval: 300, Fresh: 60},
	}
	// Capture exactly as the agent does.
	started := time.Now().UTC()
	executions := make([]osquery.Execution, 0, len(queries))
	for _, query := range queries {
		executions = append(executions, osquery.Execution{QueryID: query.ID, Result: runStubQuery(t, stub, query)})
	}
	proposal, err := osquery.Capture(osquery.Queries{List: queries}, Str(pack, "id"), "host-e2e",
		"lab-host-1", "linux", started, time.Now().UTC(), executions)
	if err != nil {
		t.Fatal(err)
	}
	proposal.Reason = "Scheduled osquery collection"
	if err := proposal.Validate(); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(proposal)
	nonce, err := agentproof.NewNonce(rand.Read)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := agentproof.Seal(agentproof.DomainOsquery, "host-e2e", "e2e-key-1", Str(pack, "id"), 1,
		Str(pack, "definition_hash"), 1, nonce, time.Now().UTC(), 120*time.Second, payload, private)
	if err != nil {
		t.Fatal(err)
	}

	// Submit with no session and no CSRF token, exactly as a headless agent
	// must. TLS 1.3 plus the signature are the whole authority.
	send := func(body []byte, key string) *http.Response {
		request, err := http.NewRequest("POST", server.URL+base+"/agent/submissions", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", key)
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	body, _ := json.Marshal(envelope)
	response := send(body, "e2e-sub-1")
	if response.StatusCode != 201 {
		detail := new(bytes.Buffer)
		_, _ = detail.ReadFrom(response.Body)
		t.Fatalf("agent submission must be accepted: %d %s", response.StatusCode, detail.String())
	}
	response.Body.Close()

	// The run is now real evidence for the host, and the projection reflects it.
	r = f.do("GET", base+"/hosts/"+Str(host, "id")+"/state?pack_id="+Str(pack, "id")+"&fresh_seconds=86400", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	state := decodeObject(t, r)
	if Str(state, "as_of") == "" {
		t.Fatal("the host must now have an observation clock")
	}
	byID := map[string]Object{}
	for _, raw := range state["queries"].([]any) {
		row := Object(raw.(map[string]any))
		byID[Str(row, "query_id")] = row
	}
	if Str(byID["packages"], "state") != "value" || Num(byID["packages"], "row_count") != 2 {
		t.Fatalf("the clean answer must be served: %v", byID["packages"])
	}
	// The empty answer ran and matched nothing: missing, never absent, and never
	// a removal.
	if Str(byID["listening"], "state") != "missing" || byID["listening"]["answered"] != false {
		t.Fatalf("an empty result is missing, not absent: %v", byID["listening"])
	}
	if len(state["absent_queries"].([]any)) != 0 {
		t.Fatalf("nothing is absent when the host reported every query: %v", state["absent_queries"])
	}

	// A replay over the same channel is refused even though it is byte-identical
	// and would otherwise be indistinguishable.
	if replay := send(body, "e2e-sub-2"); replay.StatusCode != 400 {
		detail := new(bytes.Buffer)
		_, _ = detail.ReadFrom(replay.Body)
		t.Fatalf("a replayed agent submission must be refused: %d %s", replay.StatusCode, detail.String())
	}

	// Plain HTTP (no TLS at all) is refused before any proof is evaluated, so an
	// unsigned-in-transit capture can never be accepted.
	plain := httptest.NewServer(f.s)
	defer plain.Close()
	plainRequest, _ := http.NewRequest("POST", plain.URL+base+"/agent/submissions", bytes.NewReader(body))
	plainRequest.Header.Set("Content-Type", "application/json")
	plainRequest.Header.Set("Idempotency-Key", "e2e-sub-3")
	plainResponse, err := plain.Client().Do(plainRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer plainResponse.Body.Close()
	if plainResponse.StatusCode != 403 {
		t.Fatalf("an unencrypted submission must be refused: %d", plainResponse.StatusCode)
	}

	// The receipt stream shows one consumed sequence and no gaps.
	r = f.do("GET", base+"/agent/submissions?host_key=host-e2e", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	stream := decodeObject(t, r)
	if len(stream["items"].([]any)) != 1 {
		t.Fatalf("one accepted submission: %v", stream["items"])
	}
	streams := stream["streams"].([]any)
	summary := Object(streams[0].(map[string]any))
	if Num(summary, "highest_sequence") != 1 || len(summary["missing_sequences"].([]any)) != 0 {
		t.Fatalf("a contiguous stream: %v", summary)
	}
}

// runStubQuery executes one statement against a stub binary, mirroring the
// agent's own execution rules: a non-zero exit is an error and no rows is missing.
func runStubQuery(t *testing.T, binary string, query osquery.Query) osquery.Result {
	t.Helper()
	command := exec.Command(binary, "--json", query.SQL)
	output, err := command.Output()
	if err != nil {
		return osquery.Result{QueryID: query.ID, State: "error", Reason: "stub failed"}
	}
	var rows []map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(output), &rows); err != nil {
		return osquery.Result{QueryID: query.ID, State: "error", Reason: "stub output was not JSON"}
	}
	if len(rows) == 0 {
		return osquery.Result{QueryID: query.ID, State: "missing", Reason: "no rows"}
	}
	result := osquery.Result{QueryID: query.ID, State: "value", Columns: []string{"name", "version"}}
	for _, row := range rows {
		result.Rows = append(result.Rows, []string{row["name"].(string), row["version"].(string)})
	}
	return result
}
