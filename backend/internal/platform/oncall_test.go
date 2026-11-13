package platform

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func (f *fixture) coverage(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	secondary := ID()
	f.auth.mu.Lock()
	f.auth.Users[secondary] = User{ID: secondary, Name: "Secondary Operator", Username: "secondary@local", Issuer: "local", Subject: secondary, Active: true}
	f.auth.Memberships[secondary] = []Membership{{ID: CoreWorkspace, Name: "Core network", Role: "lead", State: "active"}}
	f.auth.mu.Unlock()
	err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		schedule := NewObject(tx.now, Object{"name": "Test coverage", "state": "approved", "site": "", "starts_at": Stamp(tx.now.Add(-time.Hour)), "ends_at": Stamp(tx.now.Add(24 * time.Hour)), "primary_id": BootstrapUser, "secondary_id": secondary, "primary_name": "Local Operator", "secondary_name": "Secondary Operator"})
		route := NewObject(tx.now, Object{"name": "Test route", "state": "approved", "site": "", "starts_at": Stamp(tx.now.Add(-time.Hour)), "ends_at": Stamp(tx.now.Add(24 * time.Hour)), "primary_route": "noc.primary", "fallback_route": "noc.fallback", "ack_timeout_seconds": 300})
		if err := tx.Put(ctx, "oncall_schedules", schedule, 0); err != nil {
			return err
		}
		return tx.Put(ctx, "notification_routes", route, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	return secondary
}
func (f *fixture) asUser(t *testing.T, id string) func() {
	t.Helper()
	f.auth.mu.Lock()
	user := f.auth.Users[id]
	f.auth.mu.Unlock()
	token, session, err := f.auth.CreateSession(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	oldCookie, oldUser := f.cookie, f.user
	f.cookie = &http.Cookie{Name: "noc_session", Value: token}
	f.user = Principal{ID: id, Name: user.Name, CSRF: session.CSRF}
	return func() { f.cookie = oldCookie; f.user = oldUser }
}
func TestOncallCreationApprovalScopeAndOverlap(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	ctx := context.Background()
	var start time.Time
	// Existing coverage occupies today, so request the following day.
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { start = tx.now.Add(25 * time.Hour); return nil }); err != nil {
		t.Fatal(err)
	}
	body := Object{"name": "Tomorrow shift", "site": "Tripoli DC", "starts_at": Stamp(start), "ends_at": Stamp(start.Add(8 * time.Hour)), "reason": "Approved duty handoff", "primary_id": BootstrapUser, "secondary_id": secondary}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/oncall_schedules"
	created := f.keyed(path, body, 0, "schedule-new")
	if created.Code != 201 {
		t.Fatal(created.Body.String())
	}
	shift := decodeObject(t, created)
	approve := path + "/" + Str(shift, "id") + "/approve"
	if response := f.do("POST", approve, Object{}, Num(shift, "version"), true); response.Code != 403 {
		t.Fatal("requester self-approved shift", response.Body.String())
	}
	restore := f.asUser(t, secondary)
	response := f.do("POST", approve, Object{}, Num(shift, "version"), true)
	restore()
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	body["name"] = "Overlapping shift"
	created = f.keyed(path, body, 0, "schedule-overlap")
	shift = decodeObject(t, created)
	restore = f.asUser(t, secondary)
	response = f.do("POST", path+"/"+Str(shift, "id")+"/approve", Object{}, Num(shift, "version"), true)
	restore()
	if response.Code != 412 {
		t.Fatal("overlapping coverage approved", response.Body.String())
	}
	foreign := ID()
	f.auth.mu.Lock()
	f.auth.Users[foreign] = User{ID: foreign, Name: "Foreign user", Active: true}
	f.auth.Memberships[foreign] = []Membership{{ID: LabWorkspace, Role: "operator", State: "active"}}
	f.auth.mu.Unlock()
	body["secondary_id"] = foreign
	if response = f.keyed(path, body, 0, "schedule-foreign"); response.Code != 404 {
		t.Fatal("foreign recipient enrolled", response.Body.String())
	}
}

func TestAbsoluteCoordinationRejectsExpiredAndDistantDuty(t *testing.T) {
	for _, kind := range []string{"oncall_schedules", "notification_routes"} {
		t.Run(kind, func(t *testing.T) {
			f, secondary, now := calendarFixture(t)
			original := *now
			horizon := original.Add(366 * 24 * time.Hour)
			body := Object{"name": "Bounded duty", "site": "Tripoli DC", "reason": "Reviewed horizon", "primary_id": BootstrapUser, "secondary_id": secondary}
			if kind == "notification_routes" {
				body = Object{"name": "Bounded route", "site": "Tripoli DC", "reason": "Reviewed horizon", "primary_route": "noc.primary", "fallback_route": "noc.fallback", "ack_timeout_seconds": "60"}
			}
			path := "/api/v1/workspaces/" + CoreWorkspace + "/" + kind
			for _, period := range []struct {
				name       string
				start, end time.Time
			}{
				{"years_ahead_short_shift", original.AddDate(3, 0, 0), original.AddDate(3, 0, 0).Add(time.Hour)},
				{"past_shift", original.Add(-2 * time.Hour), original.Add(-time.Hour)},
				{"ends_now", original.Add(-time.Hour), original},
				{"beyond_horizon", horizon.Add(-time.Hour), horizon.Add(time.Nanosecond)},
				{"overlong_span", original.Add(-time.Hour), horizon},
			} {
				body["starts_at"], body["ends_at"] = Stamp(period.start), Stamp(period.end)
				response := f.keyed(path, body, 0, "bounds-"+period.name)
				if response.Code != 400 {
					t.Fatalf("%s accepted: %s", period.name, response.Body.String())
				}
			}
			body["starts_at"], body["ends_at"] = Stamp(horizon.Add(-time.Hour)), Stamp(horizon)
			response := f.keyed(path, body, 0, "bounds-exact")
			if response.Code != 201 {
				t.Fatal("exact horizon rejected", response.Body.String())
			}
			draft := decodeObject(t, response)
			approve := path + "/" + Str(draft, "id") + "/approve"
			restore := f.asUser(t, secondary)
			defer restore()
			// A backwards clock step makes the stored end exceed the current
			// horizon. Approval must recheck the bound without consuming replay.
			*now = original.Add(-time.Nanosecond)
			response = f.keyed(approve, Object{}, Num(draft, "version"), "bounds-approve")
			if response.Code != 412 {
				t.Fatal("approval ignored current horizon", response.Body.String())
			}
			*now = original
			response = f.keyed(approve, Object{}, Num(draft, "version"), "bounds-approve")
			if response.Code != 200 {
				t.Fatal("rejected approval changed draft/replay state", response.Body.String())
			}
		})
	}
}
func TestUnconfiguredCoverageCannotDispatchAndRecipientRevocationStopsSend(t *testing.T) {
	f := newFixture(t)
	p := &testPager{}
	ctx := context.Background()
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "no-coverage", p); err != ErrNotFound {
		t.Fatal(err)
	}
	if len(p.sent) > 0 {
		t.Fatal("unconfigured coverage dispatched")
	}
	f.coverage(t)
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "covered", p); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	user := f.auth.Users[BootstrapUser]
	user.Active = false
	f.auth.Users[BootstrapUser] = user
	f.auth.mu.Unlock()
	before := len(p.sent)
	err := f.store.DispatchOne(ctx, CoreWorkspace, "revoked", p)
	if err != ErrNotFound {
		t.Fatal(err)
	}
	if len(p.sent) != before {
		t.Fatal("revoked recipient was paged")
	}
}

func TestRouteApprovalRejectsOverlapURLDestinationsAndScopedGlobalCoverage(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	now := time.Now()
	path := "/api/v1/workspaces/" + CoreWorkspace + "/notification_routes"
	body := Object{"name": "Future route", "site": "Tripoli DC", "starts_at": Stamp(now.Add(25 * time.Hour)), "ends_at": Stamp(now.Add(30 * time.Hour)), "reason": "Reviewed gateway enrollment", "primary_route": "noc.primary", "fallback_route": "noc.secondary", "ack_timeout_seconds": "60"}
	response := f.keyed(path, body, 0, "route-create")
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	route := decodeObject(t, response)
	restore := f.asUser(t, secondary)
	response = f.do("POST", path+"/"+Str(route, "id")+"/approve", Object{}, Num(route, "version"), true)
	restore()
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	response = f.keyed(path, body, 0, "overlapping-route")
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	route = decodeObject(t, response)
	restore = f.asUser(t, secondary)
	response = f.do("POST", path+"/"+Str(route, "id")+"/approve", Object{}, Num(route, "version"), true)
	restore()
	if response.Code != 412 {
		t.Fatal("overlapping route approved", response.Body.String())
	}
	body["primary_route"] = "https://unapproved.local/page"
	if response = f.keyed(path, body, 0, "url-destination"); response.Code != 400 {
		t.Fatal("URL accepted as route reference", response.Body.String())
	}
	body["primary_route"] = "noc.primary"
	body["site"] = ""
	f.auth.mu.Lock()
	memberships := f.auth.Memberships[BootstrapUser]
	memberships[0].Sites = []string{"Tripoli DC"}
	f.auth.Memberships[BootstrapUser] = memberships
	f.auth.mu.Unlock()
	if response = f.keyed(path, body, 0, "scoped-global-route"); response.Code != 404 {
		t.Fatal("scoped administrator requested global route", response.Body.String())
	}
	if response = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/oncall-members?site=Other", nil, 0, true); response.Code != 403 {
		t.Fatal("scoped administrator discovered foreign responders", response.Body.String())
	}
}
