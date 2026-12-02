package platform

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

// SMTPConfig configures the native local SMTP paging adapter.
// Successful SMTP submission records gateway acceptance only; it never
// establishes human delivery, inbox receipt, or responder engagement.
type SMTPConfig struct {
	Host         string
	Port         int
	TLSMode      string // "starttls", "smtps", or "plain_dev_loopback"
	From         string
	To           []string
	Username     string
	Password     string
	AllowedHosts []string
	Dev          bool
	Timeout      time.Duration
	TLSConfig    *tls.Config
}

type SMTPPager struct {
	Host      string
	Port      int
	TLSMode   string
	From      string
	To        []string
	Username  string
	Password  string
	Timeout   time.Duration
	TLSConfig *tls.Config
}

func isLoopbackHost(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func hostInAllowlist(host string, allowedHosts []string) bool {
	for _, candidate := range allowedHosts {
		if strings.EqualFold(strings.TrimSpace(candidate), host) {
			return true
		}
	}
	return false
}

func validateEmailAddress(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 254 || strings.ContainsAny(trimmed, "\r\n\x00<>") {
		return "", fmt.Errorf("invalid email address")
	}
	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Address != trimmed || !strings.Contains(parsed.Address, "@") {
		return "", fmt.Errorf("invalid email address")
	}
	return parsed.Address, nil
}

func sanitizeSMTPHeader(raw string, limit int) string {
	cleaned := strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(strings.TrimSpace(raw))
	if limit > 0 && len(cleaned) > limit {
		cleaned = cleaned[:limit]
	}
	return cleaned
}

// NewSMTPPager constructs a bounded, host-allowlisted, TLS-enforcing SMTP
// PageTransport without relying on external CLI mailers or public internet egress.
func NewSMTPPager(cfg SMTPConfig) (*SMTPPager, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return nil, nil
	}
	if strings.ContainsAny(host, "\r\n\x00/\\ ") {
		return nil, fmt.Errorf("invalid SMTP paging host")
	}
	if !hostInAllowlist(host, cfg.AllowedHosts) {
		return nil, fmt.Errorf("SMTP paging host must be in NOC_PAGING_SMTP_ALLOWED_HOSTS")
	}
	tlsMode := strings.ToLower(strings.TrimSpace(cfg.TLSMode))
	if tlsMode == "" {
		tlsMode = "starttls"
	}
	var defaultPort int
	switch tlsMode {
	case "starttls":
		defaultPort = 587
	case "smtps":
		defaultPort = 465
	case "plain_dev_loopback":
		if !cfg.Dev || !isLoopbackHost(host) {
			return nil, fmt.Errorf("plain SMTP paging requires NOC_DEV_MODE=1 on a loopback host")
		}
		defaultPort = 25
	default:
		return nil, fmt.Errorf("SMTP TLS mode must be starttls, smtps, or plain_dev_loopback")
	}
	port := cfg.Port
	if port == 0 {
		port = defaultPort
	}
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid SMTP paging port")
	}
	from, err := validateEmailAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("invalid SMTP sender address")
	}
	if len(cfg.To) == 0 || len(cfg.To) > 16 {
		return nil, fmt.Errorf("SMTP paging requires 1 to 16 recipients")
	}
	recipients := make([]string, 0, len(cfg.To))
	seen := map[string]bool{}
	for _, raw := range cfg.To {
		addr, err := validateEmailAddress(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid SMTP recipient address")
		}
		if !seen[addr] {
			seen[addr] = true
			recipients = append(recipients, addr)
		}
	}
	if (cfg.Username == "") != (cfg.Password == "") {
		return nil, fmt.Errorf("SMTP paging username and password must both be set when authenticating")
	}
	if strings.ContainsAny(cfg.Username, "\r\n\x00") || strings.ContainsAny(cfg.Password, "\r\n\x00") {
		return nil, fmt.Errorf("invalid SMTP paging credentials")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &SMTPPager{
		Host:      host,
		Port:      port,
		TLSMode:   tlsMode,
		From:      from,
		To:        recipients,
		Username:  cfg.Username,
		Password:  cfg.Password,
		Timeout:   timeout,
		TLSConfig: cfg.TLSConfig,
	}, nil
}

func smtpPagerFromEnv(prefix, allowedHostsEnv string, dev bool) (*SMTPPager, error) {
	host := os.Getenv(prefix + "_HOST")
	portText := strings.TrimSpace(os.Getenv(prefix + "_PORT"))
	tlsMode := os.Getenv(prefix + "_TLS_MODE")
	from := os.Getenv(prefix + "_FROM")
	toRaw := os.Getenv(prefix + "_TO")
	user := os.Getenv(prefix + "_USERNAME")
	pass := os.Getenv(prefix + "_PASSWORD")
	if host == "" {
		if portText != "" || tlsMode != "" || from != "" || toRaw != "" || user != "" || pass != "" {
			return nil, fmt.Errorf("incomplete SMTP paging configuration: %s_HOST is required", prefix)
		}
		return nil, nil
	}
	port := 0
	if portText != "" {
		parsed, err := strconv.Atoi(portText)
		if err != nil || parsed < 1 || parsed > 65535 {
			return nil, fmt.Errorf("invalid %s_PORT", prefix)
		}
		port = parsed
	}
	recipients := []string{}
	for _, entry := range strings.Split(toRaw, ",") {
		if trimmed := strings.TrimSpace(entry); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	allowedRaw := os.Getenv(allowedHostsEnv)
	if allowedRaw == "" {
		allowedRaw = os.Getenv("NOC_PAGING_ALLOWED_HOSTS")
	}
	return NewSMTPPager(SMTPConfig{
		Host:         host,
		Port:         port,
		TLSMode:      tlsMode,
		From:         from,
		To:           recipients,
		Username:     user,
		Password:     pass,
		AllowedHosts: strings.Split(allowedRaw, ","),
		Dev:          dev,
	})
}

func (p *SMTPPager) RouteName() string { return "local_smtp" }

func (p *SMTPPager) tlsClientConfig() *tls.Config {
	var cfg *tls.Config
	if p.TLSConfig != nil {
		cfg = p.TLSConfig.Clone()
	} else {
		cfg = &tls.Config{}
	}
	cfg.ServerName = p.Host
	if cfg.MinVersion == 0 || cfg.MinVersion < tls.VersionTLS12 {
		cfg.MinVersion = tls.VersionTLS12
	}
	return cfg
}

func (p *SMTPPager) formatMessage(notice Object) []byte {
	notificationID := sanitizeSMTPHeader(Str(notice, "id"), 128)
	deliveryID := sanitizeSMTPHeader(deliveryIdentity(notice), 160)
	workspaceID := sanitizeSMTPHeader(Str(notice, "workspace_id"), 128)
	alertID := sanitizeSMTPHeader(Str(notice, "alert_id"), 128)
	channel := sanitizeSMTPHeader(Str(notice, "channel"), 32)
	severity := sanitizeSMTPHeader(Str(notice, "severity"), 32)
	site := sanitizeSMTPHeader(Str(notice, "site"), 128)
	summary := sanitizeSMTPHeader(Str(notice, "summary"), 200)
	recipientID := sanitizeSMTPHeader(Str(notice, "recipient_id"), 128)
	ackDeadline := sanitizeSMTPHeader(Str(notice, "ack_deadline_at"), 64)
	routeRef := Str(notice, "primary_route")
	if channel == "fallback" {
		routeRef = Str(notice, "fallback_route")
	}
	routeRef = sanitizeSMTPHeader(routeRef, 128)
	stage := Num(notice, "stage")
	rev := Num(notice, "delivery_revision")
	subject := fmt.Sprintf("[AETHER ATLAS][%s] %s", strings.ToUpper(severity), summary)
	if site != "" {
		subject += " (" + site + ")"
	}
	subject = sanitizeSMTPHeader(subject, 240)
	messageID := fmt.Sprintf("<%s.%d@aether-atlas.local>", deliveryID, stage)
	headers := []string{
		"From: " + p.From,
		"To: " + strings.Join(p.To, ", "),
		"Subject: " + subject,
		"Message-ID: " + messageID,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"X-Aether-Notification-Id: " + notificationID,
		"X-Aether-Delivery-Id: " + deliveryID,
		"X-Aether-Delivery-Revision: " + strconv.FormatInt(rev, 10),
		"X-Aether-Workspace-Id: " + workspaceID,
		"X-Aether-Alert-Id: " + alertID,
		"X-Aether-Channel: " + channel,
		"X-Aether-Ack-Deadline: " + ackDeadline,
	}
	bodyLines := []string{
		"AETHER ATLAS Operational Paging Notice",
		"",
		"Summary: " + summary,
		"Severity: " + severity,
		"Site: " + site,
		"Channel: " + channel,
		"Route: " + routeRef,
		"Notification ID: " + notificationID,
		"Delivery ID: " + deliveryID,
		"Delivery Revision: " + strconv.FormatInt(rev, 10),
		"Alert ID: " + alertID,
		"Workspace ID: " + workspaceID,
		"Recipient ID: " + recipientID,
		"Ack Deadline (UTC): " + ackDeadline,
		"",
		"Note: SMTP gateway acceptance confirms mail relay handoff only. Human delivery and acknowledgement remain separate.",
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + strings.Join(bodyLines, "\r\n") + "\r\n")
}

func (p *SMTPPager) Send(ctx context.Context, notice Object) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	addr := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	deadline := time.Now().Add(p.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	dialer := &net.Dialer{Timeout: p.Timeout}
	var conn net.Conn
	var err error
	if p.TLSMode == "smtps" {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: p.tlsClientConfig()}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("local SMTP paging gateway unavailable")
	}
	if err = conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return fmt.Errorf("local SMTP paging gateway unavailable")
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.SetDeadline(time.Now())
		case <-done:
		}
	}()
	client, err := smtp.NewClient(conn, p.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("local SMTP paging handshake failed")
	}
	defer client.Close()
	if err = client.Hello("aether-atlas.local"); err != nil {
		return fmt.Errorf("local SMTP paging handshake failed")
	}
	if p.TLSMode == "starttls" {
		supported, _ := client.Extension("STARTTLS")
		if !supported {
			return fmt.Errorf("SMTP paging gateway refused required STARTTLS")
		}
		if err = client.StartTLS(p.tlsClientConfig()); err != nil {
			return fmt.Errorf("SMTP paging STARTTLS failed")
		}
	}
	if p.Username != "" {
		if p.TLSMode == "plain_dev_loopback" && !(p.TLSConfig != nil) {
			// net/smtp.PlainAuth only permits plaintext auth on localhost/127.0.0.1/::1.
			if !isLoopbackHost(p.Host) {
				return fmt.Errorf("SMTP authentication requires TLS")
			}
		}
		auth := smtp.PlainAuth("", p.Username, p.Password, p.Host)
		if err = client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP paging authentication failed")
		}
	}
	if err = client.Mail(p.From); err != nil {
		return fmt.Errorf("SMTP paging sender rejected")
	}
	for _, recipient := range p.To {
		if err = client.Rcpt(recipient); err != nil {
			return fmt.Errorf("SMTP paging recipient rejected")
		}
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP paging submission failed")
	}
	payload := p.formatMessage(notice)
	if _, err = writer.Write(payload); err != nil {
		_ = writer.Close()
		return fmt.Errorf("SMTP paging write failed")
	}
	if err = writer.Close(); err != nil {
		return fmt.Errorf("SMTP paging gateway rejected message")
	}
	if err = client.Quit(); err != nil && !errors.Is(err, net.ErrClosed) {
		// DATA was already accepted by the server; avoid failing a committed relay.
		return nil
	}
	return nil
}
