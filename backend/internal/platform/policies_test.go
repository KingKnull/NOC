package platform

import (
	"context"
	"testing"
	"time"
)

func (f *fixture) policy(t *testing.T, now time.Time, extra Object) Object {
	t.Helper()
	body := Object{"name": "Link classification", "reason": "Reviewed source threshold", "site": "Tripoli DC", "connector_id": f.connector, "condition_key": "test:link", "severity": "warning", "starts_at": Stamp(now.Add(-time.Minute)), "ends_at": Stamp(now.Add(time.Hour))}
	for key, value := range extra {
		body[key] = value
	}
	response := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/policies", body, 0, ID())
	if response.Code != 201 {
		t.Fatal(response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}
func (f *fixture) policyAction(t *testing.T, policy Object, action string, body Object) Object {
	t.Helper()
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/policies/"+Str(policy, "id")+"/"+action, body, Num(policy, "version"), true)
	if response.Code != 200 {
		t.Fatal(action, response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}
func TestClassificationPreviewApprovalActivationAndRetirementPreserveSource(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	f.apply(t, f.event("policy-one", "firing", 1))
	policy := f.policy(t, now, nil)
	var original Object
	var noticeCount int
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		original, err = tx.Find(ctx, "alerts", Object{"occurrence_id": "policy-one"})
		noticeCount = tx.mustCount(ctx, "notifications")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/policies/" + Str(policy, "id")
	restore := f.asUser(t, secondary)
	response := f.do("POST", path+"/approve", Object{}, Num(policy, "version"), true)
	restore()
	if response.Code != 400 {
		t.Fatal("missing preview approved", response.Body.String())
	}
	policy = f.policyAction(t, policy, "preview", Object{})
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(ctx, "alerts", Str(original, "id"))
		if err != nil {
			return err
		}
		if string(Marshal(original)) != string(Marshal(current)) || tx.mustCount(ctx, "notifications") != noticeCount {
			t.Fatal("preview changed operational state")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if response = f.do("POST", path+"/approve", Object{}, Num(policy, "version"), true); response.Code != 403 {
		t.Fatal("requester approved own policy")
	}
	restore = f.asUser(t, secondary)
	policy = f.policyAction(t, policy, "approve", Object{})
	restore()
	policy = f.policyAction(t, policy, "preview", Object{})
	if Str(policy, "state") != "draft" || Str(policy, "approved_preview_id") != "" {
		t.Fatal("refresh silently replaced approved preview")
	}
	if response = f.do("POST", path+"/activate", Object{}, Num(policy, "version"), true); response.Code != 412 {
		t.Fatal("unreviewed refreshed evidence activated")
	}
	restore = f.asUser(t, secondary)
	policy = f.policyAction(t, policy, "approve", Object{})
	restore()
	policy = f.policyAction(t, policy, "activate", Object{})
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		alert, err := tx.Get(ctx, "alerts", Str(original, "id"))
		if err != nil {
			return err
		}
		if Str(alert, "severity") != "warning" || Str(alert, "source_severity") != "critical" || Str(alert, "state") != "firing" || Str(alert, "routing") != "active" || Str(alert, "policy_definition_hash") != Str(policy, "definition_hash") {
			t.Fatal("classification replaced source state or routing", alert)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	policy = f.policyAction(t, policy, "retire", Object{"reason": "Source threshold corrected"})
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		alert, err := tx.Get(ctx, "alerts", Str(original, "id"))
		if err != nil {
			return err
		}
		if Str(alert, "severity") != "critical" || Str(alert, "classification_status") != "source" || Str(alert, "state") != "firing" {
			t.Fatal("retirement did not restore source classification")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPolicyPreviewDriftExpiryAndScopeHoldApproval(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	f.apply(t, f.event("preview-first", "firing", 1))
	policy := f.policy(t, now, nil)
	policy = f.policyAction(t, policy, "preview", Object{})
	f.apply(t, f.event("preview-second", "firing", 1))
	path := "/api/v1/workspaces/" + CoreWorkspace + "/policies/" + Str(policy, "id")
	restore := f.asUser(t, secondary)
	response := f.do("POST", path+"/approve", Object{}, Num(policy, "version"), true)
	restore()
	if response.Code != 412 {
		t.Fatal("changed preview approved", response.Body.String())
	}
	policy = f.policyAction(t, policy, "preview", Object{})
	now = now.Add(31 * time.Minute)
	restore = f.asUser(t, secondary)
	response = f.do("POST", path+"/approve", Object{}, Num(policy, "version"), true)
	restore()
	if response.Code != 400 {
		t.Fatal("expired preview approved", response.Body.String())
	}
	foreign := f.do("GET", "/api/v1/workspaces/"+LabWorkspace+"/policies/"+Str(policy, "id"), nil, 0, true)
	if foreign.Code != 404 {
		t.Fatal("foreign policy read", foreign.Body.String())
	}
	f.auth.mu.Lock()
	memberships := f.auth.Memberships[BootstrapUser]
	memberships[0].Sites = []string{"Other site"}
	f.auth.Memberships[BootstrapUser] = memberships
	f.auth.mu.Unlock()
	if response = f.do("POST", path+"/preview", Object{}, Num(policy, "version"), true); response.Code != 404 {
		t.Fatal("foreign site previewed", response.Body.String())
	}
}

func TestPolicyScheduleExactScopeAmbiguityAndRevision(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	f.apply(t, f.event("scheduled-policy", "firing", 1))
	starts, ends := now.Add(time.Minute), now.Add(2*time.Minute)
	policy := f.policy(t, now, Object{"starts_at": Stamp(starts), "ends_at": Stamp(ends)})
	policy = f.policyAction(t, policy, "preview", Object{})
	restore := f.asUser(t, secondary)
	policy = f.policyAction(t, policy, "approve", Object{})
	restore()
	policy = f.policyAction(t, policy, "activate", Object{})
	check := func(expected string) {
		t.Helper()
		if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); err != nil {
			t.Fatal(err)
		}
		if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			alert, err := tx.Find(ctx, "alerts", Object{"occurrence_id": "scheduled-policy"})
			if err != nil {
				return err
			}
			if Str(alert, "severity") != expected {
				t.Fatal("absolute policy boundary failed", Str(alert, "severity"), expected)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	check("critical")
	now = starts
	check("warning")
	now = ends
	check("critical")
	revision := f.policy(t, now, Object{"base_policy_id": Str(policy, "id"), "severity": "major", "starts_at": Stamp(ends), "ends_at": Stamp(ends.Add(time.Hour))})
	if Num(revision, "policy_revision") != 2 || Str(revision, "policy_family_id") != Str(policy, "policy_family_id") {
		t.Fatal("revision identity incorrect")
	}
	revision = f.policyAction(t, revision, "preview", Object{})
	restore = f.asUser(t, secondary)
	revision = f.policyAction(t, revision, "approve", Object{})
	restore()
	revision = f.policyAction(t, revision, "activate", Object{})
	check("major")
	alert := Object{"source_severity": "critical", "severity": "critical", "site": "Tripoli DC", "condition_key": "test:link", "connector_id": f.connector}
	global := Clone(revision)
	def := policyDefinition(global)
	def["site"], def["severity"] = "", "info"
	global["id"], global["definition_hash"] = ID(), HashToken(string(Marshal(def)))
	severity, _, status := classification(alert, []Object{global, revision}, now)
	if severity != "major" || status != "classified" {
		t.Fatal("exact site did not override global rule")
	}
	ambiguous := Clone(revision)
	ambiguous["id"] = ID()
	severity, _, status = classification(alert, []Object{global, revision, ambiguous}, now)
	if severity != "critical" || status != "ambiguous_policy" {
		t.Fatal("ambiguous rule guessed classification")
	}
}

func TestTruncatedPolicyPreviewCannotActivate(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 201; i++ {
			alert := NewObject(now, Object{"connector_id": f.connector, "asset_id": f.asset, "site": "Tripoli DC", "condition_key": "test:link", "occurrence_id": ID(), "state": "firing", "severity": "critical", "source_severity": "critical"})
			if err := tx.Put(ctx, "alerts", alert, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	policy := f.policy(t, now, nil)
	policy = f.policyAction(t, policy, "preview", Object{})
	preview := policy["preview"].(map[string]any)
	if preview["truncated"] != true || Num(preview, "sampled_alerts") != 200 {
		t.Fatal("preview budget not bounded")
	}
	restore := f.asUser(t, secondary)
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/policies/"+Str(policy, "id")+"/approve", Object{}, Num(policy, "version"), true)
	restore()
	if response.Code != 400 {
		t.Fatal("incomplete preview approved", response.Body.String())
	}
}
