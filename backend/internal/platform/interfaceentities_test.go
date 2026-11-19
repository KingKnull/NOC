package platform

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func interfaceEntityFixtureBody(name, device string, index int64, ifName string) interfaceEntityBody {
	i := index
	return interfaceEntityBody{
		Name: name, Device: device, IfIndex: &i, IfName: ifName,
		Source: "manual", ObservedAt: "2026-11-19T10:00:00Z", Reason: "Governed interface name",
	}
}

func TestInterfaceEntityValidationFailsClosed(t *testing.T) {
	good := interfaceEntityFixtureBody("uplink-to-core", "device-a", 10, "Gi0/1")
	if good.validate() != nil {
		t.Fatal("the reference entity must validate")
	}
	cases := []func(*interfaceEntityBody){
		func(b *interfaceEntityBody) { b.Name = "" },
		func(b *interfaceEntityBody) { b.Name = "bad\nname" },
		func(b *interfaceEntityBody) { b.Device = "" },
		func(b *interfaceEntityBody) { b.IfIndex = nil; b.IfName = "" },
		func(b *interfaceEntityBody) { index := int64(0); b.IfIndex = &index },
		func(b *interfaceEntityBody) { b.Source = "inferred" },
		func(b *interfaceEntityBody) { b.Source = "snmp_run"; b.SourceRef = "" },
		func(b *interfaceEntityBody) { b.ObservedAt = "yesterday" },
		func(b *interfaceEntityBody) { b.Reason = "" },
	}
	for i, edit := range cases {
		b := interfaceEntityFixtureBody("uplink-to-core", "device-a", 10, "Gi0/1")
		edit(&b)
		if b.validate() == nil {
			t.Fatalf("case %d must fail closed", i)
		}
	}
	sourced := interfaceEntityFixtureBody("uplink-to-core", "device-a", 10, "Gi0/1")
	sourced.Source = "lldp_observer"
	sourced.SourceRef = "11111111-1111-4111-8111-111111111111"
	if sourced.validate() != nil {
		t.Fatal("a sourced entity must validate")
	}
	if (interfaceEntityUpdate{Name: "renamed", Reason: "Correction"}).validate() != nil {
		t.Fatal("the reference rename must validate")
	}
	if (interfaceEntityUpdate{Name: "", Reason: "Correction"}).validate() == nil {
		t.Fatal("renames must name the interface")
	}
	if (interfaceEntityUpdate{Name: "renamed", Reason: ""}).validate() == nil {
		t.Fatal("renames must carry a reason")
	}
}

func TestInterfaceEntityConflictsRepresentDisagreements(t *testing.T) {
	entity := func(id, name, device string, index int64, state string) Object {
		return Object{
			"id": id, "name": name, "state": state, "device": device,
			"if_index": index, "if_name": "",
		}
	}
	e1 := entity("id-e1", "uplink", "device-a", 10, "active")
	e2 := entity("id-e2", "downlink", "device-a", 10, "active")
	same := entity("id-s1", "uplink", "device-a", 10, "active")
	other := entity("id-o1", "uplink", "device-b", 3, "active")
	retracted := entity("id-r1", "legacy", "device-a", 10, "retracted")
	conflicts := interfaceEntityConflicts([]Object{e1, e2, same, other, retracted})
	// uplink and downlink bind device-a:10 differently: both names conflict
	// across that identity. The duplicate assertions of uplink never conflict
	// with each other; other ports and retracted entities never conflict.
	if joined(conflicts["id-e1"]) != "id-e2" || joined(conflicts["id-e2"]) != "id-e1,id-s1" || joined(conflicts["id-s1"]) != "id-e2" {
		t.Fatal("disagreeing active entities must surface each other", conflicts)
	}
	if _, ok := conflicts["id-o1"]; ok {
		t.Fatal("entities on other interfaces never conflict", conflicts)
	}
	if _, ok := conflicts["id-r1"]; ok {
		t.Fatal("retracted entities never conflict", conflicts)
	}
}

func TestInterfaceEntityWorkflowVersionsRenamesAndRetracts(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/interface-entities"
	post := func(body interfaceEntityBody, key string) *httptest.ResponseRecorder {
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
	r := post(interfaceEntityFixtureBody("uplink", "device-a", 10, "Gi0/1"), "iface-1")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	entity := decodeObject(t, r)
	if Str(entity, "state") != "active" || Str(entity, "record_type") != "interface_entity" || Num(entity, "version") != 1 {
		t.Fatal("published entity shape", entity)
	}
	// Idempotent replay returns the same entity.
	replay := post(interfaceEntityFixtureBody("uplink", "device-a", 10, "Gi0/1"), "iface-1")
	if replay.Code != 201 || Str(decodeObject(t, replay), "id") != Str(entity, "id") {
		t.Fatal("idempotent replay must return the retained entity", replay.Code, replay.Body.String())
	}
	// A disagreeing entity on the same interface surfaces the conflict on both.
	r = post(interfaceEntityFixtureBody("downlink", "device-a", 10, "Gi0/1"), "iface-2")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	other := decodeObject(t, r)
	if other["conflict"] != true || joined(stringSlice(other["conflicting_ids"])) != Str(entity, "id") {
		t.Fatal("conflicts must surface on read and create", other)
	}
	// Rename under exact versioning; stale versions fail closed.
	r = f.do("PUT", base+"/"+Str(entity, "id"), Object{"name": "uplink-2", "reason": "Standardized name"}, Num(entity, "version")+5, true)
	if r.Code != 412 {
		t.Fatal("stale version must fail closed", r.Code, r.Body.String())
	}
	r = f.do("PUT", base+"/"+Str(entity, "id"), Object{"name": "uplink-2", "reason": "Standardized name"}, Num(entity, "version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	renamed := decodeObject(t, r)
	if Str(renamed, "name") != "uplink-2" || Num(renamed, "version") != 2 || renamed["conflict"] != true {
		t.Fatal("rename must bump the version and keep the conflict annotated", renamed)
	}
	// The registry read shows the new name.
	r = f.do("GET", base+"/"+Str(entity, "id"), nil, 0, true)
	if r.Code != 200 || Str(decodeObject(t, r), "name") != "uplink-2" {
		t.Fatal("renames must be served by reads", r.Code, r.Body.String())
	}
	// Retraction resolves the disagreement for the survivor.
	r = f.do("POST", base+"/"+Str(entity, "id")+"/retract", Object{"reason": "Port decommissioned"}, Num(renamed, "version")+5, true)
	if r.Code != 412 {
		t.Fatal("stale retraction must fail closed", r.Code, r.Body.String())
	}
	r = f.do("POST", base+"/"+Str(entity, "id")+"/retract", Object{"reason": "Port decommissioned"}, Num(renamed, "version"), true)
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
	if r = post(interfaceEntityFixtureBody("", "device-a", 10, "Gi0/1"), "iface-3"); r.Code != 400 {
		t.Fatal("nameless entities must fail closed", r.Code, r.Body.String())
	}
}
