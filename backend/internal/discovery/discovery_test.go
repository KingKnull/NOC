package discovery

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixtureConfig(port uint16) Config {
	return Config{SchemaVersion: 1, Targets: []string{"127.0.0.1"}, Exclusions: []string{}, Ports: []uint16{port}, TimeoutMS: 200, Concurrency: 2, BudgetSeconds: 2, ProbesPerSecond: 10}
}

func TestExactTargetBoundsAndNoDNSDestinationResolution(t *testing.T) {
	valid := fixtureConfig(443)
	valid.Targets = []string{"192.0.2.0/27", "192.0.2.16/28", "2001:db8::1/128"}
	addresses, err := valid.Addresses()
	if err != nil || len(addresses) != 33 {
		t.Fatal(addresses, err)
	}
	for _, targets := range [][]string{{"example.com"}, {"192.0.2.1/24"}, {"0.0.0.0"}, {"224.0.0.1"}, {"169.254.169.254"}, {"fe80::1"}, {"::ffff:127.0.0.1"}, {"192.0.2.0/24"}, {"2001:db8::/64"}, {"192.0.2.0/26", "192.0.2.64"}} {
		config := fixtureConfig(443)
		config.Targets = targets
		if _, err := config.Addresses(); err == nil {
			t.Fatal("unsafe or unbounded target accepted", targets)
		}
	}
	for _, mutate := range []func(*Config){func(c *Config) { c.Ports = []uint16{0} }, func(c *Config) { c.Ports = []uint16{443, 443} }, func(c *Config) { c.Concurrency = 9 }, func(c *Config) { c.TimeoutMS = 1001 }, func(c *Config) { c.BudgetSeconds = 31 }} {
		config := fixtureConfig(443)
		mutate(&config)
		if _, err := config.Addresses(); err == nil {
			t.Fatal("budget violation accepted", config)
		}
	}
}

func TestNativeTCPLoopbackConnectRefuseAndCancel(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			_ = conn.Close()
		}
	}()
	result, err := (Scanner{}).Run(context.Background(), fixtureConfig(port))
	if err != nil || result.State != "completed" || result.Observed != 1 || !result.Observations[0].Reachable || result.Observations[0].Probes[0].State != "connected" {
		t.Fatal(result, err)
	}
	_ = listener.Close()
	probe := (NativeProber{}).TCP(context.Background(), netip.MustParseAddr("127.0.0.1"), port, time.Second)
	if probe.State != "refused" {
		t.Fatal(probe)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	probe = (NativeProber{}).TCP(ctx, netip.MustParseAddr("127.0.0.1"), port, time.Second)
	if probe.State != "cancelled" {
		t.Fatal(probe)
	}
}

type waitingProber struct{ active, maximum, calls atomic.Int32 }

func (p *waitingProber) TCP(ctx context.Context, _ netip.Addr, port uint16, _ time.Duration) Probe {
	p.calls.Add(1)
	active := p.active.Add(1)
	defer p.active.Add(-1)
	for old := p.maximum.Load(); active > old; old = p.maximum.Load() {
		if p.maximum.CompareAndSwap(old, active) {
			break
		}
	}
	<-ctx.Done()
	return Probe{Protocol: "tcp", Port: port, State: "cancelled"}
}
func (p *waitingProber) ICMP(ctx context.Context, addr netip.Addr, timeout time.Duration) Probe {
	return p.TCP(ctx, addr, 0, timeout)
}

func TestCancellationBoundsWorkersAndDenialPreventsNetwork(t *testing.T) {
	config := fixtureConfig(443)
	config.Targets = []string{"127.0.0.0/26"}
	prober := &waitingProber{}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	started := time.Now()
	result, err := (Scanner{Prober: prober}).Run(ctx, config)
	if err != nil || result.State != "interrupted" || prober.maximum.Load() > int32(config.Concurrency) || prober.active.Load() != 0 || time.Since(started) > time.Second {
		t.Fatal(result, err, prober.maximum.Load(), prober.active.Load())
	}
	prober = &waitingProber{}
	result, err = (Scanner{Prober: prober, Authorize: func(context.Context) error { return errors.New("revoked fixture authority") }}).Run(context.Background(), config)
	if err != nil || result.State != "authorization_changed" || prober.calls.Load() != 0 {
		t.Fatal(result, err, prober.calls.Load())
	}
}

func TestICMPCapabilityIsExplicit(t *testing.T) {
	probe := (NativeProber{}).ICMP(context.Background(), netip.MustParseAddr("::1"), 100*time.Millisecond)
	if probe.State != "capability_unavailable" || probe.Protocol != "icmp" {
		t.Fatal(probe)
	}
	packet := []byte{8, 0, 0, 0, 12, 34, 56, 78}
	value := checksum(packet)
	packet[2], packet[3] = byte(value>>8), byte(value)
	if checksum(packet) != 0 {
		t.Fatal("echo checksum did not verify")
	}
}

type recordingProber struct {
	mu        sync.Mutex
	addresses []string
	starts    []time.Time
}

func (p *recordingProber) TCP(_ context.Context, address netip.Addr, port uint16, _ time.Duration) Probe {
	p.mu.Lock()
	p.addresses = append(p.addresses, address.String())
	p.starts = append(p.starts, time.Now())
	p.mu.Unlock()
	return Probe{Protocol: "tcp", Port: port, State: "connected"}
}
func (p *recordingProber) ICMP(ctx context.Context, address netip.Addr, timeout time.Duration) Probe {
	return p.TCP(ctx, address, 0, timeout)
}

func TestExclusionsAndSharedRateLimiterPreventOutboundStarts(t *testing.T) {
	config := fixtureConfig(443)
	config.Targets = []string{"127.0.0.0/29"}
	config.Exclusions = []string{"127.0.0.0/31", "127.0.0.7"}
	config.ProbesPerSecond = 20
	config.Concurrency = 8
	prober := &recordingProber{}
	result, err := (Scanner{Prober: prober}).Run(context.Background(), config)
	if err != nil || result.Expected != 5 || result.Observed != 5 || len(prober.starts) != 5 {
		t.Fatal(result, err, prober.addresses)
	}
	for _, address := range prober.addresses {
		if address == "127.0.0.0" || address == "127.0.0.1" || address == "127.0.0.7" {
			t.Fatal("excluded address was dialed", address)
		}
	}
	for index := 1; index < len(prober.starts); index++ {
		if prober.starts[index].Sub(prober.starts[index-1]) < 48*time.Millisecond {
			t.Fatal("concurrent workers bypassed finite start scheduling", prober.starts)
		}
	}
	config.ProbesPerSecond = 1
	prober = &recordingProber{}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	started := time.Now()
	result, err = (Scanner{Prober: prober}).Run(ctx, config)
	if err != nil || result.State != "interrupted" || len(prober.starts) != 1 || time.Since(started) > time.Second {
		t.Fatal("rate wait ignored cancellation", result, err, prober.starts)
	}
	config.Exclusions = []string{"127.0.0.0/29"}
	if _, err := config.Addresses(); err == nil {
		t.Fatal("all-excluded target set accepted")
	}
}
