package platform

import (
	"context"
	"encoding/binary"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Original IPFIX fixtures, not course captures. Header domain and template are
// deliberately repeated as information elements: Telegraf does not expose the
// header sequence/export time/domain or data-set template ID in its metrics.
func pilotIPFIX(ipv6, template bool, id, octets uint64, at time.Time) []byte {
	fields := [][2]uint16{{8, 4}, {12, 4}, {7, 2}, {11, 2}, {4, 1}, {1, 8}, {2, 8}, {152, 8}, {153, 8}, {148, 8}, {149, 4}, {145, 2}, {10, 4}, {14, 4}}
	src, dst := net.ParseIP("10.0.0.5").To4(), net.ParseIP("10.0.0.10").To4()
	if ipv6 {
		fields[0], fields[1] = [2]uint16{27, 16}, [2]uint16{28, 16}
		src, dst = net.ParseIP("2001:db8::5").To16(), net.ParseIP("2001:db8::10").To16()
	}
	u16 := func(n uint16) []byte { return binary.BigEndian.AppendUint16(nil, n) }
	sets := []byte{}
	if template {
		payload := append(u16(256), u16(uint16(len(fields)))...)
		for _, f := range fields {
			payload = append(payload, u16(f[0])...)
			payload = append(payload, u16(f[1])...)
		}
		sets = append(sets, u16(2)...)
		sets = append(sets, u16(uint16(len(payload)+4))...)
		sets = append(sets, payload...)
	}
	data := append(append([]byte{}, src...), dst...)
	data = append(data, u16(50100)...)
	data = append(data, u16(443)...)
	data = append(data, 6)
	for _, value := range []uint64{octets, 2, uint64(at.Add(-10 * time.Second).UnixMilli()), uint64(at.UnixMilli()), id} {
		data = binary.BigEndian.AppendUint64(data, value)
	}
	data = binary.BigEndian.AppendUint32(data, 42)
	data = append(data, u16(256)...)
	data = binary.BigEndian.AppendUint32(data, 1)
	data = binary.BigEndian.AppendUint32(data, 2)
	sets = append(sets, u16(256)...)
	sets = append(sets, u16(uint16(len(data)+4))...)
	sets = append(sets, data...)
	header := append(u16(10), u16(uint16(len(sets)+16))...)
	header = binary.BigEndian.AppendUint32(header, uint32(at.Unix()))
	header = binary.BigEndian.AppendUint32(header, uint32(id-1))
	header = binary.BigEndian.AppendUint32(header, 42)
	return append(header, sets...)
}

func TestFlowIPFIXInstalledPilot(t *testing.T) {
	if os.Getenv("NOC_IPFIX_PILOT_TEST") != "disposable-lab" {
		t.Skip("use scripts/run-ipfix-pilot.py --run for an isolated PostgreSQL/native IPFIX lab")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	binaryPath, err := exec.LookPath("telegraf")
	if err != nil {
		t.Fatal(err)
	}
	version, err := exec.CommandContext(ctx, binaryPath, "--version").Output()
	if err != nil || !strings.HasPrefix(string(version), "Telegraf 1.40.3 ") {
		t.Fatal("reviewed Telegraf 1.40.3 required")
	}
	store, second := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_TELEMETRY_URL", "")
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	// Numeric agent storage is a test double; only native flow records are qualified here.
	server.Telemetry = &testTelemetryStore{}
	var outage atomic.Bool
	var retries atomic.Int32
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/flows") && r.Method == "POST" && outage.Load() {
			retries.Add(1)
			w.WriteHeader(503)
			return
		}
		server.ServeHTTP(w, r)
	}))
	defer api.Close()
	server.Config.PublicURL = api.URL
	client := api.Client()
	client.Timeout = 10 * time.Second
	defer client.CloseIdleConnections()
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, second)
	base := "/api/v1/workspaces/" + CoreWorkspace
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, code int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", code)
	}
	source := call(requester, "POST", base+"/connectors", Object{"name": "Isolated IPFIX exporter", "kind": "telegraf", "site": "Local IPFIX lab"}, 0, 201)
	token := Str(source, "credential_token")
	connector := Str(source, "id")
	asset := call(requester, "POST", base+"/assets", Object{"name": "Original IPFIX fixture", "source_id": "lab:ipfix:1", "connector_id": connector, "site": "Local IPFIX lab", "type": "network"}, 0, 201)
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(socket.LocalAddr().String())
	socket.Close()
	settings := flowSettings()
	settings["port"] = port
	path := base + "/connectors/" + connector
	source = call(requester, "POST", path+"/collector-propose", Object{"template": "flow_ipfix", "asset_id": Str(asset, "id"), "settings_json": string(Marshal(settings)), "max_age_seconds": "180", "reason": "Isolated original IPFIX pilot; estate exporter unknown"}, Num(source, "version"), 200)
	call(requester, "POST", path+"/collector-approve", Object{}, Num(source, "version"), 403)
	source = call(reviewer, "POST", path+"/collector-approve", Object{}, Num(source, "version"), 200)
	config := Str(call(requester, "GET", path+"/collector-config", nil, 0, 200), "config")
	dir := t.TempDir()
	ca := filepath.Join(dir, "api-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	config = strings.ReplaceAll(config, "/etc/telegraf/noc-ca.pem", ca)
	// Development export omits managed CA configuration. Add only the
	// ephemeral API CA to both outputs; retain verification and endpoint binding.
	config = strings.ReplaceAll(config, "[[outputs.http]]\n", "[[outputs.http]]\n  tls_ca = "+strconv.Quote(ca)+"\n  insecure_skip_verify = false\n")
	config = strings.Replace(config, "interval = \"60s\"", "interval = \"2s\"", 1)
	config = strings.Replace(config, "flush_interval = \"10s\"", "flush_interval = \"1s\"", 1)
	conf := filepath.Join(dir, "telegraf.conf")
	if err := os.WriteFile(conf, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	start := func() func() {
		log, err := os.CreateTemp(dir, "agent-*.log")
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, binaryPath, "--config", conf)
		cmd.Env = append(os.Environ(), "NOC_INGRESS_TOKEN="+token)
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stopped := false
		stop := func() {
			if stopped {
				return
			}
			stopped = true
			_ = cmd.Process.Signal(os.Interrupt)
			_ = cmd.Wait()
			_ = log.Close()
		}
		t.Cleanup(stop)
		// Allow the service input to bind before sending original UDP fixtures.
		time.Sleep(time.Second)
		return stop
	}
	send := func(raw []byte) {
		c, err := net.Dial("udp4", "127.0.0.1:"+port)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if _, err = c.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	query := func() Object { return call(requester, "GET", path+"/flows", nil, 0, 200) }
	await := func(count int64) Object {
		var result Object
		monitoringLoopAwait(t, ctx, "IPFIX retained records", func() bool { result = query(); return Num(result, "records") == count })
		return result
	}
	stop := start()
	at := time.Now().UTC().Add(-time.Second)
	v4 := pilotIPFIX(false, false, 1, 9007199254740993, at)
	send(v4)
	time.Sleep(1500 * time.Millisecond)
	if Num(query(), "records") != 0 {
		t.Fatal("record decoded without a template")
	}
	send(pilotIPFIX(false, true, 1, 9007199254740993, at))
	first := await(1)
	if Str(first, "bytes") != "9007199254740993" {
		t.Fatal("native uint64 counter rounded")
	}
	send(v4)
	time.Sleep(1500 * time.Millisecond)
	if string(Marshal(first["items"])) != string(Marshal(query()["items"])) {
		t.Fatal("UDP replay changed original receipt")
	}
	outage.Store(true)
	send(pilotIPFIX(true, true, 2, 7, at))
	monitoringLoopAwait(t, ctx, "collector retry during API outage", func() bool { return retries.Load() > 0 })
	if Num(query(), "records") != 1 {
		t.Fatal("rejected batch partly retained")
	}
	outage.Store(false)
	secondView := await(2)
	if Str(secondView, "bytes") != "9007199254741000" {
		t.Fatal("IPv6 or retry total wrong")
	}
	filtered := call(requester, "GET", path+"/flows?src=2001:db8::5&interface=1&group=conversation", nil, 0, 200)
	if Num(filtered, "records") != 1 {
		t.Fatal("scoped native flow filter failed")
	}
	stop()
	stop = start()
	send(pilotIPFIX(true, false, 3, 11, at))
	time.Sleep(1500 * time.Millisecond)
	if Num(query(), "records") != 2 {
		t.Fatal("restart incorrectly retained prior decoder template")
	}
	send(pilotIPFIX(true, true, 3, 11, at))
	final := await(3)
	stop()
	if Str(final, "bytes") != "9007199254741011" {
		t.Fatal("template resend recovery wrong")
	}
	// Query authority is independently re-evaluated after a persisted membership change.
	ownerURI := *origin
	ownerURI.Path = "/" + store.Pool.Config().ConnConfig.Database
	admin, err := pgx.Connect(ctx, ownerURI.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	_, err = admin.Exec(ctx, "UPDATE memberships SET sites='[\"Other site\"]'::jsonb WHERE workspace_id=$1 AND user_id=$2", CoreWorkspace, BootstrapUser)
	if err == nil {
		call(requester, "GET", path+"/flows", nil, 0, 404)
	} else {
		t.Fatal(err)
	}
	t.Log("IPFIX_PILOT_EVIDENCE " + string(Marshal(Object{"telegraf": strings.TrimSpace(string(version)), "bytes": Str(final, "bytes"), "records": Num(final, "records"), "api_retry_attempts": retries.Load(), "missing_template": true, "duplicate_original_receipt": true, "ipv6": true, "collector_restart_template_resend": true, "postgres_non_owner": true, "site_revocation": true, "production_ready": false, "numeric_store": "test double", "transport": "loopback UDP exporter and TLS authenticated ingress", "measurement_note": final["measurement_note"]})))
}
