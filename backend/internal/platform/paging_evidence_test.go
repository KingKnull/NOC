package platform

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func evidenceURL(id string) string {
	return "/api/v1/workspaces/" + CoreWorkspace + "/notifications/" + id + "/paging-evidence"
}

func evidenceEvents(t *testing.T, out Object) Object {
	t.Helper()
	return Object(out["events"].(map[string]any))
}

func TestPagingEvidencePaginatesFullRetainedHistoryWithMetadataOnly(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	pager := &testPager{}
	if err := f.store.DispatchOne(context.Background(), CoreWorkspace, "evidence-worker", pager); err != nil {
		t.Fatal(err)
	}
	id := pager.sent[0]
	site := Str(readPage(t, f, id), "site")
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 123; i++ {
			if err := tx.Audit(context.Background(), "gateway.primary", "notification.callback", id, Object{"callback_id": fmt.Sprint(i), "state": "failed", "body": "private-evidence-marker", "credential": "private-evidence-marker"}); err != nil {
				return err
			}
		}
		return tx.Audit(context.Background(), "operator", "unrelated.secret", id, Object{"body": "private-evidence-marker"})
	}); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "operator"
	f.auth.Memberships[f.user.ID][0].Sites = []string{site}
	f.auth.mu.Unlock()
	seen := map[string]bool{}
	cursor := ""
	total := 0
	for pageNumber := 0; ; pageNumber++ {
		path := evidenceURL(id)
		if cursor != "" {
			path += "?cursor=" + url.QueryEscape(cursor)
		}
		r := f.do("GET", path, nil, 0, true)
		if r.Code != 200 || strings.Contains(r.Body.String(), "private-evidence-marker") {
			t.Fatal("history unavailable or arbitrary audit fields exported", r.Code, r.Body.String())
		}
		out := decodeObject(t, r)
		events := evidenceEvents(t, out)
		total = int(Num(events, "total"))
		items := events["items"].([]any)
		if len(items) > pagingEvidenceLimit || Num(events, "limit") != pagingEvidenceLimit {
			t.Fatal("unbounded history page")
		}
		for _, raw := range items {
			item := Object(raw.(map[string]any))
			if seen[Str(item, "id")] {
				t.Fatal("equal-clock continuation duplicated events")
			}
			seen[Str(item, "id")] = true
			if Str(item, "action") == "notification.callback" && Str(item, "delivery_binding") != "unbound" {
				t.Fatal("legacy event acquired a fabricated delivery identity")
			}
		}
		cursor = Str(events, "next_cursor")
		if events["more_available"] != (cursor != "") {
			t.Fatal("continuation metadata inconsistent")
		}
		if cursor == "" {
			break
		}
		if pageNumber > 5 {
			t.Fatal("pagination did not terminate")
		}
	}
	if total < 125 || len(seen) != total {
		t.Fatal("retained events dropped", len(seen), total)
	}
}

func TestPagingEvidenceRequiresBothEndpointsAndCurrentCursorAuthority(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	p := &testPager{}
	if err := f.store.DispatchOne(context.Background(), CoreWorkspace, "authority-worker", p); err != nil {
		t.Fatal(err)
	}
	id := p.sent[0]
	site := Str(readPage(t, f, id), "site")
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < 51; i++ {
			if err := tx.Audit(context.Background(), "worker", "notification.retry", id, Object{}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := f.do("GET", evidenceURL(id), nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	cursor := Str(evidenceEvents(t, decodeObject(t, r)), "next_cursor")
	for _, query := range []string{"?limit=500", "?cursor=bad", "?cursor=x&cursor=y"} {
		if r := f.do("GET", evidenceURL(id)+query, nil, 0, true); r.Code != 400 {
			t.Fatal("unsafe query accepted", query, r.Code)
		}
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "operator"
	f.auth.Memberships[f.user.ID][0].Sites = []string{site}
	f.auth.mu.Unlock()
	if r := f.do("GET", evidenceURL(id)+"?cursor="+url.QueryEscape(cursor), nil, 0, true); r.Code != 400 {
		t.Fatal("cursor survived changed authority", r.Code)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		notice, err := tx.Get(context.Background(), "notifications", id)
		if err != nil {
			return err
		}
		alert, err := tx.Get(context.Background(), "alerts", Str(notice, "alert_id"))
		if err != nil {
			return err
		}
		alert["site"] = site + " outside-scope"
		return tx.Put(context.Background(), "alerts", alert, Num(alert, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	if r := f.do("GET", evidenceURL(id), nil, 0, true); r.Code != 404 {
		t.Fatal("notification granted hidden alert evidence access", r.Code)
	}
	if r := f.do("GET", evidenceURL(id), nil, 0, false); r.Code != 401 {
		t.Fatal("unauthenticated history read", r.Code)
	}
}

func TestPagingEvidenceRetiredCallbacksPreserveOriginalSnapshotsAndCurrentDelivery(t *testing.T) {
	f, reviewer, now, original := reconciliationFixture(t)
	_ = repairedDutyRecipient(t, f, original)
	approved := approveResend(t, f, reviewer, proposeResend(t, f, original, "evidence-draft"), "evidence-approval")
	token := strings.Repeat("f", 32)
	t.Setenv("NOC_FALLBACK_PAGING_CALLBACK_TOKEN", token)
	t.Setenv("NOC_PAGING_CALLBACK_WORKSPACES", CoreWorkspace)
	body := pagingCallback{CallbackID: "evidence-late-original", Workspace: CoreWorkspace, Notification: Str(original, "id"), State: "delivered", StateVersion: 99, OccurredAt: *now}
	if r := f.callback(body, token, "fallback"); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	r := f.do("GET", evidenceURL(Str(original, "id")), nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	out := decodeObject(t, r)
	deliveries := out["deliveries"].([]any)
	current, historical := Object(deliveries[0].(map[string]any)), Object(deliveries[1].(map[string]any))
	if Str(current, "delivery_id") != deliveryIdentity(approved) || Str(current, "delivery_state") != "" || current["historical"] != false || Str(historical, "delivery_state") != "delivered" || historical["historical"] != true || Str(historical, "ack_deadline_at") != Str(original, "ack_deadline_at") {
		t.Fatal("historical delivery contaminated current state or lost deadline", deliveries)
	}
	found := false
	for _, raw := range evidenceEvents(t, out)["items"].([]any) {
		event := Object(raw.(map[string]any))
		if Str(event, "callback_id") == body.CallbackID {
			found = Str(event, "delivery_binding") == "historical" && Str(event, "disposition") == "historical_recorded" && Str(event, "occurred_at") == Stamp(*now)
		}
	}
	if !found {
		t.Fatal("callback provenance missing", out)
	}
	history, err := deliveryHistory(readPage(t, f, Str(original, "id")))
	if err != nil || Str(deliveryPart(history[0], "snapshot"), "delivery_state") != "ambiguous" {
		t.Fatal("read or callback changed retained original", err)
	}
}

func TestPagingEvidenceLostResponseCannotFabricateAcceptanceAndInterruptedClaimsRemain(t *testing.T) {
	for _, mode := range []string{"delivered_callback", "expired_lease"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			f.coverage(t)
			now := time.Now().UTC()
			f.store.Clock = func() time.Time { return now }
			token := strings.Repeat("e", 32)
			t.Setenv("NOC_PAGING_CALLBACK_TOKEN", token)
			var id string
			pager := pageFunc(func(_ context.Context, notice Object) error {
				id = Str(notice, "id")
				if mode == "delivered_callback" {
					body := pagingCallback{CallbackID: "lost-response-delivery", Workspace: CoreWorkspace, Notification: id, State: "delivered", StateVersion: 1, OccurredAt: now}
					if r := f.callback(body, token, "primary"); r.Code != 200 {
						t.Fatal(r.Code, r.Body.String())
					}
				} else {
					now = now.Add(time.Minute)
				}
				return errors.New("private transport response")
			})
			err := f.store.DispatchOne(context.Background(), CoreWorkspace, "evidence-interruption", pager)
			if (mode == "expired_lease" && err != ErrConflict) || (mode != "expired_lease" && err != nil) {
				t.Fatal(err)
			}
			r := f.do("GET", evidenceURL(id), nil, 0, true)
			if r.Code != 200 || strings.Contains(r.Body.String(), "private transport response") {
				t.Fatal(r.Code, r.Body.String())
			}
			out := decodeObject(t, r)
			current := Object(out["deliveries"].([]any)[0].(map[string]any))
			if Str(current, "gateway_accepted_at") != "" {
				t.Fatal("failed response fabricated gateway acceptance")
			}
			claims, results := 0, 0
			for _, raw := range evidenceEvents(t, out)["items"].([]any) {
				event := Object(raw.(map[string]any))
				if Str(event, "action") == "notification.dispatch_claimed" {
					claims++
				}
				if Str(event, "send_result") == "unconfirmed" {
					results++
				}
			}
			if claims != 1 || (mode == "expired_lease" && results != 0) || (mode == "delivered_callback" && (results != 1 || Str(current, "delivery_state") != "delivered")) {
				t.Fatal("interrupted or callback result history misrepresented", out)
			}
		})
	}
}

func TestPagingEvidenceRejectsChangedRetiredOriginalAndInvalidCurrentReview(t *testing.T) {
	for _, target := range []string{"retired_original", "current_review"} {
		t.Run(target, func(t *testing.T) {
			f, reviewer, _, original := reconciliationFixture(t)
			approved := approveResend(t, f, reviewer, proposeResend(t, f, original, "integrity-draft"), "integrity-approval")
			if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				row, err := tx.Get(context.Background(), "notifications", Str(approved, "id"))
				if err != nil {
					return err
				}
				if target == "retired_original" {
					history, err := deliveryHistory(row)
					if err != nil {
						return err
					}
					deliveryPart(history[0], "snapshot")["recipient_name"] = "changed original"
					row["delivery_history"] = history
				} else {
					row["reviewed_delivery_binding_sha256"] = strings.Repeat("0", 64)
				}
				return tx.Put(context.Background(), "notifications", row, Num(row, "version"))
			}); err != nil {
				t.Fatal(err)
			}
			if r := f.do("GET", evidenceURL(Str(approved, "id")), nil, 0, true); r.Code != 412 || strings.Contains(r.Body.String(), "deliveries") {
				t.Fatal("invalid delivery evidence returned a reassuring partial projection", r.Code, r.Body.String())
			}
		})
	}
}

func TestPagingAuditProjectionProductionSQLStandalone(t *testing.T) {
	bin := os.Getenv("NOC_PG_BIN")
	if bin == "" {
		bin = "/usr/lib/postgresql/17/bin"
	}
	if _, err := os.Stat(filepath.Join(bin, "postgres")); err != nil || os.Geteuid() == 0 {
		t.Skip("PostgreSQL 17 standalone binaries and non-root user required")
	}
	data := filepath.Join(t.TempDir(), "data")
	if output, err := exec.Command(filepath.Join(bin, "initdb"), "-D", data, "--no-locale", "--encoding=UTF8", "--auth=reject").CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	id := "79000000-0000-4000-8000-000000000001"
	var sql strings.Builder
	sql.WriteString("CREATE TABLE audit_records(workspace_id uuid,id uuid,created_at timestamptz,actor text,action text,resource_id text,data jsonb);\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&sql, "INSERT INTO audit_records VALUES('%s','79000000-0000-4000-8000-%012d','2026-11-13T12:00:00Z','worker','notification.retry','%s','{\"delivery_id\":\"%s\",\"attempts\":2,\"body\":\"private-marker\"}');\n", CoreWorkspace, i, id, id)
	}
	query := pagingAuditQuery()
	bindings := map[string]string{"$1": "'" + CoreWorkspace + "'::uuid", "$2": "'" + id + "'", "$3": "ARRAY['notification.retry']::text[]", "$4": "NULL", "$5": "'" + id + "'", "$6": "51"}
	for key, value := range bindings {
		query = strings.ReplaceAll(query, key, value)
	}
	fmt.Fprintf(&sql, "DO $check$ DECLARE amount integer; leaked boolean; BEGIN SELECT count(*),bool_or(q::text LIKE '%%private-marker%%') INTO amount,leaked FROM (%s) q; IF amount<>51 OR leaked THEN RAISE EXCEPTION 'paging projection mismatch'; END IF; END $check$;\n", query)
	query = pagingAuditQuery()
	bindings["$4"], bindings["$5"] = "'2026-11-13T12:00:00Z'", "'79000000-0000-4000-8000-000000000010'"
	for key, value := range bindings {
		query = strings.ReplaceAll(query, key, value)
	}
	fmt.Fprintf(&sql, "DO $check$ DECLARE amount integer; BEGIN SELECT count(*) INTO amount FROM (%s) q; IF amount<>9 THEN RAISE EXCEPTION 'paging equal-clock continuation mismatch'; END IF; END $check$;\n", query)
	command := exec.Command(filepath.Join(bin, "postgres"), "--single", "-j", "-D", data, "postgres")
	command.Stdin = strings.NewReader(sql.String() + "\n\n")
	output, err := command.CombinedOutput()
	if err != nil || strings.Contains(string(output), "ERROR:") || strings.Contains(string(output), "FATAL:") {
		t.Fatal(err, string(output))
	}
}
