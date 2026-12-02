package snmp

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
)

func TestTransportCounter64AndUnsupportedAreExact(t *testing.T) {
	for _, v3 := range []bool{false, true} {
		for _, value := range []uint64{0, 9007199254740993, math.MaxUint64} {
			t.Run(strconv.FormatBool(v3)+"/"+strconv.FormatUint(value, 10), func(t *testing.T) {
				cfg, _ := securityAgent(t, v3, func(request securityRequest) []byte {
					if v3 && request.message.flags&msgFlagAuth == 0 {
						return encodeSecurityReply(discoverySecurityReply(request))
					}
					reply := standardSecurityReply(request)
					encoded := appendUintBER(nil, tagCounter64, value)
					_, payload, _, err := readTLV(encoded)
					if err != nil {
						t.Error(err)
						return nil
					}
					reply.vars[0].Tag, reply.vars[0].Bytes = tagCounter64, payload
					return encodeSecurityReply(reply)
				})
				client, err := Open(context.Background(), cfg, cfg.Agents[0])
				if err != nil {
					t.Fatal(err)
				}
				defer client.Close()
				response, err := client.Get(context.Background(), mustOID(securityOID))
				if err != nil || len(response.Varbinds) != 1 || response.Varbinds[0].Uint != value || response.Varbinds[0].String() != strconv.FormatUint(value, 10) {
					t.Fatalf("counter64 lost precision/value: response=%+v err=%v", response, err)
				}
			})
		}
	}
	cfg, _ := securityAgent(t, false, func(request securityRequest) []byte {
		reply := standardSecurityReply(request)
		reply.vars[0].Tag, reply.vars[0].Bytes = tagExceptionNoSuchObject, nil
		return encodeSecurityReply(reply)
	})
	client, err := Open(context.Background(), cfg, cfg.Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	response, err := client.Get(context.Background(), mustOID(securityOID))
	if err != nil || len(response.Varbinds) != 1 || response.Varbinds[0].Tag != tagExceptionNoSuchObject || response.Varbinds[0].String() != "noSuchObject" {
		t.Fatalf("unsupported became a value: %+v %v", response, err)
	}
}

func TestTransportV3TimeReportIsAuthenticatedAndBounded(t *testing.T) {
	for _, mode := range []string{"resync", "tampered", "repeated"} {
		t.Run(mode, func(t *testing.T) {
			var payloads, authorizations atomic.Int32
			cfg, requests := securityAgent(t, true, func(request securityRequest) []byte {
				if request.message.flags&msgFlagAuth == 0 {
					return encodeSecurityReply(discoverySecurityReply(request))
				}
				n := payloads.Add(1)
				reply := standardSecurityReply(request)
				reply.boots, reply.at = request.message.boots, request.message.time
				if n == 1 || mode == "repeated" {
					reply.flags, reply.kind, reply.boots, reply.at = msgFlagAuth, pduReport, 8, 4000
					reply.vars = []Varbind{{OID: mustOID("1.3.6.1.6.3.15.1.1.2.0"), Tag: tagCounter32, Bytes: []byte{1}}}
				}
				packet := encodeSecurityReply(reply)
				if mode == "tampered" {
					packet[findAuthField(packet)] ^= 1
				}
				return packet
			})
			cfg.Authorize = func(context.Context) error { authorizations.Add(1); return nil }
			client, err := Open(context.Background(), cfg, cfg.Agents[0])
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			response, err := client.Get(context.Background(), mustOID(securityOID))
			if mode == "resync" && (err != nil || len(response.Varbinds) != 1 || requests.Load() != 3) {
				t.Fatalf("authenticated time report failed: requests=%d response=%+v err=%v", requests.Load(), response, err)
			}
			if mode != "resync" && err == nil {
				t.Fatal("invalid/repeated report became an observation")
			}
			if mode == "tampered" && requests.Load() != 2 {
				t.Fatal("unauthenticated resync authorized a retry", requests.Load())
			}
			if requests.Load() > 4 || authorizations.Load() != requests.Load() {
				t.Fatalf("report retry/authority budget: requests=%d authorizations=%d", requests.Load(), authorizations.Load())
			}
		})
	}
}

func TestTransportV3PreservesSenderSaltAndClearsOwnedKeys(t *testing.T) {
	salts := make(chan uint64, 3)
	cfg, _ := securityAgent(t, true, func(request securityRequest) []byte {
		if request.message.flags&msgFlagAuth == 0 {
			return encodeSecurityReply(discoverySecurityReply(request))
		}
		salts <- binary.BigEndian.Uint64(request.message.privParam)
		return encodeSecurityReply(standardSecurityReply(request))
	})
	client, err := Open(context.Background(), cfg, cfg.Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var previous uint64
	for i := 0; i < 3; i++ {
		if _, err := client.Get(context.Background(), mustOID(securityOID)); err != nil {
			t.Fatal(err)
		}
		salt := <-salts
		if i > 0 && salt != previous+1 {
			t.Fatal("outbound inspection reset the live privacy salt counter")
		}
		previous = salt
	}
	parameters := client.runtime.SecurityParameters.(*gosnmp.UsmSecurityParameters)
	authKey, privacyKey := parameters.SecretKey, parameters.PrivacyKey
	if len(authKey) == 0 || len(privacyKey) == 0 {
		t.Fatal("positive authPriv exchange did not initialize keys")
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	for _, key := range [][]byte{authKey, privacyKey} {
		for _, b := range key {
			if b != 0 {
				t.Fatal("owned key buffer not cleared")
			}
		}
	}
	if cfg.Credentials.AuthPassphrase != "" || cfg.Credentials.PrivPassphrase != "" {
		t.Fatal("owned credential references retained")
	}
}

func TestTransportCloseCancelsAuthorizationWithoutDatagram(t *testing.T) {
	conn, cfg := authorityTestSocket(t)
	started := make(chan struct{})
	cfg.Authorize = func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }
	client, err := Open(context.Background(), cfg, cfg.Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	finished := make(chan error, 1)
	go func() { _, err := client.Get(context.Background(), mustOID(securityOID)); finished <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("authorization did not start")
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("close lost cancellation", err)
		}
	case <-time.After(time.Second):
		t.Fatal("close did not release operation")
	}
	authorityAssertNoDatagram(t, conn)
	if _, err := client.Get(context.Background(), mustOID(securityOID)); !errors.Is(err, net.ErrClosed) {
		t.Fatal("closed client admitted operation", err)
	}
}

func TestTransportRequiresLiteralApprovedAgents(t *testing.T) {
	for _, target := range []string{"localhost:161", "127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:abc", "[ff02::1]:161", "[fe80::1%lo]:161", "[::ffff:127.0.0.1]:161"} {
		_, cfg := authorityTestSocket(t)
		cfg.Agents = []string{target}
		if err := cfg.Validate(); err == nil {
			t.Errorf("unsafe/nonliteral agent accepted: %q", target)
		}
	}
}

func TestTransportConfigDoesNotSerializeSecrets(t *testing.T) {
	credentials := securityCredentials()
	cfg := Config{Community: "private-community-value", Credentials: credentials}
	for _, value := range []any{cfg, credentials} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{cfg.Community, credentials.UserName, credentials.AuthPassphrase, credentials.PrivPassphrase} {
			if strings.Contains(string(encoded), secret) {
				t.Fatal("runtime secret serialized")
			}
		}
	}
}

func TestTransportCanceledOwnerCannotStartLaterRequest(t *testing.T) {
	conn, cfg := authorityTestSocket(t)
	var authorizations atomic.Int32
	cfg.Authorize = func(context.Context) error { authorizations.Add(1); return nil }
	owner, cancel := context.WithCancel(context.Background())
	client, err := Open(owner, cfg, cfg.Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	cancel()
	if _, err := client.Get(context.Background(), mustOID(securityOID)); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled owner admitted a later operation", err)
	}
	if authorizations.Load() != 0 {
		t.Fatal("canceled owner started acquisition")
	}
	authorityAssertNoDatagram(t, conn)
}
