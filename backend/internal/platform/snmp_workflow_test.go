package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/topology"
)

// --- minimal self-contained SNMPv2c test agent (loopback UDP only) ---

// tlv encodes one BER element. Content MUST be appended after the length
// octets; a length-only encoding leaves the agent unable to respond.
func tlv(tag byte, content []byte) []byte {
	out := []byte{tag}
	n := len(content)
	switch {
	case n < 128:
		out = append(out, byte(n))
	case n < 256:
		out = append(out, 0x81, byte(n))
	default:
		out = append(out, 0x82, byte(n>>8), byte(n))
	}
	return append(out, content...)
}

func miniEncodeInt(v int64) []byte {
	if v == 0 {
		return []byte{0}
	}
	var b []byte
	for x := v; ; x >>= 8 {
		b = append([]byte{byte(x)}, b...)
		if v >= 0 && x>>8 == 0 && b[0]&0x80 == 0 {
			break
		}
		if v < 0 && x>>8 == -1 && b[0]&0x80 != 0 {
			break
		}
	}
	return b
}

func miniEncodeOID(oid string) []byte {
	parts := strings.Split(oid, ".")
	first, _ := strconv.Atoi(parts[0])
	second, _ := strconv.Atoi(parts[1])
	content := []byte{byte(first*40 + second)}
	for _, p := range parts[2:] {
		v, _ := strconv.Atoi(p)
		var arcs []byte
		for {
			arcs = append([]byte{byte(v & 0x7f)}, arcs...)
			v >>= 7
			if v == 0 {
				break
			}
		}
		for i := 0; i < len(arcs)-1; i++ {
			arcs[i] |= 0x80
		}
		content = append(content, arcs...)
	}
	return content
}

// miniParse decodes one BER element: tag, content and the remainder.
func miniParse(data []byte) (byte, []byte, []byte, error) {
	if len(data) < 2 {
		return 0, nil, nil, fmt.Errorf("truncated tlv")
	}
	tag := data[0]
	length := int(data[1])
	offset := 2
	if data[1]&0x80 != 0 {
		n := int(data[1] & 0x7f)
		if n == 0 || n > 2 || len(data) < 2+n {
			return 0, nil, nil, fmt.Errorf("bad length")
		}
		length = 0
		for i := 0; i < n; i++ {
			length = length<<8 | int(data[2+i])
		}
		offset = 2 + n
	}
	if len(data) < offset+length {
		return 0, nil, nil, fmt.Errorf("truncated content")
	}
	return tag, data[offset : offset+length], data[offset+length:], nil
}

func miniParseOID(content []byte) string {
	if len(content) == 0 {
		return ""
	}
	out := []string{strconv.Itoa(int(content[0]) / 40), strconv.Itoa(int(content[0]) % 40)}
	value := 0
	for _, b := range content[1:] {
		value = value<<7 | int(b&0x7f)
		if b&0x80 == 0 {
			out = append(out, strconv.Itoa(value))
			value = 0
		}
	}
	return strings.Join(out, ".")
}

func compareOID(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		av, bv := 0, 0
		if i < len(as) {
			av, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			bv, _ = strconv.Atoi(bs[i])
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return 0
}

type miniEntry struct {
	oid   string
	tag   byte
	num   int64
	bytes []byte
}

// miniAgent serves a canned LLDP identity table over read-only v2c UDP.
type miniAgent struct {
	conn          *net.UDPConn
	community     string
	mib           []miniEntry
	beforeRequest func()
}

// startMiniAgent serves two remote neighbor rows and two local port ids in
// the exact IEEE 802.1AB identity columns. Loc-only rows are not neighbors.
func startMiniAgent(t *testing.T, community string) *miniAgent {
	return startMiniAgentWithHook(t, community, nil)
}

func startMiniAgentWithHook(t *testing.T, community string, beforeRequest func()) *miniAgent {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	locCol := "1.0.8802.1.1.2.1.3.7.1.3"
	a := &miniAgent{conn: conn, community: community, beforeRequest: beforeRequest, mib: []miniEntry{
		{"1.0.8802.1.1.2.1.4.1.1.4.0.10.2", 0x02, 4, nil},
		{"1.0.8802.1.1.2.1.4.1.1.5.0.10.2", 0x04, 0, []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55}},
		{"1.0.8802.1.1.2.1.4.1.1.6.0.10.2", 0x02, 5, nil},
		{"1.0.8802.1.1.2.1.4.1.1.7.0.10.2", 0x04, 0, []byte("Gi0/1")},
		{"1.0.8802.1.1.2.1.4.1.1.8.0.10.2", 0x04, 0, []byte("uplink to core")},
		{"1.0.8802.1.1.2.1.4.1.1.9.0.10.2", 0x04, 0, []byte("core-sw-1")},
		{"1.0.8802.1.1.2.1.4.1.1.10.0.10.2", 0x04, 0, []byte("Vendor X core switch")},
		{"1.0.8802.1.1.2.1.4.1.1.4.0.20.3", 0x02, 5, nil},
		{"1.0.8802.1.1.2.1.4.1.1.5.0.20.3", 0x04, 0, append([]byte{0x01}, net.ParseIP("192.0.2.10").To4()...)},
		{"1.0.8802.1.1.2.1.4.1.1.6.0.20.3", 0x02, 7, nil},
		{"1.0.8802.1.1.2.1.4.1.1.7.0.20.3", 0x04, 0, []byte("Eth1/2")},
		{"1.0.8802.1.1.2.1.4.1.1.9.0.20.3", 0x04, 0, []byte("edge-sw-2")},
		{locCol + ".10", 0x04, 0, []byte("Eth10")},
		{locCol + ".20", 0x04, 0, []byte("Eth20")},
	}}
	sort.Slice(a.mib, func(i, j int) bool { return compareOID(a.mib[i].oid, a.mib[j].oid) < 0 })
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.serve()
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-done
	})
	return a
}

func (a *miniAgent) addr() string { return a.conn.LocalAddr().String() }

func (a *miniAgent) serve() {
	buf := make([]byte, 65535)
	for {
		n, peer, err := a.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if a.beforeRequest != nil {
			a.beforeRequest()
		}
		a.handle(buf[:n], peer)
	}
}

func (a *miniAgent) handle(packet []byte, peer *net.UDPAddr) {
	tag, content, rest, err := miniParse(packet)
	if err != nil || tag != 0x30 || len(rest) != 0 {
		return
	}
	var version int64
	var community string
	var pduTag byte
	var pdu []byte
	for len(content) > 0 {
		var t byte
		var c, r []byte
		t, c, r, err = miniParse(content)
		if err != nil {
			return
		}
		content = r
		switch {
		case t == 0x02:
			for _, b := range c {
				version = version<<8 | int64(b)
			}
		case t == 0x04:
			community = string(c)
		case t == 0xa0 || t == 0xa1 || t == 0xa5:
			pduTag, pdu = t, c
		}
	}
	if version != 1 || community != a.community || pdu == nil {
		return // silently drop: wrong community never reveals state
	}
	var reqID, maxRep int64
	var cursor string
	field := 0
	varBindStart := -1
	for len(pdu) > 0 {
		var t byte
		var c, r []byte
		t, c, r, err = miniParse(pdu)
		if err != nil {
			return
		}
		pdu = r
		if t == 0x02 {
			var v int64
			for _, b := range c {
				v = v<<8 | int64(b)
			}
			switch field {
			case 0:
				reqID = v
			case 2:
				maxRep = v
			}
			field++
			continue
		}
		if t == 0x30 {
			varBindStart = 0
			// first varbind's OID is the cursor
			for len(c) > 0 {
				var vt byte
				var vc, vr []byte
				vt, vc, vr, err = miniParse(c)
				if err != nil {
					return
				}
				c = vr
				if vt != 0x30 {
					continue
				}
				for len(vc) > 0 {
					var it byte
					var ic, ir []byte
					it, ic, ir, err = miniParse(vc)
					if err != nil {
						return
					}
					vc = ir
					if it == 0x06 {
						cursor = miniParseOID(ic)
					}
				}
				break
			}
		}
	}
	_ = varBindStart
	if pduTag == 0xa5 && maxRep > 16 {
		maxRep = 16
	}
	repetitions := int64(1)
	if pduTag == 0xa5 {
		repetitions = maxRep
	}
	varbinds := []byte{}
	next := cursor
	for i := int64(0); i < repetitions; i++ {
		entry, ok := a.successor(next)
		if !ok {
			varbinds = append(varbinds, tlv(0x30, append(tlv(0x06, miniEncodeOID(next)), tlv(0x82, nil)...))...)
			break
		}
		var value []byte
		if entry.tag == 0x02 {
			value = tlv(0x02, miniEncodeInt(entry.num))
		} else {
			value = tlv(0x04, entry.bytes)
		}
		varbinds = append(varbinds, tlv(0x30, append(tlv(0x06, miniEncodeOID(entry.oid)), value...))...)
		next = entry.oid
	}
	pduOut := tlv(0x02, miniEncodeInt(reqID))
	pduOut = append(pduOut, tlv(0x02, miniEncodeInt(0))...)
	pduOut = append(pduOut, tlv(0x02, miniEncodeInt(0))...)
	pduOut = append(pduOut, tlv(0x30, varbinds)...)
	body := tlv(0x02, miniEncodeInt(1))
	body = append(body, tlv(0x04, []byte(community))...)
	body = append(body, tlv(0xa2, pduOut)...)
	a.conn.WriteToUDP(tlv(0x30, body), peer)
}

func (a *miniAgent) successor(oid string) (miniEntry, bool) {
	for _, e := range a.mib {
		if compareOID(e.oid, oid) > 0 {
			return e, true
		}
	}
	return miniEntry{}, false
}

// --- workflow tests ---

const snmpTestGrant = `"revision":"r1","grants":[{"workspace_id":"` + CoreWorkspace + `","site":"Tripoli DC","targets":["192.0.2.10:161","192.0.2.11:161","192.0.2.12:161"]}]`

const snmpTestSecrets = `{"test-v2c":{"kind":"v2c","community":"community-secret-99",` + snmpTestGrant + `},"test-v3":{"kind":"v3-authPriv","user_name":"mon-user","auth_passphrase":"auth-secret-99","priv_passphrase":"priv-secret-99",` + snmpTestGrant + `}}`

func snmpEnv(t *testing.T) {
	t.Helper()
	t.Setenv("NOC_SNMP_CREDENTIALS", snmpTestSecrets)
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", "")
}

func snmpPlanBody(profile Object, targets []string, ref string, maxRows int) Object {
	return Object{"name": "Approved LLDP scope", "site": "Tripoli DC", "reason": "Test-only bounded neighbor acquisition", "validity_minutes": 60,
		"config": Object{"schema_version": 1, "tables": []string{"lldp"}, "targets": targets, "credential_ref": ref, "credential_revision": "r1", "connector_id": Str(profile, "connector_id"), "profile_hash": Str(profile, "profile_hash"), "timeout_ms": 2500, "retries": 1, "budget_seconds": 30, "max_rows": maxRows, "max_response_bytes": 8192}}
}

func snmpNoSecrets(t *testing.T, label, body string) {
	t.Helper()
	for _, secret := range []string{"community-secret-99", "auth-secret-99", "priv-secret-99"} {
		if strings.Contains(body, secret) {
			t.Fatalf("%s leaked provisioned secret material", label)
		}
	}
}

func snmpFakeRow(agent string) topology.Observation {
	ttl, age := 120, 0
	return topology.Observation{SourceRowID: "snmp-lldp-0.10.2-" + agent, Protocol: "lldp",
		LocalChassis:  topology.Identity{Kind: "local", Value: "observer-a"},
		LocalPort:     topology.Identity{Kind: "interface_name", Value: "Eth10"},
		RemoteChassis: topology.Identity{Kind: "mac", Value: "00:11:22:33:44:55"},
		RemotePort:    topology.Identity{Kind: "interface_name", Value: agent},
		TTLSeconds:    &ttl, AgeSeconds: &age}
}

func snmpObject(t *testing.T, v any) Object {
	t.Helper()
	var o Object
	if err := json.Unmarshal(Marshal(v), &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func snmpGraphTotal(t *testing.T, f *topologyFixture) int {
	t.Helper()
	g := f.graph(t, "")
	return int(Num(g, "total"))
}

func snmpCounts(t *testing.T, f *topologyFixture) (int, int) {
	t.Helper()
	var batches, links int
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		b, e := tx.topologyRows(context.Background(), "topology_neighbor_batches")
		l, e2 := tx.topologyRows(context.Background(), "topology_neighbor_links")
		batches, links = len(b), len(l)
		if e != nil {
			return e
		}
		return e2
	}); e != nil {
		t.Fatal(e)
	}
	return batches, links
}

func TestSNMPWorkflowGovernanceSecretExclusionAndPublication(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	for _, body := range []struct{ name, raw string }{
		{"bad-ref", `{"name":"x","site":"Tripoli DC","reason":"r","validity_minutes":60,"config":{"schema_version":1,"targets":["192.0.2.10:161"],"credential_ref":"UNKNOWN","connector_id":"` + f.connector + `","profile_hash":"` + Str(f.Profile, "profile_hash") + `","timeout_ms":2500,"retries":1,"budget_seconds":30,"max_rows":100,"max_response_bytes":8192}}`},
		{"hostname", `{"name":"x","site":"Tripoli DC","reason":"r","validity_minutes":60,"config":{"schema_version":1,"targets":["router.example.com:161"],"credential_ref":"test-v2c","connector_id":"` + f.connector + `","profile_hash":"` + Str(f.Profile, "profile_hash") + `","timeout_ms":2500,"retries":1,"budget_seconds":30,"max_rows":100,"max_response_bytes":8192}}`},
		{"secret-in-config", `{"name":"x","site":"Tripoli DC","reason":"r","validity_minutes":60,"config":{"schema_version":1,"targets":["192.0.2.10:161"],"credential_ref":"test-v2c","community":"community-secret-99","connector_id":"` + f.connector + `","profile_hash":"` + Str(f.Profile, "profile_hash") + `","timeout_ms":2500,"retries":1,"budget_seconds":30,"max_rows":100,"max_response_bytes":8192}}`},
	} {
		var o Object
		if err := json.Unmarshal([]byte(body.raw), &o); err != nil {
			t.Fatal(err)
		}
		r := f.keyed(base+"/plans", o, 0, "bad-"+body.name)
		if r.Code != 400 {
			t.Fatalf("%s: want 400 got %d %s", body.name, r.Code, r.Body.String())
		}
		snmpNoSecrets(t, body.name, r.Body.String())
	}
	// Provisioned references and kinds only.
	r := f.do("GET", base+"/credentials", nil, 0, true)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "test-v2c") || !strings.Contains(r.Body.String(), "v3-authPriv") {
		t.Fatal(r.Code, r.Body.String())
	}
	snmpNoSecrets(t, "credentials", r.Body.String())

	planBody := snmpPlanBody(f.Profile, []string{"192.0.2.10:161"}, "test-v2c", 100)
	r = f.keyed(base+"/plans", planBody, 0, "propose-1")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	snmpNoSecrets(t, "propose", r.Body.String())
	plan := decodeObject(t, r)
	if Str(plan, "state") != "proposed" || Str(plan, "credential_kind") != "v2c" {
		t.Fatal(plan)
	}
	// Self-approval is refused.
	approver := f.user.ID
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "self"}, Num(plan, "version"), true)
	if r.Code != 403 {
		t.Fatal("self approve", r.Code, r.Body.String())
	}
	// Pre-approval run is refused.
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "early"}, Num(plan, "version"), "run-early")
	if r.Code != 412 {
		t.Fatal("pre-approval run", r.Code, r.Body.String())
	}
	// Tampered If-Match is refused.
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "stale"}, Num(plan, "version")+99, true)
	restore()
	if r.Code != 412 {
		t.Fatal("tampered version", r.Code, r.Body.String())
	}
	// Independent approval.
	restore = f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent exact scope approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	if Str(plan, "state") != "approved" || Str(plan, "approved_by") == approver {
		t.Fatal(plan)
	}

	// Fake-collector run: one row, one governed batch.
	f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
		return snmpCollection{StartedAt: time.Now().UTC(), CompletedAt: time.Now().UTC(), LocalChassis: rc.LocalChassis,
			Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 1, Observed: []topology.Observation{snmpFakeRow("Gi0/1")}}}}
	}
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "bounded collection"}, Num(plan, "version"), "run-1")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	snmpNoSecrets(t, "run", r.Body.String())
	run := decodeObject(t, r)
	result := snmpObject(t, run["result"])
	if Str(run, "state") != "completed" || Num(result, "rows_acquired") != 1 || Num(result, "rows_published") != 1 || result["batch"] == nil {
		t.Fatal(run)
	}
	if batches, links := snmpCounts(t, f); batches != 1 || links != 1 {
		t.Fatal("batch retention", batches, links)
	}
	if total := snmpGraphTotal(t, f); total != 1 {
		t.Fatal("graph publication", total)
	}
	// Idempotent replay returns the original retained run.
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "bounded collection"}, Num(plan, "version"), "run-1")
	if r.Code != 200 || Str(decodeObject(t, r), "id") != Str(run, "id") {
		t.Fatal("idempotent replay", r.Code, r.Body.String())
	}
	// Revocation blocks further runs.
	detail := decodeObject(t, f.do("GET", base+"/plans/"+Str(plan, "id"), nil, 0, true))
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/revoke", Object{"reason": "test revocation"}, Num(snmpObject(t, detail["plan"]), "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "post revoke"}, Num(decodeObject(t, r), "version"), "run-after-revoke")
	if r.Code != 412 {
		t.Fatal("post-revoke run", r.Code, r.Body.String())
	}
	// Audit/change carry no secret material.
	if e := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, table := range []string{"audit", "changes", "snmp_plans", "snmp_runs"} {
			rows, err := tx.All(context.Background(), table)
			if err != nil {
				continue
			}
			for _, row := range rows {
				snmpNoSecrets(t, "store-"+table, string(Marshal(row)))
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestSNMPWorkflowMidRunRevokeSuppressesAdmissionAndTruncationBoundsRows(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	planBody := snmpPlanBody(f.Profile, []string{"192.0.2.11:161"}, "test-v2c", 100)
	r := f.keyed(base+"/plans", planBody, 0, "propose-revoke")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan := decodeObject(t, r)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	// The collector revokes the plan mid-run. The run creation bumped the
	// plan version, so the closure re-fetches the plan before If-Match.
	f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
		current := decodeObject(t, f.do("GET", base+"/plans/"+Str(plan, "id"), nil, 0, true))
		version := Num(snmpObject(t, current["plan"]), "version")
		if rr := f.do("POST", base+"/plans/"+Str(plan, "id")+"/revoke", Object{"reason": "mid-run revocation"}, version, true); rr.Code != 200 {
			t.Errorf("mid-run revoke: %d %s", rr.Code, rr.Body.String())
		}
		return snmpCollection{StartedAt: time.Now().UTC(), CompletedAt: time.Now().UTC(), LocalChassis: rc.LocalChassis,
			Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 1, Observed: []topology.Observation{snmpFakeRow("Gi0/9")}}}}
	}
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "collection under revocation"}, Num(plan, "version"), "run-mid")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	result := snmpObject(t, run["result"])
	if Str(run, "state") != "authorization_changed" || Num(result, "rows_published") != 0 || result["batch"] != nil {
		t.Fatal(run)
	}
	if batches, links := snmpCounts(t, f); batches != 0 || links != 0 {
		t.Fatal("revoked run admitted rows", batches, links)
	}
	if total := snmpGraphTotal(t, f); total != 0 {
		t.Fatal("revoked run published graph rows", total)
	}

	// Truncation: plan MaxRows=2, collector returns four rows.
	planBody = snmpPlanBody(f.Profile, []string{"192.0.2.12:161"}, "test-v2c", 2)
	r = f.keyed(base+"/plans", planBody, 0, "propose-trunc")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	restore = f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
		rows := []topology.Observation{}
		for i := 0; i < 4; i++ {
			rows = append(rows, snmpFakeRow(fmt.Sprintf("Gi0/%d", i)))
		}
		return snmpCollection{StartedAt: time.Now().UTC(), CompletedAt: time.Now().UTC(), LocalChassis: rc.LocalChassis,
			Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 4, Observed: rows}}}
	}
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "bounded truncation"}, Num(plan, "version"), "run-trunc")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	run = decodeObject(t, r)
	result = snmpObject(t, run["result"])
	if Str(run, "state") != "completed_truncated" || Num(result, "rows_expected") != 4 || Num(result, "rows_acquired") != 2 || Num(result, "rows_published") != 2 || Str(result, "truncation_reason") != "max_rows" {
		t.Fatal(run)
	}
	agents := result["agents"].([]interface{})
	if len(agents) != 1 || Num(snmpObject(t, agents[0]), "rows") != 2 {
		t.Fatal(result)
	}
}

func TestSNMPLoopbackRealEnginePublishesSourcedRows(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	community := "community-secret-99"
	agent := startMiniAgent(t, community)
	snmpPermitFixtureTargets(f, []string{agent.addr()})
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	planBody := snmpPlanBody(f.Profile, []string{agent.addr()}, "test-v2c", 100)
	r := f.keyed(base+"/plans", planBody, 0, "propose-loop")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan := decodeObject(t, r)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "loopback engine collection"}, Num(plan, "version"), "run-loop")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	snmpNoSecrets(t, "loopback run", r.Body.String())
	run := decodeObject(t, r)
	result := snmpObject(t, run["result"])
	if Str(run, "state") != "completed" || Num(result, "rows_acquired") != 2 || Num(result, "rows_published") != 2 {
		t.Fatal(run)
	}
	agents := result["agents"].([]interface{})
	if len(agents) != 1 || Num(snmpObject(t, agents[0]), "rows") != 2 || Str(snmpObject(t, agents[0]), "state") != "collected" {
		t.Fatal(result)
	}
	if total := snmpGraphTotal(t, f); total != 2 {
		t.Fatal("loopback graph rows", total)
	}
	g := f.graph(t, "")
	body := string(Marshal(g))
	for _, identity := range []string{"00:11:22:33:44:55", "192.0.2.10", "Gi0/1", "Eth1/2"} {
		if !strings.Contains(body, identity) {
			t.Fatalf("published rows lost sourced identity %s", identity)
		}
	}
	if strings.Contains(body, "core-sw-1") {
		t.Fatal("sysname invented into the neighbor contract")
	}
}

func TestSNMPSecretBoundsRefuseInvalidProvisioning(t *testing.T) {
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", "")
	for label, raw := range map[string]string{
		"empty-ref":      `{"":{"kind":"v2c","community":"community-secret-99"}}`,
		"upper-ref":      `{"Bad.Ref":{"kind":"v2c","community":"community-secret-99"}}`,
		"short-secret":   `{"r1":{"kind":"v2c","community":"short"}}`,
		"crlf-secret":    "{\"r1\":{\"kind\":\"v2c\",\"community\":\"community-secret-99\\nsecond\"}}",
		"unknown-key":    `{"r1":{"kind":"v2c","community":"community-secret-99","password":"community-secret-99"}}`,
		"unknown-kind":   `{"r1":{"kind":"v1","community":"community-secret-99"}}`,
		"missing-secret": `{"r1":{"kind":"v2c"}}`,
	} {
		if _, err := parseSNMPSecrets(raw); err == nil {
			t.Fatalf("%s accepted", label)
		}
	}
	big := []string{}
	for i := 0; i < 17; i++ {
		big = append(big, fmt.Sprintf(`"ref%d":{"kind":"v2c","community":"community-secret-99"}`, i))
	}
	if _, err := parseSNMPSecrets("{" + strings.Join(big, ",") + "}"); err == nil {
		t.Fatal("credential cap accepted")
	}
	secrets, err := parseSNMPSecrets(snmpTestSecrets)
	if err != nil || len(secrets) != 2 {
		t.Fatal(err, secrets)
	}
	copy, ok := secrets.workingCopy("test-v3")
	if !ok || copy.Credentials == nil {
		t.Fatal("working copy missing")
	}
	copy.zero()
	if copy.Credentials != nil || copy.Community != "" {
		t.Fatal("working copy not zeroized")
	}
}

func snmpFakeEndpoint(table, key, network, mac string, ifIndex uint32, ifName string) snmpEndpointRow {
	return snmpEndpointRow{Table: table, SourceRowID: "snmp-" + table + "-" + key, IfIndex: ifIndex, IfName: ifName, Network: network, Physical: mac}
}

func TestSNMPWorkflowEndpointTablesPublishBindingsWithoutNeighborInvention(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	planBody := snmpPlanBody(f.Profile, []string{"192.0.2.10:161"}, "test-v2c", 100)
	planBody["name"] = "Approved endpoint scope"
	cfg := snmpObject(t, planBody["config"])
	cfg["tables"] = []string{"arp", "fdb"}
	planBody["config"] = cfg
	r := f.keyed(base+"/plans", planBody, 0, "endpoint-propose")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan := decodeObject(t, r)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
		if len(rc.Tables) != 2 || rc.Tables[0] != "arp" || rc.Tables[1] != "fdb" {
			t.Errorf("run config tables %v", rc.Tables)
		}
		rows := []snmpEndpointRow{
			snmpFakeEndpoint("arp", "10.1.192.0.2.1", "192.0.2.1", "00:11:22:33:44:55", 10, "Gi0/1"),
			snmpFakeEndpoint("arp", "11.1.192.0.2.1", "192.0.2.1", "00:11:22:33:44:55", 11, "Gi0/2"),
			snmpFakeEndpoint("fdb", "0.17.34.51.68.85", "", "00:11:22:33:44:55", 3, "Gi0/3"),
		}
		return snmpCollection{StartedAt: time.Now().UTC(), CompletedAt: time.Now().UTC(), LocalChassis: rc.LocalChassis,
			Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 3, Endpoints: rows}}}
	}
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "endpoint collection"}, Num(plan, "version"), "run-endpoints")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	run := decodeObject(t, r)
	snmpNoSecrets(t, "endpoint-run", r.Body.String())
	result := snmpObject(t, run["result"])
	if Str(run, "state") != "completed" || Num(result, "rows_acquired") != 3 || Num(result, "rows_published") != 3 || Num(result, "endpoint_rows") != 3 || result["batch"] != nil {
		t.Fatal(run)
	}
	if batches, links := snmpCounts(t, f); batches != 0 || links != 0 {
		t.Fatal("endpoint rows invented neighbor rows", batches, links)
	}
	if total := snmpGraphTotal(t, f); total != 0 {
		t.Fatal("endpoint rows invented graph rows", total)
	}
	r = f.do("GET", base+"/runs/"+Str(run, "id")+"/endpoints", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	snmpNoSecrets(t, "endpoint-evidence", r.Body.String())
	evidence := decodeObject(t, r)
	items, ok := evidence["items"].([]interface{})
	if !ok || len(items) != 3 {
		t.Fatal(evidence)
	}
	seen := map[string]bool{}
	bound := 0
	for _, raw := range items {
		row := snmpObject(t, raw)
		if Str(row, "run_id") != Str(run, "id") || Str(row, "plan_id") != Str(plan, "id") || Str(row, "profile_hash") != Str(plan, "profile_hash") || Str(row, "config_hash") != Str(plan, "config_hash") || Str(row, "phys_address") != "00:11:22:33:44:55" {
			t.Fatal(row)
		}
		if seen[Str(row, "source_row_id")] {
			t.Fatal("duplicate source row", row)
		}
		seen[Str(row, "source_row_id")] = true
		if Str(row, "if_name") != "" {
			bound++
		}
		if row["observed_at"] == nil {
			t.Fatal("missing observed_at", row)
		}
	}
	if bound != 3 {
		t.Fatal("interface binding missing", items)
	}
	if r = f.do("GET", base+"/runs/"+Str(run, "id")+"/endpoints?fresh_seconds=86400", nil, 0, true); r.Code != 200 || len(snmpObject(t, decodeObject(t, r))["items"].([]interface{})) != 3 {
		t.Fatal("freshness filter dropped fresh rows", r.Body.String())
	}
	for _, bad := range []string{"fresh_seconds=0", "fresh_seconds=86401", "fresh_seconds=x"} {
		if r = f.do("GET", base+"/runs/"+Str(run, "id")+"/endpoints?"+bad, nil, 0, true); r.Code != 400 {
			t.Fatal(bad, r.Code, r.Body.String())
		}
	}
}

func TestSNMPWorkflowEndpointCandidatesJoinAgesAndPreserveAmbiguity(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	planBody := snmpPlanBody(f.Profile, []string{"192.0.2.10:161", "192.0.2.11:161"}, "test-v2c", 100)
	planBody["name"] = "Approved endpoint reconciliation scope"
	cfg := snmpObject(t, planBody["config"])
	cfg["tables"] = []string{"arp", "fdb"}
	planBody["config"] = cfg
	r := f.keyed(base+"/plans", planBody, 0, "cand-propose")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan := decodeObject(t, r)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	mac := "00:11:22:33:44:55"
	staleMac := "00:11:22:33:44:66"
	run := 0
	f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
		run++
		started, completed := time.Now().UTC(), time.Now().UTC()
		if run == 2 {
			// Backdated collection: its rows must age to stale presence and
			// can never establish live presence.
			completed = time.Now().UTC().Add(-48 * time.Hour)
			started = completed.Add(-time.Second)
			return snmpCollection{StartedAt: started, CompletedAt: completed, LocalChassis: rc.LocalChassis,
				Agents: []snmpAgentResult{
					{Agent: rc.Targets[0], State: "collected", Found: 1, Endpoints: []snmpEndpointRow{
						snmpFakeEndpoint("arp", "k4", "192.0.2.9", staleMac, 5, "Gi0/5"),
					}},
					{Agent: rc.Targets[1], State: "collected"},
				}}
		}
		return snmpCollection{StartedAt: started, CompletedAt: completed, LocalChassis: rc.LocalChassis,
			Agents: []snmpAgentResult{
				{Agent: rc.Targets[0], State: "collected", Found: 3, Endpoints: []snmpEndpointRow{
					snmpFakeEndpoint("arp", "k1", "192.0.2.1", mac, 10, "Gi0/1"),
					snmpFakeEndpoint("fdb", "k2", "", mac, 10, "Gi0/1"),
					snmpFakeEndpoint("arp", "k3", "192.0.2.1", mac, 11, "Gi0/2"),
				}},
				// Same source row key in the other agent's table namespace:
				// both rows are distinct evidence and must both survive.
				{Agent: rc.Targets[1], State: "collected", Found: 1, Endpoints: []snmpEndpointRow{
					snmpFakeEndpoint("arp", "k1", "192.0.2.1", mac, 10, "Gi0/1"),
				}},
			}}
	}
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "endpoint collection"}, Num(plan, "version"), "run-cand-1")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	first := decodeObject(t, r)
	result := snmpObject(t, first["result"])
	if Num(result, "rows_acquired") != 4 || Num(result, "endpoint_rows") != 4 || result["batch"] != nil {
		t.Fatal(first)
	}
	if batches, links := snmpCounts(t, f); batches != 0 || links != 0 {
		t.Fatal("endpoint rows invented neighbor rows", batches, links)
	}
	if r = f.do("GET", base+"/plans/"+Str(plan, "id"), nil, 0, true); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = snmpObject(t, decodeObject(t, r)["plan"])
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "aged endpoint collection"}, Num(plan, "version"), "run-cand-2")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	second := decodeObject(t, r)
	// Colliding source row ids across agents both survive as evidence.
	r = f.do("GET", base+"/runs/"+Str(first, "id")+"/endpoints", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	evidence := decodeObject(t, r)
	items := evidence["items"].([]interface{})
	if len(items) != 4 {
		t.Fatal(evidence)
	}
	pairs := map[string]bool{}
	k1Rows := 0
	for _, raw := range items {
		row := snmpObject(t, raw)
		pair := Str(row, "agent") + "/" + Str(row, "source_row_id")
		if pairs[pair] {
			t.Fatal("duplicate (agent, source row) pair", row)
		}
		pairs[pair] = true
		if Str(row, "source_row_id") == "snmp-arp-k1" {
			k1Rows++
		}
	}
	if k1Rows != 2 {
		t.Fatal("colliding source rows across agents must both be retained", items)
	}
	// The reconciliation join: per-agent binding identity, shared ambiguity
	// group, aging that never lets stale evidence claim recent presence.
	r = f.do("GET", base+"/endpoint-candidates", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	snmpNoSecrets(t, "endpoint-candidates", r.Body.String())
	candidates := decodeObject(t, r)
	if Str(candidates, "workspace_id") != CoreWorkspace || Num(candidates, "limit") != 100 {
		t.Fatal(candidates)
	}
	cands := candidates["items"].([]interface{})
	if len(cands) != 4 {
		t.Fatal(candidates)
	}
	joined, split, aged := false, false, false
	for _, raw := range cands {
		cand := snmpObject(t, raw)
		if Str(cand, "presence") != "recent" && Str(cand, "presence") != "stale" {
			t.Fatal(cand)
		}
		if Str(cand, "ambiguity_group") == mac && Str(cand, "presence") != "recent" {
			t.Fatal("fresh evidence must classify recent", cand)
		}
		if Str(cand, "phys_address") == staleMac || Str(cand, "physical") == staleMac {
			if Str(cand, "presence") != "stale" {
				t.Fatal("stale evidence must never classify recent presence", cand)
			}
			aged = true
		}
		if Str(cand, "ambiguity_group") == mac {
			sources := cand["table_sources"].([]interface{})
			evidenceRows := cand["evidence"].([]interface{})
			if Str(cand, "agent") == "192.0.2.10:161" && Num(cand, "if_index") == 10 {
				if len(sources) != 2 || len(evidenceRows) != 2 {
					t.Fatal("arp and fdb on one binding must join", cand)
				}
				joined = true
			}
			if Str(cand, "agent") == "192.0.2.11:161" && Num(cand, "if_index") == 10 {
				if len(evidenceRows) != 1 {
					t.Fatal("cross-agent rows must never bind into one candidate", cand)
				}
				split = true
			}
		}
	}
	if !joined || !split || !aged {
		t.Fatal("join, cross-agent split or aging missing", candidates)
	}
	for _, raw := range cands {
		cand := snmpObject(t, raw)
		if Str(cand, "ambiguity_group") == mac && cand["source_id"] == "" {
			t.Fatal("missing stable candidate identifier", cand)
		}
	}
	// fresh_seconds classifies presence; it never hides the aging evidence.
	for _, window := range []string{"86400", "3600", "1"} {
		r = f.do("GET", base+"/endpoint-candidates?fresh_seconds="+window, nil, 0, true)
		if r.Code != 200 || len(decodeObject(t, r)["items"].([]interface{})) != 4 {
			t.Fatal(window, r.Code, r.Body.String())
		}
	}
	for _, bad := range []string{"fresh_seconds=0", "fresh_seconds=86401", "fresh_seconds=x"} {
		if r = f.do("GET", base+"/endpoint-candidates?"+bad, nil, 0, true); r.Code != 400 {
			t.Fatal(bad, r.Code, r.Body.String())
		}
	}
	_ = second
}

func TestSNMPEndpointCandidateRoutingKeepsAdoptionContracts(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	review := "/api/v1/workspaces/" + CoreWorkspace + "/inventory_candidates"
	planBody := snmpPlanBody(f.Profile, []string{"192.0.2.10:161"}, "test-v2c", 100)
	planBody["name"] = "Approved endpoint routing scope"
	cfg := snmpObject(t, planBody["config"])
	cfg["tables"] = []string{"arp", "fdb"}
	planBody["config"] = cfg
	r := f.keyed(base+"/plans", planBody, 0, "route-propose")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan := decodeObject(t, r)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	mac := "00:11:22:33:44:71"
	mac2 := "00:11:22:33:44:72"
	staleMac := "00:11:22:33:44:73"
	phase := 0
	f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
		phase++
		started, completed := time.Now().UTC().Add(-2*time.Second), time.Now().UTC().Add(-2*time.Second)
		if phase == 2 {
			completed = time.Now().UTC().Add(-48 * time.Hour)
			started = completed.Add(-time.Second)
			return snmpCollection{StartedAt: started, CompletedAt: completed, LocalChassis: rc.LocalChassis,
				Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 1, Endpoints: []snmpEndpointRow{
					snmpFakeEndpoint("arp", "k3", "192.0.2.9", staleMac, 5, "Gi0/5"),
				}}}}
		}
		return snmpCollection{StartedAt: started, CompletedAt: completed, LocalChassis: rc.LocalChassis,
			Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 2, Endpoints: []snmpEndpointRow{
				snmpFakeEndpoint("arp", "k1", "192.0.2.1", mac, 10, "Gi0/1"),
				snmpFakeEndpoint("arp", "k2", "192.0.2.2", mac2, 11, "Gi0/2"),
			}}}}
	}
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "endpoint routing"}, Num(plan, "version"), "run-route-1")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	first := decodeObject(t, r)
	var rows []Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		rows, err = tx.inventoryRows(context.Background(), "inventory_candidates", Str(plan, "connector_id"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatal("expected two routed candidates", rows)
	}
	for _, row := range rows {
		if Str(row, "state") != "awaiting_review" || Str(row, "source_status") != "present" || Str(row, "source_type") != "Endpoint identity candidate" {
			t.Fatal("routed candidate shape", row)
		}
		if Str(row, "observed_at") == "" || Str(row, "scope_hash") != Str(plan, "config_hash") || Str(row, "ambiguity_group") == "" {
			t.Fatal("routed candidate provenance", row)
		}
		if Str(row, "observed_at") != Str(snmpObject(t, first["result"]), "completed_at") {
			t.Fatal("evidence clock must ride along verbatim", row)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return Str(rows[i], "source_id") < Str(rows[j], "source_id") })
	firstRow := rows[0]
	// The explicit operator disposition is part of the untouched contract.
	r = f.do("POST", review+"/"+Str(firstRow, "id")+"/ignore-inventory", Object{"reason": "Reviewed duplicate binding"}, Num(firstRow, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	// Stale routing: an aged binding arrives with its old clock and can never
	// be imported as positively observed.
	if r = f.do("GET", base+"/plans/"+Str(plan, "id"), nil, 0, true); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = snmpObject(t, decodeObject(t, r)["plan"])
	if r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "aged routing"}, Num(plan, "version"), "run-route-2"); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		rows, err = tx.inventoryRows(context.Background(), "inventory_candidates", Str(plan, "connector_id"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatal("expected the stale binding routed beside the two fresh ones", rows)
	}
	var staleRow Object
	var freshRow Object
	for _, row := range rows {
		if Str(row, "physical") == staleMac {
			staleRow = row
		}
		if Str(row, "physical") == mac && Str(row, "source_id") != Str(firstRow, "source_id") {
			freshRow = row
		}
		if Str(row, "source_id") == Str(firstRow, "source_id") {
			if Str(row, "state") != "ignored" || Str(row, "source_status") != "present" {
				t.Fatal("republish must never clobber operator disposition", row)
			}
		}
	}
	if staleRow == nil || Str(staleRow, "source_status") != "unobserved" {
		t.Fatal("stale routing must never present as positively observed", staleRow)
	}
	if Str(staleRow, "observed_at") == "" || Str(staleRow, "observed_at") == Str(snmpObject(t, first["result"]), "completed_at") {
		t.Fatal("the aged clock must ride along verbatim", staleRow)
	}
	r = f.do("POST", review+"/"+Str(staleRow, "id")+"/import-inventory", Object{"name": "Reviewed endpoint", "ip": "192.0.2.9", "type": "Server", "owner": "Lab operator", "service": "Test lab", "reason": "Explicit operator adoption"}, Num(staleRow, "version"), true)
	if r.Code != 412 {
		t.Fatal("stale entries must never import as positively observed", r.Code, r.Body.String())
	}
	// A fresh candidate imports only under the existing scope gate.
	if freshRow == nil {
		t.Fatal("the fresh binding must remain routed", rows)
	}
	r = f.do("POST", review+"/"+Str(freshRow, "id")+"/import-inventory", Object{"name": "Reviewed endpoint", "ip": "192.0.2.1", "type": "Server", "owner": "Lab operator", "service": "Test lab", "reason": "Explicit operator adoption"}, Num(freshRow, "version"), true)
	if r.Code != 404 {
		t.Fatal("adoption must stay behind the existing inventory scope gate", r.Code, r.Body.String())
	}
}

func TestSNMPWorkflowEndpointGroupsAggregateBindingsConservatively(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	planBody := snmpPlanBody(f.Profile, []string{"192.0.2.10:161"}, "test-v2c", 100)
	planBody["name"] = "Approved endpoint grouping scope"
	cfg := snmpObject(t, planBody["config"])
	cfg["tables"] = []string{"arp", "fdb"}
	planBody["config"] = cfg
	r := f.keyed(base+"/plans", planBody, 0, "group-propose")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan := decodeObject(t, r)
	reviewer := f.coverage(t)
	restore := f.asUser(t, reviewer)
	r = f.do("POST", base+"/plans/"+Str(plan, "id")+"/approve", Object{"reason": "Independent approval"}, Num(plan, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = decodeObject(t, r)
	mac := "00:11:22:33:44:81"
	mac2 := "00:11:22:33:44:82"
	staleMac := "00:11:22:33:44:83"
	phase := 0
	f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
		phase++
		started, completed := time.Now().UTC().Add(-2*time.Second), time.Now().UTC().Add(-2*time.Second)
		if phase == 2 {
			completed = time.Now().UTC().Add(-48 * time.Hour)
			started = completed.Add(-time.Second)
			return snmpCollection{StartedAt: started, CompletedAt: completed, LocalChassis: rc.LocalChassis,
				Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 1, Endpoints: []snmpEndpointRow{
					snmpFakeEndpoint("arp", "g3", "192.0.2.9", staleMac, 5, "Gi0/5"),
				}}}}
		}
		return snmpCollection{StartedAt: started, CompletedAt: completed, LocalChassis: rc.LocalChassis,
			Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 3, Endpoints: []snmpEndpointRow{
				snmpFakeEndpoint("arp", "g1", "192.0.2.1", mac, 10, "Gi0/1"),
				snmpFakeEndpoint("fdb", "g2", "", mac, 11, "Gi0/2"),
				snmpFakeEndpoint("arp", "g4", "192.0.2.2", mac2, 12, "Gi0/3"),
			}}}}
	}
	r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "endpoint grouping"}, Num(plan, "version"), "run-group-1")
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	first := decodeObject(t, r)
	r = f.do("GET", base+"/plans/"+Str(plan, "id"), nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan = snmpObject(t, decodeObject(t, r)["plan"])
	if r = f.keyed(base+"/plans/"+Str(plan, "id")+"/runs", Object{"reason": "aged grouping"}, Num(plan, "version"), "run-group-2"); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	r = f.do("GET", base+"/endpoint-groups?fresh_seconds=86400", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	list := decodeObject(t, r)
	if Str(list, "workspace_id") != CoreWorkspace || Num(list, "limit") != 100 || Num(list, "fresh_seconds") != 86400 {
		t.Fatal("groups envelope", list)
	}
	if !strings.Contains(Str(list, "limitations"), "stale groups cannot establish live presence") {
		t.Fatal("the limitations must state the aging boundary", list)
	}
	items := list["items"].([]any)
	if len(items) != 3 {
		t.Fatal("one group per physical identity", len(items))
	}
	var fresh, second, aged Object
	for _, raw := range items {
		row := Object(raw.(map[string]any))
		switch Str(row, "physical") {
		case mac:
			fresh = row
		case mac2:
			second = row
		case staleMac:
			aged = row
		}
	}
	if fresh == nil || second == nil || aged == nil {
		t.Fatal("group identities", items)
	}
	if Num(fresh, "binding_count") != 2 || Num(fresh, "agent_count") != 1 || Str(fresh, "presence") != "recent" {
		t.Fatal("a multi-interface identity must aggregate with recent presence", fresh)
	}
	bindings := fresh["bindings"].([]any)
	if len(bindings) != 2 {
		t.Fatal("both interface bindings must be listed", bindings)
	}
	firstBinding := Object(bindings[0].(map[string]any))
	secondBinding := Object(bindings[1].(map[string]any))
	if Num(firstBinding, "if_index") != 10 || Num(secondBinding, "if_index") != 11 {
		t.Fatal("bindings must sort by interface index", bindings)
	}
	if Str(fresh, "observed_at") != Str(snmpObject(t, first["result"]), "completed_at") {
		t.Fatal("group clocks must ride along verbatim", fresh)
	}
	if Str(aged, "presence") != "stale" || Num(aged, "binding_count") != 1 {
		t.Fatal("a group of only aged bindings must stay stale", aged)
	}
	if Str(aged, "observed_at") == "" || Str(aged, "observed_at") == Str(fresh, "observed_at") {
		t.Fatal("the aged clock must ride along verbatim", aged)
	}
	// A one-second window classifies the same evidence as stale.
	r = f.do("GET", base+"/endpoint-groups?fresh_seconds=1", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	for _, raw := range decodeObject(t, r)["items"].([]any) {
		if Str(Object(raw.(map[string]any)), "presence") != "stale" {
			t.Fatal("presence must follow the requested freshness window", raw)
		}
	}
}
