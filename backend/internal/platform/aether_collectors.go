package platform

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func collectorRequestedRuntime(r *http.Request) (string, error) {
	values, found := r.URL.Query()["runtime"]
	if !found {
		return "telegraf", nil
	}
	if len(values) != 1 || values[0] != "aether" && values[0] != "telegraf" {
		return "", errors.New("invalid collector runtime")
	}
	return values[0], nil
}

// Preserve the approved native inputs/tags/buffer settings, changing only the
// explicitly requested output. This export grants no activation/enrollment.
func renderAetherCollector(origin string, connector, definition Object) (string, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" || !validID.MatchString(Str(connector, "id")) || Str(definition, "template") == "flow_ipfix" {
		return "", ErrConflict
	}
	base, _, ok := strings.Cut(renderTelegraf(origin, connector, definition, false), "\n[[outputs.http]]\n")
	if !ok {
		return "", ErrConflict
	}
	var output strings.Builder
	output.WriteString(base)
	output.WriteString("\n# Aether native metric output. Switching runtimes requires old WAL drain/review.\n[[outputs.aether]]\n")
	fmt.Fprintf(&output, "  url = %s\n", strconv.Quote(strings.TrimSuffix(origin, "/")+"/api/v1/ingest/"+Str(connector, "id")+"/telegraf"))
	output.WriteString("  token = \"${NOC_INGRESS_TOKEN}\"\n  timeout = \"10s\"\n  compression = \"gzip\"\n  tls_ca = \"/etc/telegraf/noc-ca.pem\"\n  insecure_skip_verify = false\n")
	return output.String(), nil
}
