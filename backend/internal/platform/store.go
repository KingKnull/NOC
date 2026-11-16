package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MemoryState struct {
	SharedViews           map[string]map[string]Object
	SharedViewVersions    map[string]map[string][]Object
	TelemetryBuckets      map[string]telemetryBucket
	TelemetrySeries       map[string]telemetrySeriesEntry
	RecoveryQuarantined   bool
	InstallationID        string
	EvidenceCheckpoints   map[string]Object
	EvidenceCredentials   map[string][]Object
	Workspaces            map[string]Object
	Rows                  map[string]map[string]map[string]Object
	Receipts              map[string]Receipt
	Jobs                  map[string]Job
	Audit                 map[string][]Object
	Changes               map[string][]Change
	Cursor                map[string]int64
	Mutations             map[string]Object
	Callbacks             map[string]Object
	IncidentTasks         map[string]map[string]Object
	CoordinationEntries   map[string][]Object
	ObservationReceipts   map[string]Object
	CheckObservations     map[string]map[string]Object
	InventorySnapshots    map[string]Object
	InventoryBatches      map[string]map[int]Object
	CoverageAlarmState    map[string]map[string]Object
	CoverageDue           map[string]map[string]string
	ServiceCatalogEntries map[string][]Object
	IncidentLinks         map[string]map[string]Object
	ProblemTasks          map[string]map[string]Object
	MonitoringEntries     map[string][]Object
	MonitoringSequences   map[string]int64
	ProblemEntries        map[string][]Object
}
type Store struct {
	Pool     *pgxpool.Pool
	mu       sync.Mutex
	mem      *MemoryState
	Clock    func() time.Time
	Identity *Auth
}
type Tx struct {
	sql      pgx.Tx
	mem      *MemoryState
	WS       string
	now      time.Time
	identity *Auth
}

func NewMemory() *Store {
	return &Store{mem: &MemoryState{Workspaces: map[string]Object{}, Rows: map[string]map[string]map[string]Object{}, Receipts: map[string]Receipt{}, Jobs: map[string]Job{}, Audit: map[string][]Object{}, Changes: map[string][]Change{}, Cursor: map[string]int64{}}, Clock: time.Now}
}
func (s *Store) With(ctx context.Context, ws string, fn func(*Tx) error) error {
	if !validID.MatchString(ws) {
		return ErrNotFound
	}
	now := time.Now()
	if s.Clock != nil {
		now = s.Clock()
	}
	if s.Pool != nil {
		tx, err := s.Pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, "SELECT require_normal_installation()"); err != nil {
			return recoveryError(err)
		}
		if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", ws); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO ui_cursors(workspace_id) VALUES($1) ON CONFLICT DO NOTHING", ws); err != nil {
			// A native request can name an absent workspace before membership is
			// resolved. Preserve transaction/serialization ordering and translate
			// only this exact missing-scope constraint, not unrelated FK failures.
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23503" && pg.SchemaName == "public" && pg.TableName == "ui_cursors" && pg.ConstraintName == "ui_cursors_workspace_id_fkey" {
				return ErrNotFound
			}
			return err
		}
		// Serialize one workspace's domain commits and cursor allocation; other workspaces proceed independently.
		var cursor int64
		if err = tx.QueryRow(ctx, "SELECT cursor FROM ui_cursors WHERE workspace_id=$1 FOR UPDATE", ws).Scan(&cursor); err != nil {
			return err
		}
		workspaceTx := &Tx{sql: tx, WS: ws, now: now, identity: s.Identity}
		if err = workspaceTx.CheckWorkspaceAccess(ctx); err != nil {
			return err
		}
		if err = fn(workspaceTx); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mem.RecoveryQuarantined {
		return ErrRecoveryQuarantined
	}
	b, _ := json.Marshal(s.mem)
	var candidate MemoryState
	_ = json.Unmarshal(b, &candidate)
	workspaceTx := &Tx{mem: &candidate, WS: ws, now: now, identity: s.Identity}
	if err := workspaceTx.CheckWorkspaceAccess(ctx); err != nil {
		return err
	}
	if err := fn(workspaceTx); err != nil {
		return err
	}
	s.mem = &candidate
	return nil
}
func (t *Tx) Get(ctx context.Context, table, id string) (Object, error) {
	if !tableOK(table) || !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	if t.sql != nil {
		var raw []byte
		err := t.sql.QueryRow(ctx, fmt.Sprintf("SELECT data FROM %s WHERE workspace_id=$1 AND id=$2", table), t.WS, id).Scan(&raw)
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var o Object
		err = json.Unmarshal(raw, &o)
		return o, err
	}
	o := t.mem.Rows[t.WS][table][id]
	if o == nil {
		return nil, ErrNotFound
	}
	return Clone(o), nil
}
func (t *Tx) Put(ctx context.Context, table string, o Object, expected int64) error {
	if !tableOK(table) || !validID.MatchString(Str(o, "id")) {
		return ErrNotFound
	}
	o["updated_at"] = Stamp(t.now)
	o["version"] = expected + 1
	if t.sql != nil {
		raw, err := json.Marshal(o)
		if err != nil {
			return err
		}
		if expected == 0 {
			_, err = t.sql.Exec(ctx, fmt.Sprintf("INSERT INTO %s(workspace_id,id,data,version) VALUES($1,$2,$3,1)", table), t.WS, Str(o, "id"), raw)
			return err
		}
		tag, err := t.sql.Exec(ctx, fmt.Sprintf("UPDATE %s SET data=$3,version=version+1 WHERE workspace_id=$1 AND id=$2 AND version=$4", table), t.WS, Str(o, "id"), raw, expected)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return nil
	}
	if t.mem.Rows[t.WS] == nil {
		t.mem.Rows[t.WS] = map[string]map[string]Object{}
	}
	if t.mem.Rows[t.WS][table] == nil {
		t.mem.Rows[t.WS][table] = map[string]Object{}
	}
	existing := t.mem.Rows[t.WS][table][Str(o, "id")]
	if (expected == 0 && existing != nil) || (expected > 0 && (existing == nil || Num(existing, "version") != expected)) {
		return ErrConflict
	}
	t.mem.Rows[t.WS][table][Str(o, "id")] = Clone(o)
	return nil
}
func (t *Tx) All(ctx context.Context, table string) ([]Object, error) {
	if !tableOK(table) {
		return nil, ErrNotFound
	}
	out := []Object{}
	if t.sql != nil {
		rows, err := t.sql.Query(ctx, fmt.Sprintf("SELECT data FROM %s WHERE workspace_id=$1 ORDER BY id", table), t.WS)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var o Object
			if err = json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	for _, o := range t.mem.Rows[t.WS][table] {
		out = append(out, Clone(o))
	}
	sort.Slice(out, func(i, j int) bool { return Str(out[i], "id") < Str(out[j], "id") })
	return out, nil
}
func (t *Tx) Page(ctx context.Context, table string, options PageOptions) (Page, error) {
	if !tableOK(table) {
		return Page{}, ErrNotFound
	}
	if options.Limit <= 0 {
		options.Limit = 50
	}
	if options.Limit > 200 {
		options.Limit = 200
	}
	if options.Sort != "" && options.Sort != "id" {
		return t.orderedPage(ctx, table, options)
	}
	if options.Cursor != "" && !validID.MatchString(options.Cursor) {
		return Page{}, ErrConflict
	}
	if t.sql != nil {
		sites := options.AllowedSites
		if sites == nil {
			sites = []string{}
		}
		assetFilter, serviceFilter := "($11='' OR data->>'asset_id'=$11)", "($12='' OR data->>'service_id'=$12)"
		if table == "asset_service_links" {
			assetFilter = "($11='' OR asset_id=NULLIF($11,'')::uuid)"
			serviceFilter = "($12='' OR service_id=NULLIF($12,'')::uuid)"
		}
		rows, err := t.sql.Query(ctx, "SELECT data FROM "+table+` WHERE workspace_id=$1
 AND ($2='' OR id>NULLIF($2,'')::uuid)
 AND ($3='' OR data->>'status'=$3 OR data->>'state'=$3)
 AND ($4='' OR data->>'site'=$4) AND ($5='' OR data->>'severity'=$5)
 AND (cardinality($6::text[])=0 OR data->>'site'=ANY($6::text[]) OR ($10 AND coalesce(data->>'site','')=''))
 AND ($7='' OR position(lower($7) in lower(concat_ws(' ',data->>'name',data->>'summary',data->>'owner',data->>'ip',data->>'service',data->>'number',data->>'source_id',data->>'source_ip')))>0)
 AND ($8='' OR data->>'acknowledged'=$8)
 AND `+assetFilter+` AND `+serviceFilter+`
 AND ($13='' OR data->>'known_error'=$13)
 AND ($14='' OR ($14='unassigned' AND coalesce(data->>'owner_id','')='') OR data->>'owner_id'=$14)
 AND ($15='' OR data->>'priority'=$15)
 AND ($16='' OR data->>'log_rule_id'=$16 OR (data->>'connector_id')||':'||(data->>'condition_key')=$16)
 AND ($17='' OR data->>'origin'=$17)
 ORDER BY id LIMIT $9`, t.WS, options.Cursor, options.Status, options.Site, options.Severity, sites, options.Query, options.Acknowledged, options.Limit+1, sharedReadTable(table), options.AssetID, options.ServiceID, options.KnownError, options.OwnerID, options.Priority, options.RuleID, options.Group)
		if err != nil {
			return Page{}, err
		}
		defer rows.Close()
		out := Page{Items: []Object{}}
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return Page{}, err
			}
			if len(out.Items) == options.Limit {
				out.NextCursor = Str(out.Items[len(out.Items)-1], "id")
				break
			}
			var o Object
			if err = json.Unmarshal(raw, &o); err != nil {
				return Page{}, err
			}
			out.Items = append(out.Items, o)
		}
		return out, rows.Err()
	}
	all, err := t.All(ctx, table)
	if err != nil {
		return Page{}, err
	}
	out := Page{Items: []Object{}}
	for _, o := range all {
		if !queueRefinementMatches(o, options) {
			continue
		}
		if len(options.AllowedSites) > 0 {
			permitted := sharedReadTable(table) && Str(o, "site") == ""
			for _, site := range options.AllowedSites {
				if Str(o, "site") == site {
					permitted = true
				}
			}
			if !permitted {
				continue
			}
		}
		if options.Cursor != "" && Str(o, "id") <= options.Cursor {
			continue
		}
		if options.KnownError != "" && fmt.Sprint(o["known_error"]) != options.KnownError {
			continue
		}
		if options.AssetID != "" && Str(o, "asset_id") != options.AssetID || options.ServiceID != "" && Str(o, "service_id") != options.ServiceID {
			continue
		}
		if options.Status != "" && Str(o, "status") != options.Status && Str(o, "state") != options.Status {
			continue
		}
		if options.Site != "" && Str(o, "site") != options.Site {
			continue
		}
		if options.Severity != "" && Str(o, "severity") != options.Severity {
			continue
		}
		if options.Acknowledged != "" && fmt.Sprint(o["acknowledged"]) != options.Acknowledged {
			continue
		}
		if options.Query != "" {
			metadata := strings.Join([]string{Str(o, "name"), Str(o, "summary"), Str(o, "owner"), Str(o, "ip"), Str(o, "service"), Str(o, "number"), Str(o, "source_id"), Str(o, "source_ip")}, " ")
			if !strings.Contains(strings.ToLower(metadata), strings.ToLower(options.Query)) {
				continue
			}
		}
		if len(out.Items) == options.Limit {
			out.NextCursor = Str(out.Items[len(out.Items)-1], "id")
			break
		}
		out.Items = append(out.Items, o)
	}
	return out, nil
}
func (t *Tx) Count(ctx context.Context, table string, sites []string) (int, error) {
	if !tableOK(table) {
		return 0, ErrNotFound
	}
	if t.sql != nil {
		if sites == nil {
			sites = []string{}
		}
		var total int
		err := t.sql.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE workspace_id=$1 AND (cardinality($2::text[])=0 OR data->>'site'=ANY($2::text[]) OR ($3 AND coalesce(data->>'site','')=''))", t.WS, sites, sharedReadTable(table)).Scan(&total)
		return total, err
	}
	rows, err := t.All(ctx, table)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, row := range rows {
		if visible(Membership{Sites: sites}, row) {
			total++
		}
	}
	return total, nil
}
func (t *Tx) Audit(ctx context.Context, actor, action, id string, data Object) error {
	// Audit payloads are caller-selected safe summaries, never request bodies or secrets.
	if data == nil {
		data = Object{}
	}
	entry := Object{"id": ID(), "actor": actor, "action": action, "resource_id": id, "data": data, "created_at": Stamp(t.now)}
	if t.sql != nil {
		raw, _ := json.Marshal(data)
		_, err := t.sql.Exec(ctx, "INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data) VALUES($1,$2,$3,$4,$5,$6)", t.WS, Str(entry, "id"), actor, action, id, raw)
		return err
	}
	t.mem.Audit[t.WS] = append(t.mem.Audit[t.WS], entry)
	return nil
}
func (t *Tx) Change(ctx context.Context, kind, id, site string) error {
	var cursor int64
	if t.sql != nil {
		err := t.sql.QueryRow(ctx, "UPDATE ui_cursors SET cursor=cursor+1 WHERE workspace_id=$1 RETURNING cursor", t.WS).Scan(&cursor)
		if err != nil {
			return err
		}
		_, err = t.sql.Exec(ctx, "INSERT INTO ui_changes(workspace_id,cursor,kind,resource_id,site) VALUES($1,$2,$3,$4,$5)", t.WS, cursor, kind, id, site)
		return err
	}
	t.mem.Cursor[t.WS]++
	cursor = t.mem.Cursor[t.WS]
	t.mem.Changes[t.WS] = append(t.mem.Changes[t.WS], Change{cursor, kind, id, Stamp(t.now), site})
	return nil
}
func (s *Store) Changes(ctx context.Context, ws string, after int64) ([]Change, int64, error) {
	out := []Change{}
	var latest int64
	err := s.With(ctx, ws, func(t *Tx) error {
		if t.sql != nil {
			if err := t.sql.QueryRow(ctx, "SELECT cursor FROM ui_cursors WHERE workspace_id=$1", ws).Scan(&latest); err != nil {
				return err
			}
			rows, err := t.sql.Query(ctx, "SELECT cursor,kind,resource_id,created_at,site FROM ui_changes WHERE workspace_id=$1 AND cursor>$2 ORDER BY cursor LIMIT 100", ws, after)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var c Change
				var at time.Time
				if err = rows.Scan(&c.Cursor, &c.Kind, &c.ID, &at, &c.Site); err != nil {
					return err
				}
				c.At = Stamp(at)
				out = append(out, c)
			}
			return rows.Err()
		}
		latest = t.mem.Cursor[ws]
		for _, c := range t.mem.Changes[ws] {
			if c.Cursor > after && len(out) < 100 {
				out = append(out, c)
			}
		}
		return nil
	})
	return out, latest, err
}
