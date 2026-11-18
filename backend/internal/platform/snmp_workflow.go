package platform

// Approved bounded read-only SNMP neighbor acquisition workflow (ADR-042).
// Secrets never enter this module's API, store, audit or response surfaces:
// plans reference operator-provisioned credential profiles by name only and
// working copies are zeroized after use.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/snmp"
	"noc.local/platform/internal/topology"
)

const snmpPlanLimit = 50
const snmpRunLimit = 100
const snmpCredentialLimit = 16

var errSNMPInput = errors.New("invalid bounded SNMP plan")
var errSNMPBudget = errors.New("snmp retained-record budget exceeded")

var snmpRefPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// snmpSecret is one zeroizable working copy of a provisioned profile.
type snmpSecret struct {
	Kind        string
	Community   string
	Credentials *snmp.Credentials
}

func (s *snmpSecret) zero() {
	s.Community = ""
	if s.Credentials != nil {
		s.Credentials.Zeroize()
		s.Credentials = nil
	}
}

// snmpSecrets maps provisioned credential references to their material.
type snmpSecrets map[string]snmpSecret

func snmpSecretsFromEnv() (snmpSecrets, error) {
	raw := ""
	if path := strings.TrimSpace(os.Getenv("NOC_SNMP_CREDENTIALS_FILE")); path != "" {
		if strings.TrimSpace(os.Getenv("NOC_SNMP_CREDENTIALS")) != "" {
			return nil, fmt.Errorf("set either NOC_SNMP_CREDENTIALS or NOC_SNMP_CREDENTIALS_FILE")
		}
		data, err := os.ReadFile(path)
		if err != nil || len(data) > 64*1024 {
			return nil, fmt.Errorf("cannot read NOC_SNMP_CREDENTIALS_FILE")
		}
		raw = string(data)
	} else {
		raw = os.Getenv("NOC_SNMP_CREDENTIALS")
	}
	return parseSNMPSecrets(raw)
}

func parseSNMPSecrets(raw string) (snmpSecrets, error) {
	secrets := snmpSecrets{}
	if strings.TrimSpace(raw) == "" {
		return secrets, nil
	}
	if len(raw) > 64*1024 || strings.ContainsAny(raw, "\x00\r\n") {
		return nil, fmt.Errorf("invalid NOC_SNMP_CREDENTIALS envelope")
	}
	var envelope map[string]Object
	if json.Unmarshal([]byte(raw), &envelope) != nil || len(envelope) == 0 || len(envelope) > snmpCredentialLimit {
		return nil, fmt.Errorf("invalid NOC_SNMP_CREDENTIALS envelope")
	}
	for ref, entry := range envelope {
		if !snmpRefPattern.MatchString(ref) {
			return nil, fmt.Errorf("invalid NOC_SNMP_CREDENTIALS reference")
		}
		kind := Str(entry, "kind")
		secret := snmpSecret{Kind: kind}
		allowed := map[string]bool{"kind": true}
		switch kind {
		case "v2c":
			allowed["community"] = true
			community := Str(entry, "community")
			if !validSNMPSecret(community) {
				return nil, fmt.Errorf("invalid NOC_SNMP_CREDENTIALS community")
			}
			secret.Community = community
		case "v3-authPriv":
			for _, key := range []string{"user_name", "auth_passphrase", "priv_passphrase"} {
				allowed[key] = true
			}
			user := Str(entry, "user_name")
			auth := Str(entry, "auth_passphrase")
			priv := Str(entry, "priv_passphrase")
			if user == "" || len(user) > 64 || strings.ContainsAny(user, "\x00\r\n") || !validSNMPSecret(auth) || !validSNMPSecret(priv) {
				return nil, fmt.Errorf("invalid NOC_SNMP_CREDENTIALS v3 credentials")
			}
			secret.Credentials = &snmp.Credentials{UserName: user, AuthPassphrase: auth, PrivPassphrase: priv}
		default:
			return nil, fmt.Errorf("invalid NOC_SNMP_CREDENTIALS kind")
		}
		for key := range entry {
			if !allowed[key] {
				return nil, fmt.Errorf("invalid NOC_SNMP_CREDENTIALS entry")
			}
		}
		secrets[ref] = secret
	}
	return secrets, nil
}

func validSNMPSecret(value string) bool {
	return len(value) >= 8 && len(value) <= 64 && !strings.ContainsAny(value, "\x00\r\n")
}

// workingCopy returns an independent zeroizable copy of one provisioned
// profile. The caller must call zero() when collection ends.
func (s snmpSecrets) workingCopy(ref string) (snmpSecret, bool) {
	secret, ok := s[ref]
	if !ok {
		return snmpSecret{}, false
	}
	out := snmpSecret{Kind: secret.Kind}
	if secret.Kind == "v2c" {
		out.Community = strings.Clone(secret.Community)
	} else if secret.Credentials != nil {
		out.Credentials = &snmp.Credentials{UserName: secret.Credentials.UserName, AuthPassphrase: strings.Clone(secret.Credentials.AuthPassphrase), PrivPassphrase: strings.Clone(secret.Credentials.PrivPassphrase)}
	}
	return out, true
}

// snmpPlanConfig is the stored immutable plan configuration. No secret
// material can appear in it: Credentials live only in provisioned profiles
// referenced by CredentialRef.
type snmpPlanConfig struct {
	SchemaVersion    int      `json:"schema_version"`
	Targets          []string `json:"targets"`
	CredentialRef    string   `json:"credential_ref"`
	ConnectorID      string   `json:"connector_id"`
	ProfileHash      string   `json:"profile_hash"`
	TimeoutMS        int      `json:"timeout_ms"`
	Retries          int      `json:"retries"`
	BudgetSeconds    int      `json:"budget_seconds"`
	MaxRows          int      `json:"max_rows"`
	MaxResponseBytes int      `json:"max_response_bytes"`
}

func (c snmpPlanConfig) validate() error {
	if c.SchemaVersion != 1 || len(c.Targets) < 1 || len(c.Targets) > 4 {
		return errSNMPInput
	}
	if !snmpRefPattern.MatchString(c.CredentialRef) || !validID.MatchString(c.ConnectorID) || !digestRe.MatchString(c.ProfileHash) {
		return errSNMPInput
	}
	seen := map[string]bool{}
	for _, target := range c.Targets {
		if seen[target] {
			return errSNMPInput
		}
		seen[target] = true
		host, port, err := net.SplitHostPort(target)
		if err != nil || host == "" || port == "" {
			return errSNMPInput
		}
		addr, err := netip.ParseAddr(host)
		if err != nil || addr.Zone() != "" || addr.Is4In6() || addr.IsUnspecified() || addr.IsMulticast() {
			return errSNMPInput
		}
		p, err := strconv.Atoi(port)
		if err != nil || p < 1 || p > 65535 {
			return errSNMPInput
		}
	}
	if c.TimeoutMS < 100 || c.TimeoutMS > 5000 || c.Retries < 0 || c.Retries > 1 || c.BudgetSeconds < 1 || c.BudgetSeconds > 60 || c.MaxRows < 1 || c.MaxRows > 100 || c.MaxResponseBytes < 512 || c.MaxResponseBytes > 65535 {
		return errSNMPInput
	}
	return nil
}

var digestRe = regexp.MustCompile(`^[a-f0-9]{64}$`)

func snmpConfig(row Object) (snmpPlanConfig, error) {
	var config snmpPlanConfig
	if evidence.Strict(Marshal(row["config"]), &config) != nil {
		return config, errSNMPInput
	}
	if err := config.validate(); err != nil {
		return config, err
	}
	if HashToken(string(Marshal(config))) != Str(row, "config_hash") {
		return config, ErrConflict
	}
	return config, nil
}

func snmpFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, errSNMPInput) {
		problem(w, 400, "invalid_snmp_plan", "Supply a bounded literal-agent SNMP plan referencing a provisioned credential profile and review reason.")
	} else if errors.Is(err, errSNMPBudget) {
		problem(w, 422, "snmp_capacity", "Retained SNMP capacity is reached. Existing plans and runs are preserved.")
	} else {
		failure(w, err)
	}
}

func (s *Server) registerSnmpRoutes() {
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/snmp/credentials", s.snmpCredentials)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/snmp/plans", s.snmpPlans)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/snmp/plans", s.snmpPropose)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/snmp/plans/{id}", s.snmpPlanDetail)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/snmp/plans/{id}/approve", s.snmpApprove)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/snmp/plans/{id}/revoke", s.snmpRevoke)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/snmp/plans/{id}/runs", s.snmpRun)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/snmp/runs/{id}", s.snmpRunRead)
}

// snmpCredentials lists provisioned references and kinds only. Secret
// material never crosses this surface.
func (s *Server) snmpCredentials(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.scope(w, r, "read"); !ok {
		return
	}
	items := []Object{}
	for ref, secret := range s.snmpSecrets {
		items = append(items, Object{"ref": ref, "kind": secret.Kind})
	}
	respond(w, 200, Object{"credentials": items})
}

func (s *Server) snmpPlans(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	result := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, nil, "read"); err != nil {
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "snmp_plans")
		if err != nil {
			return err
		}
		for _, row := range rows {
			if _, err := t.discoveryAuthority(r.Context(), p, row, "read"); err == nil {
				result = append(result, snmpPlanPublic(row))
			}
		}
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, Object{"items": result, "limit": snmpPlanLimit, "limitations": "Source LLDP identity observations only. No inferred links, device health or presence. Secrets are provisioned out of band and never returned."})
}

func snmpPlanPublic(row Object) Object {
	return Clone(row)
}

func (s *Server) snmpPlanDetail(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var plan Object
	runs := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.discoveryGet(r.Context(), "snmp_plans", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.discoveryAuthority(r.Context(), p, row, "read"); err != nil {
			return err
		}
		plan = snmpPlanPublic(row)
		all, err := t.discoveryRows(r.Context(), "snmp_runs")
		if err != nil {
			return err
		}
		for _, run := range all {
			if Str(run, "plan_id") != Str(row, "id") {
				continue
			}
			if _, err := t.discoveryAuthority(r.Context(), p, run, "read"); err != nil {
				continue
			}
			runs = append(runs, Clone(run))
		}
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	// Newest first by creation stamp, stable by id.
	for i := 0; i < len(runs); i++ {
		for j := i + 1; j < len(runs); j++ {
			if Str(runs[j], "created_at") > Str(runs[i], "created_at") || Str(runs[j], "created_at") == Str(runs[i], "created_at") && Str(runs[j], "id") > Str(runs[i], "id") {
				runs[i], runs[j] = runs[j], runs[i]
			}
		}
	}
	if len(runs) > 100 {
		runs = runs[:100]
	}
	respond(w, 200, Object{"plan": plan, "runs": runs})
}

// snmpDestination resolves the approved destination profile for a plan and
// verifies the connector/profile binding under current authority.
func (t *Tx) snmpDestination(ctx context.Context, connectorID, profileHash string) (Object, topology.Definition, error) {
	c, err := t.Get(ctx, "connectors", connectorID)
	if err != nil {
		return nil, topology.Definition{}, err
	}
	ps, err := topologyProfiles(c)
	if err != nil {
		return nil, topology.Definition{}, err
	}
	var profile Object
	for _, candidate := range ps {
		if Str(candidate, "profile_hash") == profileHash && Str(candidate, "state") == "approved" {
			if profile != nil {
				return nil, topology.Definition{}, ErrConflict
			}
			profile = candidate
		}
	}
	if profile == nil {
		return nil, topology.Definition{}, ErrConflict
	}
	if _, err = t.topologyProfileBinding(ctx, c, profile, true); err != nil {
		return nil, topology.Definition{}, err
	}
	d, err := topologyDefinition(profile)
	if err != nil || len(d.LocalChassis) == 0 {
		return nil, topology.Definition{}, ErrConflict
	}
	return profile, d, nil
}

func (s *Server) snmpPropose(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "engineer")
	if !ok {
		return
	}
	var body struct {
		Name            string         `json:"name"`
		Site            string         `json:"site"`
		Reason          string         `json:"reason"`
		ValidityMinutes int            `json:"validity_minutes"`
		Config          snmpPlanConfig `json:"config"`
	}
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Name) == "" || len(body.Name) > 128 || strings.ContainsAny(body.Name, "\x00\r\n") || strings.TrimSpace(body.Site) == "" || len(body.Site) > 128 || strings.ContainsAny(body.Site, "\x00\r\n") || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 || body.ValidityMinutes < 1 || body.ValidityMinutes > 1440 {
		snmpFailure(w, errSNMPInput)
		return
	}
	if body.Config.validate() != nil {
		snmpFailure(w, errSNMPInput)
		return
	}
	if _, ok := s.snmpSecrets[body.Config.CredentialRef]; !ok {
		snmpFailure(w, errSNMPInput)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		snmpFailure(w, errSNMPInput)
		return
	}
	hash := HashToken(string(Marshal(body)))
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if _, err := t.discoveryAuthority(r.Context(), p, Object{"site": body.Site}, "engineer"); err != nil {
			return err
		}
		_, d, err := t.snmpDestination(r.Context(), body.Config.ConnectorID, body.Config.ProfileHash)
		if err != nil {
			return errSNMPInput
		}
		if d.Site != body.Site {
			return errSNMPInput
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			result, err = t.discoveryGet(r.Context(), "snmp_plans", Str(cached, "id"))
			if err != nil {
				return err
			}
			_, err = t.discoveryAuthority(r.Context(), p, result, "engineer")
			return err
		}
		rows, err := t.discoveryRows(r.Context(), "snmp_plans")
		if err != nil {
			return err
		}
		if len(rows) >= snmpPlanLimit {
			return errSNMPBudget
		}
		result = NewObject(t.now, Object{"schema_version": 1, "record_type": "snmp_plan", "name": body.Name, "site": body.Site, "reason": body.Reason, "config": body.Config, "validity_minutes": body.ValidityMinutes, "requested_by": p.ID, "state": "proposed", "config_hash": HashToken(string(Marshal(body.Config))), "target_count": len(body.Config.Targets), "credential_kind": s.snmpSecrets[body.Config.CredentialRef].Kind, "credential_ref": body.Config.CredentialRef, "profile_hash": body.Config.ProfileHash, "connector_id": body.Config.ConnectorID})
		if err = t.discoveryPut(r.Context(), "snmp_plans", result, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "snmp.proposed", Str(result, "id"), Object{"site": body.Site, "config_hash": result["config_hash"], "targets": body.Config.Targets, "credential_ref": body.Config.CredentialRef, "reason": body.Reason}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "snmp_plans", Str(result, "id"), body.Site); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": result["id"]})
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 201, snmpPlanPublic(result))
}

func (s *Server) snmpApprove(w http.ResponseWriter, r *http.Request) {
	s.snmpTransition(w, r, true)
}
func (s *Server) snmpRevoke(w http.ResponseWriter, r *http.Request) {
	s.snmpTransition(w, r, false)
}

func (s *Server) snmpTransition(w http.ResponseWriter, r *http.Request, approve bool) {
	p, m, ok := s.scope(w, r, "approve")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if decode(r, &body) != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 4000 {
		snmpFailure(w, errSNMPInput)
		return
	}
	var result Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.discoveryGet(r.Context(), "snmp_plans", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.discoveryAuthority(r.Context(), p, row, "approve"); err != nil {
			return err
		}
		version := Num(row, "version")
		if r.Header.Get("If-Match") != fmt.Sprint(version) {
			return ErrConflict
		}
		if approve {
			if Str(row, "state") != "proposed" {
				return ErrConflict
			}
			if Str(row, "requested_by") == p.ID {
				return ErrSeparation
			}
			config, err := snmpConfig(row)
			if err != nil {
				return errSNMPInput
			}
			if _, ok := s.snmpSecrets[config.CredentialRef]; !ok {
				return errSNMPInput
			}
			if _, _, err := t.snmpDestination(r.Context(), config.ConnectorID, config.ProfileHash); err != nil {
				return ErrConflict
			}
			requester := Principal{ID: Str(row, "requested_by")}
			if _, err = t.discoveryAuthority(r.Context(), requester, row, "engineer"); err != nil {
				return err
			}
			row["approved_by"], row["approved_at"], row["expires_at"], row["state"] = p.ID, Stamp(t.now), Stamp(t.now.Add(time.Duration(Num(row, "validity_minutes"))*time.Minute)), "approved"
		} else {
			if Str(row, "state") == "revoked" {
				return ErrConflict
			}
			row["state"], row["revoked_by"], row["revoked_at"] = "revoked", p.ID, Stamp(t.now)
		}
		row["review_reason"] = body.Reason
		if err = t.discoveryPut(r.Context(), "snmp_plans", row, version); err != nil {
			return err
		}
		action := "snmp.revoked"
		if approve {
			action = "snmp.approved"
		}
		if err = t.Audit(r.Context(), p.Name, action, Str(row, "id"), Object{"config_hash": row["config_hash"], "reason": body.Reason, "expires_at": row["expires_at"]}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "snmp_plans", Str(row, "id"), Str(row, "site")); err != nil {
			return err
		}
		result = row
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, snmpPlanPublic(result))
}

// snmpRunAuthority revalidates the complete run preconditions under current
// authority. It is re-run at commit so a mid-run authorization change
// suppresses admission instead of publishing.
func (t *Tx) snmpRunAuthority(ctx context.Context, p Principal, plan, run Object) error {
	if _, err := t.discoveryAuthority(ctx, p, plan, "engineer"); err != nil {
		return err
	}
	expires, err := time.Parse(time.RFC3339Nano, Str(plan, "expires_at"))
	if err != nil || !expires.After(t.now) || Str(plan, "state") != "approved" || Str(plan, "approved_by") == Str(plan, "requested_by") {
		return ErrConflict
	}
	if _, err := t.discoveryAuthority(ctx, Principal{ID: Str(plan, "approved_by")}, plan, "approve"); err != nil {
		return err
	}
	config, err := snmpConfig(plan)
	if err != nil {
		return ErrConflict
	}
	if _, _, err := t.snmpDestination(ctx, config.ConnectorID, config.ProfileHash); err != nil {
		return ErrConflict
	}
	if run != nil {
		lease, err := time.Parse(time.RFC3339Nano, Str(run, "lease_until"))
		if err != nil || !lease.After(t.now) || Str(run, "state") != "running" || Str(plan, "active_run_id") != Str(run, "id") || Str(run, "config_hash") != Str(plan, "config_hash") || Num(run, "plan_version") != Num(plan, "version") {
			return ErrConflict
		}
	}
	return nil
}

// snmpAgentResult is one agent's bounded collection outcome. Found counts
// decoded remote-neighbor records; Observed carries contract-valid rows.
type snmpAgentResult struct {
	Agent     string
	State     string // "collected" | "failed"
	Error     string
	Truncated bool
	Found     int
	Observed  []topology.Observation
}

// snmpCollection is the bounded collection outcome of all approved agents.
type snmpCollection struct {
	StartedAt    time.Time
	CompletedAt  time.Time
	Agents       []snmpAgentResult
	LocalChassis topology.Identity
}

type snmpRunConfig struct {
	Targets          []string
	Secret           snmpSecret
	TimeoutMS        int
	Retries          int
	BudgetSeconds    int
	MaxRows          int
	MaxResponseBytes int
	LocalChassis     topology.Identity
}

type snmpCollectFunc func(ctx context.Context, config snmpRunConfig) snmpCollection

// engineConfig assembles one engine configuration for one agent with a
// zeroizable community/credential pair.
func engineConfig(rc snmpRunConfig, agent string) (snmp.Config, func()) {
	oids := []string{}
	for _, root := range append(snmp.RemoteColumns(), snmp.LocalPortColumn()) {
		oids = append(oids, string(root))
	}
	cfg := snmp.Config{Agents: []string{agent}, OIDs: oids, TimeoutMS: rc.TimeoutMS, Retries: rc.Retries, BudgetSeconds: rc.BudgetSeconds, MaxRows: rc.MaxRows, MaxResponseBytes: rc.MaxResponseBytes}
	zero := func() {}
	if rc.Secret.Kind == "v2c" {
		cfg.Community = rc.Secret.Community
	} else if rc.Secret.Credentials != nil {
		creds := &snmp.Credentials{UserName: rc.Secret.Credentials.UserName, AuthPassphrase: strings.Clone(rc.Secret.Credentials.AuthPassphrase), PrivPassphrase: strings.Clone(rc.Secret.Credentials.PrivPassphrase)}
		cfg.Credentials = creds
		zero = creds.Zeroize
	}
	return cfg, zero
}

// collectSNMPLive is the real bounded acquisition: read-only engine walks of
// the exact LLDP identity columns per agent, decoded into contract-valid
// neighbor rows only. Unmapped raw identities are reported per agent and
// never coerced. Working credential copies are zeroized per agent.
func collectSNMPLive(ctx context.Context, rc snmpRunConfig) snmpCollection {
	collection := snmpCollection{StartedAt: time.Now().UTC(), LocalChassis: rc.LocalChassis}
	deadline := collection.StartedAt.Add(time.Duration(rc.BudgetSeconds) * time.Second)
	for _, agent := range rc.Targets {
		result := snmpAgentResult{Agent: agent, State: "collected"}
		if ctx.Err() != nil || time.Now().UTC().After(deadline) {
			result.State, result.Error = "failed", "collection budget exhausted"
			collection.Agents = append(collection.Agents, result)
			continue
		}
		observed, found, truncated, err := walkAgent(ctx, rc, agent)
		result.Found, result.Observed, result.Truncated = found, observed, truncated
		if err != nil {
			result.State, result.Error, result.Observed, result.Found = "failed", err.Error(), nil, 0
		}
		collection.Agents = append(collection.Agents, result)
	}
	collection.CompletedAt = time.Now().UTC()
	return collection
}

func walkAgent(ctx context.Context, rc snmpRunConfig, agent string) ([]topology.Observation, int, bool, error) {
	cfg, zero := engineConfig(rc, agent)
	defer zero()
	client, err := snmp.Open(ctx, cfg, agent)
	if err != nil {
		return nil, 0, false, err
	}
	defer client.Close()
	rows := []snmp.Observation{}
	truncated := false
	for _, root := range append(snmp.RemoteColumns(), snmp.LocalPortColumn()) {
		result, err := client.Walk(ctx, root)
		if err != nil {
			return nil, 0, truncated, err
		}
		rows = append(rows, result.Rows...)
		if result.Truncated {
			truncated = true
		}
	}
	records, err := snmp.DecodeLLDP(rows)
	if err != nil {
		return nil, 0, truncated, err
	}
	locPorts := map[uint32]topology.Identity{}
	for _, record := range records {
		if record.ChassisIDSubtype == 0 && record.PortIDSubtype == 0 {
			if record.LocalPortID != "" {
				locPorts[record.Index.LocalPortNum] = topology.Identity{Kind: "interface_name", Value: record.LocalPortID}
			}
		}
	}
	observed := []topology.Observation{}
	found := 0
	for _, record := range records {
		if record.ChassisIDSubtype == 0 && record.PortIDSubtype == 0 {
			continue
		}
		found++
		row, err := record.Observation(rc.LocalChassis, locPorts[record.Index.LocalPortNum])
		if err != nil {
			continue // reported unmapped: never coerced into the contract
		}
		observed = append(observed, row)
	}
	return observed, found, truncated, nil
}

func (s *Server) snmpRun(w http.ResponseWriter, r *http.Request) {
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
	var run Object
	var config snmpPlanConfig
	var localChassis topology.Identity
	replay := false
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		plan, err := t.discoveryGet(r.Context(), "snmp_plans", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.discoveryAuthority(r.Context(), p, plan, "engineer"); err != nil {
			return err
		}
		cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
		if err != nil {
			return err
		}
		if found {
			run, err = t.discoveryGet(r.Context(), "snmp_runs", Str(cached, "id"))
			replay = true
			return err
		}
		if r.Header.Get("If-Match") != fmt.Sprint(Num(plan, "version")) {
			return ErrConflict
		}
		if err = t.snmpRunAuthority(r.Context(), p, plan, nil); err != nil {
			return err
		}
		planConfig, err := snmpConfig(plan)
		if err != nil {
			return err
		}
		if _, ok := s.snmpSecrets[planConfig.CredentialRef]; !ok {
			return errSNMPInput
		}
		allRuns, err := t.discoveryRows(r.Context(), "snmp_runs")
		if err != nil {
			return err
		}
		count := 0
		for _, candidate := range allRuns {
			if Str(candidate, "plan_id") == Str(plan, "id") {
				count++
			}
			if Str(candidate, "state") == "running" {
				lease, err := time.Parse(time.RFC3339Nano, Str(candidate, "lease_until"))
				if err != nil || lease.After(t.now) {
					return ErrConflict // one active bounded collection run per workspace
				}
			}
		}
		if count >= snmpRunLimit {
			return errSNMPBudget
		}
		config, err = snmpConfig(plan)
		if err != nil {
			return errSNMPInput
		}
		_, d, err := t.snmpDestination(r.Context(), config.ConnectorID, config.ProfileHash)
		if err != nil {
			return err
		}
		localChassis = d.LocalChassis[0]
		run = NewObject(t.now, Object{"schema_version": 1, "record_type": "snmp_run", "plan_id": plan["id"], "site": plan["site"], "config_hash": plan["config_hash"], "connector_id": plan["connector_id"], "profile_hash": plan["profile_hash"], "state": "running", "requested_by": p.ID, "actor": p.Name, "reason": body.Reason, "lease_until": Stamp(t.now.Add(time.Duration(config.BudgetSeconds)*time.Second + 30*time.Second)), "requested_at": Stamp(t.now)})
		previousVersion := Num(plan, "version")
		plan["active_run_id"] = run["id"]
		if err = t.discoveryPut(r.Context(), "snmp_plans", plan, previousVersion); err != nil {
			return err
		}
		run["plan_version"] = plan["version"]
		if err = t.discoveryPut(r.Context(), "snmp_runs", run, 0); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.Name, "snmp.started", Str(run, "id"), Object{"plan_id": plan["id"], "config_hash": plan["config_hash"], "reason": body.Reason}); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, Object{"id": run["id"]})
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	if replay {
		respond(w, 200, run)
		return
	}
	secret, ok := s.snmpSecrets.workingCopy(config.CredentialRef)
	if !ok {
		snmpFailure(w, errSNMPInput)
		return
	}
	rc := snmpRunConfig{Targets: config.Targets, Secret: secret, TimeoutMS: config.TimeoutMS, Retries: config.Retries, BudgetSeconds: config.BudgetSeconds, MaxRows: config.MaxRows, MaxResponseBytes: config.MaxResponseBytes, LocalChassis: localChassis}
	collection := s.collectSNMP(r.Context(), rc)
	secret.zero()
	// Retain the result even after the browser disconnects. A short
	// independent commit context never extends collection authority.
	commitCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = s.Store.With(commitCtx, m.ID, func(t *Tx) error {
		current, err := t.discoveryGet(commitCtx, "snmp_runs", Str(run, "id"))
		if err != nil {
			return err
		}
		plan, err := t.discoveryGet(commitCtx, "snmp_plans", r.PathValue("id"))
		if err != nil {
			return err
		}
		result, state := snmpAssembleResult(plan, collection)
		if t.snmpRunAuthority(commitCtx, p, plan, current) != nil {
			state = "authorization_changed"
			result.fields["state"] = state
			delete(result.fields, "batch")
			result.fields["rows_published"] = 0
		}
		if state == "failed" {
			delete(result.fields, "batch")
			result.fields["rows_published"] = 0
		}
		if state == "completed" || state == "completed_truncated" {
			batch := topology.Batch{SchemaVersion: 1, BatchID: ID(), ProfileHash: Str(plan, "profile_hash"), ObservedAt: collection.CompletedAt, Complete: state == "completed", Observations: result.kept}
			receipt, err := t.admitTopologyBatch(commitCtx, Str(plan, "connector_id"), string(Marshal(batch)), p.Name, "snmp.batch.admitted", Object{"plan_id": plan["id"], "run_id": current["id"]})
			if err != nil {
				return err
			}
			result.fields["batch"] = Object{"id": batch.BatchID, "receipt": Str(receipt, "payload_hash"), "profile_hash": batch.ProfileHash, "connector_id": Str(plan, "connector_id")}
		}
		current["state"], current["result"], current["completed_at"] = state, result.object(), Stamp(t.now)
		if err = t.discoveryPut(commitCtx, "snmp_runs", current, Num(current, "version")); err != nil {
			return err
		}
		if Str(plan, "active_run_id") == Str(current, "id") {
			delete(plan, "active_run_id")
			plan["latest_run_id"] = current["id"]
			if err = t.discoveryPut(commitCtx, "snmp_plans", plan, Num(plan, "version")); err != nil {
				return err
			}
		}
		if err = t.Audit(commitCtx, p.Name, "snmp.finished", Str(current, "id"), Object{"state": state, "rows_acquired": result.fields["rows_acquired"], "rows_published": result.fields["rows_published"]}); err != nil {
			return err
		}
		if err = t.Change(commitCtx, "snmp_plans", Str(plan, "id"), Str(plan, "site")); err != nil {
			return err
		}
		run = current
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, run)
}

// snmpRunResult assembles the retained evidence record and the trimmed
// observation list from one bounded collection.
type snmpRunResult struct {
	fields        Object
	kept          []topology.Observation
	agentEvidence []Object
}

func (r snmpRunResult) object() Object {
	out := Clone(r.fields)
	out["agents"] = r.agentEvidence
	return out
}

// snmpAssembleResult applies the plan row budget to a collection and derives
// the retained run state. Completed runs have rows_expected == rows_acquired;
// budget cuts and walk truncation produce completed_truncated. A collection
// where no approved agent produced rows ends failed with no admission.
func snmpAssembleResult(plan Object, collection snmpCollection) (snmpRunResult, string) {
	config, _ := snmpConfig(plan)
	expected := 0
	for _, agent := range collection.Agents {
		expected += agent.Found
	}
	if expected == 0 {
		for _, agent := range collection.Agents {
			expected += len(agent.Observed)
		}
	}
	truncated := false
	for _, agent := range collection.Agents {
		if agent.Truncated {
			truncated = true
		}
	}
	kept := []topology.Observation{}
	perAgent := []int{}
	for _, agent := range collection.Agents {
		rows := agent.Observed
		if len(kept)+len(rows) > config.MaxRows {
			rows = rows[:max(0, config.MaxRows-len(kept))]
			truncated = true
		}
		kept = append(kept, rows...)
		perAgent = append(perAgent, len(rows))
	}
	agentEvidence := []Object{}
	collected := 0
	for i, agent := range collection.Agents {
		state := agent.State
		if agent.State == "collected" && perAgent[i] == 0 && agent.Found > 0 {
			state = "failed"
		}
		if state == "collected" {
			collected++
		}
		evidence := Object{"agent": agent.Agent, "state": state, "rows": perAgent[i], "truncated": agent.Truncated}
		if agent.Error != "" {
			evidence["error"] = agent.Error
		}
		agentEvidence = append(agentEvidence, evidence)
	}
	state := "completed"
	if truncated {
		state = "completed_truncated"
	}
	if collected == 0 {
		state = "failed"
	}
	fields := Object{"state": state, "started_at": Stamp(collection.StartedAt), "completed_at": Stamp(collection.CompletedAt), "rows_expected": expected, "rows_acquired": len(kept), "rows_published": len(kept)}
	if state == "failed" {
		fields["rows_acquired"], fields["rows_published"] = 0, 0
		kept = nil
	}
	if truncated {
		fields["truncation_reason"] = "max_rows"
	}
	return snmpRunResult{fields: fields, kept: kept, agentEvidence: agentEvidence}, state
}

func (s *Server) snmpRunRead(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var out Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		row, err := t.discoveryGet(r.Context(), "snmp_runs", r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err = t.discoveryAuthority(r.Context(), p, row, "read"); err != nil {
			return err
		}
		out = Clone(row)
		return nil
	})
	if err != nil {
		snmpFailure(w, err)
		return
	}
	respond(w, 200, out)
}
