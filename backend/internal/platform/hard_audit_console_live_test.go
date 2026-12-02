package platform

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Audit-specific current-console acceptance: actual local identity, scoped
// reads, persisted triage and explicit manual refresh. No API interception.
// The independent legacy console qualification case retains its own contract.
func TestHardAuditConsoleActualPGX(t *testing.T) {
	if os.Getenv("NOC_TEST_HARD_AUDIT_CONSOLE") != "disposable-lab" {
		t.Skip("explicit console disposable-lab opt-in absent")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	origin, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal(err)
	}
	store, _ := disposableMonitoringDatabase(t, ctx, os.Getenv("NOC_TEST_ADMIN_URL"), origin, false)
	owner := *origin
	owner.Path = "/" + store.Pool.Config().ConnConfig.Database
	auth := NewAuth(store)
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	password := Token()
	cfg := Config{Dev: true, Seed: true, AuthMode: "local", DatabaseURL: owner.String(),
		BootstrapUsername: BootstrapUser, BootstrapPassword: password,
		FrontendDir: filepath.Join(root, "frontend", "dist"), PublicURL: "https://127.0.0.1"}
	if _, err := os.Stat(filepath.Join(cfg.FrontendDir, "index.html")); err != nil {
		t.Fatal("build console assets before live browser acceptance")
	}
	if err := Bootstrap(ctx, cfg, store, auth); err != nil {
		t.Fatal("disposable browser identity bootstrap failed", err)
	}
	s, err := NewServer(ctx, cfg, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	if err := Seed(ctx, s); err != nil {
		t.Fatal("labeled browser training records failed", err)
	}
	api := httptest.NewTLSServer(s)
	defer api.Close()
	s.Config.PublicURL = api.URL
	secret := filepath.Join(t.TempDir(), "browser-password")
	if err := os.WriteFile(secret, []byte(password), 0600); err != nil {
		t.Fatal(err)
	}
	// NOC_NODE wins when set; otherwise resolve node from PATH rather than
	// guessing one developer's version-manager layout, which cannot exist on a
	// runner or another workstation. Skipping is honest: the opt-in was given,
	// but the interpreter this test needs is genuinely absent.
	node := os.Getenv("NOC_NODE")
	if node == "" {
		resolved, err := exec.LookPath("node")
		if err != nil {
			t.Skip("NOC_NODE unset and no node on PATH")
		}
		node = resolved
	}
	cmd := exec.CommandContext(ctx, node, filepath.Join(root, "frontend", "scripts", "hard-audit-live-console.mjs"))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "NOC_UI_BASE_URL="+api.URL,
		"NOC_UI_USERNAME="+BootstrapUser, "NOC_UI_PASSWORD_FILE="+secret,
		"NOC_UI_WORKSPACE="+CoreWorkspace)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("live browser failed: %s", out)
	}
	fmt.Print(string(out))
}
