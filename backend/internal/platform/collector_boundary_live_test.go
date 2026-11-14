package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type collectorBoundaryStore struct {
	TelemetryStore
	afterWrite func() error
}

func (s collectorBoundaryStore) Write(ctx context.Context, samples []TelemetrySample) error {
	if err := s.TelemetryStore.Write(ctx, samples); err != nil {
		return err
	}
	return s.afterWrite()
}

// Inject a PostgreSQL operational failure only AFTER the real external store
// accepts a fresh batch. Snapshot every workspace table, independently of the
// two durable reservation tables, to prove the domain transaction rolls back.
func linuxCollectorDomainFailure(t *testing.T, ctx context.Context, origin *url.URL, server *Server, vm *VictoriaMetrics, client *http.Client, apiURL, ingress, connector, token string, definition Object, original []byte) Object {
	t.Helper()
	var database string
	if err := server.Store.Pool.QueryRow(ctx, "SELECT current_database()").Scan(&database); err != nil {
		t.Fatal(err)
	}
	ownerURL := *origin
	ownerURL.Path = "/" + database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("disposable failure-injection owner unavailable")
	}
	defer owner.Close(context.Background())
	rows, err := owner.Query(ctx, `SELECT table_name FROM information_schema.columns WHERE table_schema='public' AND column_name='workspace_id' AND table_name NOT IN ('telemetry_admission_buckets','telemetry_series_registry') ORDER BY table_name`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(tables) == 0 {
		t.Fatal("workspace snapshot catalogue unavailable")
	}
	snapshot := func() []byte {
		t.Helper()
		out := Object{}
		for _, table := range tables {
			var raw []byte
			query := "SELECT coalesce(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb) FROM " + pgx.Identifier{table}.Sanitize() + " t WHERE workspace_id=$1"
			if err := owner.QueryRow(ctx, query, CoreWorkspace).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			out[table] = json.RawMessage(raw)
		}
		return Marshal(out)
	}
	// Hold the admission clock constant so an exact debit can be checked.
	now := time.Now().UTC().Truncate(time.Microsecond)
	previousClock := server.Store.Clock
	server.Store.Clock = func() time.Time { return now }
	defer func() { server.Store.Clock = previousClock }()
	batch, err := parseTelegrafBatch(original, 262144)
	if err != nil {
		t.Fatal(err)
	}
	for i := range batch.Metrics {
		batch.Metrics[i].Timestamp = now.UnixNano()
	}
	raw := Marshal(batch)
	samples, _, _, err := normalizeTelegraf(batch, CoreWorkspace, Object{"id": connector, "site": "Linux lab"}, definition, now)
	if err != nil {
		t.Fatal(err)
	}
	beforeQuota, err := monitoringLoopQuota(ctx, server.Store, connector)
	if err != nil {
		t.Fatal(err)
	}
	before := snapshot()
	previous := server.Telemetry
	server.Telemetry = collectorBoundaryStore{TelemetryStore: previous, afterWrite: func() error {
		_, err := owner.Exec(ctx, `CREATE FUNCTION noc_test_reject_domain() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected post-store domain outage'; END $$; CREATE TRIGGER noc_test_reject_domain BEFORE UPDATE ON connectors FOR EACH ROW EXECUTE FUNCTION noc_test_reject_domain()`)
		return err
	}}
	defer func() { server.Telemetry = previous }()
	monitoringLoopCall(t, ctx, client, apiURL, monitoringLoopActor{}, "POST", ingress, json.RawMessage(raw), 0, token, 500)
	if !bytes.Equal(before, snapshot()) {
		t.Fatal("post-store failure published workspace records, receipts, coverage, detector state or journals")
	}
	afterQuota, err := monitoringLoopQuota(ctx, server.Store, connector)
	if err != nil || !monitoringLoopQuotaDebit(beforeQuota, afterQuota, server.TelemetryCapacity, len(samples), len(raw)) {
		t.Fatal("post-store domain rejection did not retain the exact attempted-write reservation")
	}
	// Export original points rather than resampled query results.
	var exportRaw []byte
	monitoringLoopAwait(t, ctx, "external samples surviving domain rollback", func() bool {
		query := url.Values{"match[]": {"{workspace_id=" + strconv.Quote(CoreWorkspace) + ",connector_id=" + strconv.Quote(connector) + "}"}}
		req, _ := http.NewRequestWithContext(ctx, "GET", vm.URL+"/api/v1/export?"+query.Encode(), nil)
		req.SetBasicAuth("noc", vm.Password)
		res, err := vm.Client.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		var stored []TelemetrySample
		decoder := json.NewDecoder(io.LimitReader(res.Body, 4<<20))
		for decoder.More() {
			var sample TelemetrySample
			if decoder.Decode(&sample) != nil {
				return false
			}
			stored = append(stored, sample)
		}
		exportRaw = Marshal(stored)
		return res.StatusCode == 200 && linuxCollectorStored(samples, stored)
	})
	if _, err := owner.Exec(ctx, `DROP TRIGGER noc_test_reject_domain ON connectors; DROP FUNCTION noc_test_reject_domain()`); err != nil {
		t.Fatal(err)
	}
	return Object{"http_status": 500, "domain_unchanged": true, "workspace_tables": tables,
		"before_sha256": HashToken(string(before)), "after_sha256": HashToken(string(snapshot())),
		"store_samples_present": true, "export_sha256": HashToken(string(exportRaw)),
		"sample_cost": len(samples), "byte_cost": len(raw), "before_quota": beforeQuota, "after_quota": afterQuota,
		"reservation_retained": true, "failure": "PostgreSQL connector-update trigger after actual VictoriaMetrics acceptance"}
}
