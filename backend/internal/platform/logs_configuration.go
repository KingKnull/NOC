package platform

import (
	"encoding/json"
	"fmt"
	"net/http"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/networkintel"
	"strconv"
	"strings"
	"time"
)

func logFields(body Object, keys ...string) (Object, error) {
	known := map[string]bool{}
	for _, key := range keys {
		known[key] = true
	}
	for key, value := range body {
		if !known[key] {
			return nil, fmt.Errorf("unsupported field: %s", key)
		}
		switch key {
		case "definition", "network_profile":
			if _, ok := value.(map[string]any); !ok {
				return nil, fmt.Errorf("invalid rule definition")
			}
		case "redactions", "data_capabilities":
			if _, ok := value.([]any); !ok {
				return nil, fmt.Errorf("invalid array field: %s", key)
			}
		case "favorite":
			if _, ok := value.(bool); !ok {
				return nil, fmt.Errorf("invalid favorite flag")
			}
		case "days":
			n, ok := value.(float64)
			if !ok || n != float64(int64(n)) {
				return nil, fmt.Errorf("invalid integer retention days")
			}
		default:
			text, ok := value.(string)
			if !ok || len(text) > 16384 {
				return nil, fmt.Errorf("invalid field: %s", key)
			}
		}
	}
	return body, nil
}

func logVersion(r *http.Request) (int64, error) {
	n, err := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("If-Match with the current version is required")
	}
	return n, nil
}
func (s *Server) logConfigure(w http.ResponseWriter, r *http.Request) {
	kind := logKind(r.PathValue("section"))
	action := "configure"
	if kind == "saved_search" {
		action = "write"
	}
	p, m, ok := s.logScope(w, r, action)
	if !ok {
		return
	}
	if kind != "source" && kind != "rule" && kind != "saved_search" && kind != "retention" {
		failure(w, ErrNotFound)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 65536)
	body := Object{}
	if r.Method != "DELETE" {
		if err := decode(r, &body); err != nil {
			problem(w, 400, "invalid_configuration", err.Error())
			return
		}
	}
	var result Object
	token := ""
	key := r.Header.Get("Idempotency-Key")
	hash := HashToken(string(Marshal(body)) + r.Method + r.Header.Get("If-Match"))
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(current, action) {
			return ErrNotFound
		}
		m = current
		if key != "" {
			cached, found, err := t.CachedMutation(r.Context(), p.ID, r.URL.Path, key, hash)
			if err != nil {
				return err
			}
			if found {
				result = cached
				return nil
			}
		}
		expected := int64(0)
		if r.Method != "POST" {
			expected, err = logVersion(r)
			if err != nil {
				return err
			}
			result, err = t.logGet(r.Context(), kind, r.PathValue("id"))
			if err != nil {
				return err
			}
			if !visible(m, result) || Num(result, "version") != expected {
				return ErrConflict
			}
			if kind == "saved_search" && Str(result, "owner_id") != p.ID && !allowed(m, "configure") {
				return ErrNotFound
			}
			if r.Method == "DELETE" {
				result["state"] = "archived"
				if kind == "rule" {
					var rule logintel.Rule
					if json.Unmarshal(Marshal(result["definition"]), &rule) != nil {
						return ErrConflict
					}
					rule.Status = "archived"
					result["definition"] = rule
				}
				if err = t.logPut(r.Context(), kind, result, expected); err != nil {
					return err
				}
				return t.Audit(r.Context(), p.ID, "logs."+kind+".archived", Str(result, "id"), Object{})
			}
			if Str(result, "state") == "enabled" || Str(result, "state") == "archived" {
				return fmt.Errorf("disable an active configuration before editing")
			}
		}
		if expected == 0 {
			result = NewObject(t.now, Object{"owner_id": p.ID, "created_by": p.ID, "state": "draft"})
		}
		site := Str(body, "site")
		if site == "" && expected > 0 {
			site = Str(result, "site")
		}
		if !visible(m, Object{"site": site}) {
			return ErrNotFound
		}
		result["site"] = site
		switch kind {
		case "source":
			if _, err = logFields(body, "name", "source_type", "site", "asset_id", "timezone", "redactions", "data_capabilities", "description", "network_profile"); err != nil {
				return err
			}
			if len(Str(body, "name")) < 1 || len(Str(body, "name")) > 120 || site == "" {
				return fmt.Errorf("source name and site are required")
			}
			typ := Str(body, "source_type")
			switch typ {
			case "syslog", "linux", "application", "firewall", "network", "journald", "zeek", "suricata":
			default:
				return fmt.Errorf("invalid source_type")
			}
			if name := Str(body, "timezone"); name != "" {
				if _, err = time.LoadLocation(name); err != nil {
					return fmt.Errorf("invalid timezone")
				}
			}
			if assetID := Str(body, "asset_id"); assetID != "" {
				asset, err := t.Get(r.Context(), "assets", assetID)
				if err != nil || !visible(m, asset) || Str(asset, "site") != site {
					return ErrNotFound
				}
			}
			for field, value := range body {
				result[field] = value
			}
			if networkSource(result) {
				profile, e := networkintel.ValidateProfile(Marshal(body["network_profile"]))
				if e != nil {
					return e
				}
				if e = t.networkAssetAuthority(r.Context(), profile, site, m); e != nil {
					return e
				}
				all, e := t.networkSources(r.Context())
				if e != nil {
					return e
				}
				existingNetwork := false
				for _, item := range all {
					if Str(item, "id") == Str(result, "id") {
						existingNetwork = true
					}
				}
				if !existingNetwork && len(all) >= networkintel.SourceLimit {
					return fmt.Errorf("invalid network source budget: maximum 20")
				}
				result["network_profile"], result["network_profile_hash"] = profile, networkintel.Hash(profile)
			} else {
				delete(result, "network_profile")
				delete(result, "network_profile_hash")
			}
			// Every edit requires the current author and a fresh independent review.
			result["created_by"] = p.ID
			delete(result, "approved_by")
			delete(result, "approved_at")
			if _, err = logRedactions(result); err != nil {
				return err
			}
			dummy := logintel.Event{StructuredFields: map[string]any{}, IngestionMetadata: map[string]any{}}
			redactions, _ := logRedactions(result)
			if err = logintel.RedactEvent(&dummy, redactions); err != nil {
				return err
			}
			if expected == 0 {
				connector := NewObject(t.now, Object{"name": Str(body, "name"), "kind": "log", "site": site, "state": "pending", "health": "unknown"})
				connector["id"] = Str(result, "id")
				if err = t.Put(r.Context(), "connectors", connector, 0); err != nil {
					return err
				}
				token = Token()
				if t.sql != nil {
					if _, err = t.sql.Exec(r.Context(), "INSERT INTO connector_credentials(connector_id,workspace_id,token_hash) VALUES($1,$2,$3)", Str(result, "id"), m.ID, HashToken(token)); err != nil {
						return err
					}
				}
			}
		case "rule":
			if _, err = logFields(body, "definition", "site", "catalogue_id"); err != nil {
				return err
			}
			var rule logintel.Rule
			if err = evidence.Strict(Marshal(body["definition"]), &rule); err != nil {
				return fmt.Errorf("invalid rule definition")
			}
			rule.ID, rule.WorkspaceID, rule.Site, rule.Version, rule.Status = Str(result, "id"), m.ID, site, int(expected+1), "draft"
			if err = logintel.ValidateRule(rule); err != nil {
				return err
			}
			result["definition"], result["name"], result["state"], result["catalogue_id"], result["definition_sha256"] = rule, rule.Name, "draft", Str(body, "catalogue_id"), logintel.RuleHash(rule)
		case "saved_search":
			if _, err = logFields(body, "name", "description", "query", "site", "sharing", "favorite"); err != nil {
				return err
			}
			if Str(body, "name") == "" || len(Str(body, "name")) > 120 || len(Str(body, "description")) > 2048 {
				return fmt.Errorf("invalid saved-search name or description")
			}
			if _, err = logintel.ParseQuery(Str(body, "query")); err != nil {
				return err
			}
			sharing := Str(body, "sharing")
			if sharing != "private" && sharing != "workspace" {
				return fmt.Errorf("sharing must be private or workspace")
			}
			for field, value := range body {
				result[field] = value
			}
			result["state"] = "active"
		case "retention":
			if _, err = logFields(body, "name", "site", "days", "source_type", "severity", "reason"); err != nil {
				return err
			}
			days := Num(body, "days")
			if days < 1 || days > 3650 || Str(body, "reason") == "" {
				return fmt.Errorf("retention days and reason are required")
			}
			for field, value := range body {
				result[field] = value
			}
			result["state"] = "draft"
			result["indexed_enforcement"] = "requires_backend_policy"
			result["evidence_excluded"] = true
		}
		if err = t.logPut(r.Context(), kind, result, expected); err != nil {
			return err
		}
		if err = t.Audit(r.Context(), p.ID, "logs."+kind+".configured", Str(result, "id"), Object{"state": Str(result, "state")}); err != nil {
			return err
		}
		if err = t.Change(r.Context(), "logs", Str(result, "id"), site); err != nil {
			return err
		}
		return t.CacheMutation(r.Context(), p.ID, r.URL.Path, key, hash, result)
	})
	if err != nil {
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "must") || strings.Contains(err.Error(), "disable") || strings.Contains(err.Error(), "unsupported") {
			problem(w, 400, "invalid_configuration", err.Error())
		} else {
			failure(w, err)
		}
		return
	}
	if token != "" {
		if s.Store.Pool == nil {
			s.mu.Lock()
			s.credential[Str(result, "id")] = struct{ WS, Hash string }{m.ID, HashToken(token)}
			s.mu.Unlock()
		}
		result = Clone(result)
		result["credential_token"] = token
	}
	status := 200
	if r.Method == "POST" {
		status = 201
	}
	respond(w, status, result)
}
func (s *Server) logAction(w http.ResponseWriter, r *http.Request) {
	kind := logKind(r.PathValue("section"))
	action := r.PathValue("action")
	p, m, ok := s.logScope(w, r, "configure")
	if !ok {
		return
	}
	if kind == "rule" && action == "test" {
		s.testLogRule(w, r, p, m)
		return
	}
	if kind != "source" && kind != "rule" && kind != "retention" {
		failure(w, ErrNotFound)
		return
	}
	expected, err := logVersion(r)
	if err != nil {
		problem(w, 400, "invalid_version", err.Error())
		return
	}
	body := Object{}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	if err = decode(r, &body); err != nil {
		problem(w, 400, "invalid_action", err.Error())
		return
	}
	if len(Str(body, "reason")) < 1 || len(Str(body, "reason")) > 2048 {
		problem(w, 400, "invalid_action", "A bounded review reason is required.")
		return
	}
	var result Object
	rotatedToken := ""
	err = s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		current, err := t.sharedViewMembership(r.Context(), p, false)
		if err != nil || !allowed(current, "configure") {
			return ErrNotFound
		}
		m = current
		result, err = t.logGet(r.Context(), kind, r.PathValue("id"))
		if err != nil {
			return err
		}
		if !visible(m, result) || Num(result, "version") != expected {
			return ErrConflict
		}
		if kind == "source" && action == "rotate-credential" {
			if nativeLogSource(result) {
				return ErrNotFound
			}
			if Str(result, "state") == "archived" {
				return ErrConflict
			}
			rotatedToken = Token()
			if t.sql != nil {
				if _, err = t.sql.Exec(r.Context(), "UPDATE connector_credentials SET token_hash=$3,active=true WHERE workspace_id=$1 AND connector_id=$2", m.ID, Str(result, "id"), HashToken(rotatedToken)); err != nil {
					return err
				}
			}
			result["credential_rotated_at"] = Stamp(t.now)
			if err = t.logPut(r.Context(), kind, result, expected); err != nil {
				return err
			}
			return t.Audit(r.Context(), p.ID, "logs.source.credential_rotated", Str(result, "id"), Object{"reason": Str(body, "reason")})
		}
		target := ""
		switch action {
		case "testing":
			target = "testing"
		case "enable":
			target = "enabled"
		case "disable":
			target = "disabled"
		case "archive":
			target = "archived"
		default:
			return fmt.Errorf("invalid lifecycle action")
		}
		if Str(result, "state") == "archived" {
			return ErrConflict
		}
		if target == "enabled" {
			if Str(result, "created_by") == p.ID {
				return ErrSeparation
			}
			author := Principal{ID: Str(result, "created_by")}
			authorM, err := t.sharedViewMembership(r.Context(), author, false)
			if err != nil || !allowed(authorM, "configure") || !visible(authorM, result) {
				return ErrNotFound
			}
			if kind == "rule" && (Str(result, "last_test_sha256") != Str(result, "definition_sha256") || Str(result, "last_test_state") != "complete") {
				return fmt.Errorf("successful complete historical testing of this definition is required")
			}
			if kind == "retention" {
				return fmt.Errorf("indexed retention requires a commissioned backend policy; enable is not yet available")
			}
			result["approved_by"], result["approved_at"] = p.ID, Stamp(t.now)
			if kind == "source" && networkSource(result) {
				profile, e := sourceNetworkProfile(result)
				if e != nil {
					return e
				}
				if e = t.networkAssetAuthority(r.Context(), profile, Str(result, "site"), m); e != nil {
					return e
				}
				if e = t.networkAssetAuthority(r.Context(), profile, Str(result, "site"), authorM); e != nil {
					return e
				}
			}
		}
		if kind == "rule" {
			var rule logintel.Rule
			if err = json.Unmarshal(Marshal(result["definition"]), &rule); err != nil {
				return err
			}
			if !logintel.ValidRuleTransition(rule.Status, target) {
				return ErrConflict
			}
			rule.Status = target
			result["definition"] = rule
			if target == "enabled" {
				result["due_at"] = Stamp(t.now)
				result["activated_at"] = Stamp(t.now)
			}
		}
		result["state"] = target
		if err = t.logPut(r.Context(), kind, result, expected); err != nil {
			return err
		}
		return t.Audit(r.Context(), p.ID, "logs."+kind+"."+action, Str(result, "id"), Object{"reason": Str(body, "reason"), "definition_sha256": Str(result, "definition_sha256")})
	})
	if err != nil {
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "not yet") || strings.Contains(err.Error(), "invalid") {
			problem(w, 400, "invalid_action", err.Error())
		} else {
			failure(w, err)
		}
		return
	}
	if rotatedToken != "" {
		if s.Store.Pool == nil {
			s.mu.Lock()
			s.credential[Str(result, "id")] = struct{ WS, Hash string }{m.ID, HashToken(rotatedToken)}
			s.mu.Unlock()
		}
		result = Clone(result)
		result["credential_token"] = rotatedToken
	}
	respond(w, 200, result)
}
