package transport

import (
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/influxdata/telegraf"
	"github.com/influxdata/telegraf/config"
	"github.com/influxdata/telegraf/metric"
)

const fixtureToken = "fixture-bearer-credential-not-production"
const fixturePath = "/api/v1/ingest/11111111-1111-4111-8111-111111111111/telegraf"

func sample() telegraf.Metric {
	return metric.New("cpu", map[string]string{"noc_config_revision": strings.Repeat("a", 64), "cpu": "cpu-total"}, map[string]any{"usage_idle": 75.25}, time.Now().UTC())
}

func tlsOutput(t *testing.T, handler http.HandlerFunc) (*Output, *httptest.Server) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	o := &Output{URL: server.URL + fixturePath, Token: config.NewSecret([]byte(fixtureToken)), Timeout: config.Duration(time.Second), Compression: "gzip"}
	o.TLSCA = ca
	if err := o.Init(); err != nil {
		t.Fatal(err)
	}
	if err := o.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { o.Close() })
	return o, server
}

func TestAuthenticatedTLSExactAcknowledgementAndNanosecondJSON(t *testing.T) {
	m := sample()
	observed := make(chan []byte, 1)
	o, _ := tlsOutput(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != fixturePath || r.Header.Get("Authorization") != "Bearer "+fixtureToken || r.Header.Get("Content-Type") != "application/json" {
			t.Error("wrong authenticated protocol")
		}
		var reader io.Reader = r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			gz, err := gzip.NewReader(r.Body)
			if err != nil {
				t.Error(err)
				return
			}
			defer gz.Close()
			reader = gz
		}
		body, err := io.ReadAll(reader)
		if err != nil {
			t.Error(err)
		}
		observed <- body
		w.WriteHeader(204)
	})
	if err := o.Write([]telegraf.Metric{m}); err != nil {
		t.Fatal(err)
	}
	var batch struct {
		Metrics []struct {
			Name      string            `json:"name"`
			Timestamp int64             `json:"timestamp"`
			Tags      map[string]string `json:"tags"`
		} `json:"metrics"`
	}
	if err := json.Unmarshal(<-observed, &batch); err != nil {
		t.Fatal(err)
	}
	if len(batch.Metrics) != 1 || batch.Metrics[0].Timestamp != m.Time().UnixNano() || batch.Metrics[0].Tags["noc_config_revision"] != strings.Repeat("a", 64) {
		t.Fatal("serialization changed original metric identity/time")
	}
	report := o.DeliveryStatus()
	if report.LastAcknowledgedAt == nil || report.AcknowledgedBatches != 1 || report.AttemptedBatches != 1 || report.HTTPStatus != 204 || report.Ambiguous || report.NextAttemptAt != nil {
		t.Fatalf("false ack state: %+v", report)
	}
	if o.client.Transport.(*http.Transport).Proxy != nil || o.client.Transport.(*http.Transport).TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.Fatal("unsafe transport policy")
	}
}

func TestRedirectCannotForwardCredentialOrAcknowledge(t *testing.T) {
	var forwarded atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forwarded.Add(1); w.WriteHeader(204) }))
	defer target.Close()
	o, _ := tlsOutput(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", target.URL+fixturePath)
		w.WriteHeader(307)
	})
	err := o.Write([]telegraf.Metric{sample()})
	if err == nil || forwarded.Load() != 0 || o.DeliveryStatus().LastAcknowledgedAt != nil {
		t.Fatal("redirect accepted or credential forwarded")
	}
}

func TestRefusalsWrongSuccessAndResponseLimitsPreserveFailure(t *testing.T) {
	for _, status := range []int{200, 202, 400, 401, 403, 409, 412, 422, 429, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			o, _ := tlsOutput(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				io.WriteString(w, "fixture-private-response-value")
			})
			err := o.Write([]telegraf.Metric{sample()})
			if err == nil || strings.Contains(err.Error(), "fixture-private") || strings.Contains(err.Error(), fixtureToken) || o.DeliveryStatus().LastAcknowledgedAt != nil || o.DeliveryStatus().FailedBatches != 1 {
				t.Fatal("refusal became success or leaked response")
			}
		})
	}
	t.Run("oversized", func(t *testing.T) {
		o, _ := tlsOutput(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(200)
			w.Write(bytes.Repeat([]byte("x"), MaxResponseBytes+1))
		})
		if err := o.Write([]telegraf.Metric{sample()}); err == nil || o.DeliveryStatus().Outcome != "response_unverified" {
			t.Fatal("unbounded success response accepted")
		}
	})
}

func TestBackoffRetryAfterAndRecoveryUseRealAcknowledgement(t *testing.T) {
	var attempts atomic.Int32
	o, _ := tlsOutput(t, func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(429)
			return
		}
		w.WriteHeader(204)
	})
	now := time.Now()
	o.now = func() time.Time { return now }
	o.jitter = func(time.Duration) time.Duration { return 0 }
	if err := o.Write([]telegraf.Metric{sample()}); err == nil {
		t.Fatal("backpressure accepted")
	}
	if got := o.DeliveryStatus(); got.NextAttemptAt == nil || !got.NextAttemptAt.Equal(now.Add(120*time.Second)) || got.Ambiguous {
		t.Fatalf("retry policy: %+v", got)
	}
	if err := o.Write([]telegraf.Metric{sample()}); err == nil || attempts.Load() != 1 {
		t.Fatal("backoff made another wire request")
	}
	now = now.Add(121 * time.Second)
	if err := o.Write([]telegraf.Metric{sample()}); err != nil {
		t.Fatal(err)
	}
	if got := o.DeliveryStatus(); got.AttemptedBatches != 2 || got.AcknowledgedBatches != 1 || got.LastAcknowledgedAt == nil || got.NextAttemptAt != nil {
		t.Fatalf("recovery: %+v", got)
	}
	copy := o.DeliveryStatus()
	*copy.LastAcknowledgedAt = time.Time{}
	if o.DeliveryStatus().LastAcknowledgedAt.IsZero() {
		t.Fatal("status caller could mutate acknowledgement state")
	}
}

func TestConfigurationFailsClosedWithoutEchoingSecret(t *testing.T) {
	for name, mutate := range map[string]func(*Output){
		"http":             func(o *Output) { o.URL = "http://example.test" + fixturePath },
		"userinfo":         func(o *Output) { o.URL = "https://user:fixture-private@example.test" + fixturePath },
		"wrong_path":       func(o *Output) { o.URL = "https://example.test/another/path" },
		"query":            func(o *Output) { o.URL += "?token=fixture-private" },
		"no_token":         func(o *Output) { o.Token = config.Secret{} },
		"header_injection": func(o *Output) { o.Token = config.NewSecret([]byte("fixture-private\r\nX:bad")) },
		"skip_verify":      func(o *Output) { o.InsecureSkipVerify = true },
		"tls_disabled":     func(o *Output) { f := false; o.Enable = &f },
		"old_tls":          func(o *Output) { o.TLSMinVersion = "TLS10" },
		"incomplete_pair":  func(o *Output) { o.TLSCert = "fixture-private" },
		"timeout":          func(o *Output) { o.Timeout = config.Duration(-time.Second) },
		"encoding":         func(o *Output) { o.Compression = "brotli" },
	} {
		t.Run(name, func(t *testing.T) {
			o := &Output{URL: "https://example.test" + fixturePath, Token: config.NewSecret([]byte(fixtureToken))}
			mutate(o)
			err := o.Init()
			if err == nil || strings.Contains(err.Error(), "fixture-private") {
				t.Fatal("unsafe configuration accepted or secret echoed")
			}
		})
	}
}

func TestUntrustedCertificateAndRequestTimeoutNeverAcknowledge(t *testing.T) {
	o, _ := tlsOutput(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	o.TLSCA = ""
	if err := o.Connect(); err != nil {
		t.Fatal(err)
	}
	if err := o.Write([]telegraf.Metric{sample()}); err == nil || o.DeliveryStatus().LastAcknowledgedAt != nil {
		t.Fatal("untrusted certificate accepted")
	}
	t.Run("timeout", func(t *testing.T) {
		// A handler that only waits on Request.Context may not observe a client
		// timeout until it performs I/O. Keep the fixture bounded and let it exit.
		o, _ := tlsOutput(t, func(w http.ResponseWriter, r *http.Request) {
			timer := time.NewTimer(1500 * time.Millisecond)
			defer timer.Stop()
			<-timer.C
			w.WriteHeader(http.StatusNoContent)
		})
		start := time.Now()
		err := o.Write([]telegraf.Metric{sample()})
		if err == nil || time.Since(start) > 3*time.Second || o.DeliveryStatus().LastAcknowledgedAt != nil {
			t.Fatal("request timeout did not retain unknown delivery")
		}
	})
}

func TestInvalidBatchesNeverReachTheNetwork(t *testing.T) {
	for name, makeBatch := range map[string]func() []telegraf.Metric{
		"empty": func() []telegraf.Metric { return nil },
		"too_many": func() []telegraf.Metric {
			r := make([]telegraf.Metric, 2001)
			for i := range r {
				r[i] = sample()
			}
			return r
		},
		"no_binding": func() []telegraf.Metric {
			m := sample()
			m.RemoveTag("noc_config_revision")
			return []telegraf.Metric{m}
		},
		"foreign_scope": func() []telegraf.Metric {
			m := sample()
			m.AddTag("workspace_id", "forged")
			return []telegraf.Metric{m}
		},
		"oversized": func() []telegraf.Metric {
			m := sample()
			m.AddField("detail", strings.Repeat("x", MaxBodyBytes+1))
			return []telegraf.Metric{m}
		},
		"non_finite": func() []telegraf.Metric { m := sample(); m.AddField("bad", math.Inf(1)); return []telegraf.Metric{m} },
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			o, _ := tlsOutput(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(204) })
			if err := o.Write(makeBatch()); err == nil || calls.Load() != 0 || o.DeliveryStatus().LastAcknowledgedAt != nil {
				t.Fatal("invalid batch reached ingress")
			}
		})
	}
}
