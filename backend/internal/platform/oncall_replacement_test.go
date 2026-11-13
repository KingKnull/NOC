package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	calendar "noc.local/platform/internal/oncall"
)

func readDuty(t *testing.T, f *fixture, id string) Object {
	t.Helper()
	var o Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		o, err = tx.Get(context.Background(), "oncall_schedules", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return o
}

func approvedDuty(t *testing.T, f *fixture, secondary string, key string) Object {
	t.Helper()
	o := requestDuty(t, f, secondary, dutyRule(), key)
	approveDuty(t, f, secondary, o)
	return readDuty(t, f, Str(o, "id"))
}

func replacementBody(t *testing.T, source Object, secondary string, rule calendar.Rule, cutover time.Time) Object {
	t.Helper()
	compiled, err := calendar.Compile(rule)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(rule)
	return Object{"name": "Replacement duty", "site": Str(source, "site"), "reason": "Reviewed rota handoff", "primary_id": secondary, "secondary_id": BootstrapUser, "recurrence_json": string(raw), "calendar_preview_sha256": compiled.SHA256, "replaces_id": Str(source, "id"), "replaces_version": fmt.Sprint(Num(source, "version")), "cutover_at": Stamp(cutover)}
}

func requestReplacement(t *testing.T, f *fixture, source Object, secondary string, rule calendar.Rule, cutover time.Time, key string) Object {
	t.Helper()
	response := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules", replacementBody(t, source, secondary, rule, cutover), 0, key)
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	return decodeObject(t, response)
}

func replacementApprovalBody(o Object) Object {
	return Object{"replacement_review_sha256": Str(replacementPart(o), "sha256")}
}

func approveReplacement(t *testing.T, f *fixture, reviewer string, o Object, body Object, key string) Object {
	t.Helper()
	restore := f.asUser(t, reviewer)
	defer restore()
	response := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(o, "id")+"/approve", body, Num(o, "version"), key)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	return decodeObject(t, response)
}

func TestDutyReplacementPreservesCurrentCoverageUntilAtomicCutover(t *testing.T) {
	f, secondary, now := calendarFixture(t)
	source := approvedDuty(t, f, secondary, "source-cutover")
	*now = now.Add(9*time.Hour + 30*time.Minute)
	cutover := now.Add(30 * time.Minute)
	ctx := context.Background()
	notice := Object{"site": "Tripoli DC", "stage": 0, "attempts": 0, "created_at": Stamp(*now)}
	configure := func(o Object) {
		t.Helper()
		if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.configureNotice(ctx, o) }); err != nil {
			t.Fatal(err)
		}
	}
	configure(notice)
	notice["attempts"] = 1
	deadline := Str(notice, "ack_deadline_at")
	target := requestReplacement(t, f, source, secondary, dutyRule(), cutover, "cutover-target")
	if Str(readDuty(t, f, Str(source, "id")), "active_until") != "" {
		t.Fatal("draft changed active duty")
	}
	if replacementPart(target)["preserves_source_coverage"] != true {
		t.Fatal(target)
	}
	approved := approveReplacement(t, f, secondary, target, replacementApprovalBody(target), "approve-cutover")
	statusResponse := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(target, "id"), nil, 0, true)
	if statusResponse.Code != 200 || Str(decodeObject(t, statusResponse), "duty_status") != "scheduled" {
		t.Fatal("future incoming duty was presented as current", statusResponse.Body.String())
	}
	source = readDuty(t, f, Str(source, "id"))
	if Num(source, "version") != 3 || Str(source, "active_until") != Stamp(cutover) || !effective(source, *now) || effective(approved, *now) {
		t.Fatal("pre-cutover coverage changed", source, approved)
	}
	configure(notice)
	if Str(notice, "routing_status") != "configured" || Str(notice, "recipient_id") != BootstrapUser || Str(notice, "ack_deadline_at") != deadline {
		t.Fatal("planned metadata rewrote in-flight identity/deadline", notice)
	}
	legacy := Clone(notice)
	delete(legacy, "schedule_binding_version")
	delete(legacy, "schedule_definition_sha256")
	configure(legacy)
	if Str(legacy, "routing_status") != "configured" {
		t.Fatal("frozen legacy identity lost before cutover", legacy)
	}
	*now = cutover
	statusResponse = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(source, "id"), nil, 0, true)
	if statusResponse.Code != 200 || Str(decodeObject(t, statusResponse), "duty_status") != "replaced" {
		t.Fatal("retired source presented as current", statusResponse.Body.String())
	}
	configure(notice)
	if Str(notice, "routing_status") != "attempted_policy_unavailable" || Str(notice, "schedule_id") != Str(source, "id") {
		t.Fatal("old intent sent at cutover", notice)
	}
	next := Object{"site": "Tripoli DC", "stage": 0, "attempts": 0, "created_at": Stamp(*now)}
	configure(next)
	if Str(next, "routing_status") != "configured" || Str(next, "schedule_id") != Str(target, "id") || Str(next, "recipient_id") != secondary {
		t.Fatal("handoff did not use incoming duty", next)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall-calendar?site=Tripoli+DC&from=2026-11-02T08:00:00Z&to=2026-11-02T18:00:00Z"
	response := f.do("GET", path, nil, 0, true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	projection := decodeObject(t, response)
	for _, raw := range projection["segments"].([]any) {
		segment := raw.(map[string]any)
		if Str(segment, "status") != "covered" {
			t.Fatal("transient gap/ambiguity in committed handoff", projection)
		}
	}
}

func TestDutyReplacementLossRequiresExactReviewAndExplicitAcceptance(t *testing.T) {
	f, secondary, now := calendarFixture(t)
	source := approvedDuty(t, f, secondary, "loss-source")
	*now = now.Add(9 * time.Hour)
	rule := dutyRule()
	rule.StartTime = "10:00"
	rule.EndTime = "16:00"
	target := requestReplacement(t, f, source, secondary, rule, now.Add(time.Hour), "loss-target")
	review := replacementPart(target)
	if review["preserves_source_coverage"] != false || Num(review, "lost_seconds") != 5*3600 {
		t.Fatal("lost policy duty incorrect", review)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall_schedules/" + Str(target, "id") + "/approve"
	restore := f.asUser(t, secondary)
	for _, body := range []Object{{}, {"replacement_review_sha256": "wrong", "gap_acceptance": "Reviewed"}, replacementApprovalBody(target)} {
		response := f.keyed(path, body, Num(target, "version"), "loss-review")
		if response.Code != 400 {
			t.Fatal("unreviewed loss approved", response.Body.String())
		}
		if Num(readDuty(t, f, Str(source, "id")), "version") != 2 || Str(readDuty(t, f, Str(target, "id")), "state") != "requested" {
			t.Fatal("rejected approval changed either duty")
		}
	}
	restore()
	body := replacementApprovalBody(target)
	body["gap_acceptance"] = "Reviewed independent whole-workspace cover for the removed periods."
	approved := approveReplacement(t, f, secondary, target, body, "loss-review")
	if Str(approved, "replacement_gap_acceptance") == "" {
		t.Fatal("explicit acceptance missing", approved)
	}
}

func TestDutyReplacementWithdrawalRestoresOnlyBeforeCutover(t *testing.T) {
	f, secondary, now := calendarFixture(t)
	source := approvedDuty(t, f, secondary, "withdraw-source")
	*now = now.Add(9 * time.Hour)
	cutover := now.Add(time.Hour)
	target := requestReplacement(t, f, source, secondary, dutyRule(), cutover, "withdraw-target")
	approved := approveReplacement(t, f, secondary, target, replacementApprovalBody(target), "withdraw-approval")
	notice := Object{"site": "Tripoli DC", "stage": 0, "attempts": 0, "created_at": Stamp(*now)}
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.configureNotice(ctx, notice) }); err != nil {
		t.Fatal(err)
	}
	notice["attempts"] = 1
	response := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(target, "id")+"/cancel", Object{}, Num(approved, "version"), "withdraw")
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	cancelled := decodeObject(t, response)
	withdrawal := cancelled["replacement_withdrawal"].(map[string]any)
	source = readDuty(t, f, Str(source, "id"))
	if withdrawal["source_restored"] != true || Str(source, "active_until") != "" || Num(source, "version") != 4 {
		t.Fatal("original duty was not restored atomically", source, cancelled)
	}
	*now = cutover.Add(time.Minute)
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.configureNotice(ctx, notice) }); err != nil {
		t.Fatal(err)
	}
	if Str(notice, "routing_status") != "configured" || Str(notice, "recipient_id") != BootstrapUser {
		t.Fatal("withdrawal invalidated same original duty", notice)
	}
	target = requestReplacement(t, f, source, secondary, dutyRule(), now.Add(time.Hour), "after-target")
	approved = approveReplacement(t, f, secondary, target, replacementApprovalBody(target), "after-approval")
	*now = now.Add(time.Hour)
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(target, "id")+"/cancel", Object{}, Num(approved, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	source = readDuty(t, f, Str(source, "id"))
	if effective(source, *now) || Str(source, "active_until") == "" {
		t.Fatal("post-cutover cancellation revived old duty", source)
	}
}

func TestDutyReplacementAtomicRollbackAndConcurrentReview(t *testing.T) {
	f, secondary, now := calendarFixture(t)
	source := approvedDuty(t, f, secondary, "race-source")
	*now = now.Add(9 * time.Hour)
	cutover := now.Add(time.Hour)
	a := requestReplacement(t, f, source, secondary, dutyRule(), cutover, "race-a")
	b := requestReplacement(t, f, source, secondary, dutyRule(), cutover, "race-b")
	ctx := context.Background()
	forced := errors.New("forced transaction rollback")
	f.store.mu.Lock()
	before := string(Marshal(f.store.mem))
	f.store.mu.Unlock()
	err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		current, err := tx.Get(ctx, "oncall_schedules", Str(a, "id"))
		if err != nil {
			return err
		}
		if err = tx.approveDutyReplacement(ctx, Principal{ID: secondary, Name: "Reviewer"}, Membership{ID: CoreWorkspace, Role: "lead"}, current, replacementApprovalBody(a)); err != nil {
			return err
		}
		return forced
	})
	if err != forced {
		t.Fatal(err)
	}
	f.store.mu.Lock()
	after := string(Marshal(f.store.mem))
	f.store.mu.Unlock()
	if before != after {
		t.Fatal("source/audit/cursor changed after rollback")
	}
	restore := f.asUser(t, secondary)
	defer restore()
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, target := range []Object{a, b} {
		wg.Add(1)
		go func(target Object) {
			defer wg.Done()
			response := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(target, "id")+"/approve", replacementApprovalBody(target), Num(target, "version"), Str(target, "id"))
			codes <- response.Code
		}(target)
	}
	wg.Wait()
	close(codes)
	passed, conflicted := 0, 0
	for code := range codes {
		if code == 200 {
			passed++
		} else if code == 412 {
			conflicted++
		} else {
			t.Fatal("unexpected competing review", code)
		}
	}
	if passed != 1 || conflicted != 1 {
		t.Fatal("competing replacements both activated", passed, conflicted)
	}
	source = readDuty(t, f, Str(source, "id"))
	if Num(source, "version") != 3 || Str(source, "replaced_by_id") == "" {
		t.Fatal(source)
	}
}

func TestDutyReplacementScopeStalenessAndRawReviewTamper(t *testing.T) {
	f, secondary, now := calendarFixture(t)
	source := approvedDuty(t, f, secondary, "tamper-source")
	*now = now.Add(9 * time.Hour)
	body := replacementBody(t, source, secondary, dutyRule(), now.Add(time.Hour))
	for _, change := range []func(Object){func(o Object) { delete(o, "cutover_at") }, func(o Object) { o["site"] = "Foreign" }, func(o Object) { o["replaces_version"] = "invalid" }, func(o Object) { o["cutover_at"] = Stamp(now.Add(-time.Hour)) }} {
		candidate := Clone(body)
		change(candidate)
		response := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules", candidate, 0, ID())
		if response.Code != 400 && response.Code != 404 {
			t.Fatal("invalid replacement accepted", response.Body.String())
		}
	}
	target := requestReplacement(t, f, source, secondary, dutyRule(), now.Add(time.Hour), "tamper-target")
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		o, err := tx.Get(ctx, "oncall_schedules", Str(target, "id"))
		if err != nil {
			return err
		}
		replacementPart(o)["lost_seconds"] = 123
		return tx.Put(ctx, "oncall_schedules", o, Num(o, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	restore := f.asUser(t, secondary)
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(target, "id")+"/approve", replacementApprovalBody(target), 2, true)
	restore()
	if response.Code != 412 || Str(readDuty(t, f, Str(source, "id")), "active_until") != "" {
		t.Fatal("altered raw review accepted", response.Body.String())
	}
	target = requestReplacement(t, f, source, secondary, dutyRule(), now.Add(time.Hour), "stale-target")
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(source, "id")+"/cancel", Object{}, Num(source, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	restore = f.asUser(t, secondary)
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(target, "id")+"/approve", replacementApprovalBody(target), Num(target, "version"), true)
	restore()
	if response.Code != 412 {
		t.Fatal("cancelled source replacement approved", response.Body.String())
	}
}

func TestDutyReplacementRetriesUseCurrentAuthorityAndCannotReviveCancelledSource(t *testing.T) {
	f, secondary, now := calendarFixture(t)
	source := approvedDuty(t, f, secondary, "retry-source")
	*now = now.Add(9 * time.Hour)
	cutover := now.Add(time.Hour)
	body := replacementBody(t, source, secondary, dutyRule(), cutover)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall_schedules"
	response := f.keyed(path, body, 0, "replacement-retry")
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	target := decodeObject(t, response)
	approved := approveReplacement(t, f, secondary, target, replacementApprovalBody(target), "replacement-approval-retry")
	response = f.keyed(path, body, 0, "replacement-retry")
	if response.Code != 201 || Str(decodeObject(t, response), "id") != Str(target, "id") {
		t.Fatal("successful create replay failed after atomic approval", response.Body.String())
	}
	restore := f.asUser(t, secondary)
	response = f.keyed(path+"/"+Str(target, "id")+"/approve", replacementApprovalBody(target), Num(target, "version"), "replacement-approval-retry")
	restore()
	if response.Code != 200 || Num(decodeObject(t, response), "version") != Num(approved, "version") {
		t.Fatal("approval replay repeated cutover", response.Body.String())
	}
	source = readDuty(t, f, Str(source, "id"))
	response = f.do("POST", path+"/"+Str(source, "id")+"/cancel", Object{}, Num(source, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	response = f.do("POST", path+"/"+Str(target, "id")+"/cancel", Object{}, Num(approved, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if Str(readDuty(t, f, Str(source, "id")), "state") != "cancelled" {
		t.Fatal("withdrawal revived cancelled source")
	}
	f.auth.mu.Lock()
	members := f.auth.Memberships[secondary]
	members[0].Role = "viewer"
	f.auth.Memberships[secondary] = members
	f.auth.mu.Unlock()
	response = f.keyed(path, body, 0, "replacement-retry")
	if response.Code != 404 {
		t.Fatal("ineligible recipient replayed replacement", response.Body.String())
	}
}

func TestDutyDifferenceRetainsFractionalLossAndRejectsChangedRoutingIdentity(t *testing.T) {
	base := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	a := []dutyWindow{{start: base, end: base.Add(time.Hour)}}
	b := []dutyWindow{{start: base, end: base.Add(time.Hour - time.Microsecond)}}
	loss, seconds := dutyIntervals(subtractDuty(a, b))
	if len(loss) != 1 || seconds != 1 || Str(loss[0], "starts_at") != "2026-11-02T09:59:59.999999Z" {
		t.Fatal("fractional loss disappeared", loss, seconds)
	}
	source := NewObject(base, Object{"site": "Tripoli DC", "primary_id": ID(), "secondary_id": ID(), "state": "approved", "starts_at": Stamp(base), "ends_at": Stamp(base.Add(time.Hour))})
	if err := freezeDutyBinding(source); err != nil {
		t.Fatal(err)
	}
	notice := Object{"schedule_binding_version": dutyBindingVersion(source), "schedule_definition_sha256": dutyDefinitionHash(source)}
	source["version"] = 2
	source["active_until"] = Stamp(base.Add(30 * time.Minute))
	if !dutyIntentBindingMatches(source, notice) {
		t.Fatal("metadata invalidated same original routing")
	}
	source["primary_id"] = ID()
	if dutyIntentBindingMatches(source, notice) {
		t.Fatal("changed destination accepted under old binding")
	}
}
