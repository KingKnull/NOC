package platform

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
)

func sentinelCPUFixtureSample() sentinel.Sample {
	s := sentinelLocalSample()
	s.Measurements = nil
	s.Capabilities = []sentinel.Capability{{Source: "cpu_process", State: "available"}, {Source: "cpu_utilization", State: "available"}}
	modes := []string{"user", "nice", "system", "idle", "iowait", "irq", "softirq", "steal", "guest", "guest_nice"}
	for _, cpu := range []string{"total", "cpu0"} {
		for _, mode := range modes {
			delta := "0"
			if mode == "user" || mode == "idle" {
				delta = "1"
			}
			value := "9007199254740993"
			if mode == "guest" || mode == "guest_nice" {
				value = "0"
			}
			s.Measurements = append(s.Measurements, sentinel.Measurement{Name: "cpu.time", Kind: "counter", Unit: "ticks", Source: "cpu_process", Labels: map[string]string{"cpu": cpu, "mode": mode}, Value: value, Delta: delta, IntervalNanoseconds: "1000000000", CounterState: "continuous"})
		}
		s.Measurements = append(s.Measurements, sentinel.Measurement{Name: "cpu.utilization", Kind: "gauge", Unit: "percent", Source: "cpu_utilization", Labels: map[string]string{"cpu": cpu}, Value: "50"})
	}
	return s
}

// Independent arithmetic oracle for both fixture and installed original checks.
func sentinelCPUPercentages(t *testing.T, s sentinel.Sample) map[string]float64 {
	t.Helper()
	raw := map[string]map[string]*big.Int{}
	gauges := map[string]float64{}
	for _, m := range s.Measurements {
		if m.Name == "cpu.time" {
			cpu := m.Labels["cpu"]
			if raw[cpu] == nil {
				raw[cpu] = map[string]*big.Int{}
			}
			d, ok := new(big.Int).SetString(m.Delta, 10)
			if m.CounterState == "continuous" && ok {
				raw[cpu][m.Labels["mode"]] = d
			}
		}
		if m.Name == "cpu.utilization" {
			v, e := strconv.ParseFloat(m.Value, 64)
			if e != nil {
				t.Fatal(e)
			}
			gauges[m.Labels["cpu"]] = v
		}
	}
	for cpu, gauge := range gauges {
		row := raw[cpu]
		total := new(big.Int)
		for _, mode := range []string{"user", "nice", "system", "idle", "iowait", "irq", "softirq", "steal"} {
			d, ok := row[mode]
			if !ok {
				t.Fatal("original percent lacks complete interval", cpu, mode)
			}
			total.Add(total, d)
		}
		if total.Sign() <= 0 {
			t.Fatal("original percent has no tick interval")
		}
		busy := new(big.Int).Sub(total, row["idle"])
		busy.Sub(busy, row["iowait"])
		busy.Mul(busy, big.NewInt(100))
		expected, _ := new(big.Rat).SetFrac(busy, total).Float64()
		difference := gauge - expected
		if difference < 0 {
			difference = -difference
		}
		if difference > 0.000000500001 || gauge < 0 || gauge > 100 {
			t.Fatal("independent exact-ratio oracle disagrees", cpu, gauge, expected)
		}
	}
	return gauges
}

func TestSentinelCPUUtilizationTLSExactOriginalAndMalformedBasis(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	host := sentinelTLSHost(t, f.s, trust)
	_, token := sentinelEnrollmentFixture(t, f)
	cp := sentinelEndpointConfig(t, host, trust)
	tokenPath := filepath.Join(t.TempDir(), "token")
	if e := os.WriteFile(tokenPath, []byte(token), 0600); e != nil {
		t.Fatal(e)
	}
	issued, e := sentinel.Enroll(ctx, cp, tokenPath, "native-lab-host")
	if e != nil {
		t.Fatal(e)
	}
	identity, e := sentinel.LoadIdentity(cp)
	if e != nil {
		t.Fatal(e)
	}
	defer identity.Close()
	client, e := sentinel.NewClient(cp, identity)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	cfg, _, e := client.Configuration(ctx)
	if e != nil {
		t.Fatal(e)
	}
	q, e := sentinel.OpenOutbox(sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "queue"), MaxBytes: 8 << 20, MaxEvents: 10}, issued.AgentID, identity.CertificateSHA256)
	if e != nil {
		t.Fatal(e)
	}
	defer q.Close()
	sample := sentinelCPUFixtureSample()
	sample.ConfigSHA256 = cfg.SHA256
	request, e := q.Enqueue(ctx, sample)
	if e != nil {
		t.Fatal(e)
	}
	p, e := q.Next()
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := client.Send(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	original, e := trust.runtime.Journal.Get(ctx, CoreWorkspace, issued.AgentID, request.EventID, p.SHA256)
	if e != nil || !bytes.Equal(original, p.Canonical) {
		t.Fatal("exact CPU original changed", e)
	}
	if len(sentinelCPUPercentages(t, request.Sample)) != 2 {
		t.Fatal("fixture CPU coverage changed")
	}
	if retry, e := client.Send(ctx, p); e != nil || retry != receipt {
		t.Fatal("duplicate CPU original changed receipt", e)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	roots := x509.NewCertPool()
	roots.AddCert(trust.cert)
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{identity.Certificate}}
	native := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	defer transport.CloseIdleConnections()
	path := "/api/v1/sentinel/" + CoreWorkspace + "/agents/" + issued.AgentID + "/samples"
	before := Object{}
	if e = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		agent, e := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
		if e == nil {
			before = agent
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	for name, change := range map[string]func(*sentinel.Sample){
		"noncanonical_core_identity": func(s *sentinel.Sample) {
			for i := 11; i < len(s.Measurements); i++ {
				s.Measurements[i].Labels["cpu"] = "cpu00"
			}
		},
		"missing_total_basis":    func(s *sentinel.Sample) { s.Measurements = s.Measurements[11:] },
		"impossible_prior_guest": func(s *sentinel.Sample) { s.Measurements[8].Value = s.Measurements[0].Value },
		"too_many_cpu_rows": func(s *sentinel.Sample) {
			template := append([]sentinel.Measurement(nil), s.Measurements[11:]...)
			for cpu := 1; cpu <= 129; cpu++ {
				for _, m := range template {
					labels := map[string]string{}
					for k, v := range m.Labels {
						labels[k] = v
					}
					labels["cpu"] = "cpu" + strconv.Itoa(cpu)
					m.Labels = labels
					s.Measurements = append(s.Measurements, m)
				}
			}
		},
		"wrong_ratio":        func(s *sentinel.Sample) { s.Measurements[10].Value = "51" },
		"noncanonical_ratio": func(s *sentinel.Sample) { s.Measurements[10].Value = "50.0" },
		"negative_ratio":     func(s *sentinel.Sample) { s.Measurements[10].Value = "-1" },
		"wrong_unit":         func(s *sentinel.Sample) { s.Measurements[10].Unit = "ticks" },
		"spoofed_source":     func(s *sentinel.Sample) { s.Measurements[10].Source = "cpu_process" },
		"extra_label":        func(s *sentinel.Sample) { s.Measurements[10].Labels["foo"] = "bar" },
		"missing_mode":       func(s *sentinel.Sample) { s.Measurements = append(s.Measurements[:4], s.Measurements[5:]...) },
		"noncontinuous_basis": func(s *sentinel.Sample) {
			s.Measurements[0].CounterState = "reset"
			s.Measurements[0].Delta = ""
			s.Measurements[0].IntervalNanoseconds = ""
		},
		"mixed_intervals": func(s *sentinel.Sample) { s.Measurements[0].IntervalNanoseconds = "2000000000" },
		"zero_ticks": func(s *sentinel.Sample) {
			for i := 0; i < 10; i++ {
				s.Measurements[i].Delta = "0"
			}
		},
		"guest_exceeds_user":     func(s *sentinel.Sample) { s.Measurements[8].Delta = "2" },
		"missing_boot":           func(s *sentinel.Sample) { s.BootID = "" },
		"false_full_coverage":    func(s *sentinel.Sample) { s.Measurements = s.Measurements[:len(s.Measurements)-1] },
		"false_partial_coverage": func(s *sentinel.Sample) { s.Capabilities[1].State = "partial" },
		"false_availability":     func(s *sentinel.Sample) { s.Measurements = s.Measurements[:10] },
		"unapproved_interval": func(s *sentinel.Sample) {
			for i := range s.Measurements {
				if s.Measurements[i].Name == "cpu.time" {
					s.Measurements[i].IntervalNanoseconds = "31000000000"
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			var negative sentinel.SampleRequest
			if json.Unmarshal(p.Canonical, &negative) != nil {
				t.Fatal("fixture clone failed")
			}
			negative.EventID = ID()
			negative.Sample.Sequence = "2"
			change(&negative.Sample)
			sentinelNativeCall(t, native, host.URL, "POST", path, negative, 400)
			if e = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				agent, e := tx.sentinelGet(ctx, "sentinel_agents", issued.AgentID)
				if e != nil {
					return e
				}
				if !bytes.Equal(Marshal(agent), Marshal(before)) {
					t.Fatal("denial mutated agent authority/freshness")
				}
				if len(tx.mem.Rows[CoreWorkspace]["sentinel_samples"]) != 1 {
					t.Fatal("denial committed receipt")
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			if _, e = trust.runtime.Journal.Get(ctx, CoreWorkspace, issued.AgentID, negative.EventID, sentinel.PayloadSHA256(Marshal(negative))); e == nil {
				t.Fatal("malformed basis published original")
			}
		})
	}
	if e = q.Acknowledge(p, receipt); e != nil {
		t.Fatal(e)
	}
}
