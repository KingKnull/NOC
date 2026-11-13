package platform

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type testPager struct {
	mu   sync.Mutex
	sent []string
	fail bool
}

func (p *testPager) Send(_ context.Context, notice Object) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, Str(notice, "id"))
	if p.fail {
		return errors.New("secret response body")
	}
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPagingAcceptanceRetryAndHumanAcknowledgementAreSeparate(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	ctx := context.Background()
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	p := &testPager{fail: true}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "pager-test", p); err != nil {
		t.Fatal(err)
	}
	first := p.sent[0]
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		n, err := tx.Get(ctx, "notifications", first)
		if err != nil {
			return err
		}
		if Str(n, "state") != "retry" || strings.Contains(Str(n, "last_error"), "secret") {
			t.Fatal("unsafe retry state")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Other queued notifications can dispatch, but this intent stays deferred.
	now = now.Add(2 * time.Minute)
	p.fail = false
	for i := 0; i < 4; i++ {
		err := f.store.DispatchOne(ctx, CoreWorkspace, "pager-test", p)
		if err != nil && err != ErrNotFound {
			t.Fatal(err)
		}
	}
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		n, err := tx.Get(ctx, "notifications", first)
		if err != nil {
			return err
		}
		if Str(n, "state") != "cancelled" || Str(n, "ack_state") != "awaiting" {
			t.Fatal("ambiguous primary send did not escalate safely")
		}
		child, err := tx.Find(ctx, "notifications", Object{"root_id": first, "stage": 2})
		if err != nil {
			return err
		}
		if Str(child, "state") != "gateway_accepted" || Str(child, "ack_state") != "awaiting" || Str(child, "ack_deadline_at") != Str(n, "ack_deadline_at") {
			t.Fatal("fallback altered original acknowledgement deadline or fabricated engagement")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestConcurrentPagingClaimDoesNotDuplicateAcceptedIntent(t *testing.T) {
	f := newFixture(t)
	f.coverage(t)
	ctx := context.Background()
	p := &testPager{}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := f.store.DispatchOne(ctx, CoreWorkspace, ID(), p)
			if err != nil && err != ErrNotFound {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, id := range p.sent {
		if seen[id] {
			t.Fatal("notification dispatched twice")
		}
		seen[id] = true
	}
}
func TestWebhookTransportUsesStableKeyAndEnforcesHostTLS(t *testing.T) {
	if _, err := NewWebhookPager("http://gateway.local/page", strings.Repeat("t", 24), []string{"gateway.local"}, false); err == nil {
		t.Fatal("plaintext accepted")
	}
	if _, err := NewWebhookPager("https://other.local/page", strings.Repeat("t", 24), []string{"gateway.local"}, false); err == nil {
		t.Fatal("unapproved host accepted")
	}
	p, err := NewWebhookPager("https://gateway.local/page", strings.Repeat("t", 24), []string{"gateway.local"}, false)
	if err != nil {
		t.Fatal(err)
	}
	p.Client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Idempotency-Key") != "notice-123" || r.Header.Get("Authorization") != "Bearer "+p.Token {
			t.Fatal("missing gateway identity")
		}
		return &http.Response{StatusCode: 202, Body: io.NopCloser(strings.NewReader("accepted")), Header: make(http.Header)}, nil
	})
	if err = p.Send(context.Background(), Object{"id": "notice-123", "summary": "device unreachable"}); err != nil {
		t.Fatal(err)
	}
}
