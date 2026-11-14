package sentinel

import (
	"crypto/x509"
	"errors"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type ProbeConfig struct {
	Enabled          bool          `yaml:"enabled" json:"enabled"`
	Interval         Duration      `yaml:"interval" json:"interval"`
	Timeout          Duration      `yaml:"timeout" json:"timeout"`
	TargetTimeout    Duration      `yaml:"target_timeout" json:"target_timeout"`
	AllowedHosts     []string      `yaml:"allowed_hosts" json:"allowed_hosts"`
	AllowedAddresses []string      `yaml:"allowed_addresses" json:"allowed_addresses"`
	AllowedResolvers []string      `yaml:"allowed_resolvers" json:"allowed_resolvers"`
	Targets          []ProbeTarget `yaml:"targets" json:"targets"`
	MaxTargets       int           `yaml:"max_targets" json:"max_targets"`
	MaxResponseBytes int           `yaml:"max_response_bytes" json:"max_response_bytes"`
	MaxMeasurements  int           `yaml:"max_measurements" json:"max_measurements"`
}
type ProbeTarget struct {
	ID                     string   `yaml:"id" json:"id"`
	Kind                   string   `yaml:"kind" json:"kind"`
	Host                   string   `yaml:"host" json:"host"`
	Port                   uint16   `yaml:"port,omitempty" json:"port"`
	Resolver               string   `yaml:"resolver" json:"resolver"`
	RecordType             string   `yaml:"record_type" json:"record_type"`
	ExpectedIPs            []string `yaml:"expected_ips" json:"expected_ips"`
	AllowedIPs             []string `yaml:"allowed_ips" json:"allowed_ips"`
	Path                   string   `yaml:"path" json:"path"`
	ExpectedHTTPStatus     int      `yaml:"expected_http_status,omitempty" json:"expected_http_status"`
	TLSTrust               string   `yaml:"tls_trust" json:"tls_trust"`
	CAPEM                  string   `yaml:"ca_pem" json:"ca_pem"`
	CertificateWarningDays int      `yaml:"certificate_warning_days,omitempty" json:"certificate_warning_days"`
}

func DefaultProbeConfig() ProbeConfig {
	return ProbeConfig{Interval: Duration(10 * time.Second), Timeout: Duration(5 * time.Second), TargetTimeout: Duration(time.Second), AllowedHosts: []string{}, AllowedAddresses: []string{}, AllowedResolvers: []string{}, Targets: []ProbeTarget{}, MaxTargets: 4, MaxResponseBytes: 64 << 10, MaxMeasurements: 4096}
}
func (c *ProbeConfig) normalize() {
	for i := range c.Targets {
		t := &c.Targets[i]
		if t.RecordType == "" && (t.Kind == "dns" || !literalProbeIP(t.Host)) {
			t.RecordType = "A"
		}
		if t.Kind == "https" {
			if t.Path == "" {
				t.Path = "/"
			}
			if t.ExpectedHTTPStatus == 0 {
				t.ExpectedHTTPStatus = 200
			}
		}
		if t.Kind == "https" || t.Kind == "tls" {
			if t.Port == 0 {
				t.Port = 443
			}
			if t.TLSTrust == "" {
				t.TLSTrust = "system"
			}
			if t.CertificateWarningDays == 0 {
				t.CertificateWarningDays = 30
			}
		}
		if t.ExpectedIPs == nil {
			t.ExpectedIPs = []string{}
		}
		if t.AllowedIPs == nil {
			t.AllowedIPs = []string{}
			if t.Kind != "dns" && literalProbeIP(t.Host) {
				t.AllowedIPs = []string{t.Host}
			}
		}
	}
}
func literalProbeIP(host string) bool {
	a, err := netip.ParseAddr(host)
	return err == nil && safeProbeIP(a) && a.String() == host
}
func safeProbeIP(a netip.Addr) bool {
	return a.IsValid() && (a.IsGlobalUnicast() || a.IsLoopback()) && a.Zone() == "" && !a.Is4In6() && !a.IsUnspecified() && !a.IsMulticast() && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast()
}
func probeDNSName(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	if len(host) < 1 || len(host) > 253 || host != strings.ToLower(host) {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}
func approvedAddress(value string) bool {
	a, err := netip.ParseAddrPort(value)
	return err == nil && safeProbeIP(a.Addr()) && a.Port() > 0 && a.String() == value
}
func containsExact(values []string, wanted string) bool {
	for _, v := range values {
		if v == wanted {
			return true
		}
	}
	return false
}
func (c ProbeConfig) Validate() error {
	if !validSchedule(c.Interval, c.Timeout) || time.Duration(c.TargetTimeout) < 100*time.Millisecond || c.TargetTimeout > c.Timeout || c.MaxTargets < 1 || c.MaxTargets > 16 || len(c.Targets) > c.MaxTargets || c.Enabled && len(c.Targets) == 0 || int64(c.TargetTimeout)*int64(len(c.Targets)) > int64(c.Timeout)-int64(100*time.Millisecond) || c.MaxResponseBytes < 4096 || c.MaxResponseBytes > 256<<10 || c.MaxMeasurements < 8 || c.MaxMeasurements > 4096 || len(c.AllowedHosts) > 64 || len(c.AllowedAddresses) > 128 || len(c.AllowedResolvers) > 16 {
		return errors.New("sentinel_probe_configuration_invalid")
	}
	for _, values := range [][]string{c.AllowedHosts, c.AllowedAddresses, c.AllowedResolvers} {
		seen := map[string]bool{}
		for _, v := range values {
			if seen[v] {
				return errors.New("sentinel_probe_allowlist_duplicate")
			}
			seen[v] = true
		}
	}
	for _, host := range c.AllowedHosts {
		if !literalProbeIP(host) && !probeDNSName(host) {
			return errors.New("sentinel_probe_host_invalid")
		}
	}
	for _, v := range append(append([]string{}, c.AllowedAddresses...), c.AllowedResolvers...) {
		if !approvedAddress(v) {
			return errors.New("sentinel_probe_address_invalid")
		}
	}
	ids := map[string]bool{}
	for _, t := range c.Targets {
		if len(t.ID) > 48 || !identifierPattern.MatchString(t.ID) || ids[t.ID] || !containsExact(c.AllowedHosts, t.Host) || !literalProbeIP(t.Host) && !probeDNSName(t.Host) {
			return errors.New("sentinel_probe_target_invalid")
		}
		ids[t.ID] = true
		if !literalProbeIP(t.Host) || t.Kind == "dns" {
			if !probeDNSName(t.Host) || !containsExact(c.AllowedResolvers, t.Resolver) || (t.RecordType != "A" && t.RecordType != "AAAA") {
				return errors.New("sentinel_probe_resolver_required")
			}
		} else if t.Resolver != "" || t.RecordType != "" {
			return errors.New("sentinel_probe_literal_resolution_forbidden")
		}
		for _, ips := range [][]string{t.ExpectedIPs, t.AllowedIPs} {
			seen := map[string]bool{}
			for _, ip := range ips {
				if !literalProbeIP(ip) || seen[ip] {
					return errors.New("sentinel_probe_expected_ip_invalid")
				}
				seen[ip] = true
			}
		}
		switch t.Kind {
		case "dns":
			if t.Port != 0 || len(t.ExpectedIPs) < 1 || len(t.ExpectedIPs) > 16 || len(t.AllowedIPs) > 0 {
				return errors.New("sentinel_dns_probe_scope_invalid")
			}
		case "tcp", "tls", "https":
			if t.Port == 0 || len(t.ExpectedIPs) > 0 || len(t.AllowedIPs) < 1 || len(t.AllowedIPs) > 16 {
				return errors.New("sentinel_probe_port_invalid")
			}
			for _, ip := range t.AllowedIPs {
				a, _ := netip.ParseAddr(ip)
				if !containsExact(c.AllowedAddresses, netip.AddrPortFrom(a, t.Port).String()) {
					return errors.New("sentinel_probe_destination_not_allowed")
				}
			}
			if literalProbeIP(t.Host) {
				a, _ := netip.ParseAddr(t.Host)
				if !containsExact(c.AllowedAddresses, netip.AddrPortFrom(a, t.Port).String()) {
					return errors.New("sentinel_probe_destination_not_allowed")
				}
			}
			if literalProbeIP(t.Host) && !containsExact(t.AllowedIPs, t.Host) {
				return errors.New("sentinel_probe_literal_binding_invalid")
			}
		default:
			return errors.New("sentinel_probe_kind_invalid")
		}
		if t.Kind == "https" {
			if len(t.Path) > 256 || !strings.HasPrefix(t.Path, "/") || strings.ContainsAny(t.Path, "?#\\\x00\r\n") || t.ExpectedHTTPStatus < 100 || t.ExpectedHTTPStatus > 599 {
				return errors.New("sentinel_https_probe_path_invalid")
			}
			u, err := url.Parse(t.Path)
			if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.Fragment != "" {
				return errors.New("sentinel_https_probe_path_invalid")
			}
		} else if t.Path != "" || t.ExpectedHTTPStatus != 0 {
			return errors.New("sentinel_probe_http_fields_forbidden")
		}
		if t.Kind == "tls" || t.Kind == "https" {
			if t.CertificateWarningDays < 1 || t.CertificateWarningDays > 365 {
				return errors.New("sentinel_probe_certificate_window_invalid")
			}
			if t.TLSTrust == "system" {
				if t.CAPEM != "" {
					return errors.New("sentinel_probe_ca_conflict")
				}
			} else if t.TLSTrust == "pinned" {
				certs, err := parseCertificates(t.CAPEM)
				if err != nil || len(t.CAPEM) > 16<<10 {
					return errors.New("sentinel_probe_ca_invalid")
				}
				for _, cert := range certs {
					if !cert.IsCA || !cert.BasicConstraintsValid || cert.KeyUsage&x509.KeyUsageCertSign == 0 {
						return errors.New("sentinel_probe_ca_invalid")
					}
				}
			} else {
				return errors.New("sentinel_probe_tls_trust_invalid")
			}
		} else if t.TLSTrust != "" || t.CAPEM != "" || t.CertificateWarningDays != 0 {
			return errors.New("sentinel_probe_tls_fields_forbidden")
		}
	}
	return nil
}
func validateProbeYAML(n *yaml.Node, target bool) error {
	if n.Kind != yaml.MappingNode {
		return errors.New("sentinel_probe_mapping_required")
	}
	for i := 0; i < len(n.Content); i += 2 {
		key, v := n.Content[i].Value, n.Content[i+1]
		kind := ""
		if target {
			switch key {
			case "id", "kind", "host", "resolver", "record_type", "path", "tls_trust", "ca_pem":
				kind = "string"
			case "port", "expected_http_status", "certificate_warning_days":
				kind = "integer"
			case "expected_ips", "allowed_ips":
				kind = "strings"
			}
		} else {
			switch key {
			case "enabled":
				kind = "bool"
			case "interval", "timeout", "target_timeout":
				kind = "string"
			case "max_targets", "max_response_bytes", "max_measurements":
				kind = "integer"
			case "allowed_hosts", "allowed_addresses", "allowed_resolvers":
				kind = "strings"
			case "targets":
				kind = "targets"
			}
		}
		switch kind {
		case "string":
			if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
				return errors.New("sentinel_probe_string_required")
			}
		case "integer":
			if v.Kind != yaml.ScalarNode || v.Tag != "!!int" || !allDigits(v.Value) || len(v.Value) > 1 && v.Value[0] == '0' {
				return errors.New("sentinel_probe_integer_required")
			}
			if target && v.Value == "0" {
				return errors.New("sentinel_probe_positive_integer_required")
			}
		case "bool":
			if v.Kind != yaml.ScalarNode || v.Tag != "!!bool" || v.Value != "true" && v.Value != "false" {
				return errors.New("sentinel_probe_boolean_required")
			}
		case "strings", "targets":
			if v.Kind != yaml.SequenceNode {
				return errors.New("sentinel_probe_sequence_required")
			}
			for _, item := range v.Content {
				if kind == "targets" {
					if err := validateProbeYAML(item, true); err != nil {
						return err
					}
				} else if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
					return errors.New("sentinel_probe_string_required")
				}
			}
		default:
			return errors.New("sentinel_probe_field_unknown")
		}
	}
	return nil
}
