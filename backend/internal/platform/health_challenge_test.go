package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthChallengeBindsEachReadinessResponse(t *testing.T) {
	f := newFixture(t)
	for _, challenge := range []string{strings.Repeat("1", 64), strings.Repeat("a", 64)} {
		r := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
		r.Header.Set(healthChallengeHeader, challenge)
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		body := decodeObject(t, w)
		if w.Code != 200 || Str(body, "status") != "ready" || Str(body, "health_protocol") != "challenge-v1" || Str(body, "health_challenge") != challenge {
			t.Fatal(w.Code, body)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("readiness response permits caching")
		}
	}
	w := f.do(http.MethodGet, "/health/ready", nil, 0, false)
	body := decodeObject(t, w)
	if w.Code != 200 || Str(body, "status") != "ready" || body["health_protocol"] != nil || body["health_challenge"] != nil {
		t.Fatal("ordinary readiness check changed", w.Code, body)
	}
}

func TestHealthChallengeRejectsMalformedOrRepeatedValues(t *testing.T) {
	f := newFixture(t)
	for _, values := range [][]string{{""}, {"short"}, {strings.Repeat("a", 65)}, {strings.Repeat("A", 64)}, {strings.Repeat("g", 64)}, {strings.Repeat("a", 63) + " "}, {strings.Repeat("a", 64), strings.Repeat("b", 64)}} {
		r := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
		r.Header[http.CanonicalHeaderKey(healthChallengeHeader)] = values
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		body := decodeObject(t, w)
		if w.Code != 400 || Str(body, "code") != "invalid_health_challenge" || body["health_challenge"] != nil {
			t.Fatal("invalid challenge reflected as readiness", values, w.Code, body)
		}
	}
}

func TestHealthChallengeCannotBypassRecoveryQuarantine(t *testing.T) {
	f := newFixture(t)
	f.store.mu.Lock()
	f.store.mem.RecoveryQuarantined = true
	f.store.mu.Unlock()
	r := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	r.Header.Set(healthChallengeHeader, strings.Repeat("a", 64))
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	body := decodeObject(t, w)
	if w.Code != 503 || Str(body, "code") != "recovery_quarantined" || body["health_challenge"] != nil || body["status"] != nil {
		t.Fatal("challenge manufactured readiness during recovery", w.Code, body)
	}
}
