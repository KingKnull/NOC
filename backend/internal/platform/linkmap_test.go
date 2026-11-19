package platform

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func linkClaimFixtureBody(kind, name string, aDevice string, aIndex int64, aName, bDevice string, bIndex int64, bName string) linkClaimBody {
	ai, bi := aIndex, bIndex
	return linkClaimBody{
		Kind: kind, Name: name,
		EndpointA: linkClaimEndpoint{Device: aDevice, IfIndex: &ai, IfName: aName},
		EndpointB: linkClaimEndpoint{Device: bDevice, IfIndex: &bi, IfName: bName},
		Source:    "manual", ObservedAt: "2026-11-19T10:00:00Z", Reason: "Recorded cable fact",
	}
}

func TestLinkClaimValidationFailsClosed(t *testing.T) {
	good := linkClaimFixtureBody("cable", "Cable A-B", "device-a", 10, "Gi0/1", "device-b", 3, "Eth0/1")
	if good.validate() != nil {
		t.Fatal("the reference claim must validate")
	}
	cases := []func(*linkClaimBody){
		func(b *linkClaimBody) { b.Kind = "vlan" },
		func(b *linkClaimBody) { b.Name = "" },
		func(b *linkClaimBody) { b.Name = "bad\nname" },
		func(b *linkClaimBody) { b.Kind = "cable"; b.Provider = "Acme Fiber" },
		func(b *linkClaimBody) { b.EndpointA.IfIndex = nil; b.EndpointA.IfName = "" },
		func(b *linkClaimBody) { index := int64(0); b.EndpointB.IfIndex = &index },
		func(b *linkClaimBody) { b.EndpointB = b.EndpointA },
		func(b *linkClaimBody) { b.Source = "inferred" },
		func(b *linkClaimBody) { b.Source = "snmp_run"; b.SourceRef = "" },
		func(b *linkClaimBody) { b.ObservedAt = "yesterday" },
		func(b *linkClaimBody) { b.Reason = "" },
	}
	for i, edit := range cases {
		b := linkClaimFixtureBody("cable", "Cable A-B", "device-a", 10, "Gi0/1", "device-b", 3, "Eth0/1")
		edit(&b)
		if b.validate() == nil {
			t.Fatalf("case %d must fail closed", i)
		}
	}
	sourced := linkClaimFixtureBody("circuit", "MPLS 12", "device-a", 10, "Gi0/1", "device-b", 3, "Eth0/1")
	sourced.Kind = "circuit"
	sourced.Provider = "Acme Fiber"
	sourced.Source = "snmp_run"
	sourced.SourceRef = "11111111-1111-4111-8111-111111111111"
	if sourced.validate() != nil {
		t.Fatal("a sourced circuit claim must validate")
	}
}

func TestLinkClaimConflictsRepresentDisagreements(t *testing.T) {
	claim := func(id, kind, name, device string, index int64, otherDevice string, otherIndex int64, state string) Object {
		ai, bi := index, otherIndex
		return Object{
			"id": id, "kind": kind, "name": name, "state": state,
			"endpoint_a": Object{"device": device, "if_index": ai, "if_name": ""},
			"endpoint_b": Object{"device": otherDevice, "if_index": bi, "if_name": ""},
		}
	}
	a1 := claim("id-a1", "cable", "Cable-1", "device-a", 10, "device-b", 3, "active")
	a2 := claim("id-a2", "cable", "Cable-2", "device-a", 10, "device-c", 7, "active")
	same := claim("id-same", "cable", "Cable-1", "device-a", 10, "device-d", 9, "active")
	circuit := claim("id-c1", "circuit", "Cable-1", "device-a", 10, "device-e", 1, "active")
	retracted := claim("id-r1", "cable", "Cable-9", "device-a", 10, "device-f", 2, "retracted")
	conflicts := linkClaimConflicts([]Object{a1, a2, same, circuit, retracted})
	// Cable-1 and Cable-2 bind device-a:10 differently: both names conflict
	// across that endpoint. The duplicate assertions of Cable-1 never
	// conflict with each other; the circuit kind and the retracted claim
	// never conflict at all.
	if joined(conflicts["id-a1"]) != "id-a2" || joined(conflicts["id-a2"]) != "id-a1,id-same" || joined(conflicts["id-same"]) != "id-a2" {
		t.Fatal("disagreeing active claims must surface each other", conflicts)
	}
	if _, ok := conflicts["id-same"]; !ok {
		t.Fatal("a duplicate link name still conflicts with the disagreeing claim", conflicts)
	}
	if _, ok := conflicts["id-c1"]; ok {
		t.Fatal("claims of a different kind never conflict", conflicts)
	}
	if _, ok := conflicts["id-r1"]; ok {
		t.Fatal("retracted claims never conflict", conflicts)
	}
}

func joined(values []string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += ","
		}
		out += value
	}
	return out
}

func TestLinkClaimWorkflowPublishesSurfacesConflictsAndRetracts(t *testing.T) {
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/link-claims"
	post := func(body linkClaimBody, key string) *httptest.ResponseRecorder {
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
	first := linkClaimFixtureBody("cable", "Cable-1", "device-a", 10, "Gi0/1", "device-b", 3, "Eth0/1")
	r := post(first, "link-1")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	claim := decodeObject(t, r)
	if Str(claim, "state") != "active" || Str(claim, "record_type") != "link_claim" || Num(claim, "version") != 1 {
		t.Fatal("published claim shape", claim)
	}
	// Idempotent replay returns the same claim.
	replay := post(first, "link-1")
	if replay.Code != 201 || Str(decodeObject(t, replay), "id") != Str(claim, "id") {
		t.Fatal("idempotent replay must return the retained claim", replay.Code, replay.Body.String())
	}
	// A disagreeing claim on the same endpoint surfaces the conflict on both.
	second := linkClaimFixtureBody("cable", "Cable-2", "device-a", 10, "Gi0/1", "device-c", 7, "Eth0/2")
	r = post(second, "link-2")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	other := decodeObject(t, r)
	if other["conflict"] != true || joined(stringSlice(other["conflicting_ids"])) != Str(claim, "id") {
		t.Fatal("conflicts must surface on read and create", other)
	}
	r = f.do("GET", base, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	list := decodeObject(t, r)
	items := list["items"].([]any)
	if len(items) != 2 || Num(list, "limit") != 100 {
		t.Fatal("list envelope", list)
	}
	for _, raw := range items {
		row := Object(raw.(map[string]any))
		if row["conflict"] != true {
			t.Fatal("both disagreeing claims must carry the conflict marker", row)
		}
	}
	// Retraction resolves the disagreement; version mismatches fail closed.
	r = f.do("POST", base+"/"+Str(claim, "id")+"/retract", Object{"reason": "Cable removed"}, Num(claim, "version")+5, true)
	if r.Code != 412 {
		t.Fatal("stale version must fail closed", r.Code, r.Body.String())
	}
	r = f.do("POST", base+"/"+Str(claim, "id")+"/retract", Object{"reason": "Cable removed"}, Num(claim, "version"), true)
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
	for _, raw := range decodeObject(t, r)["items"].([]any) {
		if Object(raw.(map[string]any))["conflict"] != false {
			t.Fatal("retraction must resolve the disagreement for the survivor", raw)
		}
	}
	// Validation rejects stay deterministic.
	bad := linkClaimFixtureBody("cable", "Cable-3", "device-a", 10, "Gi0/1", "device-a", 10, "Gi0/1")
	if r = post(bad, "link-3"); r.Code != 400 {
		t.Fatal("self-links must fail closed", r.Code, r.Body.String())
	}
}

func stringSlice(raw any) []string {
	values, _ := raw.([]any)
	out := make([]string, 0, len(values))
	for _, value := range values {
		text, _ := value.(string)
		out = append(out, text)
	}
	return out
}
