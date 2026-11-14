package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/networkintel"
)

func TestNetworkMetadataInstalledPilot(t *testing.T) {
	runNetworkMetadataInstalledPilot(t, false)
}

func runNetworkMetadataInstalledPilot(t *testing.T, realStore bool) {
	if os.Getenv("NOC_NETWORK_NATIVE_DATA") == "" || os.Getenv("NOC_IPFIX_PILOT_TEST") != "disposable-lab" {
		t.Skip("run the offline network-metadata pilot with disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var data struct {
		From           string `json:"capture_from"`
		To             string `json:"capture_to"`
		PCAP           string `json:"pcap_sha256"`
		Zeek           string `json:"zeek_version"`
		Suricata       string `json:"suricata_version"`
		ZeekPolicy     string `json:"zeek_policy_sha256"`
		SuricataPolicy string `json:"suricata_policy_sha256"`
		Records        map[string][]struct {
			NativeSHA string              `json:"native_sha256"`
			Record    networkintel.Record `json:"record"`
		} `json:"records"`
	}
	raw, err := os.ReadFile(os.Getenv("NOC_NETWORK_NATIVE_DATA"))
	if err != nil || json.Unmarshal(raw, &data) != nil {
		t.Fatal("native dataset unavailable")
	}
	origin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal(err)
	}
	store, second := disposableMonitoringDatabase(t, ctx, os.Getenv("NOC_TEST_ADMIN_URL"), origin, false)
	auth := NewAuth(store)
	t.Setenv("NOC_LOGS_URL", "")
	t.Setenv("NOC_TELEMETRY_URL", "")
	cfg := Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}
	if realStore {
		cfg.FrontendDir = os.Getenv("NOC_NETWORK_FRONTEND_DIR")
		if !filepath.IsAbs(cfg.FrontendDir) {
			t.Fatal("explicit built frontend required for real-store pilot")
		}
	}
	server, err := NewServer(ctx, cfg, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	journalOptions := logintel.JournalOptions{Directory: filepath.Join(t.TempDir(), "originals"), Key: bytes.Repeat([]byte{9}, 32), MaxEvents: 1000, MaxBytes: 16 << 20}
	journal, err := logintel.NewJournal(journalOptions)
	if err != nil {
		t.Fatal(err)
	}
	server.Logs = &LogRuntime{Journal: journal, Backend: &logTestBackend{events: map[string]logintel.Event{}}}
	var live *networkRealStoreLab
	if realStore {
		live = newNetworkRealStoreLab(t, ctx)
		server.Logs.Backend = live.backend
	}
	api := httptest.NewTLSServer(server)
	defer func() { api.Close() }()
	server.Config.PublicURL = api.URL
	client := api.Client()
	defer func() { client.CloseIdleConnections() }()
	requester, reviewer := monitoringLoopSession(t, ctx, auth, BootstrapUser), monitoringLoopSession(t, ctx, auth, second)
	base := "/api/v1/workspaces/" + CoreWorkspace
	networkWindow := "?window=24h&to=" + data.To
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, code int) Object {
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", code)
	}
	connector := call(requester, "POST", base+"/connectors", Object{"name": "Original offline metadata asset", "kind": "telegraf", "site": "Network pilot"}, 0, 201)
	asset := call(requester, "POST", base+"/assets", Object{"name": "Original PCAP service", "source_id": "local:network:fixture", "connector_id": Str(connector, "id"), "site": "Network pilot", "type": "network"}, 0, 201)
	// A clearly labelled local alert supplies an actual incident asset boundary;
	// native metadata itself cannot create this availability occurrence.
	alert := NewObject(time.Now().UTC(), Object{"summary": "Original offline investigation exercise", "asset_id": Str(asset, "id"), "asset_name": Str(asset, "name"), "site": "Network pilot", "state": "firing", "severity": "warning", "signal_kind": "security", "acknowledged": false, "timeline": []Object{}})
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "alerts", alert, 0) }); err != nil {
		t.Fatal(err)
	}
	incident := call(requester, "POST", base+"/incidents", Object{"summary": "Original offline metadata exercise", "priority": "P3", "alert_id": Str(alert, "id")}, 0, 201)
	sources := []Object{}
	replays := []networkPilotReplay{}
	originals := map[string][]byte{}
	accepted := 0
	for _, engine := range []string{"zeek", "suricata"} {
		version, policy := data.Zeek, data.ZeekPolicy
		if engine == "suricata" {
			version, policy = data.Suricata, data.SuricataPolicy
		}
		p := networkintel.Profile{SamplingStatus: "unsampled", SensorID: "original-local", RunID: data.PCAP[:24], EngineVersion: version, PolicySHA256: policy, Mode: "offline", Assets: []string{Str(asset, "id")}, Paths: []string{"Original TEST-NET PCAP; no live capture"}, From: data.From, To: data.To, FreshnessSeconds: 180}
		source := call(requester, "POST", base+"/logs/sources", Object{"name": "Offline " + engine, "source_type": engine, "site": "Network pilot", "asset_id": Str(asset, "id"), "timezone": "UTC", "network_profile": p}, 0, 201)
		token := Str(source, "credential_token")
		path := base + "/logs/sources/" + Str(source, "id")
		call(requester, "POST", path+"/enable", Object{"reason": "self review prohibited"}, Num(source, "version"), 403)
		source = call(reviewer, "POST", path+"/enable", Object{"reason": "Original offline engine/version/policy/asset review"}, Num(source, "version"), 200)
		for _, entry := range data.Records[engine] {
			r := entry.Record
			r.ProfileHash = networkintel.Hash(p)
			if _, e := networkintel.Parse(Marshal(r), p, engine, time.Now().UTC()); e != nil {
				t.Fatal("native adapter validation", engine, r.Kind, e)
			}
			if r.NativeSHA256 != entry.NativeSHA {
				t.Fatal("native original fingerprint differs")
			}
			payload := Object{"source_id": Str(source, "id"), "events": []Object{{"event_id": entry.NativeSHA, "event": r}}}
			replays = append(replays, networkPilotReplay{token: token, payload: payload})
			for attempt := 0; attempt < 2; attempt++ {
				req, _ := http.NewRequestWithContext(ctx, "POST", api.URL+"/api/v1/logs/ingest/batch", bytes.NewReader(Marshal(payload)))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+token)
				response, e := client.Do(req)
				if e != nil {
					t.Fatal(e)
				}
				var out Object
				e = json.NewDecoder(response.Body).Decode(&out)
				response.Body.Close()
				if e != nil || response.StatusCode != 202 || Num(out, "accepted") != 1 {
					t.Fatal("native metadata ingress failed", response.StatusCode, out, e)
				}
				item := objectRows(out, "items")[0]
				originals[Str(item, "receipt_id")] = Marshal(r)
				if attempt == 1 && item["duplicate"] != true {
					t.Fatal("replay doubled metadata")
				}
				original, e := journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, Str(item, "receipt_id"))
				if e != nil || original.RawSHA256 != HashToken(string(Marshal(r))) {
					t.Fatal("canonical original custody lost", e)
				}
			}
			accepted++
		}
		snap := call(requester, "GET", base+"/network/sources/"+Str(source, "id")+networkWindow, nil, 0, 200)
		if Num(snap, "total") != int64(len(data.Records[engine])) {
			t.Fatal("native records not retained", snap)
		}
		if engine == "zeek" && len(objectRows(snap, "joins")) < 3 {
			t.Fatal("native DNS/TLS UID namespace joins missing", snap)
		}
		if engine == "suricata" && !realStore {
			findings := objectRows(snap, "findings")
			if len(findings) != 1 {
				t.Fatal("original marker finding missing", snap)
			}
			f := findings[0]
			findingPath := base + "/network/findings/" + Str(f, "id") + "/"
			f = call(requester, "POST", findingPath+"acknowledge", Object{"reason": "Review original benign marker"}, Num(f, "version"), 200)
			f = call(requester, "POST", findingPath+"assign", Object{"reason": "Transfer independent review ownership", "owner_id": second}, Num(f, "version"), 200)
			f = call(reviewer, "POST", findingPath+"investigate", Object{"reason": "Inspect native PCAP and metadata"}, Num(f, "version"), 200)
			f = call(reviewer, "POST", findingPath+"link-incident", Object{"reason": "Explicit original exercise relationship", "incident_id": Str(incident, "id")}, Num(f, "version"), 200)
			f = call(reviewer, "POST", findingPath+"disposition", Object{"reason": "Original benign offline rule confirmed", "disposition": "benign"}, Num(f, "version"), 200)
			f = call(reviewer, "POST", findingPath+"close", Object{"reason": "Exercise review complete"}, Num(f, "version"), 200)
			call(reviewer, "POST", findingPath+"close", Object{"reason": "stale version"}, Num(f, "version")-1, 412)
		}
		sources = append(sources, source)
	}
	network := call(requester, "GET", base+"/incidents/"+Str(incident, "id")+"/network"+networkWindow, nil, 0, 200)
	if len(objectRows(network, "sensors")) != 2 || len(objectRows(network, "assets")) != 1 {
		t.Fatal("common asset context missing", network)
	}
	if realStore {
		searchPath := networkPilotSearchPath(base, data.From, data.To)
		call(requester, "GET", searchPath, nil, 0, 503)
		if err = server.logCycle(ctx, CoreWorkspace); err != nil {
			t.Fatal("index outage prevented receipt retry", err)
		}
		live.assertPending(t, ctx, store, sources)
		// Reopen the actual PostgreSQL pool, protected journal, API and sessions.
		// The test process is not crashed; the index child was killed separately.
		dsn := store.Pool.Config().ConnString()
		api.Close()
		client.CloseIdleConnections()
		store.Pool.Close()
		store, err = Open(ctx, Config{DatabaseURL: dsn})
		if err != nil {
			t.Fatal("runtime reopen failed", err)
		}
		defer store.Pool.Close()
		auth = NewAuth(store)
		journal, err = logintel.NewJournal(journalOptions)
		if err != nil {
			t.Fatal("journal reopen failed", err)
		}
		server, err = NewServer(ctx, cfg, store, auth)
		if err != nil {
			t.Fatal("API reopen failed", err)
		}
		server.Logs = &LogRuntime{Journal: journal, Backend: live.backend}
		api = httptest.NewTLSServer(server)
		server.Config.PublicURL, client = api.URL, api.Client()
		live.start(t)
		live.indexWithWorker(t, ctx, server, sources, accepted)
		live.assertIndex(t, ctx, server, sources, originals, searchPath, requester, call)
		for _, replay := range replays {
			out := monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", "/api/v1/logs/ingest/batch", replay.payload, 0, replay.token, 202)
			if Num(out, "accepted") != 1 || objectRows(out, "items")[0]["duplicate"] != true {
				t.Fatal("restart replay changed identity")
			}
		}
		live.indexWithWorker(t, ctx, server, sources, accepted)
		result := call(requester, "GET", searchPath, nil, 0, 200)
		if Num(result, "count") != int64(accepted) || result["count_exact"] != true {
			t.Fatal("exact replay did not restore missing index copies")
		}
		live.assertReplay(t, ctx, server, sources, accepted)
		live.browser(t, ctx, api, requester, incident, data.From, data.To, accepted, "approved")
		live.finishFinding(t, ctx, server, requester, reviewer, second, incident, data.To, call)
	}
	var notifications int
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		return tx.sql.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE workspace_id=$1", CoreWorkspace).Scan(&notifications)
	})
	if err != nil || notifications != 0 {
		t.Fatal("point metadata created pages", notifications, err)
	}
	// Persist site revocation and prove the incident view loses both mappings.
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, e := pgx.Connect(ctx, ownerURL.String())
	if e != nil {
		t.Fatal("disposable owner for identity revocation unavailable")
	}
	defer owner.Close(context.Background())
	if _, err = owner.Exec(ctx, "UPDATE memberships SET sites=$3 WHERE workspace_id=$1 AND user_id=$2", CoreWorkspace, second, Marshal([]string{"foreign site"})); err != nil {
		t.Fatal(err)
	}
	network = call(requester, "GET", base+"/incidents/"+Str(incident, "id")+"/network", nil, 0, 200)
	if len(objectRows(network, "sensors")) != 0 {
		t.Fatal("revoked reviewer attribution persisted")
	}
	if realStore {
		live.assertRevoked(t, ctx, api, requester, reviewer, incident, sources, originals, data.From, data.To, call)
		live.browser(t, ctx, api, requester, incident, data.From, data.To, accepted, "revoked")
		t.Log("NETWORK_PILOT_EVIDENCE " + string(Marshal(live.evidence(accepted, data.PCAP))))
	}
	t.Log("NETWORK_PILOT_EVIDENCE " + string(Marshal(Object{"accepted_metadata": accepted, "duplicate_replay": true, "engines": Object{"zeek": data.Zeek, "suricata": data.Suricata}, "pcap_sha256": data.PCAP, "https_ingress": true, "non_owner_postgresql": true, "canonical_originals": "encrypted journal", "native_originals": "retained pilot manifest", "owned_finding_closed": true, "explicit_incident_link": true, "persisted_site_revocation": true, "automatic_notifications": notifications, "production_ready": false})))
}
