package platform

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/db"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/recovery"
	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelcontrol"
)

// Opt-in only. The launcher provides separate private source/target clusters
// and immutable VM/VL/vendor-tool images. Local SQL people and HTTP probes are
// labeled lab inputs; this does not commission an estate or release operations.
func TestMultistoreRecoveryInstalledSQLMetricsLogsOriginalsKeysAndCurrentAuthority(t *testing.T) {
	if os.Getenv("NOC_TEST_MULTISTORE") != "disposable-lab" {
		t.Skip("explicit disposable multi-store launcher absent")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	var settings struct {
		Directory string            `json:"directory"`
		Evidence  string            `json:"evidence"`
		Origins   map[string]string `json:"origins"`
		Passwords map[string]string `json:"passwords"`
	}
	settingsPath := os.Getenv("NOC_MULTISTORE_SETTINGS")
	raw, err := os.ReadFile(settingsPath)
	if err != nil || json.Unmarshal(raw, &settings) != nil || filepath.Dir(settings.Directory) != "/var/tmp" || !strings.HasPrefix(filepath.Base(settings.Directory), "noc-multistore-") || settings.Evidence != os.Getenv("NOC_MULTISTORE_EVIDENCE") {
		t.Fatal("private owned launcher settings required")
	}
	for _, origin := range settings.Origins {
		u, e := monitoringLoopOrigin(origin)
		if e != nil || u.Hostname() != "127.0.0.1" {
			t.Fatal("literal loopback store required")
		}
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string, value any) {
		t.Helper()
		data, err := json.MarshalIndent(value, "", "  ")
		check(err)
		check(evidence.Write(filepath.Join(settings.Evidence, name+".json"), data))
		t.Log("MULTISTORE_STAGE " + name)
	}
	helperRuns := 0
	helper := func(action, expected string, success bool) Object {
		t.Helper()
		helperRuns++
		argv := []string{"../../../scripts/multistore-lab-tools.py", "--settings", settingsPath, "--action", action}
		if expected != "" {
			argv = append(argv, "--expected-sha256", expected)
		}
		command := exec.CommandContext(ctx, "python3", argv...)
		output, err := command.CombinedOutput()
		check(os.WriteFile(filepath.Join(settings.Evidence, "helper-"+strconv.Itoa(helperRuns)+"-"+action+"-"+strconv.FormatBool(success)+".log"), output, 0600))
		if success && err != nil {
			t.Fatalf("owned store %s failed: %s", action, output)
		}
		if !success && err == nil {
			t.Fatal("untrusted store digest accepted")
		}
		if !success {
			return Object{"rejected": true}
		}
		var result Object
		check(json.Unmarshal(output, &result))
		return result
	}
	sourceOrigin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	check(err)
	targetOrigin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_RESTORE_ADMIN_URL"))
	check(err)
	if sourceOrigin.Host == targetOrigin.Host {
		t.Fatal("separate source/target clusters required")
	}
	store, reviewerID := disposableMonitoringDatabase(t, ctx, os.Getenv("NOC_TEST_ADMIN_URL"), sourceOrigin, false)
	sourceURL := *sourceOrigin
	sourceURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	sourceDSN := sourceURL.String()
	source, err := pgx.Connect(ctx, sourceDSN)
	check(err)
	defer source.Close(context.Background())
	execSQL := func(conn *pgx.Conn, sql string, args ...any) {
		t.Helper()
		_, err := conn.Exec(ctx, sql, args...)
		check(err)
	}
	secondWS, scopedID, removedID := ID(), ID(), ID()
	execSQL(source, "INSERT INTO workspaces(id,name) VALUES($1,'Disposable recovery second workspace')", secondWS)
	for _, id := range []string{scopedID, removedID} {
		execSQL(source, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,'Recovery fixture person','local',$2)", id, id)
	}
	for _, ws := range []string{CoreWorkspace, secondWS} {
		if ws == secondWS {
			execSQL(source, "INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$3,'admin'),($2,$3,'lead')", BootstrapUser, reviewerID, ws)
		}
		execSQL(source, `INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES($1,$3,'operator','["East","West"]'::jsonb),($2,$3,'operator','["East"]'::jsonb)`, scopedID, removedID, ws)
	}
	for _, key := range []string{"NOC_TELEMETRY_URL", "NOC_TELEMETRY_CAPACITY_FILE", "NOC_LOGS_URL"} {
		t.Setenv(key, "")
	}
	vm, err := NewVictoriaMetrics(settings.Origins["vm_source"], settings.Passwords["vm"], []string{"127.0.0.1"}, true)
	check(err)
	defer vm.Client.CloseIdleConnections()
	vl, err := logintel.NewVictoriaLogs(settings.Origins["vl_source"], settings.Passwords["vl"], []string{"127.0.0.1"}, true)
	check(err)
	defer vl.Client.CloseIdleConnections()
	private := t.TempDir()
	custody := filepath.Join(private, "separate-key-custody")
	check(os.Mkdir(custody, 0700))
	logKeyPath := filepath.Join(private, "log-key")
	_, err = recovery.GenerateStorageKey(logKeyPath)
	check(err)
	logKey, err := recovery.ReadStorageKey(logKeyPath)
	check(err)
	logDerived, err := logKey.DeriveKey("noc/log-journal/v1")
	check(err)
	journalOptions := logintel.JournalOptions{Directory: filepath.Join(private, "source-journal"), Key: logDerived, MaxBytes: 16 << 20, MaxEvents: 100, MaxWorkspaceBytes: 8 << 20, MaxWorkspaceEvents: 50}
	journal, err := logintel.NewJournal(journalOptions)
	check(err)
	auth := NewAuth(store)
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, store, auth)
	check(err)
	server.Telemetry = vm
	server.Logs = &LogRuntime{Backend: vl, Journal: journal, Requests: make(chan struct{}, 8)}
	nativeTrust := sentinelTrust(t)
	server.Sentinel = nativeTrust.runtime
	var capture monitoringLoopCapture
	apiHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/telegraf") {
			server.ServeHTTP(w, r)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
		r.Body.Close()
		if err != nil || len(raw) > 1<<20 {
			http.Error(w, "lab capture bound", 413)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		status := &monitoringLoopWriter{ResponseWriter: w}
		server.ServeHTTP(status, r)
		capture.record(raw, status.code)
	})
	api := sentinelLogsTLSHost(t, apiHandler, nativeTrust)
	server.Config.PublicURL = api.URL
	client := api.Client()
	client.Timeout = 15 * time.Second
	defer client.CloseIdleConnections()
	operator := monitoringLoopSession(t, ctx, auth, BootstrapUser)
	reviewer := monitoringLoopSession(t, ctx, auth, reviewerID)
	scoped := monitoringLoopSession(t, ctx, auth, scopedID)
	removed := monitoringLoopSession(t, ctx, auth, removedID)
	call := func(actor monitoringLoopActor, method, path string, body any, version int64, expected int) Object {
		t.Helper()
		return monitoringLoopCall(t, ctx, client, api.URL, actor, method, path, body, version, "", expected)
	}
	base := func(ws string) string { return "/api/v1/workspaces/" + ws }
	nativeConnector := call(operator, "POST", base(CoreWorkspace)+"/connectors", Object{"name": "Recovery fixture native enrollment", "kind": "telegraf", "site": "East"}, 0, 201)
	nativeAsset := call(operator, "POST", base(CoreWorkspace)+"/assets", Object{"name": "Recovery fixture native host", "source_id": "lab:recovery:native-host", "connector_id": Str(nativeConnector, "id"), "site": "East", "type": "server"}, 0, 201)
	nativeBase := base(CoreWorkspace) + "/sentinel"
	nativeProposal := call(operator, "POST", nativeBase+"/enrollments", Object{"site": "East", "asset_id": Str(nativeAsset, "id"), "hostname": "recovery-native-host", "configuration_yaml": sentinelTestManaged}, 0, 201)
	nativeApproval := call(reviewer, "POST", nativeBase+"/enrollments/"+Str(nativeProposal, "id")+"/approve", Object{}, Num(nativeProposal, "version"), 200)
	nativeTokenPath := filepath.Join(private, "native-enrollment-token")
	check(os.WriteFile(nativeTokenPath, []byte(Str(nativeApproval, "enrollment_token")+"\n"), 0600))
	nativeConfig := sentinelEndpointConfig(t, api, nativeTrust)
	nativeEnrollment, err := sentinel.Enroll(ctx, nativeConfig, nativeTokenPath, "recovery-native-host")
	check(err)
	nativeIdentity, err := sentinel.LoadIdentity(nativeConfig)
	check(err)
	defer nativeIdentity.Close()
	nativeClient, err := sentinel.NewClient(nativeConfig, nativeIdentity)
	check(err)
	defer nativeClient.Close()
	approvedConfig, _, err := nativeClient.Configuration(ctx)
	check(err)
	check(nativeClient.AcknowledgeConfiguration(ctx, sentinel.ConfigurationAck{Revision: approvedConfig.Revision, SHA256: approvedConfig.SHA256, State: "applied"}))
	nativeQueue, err := sentinel.OpenOutbox(sentinel.QueueConfig{Directory: filepath.Join(private, "native-queue"), MaxBytes: 16 << 20, MaxEvents: 10, ReserveBytes: 1 << 20}, nativeEnrollment.AgentID, nativeIdentity.CertificateSHA256)
	check(err)
	defer nativeQueue.Close()
	nativeSample := sentinelLocalSample()
	nativeSample.ConfigRevision, nativeSample.ConfigSHA256 = approvedConfig.Revision, approvedConfig.SHA256
	_, err = nativeQueue.Enqueue(ctx, nativeSample)
	check(err)
	nativePending, err := nativeQueue.Next()
	check(err)
	nativeReceipt, err := nativeClient.Send(ctx, nativePending)
	check(err)
	check(nativeQueue.Acknowledge(nativePending, nativeReceipt))
	nativeRequest := nativePending.Request
	nativeCanonical, err := sentinel.CanonicalSampleBytes(nativeRequest)
	check(err)
	nativeHash := sentinel.PayloadSHA256(nativeCanonical)
	if nativeReceipt.EventID != nativeRequest.EventID || nativeReceipt.SHA256 != nativeHash || nativeReceipt.State != "accepted" {
		t.Fatal("actual native recovery fixture receipt differs from its original")
	}
	if worked, err := server.ProcessSentinelSamples(ctx, CoreWorkspace, 1); err != nil || worked != 1 {
		t.Fatal("actual native recovery fixture failed VM projection", worked, err)
	}
	var nativeSQL Object
	check(store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		nativeSQL, err = tx.sentinelGet(ctx, "sentinel_samples", nativeRequest.EventID)
		return err
	}))
	if Str(nativeSQL, "state") != "indexed" || Num(nativeSQL, "projection_offset") != int64(len(nativeRequest.Sample.Measurements)) {
		t.Fatal("native source receipt/projection was not settled before backup")
	}
	nativeOriginal, err := server.Sentinel.Journal.Get(ctx, CoreWorkspace, nativeEnrollment.AgentID, nativeRequest.EventID, nativeHash)
	check(err)
	if !bytes.Equal(nativeOriginal, nativeCanonical) {
		t.Fatal("native source encrypted original differs from accepted canonical sample")
	}
	write("01b-actual-native-sample", Object{"workspace": CoreWorkspace, "site": "East", "agent_id": nativeEnrollment.AgentID, "event_id": nativeRequest.EventID, "sha256": nativeHash, "sequence": nativeRequest.Sample.Sequence, "actual_tls_client": true, "sql_receipt_indexed": true, "exact_encrypted_original": true, "actual_vm_projection": true, "synthetic_client_sample": true, "production_ready": false})
	ca := filepath.Join(private, "api-ca.pem")
	check(os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw}), 0600))
	version, err := exec.CommandContext(ctx, "/usr/bin/telegraf", "--version").Output()
	check(err)
	if !strings.HasPrefix(string(version), "Telegraf 1.40.3 ") {
		t.Fatal("reviewed Telegraf version required")
	}
	probe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		io.WriteString(w, "disposable recovery probe\n")
	}))
	defer probe.Close()
	for _, ws := range []string{CoreWorkspace, secondWS} {
		connector := call(operator, "POST", base(ws)+"/connectors", Object{"name": "Recovery lab Telegraf", "kind": "telegraf", "site": "East"}, 0, 201)
		token := Str(connector, "credential_token")
		asset := call(operator, "POST", base(ws)+"/assets", Object{"name": "Recovery fixture probe", "source_id": "lab:recovery:" + ws, "connector_id": Str(connector, "id"), "site": "East", "type": "service_probe"}, 0, 201)
		path := base(ws) + "/connectors/" + Str(connector, "id")
		connector = call(operator, "POST", path+"/collector-propose", Object{"template": "probe_http", "asset_id": Str(asset, "id"), "settings_json": string(Marshal(Object{"url": probe.URL})), "max_age_seconds": "3600", "reason": "Disposable recovery qualification"}, Num(connector, "version"), 200)
		connector = call(reviewer, "POST", path+"/collector-approve", Object{}, Num(connector, "version"), 200)
		config := Str(call(operator, "GET", path+"/collector-config", nil, 0, 200), "config")
		if strings.Count(config, "interval = \"60s\"") != 1 || strings.Count(config, "flush_interval = \"10s\"") != 1 || strings.Count(config, "  data_format = \"json\"") != 1 {
			t.Fatal("collector export contract changed")
		}
		config = strings.Replace(config, "interval = \"60s\"", "interval = \"2s\"", 1)
		config = strings.Replace(config, "flush_interval = \"10s\"", "flush_interval = \"1s\"", 1)
		config = strings.Replace(config, "  data_format = \"json\"", "  tls_ca = "+strconv.Quote(ca)+"\n  insecure_skip_verify = false\n  data_format = \"json\"", 1)
		conf := filepath.Join(private, ws+".conf")
		check(os.WriteFile(conf, []byte(config), 0600))
		priorCount := capture.count()
		agent := monitoringLoopAgent{t: t, ctx: ctx, executable: "/usr/bin/telegraf", config: conf, token: token}
		func() {
			defer agent.stop()
			agent.start()
			monitoringLoopAwait(t, ctx, "actual Telegraf accepted delivery", func() bool { return capture.count() > priorCount })
		}()
	}
	write("01-actual-metric-ingress", Object{"telegraf": strings.TrimSpace(string(version)), "frames": capture.frames(), "rejected": capture.failures(), "workspace_count": 2, "api_trust": "explicit test CA; TLS verification enabled", "identity": "local development-profile SQL fixtures"})
	workerContext, workerCancel := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	workerErrors := make(chan string, 32)
	go func() {
		defer close(workerDone)
		server.RunLogWorker(workerContext, func(err error) {
			select {
			case workerErrors <- err.Error():
			default:
			}
		})
	}()
	defer func() { workerCancel(); <-workerDone }()
	type originalRecord struct {
		WS, Site, ID, Producer, Raw, EvidenceID string
		Event                                   logintel.Event
	}
	originals := []originalRecord{}
	now := time.Now().UTC().Truncate(time.Second)
	for _, ws := range []string{CoreWorkspace, secondWS} {
		for _, site := range []string{"East", "West"} {
			src := call(operator, "POST", base(ws)+"/logs/sources", Object{"name": "Recovery fixture " + site, "source_type": "application", "site": site, "timezone": "UTC"}, 0, 201)
			token := Str(src, "credential_token")
			call(reviewer, "POST", base(ws)+"/logs/sources/"+Str(src, "id")+"/enable", Object{"reason": "Independent fixture review"}, Num(src, "version"), 200)
			incident := call(operator, "POST", base(ws)+"/incidents", Object{"summary": "Disposable held log recovery", "priority": "P3", "site": site}, 0, 201)
			ids := []string{}
			for _, day := range []int{1, 0} {
				producer := ID()
				stamp := now.Add(-time.Duration(day) * 24 * time.Hour)
				message := string(Marshal(Object{"timestamp": Stamp(stamp), "level": "error", "message": "disposable multistore recovery password=fixture-value " + site, "workspace_id": ID()})) + "\n"
				encoded := base64.StdEncoding.EncodeToString([]byte(message))
				accepted := monitoringLoopCall(t, ctx, client, api.URL, monitoringLoopActor{}, "POST", "/api/v1/logs/ingest", logBatch{SourceID: Str(src, "id"), Events: []LogInput{{EventID: producer, RawBase64: &encoded}}}, 0, token, 202)
				if Num(accepted, "accepted") != 1 {
					t.Fatal("log journal acceptance missing")
				}
				id := logEventID(ws, Str(src, "id"), producer)
				ids = append(ids, id)
				event, err := journal.Get(ctx, logintel.Scope{WorkspaceID: ws}, id)
				check(err)
				if event.RawSHA256 != HashToken(message) || !event.Timestamp.Equal(stamp) || (day == 1 && event.IngestionMetadata["late_arrival"] != true) {
					t.Fatal("exact original or historical clock lost")
				}
				originals = append(originals, originalRecord{WS: ws, Site: site, ID: id, Producer: producer, Raw: message, Event: event})
			}
			preserved := call(operator, "POST", base(ws)+"/logs/evidence", Object{"incident_id": Str(incident, "id"), "event_ids": ids, "reason": "Recovery lab exact originals", "custody_reference": "disposable:multistore"}, 0, 201)
			for i := range originals {
				if originals[i].WS == ws && originals[i].Site == site {
					originals[i].EvidenceID = Str(preserved, "id")
				}
			}
		}
		call(operator, "POST", base(ws)+"/retention/holds", Object{"target_kind": "workspace", "target_id": ws, "case_ref": "disposable-original-hold", "reason": "Retain the complete fixture workspace"}, 0, 200)
	}
	monitoringLoopAwait(t, ctx, "all actual log receipts indexed", func() bool {
		for _, record := range originals {
			var state string
			if source.QueryRow(ctx, "SELECT data->>'state' FROM log_records WHERE workspace_id=$1 AND kind='receipt' AND id=$2", record.WS, record.ID).Scan(&state) != nil || state != "indexed" {
				return false
			}
		}
		return true
	})
	workerCancel()
	<-workerDone
	if len(workerErrors) > 0 {
		t.Fatal("real log worker reported failure: " + <-workerErrors)
	}
	for _, record := range originals {
		event, err := vl.Get(ctx, logintel.Scope{WorkspaceID: record.WS}, record.ID)
		check(err)
		if event.RawSHA256 != record.Event.RawSHA256 || !event.Timestamp.Equal(record.Event.Timestamp) || strings.Contains(event.Message, "fixture-value") {
			t.Fatal("actual masked projection differs")
		}
		call(operator, "GET", base(record.WS)+"/logs/events/"+record.ID, nil, 0, 200)
	}
	// Capture current SQL checkpoints only after accepted work is completely
	// drained. No worker or collector runs across the common backup boundary.
	cpPublic, cpPrivate, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	cpDir := filepath.Join(settings.Evidence, "checkpoints")
	check(os.Mkdir(cpDir, 0700))
	index := recovery.CheckpointIndex{SchemaVersion: 1, Workspaces: []recovery.IndexEntry{}}
	checkpoints := map[string]evidence.Verified{}
	for _, ws := range []string{CoreWorkspace, secondWS} {
		result := call(operator, "POST", base(ws)+"/retention/checkpoints", Object{"reason": "Quiesced multi-store fixture boundary"}, 0, 200)
		var source evidence.Source
		check(json.Unmarshal(Marshal(result), &source))
		sealed, err := evidence.Seal(source, cpPrivate, time.Now())
		check(err)
		check(evidence.Write(filepath.Join(cpDir, ws+".json"), sealed))
		verified, err := evidence.Verify(sealed, cpPublic, evidence.Hash(sealed), time.Now())
		check(err)
		checkpoints[ws] = verified
		index.Workspaces = append(index.Workspaces, recovery.IndexEntry{WorkspaceID: ws, CheckpointSHA256: evidence.Hash(sealed)})
	}
	api.Close()
	barrier := Stamp(time.Now())
	installationSource, err := CaptureInstallation(ctx, sourceDSN, cpDir, index, cpPublic, "Quiesced real multi-store lab")
	check(err)
	installationPublic, installationPrivate, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	installationRaw, err := recovery.SealInstallation(installationSource, installationPrivate, time.Now())
	check(err)
	installation, err := recovery.VerifyInstallation(installationRaw, installationPublic, evidence.Hash(installationRaw), time.Now())
	check(err)
	check(evidence.Write(filepath.Join(settings.Evidence, "installation.signed.json"), installationRaw))
	archiveDir := filepath.Join(private, "sql-archive")
	pgBin := os.Getenv("NOC_PG_BIN")
	preserved, err := CapturePreservation(ctx, sourceDSN, recovery.BackupOptions{Directory: archiveDir, PGBin: pgBin}, installation, cpDir, cpPublic, "Shared quiesced backup boundary")
	check(err)
	backupPublic, backupPrivate, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	backupRaw, err := recovery.SealBackup(preserved.Backup, backupPrivate, time.Now())
	check(err)
	backup, err := recovery.VerifyBackup(backupRaw, backupPublic, evidence.Hash(backupRaw), time.Now())
	check(err)
	preservePublic, preservePrivate, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	preserveRaw, err := recovery.SealPreservation(preserved, backup, installation, preservePrivate, time.Now())
	check(err)
	preservation, err := recovery.VerifyPreservation(preserveRaw, preservePublic, evidence.Hash(preserveRaw), backup, installation, time.Now())
	check(err)
	check(ValidatePreservationOrigins(preserved, backup, installation, cpDir, cpPublic))
	check(evidence.Write(filepath.Join(settings.Evidence, "backup.signed.json"), backupRaw))
	check(evidence.Write(filepath.Join(settings.Evidence, "preservation.signed.json"), preserveRaw))
	sqlKeyPath := filepath.Join(private, "sql-storage-key")
	_, err = recovery.GenerateStorageKey(sqlKeyPath)
	check(err)
	sqlKey, err := recovery.ReadStorageKey(sqlKeyPath)
	check(err)
	protectedOptions := recovery.StorageOptions{Directory: filepath.Join(settings.Evidence, "encrypted-sql"), PGBin: pgBin, Reason: "Real encrypted SQL recovery lab"}
	storageSource, err := recovery.ProtectBackup(ctx, filepath.Join(archiveDir, "database.dump"), backup, sqlKey, protectedOptions)
	check(err)
	storagePublic, storagePrivate, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	storageRaw, err := recovery.SealStorage(storageSource, storagePrivate, time.Now())
	check(err)
	storage, err := recovery.VerifyStorage(storageRaw, storagePublic, evidence.Hash(storageRaw), time.Now())
	check(err)
	check(evidence.Write(filepath.Join(settings.Evidence, "storage.signed.json"), storageRaw))
	write("signing-public-trust", Object{"format": "multistore-lab-public-trust-v1", "keys_base64": map[string]string{"checkpoint": base64.StdEncoding.EncodeToString(cpPublic), "installation": base64.StdEncoding.EncodeToString(installationPublic), "backup": base64.StdEncoding.EncodeToString(backupPublic), "preservation": base64.StdEncoding.EncodeToString(preservePublic), "storage": base64.StdEncoding.EncodeToString(storagePublic)}, "independent_human_acceptance": false})
	journalBackup := filepath.Join(settings.Evidence, "journal-backup")
	journalManifest, err := journal.ExportBackup(ctx, journalBackup)
	check(err)
	nativeJournalBackup := filepath.Join(settings.Evidence, "native-journal-backup")
	nativeJournalInventory := multistoreCopySentinelJournal(t, nativeTrust.cfg.JournalDirectory, nativeJournalBackup)
	nativeStorageKeyPath := nativeTrust.cfg.StorageKeyFile
	nativeStorageKey, err := recovery.ReadStorageKey(nativeStorageKeyPath)
	check(err)
	nativeStorageKeyID := nativeStorageKey.ID()
	nativeCustodyKeyPath := filepath.Join(custody, "native-sentinel-storage-key")
	nativeStorageKeyBytes, err := os.ReadFile(nativeStorageKeyPath)
	check(err)
	check(os.WriteFile(nativeCustodyKeyPath, nativeStorageKeyBytes, 0600))
	nativeCustodyBytes, err := os.ReadFile(nativeCustodyKeyPath)
	check(err)
	if !bytes.Equal(nativeStorageKeyBytes, nativeCustodyBytes) {
		t.Fatal("independent native Sentinel key custody copy differs")
	}
	storeCapture := helper("capture", "", true)
	storeManifest, err := os.ReadFile(filepath.Join(settings.Evidence, "store-backup.json"))
	check(err)
	storeHash := HashToken(string(storeManifest))
	write("02-quiesced-boundary", Object{"barrier_at": barrier, "completed_at": Stamp(time.Now()), "store_manifest_sha256": storeHash, "journal_manifest_sha256": journalManifest.ManifestSHA256, "native_journal_inventory": nativeJournalInventory, "native_storage_key_id": nativeStorageKeyID, "native_sample": Object{"workspace": CoreWorkspace, "agent_id": nativeEnrollment.AgentID, "event_id": nativeRequest.EventID, "sha256": nativeHash, "sequence": nativeRequest.Sample.Sequence}, "sql_backup_sha256": backup.SHA256, "installation_sha256": installation.SHA256, "preservation_sha256": preservation.SHA256, "storage_sha256": storage.SHA256, "logs": originals, "stores": storeCapture, "source_checkpoint_count": 2, "original_count": len(originals), "production_release": false})
	// Separate private custody is actual copied key material. Remove originals
	// and the plaintext dump; the successful recovery uses only custody copies.
	for _, path := range []string{logKeyPath, sqlKeyPath, nativeStorageKeyPath} {
		raw, err := os.ReadFile(path)
		check(err)
		check(os.WriteFile(filepath.Join(custody, filepath.Base(path)), raw, 0600))
		check(os.Remove(path))
		if _, err = recovery.ReadStorageKey(path); err == nil {
			t.Fatal("missing storage key accepted")
		}
	}
	nativeStorageKey = recovery.StorageKey{}
	nativeStorageKeyBytes = nil
	check(os.Remove(filepath.Join(archiveDir, "database.dump")))
	logDerived = nil
	logKey = recovery.StorageKey{}
	sqlKey = recovery.StorageKey{}
	recoveredSQL, err := recovery.ReadStorageKey(filepath.Join(custody, filepath.Base(sqlKeyPath)))
	check(err)
	cipherPath := filepath.Join(protectedOptions.Directory, "database.dump.gpg")
	cipherBytes, err := os.ReadFile(cipherPath)
	check(err)
	corrupted := append([]byte(nil), cipherBytes...)
	corrupted[len(corrupted)/2] ^= 1
	check(os.WriteFile(cipherPath, corrupted, 0600))
	if err = recovery.CheckProtectedBackup(ctx, protectedOptions.Directory, "", storage, backup, recoveredSQL); err == nil {
		t.Fatal("altered SQL ciphertext accepted")
	}
	check(os.WriteFile(cipherPath, cipherBytes, 0600))
	wrongPath := filepath.Join(private, "wrong-key")
	_, err = recovery.GenerateStorageKey(wrongPath)
	check(err)
	wrongKey, err := recovery.ReadStorageKey(wrongPath)
	check(err)
	wrongOptions := protectedOptions
	wrongOptions.Directory = filepath.Join(private, "wrong-decrypted")
	if err = recovery.DecryptBackup(ctx, protectedOptions.Directory, storage, backup, wrongKey, wrongOptions); err == nil {
		t.Fatal("wrong SQL key accepted")
	}
	if _, err = os.Stat(filepath.Join(wrongOptions.Directory, "database.dump")); !os.IsNotExist(err) {
		t.Fatal("wrong-key recovery published an archive")
	}
	decryptedOptions := protectedOptions
	decryptedOptions.Directory = filepath.Join(private, "decrypted-sql")
	check(recovery.DecryptBackup(ctx, protectedOptions.Directory, storage, backup, recoveredSQL, decryptedOptions))
	helper("restore", strings.Repeat("0", 64), false)
	var vendorFile string
	check(filepath.WalkDir(filepath.Join(settings.Directory, "vm-backup"), func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type().IsRegular() && vendorFile == "" {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if info.Size() > 0 && info.Size() < 4<<20 {
				vendorFile = path
			}
		}
		return nil
	}))
	if vendorFile == "" {
		t.Fatal("actual vendor backup contains no bounded data file")
	}
	vendorBytes, err := os.ReadFile(vendorFile)
	check(err)
	vendorCorrupt := append([]byte(nil), vendorBytes...)
	vendorCorrupt[0] ^= 1
	check(os.WriteFile(vendorFile, vendorCorrupt, 0600))
	helper("restore", storeHash, false)
	check(os.WriteFile(vendorFile, vendorBytes, 0600))
	storeRestore := helper("restore", storeHash, true)
	if _, err = logintel.VerifyJournalBackup(ctx, journalBackup, strings.Repeat("0", 64)); err == nil {
		t.Fatal("untrusted journal digest accepted")
	}
	var journalBackupFile string
	for _, file := range journalManifest.Files {
		if strings.HasSuffix(file.Path, ".log") {
			journalBackupFile = filepath.Join(journalBackup, file.Path)
			break
		}
	}
	if journalBackupFile == "" {
		t.Fatal("actual journal ciphertext missing")
	}
	journalBytes, err := os.ReadFile(journalBackupFile)
	check(err)
	journalCorrupt := append([]byte(nil), journalBytes...)
	journalCorrupt[len(journalCorrupt)/2] ^= 1
	check(os.WriteFile(journalBackupFile, journalCorrupt, 0600))
	if _, err = logintel.VerifyJournalBackup(ctx, journalBackup, journalManifest.ManifestSHA256); err == nil {
		t.Fatal("altered journal ciphertext accepted")
	}
	check(os.WriteFile(journalBackupFile, journalBytes, 0600))
	restoredJournalDir := filepath.Join(private, "target-journal")
	check(logintel.RestoreJournalBackup(ctx, journalBackup, restoredJournalDir, journalManifest.ManifestSHA256, 0))
	wrongDerived, err := wrongKey.DeriveKey("noc/log-journal/v1")
	check(err)
	wrongJournalDir := filepath.Join(private, "wrong-journal")
	check(logintel.RestoreJournalBackup(ctx, journalBackup, wrongJournalDir, journalManifest.ManifestSHA256, 0))
	wrongJournalOptions := journalOptions
	wrongJournalOptions.Directory = wrongJournalDir
	wrongJournalOptions.Key = wrongDerived
	wrongJournal, wrongErr := logintel.NewJournal(wrongJournalOptions)
	if wrongErr == nil {
		_, wrongErr = wrongJournal.Get(ctx, logintel.Scope{WorkspaceID: originals[0].WS}, originals[0].ID)
	}
	if wrongErr == nil {
		t.Fatal("wrong journal encryption key accepted")
	}
	recoveredLog, err := recovery.ReadStorageKey(filepath.Join(custody, filepath.Base(logKeyPath)))
	check(err)
	recoveredDerived, err := recoveredLog.DeriveKey("noc/log-journal/v1")
	check(err)
	recoveredNativeKey, err := recovery.ReadStorageKey(nativeCustodyKeyPath)
	check(err)
	if recoveredNativeKey.ID() != nativeStorageKeyID {
		t.Fatal("independently recovered native storage key identity differs")
	}
	recoveredNativeDerived, err := recoveredNativeKey.DeriveKey("noc/sentinel-sample-journal/v1")
	check(err)
	targetNativeJournalDirectory := filepath.Join(private, "target-native-journal")
	if got := multistoreCopySentinelJournal(t, nativeJournalBackup, targetNativeJournalDirectory); !bytes.Equal(Marshal(got), Marshal(nativeJournalInventory)) {
		t.Fatal("restored native journal inventory differs from the quiesced backup")
	}
	targetNativeJournal, err := sentinelcontrol.NewJournal(targetNativeJournalDirectory, recoveredNativeDerived, 16<<20, 100)
	check(err)
	restoredNativeOriginal, err := targetNativeJournal.Get(ctx, CoreWorkspace, nativeEnrollment.AgentID, nativeRequest.EventID, nativeHash)
	check(err)
	if !bytes.Equal(restoredNativeOriginal, nativeCanonical) {
		t.Fatal("restored native Sentinel original differs from accepted canonical bytes")
	}
	wrongNativeDerived, err := wrongKey.DeriveKey("noc/sentinel-sample-journal/v1")
	check(err)
	wrongNativeDirectory := filepath.Join(private, "wrong-native-journal")
	if got := multistoreCopySentinelJournal(t, nativeJournalBackup, wrongNativeDirectory); !bytes.Equal(Marshal(got), Marshal(nativeJournalInventory)) {
		t.Fatal("wrong-key native negative control changed backup bytes")
	}
	wrongNativeJournal, err := sentinelcontrol.NewJournal(wrongNativeDirectory, wrongNativeDerived, 16<<20, 100)
	check(err)
	if _, err = wrongNativeJournal.Get(ctx, CoreWorkspace, nativeEnrollment.AgentID, nativeRequest.EventID, nativeHash); err == nil {
		t.Fatal("wrong native Sentinel storage key accepted encrypted original")
	}
	targetJournalOptions := journalOptions
	targetJournalOptions.Directory = restoredJournalDir
	targetJournalOptions.Key = recoveredDerived
	targetJournal, err := logintel.NewJournal(targetJournalOptions)
	check(err)
	targetAdmin, err := pgx.Connect(ctx, os.Getenv("NOC_TEST_RESTORE_ADMIN_URL"))
	check(err)
	t.Cleanup(func() { targetAdmin.Close(context.Background()) })
	targetName := "noc_multistore_restore_" + Token()[:12]
	roleName := "noc_multistore_runtime_" + Token()[:12]
	targetIdent, roleIdent := pgx.Identifier{targetName}.Sanitize(), pgx.Identifier{roleName}.Sanitize()
	execSQL(targetAdmin, "CREATE DATABASE "+targetIdent)
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		_, err := targetAdmin.Exec(cleanup, "DROP DATABASE "+targetIdent+" WITH (FORCE)")
		if err != nil {
			t.Error("owned restored database cleanup failed")
		}
		_, err = targetAdmin.Exec(cleanup, "DROP ROLE IF EXISTS "+roleIdent)
		if err != nil {
			t.Error("owned restored runtime cleanup failed")
		}
	})
	targetURL := *targetOrigin
	targetURL.Path = "/" + targetName
	targetDSN := targetURL.String()
	toolEnv, err := recovery.PostgresToolEnv(targetDSN)
	check(err)
	restoreCommand := exec.CommandContext(ctx, filepath.Join(pgBin, "pg_restore"), "--dbname="+targetName, "--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges", filepath.Join(decryptedOptions.Directory, "database.dump"))
	restoreCommand.Env = toolEnv
	restoreOutput, err := restoreCommand.CombinedOutput()
	check(os.WriteFile(filepath.Join(settings.Evidence, "actual-pg-restore.log"), restoreOutput, 0600))
	check(err)
	inspection, err := recovery.InspectPreservedRestore(ctx, targetDSN, preservation, backup, installation)
	check(err)
	if !inspection.CurrentSnapshotVerified || inspection.ReleaseSupported {
		t.Fatal("full pre-quarantine SQL verification missing")
	}
	write("03-actual-new-target-restores", Object{"inspection": inspection, "stores": storeRestore, "recovered_sql_key_id": recoveredSQL.ID(), "recovered_log_key_id": recoveredLog.ID(), "recovered_native_key_id": recoveredNativeKey.ID(), "native_original_restored": true, "native_key_restored_from_separate_custody": true, "original_key_files_removed": true, "source_plaintext_dump_removed": true, "wrong_sql_key_rejected": true, "wrong_journal_key_rejected": true, "wrong_native_key_rejected": true, "untrusted_journal_and_store_digests_rejected": true})
	write("artifact-integrity-negatives", Object{"altered_sql_ciphertext_rejected": true, "altered_journal_ciphertext_rejected": true, "altered_vendor_backup_file_rejected": true})
	target, err := pgx.Connect(ctx, targetDSN)
	check(err)
	defer target.Close(context.Background())
	var restoredNativeSQL []byte
	check(target.QueryRow(ctx, "SELECT data FROM sentinel_samples WHERE workspace_id=$1 AND id=$2", CoreWorkspace, nativeRequest.EventID).Scan(&restoredNativeSQL))
	var restoredNativeReceipt Object
	check(json.Unmarshal(restoredNativeSQL, &restoredNativeReceipt))
	if Str(restoredNativeReceipt, "sha256") != nativeHash || Str(restoredNativeReceipt, "agent_id") != nativeEnrollment.AgentID || Str(restoredNativeReceipt, "state") != "indexed" || Num(restoredNativeReceipt, "projection_offset") != int64(len(nativeRequest.Sample.Measurements)) {
		t.Fatal("restored native SQL receipt does not match its encrypted original/projection")
	}
	// Real changed SQL content must fail the complete restore verifier even
	// though all record IDs still exist. Restore the exact bytes, then recheck.
	var oldData []byte
	check(target.QueryRow(ctx, "SELECT data FROM log_records WHERE workspace_id=$1 AND kind='receipt' AND id=$2", originals[0].WS, originals[0].ID).Scan(&oldData))
	execSQL(target, "UPDATE log_records SET data=jsonb_set(data,'{payload_sha256}',to_jsonb('altered'::text)) WHERE workspace_id=$1 AND kind='receipt' AND id=$2", originals[0].WS, originals[0].ID)
	if _, err = recovery.InspectPreservedRestore(ctx, targetDSN, preservation, backup, installation); err == nil {
		t.Fatal("altered restored receipt passed full SQL verification")
	}
	execSQL(target, "UPDATE log_records SET data=$3 WHERE workspace_id=$1 AND kind='receipt' AND id=$2", originals[0].WS, originals[0].ID, oldData)
	_, err = recovery.InspectPreservedRestore(ctx, targetDSN, preservation, backup, installation)
	check(err)
	targetVL, err := logintel.NewVictoriaLogs(settings.Origins["vl_target"], settings.Passwords["vl"], []string{"127.0.0.1"}, true)
	check(err)
	defer targetVL.Client.CloseIdleConnections()
	for _, record := range originals {
		original, err := targetJournal.Get(ctx, logintel.Scope{WorkspaceID: record.WS}, record.ID)
		check(err)
		if !reflect.DeepEqual(original, record.Event) || original.RawSHA256 != HashToken(record.Raw) {
			t.Fatal("restored decrypted original differs")
		}
		before, err := vl.Get(ctx, logintel.Scope{WorkspaceID: record.WS}, record.ID)
		check(err)
		after, err := targetVL.Get(ctx, logintel.Scope{WorkspaceID: record.WS}, record.ID)
		check(err)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("actual restored log projection differs")
		}
		bundle, err := targetJournal.ReadEvidence(ctx, logintel.Scope{WorkspaceID: record.WS}, record.EvidenceID)
		check(err)
		beforeBundle, err := journal.ReadEvidence(ctx, logintel.Scope{WorkspaceID: record.WS}, record.EvidenceID)
		check(err)
		if !reflect.DeepEqual(bundle, beforeBundle) {
			t.Fatal("restored preserved evidence differs")
		}
		_, err = logintel.VerifyEvidence(bundle, beforeBundle.ManifestSHA256)
		check(err)
		otherWS := CoreWorkspace
		if record.WS == CoreWorkspace {
			otherWS = secondWS
		}
		if _, err = targetVL.Get(ctx, logintel.Scope{WorkspaceID: otherWS}, record.ID); err == nil {
			t.Fatal("restored log crossed workspace")
		}
		if _, err = targetJournal.Get(ctx, logintel.Scope{WorkspaceID: record.WS, Sites: []string{"Elsewhere"}}, record.ID); err == nil {
			t.Fatal("restored journal crossed site")
		}
		if _, err = targetVL.Get(ctx, logintel.Scope{WorkspaceID: record.WS, Sites: []string{"Elsewhere"}}, record.ID); err == nil {
			t.Fatal("restored index crossed site")
		}
		if _, err = targetJournal.ReadEvidence(ctx, logintel.Scope{WorkspaceID: otherWS}, record.EvidenceID); err == nil {
			t.Fatal("restored evidence crossed workspace")
		}
	}
	incomplete := helper("inconsistent", storeHash, true)
	incompleteVL, err := logintel.NewVictoriaLogs(settings.Origins["vl_incomplete"], settings.Passwords["vl"], []string{"127.0.0.1"}, true)
	check(err)
	defer incompleteVL.Client.CloseIdleConnections()
	missing, present := 0, 0
	for _, record := range originals {
		_, err := incompleteVL.Get(ctx, logintel.Scope{WorkspaceID: record.WS}, record.ID)
		if err == nil {
			present++
		} else if err == logintel.ErrEventNotFound {
			missing++
		} else {
			t.Fatal(err)
		}
	}
	if missing != 4 || present != 4 {
		t.Fatalf("inconsistent partition restore did not show exact missing records: %d/%d", missing, present)
	}
	write("04-exact-originals-index-evidence-and-negatives", Object{"originals": 8, "preserved_bundles": 4, "byte_exact_originals": true, "full_projection_equality": true, "workspace_site_denials": true, "altered_sql_receipt_rejected": true, "incomplete_store": incomplete, "incomplete_present": present, "incomplete_missing": missing})
	// Grant the runtime role after unchanged SQL has been inspected. Never run
	// migrations on the restored database or normalize its backup fingerprints.
	password := Token()
	execSQL(targetAdmin, "CREATE ROLE "+roleIdent+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD '"+password+"'")
	grants, err := db.Migrations.ReadFile("runtime_grants.sql")
	check(err)
	execSQL(target, strings.ReplaceAll(string(grants), "NOC_RUNTIME_ROLE", roleIdent))
	runtimeURL := targetURL
	runtimeURL.User = url.UserPassword(roleName, password)
	restoredStore, err := Open(ctx, Config{DatabaseURL: runtimeURL.String()})
	check(err)
	defer restoredStore.Pool.Close()
	restoredAuth := NewAuth(restoredStore)
	restoredServer, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "https://127.0.0.1"}, restoredStore, restoredAuth)
	check(err)
	restoredServer.Sentinel = &SentinelRuntime{Authority: nativeTrust.runtime.Authority, Journal: targetNativeJournal}
	restoredServer.Logs = &LogRuntime{Backend: targetVL, Journal: targetJournal, Requests: make(chan struct{}, 8)}
	restoredAPI := httptest.NewTLSServer(restoredServer)
	defer restoredAPI.Close()
	restoredServer.Config.PublicURL = restoredAPI.URL
	restoredClient := restoredAPI.Client()
	restoredClient.Timeout = 15 * time.Second
	defer restoredClient.CloseIdleConnections()
	restoredCall := func(actor monitoringLoopActor, path string, expected int) {
		t.Helper()
		monitoringLoopCall(t, ctx, restoredClient, restoredAPI.URL, actor, "GET", path, nil, 0, "", expected)
	}
	for _, record := range originals {
		restoredCall(scoped, base(record.WS)+"/logs/events/"+record.ID, 200)
	}
	// Current authority after the backup is supplied by a new authentic source
	// checkpoint, never by the recovered SQL's stale memberships or hold rows.
	currentAPI := httptest.NewTLSServer(server)
	defer currentAPI.Close()
	server.Config.PublicURL = currentAPI.URL
	currentClient := currentAPI.Client()
	currentClient.Timeout = 15 * time.Second
	defer currentClient.CloseIdleConnections()
	currentCP := map[string]evidence.Verified{}
	for _, ws := range []string{CoreWorkspace, secondWS} {
		execSQL(source, `UPDATE memberships SET role='viewer',sites='["East"]'::jsonb WHERE workspace_id=$1 AND user_id=$2`, ws, scopedID)
		execSQL(source, "UPDATE memberships SET active=false WHERE workspace_id=$1 AND user_id=$2", ws, removedID)
		monitoringLoopCall(t, ctx, currentClient, currentAPI.URL, operator, "POST", base(ws)+"/retention/holds", Object{"target_kind": "workspace", "target_id": ws, "case_ref": "disposable-current-hold", "reason": "New trusted hold after source backup"}, 0, "", 200)
		result := monitoringLoopCall(t, ctx, currentClient, currentAPI.URL, operator, "POST", base(ws)+"/retention/checkpoints", Object{"reason": "Current trusted authority and holds after backup"}, 0, "", 200)
		var cp evidence.Source
		check(json.Unmarshal(Marshal(result), &cp))
		sealed, err := evidence.Seal(cp, cpPrivate, time.Now())
		check(err)
		check(evidence.Write(filepath.Join(settings.Evidence, "current-"+ws+".signed.json"), sealed))
		verified, err := evidence.Verify(sealed, cpPublic, evidence.Hash(sealed), time.Now())
		check(err)
		currentCP[ws] = verified
	}
	currentAPI.Close()
	if _, err = CapturePreservation(ctx, sourceDSN, recovery.BackupOptions{Directory: filepath.Join(private, "stale-preservation"), PGBin: pgBin}, installation, cpDir, cpPublic, "Reject stale authority backup"); err == nil {
		t.Fatal("stale current source checkpoint accepted")
	}
	for _, ws := range []string{CoreWorkspace, secondWS} {
		if _, err = ReconcileRecoveryAccess(ctx, targetDSN, currentCP[ws], "No quarantine yet"); err == nil {
			t.Fatal("access applied without quarantine")
		}
	}
	quarantine, err := QuarantineRecovery(ctx, targetDSN, currentCP[CoreWorkspace], "Isolated lab target; no release")
	check(err)
	reconciliations := []Object{}
	for _, ws := range []string{CoreWorkspace, secondWS} {
		current := currentCP[ws]
		access, err := ReconcileRecoveryAccess(ctx, targetDSN, current, "Intersect current trusted authority")
		check(err)
		controls, err := ReconcileRecoveryEvidence(ctx, targetDSN, current, "Carry current holds and original controls")
		check(err)
		if access["release_supported"] != false || controls["release_supported"] != false {
			t.Fatal("reconciliation claimed release")
		}
		again, err := ReconcileRecoveryAccess(ctx, targetDSN, current, "Retry same artifact")
		check(err)
		if !bytes.Equal(Marshal(again), Marshal(access)) {
			t.Fatal("recovery access retry changed receipt")
		}
		again, err = ReconcileRecoveryEvidence(ctx, targetDSN, current, "Retry current controls")
		check(err)
		if !bytes.Equal(Marshal(again), Marshal(controls)) {
			t.Fatal("recovery evidence retry changed receipt")
		}
		var active bool
		var role string
		var sites []string
		check(target.QueryRow(ctx, "SELECT active,role,sites FROM memberships WHERE workspace_id=$1 AND user_id=$2", ws, scopedID).Scan(&active, &role, &sites))
		if !active || role != "viewer" || !reflect.DeepEqual(sites, []string{"East"}) {
			t.Fatal("current least-privilege intersection lost")
		}
		check(target.QueryRow(ctx, "SELECT active FROM memberships WHERE workspace_id=$1 AND user_id=$2", ws, removedID).Scan(&active))
		if active {
			t.Fatal("current revoked membership restored active")
		}
		var holdCount int
		check(target.QueryRow(ctx, "SELECT count(*) FROM retention_holds WHERE workspace_id=$1 AND data->>'state'<>'released'", ws).Scan(&holdCount))
		if holdCount != 2 {
			t.Fatal("current holds not reconciled")
		}
		if _, err = target.Exec(ctx, "UPDATE workspaces SET state='active' WHERE id=$1", ws); err == nil {
			t.Fatal("partial recovery released operations")
		}
		reconciliations = append(reconciliations, Object{"workspace": ws, "quarantine": quarantine, "access": access, "controls": controls, "current_active_holds": holdCount, "operations_fenced": true})
	}
	// The restored API uses the backed-up sessions but current memberships and
	// the durable recovery fence. It cannot operationally read restored records.
	for _, record := range originals {
		restoredCall(scoped, base(record.WS)+"/logs/events/"+record.ID, 503)
	}
	restoredCall(removed, base(CoreWorkspace)+"/logs/events/"+originals[0].ID, 503)
	var sessions, credentials int
	check(target.QueryRow(ctx, "SELECT count(*) FROM sessions").Scan(&sessions))
	check(target.QueryRow(ctx, "SELECT count(*) FROM connector_credentials WHERE active").Scan(&credentials))
	if sessions != 0 || credentials != 0 {
		t.Fatal("restored sessions or credentials survived quarantine")
	}
	write("05-current-authority-holds-and-release-fence", Object{"reconciliations": reconciliations, "stale_source_checkpoint_rejected": true, "missing_quarantine_rejected": true, "current_role_site_restriction": true, "revoked_membership_inactive": true, "restored_sessions_remaining": sessions, "active_credentials_remaining": credentials, "backed_up_session_cannot_bypass_quarantine": true, "full_product_release_supported": false})
}

func multistoreSentinelJournalInventory(t *testing.T, directory string) Object {
	t.Helper()
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("private native Sentinel journal directory required", err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal("native Sentinel journal inventory unavailable", err)
	}
	files := Object{}
	for _, entry := range entries {
		if entry.Name() == ".lock" {
			continue
		}
		if len(entry.Name()) != 68 || !strings.HasSuffix(entry.Name(), ".enc") {
			t.Fatal("unrecognized native Sentinel journal backup entry", entry.Name())
		}
		for _, char := range strings.TrimSuffix(entry.Name(), ".enc") {
			if !strings.ContainsRune("0123456789abcdef", char) {
				t.Fatal("invalid native Sentinel journal ciphertext name")
			}
		}
		fileInfo, err := entry.Info()
		if err != nil || !fileInfo.Mode().IsRegular() || fileInfo.Mode().Perm() != 0600 {
			t.Fatal("unsafe native Sentinel journal ciphertext", err)
		}
		raw, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			t.Fatal("native Sentinel ciphertext read failed", err)
		}
		files[entry.Name()] = Object{"bytes": len(raw), "sha256": HashToken(string(raw))}
	}
	if len(files) == 0 {
		t.Fatal("native Sentinel original backup is empty")
	}
	return files
}

func multistoreCopySentinelJournal(t *testing.T, source, destination string) Object {
	t.Helper()
	if !filepath.IsAbs(source) || !filepath.IsAbs(destination) || filepath.Clean(source) != source || filepath.Clean(destination) != destination {
		t.Fatal("absolute cleaned native Sentinel journal paths required")
	}
	manifest := multistoreSentinelJournalInventory(t, source)
	if err := os.Mkdir(destination, 0700); err != nil {
		t.Fatal("exclusive private native Sentinel backup directory creation failed", err)
	}
	for name := range manifest {
		raw, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatal("native Sentinel source ciphertext changed during copy", err)
		}
		if err = os.WriteFile(filepath.Join(destination, name), raw, 0600); err != nil {
			t.Fatal("private native Sentinel ciphertext copy failed", err)
		}
	}
	if copied := multistoreSentinelJournalInventory(t, destination); !bytes.Equal(Marshal(copied), Marshal(manifest)) {
		t.Fatal("native Sentinel journal copy differs from the verified byte inventory")
	}
	return manifest
}
