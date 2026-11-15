package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

type explorerProbeBackend struct {
	*logTestBackend
	hook func()
}

func (b *explorerProbeBackend) Search(ctx context.Context, req logintel.SearchRequest) (logintel.SearchResult, error) {
	result, err := b.logTestBackend.Search(ctx, req)
	if b.hook != nil {
		b.hook()
	}
	return result, err
}

func TestLogPatternsPaginationScopeAndBudget(t *testing.T) {
	f, b := newLogsFixture(t)
	now := time.Now().UTC().Add(-time.Minute)
	for i := 0; i < 5010; i++ {
		e := logintel.Event{EventID: fmt.Sprintf("00000000-0000-0000-0000-%012d", i), WorkspaceID: CoreWorkspace, Site: "Tripoli", Timestamp: now, Message: "Failed password for root from 192.0.2.1 port 42 ssh2", Application: "sshd"}
		b.events[CoreWorkspace+"/"+e.EventID] = e
	}
	b.events["foreign"] = logintel.Event{EventID: ID(), WorkspaceID: ID(), Timestamp: now, Message: "foreign secret"}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/logs/patterns"
	if w := f.do("GET", base, nil, 0, false); w.Code != 401 {
		t.Fatal(w.Code)
	}
	w := f.do("GET", base, nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	o := decodeObject(t, w)
	if Num(o, "examined") != 5000 || o["complete"] != false || len(o["items"].([]any)) != 1 || strings.Contains(w.Body.String(), "foreign secret") {
		t.Fatal("bad scan boundary", w.Body.String())
	}
	for _, suffix := range []string{"?cursor=1", "?q=workspace_id:foreign", "?q=x&q=y"} {
		if w := f.do("GET", base+suffix, nil, 0, true); w.Code != 400 {
			t.Fatal(suffix, w.Code)
		}
	}
	w = f.do("GET", base+"?q="+url.QueryEscape("message:nevermatches"), nil, 0, true)
	o = decodeObject(t, w)
	if Num(o, "examined") != 0 || o["complete"] != true {
		t.Fatal(w.Body.String())
	}
}

func TestLogPatternsRechecksMembershipAfterSearch(t *testing.T) {
	f, b := newLogsFixture(t)
	f.s.Logs.Backend = &explorerProbeBackend{logTestBackend: b, hook: func() { f.auth.mu.Lock(); f.auth.Memberships[f.user.ID] = nil; f.auth.mu.Unlock() }}
	w := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/patterns", nil, 0, true)
	if w.Code == 200 {
		t.Fatal("revoked membership disclosed patterns")
	}
}

type cancelTailWriter struct {
	*httptest.ResponseRecorder
	cancel context.CancelFunc
}

func (w *cancelTailWriter) Flush() { w.ResponseRecorder.Flush(); w.cancel() }

func TestLogTailSnapshotStripsOriginalsAndDisclosesOverflow(t *testing.T) {
	f, b := newLogsFixture(t)
	now := time.Now().Add(-time.Minute)
	for i := 0; i < 101; i++ {
		e := logintel.Event{EventID: fmt.Sprintf("00000000-0000-0000-0000-%012d", i), WorkspaceID: CoreWorkspace, Site: "Tripoli", Timestamp: now, Message: "visible", RawMessage: "SECRET ORIGINAL", RawBase64: "SECRET BASE64", StructuredFields: map[string]any{}}
		b.events[CoreWorkspace+"/"+e.EventID] = e
	}
	b.events["foreign"] = logintel.Event{EventID: ID(), WorkspaceID: ID(), Timestamp: now, Message: "foreign secret"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := httptest.NewRequest("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/tail?hours=1", nil).WithContext(ctx)
	r.AddCookie(f.cookie)
	w := &cancelTailWriter{ResponseRecorder: httptest.NewRecorder(), cancel: cancel}
	f.s.ServeHTTP(w, r)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") || strings.Contains(w.Body.String(), "SECRET") || strings.Contains(w.Body.String(), "foreign secret") {
		t.Fatal(w.Code, w.Body.String())
	}
	var frame Object
	for _, line := range strings.Split(w.Body.String(), "\n") {
		if strings.HasPrefix(line, "data: ") {
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &frame); err != nil {
				t.Fatal(err)
			}
		}
	}
	if frame["overflow"] != true || len(frame["events"].([]any)) != 100 {
		t.Fatal("overflow not disclosed")
	}
	if len(f.s.Logs.TailRequests) != 0 || len(f.s.Logs.Requests) != 0 {
		t.Fatal("stream slot leaked")
	}
}

func TestLogTailRevocationBeforeOutputAndInvalidParameters(t *testing.T) {
	f, b := newLogsFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/logs/tail"
	for _, suffix := range []string{"", "?hours=0", "?hours=745", "?hours=1&hours=2", "?hours=1&case_sensitive=maybe", "?hours=1&q=workspace_id:foreign"} {
		if w := f.do("GET", base+suffix, nil, 0, true); w.Code != 400 {
			t.Fatal(suffix, w.Code)
		}
	}
	if w := f.do("GET", base+"?hours=1", nil, 0, false); w.Code != 401 {
		t.Fatal(w.Code)
	}
	f.s.Logs.Backend = &explorerProbeBackend{logTestBackend: b, hook: func() { _ = f.auth.Logout(context.Background(), f.cookie.Value) }}
	w := f.do("GET", base+"?hours=1", nil, 0, true)
	if strings.Contains(w.Body.String(), "event: snapshot") {
		t.Fatal("revoked session disclosed a frame")
	}
}
