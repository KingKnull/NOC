package snmp

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
)

const securityEngine = "independent-engine"
const securityOID = "1.3.6.1.2.1.1.1.0"

type securityRequest struct {
	version int
	message v3Message
	query   testReq
}

func securityCredentials() *Credentials {
	return &Credentials{UserName: "security-user", AuthPassphrase: "security-auth-key", PrivPassphrase: "security-priv-key"}
}

// The fixture uses the independent legacy codec/standard Go crypto helpers,
// not a second copy of the production library's request/response path.
func parseSecurityRequest(packet []byte) (securityRequest, error) {
	version, _, message, body, err := decodeMessage(packet)
	if err != nil {
		return securityRequest{}, err
	}
	if version == versionV3 {
		body = message.scoped
		if message.flags&msgFlagPriv != 0 {
			credentials := securityCredentials()
			auth := localizeKey(passphraseToKey(credentials.AuthPassphrase), message.engineID)
			if !authVerify(auth, zeroAuthParams(packet), message.authParam) {
				return securityRequest{}, ErrAuth
			}
			key := localizeKey(passphraseToKey(credentials.PrivPassphrase), message.engineID)
			body, err = privDecryptAES128(key, message.boots, message.time, message.privParam, message.crypted)
			if err != nil {
				return securityRequest{}, err
			}
		}
		body, err = parseScoped(body)
		if err != nil {
			return securityRequest{}, err
		}
	}
	query, err := parseTestRequest(body)
	return securityRequest{version, message, query}, err
}

type securityReply struct {
	version                                  int
	messageID, requestID, boots, at          int64
	flags, kind                              byte
	engine, user, contextEngine, contextName []byte
	vars                                     []Varbind
}

func standardSecurityReply(request securityRequest) securityReply {
	return securityReply{
		version: request.version, messageID: request.message.msgID, requestID: request.query.reqID,
		boots: 7, at: 3600, flags: msgFlagAuth | msgFlagPriv, kind: pduResponse,
		engine: []byte(securityEngine), user: []byte(securityCredentials().UserName), contextEngine: []byte(securityEngine),
		vars: []Varbind{{OID: mustOID(securityOID), Tag: tagOctetString, Bytes: []byte("observed")}},
	}
}

func discoverySecurityReply(request securityRequest) securityReply {
	reply := standardSecurityReply(request)
	reply.flags, reply.kind, reply.user = 0, pduReport, request.message.userName
	reply.vars = []Varbind{{OID: mustOID("1.3.6.1.6.3.15.1.1.4.0"), Tag: tagCounter32, Bytes: []byte{1}}}
	return reply
}

func encodeSecurityReply(reply securityReply) []byte {
	body := appendIntBER(nil, tagInteger, reply.requestID)
	body = appendIntBER(body, tagInteger, 0)
	body = appendIntBER(body, tagInteger, 0)
	body = appendTLV(body, tagSequence, appendVarbinds(nil, reply.vars))
	pdu := appendTLV(nil, reply.kind, body)
	if reply.version == versionV2c {
		community := "security-community"
		if reply.user == nil {
			community = "" // explicit downgrade variant against a v3 client
		}
		return encodeV2c(community, pdu)
	}
	scoped := encodeScoped(reply.contextEngine, reply.contextName, pdu)
	params := usmFields{engineID: reply.engine, boots: reply.boots, time: reply.at, userName: reply.user}
	if reply.flags&msgFlagPriv != 0 {
		params.privParam = []byte{1, 2, 3, 4, 5, 6, 7, 8}
		key := localizeKey(passphraseToKey(securityCredentials().PrivPassphrase), reply.engine)
		ciphertext, err := privEncryptAES128(key, reply.boots, reply.at, params.privParam, scoped)
		if err != nil {
			panic(err)
		}
		scoped = appendTLV(nil, tagOctetString, ciphertext)
	}
	if reply.flags&msgFlagAuth != 0 {
		params.authParam = make([]byte, authParamLen)
	}
	packet := encodeV3(reply.messageID, reply.flags, encodeUSM(params), scoped)
	if reply.flags&msgFlagAuth != 0 {
		key := localizeKey(passphraseToKey(securityCredentials().AuthPassphrase), reply.engine)
		copy(packet[findAuthField(packet):], authDigest(key, packet))
	}
	return packet
}

func securityAgent(t *testing.T, v3 bool, respond func(securityRequest) []byte) (Config, *atomic.Int32) {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 65535)
		for {
			n, peer, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			requests.Add(1)
			request, err := parseSecurityRequest(buf[:n])
			if err != nil {
				t.Errorf("independent fixture rejected request: %v", err)
				continue
			}
			if response := respond(request); response != nil {
				_, _ = conn.WriteToUDP(response, peer)
			}
		}
	}()
	t.Cleanup(func() { _ = conn.Close(); <-done })
	cfg := Config{Agents: []string{conn.LocalAddr().String()}, Community: "security-community", OIDs: []string{securityOID}, TimeoutMS: 100, BudgetSeconds: 1, MaxRows: 8, MaxResponseBytes: 8192}
	if v3 {
		cfg.Community, cfg.Credentials = "", securityCredentials()
	}
	return cfg, &requests
}

func TestResponseV3RequiresExactSecurityAndRequestBinding(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*securityReply)
	}{
		{"v2-downgrade", func(r *securityReply) { r.version, r.user = versionV2c, nil }},
		{"message-id", func(r *securityReply) { r.messageID++ }},
		{"request-id", func(r *securityReply) { r.requestID++ }},
		{"zero-request-id", func(r *securityReply) { r.requestID = 0 }},
		{"user", func(r *securityReply) { r.user = []byte("other-user") }},
		{"engine", func(r *securityReply) {
			r.engine, r.contextEngine = []byte("different-engine"), []byte("different-engine")
		}},
		{"context-engine", func(r *securityReply) { r.contextEngine = []byte("different-engine") }},
		{"context-name", func(r *securityReply) { r.contextName = []byte("other-context") }},
		{"privacy-downgrade", func(r *securityReply) { r.flags = msgFlagAuth }},
		{"write-pdu", func(r *securityReply) { r.kind = pduSetRequest }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _ := securityAgent(t, true, func(request securityRequest) []byte {
				if request.message.flags&msgFlagAuth == 0 {
					return encodeSecurityReply(discoverySecurityReply(request))
				}
				reply := standardSecurityReply(request)
				tc.mutate(&reply)
				return encodeSecurityReply(reply)
			})
			client, err := Open(context.Background(), cfg, cfg.Agents[0])
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if response, err := client.Get(context.Background(), mustOID(securityOID)); err == nil {
				t.Fatalf("accepted incorrectly bound response: %+v", response)
			}
		})
	}
}

func TestResponseDiscoveryRequiresExactReportBinding(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*securityReply)
	}{
		{"message-id", func(r *securityReply) { r.messageID++ }},
		{"request-id", func(r *securityReply) { r.requestID++ }},
		{"response-instead-of-report", func(r *securityReply) { r.kind = pduResponse }},
		{"wrong-report-oid", func(r *securityReply) { r.vars[0].OID = mustOID("1.3.6.1.6.3.15.1.1.1.0") }},
		{"short-engine", func(r *securityReply) { r.engine, r.contextEngine = []byte("x"), []byte("x") }},
		{"long-engine", func(r *securityReply) { r.engine = make([]byte, 33); r.contextEngine = r.engine }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, requests := securityAgent(t, true, func(request securityRequest) []byte {
				reply := standardSecurityReply(request)
				if request.message.flags&msgFlagAuth == 0 {
					reply = discoverySecurityReply(request)
					tc.mutate(&reply)
				}
				return encodeSecurityReply(reply)
			})
			client, err := Open(context.Background(), cfg, cfg.Agents[0])
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			_, err = client.Get(context.Background(), mustOID(securityOID))
			if err == nil || requests.Load() != 1 {
				t.Fatalf("invalid discovery authorized a payload: requests=%d err=%v", requests.Load(), err)
			}
		})
	}
}

func TestResponseGetOIDAndDatagramBounds(t *testing.T) {
	for _, name := range []string{"wrong-get-oid", "trailing-oversize"} {
		t.Run(name, func(t *testing.T) {
			cfg, _ := securityAgent(t, false, func(request securityRequest) []byte {
				reply := standardSecurityReply(request)
				if name == "wrong-get-oid" {
					reply.vars[0].OID = mustOID("1.3.6.1.2.1.1.5.0")
					return encodeSecurityReply(reply)
				}
				for n := 400; n < 512; n++ {
					reply.vars[0].Bytes = make([]byte, n)
					if packet := encodeSecurityReply(reply); len(packet) == 512 {
						return append(packet, 0) // valid prefix exactly fills the old read buffer
					}
				}
				t.Error("could not construct the exact datagram boundary fixture")
				return nil
			})
			cfg.MaxResponseBytes = 512
			client, err := Open(context.Background(), cfg, cfg.Agents[0])
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if _, err := client.Get(context.Background(), mustOID(securityOID)); err == nil {
				t.Fatal("accepted incorrect or oversized response")
			}
		})
	}
}

func TestResponseWalkRejectsNonIncreasingOID(t *testing.T) {
	const root = "1.3.6.1.2.1.2.2.1.2"
	cfg, _ := securityAgent(t, false, func(request securityRequest) []byte {
		reply := standardSecurityReply(request)
		reply.vars[0].OID = mustOID(root + ".1")
		return encodeSecurityReply(reply)
	})
	cfg.OIDs = []string{root}
	client, err := Open(context.Background(), cfg, cfg.Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if result, err := client.Walk(context.Background(), mustOID(root)); err == nil {
		t.Fatal(fmt.Sprintf("non-progressing walk accepted: %+v", result))
	}
}
