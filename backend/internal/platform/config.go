package platform

import (
	"fmt"
	"os"
	"strings"
)

// LoadSecretEnv allows Compose/systemd credentials without command-line secrets.
// SNMP credentials deliberately bypass this generic file-to-environment loader:
// their dedicated owner enforces bounded private files and exclusive sources.
func LoadSecretEnv() error {
	if path := os.Getenv("NOC_DEV_REVIEWER_PASSWORD_FILE"); path != "" {
		if os.Getenv("NOC_DEV_REVIEWER_PASSWORD") != "" {
			return fmt.Errorf("set either NOC_DEV_REVIEWER_PASSWORD or NOC_DEV_REVIEWER_PASSWORD_FILE")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("cannot read NOC_DEV_REVIEWER_PASSWORD_FILE")
		}
		value := strings.TrimSpace(string(data))
		if len(value) < 12 || len(value) > 72 {
			return fmt.Errorf("invalid NOC_DEV_REVIEWER_PASSWORD_FILE")
		}
		if err = os.Setenv("NOC_DEV_REVIEWER_PASSWORD", value); err != nil {
			return err
		}
	}
	for _, key := range []string{"NOC_DATABASE_URL", "NOC_MIGRATION_URL", "NOC_RUNTIME_PASSWORD", "NOC_OIDC_CLIENT_SECRET", "NOC_PAGING_TOKEN", "NOC_FALLBACK_PAGING_TOKEN", "NOC_PAGING_SMTP_PASSWORD", "NOC_FALLBACK_PAGING_SMTP_PASSWORD", "NOC_PAGING_CALLBACK_TOKEN", "NOC_FALLBACK_PAGING_CALLBACK_TOKEN", "NOC_BACKUP_URL", "NOC_RECOVERY_URL", "NOC_REFERENCE_URL", "NOC_METRICS_TOKEN", "NOC_TELEMETRY_PASSWORD", "NOC_LOGS_PASSWORD"} {
		path := os.Getenv(key + "_FILE")
		if path == "" {
			continue
		}
		if os.Getenv(key) != "" {
			return fmt.Errorf("set either %s or %s_FILE", key, key)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("cannot read %s_FILE", key)
		}
		value := strings.TrimSpace(string(data))
		if value == "" || len(value) > 8192 {
			return fmt.Errorf("invalid %s_FILE", key)
		}
		if err = os.Setenv(key, value); err != nil {
			return err
		}
	}
	return nil
}
func pagingChannelFromEnv(urlEnv, tokenEnv, webhookHostsEnv, smtpPrefix, smtpHostsEnv string, dev bool) (PageTransport, error) {
	webhook, err := NewWebhookPager(os.Getenv(urlEnv), os.Getenv(tokenEnv), strings.Split(os.Getenv(webhookHostsEnv), ","), dev)
	if err != nil {
		return nil, err
	}
	smtpPager, err := smtpPagerFromEnv(smtpPrefix, smtpHostsEnv, dev)
	if err != nil {
		return nil, err
	}
	if webhook != nil && smtpPager != nil {
		return nil, fmt.Errorf("configure either webhook (%s) or SMTP (%s_HOST), not both on the same channel", urlEnv, smtpPrefix)
	}
	if smtpPager != nil {
		return smtpPager, nil
	}
	if webhook != nil {
		return webhook, nil
	}
	return nil, nil
}

func PagingFromEnv() (PageTransport, error) {
	dev := os.Getenv("NOC_DEV_MODE") == "1"
	primary, err := pagingChannelFromEnv("NOC_PAGING_URL", "NOC_PAGING_TOKEN", "NOC_PAGING_ALLOWED_HOSTS", "NOC_PAGING_SMTP", "NOC_PAGING_SMTP_ALLOWED_HOSTS", dev)
	if err != nil {
		return nil, err
	}
	fallback, err := pagingChannelFromEnv("NOC_FALLBACK_PAGING_URL", "NOC_FALLBACK_PAGING_TOKEN", "NOC_FALLBACK_PAGING_ALLOWED_HOSTS", "NOC_FALLBACK_PAGING_SMTP", "NOC_FALLBACK_PAGING_SMTP_ALLOWED_HOSTS", dev)
	if err != nil {
		return nil, fmt.Errorf("fallback paging configuration invalid: %w", err)
	}
	if primary == nil && fallback == nil {
		return nil, nil
	}
	channels := &ChannelPager{}
	if primary != nil {
		channels.Primary = primary
	}
	if fallback != nil {
		channels.Fallback = fallback
	}
	return channels, nil
}
