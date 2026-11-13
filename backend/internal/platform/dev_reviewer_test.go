package platform

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func reviewerConfig(cfg Config) Config {
	cfg.DevReviewerUsername = "reviewer@local"
	cfg.DevReviewerPassword = "reviewer-test-password-only"
	return cfg
}

func loginDevelopmentReviewer(t *testing.T, f *fixture) {
	t.Helper()
	cfg := reviewerConfig(f.s.Config)
	if err := Bootstrap(context.Background(), cfg, f.store, f.auth); err != nil {
		t.Fatal(err)
	}
	response := f.do("POST", "/auth/login", Object{"username": cfg.DevReviewerUsername, "password": cfg.DevReviewerPassword}, 0, false)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &f.user); err != nil {
		t.Fatal(err)
	}
	f.cookie = response.Result().Cookies()[0]
	if f.user.ID != DevReviewerUser || f.user.ID == BootstrapUser || f.user.Name != DevReviewerName {
		t.Fatal("reviewer must be a distinct, explicitly labeled test identity")
	}
	if len(f.user.Memberships) != 1 || f.user.Memberships[0].ID != CoreWorkspace || f.user.Memberships[0].Role != "lead" || len(f.user.Memberships[0].Sites) != 1 || f.user.Memberships[0].Sites[0] != "Local host" {
		t.Fatal("reviewer membership must be scoped to the local host site")
	}
}

func TestDevelopmentReviewerApprovesLocalEnrollmentAndPreservesSeparation(t *testing.T) {
	f, connector, _ := telegrafFixture(t)
	ctx := context.Background()
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for table, id := range map[string]string{"assets": f.asset, "connectors": f.connector} {
			row, err := tx.Get(ctx, table, id)
			if err != nil {
				return err
			}
			row["site"] = "Local host"
			if err = tx.Put(ctx, table, row, Num(row, "version")); err != nil {
				return err
			}
		}
		var err error
		connector, err = tx.Get(ctx, "connectors", f.connector)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	connector = proposeTelegraf(t, f, connector)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector
	if response := f.do("POST", path+"/collector-approve", Object{}, Num(connector, "version"), true); response.Code != 403 {
		t.Fatal("requesting identity approved its own enrollment", response.Code)
	}
	loginDevelopmentReviewer(t, f)
	response := f.do("POST", path+"/collector-approve", Object{}, Num(connector, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	approved := monitoringProfile(decodeObject(t, response), "collector_config")
	if Str(approved, "requested_by") != BootstrapUser || Str(approved, "approved_by") != DevReviewerUser {
		t.Fatal("approval must retain the distinct requester and reviewer identities")
	}
	if response := f.do("GET", path+"/collector-config", nil, 0, true); response.Code != 200 {
		t.Fatal("approved local configuration unavailable", response.Code, response.Body.String())
	}
	// A retained test session cannot be used after switching out of dev/local.
	for _, profile := range []struct {
		name, mode string
		dev        bool
	}{{"production", "local", false}, {"oidc", "oidc", true}} {
		t.Run(profile.name, func(t *testing.T) {
			f.s.Config.Dev, f.s.Config.AuthMode = profile.dev, profile.mode
			if response := f.do("GET", "/api/v1/me", nil, 0, true); response.Code != 401 {
				t.Fatal("retained development reviewer session allowed", response.Code)
			}
			if response := f.do("POST", "/auth/login", Object{"username": "reviewer@local", "password": "reviewer-test-password-only"}, 0, false); response.Code != 404 {
				t.Fatal("development password login allowed outside dev/local", response.Code)
			}
		})
	}
}

func TestDevelopmentReviewerCannotApproveOtherSitesOrAccessOtherWorkspaces(t *testing.T) {
	f, connector, _ := telegrafFixture(t)
	connector = proposeTelegraf(t, f, connector) // Tripoli DC, outside the test account's site.
	loginDevelopmentReviewer(t, f)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector
	if response := f.do("POST", path+"/collector-approve", Object{}, Num(connector, "version"), true); response.Code != 404 {
		t.Fatal("reviewer approved another site's enrollment", response.Code, response.Body.String())
	}
	for _, path := range []string{path, "/api/v1/workspaces/" + CoreWorkspace + "/assets/" + f.asset, "/api/v1/workspaces/" + LabWorkspace + "/connectors"} {
		if response := f.do("GET", path, nil, 0, true); response.Code != 404 {
			t.Fatal("reviewer accessed out-of-scope records", path, response.Code)
		}
	}
}

func TestDevelopmentReviewerOnlyBootstrapsInLocalDevelopment(t *testing.T) {
	for _, profile := range []struct {
		name, mode string
		dev        bool
	}{{"production", "local", false}, {"development oidc", "oidc", true}} {
		t.Run(profile.name, func(t *testing.T) {
			store := NewMemory()
			auth := NewAuth(store)
			cfg := reviewerConfig(Config{Dev: profile.dev, AuthMode: profile.mode, BootstrapUsername: "operator@local", BootstrapPassword: "bootstrap-test-password-only", BootstrapSubject: "operator-test-subject", OIDCIssuer: "https://id.test"})
			if err := Bootstrap(context.Background(), cfg, store, auth); err != nil {
				t.Fatal(err)
			}
			if _, exists := auth.Users[DevReviewerUser]; exists {
				t.Fatal("reviewer created outside local development")
			}
		})
	}
}

func TestDevelopmentReviewerRejectsInvalidOrConflictingIdentities(t *testing.T) {
	base := reviewerConfig(Config{Dev: true, AuthMode: "local", BootstrapUsername: "operator@local", BootstrapPassword: "bootstrap-test-password-only"})
	for _, test := range []struct{ name, username, password string }{
		{"same username", base.BootstrapUsername, base.DevReviewerPassword},
		{"missing username", "", base.DevReviewerPassword},
		{"whitespace username", " reviewer@local", base.DevReviewerPassword},
		{"missing password", base.DevReviewerUsername, ""},
		{"short password", base.DevReviewerUsername, "short"},
		{"long password", base.DevReviewerUsername, strings.Repeat("p", 73)},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := base
			cfg.DevReviewerUsername, cfg.DevReviewerPassword = test.username, test.password
			store := NewMemory()
			auth := NewAuth(store)
			if err := Bootstrap(context.Background(), cfg, store, auth); err == nil {
				t.Fatal("invalid reviewer credentials accepted")
			}
			if len(auth.Users) != 0 {
				t.Fatal("failed bootstrap partially enrolled identities")
			}
		})
	}
	for _, id := range []string{DevReviewerUser, ID()} {
		store := NewMemory()
		auth := NewAuth(store)
		existing := User{ID: id, Username: base.DevReviewerUsername, Name: "Existing real identity", Hash: "unchanged", Issuer: "local", Subject: base.DevReviewerUsername, Active: true}
		auth.Users[id] = existing
		if err := Bootstrap(context.Background(), base, store, auth); err == nil {
			t.Fatal("conflicting reviewer identity accepted")
		}
		if auth.Users[id] != existing || len(auth.Users) != 1 {
			t.Fatal("existing identity was overwritten by failed bootstrap")
		}
	}
}

func TestDevelopmentReviewerRebootstrapPreservesDisabledAccountAndMembership(t *testing.T) {
	store := NewMemory()
	auth := NewAuth(store)
	cfg := reviewerConfig(Config{Dev: true, AuthMode: "local", BootstrapUsername: "operator@local", BootstrapPassword: "bootstrap-test-password-only"})
	if err := Bootstrap(context.Background(), cfg, store, auth); err != nil {
		t.Fatal(err)
	}
	reviewer := auth.Users[DevReviewerUser]
	reviewer.Active = false
	auth.Users[reviewer.ID] = reviewer
	auth.Memberships[reviewer.ID][0].Role = "auditor"
	if err := Bootstrap(context.Background(), cfg, store, auth); err != nil {
		t.Fatal(err)
	}
	if auth.Users[reviewer.ID].Active || auth.Memberships[reviewer.ID][0].Role != "auditor" {
		t.Fatal("bootstrap reset deliberate identity restrictions")
	}
	if _, err := auth.Login(context.Background(), cfg.DevReviewerUsername, cfg.DevReviewerPassword); err == nil {
		t.Fatal("disabled test account could sign in")
	}
}

func TestDevelopmentReviewerPasswordFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reviewer-password")
	t.Setenv("NOC_DEV_REVIEWER_PASSWORD", "")
	t.Setenv("NOC_DEV_REVIEWER_PASSWORD_FILE", path)
	if err := os.WriteFile(path, []byte("reviewer-test-password-only\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadSecretEnv(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("NOC_DEV_REVIEWER_PASSWORD") != "reviewer-test-password-only" {
		t.Fatal("password file was not loaded")
	}
	if err := LoadSecretEnv(); err == nil {
		t.Fatal("conflicting password sources accepted")
	}
}
