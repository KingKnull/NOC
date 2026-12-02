package snmp

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func authorityTestSocket(t *testing.T) (*net.UDPConn, Config) {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, Config{
		Agents: []string{conn.LocalAddr().String()}, Community: "test-community",
		OIDs: []string{"1.3.6.1.2.1.1.1.0"}, TimeoutMS: 100,
		BudgetSeconds: 1, MaxRows: 10, MaxResponseBytes: 8192,
	}
}

func authorityAssertNoDatagram(t *testing.T, conn *net.UDPConn) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	_, _, err := conn.ReadFromUDP(make([]byte, 8192))
	var timeout net.Error
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("expected no outbound datagram, got err=%v", err)
	}
}

func TestAuthorityGateRejectsBeforeRequestOrV3Discovery(t *testing.T) {
	for _, version := range []string{"v2c", "v3"} {
		t.Run(version, func(t *testing.T) {
			conn, cfg := authorityTestSocket(t)
			if version == "v3" {
				cfg.Community = ""
				cfg.Credentials = &Credentials{UserName: "mon-user", AuthPassphrase: "authkey-passphrase", PrivPassphrase: "privkey-passphrase"}
			}
			calls := 0
			cfg.Authorize = func(context.Context) error {
				calls++
				return errors.New("private authority backend detail")
			}
			client, err := Open(context.Background(), cfg, cfg.Agents[0])
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			_, err = client.Get(context.Background(), mustOID(cfg.OIDs[0]))
			if err != ErrAuthority || calls != 1 {
				t.Fatalf("denied request must return only fixed public error: calls=%d err=%v", calls, err)
			}
			authorityAssertNoDatagram(t, conn)
		})
	}
}

func TestAuthorityGateRechecksTransportRetry(t *testing.T) {
	conn, cfg := authorityTestSocket(t)
	cfg.Retries = 1
	calls := 0
	cfg.Authorize = func(context.Context) error {
		calls++
		if calls > 1 {
			return errors.New("revoked")
		}
		return nil
	}
	client, err := Open(context.Background(), cfg, cfg.Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_, err = client.Get(context.Background(), mustOID(cfg.OIDs[0]))
	if err != ErrAuthority || calls != 2 {
		t.Fatalf("transport retry must recheck authority: calls=%d err=%v", calls, err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.ReadFromUDP(make([]byte, 8192)); err != nil {
		t.Fatal("first authorized request was not sent", err)
	}
	authorityAssertNoDatagram(t, conn)
}

func TestAuthorityGateRechecksAfterV3EngineDiscovery(t *testing.T) {
	agent := startAgent(t)
	cfg := agentConfig(agent, &Credentials{UserName: "mon-user", AuthPassphrase: "authkey-passphrase", PrivPassphrase: "privkey-passphrase"})
	cfg.Community = ""
	calls := 0
	cfg.Authorize = func(context.Context) error {
		calls++
		if calls > 1 {
			return errors.New("revoked after engine discovery")
		}
		return nil
	}
	client, err := Open(context.Background(), cfg, agent.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_, err = client.Walk(context.Background(), lldpRemSubtree)
	if err != ErrAuthority || calls != 2 {
		t.Fatalf("engine discovery must not authorize a later payload: calls=%d err=%v", calls, err)
	}
}

func TestAuthorityGateCannotSpendDeadlineThenWrite(t *testing.T) {
	conn, cfg := authorityTestSocket(t)
	cfg.Authorize = func(ctx context.Context) error {
		<-ctx.Done()
		return nil // even an erroneously successful late check cannot send
	}
	client, err := Open(context.Background(), cfg, cfg.Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err = client.Get(ctx, mustOID(cfg.OIDs[0]))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("expired authorization did not preserve deadline", err)
	}
	authorityAssertNoDatagram(t, conn)
}

func TestCanceledReadInterruptsActiveRequest(t *testing.T) {
	conn, cfg := authorityTestSocket(t)
	cfg.TimeoutMS = 5000
	client, err := Open(context.Background(), cfg, cfg.Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		_, err := client.Get(ctx, mustOID(cfg.OIDs[0]))
		finished <- err
	}()
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.ReadFromUDP(make([]byte, 8192)); err != nil {
		t.Fatal("request did not reach the real UDP socket", err)
	}
	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("canceled read returned wrong outcome", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled read waited for the five-second socket timeout")
	}
}
