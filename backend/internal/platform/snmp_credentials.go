package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"strings"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/snmp"
)

const snmpCredentialBytes = 64 * 1024

var errSNMPProvision = errors.New("invalid or unsafe SNMP credential provisioning")

// Secret material is deployment-owned, immutable after startup and never JSON.
// Legacy entries without grant metadata load disabled, for explicit migration.
type snmpSecret struct {
	Kind        string                `json:"-"`
	Community   string                `json:"-"`
	Credentials *snmp.Credentials     `json:"-"`
	Revision    string                `json:"-"`
	Grants      []snmpCredentialGrant `json:"-"`
}
type snmpCredentialGrant struct {
	WorkspaceID string   `json:"workspace_id"`
	Site        string   `json:"site"`
	Targets     []string `json:"targets"`
}
type snmpSecrets map[string]snmpSecret

func (s snmpSecret) String() string   { return "[redacted SNMP profile]" }
func (s snmpSecret) GoString() string { return s.String() }
func (s *snmpSecret) zero() {
	s.Community = ""
	if s.Credentials != nil {
		s.Credentials.Zeroize()
		s.Credentials = nil
	}
}

func snmpSecretsFromEnv() (snmpSecrets, error) {
	raw := os.Getenv("NOC_SNMP_CREDENTIALS")
	path := os.Getenv("NOC_SNMP_CREDENTIALS_FILE")
	if path != "" {
		if raw != "" {
			return nil, errSNMPProvision
		}
		data, err := readSNMPCredentialFile(path)
		if err != nil {
			return nil, errSNMPProvision
		}
		defer clear(data)
		raw = string(data)
	}
	return parseSNMPSecrets(raw)
}

func snmpString(raw json.RawMessage) (string, bool) {
	var value string
	if len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, &value) != nil {
		return "", false
	}
	return value, true
}
func validSNMPSecret(value string) bool {
	return len(value) >= 8 && len(value) <= 64 && !strings.ContainsAny(value, "\x00\r\n")
}
func snmpCredentialTarget(target string) (string, bool) {
	addr, err := netip.ParseAddrPort(target)
	if err != nil || addr.Port() == 0 || addr.Addr().Zone() != "" || addr.Addr().Is4In6() || addr.Addr().IsUnspecified() || addr.Addr().IsMulticast() || addr.Addr() == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return "", false
	}
	return addr.String(), true
}

func parseSNMPSecrets(raw string) (snmpSecrets, error) {
	if len(raw) > snmpCredentialBytes || !utf8.ValidString(raw) {
		return nil, errSNMPProvision
	}
	secrets := snmpSecrets{}
	if strings.TrimSpace(raw) == "" {
		return secrets, nil
	}
	var envelope map[string]map[string]json.RawMessage
	// Strict rejects recursive duplicate keys, extra documents and excessive depth.
	if evidence.Strict([]byte(raw), &envelope) != nil || len(envelope) == 0 || len(envelope) > snmpCredentialLimit {
		return nil, errSNMPProvision
	}
	for ref, entry := range envelope {
		if !snmpRefPattern.MatchString(ref) || entry == nil {
			return nil, errSNMPProvision
		}
		kind, ok := snmpString(entry["kind"])
		if !ok {
			return nil, errSNMPProvision
		}
		secret := snmpSecret{Kind: kind}
		allowed := map[string]bool{"kind": true, "revision": true, "grants": true}
		switch kind {
		case "v2c":
			allowed["community"] = true
			value, ok := snmpString(entry["community"])
			if !ok || !validSNMPSecret(value) {
				return nil, errSNMPProvision
			}
			secret.Community = value
		case "v3-authPriv":
			for _, key := range []string{"user_name", "auth_passphrase", "priv_passphrase"} {
				allowed[key] = true
			}
			user, uok := snmpString(entry["user_name"])
			auth, aok := snmpString(entry["auth_passphrase"])
			priv, pok := snmpString(entry["priv_passphrase"])
			if !uok || !aok || !pok || user == "" || len(user) > 64 || strings.ContainsAny(user, "\x00\r\n") || !validSNMPSecret(auth) || !validSNMPSecret(priv) {
				return nil, errSNMPProvision
			}
			secret.Credentials = &snmp.Credentials{UserName: user, AuthPassphrase: auth, PrivPassphrase: priv}
		default:
			return nil, errSNMPProvision
		}
		for key := range entry {
			if !allowed[key] {
				return nil, errSNMPProvision
			}
		}
		rev, hasRevision := entry["revision"]
		grants, hasGrants := entry["grants"]
		if hasRevision || hasGrants {
			revision, ok := snmpString(rev)
			if !hasRevision || !hasGrants || !ok || !snmpRefPattern.MatchString(revision) {
				return nil, errSNMPProvision
			}
			parsed, err := parseSNMPGrants(grants)
			if err != nil {
				return nil, err
			}
			secret.Revision, secret.Grants = revision, parsed
		}
		secrets[ref] = secret
	}
	return secrets, nil
}

func parseSNMPGrants(raw json.RawMessage) ([]snmpCredentialGrant, error) {
	var entries []map[string]json.RawMessage
	if json.Unmarshal(raw, &entries) != nil || len(entries) < 1 || len(entries) > 16 {
		return nil, errSNMPProvision
	}
	out := make([]snmpCredentialGrant, 0, len(entries))
	seen := map[string]bool{}
	for _, entry := range entries {
		if len(entry) != 3 {
			return nil, errSNMPProvision
		}
		ws, wok := snmpString(entry["workspace_id"])
		site, sok := snmpString(entry["site"])
		if !wok || !sok || !validID.MatchString(ws) || strings.ToLower(ws) != ws || site == "*" || strings.TrimSpace(site) != site || site == "" || len(site) > 128 || strings.ContainsAny(site, "\x00\r\n") {
			return nil, errSNMPProvision
		}
		key := ws + "\x00" + site
		if seen[key] {
			return nil, errSNMPProvision
		}
		seen[key] = true
		var targets []string
		if json.Unmarshal(entry["targets"], &targets) != nil || len(targets) < 1 || len(targets) > 64 {
			return nil, errSNMPProvision
		}
		targetSet := map[string]bool{}
		for _, target := range targets {
			canonical, ok := snmpCredentialTarget(target)
			if !ok || canonical != target || targetSet[canonical] {
				return nil, errSNMPProvision
			}
			targetSet[canonical] = true
		}
		out = append(out, snmpCredentialGrant{WorkspaceID: ws, Site: site, Targets: targets})
	}
	return out, nil
}

func (s snmpSecret) permits(ws, site, revision string, targets []string) bool {
	if s.Revision == "" || s.Revision != revision || len(targets) == 0 {
		return false
	}
	for _, grant := range s.Grants {
		if grant.WorkspaceID != ws || grant.Site != site {
			continue
		}
		allowed := map[string]bool{}
		for _, target := range grant.Targets {
			allowed[target] = true
		}
		for _, target := range targets {
			canonical, ok := snmpCredentialTarget(target)
			if !ok || !allowed[canonical] {
				return false
			}
		}
		return true
	}
	return false
}

// credentialAuthority is checked independently of plan/user/source/lease fences.
func (s *networkEngine) snmpCredentialAuthority(t *Tx, plan Object, config snmpPlanConfig) error {
	secret, ok := s.snmpSecrets[config.CredentialRef]
	if !ok || secret.Kind != Str(plan, "credential_kind") || !secret.permits(t.WS, Str(plan, "site"), config.CredentialRevision, config.Targets) {
		return ErrConflict
	}
	return nil
}
func (s *networkEngine) snmpCurrentRunAuthority(ctx context.Context, t *Tx, p Principal, plan, run Object) error {
	if err := t.snmpRunAuthority(ctx, p, plan, run); err != nil {
		return err
	}
	config, err := snmpConfig(plan)
	if err != nil {
		return err
	}
	return s.snmpCredentialAuthority(t, plan, config)
}

// workingCopy must only follow a committed credential-access audit and current
// grant check. Provisioned material is never mutated when the copy is cleared.
func (s snmpSecrets) workingCopy(ref string) (snmpSecret, bool) {
	secret, ok := s[ref]
	if !ok {
		return snmpSecret{}, false
	}
	out := snmpSecret{Kind: secret.Kind}
	if secret.Kind == "v2c" {
		out.Community = strings.Clone(secret.Community)
	} else if secret.Credentials != nil {
		out.Credentials = &snmp.Credentials{UserName: strings.Clone(secret.Credentials.UserName), AuthPassphrase: strings.Clone(secret.Credentials.AuthPassphrase), PrivPassphrase: strings.Clone(secret.Credentials.PrivPassphrase)}
	}
	return out, true
}
