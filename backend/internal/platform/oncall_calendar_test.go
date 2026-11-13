package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	calendar "noc.local/platform/internal/oncall"
)

func dutyRule() calendar.Rule {
	return calendar.Rule{SchemaVersion: 1, Frequency: "weekly", Timezone: "UTC", StartsOn: "2026-11-02", EndsOn: "2026-11-16", AnchorDate: "2026-11-02", IntervalWeeks: 1, Weekdays: []int{1}, StartTime: "09:00", EndTime: "17:00", AmbiguousTime: "reject", NonexistentTime: "reject", Exceptions: []calendar.Exception{}}
}

func calendarFixture(t *testing.T) (*fixture, string, *time.Time) {
	f := newFixture(t)
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	f.store.Clock = func() time.Time { return now }
	secondary := f.coverage(t)
	return f, secondary, &now
}

func requestDuty(t *testing.T, f *fixture, secondary string, rule calendar.Rule, key string) Object {
	t.Helper()
	raw, _ := json.Marshal(rule)
	compiled, err := calendar.Compile(rule)
	if err != nil {
		t.Fatal(err)
	}
	response := f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules", Object{"name": "Weekly DC duty", "site": "Tripoli DC", "primary_id": BootstrapUser, "secondary_id": secondary, "reason": "Reviewed recurring duty", "recurrence_json": string(raw), "calendar_preview_sha256": compiled.SHA256}, 0, key)
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	return decodeObject(t, response)
}

func approveDuty(t *testing.T, f *fixture, reviewer string, duty Object) {
	t.Helper()
	restore := f.asUser(t, reviewer)
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(duty, "id")+"/approve", Object{}, Num(duty, "version"), true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
}

func TestRecurringDutyPreviewCreationAndIndependentApproval(t *testing.T) {
	f, secondary, now := calendarFixture(t)
	rule := dutyRule()
	raw, _ := json.Marshal(rule)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall-calendar/preview"
	r := f.do("POST", path, Object{"site": "Tripoli DC", "recurrence_json": string(raw)}, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	preview := decodeObject(t, r)
	duty := requestDuty(t, f, secondary, rule, "recurring-duty")
	compiled, err := calendar.Read(Marshal(duty["calendar"]))
	if err != nil || compiled.SHA256 != Str(preview, "sha256") || len(compiled.Occurrences) != 3 {
		t.Fatal("preview/create mismatch", err, duty)
	}
	path = "/api/v1/workspaces/" + CoreWorkspace + "/oncall_schedules/" + Str(duty, "id") + "/approve"
	if r = f.do("POST", path, Object{}, Num(duty, "version"), true); r.Code != 403 {
		t.Fatal("self approved recurring calendar", r.Body.String())
	}
	approveDuty(t, f, secondary, duty)
	*now = now.Add(10 * time.Hour)
	err = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		_, schedule, err := tx.routeAndSchedule(context.Background(), "Tripoli DC")
		if err != nil {
			return err
		}
		if Str(schedule, "id") != Str(duty, "id") {
			t.Fatal("recurring exact-site duty did not shadow global")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRecurringApprovalChecksActualOccurrencesAndReviewedExceptions(t *testing.T) {
	f, secondary, _ := calendarFixture(t)
	rule := dutyRule()
	rule.Exceptions = []calendar.Exception{{Date: "2026-11-09", Action: "skip", Reason: "Holiday replacement"}}
	duty := requestDuty(t, f, secondary, rule, "exception-duty")
	approveDuty(t, f, secondary, duty)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall_schedules"
	for _, shift := range []struct {
		name, start, end string
		code             int
	}{{"Tuesday", "2026-11-03T09:00:00Z", "2026-11-03T17:00:00Z", 200}, {"Holiday replacement", "2026-11-09T09:00:00Z", "2026-11-09T17:00:00Z", 200}, {"Monday overlap", "2026-11-16T10:00:00Z", "2026-11-16T11:00:00Z", 412}, {"Exact end handoff", "2026-11-16T17:00:00Z", "2026-11-16T18:00:00Z", 200}} {
		body := Object{"name": shift.name, "site": "Tripoli DC", "starts_at": shift.start, "ends_at": shift.end, "primary_id": BootstrapUser, "secondary_id": secondary, "reason": "Reviewed handoff"}
		r := f.keyed(path, body, 0, shift.name)
		if r.Code != 201 {
			t.Fatal(r.Body.String())
		}
		created := decodeObject(t, r)
		restore := f.asUser(t, secondary)
		r = f.do("POST", path+"/"+Str(created, "id")+"/approve", Object{}, Num(created, "version"), true)
		restore()
		if r.Code != shift.code {
			t.Fatalf("%s expected %d: %s", shift.name, shift.code, r.Body.String())
		}
	}
}

func TestRecurringIntentCannotRebindToLaterOccurrence(t *testing.T) {
	f, secondary, now := calendarFixture(t)
	duty := requestDuty(t, f, secondary, dutyRule(), "bind-duty")
	approveDuty(t, f, secondary, duty)
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.All(ctx, "notification_routes")
		if err != nil {
			return err
		}
		for _, r := range rows {
			r["ends_at"] = "2026-11-20T00:00:00Z"
			if err := tx.Put(ctx, "notification_routes", r, Num(r, "version")); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(10 * time.Hour)
	notice := Object{"site": "Tripoli DC", "attempts": 0, "stage": 0, "created_at": Stamp(*now)}
	configure := func() {
		t.Helper()
		if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.configureNotice(ctx, notice) }); err != nil {
			t.Fatal(err)
		}
	}
	configure()
	if Str(notice, "routing_status") != "configured" || Str(notice, "schedule_occurrence_end") != "2026-11-02T17:00:00Z" {
		t.Fatal(notice)
	}
	notice["attempts"] = 1
	*now = now.Add(7 * time.Hour)
	configure()
	if Str(notice, "routing_status") != "attempted_policy_unavailable" {
		t.Fatal("exact occurrence end sent", notice)
	}
	*now = now.Add(6*24*time.Hour + 17*time.Hour)
	configure()
	if Str(notice, "routing_status") != "attempted_policy_unavailable" || Str(notice, "schedule_occurrence_start") != "2026-11-02T09:00:00Z" {
		t.Fatal("later recurring occurrence rebound original intent", notice)
	}
	notice["attempts"] = 0
	configure()
	if Str(notice, "routing_status") != "configured" || Str(notice, "schedule_occurrence_start") != "2026-11-09T09:00:00Z" {
		t.Fatal("new intent did not use current occurrence", notice)
	}
}

func TestCalendarProjectionUsesSitePrecedenceGapsAndCurrentAuthority(t *testing.T) {
	f, secondary, _ := calendarFixture(t)
	duty := requestDuty(t, f, secondary, dutyRule(), "projection-duty")
	approveDuty(t, f, secondary, duty)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall-calendar?site=Tripoli+DC&from=2026-11-02T08%3A00%3A00Z&to=2026-11-03T01%3A00%3A00Z"
	r := f.do("GET", path, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	projection := decodeObject(t, r)
	segments := projection["segments"].([]any)
	if len(segments) != 4 || Str(segments[1].(map[string]any), "schedule_id") != Str(duty, "id") || Str(segments[3].(map[string]any), "status") != "coverage_gap" {
		t.Fatal(projection)
	}
	f.auth.mu.Lock()
	u := f.auth.Users[secondary]
	u.Active = false
	f.auth.Users[secondary] = u
	f.auth.mu.Unlock()
	r = f.do("GET", path, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	projection = decodeObject(t, r)
	for _, raw := range projection["segments"].([]any) {
		segment := raw.(map[string]any)
		if Str(segment, "schedule_id") == Str(duty, "id") && Str(segment, "status") != "recipient_unavailable" {
			t.Fatal("revoked responder forecast as available", segment)
		}
	}
	f.auth.mu.Lock()
	m := f.auth.Memberships[BootstrapUser]
	m[0].Sites = []string{"Tripoli DC"}
	f.auth.Memberships[BootstrapUser] = m
	f.auth.mu.Unlock()
	for _, q := range []string{"site=Foreign", ""} {
		r = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/oncall-calendar?from=2026-11-02T00:00:00Z&to=2026-11-03T00:00:00Z&"+q, nil, 0, true)
		if r.Code != 403 {
			t.Fatal("foreign/global calendar leaked", r.Body.String())
		}
	}
}

func TestCalendarRejectsMalformedDefinitionTamperAndUnqualifiedQueries(t *testing.T) {
	f, secondary, _ := calendarFixture(t)
	duty := requestDuty(t, f, secondary, dutyRule(), "tamper-duty")
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		o, err := tx.Get(ctx, "oncall_schedules", Str(duty, "id"))
		if err != nil {
			return err
		}
		c := o["calendar"].(map[string]any)
		c["sha256"] = "forged"
		return tx.Put(ctx, "oncall_schedules", o, Num(o, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	restore := f.asUser(t, secondary)
	r := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(duty, "id")+"/approve", Object{}, 2, true)
	restore()
	if r.Code != 412 {
		t.Fatal("changed preview approved", r.Body.String())
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall-calendar"
	for _, query := range []string{"", "?from=2026-11-02&to=2026-11-03", "?from=2026-11-02T00:00:00Z&to=2026-12-20T00:00:00Z", "?from=2026-11-02T00:00:00Z&to=2026-11-03T00:00:00Z&unknown=1", "?from=2026-11-02T00:00:00Z&from=2026-11-02T00:00:00Z&to=2026-11-03T00:00:00Z"} {
		r = f.do("GET", path+query, nil, 0, true)
		if r.Code != 400 {
			t.Fatal("invalid query accepted", query, r.Body.String())
		}
	}
	raw, _ := json.Marshal(dutyRule())
	r = f.keyed("/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules", Object{"name": "Conflicting modes", "reason": "Invalid", "primary_id": BootstrapUser, "secondary_id": secondary, "starts_at": "2026-11-02T00:00:00Z", "recurrence_json": string(raw)}, 0, "invalid-modes")
	if r.Code != 400 {
		t.Fatal(r.Body.String())
	}
	request := httptest.NewRequest("POST", path+"/preview", bytes.NewReader(Marshal(Object{"site": "Tripoli DC", "recurrence_json": string(raw)})))
	request.AddCookie(f.cookie)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://noc.test")
	request.Header.Set("X-CSRF-Token", "incorrect")
	response := httptest.NewRecorder()
	f.s.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatal("preview bypassed CSRF", response.Body.String())
	}
	// Equivalent timestamp offsets produce one set of sweep boundaries.
	r = f.do("GET", path+"?site=Other&from="+url.QueryEscape("2026-11-02T10:00:00+02:00")+"&to="+url.QueryEscape("2026-11-02T11:00:00+02:00"), nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
}

func TestCalendarProjectionRejectsAmbiguityAndOversizedResults(t *testing.T) {
	f, secondary, _ := calendarFixture(t)
	ctx := context.Background()
	from := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	row := Object{"id": ID(), "version": 1, "state": "approved", "site": "Tripoli DC", "starts_at": Stamp(from), "ends_at": Stamp(to), "primary_id": BootstrapUser, "secondary_id": secondary}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		r, err := tx.projectOncallCalendar(ctx, []Object{row, Clone(row)}, "Tripoli DC", from, to)
		if err != nil {
			return err
		}
		if Str(r["segments"].([]Object)[0], "status") != "ambiguous_coverage" {
			t.Fatal(r)
		}
		many := make([]Object, 2049)
		for i := range many {
			many[i] = row
		}
		_, err = tx.projectOncallCalendar(ctx, many, "Tripoli DC", from, to)
		if err != errCalendarLimit {
			t.Fatal("partial oversized calendar", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentRecurringApprovalsSerializeOverlap(t *testing.T) {
	f, secondary, _ := calendarFixture(t)
	a := requestDuty(t, f, secondary, dutyRule(), "concurrent-a")
	b := requestDuty(t, f, secondary, dutyRule(), "concurrent-b")
	restore := f.asUser(t, secondary)
	defer restore()
	results := make(chan int, 2)
	var wg sync.WaitGroup
	for _, duty := range []Object{a, b} {
		wg.Add(1)
		go func(duty Object) {
			defer wg.Done()
			response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/oncall_schedules/"+Str(duty, "id")+"/approve", Object{}, Num(duty, "version"), true)
			results <- response.Code
		}(duty)
	}
	wg.Wait()
	close(results)
	approved, conflicts := 0, 0
	for code := range results {
		if code == 200 {
			approved++
		} else if code == 412 {
			conflicts++
		} else {
			t.Fatal("unexpected approval status", code)
		}
	}
	if approved != 1 || conflicts != 1 {
		t.Fatal("overlapping calendars both approved", approved, conflicts)
	}
}

func TestCalendarPreviewBindingAndReplayRespectCurrentRecipientAuthority(t *testing.T) {
	f, secondary, _ := calendarFixture(t)
	rule := dutyRule()
	raw, _ := json.Marshal(rule)
	compiled, err := calendar.Compile(rule)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall_schedules"
	body := Object{"name": "Preview-bound duty", "site": "Tripoli DC", "reason": "Approved roster", "primary_id": BootstrapUser, "secondary_id": secondary, "recurrence_json": string(raw), "calendar_preview_sha256": "outdated"}
	response := f.keyed(path, body, 0, "preview-binding")
	if response.Code != 400 {
		t.Fatal("unbound preview accepted", response.Body.String())
	}
	body["calendar_preview_sha256"] = compiled.SHA256
	response = f.keyed(path, body, 0, "preview-binding")
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	f.auth.mu.Lock()
	user := f.auth.Users[secondary]
	user.Active = false
	f.auth.Users[secondary] = user
	f.auth.mu.Unlock()
	response = f.keyed(path, body, 0, "preview-binding")
	if response.Code != 404 {
		t.Fatal("revoked recipient bypassed authority on replay", response.Body.String())
	}
	rule.StartsOn = "2027-11-01"
	rule.EndsOn = "2027-11-15"
	rule.AnchorDate = "2027-11-01"
	raw, _ = json.Marshal(rule)
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/oncall-calendar/preview", Object{"site": "Tripoli DC", "recurrence_json": string(raw)}, 0, true)
	if response.Code != 400 {
		t.Fatal("unbounded future preview accepted", response.Body.String())
	}
}
