// Package networkintel validates metadata from local allowlist adapters. It does
// not decode packets, infer asset identity, execute rules or alter availability.
package networkintel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"noc.local/platform/internal/evidence"
)

const RecordLimit = 5000
const SourceLimit = 20

type Profile struct {
	SamplingStatus   string   `json:"sampling_status"`
	SensorID         string   `json:"sensor_id"`
	RunID            string   `json:"run_id"`
	EngineVersion    string   `json:"engine_version"`
	PolicySHA256     string   `json:"policy_sha256"`
	Mode             string   `json:"mode"`
	Assets           []string `json:"observed_asset_ids"`
	Paths            []string `json:"declared_paths"`
	From             string   `json:"capture_from"`
	To               string   `json:"capture_to"`
	FreshnessSeconds int      `json:"freshness_seconds"`
}

var identity = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,120}$`)
var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)
var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func Hash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func ValidateProfile(raw []byte) (Profile, error) {
	var p Profile
	if evidence.Strict(raw, &p) != nil || !identity.MatchString(p.SensorID) || !identity.MatchString(p.RunID) || !identity.MatchString(p.EngineVersion) || !digest.MatchString(p.PolicySHA256) || (p.Mode != "offline" && p.Mode != "passive") || p.FreshnessSeconds < 60 || p.FreshnessSeconds > 86400 || len(p.Assets) < 1 || len(p.Assets) > 16 || len(p.Paths) < 1 || len(p.Paths) > 16 {
		return p, fmt.Errorf("invalid network profile")
	}
	f, e1 := time.Parse(time.RFC3339Nano, p.From)
	t, e2 := time.Parse(time.RFC3339Nano, p.To)
	if e1 != nil || e2 != nil || !t.After(f) || t.Sub(f) > 24*time.Hour {
		return p, fmt.Errorf("invalid capture interval: maximum 24 hours")
	}
	seen := map[string]bool{}
	for _, id := range p.Assets {
		if !uuid.MatchString(id) || seen[id] {
			return p, fmt.Errorf("invalid observed asset IDs")
		}
		seen[id] = true
	}
	seen = map[string]bool{}
	for _, path := range p.Paths {
		if strings.TrimSpace(path) == "" || len(path) > 160 || strings.ContainsAny(path, "\r\n\x00") || seen[path] {
			return p, fmt.Errorf("invalid declared path")
		}
		seen[path] = true
	}
	if p.SamplingStatus != "" && p.SamplingStatus != "unknown" && p.SamplingStatus != "unsampled" {
		return p, fmt.Errorf("invalid sampling declaration")
	}
	return p, nil
}

// Counters and protocol identifiers are strings, preserving uint64 precision
// through JSON, PostgreSQL and browsers. Only allowlisted metadata is admitted.
type Record struct {
	NativeSHA256  string            `json:"native_sha256"`
	SchemaVersion int               `json:"schema_version"`
	ProfileHash   string            `json:"profile_hash"`
	Kind          string            `json:"kind"`
	ObservedAt    string            `json:"observed_at"`
	UID           string            `json:"uid,omitempty"`
	Src           string            `json:"src,omitempty"`
	Dst           string            `json:"dst,omitempty"`
	SrcPort       string            `json:"src_port,omitempty"`
	DstPort       string            `json:"dst_port,omitempty"`
	Protocol      string            `json:"protocol,omitempty"`
	Fields        map[string]string `json:"fields"`
}

func Uint(s string, max uint64) bool {
	n, e := strconv.ParseUint(s, 10, 64)
	return e == nil && n <= max && strconv.FormatUint(n, 10) == s
}
func Parse(raw []byte, p Profile, engine string, now time.Time) (Record, error) {
	var r Record
	if len(raw) > 65536 || evidence.Strict(raw, &r) != nil || r.SchemaVersion != 1 || r.ProfileHash != Hash(p) || r.Fields == nil {
		return r, fmt.Errorf("invalid network metadata identity or schema")
	}
	if !digest.MatchString(r.NativeSHA256) {
		return r, fmt.Errorf("invalid native metadata fingerprint")
	}
	at, err := time.Parse(time.RFC3339Nano, r.ObservedAt)
	f, _ := time.Parse(time.RFC3339Nano, p.From)
	to, _ := time.Parse(time.RFC3339Nano, p.To)
	if err != nil || at.Before(f) || at.After(to) || at.After(now.Add(2*time.Minute)) {
		return r, fmt.Errorf("invalid network record clock")
	}
	allowed := map[string]bool{}
	keys := ""
	switch r.Kind {
	case "conn":
		if engine != "zeek" {
			return r, fmt.Errorf("invalid engine kind")
		}
		keys = "orig_bytes resp_bytes orig_packets resp_packets duration_ms conn_state"
	case "dns":
		if engine != "zeek" {
			return r, fmt.Errorf("invalid engine kind")
		}
		keys = "query qtype rcode answers"
	case "tls":
		if engine != "zeek" {
			return r, fmt.Errorf("invalid engine kind")
		}
		keys = "server_name version cipher established"
	case "alert":
		if engine != "suricata" {
			return r, fmt.Errorf("invalid engine kind")
		}
		keys = "signature signature_id rev severity category action"
	case "stats":
		keys = "capture_packets capture_drops decoder_packets" // Missing drop counters stay unknown.
	default:
		return r, fmt.Errorf("invalid network record kind")
	}
	for _, k := range strings.Fields(keys) {
		allowed[k] = true
	}
	for k, v := range r.Fields {
		if !allowed[k] || len(v) > 1024 || strings.ContainsAny(v, "\r\n\x00") {
			return r, fmt.Errorf("invalid network field: %s", k)
		}
		if strings.Contains(k, "bytes") || strings.Contains(k, "packets") || strings.Contains(k, "drops") || k == "duration_ms" {
			if !Uint(v, ^uint64(0)) {
				return r, fmt.Errorf("invalid exact counter")
			}
		}
		if k == "signature_id" || k == "rev" {
			if !Uint(v, 4294967295) {
				return r, fmt.Errorf("invalid signature identity")
			}
		}
	}
	if r.Kind == "stats" {
		if r.Src != "" || r.Dst != "" || r.SrcPort != "" || r.DstPort != "" || r.Protocol != "" || r.UID != "" {
			return r, fmt.Errorf("invalid stats tuple")
		}
	} else {
		if net.ParseIP(r.Src) == nil || net.ParseIP(r.Dst) == nil || !Uint(r.SrcPort, 65535) || !Uint(r.DstPort, 65535) || (r.Protocol != "tcp" && r.Protocol != "udp" && r.Protocol != "icmp" && r.Protocol != "ipv6-icmp") || !identity.MatchString(r.UID) {
			return r, fmt.Errorf("invalid network tuple/UID")
		}
		r.Src = net.ParseIP(r.Src).String()
		r.Dst = net.ParseIP(r.Dst).String()
	}
	for _, k := range strings.Fields(map[string]string{"conn": "orig_bytes resp_bytes orig_packets resp_packets duration_ms conn_state", "dns": "query qtype rcode", "tls": "version", "alert": "signature signature_id rev severity action"}[r.Kind]) {
		if r.Fields[k] == "" {
			return r, fmt.Errorf("required network field: %s", k)
		}
	}
	if r.Kind == "alert" && (!Uint(r.Fields["severity"], 3) || r.Fields["severity"] == "0" || (r.Fields["action"] != "allowed" && r.Fields["action"] != "blocked")) {
		return r, fmt.Errorf("invalid finding severity/action")
	}
	if r.Kind == "tls" && r.Fields["established"] != "" && r.Fields["established"] != "true" && r.Fields["established"] != "false" {
		return r, fmt.Errorf("invalid TLS established flag")
	}
	return r, nil
}

// Join proves only a shared metadata namespace/tuple within a bounded conn
// interval, never session stitching, causality or business impact.
func Joins(a, b Record, p Profile) bool {
	if a.Kind != "conn" || (b.Kind != "dns" && b.Kind != "tls") || a.ProfileHash != b.ProfileHash || a.ProfileHash != Hash(p) || a.UID != b.UID || a.Src != b.Src || a.Dst != b.Dst || a.SrcPort != b.SrcPort || a.DstPort != b.DstPort || a.Protocol != b.Protocol {
		return false
	}
	at, e1 := time.Parse(time.RFC3339Nano, a.ObservedAt)
	bt, e2 := time.Parse(time.RFC3339Nano, b.ObservedAt)
	d, e3 := strconv.ParseUint(a.Fields["duration_ms"], 10, 64)
	return e1 == nil && e2 == nil && e3 == nil && d <= uint64(24*time.Hour/time.Millisecond) && !bt.Before(at.Add(-time.Second)) && !bt.After(at.Add(time.Duration(d)*time.Millisecond+time.Second))
}

type Baseline struct {
	State    string `json:"state"`
	Count    int    `json:"history_records"`
	Median   string `json:"median_bytes,omitempty"`
	P95      string `json:"p95_bytes,omitempty"`
	Latest   string `json:"latest_bytes,omitempty"`
	AboveP95 bool   `json:"above_p95"`
	Note     string `json:"measurement_note"`
}

func Compare(history []string, latest, sampling string) Baseline {
	b := Baseline{State: "insufficient_history", Count: len(history), Latest: latest, Note: "Previous comparable observed record sizes; nearest-rank median/P95, minimum 20 records. Missing intervals and loss remain unknown. No throughput, utilization, forecast or automatic alert."}
	if sampling != "unsampled" {
		b.State = "sampling_unknown"
		return b
	}
	if len(history) < 20 || !Uint(latest, ^uint64(0)) {
		return b
	}
	ns := []*big.Int{}
	for _, s := range history {
		if !Uint(s, ^uint64(0)) {
			b.State = "invalid_history"
			return b
		}
		n, _ := new(big.Int).SetString(s, 10)
		ns = append(ns, n)
	}
	sort.Slice(ns, func(i, j int) bool { return ns[i].Cmp(ns[j]) < 0 })
	b.State = "observed_comparison"
	b.Median = ns[(len(ns)-1)/2].String()
	b.P95 = ns[(95*len(ns)+99)/100-1].String()
	n, _ := new(big.Int).SetString(latest, 10)
	b.AboveP95 = n.Cmp(ns[(95*len(ns)+99)/100-1]) > 0
	return b
}
