package platform

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
)

func TestSentinelRecoveryApprovalExportAuthorityAndAudit(t *testing.T) {
	x := newEnrolledLogsFixtureWithHandler(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/certificates/renew") {
				out := httptest.NewRecorder()
				next.ServeHTTP(out, r)
				w.WriteHeader(out.Code)
				_, _ = w.Write([]byte("{"))
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	ctx := context.Background()
	if _, err := x.client.Renew(ctx, true); err == nil {
		t.Fatal("lost fixture reply reported renewal")
	}
	raw, err := os.ReadFile(filepath.Join(x.local.ControlPlane.IdentityDirectory, "renewal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Request sentinel.RenewalRequest `json:"request"`
	}
	if json.Unmarshal(raw, &p) != nil {
		t.Fatal("fixture pending intent missing")
	}
	block, _ := pem.Decode([]byte(p.Request.CSRPEM))
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + x.identity.Enrollment.AgentID + "/certificates/" + p.Request.RequestID + "/recover-issuance"
	body := Object{"previous_sha256": p.Request.PreviousSHA256, "csr_sha256": sentinel.PayloadSHA256(csr.Raw), "reason": "Explicit component recovery approval"}
	if w := x.f.do("POST", path, body, 0, true); w.Code != 412 {
		t.Fatal("unexpired current identity exported", w.Code)
	}
	// This component mutation tests domain fences; genuine signed expiry is
	// independently required in the PostgreSQL/native live recovery scenario.
	err = x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		tx.mem.Rows[CoreWorkspace]["sentinel_agents"][x.identity.Enrollment.AgentID]["certificate_expires_at"] = Stamp(time.Now().Add(-time.Second))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if w := x.f.do("POST", path, body, 0, false); w.Code == 200 {
		t.Fatal("anonymous export accepted")
	}
	req := httptest.NewRequest("POST", path, bytes.NewReader(Marshal(body)))
	req.AddCookie(x.f.cookie)
	req.Header.Set("Origin", "http://noc.test")
	w := httptest.NewRecorder()
	x.f.s.ServeHTTP(w, req)
	if w.Code == 200 {
		t.Fatal("export bypassed CSRF")
	}
	members := x.f.auth.Memberships[x.f.user.ID]
	for _, membership := range []Membership{{CoreWorkspace, "Core network", "viewer", nil, "active"}, {CoreWorkspace, "Core network", "admin", []string{"Foreign site"}, "active"}} {
		x.f.auth.Memberships[x.f.user.ID] = []Membership{membership}
		if w := x.f.do("POST", path, body, 0, true); w.Code == 200 {
			t.Fatal("role/site restriction bypassed")
		}
	}
	x.f.auth.Memberships[x.f.user.ID] = members
	for _, wrong := range []Object{{"previous_sha256": strings.Repeat("f", 64), "csr_sha256": body["csr_sha256"], "reason": "wrong previous"}, {"previous_sha256": body["previous_sha256"], "csr_sha256": strings.Repeat("f", 64), "reason": "wrong CSR"}, {"previous_sha256": body["previous_sha256"], "csr_sha256": body["csr_sha256"], "reason": ""}} {
		if w := x.f.do("POST", path, wrong, 0, true); w.Code == 200 {
			t.Fatal("mismatched recovery approval accepted")
		}
	}
	var first []byte
	for n := 0; n < 2; n++ {
		w := x.f.do("POST", path, body, 0, true)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("exact export failed", w.Code, w.Body.String())
		}
		if n == 0 {
			first = append([]byte(nil), w.Body.Bytes()...)
		} else if !bytes.Equal(first, w.Body.Bytes()) {
			t.Fatal("export changed immutable issuance")
		}
	}
	err = x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		n := 0
		for _, a := range tx.mem.Audit[CoreWorkspace] {
			if Str(a, "action") == "sentinel.certificate.recovery_approved_export" {
				n++
				if bytes.Contains(Marshal(a), []byte("PRIVATE KEY")) || bytes.Contains(Marshal(a), []byte("CERTIFICATE")) {
					t.Fatal("audit leaked certificate material")
				}
			}
		}
		if n != 2 || Str(tx.mem.Rows[CoreWorkspace]["sentinel_agents"][x.identity.Enrollment.AgentID], "certificate_generation") != "1" {
			t.Fatal("export audit/generation wrong", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	x.f.store.Clock = func() time.Time { return time.Now().Add(72 * time.Hour) }
	if w := x.f.do("POST", path, body, 0, true); w.Code == 200 {
		t.Fatal("expired candidate exported")
	}
	x.f.store.Clock = nil
	if w := x.f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+x.identity.Enrollment.AgentID+"/revoke", Object{"reason": "Explicit recovery negative"}, 0, true); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := x.f.do("POST", path, body, 0, true); w.Code == 200 {
		t.Fatal("revoked identity exported")
	}
}
