package platform

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func vlanEntityFixtureBody(vlanID int64, name, device string, index int64, ifName string) vlanEntityBody {
	i := index
	return vlanEntityBody{
		VlanID: vlanID, Name: name, Device: device, IfIndex: &i, IfName: ifName,
		Source: "manual", ObservedAt: "2026-11-19T10:00:00Z", Reason: "Governed VLAN membership",
	}
}

func TestVlanEntityValidationFailsClosed(t *testing.T) {
	good := vlanEntityFixtureBody(100, "voice", "device-a", 10, "Gi0/1")
	if good.validate() != nil {
		t.Fatal("the reference entity must validate")
	}
	cases := []func(*vlanEntityBody){
		func(b *vlanEntityBody) { b.VlanID = 0 },
		func(b *vlanEntityBody) { b.VlanID = 4095 },
		func(b *vlanEntityBody) { b.Name = "" },
		func(b *vlanEntityBody) { b.Name = "bad\nname" },
		func(b *vlanEntityBody) { b.Device = "" },
		func(b *vlanEntityBody) { b.IfIndex = nil; b.IfName = "" },
		func(b *vlanEntityBody) { index := int64(0); b.IfIndex = &index },
		func(b *vlanEntityBody) { b.Source = "inferred" },
		func(b *vlanEntityBody) { b.Source = "snmp_run"; b.SourceRef = "" },
		func(b *vlanEntityBody) { b.ObservedAt = "yesterday" },
		func(b *vlanEntityBody) { b.Reason = "" },
	}
	for i, edit := range cases {
		b := vlanEntityFixtureBody(100, "voice", "device-a", 10, "Gi0/1")
		edit(&b)
		if b.validate() == nil {
			t.Fatalf("case %d must fail closed", i)
		}
	}
	sourced := vlanEntityFixtureBody(100, "voice", "device-a", 10, "Gi0/1")
	sourced.Source = "lldp_observer"
	sourced.SourceRef = "11111111-1111-4111-8111-111111111111"
	if sourced.validate() != nil {
		t.Fatal("a sourced entity must validate")
	}
	if (vlanEntityUpdate{Name: "renamed", Reason: "Correction"}).validate() != nil {
		t.Fatal("the reference rename must validate")
	}
	if (vlanEntityUpdate{Name: "", Reason: "Correction"}).validate() == nil {
		t.Fatal("renames must name the VLAN")
	}
	if (vlanEntityUpdate{Name: "renamed", Reason: ""}).validate() == nil {
		t.Fatal("renames must carry a reason")
	}
}

func TestVlanEntityConflictsRepresentDisagreements(t *testing.T) {
	entity := func(id string, vlanID int64, name, device string, state string) Object {
		return Object{"id": id, "vlan_id": vlanID, "name": name, "state": state, "device": device}
	}
	v1 := entity("id-v1", 100, "voice", "device-a", "active")
	v2 := entity("id-v2", 100, "data", "device-b", "active")
	same := entity("id-s1", 100, "voice", "device-c", "active")
	other := entity("id-o1", 200, "voice", "device-a", "active")
	retracted := entity("id-r1", 100, "legacy", "device-a", "retracted")
	conflicts := vlanEntityConflicts([]Object{v1, v2, same, other, retracted})
	// voice and data name VLAN 100 differently: both names conflict across
	// that vlan_id. The duplicate assertions of voice never conflict with
	// each other; other VLANs and retracted entities never conflict.
	if joined(conflicts["id-v1"]) != "id-v2" || joined(conflicts["id-v2"]) != "id-s1,id-v1" || joined(conflicts["id-s1"]) != "id-v2" {
		t.Fatal("disagreeing active entities must surface each other", conflicts)
	}
	if _, ok := conflicts["id-o1"]; ok {
		t.Fatal("entities for other VLANs never conflict", conflicts)
	}
	if _, ok := conflicts["id-r1"]; ok {
		t.Fatal("retracted entities never conflict", conflicts)
	}
}

func TestVlanEntityWorkflowVersionsRenamesAndRetracts(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/vlan-entities"
	post := func(body vlanEntityBody, key string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", base, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://noc.test")
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(f.cookie)
		r.Header.Set("X-CSRF-Token", f.user.CSRF)
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		return w
	}
	r := post(vlanEntityFixtureBody(100, "voice", "device-a", 10, "Gi0/1"), "vlan-1")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	entity := decodeObject(t, r)
	if Str(entity, "state") != "active" || Str(entity, "record_type") != "vlan_entity" || Num(entity, "version") != 1 || Num(entity, "vlan_id") != 100 {
		t.Fatal("published entity shape", entity)
	}
	// Idempotent replay returns the same entity.
	replay := post(vlanEntityFixtureBody(100, "voice", "device-a", 10, "Gi0/1"), "vlan-1")
	if replay.Code != 201 || Str(decodeObject(t, replay), "id") != Str(entity, "id") {
		t.Fatal("idempotent replay must return the retained entity", replay.Code, replay.Body.String())
	}
	// A disagreeing name for the same vlan_id surfaces the conflict on both.
	r = post(vlanEntityFixtureBody(100, "data", "device-b", 3, "Eth0/1"), "vlan-2")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	other := decodeObject(t, r)
	if other["conflict"] != true || joined(stringSlice(other["conflicting_ids"])) != Str(entity, "id") {
		t.Fatal("conflicts must surface on read and create", other)
	}
	// Rename under exact versioning; stale versions fail closed.
	r = f.do("PUT", base+"/"+Str(entity, "id"), Object{"name": "voice-vlan", "reason": "Standardized name"}, Num(entity, "version")+5, true)
	if r.Code != 412 {
		t.Fatal("stale version must fail closed", r.Code, r.Body.String())
	}
	r = f.do("PUT", base+"/"+Str(entity, "id"), Object{"name": "voice-vlan", "reason": "Standardized name"}, Num(entity, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	renamed := decodeObject(t, r)
	if Str(renamed, "name") != "voice-vlan" || Num(renamed, "version") != 2 || renamed["conflict"] != true {
		t.Fatal("rename must bump the version and keep the conflict annotated", renamed)
	}
	// vlan_id filtering serves the governed rows.
	r = f.do("GET", base+"?vlan_id=100", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if items := decodeObject(t, r)["items"].([]any); len(items) != 2 {
		t.Fatal("both memberships of VLAN 100 must be listed", items)
	}
	if r = f.do("GET", base+"?vlan_id=bad", nil, 0, true); r.Code != 400 {
		t.Fatal("invalid vlan filters must fail closed", r.Code, r.Body.String())
	}
	// Retraction resolves the disagreement for the survivor.
	r = f.do("POST", base+"/"+Str(entity, "id")+"/retract", Object{"reason": "Membership removed"}, Num(renamed, "version")+5, true)
	if r.Code != 412 {
		t.Fatal("stale retraction must fail closed", r.Code, r.Body.String())
	}
	r = f.do("POST", base+"/"+Str(entity, "id")+"/retract", Object{"reason": "Membership removed"}, Num(renamed, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	retracted := decodeObject(t, r)
	if Str(retracted, "state") != "retracted" || retracted["conflict"] != false {
		t.Fatal("retraction must clear the conflict", retracted)
	}
	r = f.do("GET", base+"?state=active", nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	items := decodeObject(t, r)["items"].([]any)
	if len(items) != 1 || Object(items[0].(map[string]any))["conflict"] != false {
		t.Fatal("retraction must resolve the disagreement for the survivor", items)
	}
	// Validation rejects stay deterministic.
	if r = post(vlanEntityFixtureBody(0, "bad", "device-a", 10, "Gi0/1"), "vlan-3"); r.Code != 400 {
		t.Fatal("out-of-range VLANs must fail closed", r.Code, r.Body.String())
	}
}
