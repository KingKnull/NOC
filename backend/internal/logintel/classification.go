package logintel

import (
	"encoding/csv"
	"io"
	"net"
	"regexp"
	"strings"
)

var sshFailure = regexp.MustCompile(`(?i)failed (?:password|publickey|keyboard-interactive)(?: for)? (?:invalid user )?([^ ]+) from ([0-9a-f:.]+)`)
var sshAccepted = regexp.MustCompile(`(?i)accepted (?:password|publickey|keyboard-interactive) for ([^ ]+) from ([0-9a-f:.]+)`)
var invalidSSHUser = regexp.MustCompile(`(?i)invalid user ([^ ]+) from ([0-9a-f:.]+)`)
var logKeyValue = regexp.MustCompile(`(?:^|\s)([A-Za-z_][A-Za-z0-9_.-]{0,63})=("(?:[^"\\]|\\.)*"|'[^']*'|[^\s]+)`)
var sudoUser = regexp.MustCompile(`^\s*([^ :]+)\s*:`)
var userCreation = regexp.MustCompile(`(?i)new user: name=([^, ]+)`)
var httpAccessStatus = regexp.MustCompile(`"(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|CONNECT|TRACE) [^"]* HTTP/[0-9.]+" ([1-5][0-9]{2}) `)
var serviceUnitName = regexp.MustCompile(`^([A-Za-z0-9@_.:-]+\.service):`)

func classifyLog(e *Event) {
	text := e.Message
	lower := strings.ToLower(text)
	app := strings.ToLower(e.Application)
	if app == "" {
		app = strings.ToLower(e.Service)
	}
	// Keep configured structured classifications; extraction remains useful.
	assign := func(category, action, outcome string) {
		if e.EventCategory == "" {
			e.EventCategory = category
		}
		if e.EventAction == "" {
			e.EventAction = action
		}
		if e.EventOutcome == "" {
			e.EventOutcome = outcome
		}
	}
	setIdentity := func(parts []string) {
		if len(parts) >= 3 {
			e.UserName = parts[1]
			if net.ParseIP(parts[2]) != nil {
				e.SourceIP = parts[2]
			}
		}
	}
	if parts := sshFailure.FindStringSubmatch(text); parts != nil {
		setIdentity(parts)
		assign("authentication", "ssh_login", "failure")
		e.ParserName += "+linux-ssh"
	} else if parts := sshAccepted.FindStringSubmatch(text); parts != nil {
		setIdentity(parts)
		assign("authentication", "ssh_login", "success")
		e.ParserName += "+linux-ssh"
	} else if parts := invalidSSHUser.FindStringSubmatch(text); parts != nil {
		setIdentity(parts)
		assign("authentication", "ssh_login", "failure")
		e.ParserName += "+linux-ssh"
	}
	if app == "sudo" || strings.Contains(lower, "sudo:") {
		parseLogKeyValues(e)
		if parts := sudoUser.FindStringSubmatch(text); parts != nil && e.UserName == "" {
			e.UserName = parts[1]
		}
		if e.UserName == "" {
			fields, _ := e.StructuredFields["parsed_fields"].(map[string]any)
			e.UserName = logField(fields, "user", "acct")
		}
		switch {
		case strings.Contains(lower, "not in the sudoers"), strings.Contains(lower, "not in sudoers"), strings.Contains(lower, "not allowed to execute"), strings.Contains(lower, "command not allowed"):
			assign("authentication", "sudo_unauthorized", "failure")
		case strings.Contains(lower, "authentication failure"), strings.Contains(lower, "incorrect password"), strings.Contains(lower, "conversation failed"):
			assign("authentication", "sudo", "failure")
		case strings.Contains(text, "COMMAND="):
			assign("authentication", "sudo", "success")
		}
	}
	if parts := userCreation.FindStringSubmatch(text); parts != nil {
		e.UserName = parts[1]
		assign("iam", "user_create", "success")
	}
	if app == "usermod" && (strings.Contains(lower, "group") || strings.Contains(lower, "shell")) {
		assign("iam", "privilege_change", "success")
	}
	if strings.Contains(lower, "type=") && (strings.Contains(lower, "audit(") || strings.Contains(lower, "msg=audit")) {
		classifyAudit(e, assign)
	}
	if app == "filterlog" {
		classifyPFSense(e, assign)
	}
	if app == "fortigate" || strings.Contains(lower, "devname=") && strings.Contains(lower, "logid=") {
		classifyFortinet(e, assign)
	}
	if strings.Contains(lower, "%sys-5-config_i") || strings.Contains(lower, "configuration changed") || strings.Contains(lower, "ui_commit") || strings.Contains(lower, "system,info") && strings.Contains(lower, "changed by") {
		assign("configuration", "firewall_config_change", "success")
	}
	if strings.Contains(lower, "[ufw block]") || strings.Contains(lower, "iptables") && strings.Contains(lower, "drop") || strings.Contains(lower, "action=deny") {
		parseLogKeyValues(e)
		setNetworkIPs(e)
		assign("network", "firewall_deny", "failure")
	}
	if strings.Contains(lower, "vpn") || strings.Contains(app, "openvpn") || strings.Contains(app, "charon") || strings.Contains(app, "ipsec") {
		if strings.Contains(lower, "auth_failed") || strings.Contains(lower, "authentication failed") || strings.Contains(lower, "authentication failure") {
			assign("authentication", "vpn_login", "failure")
		}
	}
	if strings.Contains(lower, "module") && (strings.Contains(lower, "loading") || strings.Contains(lower, "loaded")) && (app == "kernel" || strings.Contains(app, "modprobe")) {
		assign("system", "kernel_module_load", "success")
	}
	if strings.Contains(lower, "stopped") && (strings.Contains(lower, "auditd") || strings.Contains(lower, "audit daemon")) {
		assign("system", "audit_service_stop", "success")
	}
	if strings.Contains(lower, "stopped") && (strings.Contains(lower, "rsyslog") || strings.Contains(lower, "syslog-ng") || strings.Contains(lower, "systemd-journald")) {
		assign("system", "logging_service_stop", "success")
	}
	if strings.Contains(lower, "cron") && (strings.Contains(lower, "replace") || strings.Contains(lower, "modified") || strings.Contains(lower, "delete")) {
		assign("configuration", "cron_change", "success")
	}
	if strings.Contains(lower, "main process exited") || strings.Contains(lower, "failed with result") || strings.Contains(lower, "segfault") || strings.Contains(lower, "core dumped") {
		if e.Service == "" {
			if match := serviceUnitName.FindStringSubmatch(text); match != nil {
				e.Service = match[1]
			}
		}
		assign("system", "service_crash", "failure")
	}
	if strings.Contains(lower, "no space left on device") || strings.Contains(lower, "disk full") {
		assign("system", "disk_exhaustion", "failure")
	}
	if strings.Contains(lower, "ext4-fs error") || strings.Contains(lower, "xfs") && strings.Contains(lower, "corruption") || strings.Contains(lower, "i/o error") || strings.Contains(lower, "read-only file system") {
		assign("system", "filesystem_error", "failure")
	}
	if strings.Contains(lower, "out of memory") || strings.Contains(lower, "oom-kill") || strings.Contains(lower, "oom killer") || strings.Contains(lower, "memory pressure") {
		assign("system", "memory_pressure", "failure")
	}
	if app == "kernel" && (strings.Contains(lower, "kernel panic") || strings.Contains(lower, "oops:") || strings.Contains(lower, "bug:")) {
		assign("system", "kernel_error", "failure")
	}
	if strings.Contains(lower, "link is down") || strings.Contains(lower, "link down") || strings.Contains(lower, "network interface") && strings.Contains(lower, "failed") {
		assign("network", "interface_failure", "failure")
	}
	if strings.Contains(lower, "temporary failure in name resolution") || strings.Contains(lower, "nxdomain") || strings.Contains(lower, "servfail") || strings.Contains(lower, "dns") && (strings.Contains(lower, "failed") || strings.Contains(lower, "timeout")) {
		assign("network", "dns_failure", "failure")
	}
	if strings.Contains(lower, "connection refused") && (strings.Contains(lower, "database") || strings.Contains(lower, "postgres") || strings.Contains(lower, "mysql")) || strings.Contains(lower, "too many connections") || strings.Contains(lower, "database connection failed") {
		assign("database", "connection_failure", "failure")
	}
	status := logField(e.StructuredFields, "http.response.status_code", "http_status", "status", "status_code")
	if status == "" {
		if match := httpAccessStatus.FindStringSubmatch(text); match != nil {
			status = match[1]
		}
	}
	if len(status) == 3 {
		e.StructuredFields["http_status"] = status
	}
	if len(status) == 3 && status[0] == '5' {
		assign("web", "http_error", "failure")
	}
	if strings.Contains(lower, "listening on") || strings.Contains(lower, "new listening socket") {
		assign("network", "service_listen", "success")
	}
	if e.EventCategory == "" {
		e.EventCategory = "unknown"
	}
	if e.EventOutcome == "" {
		e.EventOutcome = "unknown"
	}
}

func parseLogKeyValues(e *Event) {
	values := map[string]any{}
	for _, match := range logKeyValue.FindAllStringSubmatch(e.Message, 128) {
		value := match[2]
		if len(value) > 1 && (value[0] == '"' || value[0] == '\'') {
			value = value[1 : len(value)-1]
		}
		values[match[1]] = value
	}
	if len(values) > 0 {
		e.StructuredFields["parsed_fields"] = values
	}
}

func setNetworkIPs(e *Event) {
	fields, _ := e.StructuredFields["parsed_fields"].(map[string]any)
	if ip := logField(fields, "SRC", "src", "srcip", "source"); net.ParseIP(ip) != nil {
		e.SourceIP = ip
	}
	if ip := logField(fields, "DST", "dst", "dstip", "destination"); net.ParseIP(ip) != nil {
		e.DestinationIP = ip
	}
}

func classifyAudit(e *Event, assign func(string, string, string)) {
	parseLogKeyValues(e)
	f, _ := e.StructuredFields["parsed_fields"].(map[string]any)
	e.EventCode = logField(f, "type")
	if user := logField(f, "acct", "auid", "uid"); user != "" {
		e.UserName = user
	}
	if ip := logField(f, "addr"); net.ParseIP(ip) != nil {
		e.SourceIP = ip
	}
	if pid := logField(f, "pid"); pid != "" {
		e.ProcessID = pid
	}
	if executable := logField(f, "exe", "comm"); executable != "" {
		e.ProcessName = executable
	}
	outcome := "unknown"
	if result := logField(f, "res", "success"); result == "success" || result == "yes" {
		outcome = "success"
	} else if result == "failed" || result == "no" {
		outcome = "failure"
	}
	key := strings.ToLower(logField(f, "key"))
	name := strings.ToLower(logField(f, "name"))
	if path := logField(f, "name"); path != "" {
		e.StructuredFields["path"] = path
	}
	// A watched path or audit rule key does not prove a modification. Native
	// audit PATH records need a same-serial successful mutation syscall before
	// mutation-specific rules may run. A source can also report explicit op.
	operation := strings.ToLower(logField(f, "op", "operation"))
	mutated := outcome == "success" && (operation == "write" || operation == "truncate" || operation == "rename" || operation == "unlink" || operation == "chmod" || operation == "chown" || operation == "create" || operation == "delete")
	if name != "" && !mutated {
		assign("file", "path_observation", outcome)
	}
	switch e.EventCode {
	case "USER_AUTH", "USER_LOGIN":
		assign("authentication", "login", outcome)
	case "ADD_USER":
		assign("iam", "user_create", outcome)
	case "USER_CHAUTHTOK", "USER_MGMT", "ADD_GROUP", "DEL_GROUP":
		assign("iam", "privilege_change", outcome)
	case "CONFIG_CHANGE":
		assign("configuration", "audit_config_change", outcome)
	case "DAEMON_END":
		assign("system", "audit_service_stop", outcome)
	}
	switch {
	case mutated && (strings.Contains(name, "authorized_keys") || strings.Contains(key, "authorized_keys")):
		assign("file", "authorized_keys_change", outcome)
	case mutated && (strings.Contains(key, "cron") || strings.Contains(name, "/cron")):
		assign("configuration", "cron_change", outcome)
	case mutated && (strings.Contains(key, "systemd") || strings.Contains(name, "/systemd/")):
		assign("configuration", "systemd_change", outcome)
	case outcome == "success" && (operation == "init_module" || operation == "finit_module" || logField(f, "arch") == "c000003e" && (logField(f, "syscall") == "175" || logField(f, "syscall") == "313") || logField(f, "arch") == "c00000b7" && (logField(f, "syscall") == "105" || logField(f, "syscall") == "273")):
		assign("system", "kernel_module_load", outcome)
	case mutated && (strings.Contains(key, "permission") || strings.Contains(key, "chmod")):
		assign("file", "permission_change", outcome)
	case mutated && (strings.Contains(key, "critical_file") || strings.Contains(key, "identity") || strings.Contains(key, "passwd") || strings.Contains(key, "shadow")):
		assign("file", "critical_file_change", outcome)
	}
	e.ParserName += "+linux-audit"
}

// pf/OPNsense filterlog CSV fields differ after the IP version. Only documented
// common fields are inferred; all original CSV columns remain available.
func classifyPFSense(e *Event, assign func(string, string, string)) {
	r := csv.NewReader(strings.NewReader(e.Message))
	r.FieldsPerRecord = -1
	fields, err := r.Read()
	if err != nil {
		return
	}
	if _, err = r.Read(); err != io.EOF {
		return
	}
	e.StructuredFields["filterlog_fields"] = fields
	if len(fields) < 10 {
		return
	}
	if fields[6] == "block" {
		assign("network", "firewall_deny", "failure")
	} else if fields[6] == "pass" {
		assign("network", "firewall_allow", "success")
	}
	var src, dst int
	if fields[8] == "4" {
		src, dst = 18, 19
	} else if fields[8] == "6" {
		src, dst = 15, 16
	} else {
		return
	}
	if len(fields) > dst {
		if net.ParseIP(fields[src]) != nil {
			e.SourceIP = fields[src]
		}
		if net.ParseIP(fields[dst]) != nil {
			e.DestinationIP = fields[dst]
		}
	}
	e.ParserName += "+pfsense-filterlog"
}

func classifyFortinet(e *Event, assign func(string, string, string)) {
	parseLogKeyValues(e)
	setNetworkIPs(e)
	f, _ := e.StructuredFields["parsed_fields"].(map[string]any)
	if user := logField(f, "user"); user != "" {
		e.UserName = user
	}
	if code := logField(f, "logid"); code != "" {
		e.EventCode = code
	}
	switch logField(f, "action") {
	case "deny", "blocked":
		assign("network", "firewall_deny", "failure")
	case "accept", "pass":
		assign("network", "firewall_allow", "success")
	case "login":
		outcome := logField(f, "status")
		if outcome == "failed" {
			outcome = "failure"
		}
		assign("authentication", "login", outcome)
	}
	if logField(f, "subtype") == "vpn" && logField(f, "status") == "failed" {
		assign("authentication", "vpn_login", "failure")
	}
	e.ParserName += "+fortinet"
}
