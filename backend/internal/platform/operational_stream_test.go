package platform

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// All callbacks run in the handler goroutine at a deterministic retrieval or
// emission boundary. Fixture state remains behind its normal identity/store locks.
type operationalStreamWriter struct {
	*httptest.ResponseRecorder
	cancel        context.CancelFunc
	afterWrite    func([]byte)
	flushError    error
	writeErrorAt  int
	shortAt       int
	deadlineErr   error
	afterDeadline func()
	writes        int
	flushes       int
	deadlines     []time.Time
}

func (w *operationalStreamWriter) Write(body []byte) (int, error) {
	w.writes++
	if w.writes == w.writeErrorAt {
		return 0, io.ErrClosedPipe
	}
	if w.writes == w.shortAt {
		return len(body) - 1, nil
	}
	n, err := w.ResponseRecorder.Write(body)
	if w.afterWrite != nil {
		w.afterWrite(body)
	}
	if bytes.Contains(body, []byte(": heartbeat")) {
		w.cancel()
	}
	return n, err
}

func (w *operationalStreamWriter) Flush() { _ = w.FlushError() }

func (w *operationalStreamWriter) FlushError() error {
	w.flushes++
	if w.flushError != nil {
		return w.flushError
	}
	w.ResponseRecorder.Flush()
	return nil
}

func (w *operationalStreamWriter) SetWriteDeadline(deadline time.Time) error {
	w.deadlines = append(w.deadlines, deadline)
	if w.afterDeadline != nil {
		w.afterDeadline()
	}
	return w.deadlineErr
}

func operationalStreamRequest(t *testing.T, f *fixture) (*http.Request, *operationalStreamWriter) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r := httptest.NewRequest("GET", "/api/v1/workspaces/"+CoreWorkspace+"/stream", nil).WithContext(ctx)
	r.AddCookie(f.cookie)
	w := &operationalStreamWriter{ResponseRecorder: httptest.NewRecorder(), cancel: cancel}
	return r, w
}

func operationalStreamChanges(f *fixture, changes ...Change) {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()
	f.store.mem.Changes[CoreWorkspace] = changes
	f.store.mem.Cursor[CoreWorkspace] = int64(len(changes))
}

func TestOperationalStreamRechecksAuthorityAfterRetrieval(t *testing.T) {
	for _, change := range []string{"logout", "expired", "disabled", "removed", "paused", "quarantined", "replaced_user"} {
		t.Run(change, func(t *testing.T) {
			f := newFixture(t)
			operationalStreamChanges(f, Change{1, "assets", "private-returned-row", Stamp(time.Now()), "Tripoli"})
			queries := 0
			// Changes calls Clock after the HTTP scope has been resolved and before
			// returning its batch. Existing transaction lifecycle checks do not
			// reauthorize a removed originating session/membership.
			f.store.Clock = func() time.Time {
				queries++
				if queries == 1 {
					switch change {
					case "logout":
						if err := f.auth.Logout(context.Background(), f.cookie.Value); err != nil {
							t.Fatal(err)
						}
					case "expired", "disabled", "removed", "replaced_user":
						f.auth.mu.Lock()
						if change == "removed" {
							f.auth.Memberships[f.user.ID] = nil
						} else if change == "disabled" {
							user := f.auth.Users[f.user.ID]
							user.Active = false
							f.auth.Users[user.ID] = user
						} else {
							hash := HashToken(f.cookie.Value)
							session := f.auth.Sessions[hash]
							if change == "expired" {
								session.Expires = time.Now().Add(-time.Second)
							} else {
								other := f.auth.Users[f.user.ID]
								other.ID = ID()
								f.auth.Users[other.ID] = other
								f.auth.Memberships[other.ID] = append([]Membership(nil), f.auth.Memberships[f.user.ID]...)
								session.UserID = other.ID
							}
							f.auth.Sessions[hash] = session
						}
						f.auth.mu.Unlock()
					case "paused", "quarantined":
						f.store.mu.Lock()
						if change == "paused" {
							f.store.mem.Workspaces[CoreWorkspace]["state"] = "paused"
						} else {
							f.store.mem.RecoveryQuarantined = true
						}
						f.store.mu.Unlock()
					}
				}
				return time.Now()
			}
			r, w := operationalStreamRequest(t, f)
			f.s.ServeHTTP(w, r)
			if queries != 1 {
				t.Fatalf("expected one retrieval, got %d", queries)
			}
			if strings.Contains(w.Body.String(), "private-returned-row") || strings.Contains(w.Body.String(), "event: change") {
				t.Fatal("revoked originating authority disclosed the returned batch")
			}
			if strings.Contains(w.Body.String(), f.cookie.Value) {
				t.Fatal("session token leaked")
			}
		})
	}
}

func TestOperationalStreamRechecksAuthorityBetweenEmissions(t *testing.T) {
	for _, change := range []string{"logout", "removed", "narrowed", "paused", "quarantined", "cancelled"} {
		t.Run(change, func(t *testing.T) {
			f := newFixture(t)
			operationalStreamChanges(f, Change{1, "assets", "permitted-first-row", Stamp(time.Now()), "Tripoli"}, Change{2, "assets", "revoked-second-row", Stamp(time.Now()), "Benghazi"})
			r, w := operationalStreamRequest(t, f)
			w.afterWrite = func(body []byte) {
				if !bytes.Contains(body, []byte("permitted-first-row")) {
					return
				}
				switch change {
				case "logout":
					if err := f.auth.Logout(context.Background(), f.cookie.Value); err != nil {
						t.Fatal(err)
					}
				case "removed", "narrowed":
					f.auth.mu.Lock()
					if change == "removed" {
						f.auth.Memberships[f.user.ID] = nil
					} else {
						memberships := append([]Membership(nil), f.auth.Memberships[f.user.ID]...)
						for i := range memberships {
							if memberships[i].ID == CoreWorkspace {
								memberships[i].Sites = []string{"Tripoli"}
							}
						}
						f.auth.Memberships[f.user.ID] = memberships
					}
					f.auth.mu.Unlock()
				case "paused", "quarantined":
					f.store.mu.Lock()
					if change == "paused" {
						f.store.mem.Workspaces[CoreWorkspace]["state"] = "paused"
					} else {
						f.store.mem.RecoveryQuarantined = true
					}
					f.store.mu.Unlock()
				case "cancelled":
					w.cancel()
				}
			}
			f.s.ServeHTTP(w, r)
			if !strings.Contains(w.Body.String(), "permitted-first-row") || strings.Contains(w.Body.String(), "revoked-second-row") {
				t.Fatal("emission did not honor the current authority boundary")
			}
		})
	}
}

func TestOperationalStreamStopsOnWrappedTransportFailure(t *testing.T) {
	for _, failure := range []string{"write", "short_write", "flush", "deadline"} {
		t.Run(failure, func(t *testing.T) {
			f := newFixture(t)
			operationalStreamChanges(f, Change{1, "assets", "should-not-be-written", Stamp(time.Now()), "Tripoli"})
			r, w := operationalStreamRequest(t, f)
			switch failure {
			case "write":
				w.writeErrorAt = 1
			case "short_write":
				w.shortAt = 1
			case "flush":
				w.flushError = io.ErrClosedPipe
			case "deadline":
				w.deadlineErr = errors.New("deadline unavailable")
			}
			f.s.ServeHTTP(w, r)
			if strings.Contains(w.Body.String(), "should-not-be-written") || w.writes > 1 {
				t.Fatalf("failed %s continued transmitting: writes=%d flushes=%d", failure, w.writes, w.flushes)
			}
			if len(w.deadlines) == 0 {
				t.Fatal("stream did not install a bounded write deadline")
			}
		})
	}
}

func TestOperationalStreamCurrentSiteAndSharedCatalogue(t *testing.T) {
	f := newFixture(t)
	f.auth.mu.Lock()
	memberships := append([]Membership(nil), f.auth.Memberships[f.user.ID]...)
	for i := range memberships {
		if memberships[i].ID == CoreWorkspace {
			memberships[i].Sites = []string{"Tripoli"}
		}
	}
	f.auth.Memberships[f.user.ID] = memberships
	f.auth.mu.Unlock()
	operationalStreamChanges(f,
		Change{1, "assets", "visible-site-row", Stamp(time.Now()), "Tripoli"},
		Change{2, "assets", "foreign-site-row", Stamp(time.Now()), "Benghazi"},
		Change{3, "assets", "unscoped-private-row", Stamp(time.Now()), ""},
		Change{4, "services", "shared-service-row", Stamp(time.Now()), ""},
		Change{5, "monitoring_templates", "shared-template-row", Stamp(time.Now()), ""},
	)
	r, w := operationalStreamRequest(t, f)
	f.s.ServeHTTP(w, r)
	for _, id := range []string{"visible-site-row", "shared-service-row", "shared-template-row"} {
		if !strings.Contains(w.Body.String(), id) {
			t.Fatal("permitted current scope was omitted", id)
		}
	}
	for _, id := range []string{"foreign-site-row", "unscoped-private-row"} {
		if strings.Contains(w.Body.String(), id) {
			t.Fatal("restricted change identity disclosed", id)
		}
	}
	if len(w.deadlines) == 0 {
		t.Fatal("no transport deadline")
	}
	for _, deadline := range w.deadlines {
		if deadline.IsZero() { // Clear a stream deadline before connection reuse.
			continue
		}
		if remaining := time.Until(deadline); remaining <= 0 || remaining > 11*time.Second {
			t.Fatal("unbounded or expired transport deadline")
		}
	}
}

func TestOperationalStreamCursorValidationAndResync(t *testing.T) {
	for _, cursor := range []string{LabWorkspace + ":1", CoreWorkspace + ":-1", CoreWorkspace + ":9223372036854775808", CoreWorkspace + ":1:2", CoreWorkspace + ":abc"} {
		t.Run(cursor, func(t *testing.T) {
			f := newFixture(t)
			r, w := operationalStreamRequest(t, f)
			r.Header.Set("Last-Event-ID", cursor)
			f.s.ServeHTTP(w, r)
			if w.Code != 400 || strings.Contains(w.Body.String(), "event: ready") {
				t.Fatal("invalid cursor opened a stream")
			}
		})
	}
	for _, cursor := range []int64{0, 10002} {
		t.Run(fmt.Sprint("resync", cursor), func(t *testing.T) {
			f := newFixture(t)
			f.store.mu.Lock()
			f.store.mem.Cursor[CoreWorkspace] = 10001
			f.store.mu.Unlock()
			r, w := operationalStreamRequest(t, f)
			r.Header.Set("Last-Event-ID", fmt.Sprintf("%s:%d", CoreWorkspace, cursor))
			f.s.ServeHTTP(w, r)
			if !strings.Contains(w.Body.String(), "event: resync") || strings.Contains(w.Body.String(), "event: change") {
				t.Fatal("out-of-range cursor did not resync")
			}
		})
	}
}

type operationalStreamPipeListener struct {
	connections chan net.Conn
	closed      chan struct{}
	closeOnce   sync.Once
	address     net.Addr
}

func (l *operationalStreamPipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.connections:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *operationalStreamPipeListener) Close() error {
	l.closeOnce.Do(func() { close(l.closed) })
	return nil
}

func (l *operationalStreamPipeListener) Addr() net.Addr { return l.address }

func TestOperationalStreamHTTPWriteDeadlineReleasesStalledClient(t *testing.T) {
	f := newFixture(t)
	operationalStreamChanges(f)
	serverConn, clientConn := net.Pipe()
	listener := &operationalStreamPipeListener{connections: make(chan net.Conn, 1), closed: make(chan struct{}), address: serverConn.LocalAddr()}
	listener.connections <- serverConn
	done := make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		f.s.ServeHTTP(w, r)
	})}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = server.Close()
		select {
		case err := <-served:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				t.Error("local HTTP server shutdown failed", err)
			}
		case <-time.After(time.Second):
			t.Error("local HTTP server did not stop")
		}
	})
	if err := clientConn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest("GET", "http://local.test/api/v1/workspaces/"+CoreWorkspace+"/stream", nil)
	request.AddCookie(f.cookie)
	if err := request.Write(clientConn); err != nil {
		t.Fatal("could not write the local HTTP request", err)
	}
	response, err := http.ReadResponse(bufio.NewReader(clientConn), request)
	if err != nil {
		t.Fatal("could not read SSE headers", err)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal("real HTTP writer did not open SSE")
	}
	reader := bufio.NewReader(response.Body)
	var ready strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal("could not read the initial ready frame", err)
		}
		ready.WriteString(line)
		if line == "\n" {
			break
		}
	}
	if ready.String() != "event: ready\ndata: {}\n\n" {
		t.Fatal("unexpected ready frame")
	}
	// net.Pipe has no send buffer. Stop reading after ready, so the subsequent
	// real HTTP Flush blocks until the product's ten-second deadline expires.
	started := time.Now()
	select {
	case <-done:
		if elapsed := time.Since(started); elapsed < 9*time.Second || elapsed > 12*time.Second {
			t.Fatalf("write deadline did not govern the blocked flush: %s", elapsed)
		}
	case <-time.After(12 * time.Second):
		t.Fatal("stalled local HTTP client retained the stream handler past its write deadline")
	}
}

func TestOperationalStreamRefusesUnsupportedWriteDeadline(t *testing.T) {
	f := newFixture(t)
	r, _ := operationalStreamRequest(t, f)
	w := httptest.NewRecorder() // Flush is supported; write deadlines are not.
	f.s.ServeHTTP(w, r)
	if w.Code != 500 || strings.Contains(w.Body.String(), "event: ready") || strings.Contains(w.Body.String(), "event: change") {
		t.Fatal("unbounded writer was admitted to SSE")
	}
}

func TestOperationalStreamRevocationBeforeReadyHasErrorStatus(t *testing.T) {
	f := newFixture(t)
	r, w := operationalStreamRequest(t, f)
	calls := 0
	w.afterDeadline = func() {
		calls++
		if calls == 1 {
			if err := f.auth.Logout(context.Background(), f.cookie.Value); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.s.ServeHTTP(w, r)
	if w.Code != 404 || strings.Contains(w.Body.String(), "event: ready") || strings.Contains(w.Body.String(), "event: change") {
		t.Fatal("pre-stream revocation was presented as successful SSE")
	}
}
