// Package discovery performs finite, explicitly approved address probes.
// Reachability observations are not persistent device identities or health.
package discovery

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const MaxTargets = 64
const MaxPorts = 8

type Config struct {
	SchemaVersion   int      `json:"schema_version"`
	Targets         []string `json:"targets"`
	Exclusions      []string `json:"exclusions"`
	Ports           []uint16 `json:"ports"`
	ICMP            bool     `json:"icmp"`
	ReverseDNS      bool     `json:"reverse_dns"`
	TimeoutMS       int      `json:"timeout_ms"`
	Concurrency     int      `json:"concurrency"`
	BudgetSeconds   int      `json:"budget_seconds"`
	ProbesPerSecond int      `json:"probes_per_second"`
}

func (c Config) Addresses() ([]netip.Addr, error) {
	if c.SchemaVersion != 1 || len(c.Targets) < 1 || len(c.Targets) > 4 || len(c.Exclusions) > 16 || len(c.Ports) > MaxPorts || (len(c.Ports) == 0 && !c.ICMP) || c.TimeoutMS < 100 || c.TimeoutMS > 1000 || c.Concurrency < 1 || c.Concurrency > 8 || c.BudgetSeconds < 1 || c.BudgetSeconds > 30 || c.ProbesPerSecond < 1 || c.ProbesPerSecond > 64 {
		return nil, errors.New("discovery requires 1–4 finite targets, up to 16 exclusions, up to 8 ports, 100–1000 ms timeout, 1–8 workers, 1–64 probe starts/second and 1–30 seconds wall budget")
	}
	ports := map[uint16]bool{}
	for _, port := range c.Ports {
		if port == 0 || ports[port] {
			return nil, errors.New("discovery ports must be nonzero and unique")
		}
		ports[port] = true
	}
	exclusions := []netip.Prefix{}
	for _, target := range c.Exclusions {
		prefix, err := exactPrefix(target)
		if err != nil {
			return nil, err
		}
		exclusions = append(exclusions, prefix)
	}
	seen := map[netip.Addr]bool{}
	for _, target := range c.Targets {
		prefix, err := exactPrefix(target)
		if err != nil {
			return nil, err
		}
		// Check size before iterating. No unbounded address enumeration is allowed.
		if prefix.Addr().BitLen()-prefix.Bits() > 6 {
			return nil, errors.New("a discovery target range may contain at most 64 addresses")
		}
		for addr := prefix.Addr(); prefix.Contains(addr); addr = addr.Next() {
			if !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr.String() == "255.255.255.255" {
				return nil, errors.New("unspecified, multicast, link-local and broadcast discovery targets are prohibited")
			}
			seen[addr] = true
			if len(seen) > MaxTargets {
				return nil, errors.New("discovery target union exceeds 64 addresses")
			}
		}
	}
	addresses := make([]netip.Addr, 0, len(seen))
	for addr := range seen {
		excluded := false
		for _, prefix := range exclusions {
			excluded = excluded || prefix.Contains(addr)
		}
		if !excluded {
			addresses = append(addresses, addr)
		}
	}
	if len(addresses) == 0 {
		return nil, errors.New("discovery exclusions remove every target")
	}
	sort.Slice(addresses, func(i, j int) bool { return addresses[i].Less(addresses[j]) })
	return addresses, nil
}

func exactPrefix(target string) (netip.Prefix, error) {
	if len(target) > 64 {
		return netip.Prefix{}, errors.New("discovery target is oversized")
	}
	prefix, err := netip.ParsePrefix(target)
	if err != nil {
		addr, parseErr := netip.ParseAddr(target)
		if parseErr != nil || addr.Zone() != "" || addr.Is4In6() {
			return prefix, errors.New("discovery targets and exclusions must be literal addresses or canonical CIDRs")
		}
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	if prefix != prefix.Masked() || prefix.Addr().Is4In6() {
		return prefix, errors.New("discovery CIDRs must have canonical network addresses")
	}
	return prefix, nil
}

type Probe struct {
	Protocol  string `json:"protocol"`
	Port      uint16 `json:"port,omitempty"`
	State     string `json:"state"`
	ElapsedUS int64  `json:"elapsed_us"`
}

type Observation struct {
	Address    string   `json:"address"`
	ObservedAt string   `json:"observed_at"`
	Reachable  bool     `json:"reachable"`
	Names      []string `json:"names"`
	DNSState   string   `json:"dns_state"`
	Probes     []Probe  `json:"probes"`
}

type Result struct {
	StartedAt    string        `json:"started_at"`
	CompletedAt  string        `json:"completed_at"`
	State        string        `json:"state"`
	Expected     int           `json:"expected"`
	Observed     int           `json:"observed"`
	Observations []Observation `json:"observations"`
}

// Prober makes tests exercise controlled endpoints without substituting
// fixture results for the production network implementation.
type Prober interface {
	TCP(context.Context, netip.Addr, uint16, time.Duration) Probe
	ICMP(context.Context, netip.Addr, time.Duration) Probe
}

type Scanner struct {
	Prober    Prober
	Resolver  *net.Resolver
	Authorize func(context.Context) error
	Progress  func(context.Context, int, int) error
}

func (s Scanner) Run(parent context.Context, config Config) (Result, error) {
	addresses, err := config.Addresses()
	if err != nil {
		return Result{}, err
	}
	started := time.Now().UTC()
	result := Result{StartedAt: started.Format(time.RFC3339Nano), State: "completed", Expected: len(addresses), Observations: []Observation{}}
	ctx, cancel := context.WithTimeout(parent, time.Duration(config.BudgetSeconds)*time.Second)
	defer cancel()
	prober := s.Prober
	if prober == nil {
		prober = NativeProber{}
	}
	resolver := s.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	jobs := make(chan netip.Addr)
	var mu sync.Mutex
	var denied bool
	var workers sync.WaitGroup
	timeout := time.Duration(config.TimeoutMS) * time.Millisecond
	var startMu sync.Mutex
	var lastStart time.Time
	spacing := time.Second / time.Duration(config.ProbesPerSecond)
	authorize := func() bool {
		if ctx.Err() != nil {
			return false
		}
		if s.Authorize != nil && s.Authorize(ctx) != nil {
			mu.Lock()
			denied = true
			mu.Unlock()
			cancel()
			return false
		}
		return true
	}
	// Grant starts at finite intervals across every worker and probe family.
	// Idle time cannot accumulate tokens into an outbound burst.
	startProbe := func() bool {
		startMu.Lock()
		defer startMu.Unlock()
		if !lastStart.IsZero() {
			delay := time.Until(lastStart.Add(spacing))
			if delay > 0 {
				timer := time.NewTimer(delay)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return false
				case <-timer.C:
				}
			}
		}
		if !authorize() {
			return false
		}
		lastStart = time.Now()
		return true
	}
	for i := 0; i < config.Concurrency; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for address := range jobs {
				if !authorize() {
					return
				}
				observation := Observation{Address: address.String(), Names: []string{}, DNSState: "not_requested", Probes: []Probe{}}
				for _, port := range config.Ports {
					if !startProbe() {
						break
					}
					if observation.ObservedAt == "" {
						observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
					}
					probe := prober.TCP(ctx, address, port, timeout)
					observation.Probes = append(observation.Probes, probe)
					observation.Reachable = observation.Reachable || probe.State == "connected"
				}
				if config.ICMP && startProbe() {
					if observation.ObservedAt == "" {
						observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
					}
					probe := prober.ICMP(ctx, address, timeout)
					observation.Probes = append(observation.Probes, probe)
					observation.Reachable = observation.Reachable || probe.State == "echo_reply"
				}
				if config.ReverseDNS && startProbe() {
					dnsCtx, dnsCancel := context.WithTimeout(ctx, timeout)
					names, lookupErr := resolver.LookupAddr(dnsCtx, address.String())
					dnsCancel()
					observation.DNSState = "unavailable"
					if lookupErr == nil {
						observation.DNSState = "observed"
						for _, name := range names {
							if len(name) <= 256 && !strings.ContainsAny(name, "\x00\r\n") && len(observation.Names) < 4 {
								observation.Names = append(observation.Names, name)
							}
						}
					}
				}
				if len(observation.Probes) != 0 {
					mu.Lock()
					result.Observations = append(result.Observations, observation)
					if s.Progress != nil && s.Progress(ctx, len(result.Observations), len(result.Observations)) != nil {
						denied = true
						cancel()
					}
					mu.Unlock()
				}
			}
		}()
	}
enqueue:
	for _, address := range addresses {
		select {
		case <-ctx.Done():
			break enqueue
		case jobs <- address:
		}
	}
	close(jobs)
	workers.Wait()
	if denied {
		result.State = "authorization_changed"
	} else if ctx.Err() != nil {
		result.State = "interrupted"
	}
	result.CompletedAt = time.Now().UTC().Format(time.RFC3339Nano)
	result.Observed = len(result.Observations)
	sort.Slice(result.Observations, func(i, j int) bool { return result.Observations[i].Address < result.Observations[j].Address })
	return result, nil
}

type NativeProber struct{}

func (NativeProber) TCP(ctx context.Context, address netip.Addr, port uint16, timeout time.Duration) Probe {
	started := time.Now()
	probe := Probe{Protocol: "tcp", Port: port}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address.String(), strconv.Itoa(int(port))))
	if err == nil {
		_ = conn.Close()
		probe.State = "connected"
	} else {
		probe.State = networkState(ctx, err)
	}
	probe.ElapsedUS = time.Since(started).Microseconds()
	return probe
}

func networkState(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		return "cancelled"
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return "refused"
	}
	if errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) {
		return "unreachable"
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return "timeout"
	}
	return "error"
}

// ICMP uses a native raw socket with a unique echo payload. Missing platform
// privileges are an explicit capability state; no shell/helper is invoked.
func (NativeProber) ICMP(parent context.Context, address netip.Addr, timeout time.Duration) Probe {
	started := time.Now()
	probe := Probe{Protocol: "icmp", State: "capability_unavailable"}
	if !address.Is4() {
		return probe // IPv6 raw-socket behavior needs its own qualified implementation.
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	conn, err := net.ListenPacket("ip4:icmp", "0.0.0.0")
	if err != nil {
		probe.ElapsedUS = time.Since(started).Microseconds()
		return probe
	}
	defer conn.Close()
	closed := make(chan struct{})
	defer close(closed)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-closed:
		}
	}()
	packet := make([]byte, 24)
	packet[0] = 8
	if _, err = rand.Read(packet[4:]); err != nil {
		probe.State = "error"
		return probe
	}
	binary.BigEndian.PutUint16(packet[2:4], checksum(packet))
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	_, err = conn.WriteTo(packet, &net.IPAddr{IP: net.IP(address.AsSlice())})
	if err == nil {
		buffer := make([]byte, 1500)
		for {
			var n int
			var peer net.Addr
			n, peer, err = conn.ReadFrom(buffer)
			if err != nil {
				break
			}
			body := buffer[:n]
			if n >= 20 && body[0]>>4 == 4 {
				header := int(body[0]&15) * 4
				if header > n || header < 20 {
					continue
				}
				body = body[header:]
			}
			peerIP, ok := peer.(*net.IPAddr)
			if ok && peerIP.IP.Equal(net.IP(address.AsSlice())) && len(body) >= len(packet) && body[0] == 0 && body[1] == 0 && string(body[4:len(packet)]) == string(packet[4:]) && checksum(body) == 0 {
				probe.State = "echo_reply"
				break
			}
		}
	}
	if err != nil {
		probe.State = networkState(parent, err)
		if ctx.Err() != nil && parent.Err() == nil {
			probe.State = "timeout"
		}
	}
	probe.ElapsedUS = time.Since(started).Microseconds()
	return probe
}

func checksum(packet []byte) uint16 {
	var sum uint32
	for len(packet) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(packet))
		packet = packet[2:]
	}
	if len(packet) == 1 {
		sum += uint32(packet[0]) << 8
	}
	for sum>>16 != 0 {
		sum = sum&65535 + sum>>16
	}
	return ^uint16(sum)
}

func (r Result) Validate() error {
	if r.Expected < 1 || r.Expected > MaxTargets || r.Observed != len(r.Observations) || r.Observed > r.Expected {
		return fmt.Errorf("invalid discovery result bounds")
	}
	return nil
}
