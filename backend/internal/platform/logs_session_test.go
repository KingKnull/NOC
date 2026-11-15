package platform

import (
	"context"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

// This index fixture changes authentication only after returning scoped data,
// reproducing revocation while an external query is in flight.
type logSessionBackend struct {
	*logTestBackend
	afterQuery func()
}

func (b *logSessionBackend) Search(ctx context.Context, req logintel.SearchRequest) (logintel.SearchResult, error) {
	out, err := b.logTestBackend.Search(ctx, req)
	b.afterQuery()
	return out, err
}

func (b *logSessionBackend) Get(ctx context.Context, scope logintel.Scope, id string) (logintel.Event, error) {
	out, err := b.logTestBackend.Get(ctx, scope, id)
	b.afterQuery()
	return out, err
}

func (b *logSessionBackend) Analytics(ctx context.Context, req logintel.SearchRequest, _ time.Duration) (logintel.Analytics, error) {
	out, err := b.logTestBackend.Search(ctx, req)
	b.afterQuery()
	return logintel.Analytics{TotalEvents: out.Count}, err
}

func (b *logSessionBackend) Health(ctx context.Context) logintel.BackendHealth {
	out := b.logTestBackend.Health(ctx)
	b.afterQuery()
	return out
}

func TestLogQueryRechecksOriginatingSessionAfterStoreResponse(t *testing.T) {
	for _, endpoint := range []string{"search", "patterns", "export?format=json", "export?format=csv", "events/event-id", "analytics/overview", "health"} {
		for _, change := range []string{"unchanged", "logout", "expired", "replacement_session"} {
			t.Run(endpoint+"/"+change, func(t *testing.T) {
				f, backend := newLogsFixture(t)
				event := logintel.Event{EventID: "event-id", WorkspaceID: CoreWorkspace, Site: "Tripoli", Timestamp: time.Now().UTC().Add(-time.Minute), Message: "inflight-query-private-message", RawMessage: "original-private-bytes", RawBase64: "original-private-base64"}
				backend.events[CoreWorkspace+"/"+event.EventID] = event
				calls := 0
				f.s.Logs.Backend = &logSessionBackend{logTestBackend: backend, afterQuery: func() {
					calls++
					switch change {
					case "logout", "replacement_session":
						if err := f.auth.Logout(context.Background(), f.cookie.Value); err != nil {
							t.Fatal(err)
						}
						if change == "replacement_session" {
							f.auth.mu.Lock()
							user := f.auth.Users[f.user.ID]
							f.auth.mu.Unlock()
							if _, _, err := f.auth.CreateSession(context.Background(), user); err != nil {
								t.Fatal(err)
							}
						}
					case "expired":
						f.auth.mu.Lock()
						hash := HashToken(f.cookie.Value)
						session := f.auth.Sessions[hash]
						session.Expires = time.Now().Add(-time.Second)
						f.auth.Sessions[hash] = session
						f.auth.mu.Unlock()
					}
				}}
				w := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/"+endpoint, nil, 0, true)
				if calls == 0 {
					t.Fatal("fixture did not execute the external query")
				}
				if change == "unchanged" {
					if w.Code != 200 {
						t.Fatal("valid originating session rejected", w.Code, w.Body.String())
					}
				} else if w.Code == 200 || strings.Contains(w.Body.String(), event.Message) || strings.Contains(w.Body.String(), event.EventID) || w.Header().Get("Content-Disposition") != "" {
					t.Fatalf("ended originating session disclosed query/export result: status=%d body=%s", w.Code, w.Body.String())
				}
				if strings.Contains(w.Body.String(), event.RawMessage) || strings.Contains(w.Body.String(), event.RawBase64) || strings.Contains(w.Body.String(), f.cookie.Value) {
					t.Fatal("response exposed original bytes or session token")
				}
			})
		}
	}
}
