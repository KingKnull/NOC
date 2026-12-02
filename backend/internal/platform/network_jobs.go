package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"noc.local/platform/internal/discovery"
)

// One acquisition domain is shared by HTTP inline/background workflows and
// standalone workers. Constructing a worker never starts an HTTP/IdP service.
type networkEngine struct {
	Store       *Store
	snmpSecrets snmpSecrets
	collectSNMP snmpCollectFunc
}

var errNetworkCanceled = errors.New("network cancellation requested")
var errNetworkAttempt = errors.New("network attempt interrupted; inspect retained run")

func networkObject(o Object, key string) Object {
	switch v := o[key].(type) {
	case Object:
		return v
	case map[string]any:
		return Object(v)
	}
	return nil
}
func networkTables(kind string) (string, string) {
	if kind == "snmp" {
		return "snmp_plans", "snmp_runs"
	}
	return "discovery_plans", "discovery_runs"
}
func networkActive(row Object) bool {
	switch Str(row, "state") {
	case "queued", "running", "cancel_requested":
		return true
	}
	return false
}
func networkBackground(row Object) bool {
	return Str(networkObject(row, "job"), "mode") == "background"
}
func (t *Tx) networkWorkspaceVersion(ctx context.Context) (int64, error) {
	if t.sql == nil {
		v := Num(t.mem.Workspaces[t.WS], "version")
		if v < 1 {
			return 0, ErrConflict
		}
		return v, nil
	}
	var v int64
	err := t.sql.QueryRow(ctx, "SELECT version FROM workspaces WHERE id=$1", t.WS).Scan(&v)
	return v, err
}
func (e *networkEngine) networkAuthority(ctx context.Context, t *Tx, p Principal, kind string, plan, run Object) error {
	if kind == "snmp" {
		return e.snmpCurrentRunAuthority(ctx, t, p, plan, run)
	}
	return t.discoveryRunAuthority(ctx, p, plan, run)
}
func (t *Tx) networkHasBackground(ctx context.Context) (bool, error) {
	for _, table := range []string{"snmp_runs", "discovery_runs"} {
		rows, err := t.discoveryRows(ctx, table)
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			if networkBackground(row) && networkActive(row) {
				return true, nil
			}
		}
	}
	return false, nil
}

func (s *Server) queueNetworkRun(w http.ResponseWriter, r *http.Request, p Principal, m Membership, kind, reason, mode, hash string) {
	if mode != "background" {
		snmpFailure(w, errSNMPInput)
		return
	}
	plans, runs := networkTables(kind)
	var result Object
	replay := false
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		plan, err := t.discoveryGet(r.Context(), plans, r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err := t.discoveryAuthority(r.Context(), p, plan, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, r.Header.Get("Idempotency-Key"), hash)
		if err != nil {
			return err
		}
		if found {
			result, err = t.discoveryGet(r.Context(), runs, Str(cached, "id"))
			replay = true
			return err
		}
		if r.Header.Get("If-Match") != fmt.Sprint(Num(plan, "version")) {
			return ErrConflict
		}
		if err := s.networkAuthority(r.Context(), t, p, kind, plan, nil); err != nil {
			return err
		}
		count := 0
		for _, table := range []string{"snmp_runs", "discovery_runs"} {
			rows, err := t.discoveryRows(r.Context(), table)
			if err != nil {
				return err
			}
			for _, run := range rows {
				if table == runs && Str(run, "plan_id") == Str(plan, "id") {
					count++
				}
				if networkActive(run) {
					lease, err := time.Parse(time.RFC3339Nano, Str(run, "lease_until"))
					if networkBackground(run) || err != nil || lease.After(t.now) {
						return ErrConflict
					}
				}
			}
		}
		if count >= 100 {
			return errSNMPBudget
		}
		version, err := t.networkWorkspaceVersion(r.Context())
		if err != nil {
			return err
		}
		total := 0
		result = NewObject(t.now, Object{"schema_version": 1, "plan_id": plan["id"], "site": plan["site"], "config_hash": plan["config_hash"], "connector_id": plan["connector_id"], "state": "queued", "requested_by": p.ID, "actor": p.Name, "reason": reason, "lease_until": Stamp(t.now), "requested_at": Stamp(t.now)})
		if kind == "snmp" {
			config, err := snmpConfig(plan)
			if err != nil {
				return err
			}
			total = len(config.Targets)
			result["record_type"], result["profile_hash"] = "snmp_run", plan["profile_hash"]
		} else {
			config, err := discoveryConfig(plan)
			if err != nil {
				return err
			}
			targets, err := config.Addresses()
			if err != nil {
				return err
			}
			total = len(targets)
			result["config"], result["generation"], result["snapshot_id"] = config, 1, ID()
		}
		result["job"] = Object{"schema_version": 1, "mode": "background", "queued_at": Stamp(t.now), "due_at": Stamp(t.now), "workspace_version": version, "attempt": 0, "max_attempts": 3, "generation": 0, "owner": "", "deadline_at": "", "progress": Object{"total_targets": total, "processed_targets": 0, "rows_acquired": 0, "updated_at": Stamp(t.now)}}
		previous := Num(plan, "version")
		plan["active_run_id"] = result["id"]
		if err := t.discoveryPut(r.Context(), plans, plan, previous); err != nil {
			return err
		}
		result["plan_version"] = plan["version"]
		if err := t.discoveryPut(r.Context(), runs, result, 0); err != nil {
			return err
		}
		if err := t.Audit(r.Context(), p.Name, kind+".queued", Str(result, "id"), Object{"plan_id": plan["id"], "config_hash": plan["config_hash"], "reason": reason}); err != nil {
			return err
		}
		if err := t.Change(r.Context(), runs, Str(result, "id"), Str(result, "site")); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, r.Header.Get("Idempotency-Key"), hash, Object{"id": result["id"]})
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	status := 202
	if replay {
		status = 200
	}
	respond(w, status, result)
}

type networkClaim struct {
	Kind, Workspace string
	Run, Plan       Object
}

func (c networkClaim) principal() Principal {
	return Principal{ID: Str(c.Run, "requested_by"), Name: "network-worker:" + Str(networkObject(c.Run, "job"), "owner")}
}
func sameNetworkClaim(current, expected Object) bool {
	a, b := networkObject(current, "job"), networkObject(expected, "job")
	return a != nil && b != nil && Num(a, "generation") == Num(b, "generation") && Str(a, "owner") == Str(b, "owner") && Num(current, "plan_version") == Num(expected, "plan_version") && Str(current, "id") == Str(expected, "id")
}
func (e *networkEngine) networkClaimAuthority(ctx context.Context, t *Tx, c networkClaim, plan, current Object) error {
	if !sameNetworkClaim(current, c.Run) {
		return ErrConflict
	}
	if Str(current, "state") == "cancel_requested" {
		return errNetworkCanceled
	}
	v, err := t.networkWorkspaceVersion(ctx)
	if err != nil {
		return err
	}
	if v != Num(networkObject(current, "job"), "workspace_version") {
		return ErrConflict
	}
	return e.networkAuthority(ctx, t, c.principal(), c.Kind, plan, current)
}
func (e *networkEngine) checkNetworkClaim(ctx context.Context, c networkClaim) error {
	plans, runs := networkTables(c.Kind)
	return e.Store.With(ctx, c.Workspace, func(t *Tx) error {
		current, err := t.discoveryGet(ctx, runs, Str(c.Run, "id"))
		if err != nil {
			return err
		}
		plan, err := t.discoveryGet(ctx, plans, Str(current, "plan_id"))
		if err != nil {
			return err
		}
		return e.networkClaimAuthority(ctx, t, c, plan, current)
	})
}
func finishNetworkControl(ctx context.Context, t *Tx, kind string, plan, run Object, state, actor, reason string) error {
	plans, runs := networkTables(kind)
	run["state"], run["completed_at"], run["execution_reason"] = state, Stamp(t.now), reason
	if err := t.discoveryPut(ctx, runs, run, Num(run, "version")); err != nil {
		return err
	}
	if Str(plan, "state") != "revoked" && Str(plan, "active_run_id") == Str(run, "id") {
		delete(plan, "active_run_id")
		plan["latest_run_id"] = run["id"]
		if err := t.discoveryPut(ctx, plans, plan, Num(plan, "version")); err != nil {
			return err
		}
	}
	if err := t.Audit(ctx, actor, kind+"."+state, Str(run, "id"), Object{"plan_id": plan["id"], "reason": reason, "job": run["job"]}); err != nil {
		return err
	}
	return t.Change(ctx, runs, Str(run, "id"), Str(run, "site"))
}
func (e *networkEngine) claimNetworkRun(ctx context.Context, ws, owner string) (networkClaim, error) {
	var claim networkClaim
	found := false
	err := e.Store.With(ctx, ws, func(t *Tx) error {
		type candidate struct {
			kind string
			row  Object
		}
		choices := []candidate{}
		for _, kind := range []string{"address", "snmp"} {
			_, table := networkTables(kind)
			rows, err := t.discoveryRows(ctx, table)
			if err != nil {
				return err
			}
			for _, row := range rows {
				j := networkObject(row, "job")
				if !networkBackground(row) || !networkActive(row) {
					continue
				}
				due, err := time.Parse(time.RFC3339Nano, Str(j, "due_at"))
				if err != nil {
					return ErrConflict
				}
				if due.After(t.now) {
					continue
				}
				if Str(row, "state") != "queued" {
					lease, err := time.Parse(time.RFC3339Nano, Str(row, "lease_until"))
					if err != nil {
						return ErrConflict
					}
					if lease.After(t.now) {
						continue
					}
				}
				choices = append(choices, candidate{kind, row})
			}
		}
		sort.Slice(choices, func(i, j int) bool {
			a, b := Str(networkObject(choices[i].row, "job"), "due_at"), Str(networkObject(choices[j].row, "job"), "due_at")
			if a != b {
				return a < b
			}
			return Str(choices[i].row, "id") < Str(choices[j].row, "id")
		})
		if len(choices) == 0 {
			return nil
		}
		kind, run := choices[0].kind, choices[0].row
		plans, runs := networkTables(kind)
		plan, err := t.discoveryGet(ctx, plans, Str(run, "plan_id"))
		if err != nil {
			return err
		}
		j := networkObject(run, "job")
		actor := "network-worker:" + owner
		if Str(run, "state") == "cancel_requested" {
			return finishNetworkControl(ctx, t, kind, plan, run, "cancelled", actor, "expired canceled claim acknowledged")
		}
		v, err := t.networkWorkspaceVersion(ctx)
		if err != nil {
			return err
		}
		p := Principal{ID: Str(run, "requested_by"), Name: actor}
		if v != Num(j, "workspace_version") || Str(plan, "active_run_id") != Str(run, "id") || Num(plan, "version") != Num(run, "plan_version") || e.networkAuthority(ctx, t, p, kind, plan, nil) != nil {
			return finishNetworkControl(ctx, t, kind, plan, run, "authorization_changed", actor, "current execution authority changed")
		}
		if Num(j, "attempt") >= Num(j, "max_attempts") {
			return finishNetworkControl(ctx, t, kind, plan, run, "interrupted", actor, "worker attempt limit reached; uncommitted requests may have repeated")
		}
		budget := 30
		if kind == "snmp" {
			config, err := snmpConfig(plan)
			if err != nil {
				return err
			}
			budget = config.BudgetSeconds
		} else {
			config, err := discoveryConfig(plan)
			if err != nil {
				return err
			}
			budget = config.BudgetSeconds
		}
		deadline := t.now.Add(time.Duration(budget) * time.Second)
		expires, err := time.Parse(time.RFC3339Nano, Str(plan, "expires_at"))
		if err != nil {
			return err
		}
		if expires.Before(deadline) {
			deadline = expires
		}
		lease := deadline.Add(10 * time.Second)
		j["attempt"], j["generation"], j["owner"], j["deadline_at"], j["due_at"] = Num(j, "attempt")+1, Num(j, "generation")+1, owner, Stamp(deadline), Stamp(lease.Add(time.Duration(Num(j, "attempt")+1)*time.Second))
		progress := networkObject(j, "progress")
		progress["processed_targets"], progress["rows_acquired"], progress["updated_at"] = 0, 0, Stamp(t.now)
		run["state"], run["lease_until"] = "running", Stamp(lease)
		if err := t.discoveryPut(ctx, runs, run, Num(run, "version")); err != nil {
			return err
		}
		if err := t.Audit(ctx, actor, kind+".claimed", Str(run, "id"), Object{"requested_by": p.ID, "plan_id": plan["id"], "attempt": j["attempt"], "generation": j["generation"], "lease_until": run["lease_until"]}); err != nil {
			return err
		}
		if kind == "snmp" {
			config, err := snmpConfig(plan)
			if err != nil {
				return err
			}
			if err := t.Audit(ctx, actor, "snmp.credential.accessed", Str(run, "id"), Object{"plan_id": plan["id"], "credential_ref": config.CredentialRef, "credential_revision": config.CredentialRevision, "credential_kind": plan["credential_kind"], "targets": config.Targets, "attempt": j["attempt"], "generation": j["generation"]}); err != nil {
				return err
			}
		}
		if err := t.Change(ctx, runs, Str(run, "id"), Str(run, "site")); err != nil {
			return err
		}
		claim = networkClaim{Kind: kind, Workspace: ws, Run: Clone(run), Plan: Clone(plan)}
		found = true
		return nil
	})
	if err != nil {
		return claim, err
	}
	if !found {
		return claim, ErrNotFound
	}
	return claim, nil
}
func (e *networkEngine) networkProgress(ctx context.Context, c networkClaim, processed, rows int) error {
	plans, runs := networkTables(c.Kind)
	return e.Store.With(ctx, c.Workspace, func(t *Tx) error {
		current, err := t.discoveryGet(ctx, runs, Str(c.Run, "id"))
		if err != nil {
			return err
		}
		plan, err := t.discoveryGet(ctx, plans, Str(current, "plan_id"))
		if err != nil {
			return err
		}
		if err := e.networkClaimAuthority(ctx, t, c, plan, current); err != nil {
			return err
		}
		progress := networkObject(networkObject(current, "job"), "progress")
		if processed < int(Num(progress, "processed_targets")) || processed > int(Num(progress, "total_targets")) || rows < int(Num(progress, "rows_acquired")) || rows > 5000 {
			return ErrConflict
		}
		progress["processed_targets"], progress["rows_acquired"], progress["updated_at"] = processed, rows, Stamp(t.now)
		return t.discoveryPut(ctx, runs, current, Num(current, "version"))
	})
}

func (e *networkEngine) executeNetworkClaim(parent context.Context, c networkClaim) (returnErr error) {
	deadline, err := time.Parse(time.RFC3339Nano, Str(networkObject(c.Run, "job"), "deadline_at"))
	if err != nil {
		return ErrConflict
	}
	ctx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	monitorCtx, stopMonitor := context.WithCancel(ctx)
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-monitorCtx.Done():
				return
			case <-tick.C:
				if e.checkNetworkClaim(monitorCtx, c) != nil {
					cancel()
					return
				}
			}
		}
	}()
	defer func() {
		stopMonitor()
		<-monitorDone
		if recover() != nil {
			returnErr = errNetworkAttempt
		}
	}()
	var collection snmpCollection
	var address discovery.Result
	if err := e.checkNetworkClaim(ctx, c); err != nil {
		return err
	}
	if c.Kind == "snmp" {
		config, err := snmpConfig(c.Plan)
		if err != nil {
			return err
		}
		secret, ok := e.snmpSecrets.workingCopy(config.CredentialRef)
		if !ok {
			return ErrConflict
		}
		defer secret.zero()
		var rc snmpRunConfig
		err = e.Store.With(ctx, c.Workspace, func(t *Tx) error {
			_, d, err := t.snmpDestination(ctx, config.ConnectorID, config.ProfileHash)
			if err != nil {
				return err
			}
			rc = snmpRunConfig{Targets: config.Targets, Tables: config.tables(), Secret: secret, TimeoutMS: config.TimeoutMS, Retries: config.Retries, BudgetSeconds: config.BudgetSeconds, MaxRows: config.MaxRows, MaxResponseBytes: config.MaxResponseBytes, LocalChassis: d.LocalChassis[0]}
			return nil
		})
		if err != nil {
			return err
		}
		rc.Authorize = func(ctx context.Context) error { return e.checkNetworkClaim(ctx, c) }
		rc.Progress = func(ctx context.Context, processed, rows int) error {
			return e.networkProgress(ctx, c, processed, rows)
		}
		collection = e.collectSNMP(ctx, rc)
		secret.zero()
		rc.Secret.zero()
	} else {
		config, err := discoveryConfig(c.Plan)
		if err != nil {
			return err
		}
		scanner := discovery.Scanner{Authorize: func(ctx context.Context) error { return e.checkNetworkClaim(ctx, c) }, Progress: func(ctx context.Context, processed, rows int) error {
			return e.networkProgress(ctx, c, processed, rows)
		}}
		address, err = scanner.Run(ctx, config)
		if err != nil || address.Validate() != nil {
			address.State = "failed"
		}
	}
	stopMonitor()
	<-monitorDone
	commitCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	plans, runs := networkTables(c.Kind)
	return e.Store.With(commitCtx, c.Workspace, func(t *Tx) error {
		current, err := t.discoveryGet(commitCtx, runs, Str(c.Run, "id"))
		if err != nil {
			return err
		}
		plan, err := t.discoveryGet(commitCtx, plans, Str(current, "plan_id"))
		if err != nil {
			return err
		}
		if !sameNetworkClaim(current, c.Run) {
			return ErrConflict
		}
		if !networkActive(current) {
			return nil
		}
		lease, err := time.Parse(time.RFC3339Nano, Str(current, "lease_until"))
		if err != nil || !lease.After(t.now) {
			return ErrConflict
		}
		forced := ""
		if Str(current, "state") == "cancel_requested" {
			forced = "cancelled"
		} else if parent.Err() != nil {
			j := networkObject(current, "job")
			if Num(j, "attempt") >= Num(j, "max_attempts") {
				return finishNetworkControl(commitCtx, t, c.Kind, plan, current, "interrupted", c.principal().Name, "shutdown interrupted final allowed attempt")
			}
			current["state"] = "queued"
			j["owner"], j["due_at"] = "", Stamp(t.now.Add(time.Second))
			if err := t.discoveryPut(commitCtx, runs, current, Num(current, "version")); err != nil {
				return err
			}
			return t.Audit(commitCtx, c.principal().Name, c.Kind+".attempt_interrupted", Str(current, "id"), Object{"generation": j["generation"], "reason": "worker stopping; uncommitted requests may repeat"})
		} else if e.networkClaimAuthority(commitCtx, t, c, plan, current) != nil {
			forced = "authorization_changed"
		}
		progress := networkObject(networkObject(current, "job"), "progress")
		progress["updated_at"] = Stamp(t.now)
		if c.Kind == "snmp" {
			processed, rows := 0, 0
			for _, a := range collection.Agents {
				if a.State == "collected" || a.Found > 0 {
					processed++
				}
				rows += a.Found
			}
			if processed > int(Num(progress, "processed_targets")) {
				progress["processed_targets"] = processed
			}
			if rows > int(Num(progress, "rows_acquired")) {
				progress["rows_acquired"] = rows
			}
			return e.finishSNMP(commitCtx, t, c.principal(), plan, current, collection, forced)
		}
		if int64(address.Observed) > Num(progress, "processed_targets") {
			progress["processed_targets"] = address.Observed
		}
		if int64(len(address.Observations)) > Num(progress, "rows_acquired") {
			progress["rows_acquired"] = len(address.Observations)
		}
		return finishAddress(commitCtx, t, c.principal(), plan, current, address, forced)
	})
}

// NetworkWorker is a bounded executor pool; heartbeat denotes process presence,
// never successful device discovery. Stored claims arbitrate across processes.
type NetworkWorker struct {
	engine  *networkEngine
	workers int
	owner   string
}

func networkWorkerCount() (int, error) {
	n := 2
	if raw := os.Getenv("NOC_DISCOVERY_WORKERS"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 8 {
			return 0, errors.New("NOC_DISCOVERY_WORKERS must be 1–8")
		}
		n = value
	}
	return n, nil
}
func NewNetworkWorkerFromEnv(store *Store) (*NetworkWorker, error) {
	n, err := networkWorkerCount()
	if err != nil {
		return nil, err
	}
	secrets, err := snmpSecretsFromEnv()
	if err != nil {
		return nil, err
	}
	return &NetworkWorker{engine: &networkEngine{Store: store, snmpSecrets: secrets, collectSNMP: collectSNMPLive}, workers: n, owner: ID()}, nil
}
func (s *Server) StartNetworkWorker(ctx context.Context, onError func(error)) (func(), error) {
	n, err := networkWorkerCount()
	if err != nil {
		return nil, err
	}
	worker := &NetworkWorker{engine: s.networkEngine, workers: n, owner: ID()}
	child, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); worker.Run(child, onError) }()
	return func() { cancel(); <-done }, nil
}
func (s *Store) readyNetworkWorkspaces(ctx context.Context) ([]string, error) {
	if s.Pool != nil {
		rows, err := s.Pool.Query(ctx, "SELECT network_ready_workspaces_048(64)")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []string{}
		for rows.Next() {
			var ws string
			if err := rows.Scan(&ws); err != nil {
				return nil, err
			}
			out = append(out, ws)
		}
		return out, rows.Err()
	}
	all, err := s.OperationalWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	sort.Strings(all)
	if len(all) > 64 {
		all = all[:64]
	}
	return all, nil
}
func (w *NetworkWorker) Run(ctx context.Context, onError func(error)) {
	if onError == nil {
		onError = func(error) {}
	}
	var workers sync.WaitGroup
	for i := 0; i < w.workers; i++ {
		workers.Add(1)
		go func(offset int) {
			defer workers.Done()
			tick := time.NewTicker(250 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					spaces, err := w.engine.Store.readyNetworkWorkspaces(ctx)
					if err != nil {
						if ctx.Err() == nil {
							onError(err)
						}
						continue
					}
					for i := 0; i < len(spaces); i++ {
						if ctx.Err() != nil {
							return
						}
						ws := spaces[(i+offset)%len(spaces)]
						claim, err := w.engine.claimNetworkRun(ctx, ws, w.owner)
						if err == nil {
							if err := w.engine.executeNetworkClaim(ctx, claim); err != nil && !errors.Is(err, ErrConflict) && !errors.Is(err, ErrNotFound) && ctx.Err() == nil {
								onError(err)
							}
							break
						}
						if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrWorkspaceInactive) && ctx.Err() == nil {
							onError(err)
						}
					}
					offset++
				}
			}
		}(i)
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		if err := w.engine.Store.Heartbeat(ctx, w.owner, "network-discovery"); err != nil && ctx.Err() == nil {
			onError(err)
		}
		select {
		case <-ctx.Done():
			workers.Wait()
			return
		case <-tick.C:
		}
	}
}

func (s *Server) networkCancel(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, m, ok := s.scope(w, r, "engineer")
		if !ok {
			return
		}
		var body struct {
			Reason string `json:"reason"`
		}
		key := r.Header.Get("Idempotency-Key")
		if decode(r, &body) != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 || key == "" || len(key) > 128 {
			snmpFailure(w, errSNMPInput)
			return
		}
		hash := HashToken(string(Marshal(body)))
		plans, runs := networkTables(kind)
		var result Object
		err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
			run, err := t.discoveryGet(r.Context(), runs, r.PathValue("id"))
			if err != nil {
				return err
			}
			if _, err := t.discoveryAuthority(r.Context(), p, run, "engineer"); err != nil {
				return err
			}
			cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
			if err != nil {
				return err
			}
			if found {
				result, err = t.discoveryGet(r.Context(), runs, Str(cached, "id"))
				return err
			}
			if !networkBackground(run) || !networkActive(run) || r.Header.Get("If-Match") != fmt.Sprint(Num(run, "version")) {
				return ErrConflict
			}
			plan, err := t.discoveryGet(r.Context(), plans, Str(run, "plan_id"))
			if err != nil {
				return err
			}
			if Str(run, "state") == "queued" {
				if err := finishNetworkControl(r.Context(), t, kind, plan, run, "cancelled", p.Name, body.Reason); err != nil {
					return err
				}
			} else {
				run["state"], run["cancel_reason"], run["cancel_requested_by"], run["cancel_requested_at"] = "cancel_requested", body.Reason, p.ID, Stamp(t.now)
				if err := t.discoveryPut(r.Context(), runs, run, Num(run, "version")); err != nil {
					return err
				}
				if err := t.Audit(r.Context(), p.Name, kind+".cancel_requested", Str(run, "id"), Object{"reason": body.Reason}); err != nil {
					return err
				}
				if err := t.Change(r.Context(), runs, Str(run, "id"), Str(run, "site")); err != nil {
					return err
				}
			}
			result = run
			return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": run["id"]})
		})
		if err != nil {
			snmpFailure(w, err)
			return
		}
		respond(w, 200, result)
	}
}
func (s *Server) networkRuns(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, m, ok := s.scope(w, r, "read")
		if !ok {
			return
		}
		if !topologyExactQuery(r, "state", "limit", "after") {
			snmpFailure(w, errSNMPInput)
			return
		}
		limit := 100
		if raw := r.URL.Query().Get("limit"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > 100 {
				snmpFailure(w, errSNMPInput)
				return
			}
			limit = v
		}
		after := r.URL.Query().Get("after")
		if after != "" && !validID.MatchString(after) {
			snmpFailure(w, errSNMPInput)
			return
		}
		state := r.URL.Query().Get("state")
		validState := state == ""
		for _, v := range []string{"queued", "running", "cancel_requested", "cancelled", "interrupted", "completed", "completed_truncated", "authorization_changed", "failed"} {
			validState = validState || state == v
		}
		if !validState {
			snmpFailure(w, errSNMPInput)
			return
		}
		_, table := networkTables(kind)
		items := []Object{}
		next := ""
		err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
			if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
				return err
			}
			rows, err := t.discoveryRows(r.Context(), table)
			if err != nil {
				return err
			}
			sort.Slice(rows, func(i, j int) bool { return Str(rows[i], "id") < Str(rows[j], "id") })
			for _, row := range rows {
				if Str(row, "id") <= after || state != "" && Str(row, "state") != state {
					continue
				}
				if _, err := t.discoveryAuthority(r.Context(), p, row, "read"); err != nil {
					continue
				}
				if len(items) == limit {
					next = Str(items[len(items)-1], "id")
					break
				}
				items = append(items, row)
			}
			return nil
		})
		if err != nil {
			snmpFailure(w, err)
			return
		}
		respond(w, 200, Object{"items": items, "limit": limit, "next_after": next, "pagination": "live keyset; refresh to include concurrent additions"})
	}
}
