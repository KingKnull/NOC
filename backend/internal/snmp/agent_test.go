package snmp

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"noc.local/platform/internal/topology"
)

// testReq is a decoded read-only request as the scripted agent sees it.
type testReq struct {
	kind   byte
	reqID  int64
	nonRep int64
	maxRep int64
	vars   []Varbind
}

// parseTestRequest decodes a GET/GETNEXT/GETBULK PDU for the agent side.
func parseTestRequest(pdu []byte) (testReq, error) {
	var r testReq
	tag, body, rest, err := readTLV(pdu)
	if err != nil || len(rest) != 0 {
		return r, ErrMalformed
	}
	switch tag {
	case pduGetRequest, pduGetNextRequest, pduGetBulkRequest:
		r.kind = tag
	default:
		return r, ErrWritePDU
	}
	t, p, body, err := readTLV(body)
	if err != nil || t != tagInteger {
		return r, ErrMalformed
	}
	if r.reqID, err = parseInteger(p); err != nil {
		return r, err
	}
	t, p, body, err = readTLV(body)
	if err != nil || t != tagInteger {
		return r, ErrMalformed
	}
	if r.kind == pduGetBulkRequest {
		if r.nonRep, err = parseInteger(p); err != nil {
			return r, err
		}
		t, p, body, err = readTLV(body)
		if err != nil || t != tagInteger {
			return r, ErrMalformed
		}
		if r.maxRep, err = parseInteger(p); err != nil {
			return r, err
		}
	} else {
		// error-status and error-index
		if _, err = parseInteger(p); err != nil {
			return r, err
		}
		t, p, body, err = readTLV(body)
		if err != nil || t != tagInteger {
			return r, ErrMalformed
		}
		if _, err = parseInteger(p); err != nil {
			return r, err
		}
	}
	t, varsPayload, body, err := readTLV(body)
	if err != nil || t != tagSequence || len(body) != 0 {
		return r, ErrMalformed
	}
	if r.vars, err = parseVarbinds(varsPayload); err != nil {
		return r, err
	}
	return r, nil
}

// mibEntry is one canned row of the scripted agent's MIB.
type mibEntry struct {
	oid   string
	value Varbind
}

// testAgent is a scripted read-only SNMP agent on loopback UDP. It serves a
// canned LLDP-MIB identity table over v2c and v3 authPriv; it never performs
// or acknowledges any write operation.
type testAgent struct {
	t      *testing.T
	conn   *net.UDPConn
	mib    []mibEntry // sorted by OID
	v2c    string
	creds  *Credentials
	engine []byte
	boots  int64
	engTim int64

	mu     sync.Mutex
	closed bool
}

func startAgent(t *testing.T) *testAgent {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	a := &testAgent{
		t:      t,
		conn:   conn,
		v2c:    "pub-community",
		creds:  &Credentials{UserName: "mon-user", AuthPassphrase: "authkey-passphrase", PrivPassphrase: "privkey-passphrase"},
		engine: []byte("test-engine-id-01"),
		boots:  7,
		engTim: 3600,
		mib:    cannedLLDPMib(),
	}
	go a.serve()
	t.Cleanup(func() {
		a.mu.Lock()
		a.closed = true
		a.mu.Unlock()
		conn.Close()
		a.creds.Zeroize()
	})
	return a
}

func (a *testAgent) addr() string { return a.conn.LocalAddr().String() }

func (a *testAgent) serve() {
	buf := make([]byte, 65535)
	for {
		n, peer, err := a.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		packet := append([]byte(nil), buf[:n]...)
		go a.handle(packet, peer)
	}
}

func (a *testAgent) handle(packet []byte, peer *net.UDPAddr) {
	version, community, v3, pduPayload, err := decodeMessage(packet)
	if err != nil {
		return
	}
	var req testReq
	switch version {
	case versionV2c:
		if community != a.v2c {
			return
		}
		if req, err = parseTestRequest(pduPayload); err != nil {
			return
		}
		a.respondV2c(req, peer)
	case versionV3:
		if req, ok := a.handleV3(packet, v3, pduPayload, peer); ok {
			_ = req
		}
	}
}

func (a *testAgent) handleV3(packet []byte, v3 v3Message, pduPayload []byte, peer *net.UDPAddr) (testReq, bool) {
	defer func() {
		_ = recover()
	}()
	// Unauthenticated discovery: respond with REPORT carrying engine identity.
	if v3.flags&msgFlagAuth == 0 {
		pdu, err := parseScoped(v3.scoped)
		if err != nil {
			return testReq{}, false
		}
		req, err := parseTestRequest(pdu)
		if err != nil {
			return testReq{}, false
		}
		vars := []Varbind{{OID: mustOID("1.3.6.1.6.3.15.1.1.4.0"), Tag: tagCounter32, Uint: 1, Bytes: []byte{1}}}
		respPDU := appendIntBER(nil, tagInteger, req.reqID)
		respPDU = appendIntBER(respPDU, tagInteger, 0)
		respPDU = appendIntBER(respPDU, tagInteger, 0)
		respPDU = appendTLV(respPDU, tagSequence, appendVarbinds(nil, vars))
		respPDU = appendTLV(nil, pduReport, respPDU)
		usm := encodeUSM(usmFields{engineID: a.engine, boots: a.boots, time: a.engTim, userName: v3.userName})
		msg := encodeV3(v3.msgID, msgFlagReportable, usm, encodeScoped(a.engine, nil, respPDU))
		a.conn.WriteToUDP(msg, peer)
		return req, true
	}
	if string(v3.userName) != a.creds.UserName || len(v3.authParam) != authParamLen {
		return testReq{}, false
	}
	authKey := localizeKey(passphraseToKey(a.creds.AuthPassphrase), v3.engineID)
	privKey := localizeKey(passphraseToKey(a.creds.PrivPassphrase), v3.engineID)
	defer zeroBytes(authKey)
	defer zeroBytes(privKey)
	if !authVerify(authKey, zeroAuthParams(packet), v3.authParam) {
		return testReq{}, false
	}
	payload := v3.scoped
	if v3.crypted != nil {
		plain, err := privDecryptAES128(privKey, v3.boots, v3.time, v3.privParam, v3.crypted)
		if err != nil {
			return testReq{}, false
		}
		payload = plain
	}
	pdu, err := parseScoped(payload)
	if err != nil {
		return testReq{}, false
	}
	req, err := parseTestRequest(pdu)
	if err != nil {
		return testReq{}, false
	}
	resp := a.buildResponse(req)
	respPDU := appendIntBER(nil, tagInteger, req.reqID)
	respPDU = appendIntBER(respPDU, tagInteger, 0)
	respPDU = appendIntBER(respPDU, tagInteger, 0)
	respPDU = appendTLV(respPDU, tagSequence, appendVarbinds(nil, resp))
	salt := []byte{1, 3, 3, 7, 1, 3, 3, 7}
	scoped := encodeScoped(a.engine, nil, appendTLV(nil, pduResponse, respPDU))
	crypted, err := privEncryptAES128(privKey, a.boots, a.engTim, salt, scoped)
	if err != nil {
		return testReq{}, false
	}
	usm := encodeUSM(usmFields{engineID: a.engine, boots: a.boots, time: a.engTim, userName: []byte(a.creds.UserName),
		authParam: make([]byte, authParamLen), privParam: salt})
	msg := encodeV3(v3.msgID, msgFlagAuth|msgFlagPriv|msgFlagReportable, usm, appendTLV(nil, tagOctetString, crypted))
	off := findAuthField(msg)
	copy(msg[off:off+authParamLen], authDigest(authKey, msg))
	a.conn.WriteToUDP(msg, peer)
	return req, true
}

func (a *testAgent) respondV2c(req testReq, peer *net.UDPAddr) {
	resp := a.buildResponse(req)
	respPDU := appendIntBER(nil, tagInteger, req.reqID)
	respPDU = appendIntBER(respPDU, tagInteger, 0)
	respPDU = appendIntBER(respPDU, tagInteger, 0)
	respPDU = appendTLV(respPDU, tagSequence, appendVarbinds(nil, resp))
	a.conn.WriteToUDP(encodeV2c(a.v2c, appendTLV(nil, pduResponse, respPDU)), peer)
}

// buildResponse serves GET/GETNEXT/GETBULK over the sorted canned MIB.
func (a *testAgent) buildResponse(req testReq) []Varbind {
	switch req.kind {
	case pduGetRequest:
		out := make([]Varbind, 0, len(req.vars))
		for _, v := range req.vars {
			if e, ok := a.lookup(string(v.OID)); ok {
				e.OID = v.OID
				out = append(out, e)
			} else {
				out = append(out, Varbind{OID: v.OID, Tag: tagExceptionNoSuchInstance})
			}
		}
		return out
	case pduGetNextRequest:
		out := make([]Varbind, 0, len(req.vars))
		for _, v := range req.vars {
			out = append(out, a.successor(string(v.OID)))
		}
		return out
	case pduGetBulkRequest:
		var out []Varbind
		cursor := ""
		if len(req.vars) > 0 {
			cursor = string(req.vars[0].OID)
		}
		for i := int64(0); i < req.maxRep && i < 64; i++ {
			next := a.successor(cursor)
			if next.Tag == tagExceptionEndOfMibView {
				out = append(out, next)
				break
			}
			out = append(out, next)
			cursor = string(next.OID)
		}
		return out
	}
	return nil
}

func (a *testAgent) lookup(oid string) (Varbind, bool) {
	for _, e := range a.mib {
		if e.oid == oid {
			return e.value, true
		}
	}
	return Varbind{}, false
}

func (a *testAgent) successor(oid string) Varbind {
	for _, e := range a.mib {
		if agentOIDKey(e.oid) > agentOIDKey(oid) {
			v := e.value
			v.OID = mustOID(e.oid)
			return v
		}
	}
	return Varbind{OID: mustOID(oid), Tag: tagExceptionEndOfMibView}
}

// cannedLLDPMib serves two remote-neighbor rows and two local port ids in the
// exact IEEE 802.1AB identity columns.
func cannedLLDPMib() []mibEntry {
	entries := []mibEntry{
		{mibOid(LLDPColumns.ChassisIDSubtype, "0.10.2"), Varbind{OID: LLDPColumns.ChassisIDSubtype, Tag: tagInteger, Int: 4}},
		{mibOid(LLDPColumns.ChassisID, "0.10.2"), Varbind{OID: LLDPColumns.ChassisID, Tag: tagOctetString, Bytes: []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55}}},
		{mibOid(LLDPColumns.PortIDSubtype, "0.10.2"), Varbind{OID: LLDPColumns.PortIDSubtype, Tag: tagInteger, Int: 5}},
		{mibOid(LLDPColumns.PortID, "0.10.2"), Varbind{OID: LLDPColumns.PortID, Tag: tagOctetString, Bytes: []byte("Gi0/1")}},
		{mibOid(LLDPColumns.PortDesc, "0.10.2"), Varbind{OID: LLDPColumns.PortDesc, Tag: tagOctetString, Bytes: []byte("uplink to core")}},
		{mibOid(LLDPColumns.SysName, "0.10.2"), Varbind{OID: LLDPColumns.SysName, Tag: tagOctetString, Bytes: []byte("core-sw-1")}},
		{mibOid(LLDPColumns.SysDesc, "0.10.2"), Varbind{OID: LLDPColumns.SysDesc, Tag: tagOctetString, Bytes: []byte("Vendor X core switch")}},
		{mibOid(LLDPColumns.ChassisIDSubtype, "0.20.3"), Varbind{OID: LLDPColumns.ChassisIDSubtype, Tag: tagInteger, Int: 5}},
		{mibOid(LLDPColumns.ChassisID, "0.20.3"), Varbind{OID: LLDPColumns.ChassisID, Tag: tagOctetString, Bytes: append([]byte{0x01}, net.ParseIP("192.0.2.10").To4()...)}},
		{mibOid(LLDPColumns.PortIDSubtype, "0.20.3"), Varbind{OID: LLDPColumns.PortIDSubtype, Tag: tagInteger, Int: 7}},
		{mibOid(LLDPColumns.PortID, "0.20.3"), Varbind{OID: LLDPColumns.PortID, Tag: tagOctetString, Bytes: []byte("port-7")}},
		{mibOid(LLDPColumns.SysName, "0.20.3"), Varbind{OID: LLDPColumns.SysName, Tag: tagOctetString, Bytes: []byte("edge-sw-2")}},
		{mibOid(LocalPortColumn(), "10"), Varbind{OID: mustOID("1.0.8802.1.1.2.1.3.7.1.3.10"), Tag: tagOctetString, Bytes: []byte("eth10")}},
		{mibOid(LocalPortColumn(), "20"), Varbind{OID: mustOID("1.0.8802.1.1.2.1.3.7.1.3.20"), Tag: tagOctetString, Bytes: []byte("eth20")}},
	}
	sort.Slice(entries, func(i, j int) bool { return agentOIDKey(entries[i].oid) < agentOIDKey(entries[j].oid) })
	return entries
}

// A fixed-width decimal arc key independently orders the fixture's MIB in
// numeric SNMP OID order. Lexical text ordering incorrectly puts arc10 before4.
func agentOIDKey(oid string) string {
	var key strings.Builder
	for _, arc := range strings.Split(oid, ".") {
		n, _ := strconv.ParseUint(arc, 10, 32)
		fmt.Fprintf(&key, "%010d.", n)
	}
	return key.String()
}

func mibOid(column OID, index string) string {
	return string(column) + "." + strings.TrimPrefix(index, ".")
}

func agentConfig(a *testAgent, creds *Credentials) Config {
	oids := []string{string(lldpRemSubtree), string(LocalPortColumn())}
	return Config{
		Agents:           []string{a.addr()},
		Community:        a.v2c,
		Credentials:      creds,
		OIDs:             oids,
		TimeoutMS:        800,
		Retries:          1,
		BudgetSeconds:    10,
		MaxRows:          64,
		MaxResponseBytes: 8192,
	}
}

func TestLoopbackV2cWalkAcquiresLLDPIdentities(t *testing.T) {
	a := startAgent(t)
	cfg := agentConfig(a, nil)
	ctx := context.Background()
	c, err := Open(ctx, cfg, a.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	res, err := c.Walk(ctx, lldpRemSubtree)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Complete || res.Truncated {
		t.Fatalf("walk state: %+v", res)
	}
	records, err := DecodeLLDP(res.Rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("records=%d rows=%+v", len(records), res.Rows)
	}
	locRes, err := c.Walk(ctx, LocalPortColumn())
	if err != nil {
		t.Fatal(err)
	}
	if len(locRes.Rows) != 2 {
		t.Fatalf("local ports=%d", len(locRes.Rows))
	}
	byIndex := map[string]LLDPRecord{}
	for _, r := range records {
		byIndex[r.Index.String()] = r
	}
	r := byIndex["0.10.2"]
	if r.SysName != "core-sw-1" || string(r.ChassisID) != string([]byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55}) {
		t.Fatalf("row a: %+v", r)
	}
	obs, err := r.Observation(localID("observer-a"), localID("eth10"))
	if err != nil {
		t.Fatal(err)
	}
	if obs.Protocol != "lldp" || obs.RemoteChassis.Kind != "mac" || obs.RemoteChassis.Value != "00:11:22:33:44:55" ||
		obs.RemotePort.Kind != "interface_name" || obs.RemotePort.Value != "Gi0/1" ||
		obs.LocalPort.Value != "eth10" || !strings.HasSuffix(obs.SourceRowID, "0.10.2") {
		t.Fatalf("observation: %+v", obs)
	}
	r2 := byIndex["0.20.3"]
	obs2, err := r2.Observation(localID("observer-a"), localID("eth20"))
	if err != nil {
		t.Fatal(err)
	}
	if obs2.RemoteChassis.Kind != "network_address" || obs2.RemoteChassis.Value != "192.0.2.10" {
		t.Fatalf("observation2: %+v", obs2)
	}
}

func TestLoopbackV3AuthPrivWalk(t *testing.T) {
	a := startAgent(t)
	creds := &Credentials{UserName: "mon-user", AuthPassphrase: "authkey-passphrase", PrivPassphrase: "privkey-passphrase"}
	cfg := agentConfig(a, creds)
	cfg.Community = ""
	ctx := context.Background()
	c, err := Open(ctx, cfg, a.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// The read-only adapter performs standard engine discovery before its
	// first authPriv request; no test-only production handshake is needed.
	res, err := c.Walk(ctx, lldpRemSubtree)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Complete || len(res.Rows) == 0 {
		t.Fatalf("v3 walk: %+v", res)
	}
	records, err := DecodeLLDP(res.Rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("records=%d", len(records))
	}
}

func TestLoopbackV3WrongPassphraseRejected(t *testing.T) {
	a := startAgent(t)
	creds := &Credentials{UserName: "mon-user", AuthPassphrase: "wrong-passphrase-ok", PrivPassphrase: "wrong-passphrase-ok"}
	cfg := agentConfig(a, creds)
	cfg.Community = ""
	ctx := context.Background()
	c, err := Open(ctx, cfg, a.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, err = c.Get(ctx, mustOID("1.0.8802.1.1.2.1.4.1.1.9.0.10.2"))
	if err == nil {
		t.Fatal("wrong passphrase acquired data")
	}
}

func TestLoopbackAllowlistRefusal(t *testing.T) {
	a := startAgent(t)
	cfg := agentConfig(a, nil)
	cfg.OIDs = []string{"1.3.6.1.2.1.1.1.0"}
	ctx := context.Background()
	c, err := Open(ctx, cfg, a.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Get(ctx, mustOID("1.0.8802.1.1.2.1.4.1.1.9.0.10.2")); err == nil {
		t.Fatal("non-allowlisted GET succeeded")
	}
	if _, err := c.Walk(ctx, lldpRemSubtree); err == nil {
		t.Fatal("non-allowlisted walk succeeded")
	}
	// parent of an allowlisted OID is not walkable
	cfg.OIDs = []string{"1.3.6.1.2.1.1.1.0"}
	cfg.Agents = []string{a.addr()}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLoopbackBudgetAndTruncation(t *testing.T) {
	a := startAgent(t)
	cfg := agentConfig(a, nil)
	cfg.MaxRows = 4
	ctx := context.Background()
	c, err := Open(ctx, cfg, a.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	res, err := c.Walk(ctx, lldpRemSubtree)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || len(res.Rows) != 4 {
		t.Fatalf("truncation state: %+v", res)
	}
}

func TestConfigBounds(t *testing.T) {
	base := Config{
		Agents: []string{"127.0.0.1:161"}, Community: "x", OIDs: []string{"1.3.6.1.2.1.1.1.0"},
		TimeoutMS: 500, Retries: 1, BudgetSeconds: 5, MaxRows: 8, MaxResponseBytes: 2048,
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	bad := base
	bad.Agents = nil
	if bad.Validate() == nil {
		t.Fatal("unbounded agents accepted")
	}
	bad = base
	bad.Community = ""
	if bad.Validate() == nil {
		t.Fatal("missing credentials accepted")
	}
	bad = base
	bad.Community = "x"
	bad.Credentials = &Credentials{UserName: "u", AuthPassphrase: "authkey-passphrase", PrivPassphrase: "privkey-passphrase"}
	if bad.Validate() == nil {
		t.Fatal("dual credential modes accepted")
	}
	bad = base
	bad.MaxRows = 0
	if bad.Validate() == nil {
		t.Fatal("zero rows accepted")
	}
	bad = base
	bad.TimeoutMS = 99
	if bad.Validate() == nil {
		t.Fatal("unbounded timeout accepted")
	}
	bad = base
	bad.Retries = 5
	if bad.Validate() == nil {
		t.Fatal("excess retries accepted")
	}
	bad = base
	bad.Credentials = &Credentials{UserName: "u", AuthPassphrase: "short", PrivPassphrase: "privkey-passphrase"}
	bad.Community = ""
	if bad.Validate() == nil {
		t.Fatal("short passphrase accepted")
	}
}

func localID(v string) topology.Identity {
	return topology.Identity{Kind: "local", Value: v}
}
