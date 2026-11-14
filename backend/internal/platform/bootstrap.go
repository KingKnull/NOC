package platform

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"strings"
	"time"
)

const CoreWorkspace = "10000000-0000-4000-8000-000000000001"
const LabWorkspace = "10000000-0000-4000-8000-000000000002"
const BootstrapUser = "20000000-0000-4000-8000-000000000001"
const DevReviewerUser = "20000000-0000-4000-8000-000000000099"
const DevReviewerName = "Development reviewer (test account)"

func developmentReviewer(cfg Config) (User, error) {
	if !cfg.Dev || cfg.AuthMode != "local" || (cfg.DevReviewerUsername == "" && cfg.DevReviewerPassword == "") {
		return User{}, nil
	}
	if strings.TrimSpace(cfg.DevReviewerUsername) != cfg.DevReviewerUsername || cfg.DevReviewerUsername == "" || len(cfg.DevReviewerUsername) > 256 || cfg.DevReviewerUsername == cfg.BootstrapUsername || len(cfg.DevReviewerPassword) < 12 || len(cfg.DevReviewerPassword) > 72 {
		return User{}, fmt.Errorf("invalid development reviewer credentials; use a separate username and a 12–72 byte password")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.DevReviewerPassword), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	return User{ID: DevReviewerUser, Name: DevReviewerName, Username: cfg.DevReviewerUsername, Hash: string(hash), Issuer: "local", Subject: cfg.DevReviewerUsername, Active: true}, nil
}

func Bootstrap(ctx context.Context, cfg Config, store *Store, auth *Auth) error {
	if !cfg.Dev {
		return nil
	}
	if len(cfg.BootstrapPassword) < 12 || len(cfg.BootstrapPassword) > 72 {
		return fmt.Errorf("development bootstrap password must contain 12–72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.BootstrapPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	reviewer, err := developmentReviewer(cfg)
	if err != nil {
		return err
	}
	issuer, subject := "local", cfg.BootstrapUsername
	if cfg.AuthMode == "oidc" {
		if cfg.BootstrapSubject == "" {
			return fmt.Errorf("NOC_BOOTSTRAP_SUBJECT is required for explicit OIDC enrollment")
		}
		issuer = cfg.OIDCIssuer
		subject = cfg.BootstrapSubject
	}
	if store.Pool != nil {
		connection, err := pgx.Connect(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer connection.Close(ctx)
		tx, err := connection.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, "INSERT INTO users(id,username,name,password_hash,issuer,subject) VALUES($1,$2,'Local Operator',$3,$4,$5) ON CONFLICT(id) DO UPDATE SET password_hash=EXCLUDED.password_hash", BootstrapUser, cfg.BootstrapUsername, string(hash), issuer, subject); err != nil {
			return err
		}
		for _, workspace := range []struct{ ID, Name string }{{CoreWorkspace, "Core network"}, {LabWorkspace, "Research network"}} {
			if _, err = tx.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,$2) ON CONFLICT DO NOTHING", workspace.ID, workspace.Name); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$2,'admin') ON CONFLICT DO NOTHING", BootstrapUser, workspace.ID); err != nil {
				return err
			}
		}
		if reviewer.ID != "" {
			result, err := tx.Exec(ctx, "INSERT INTO users(id,username,name,password_hash,issuer,subject) VALUES($1,$2,$3,$4,'local',$2) ON CONFLICT(id) DO UPDATE SET password_hash=EXCLUDED.password_hash WHERE users.username=EXCLUDED.username AND users.name=EXCLUDED.name AND users.issuer='local' AND users.subject=EXCLUDED.subject", reviewer.ID, reviewer.Username, reviewer.Name, reviewer.Hash)
			if err != nil {
				return err
			}
			if result.RowsAffected() != 1 {
				return fmt.Errorf("development reviewer identity conflicts with an existing user")
			}
			if _, err = tx.Exec(ctx, "INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES($1,$2,'lead',$3) ON CONFLICT DO NOTHING", reviewer.ID, CoreWorkspace, []string{"Local host"}); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	}
	auth.mu.Lock()
	if reviewer.ID != "" {
		prior, exists := auth.Users[reviewer.ID]
		if exists && (prior.Name != reviewer.Name || prior.Username != reviewer.Username || prior.Issuer != reviewer.Issuer || prior.Subject != reviewer.Subject) {
			auth.mu.Unlock()
			return fmt.Errorf("development reviewer identity conflicts with an existing user")
		}
		for id, user := range auth.Users {
			if id != reviewer.ID && user.Username == reviewer.Username {
				auth.mu.Unlock()
				return fmt.Errorf("development reviewer username conflicts with an existing user")
			}
		}
		if exists {
			reviewer.Active = prior.Active
		}
		auth.Users[reviewer.ID] = reviewer
		if len(auth.Memberships[reviewer.ID]) == 0 {
			auth.Memberships[reviewer.ID] = []Membership{{CoreWorkspace, "Core network", "lead", []string{"Local host"}, "active"}}
		}
	}
	auth.Users[BootstrapUser] = User{BootstrapUser, "Local Operator", cfg.BootstrapUsername, string(hash), issuer, subject, true}
	auth.Memberships[BootstrapUser] = []Membership{{CoreWorkspace, "Core network", "admin", nil, "active"}, {LabWorkspace, "Research network", "admin", nil, "active"}}
	auth.mu.Unlock()
	store.mu.Lock()
	defer store.mu.Unlock()
	for _, workspace := range []struct{ ID, Name string }{{CoreWorkspace, "Core network"}, {LabWorkspace, "Research network"}} {
		if store.mem.Workspaces[workspace.ID] == nil {
			store.mem.Workspaces[workspace.ID] = Object{"id": workspace.ID, "name": workspace.Name, "state": "active", "version": 1, "created_at": Stamp(time.Now()), "updated_at": Stamp(time.Now()), "state_reason": "Development bootstrap"}
		}
	}
	return nil
}
func Seed(ctx context.Context, s *Server) error {
	if !s.Config.Dev || !s.Config.Seed {
		return nil
	}
	for _, ws := range []string{CoreWorkspace, LabWorkspace} {
		var seeds []Event
		var connectorID string
		err := s.Store.With(ctx, ws, func(t *Tx) error {
			existing, err := t.All(ctx, "assets")
			if err != nil {
				return err
			}
			if len(existing) > 0 {
				return nil
			}
			connector := NewObject(t.now, Object{"name": "Local training source", "kind": "lab", "site": "Tripoli DC", "state": "ready", "last_seen": Stamp(t.now), "description": "Synthetic training events; no production network is monitored."})
			connectorID = Str(connector, "id")
			if err = t.Put(ctx, "connectors", connector, 0); err != nil {
				return err
			}
			sites := []string{"Tripoli DC", "Benghazi edge", "Misrata hub"}
			names := []string{"TRP-CORE-01", "TRP-CORE-02", "BGZ-EDGE-01", "MSR-SW-01", "TRP-FW-01", "TRP-DNS-01", "BGZ-SW-02", "TRP-STORE-01", "MSR-AP-01"}
			types := []string{"Router", "Router", "Router", "Switch", "Firewall", "Server", "Switch", "Storage", "Wireless"}
			services := []string{"WAN connectivity", "WAN connectivity", "Branch connectivity", "Campus network", "Internet edge", "Name resolution", "Branch connectivity", "Storage services", "Campus network"}
			for i, name := range names {
				asset := NewObject(t.now, Object{"name": name, "source_id": fmt.Sprintf("lab:host:%d", i+1), "connector_id": connectorID, "ip": fmt.Sprintf("10.24.%d.%d", i/3+1, i+10), "type": types[i], "site": func() string {
					if name[:3] == "BGZ" {
						return sites[1]
					}
					if name[:3] == "MSR" {
						return sites[2]
					}
					return sites[0]
				}(), "service": services[i], "owner": "Network operations", "state": "healthy", "last_seen": Stamp(t.now), "manufacturer": "Training fixture", "profile": "Availability", "scope": "lab"})
				if err = t.Put(ctx, "assets", asset, 0); err != nil {
					return err
				}
				if i == 0 || i == 2 || i == 5 {
					version := int64(1)
					severity := "major"
					if i == 0 {
						severity = "critical"
					}
					seeds = append(seeds, Event{SchemaVersion: 1, SourceEventID: "lab:seed:" + fmt.Sprint(i), SourceAssetID: Str(asset, "source_id"), ConditionKey: "lab:availability", OccurrenceID: "lab:initial:" + fmt.Sprint(i), State: "firing", StateVersion: &version, OccurredAt: t.now.Add(-time.Duration(i+3) * time.Minute), Severity: severity, Summary: map[int]string{0: "Core uplink is unreachable", 2: "Branch gateway is unreachable", 5: "DNS availability check failed"}[i], Evidence: Object{"check": "Synthetic availability check", "source": "training fixture"}})
				}
			}
			for _, name := range []string{"WAN connectivity", "Branch connectivity", "Campus network", "Internet edge", "Name resolution", "Storage services"} {
				service := NewObject(t.now, Object{"record_type": "service", "name": name, "owner": "Infrastructure engineering", "criticality": "high", "site": "Tripoli DC", "state": "unknown", "measurement_note": "No independent service-level probe configured."})
				if err = t.Put(ctx, "services", service, 0); err != nil {
					return err
				}
			}
			runbook := NewObject(t.now, Object{"name": "WAN link failure", "summary": "Validate the fault, assess redundant paths, and coordinate restoration.", "content": "1. Verify source freshness and device identity.\n2. Compare independent reachability checks.\n3. Review interface state and approved topology.\n4. Confirm affected sites and available redundant paths.\n5. Engage Network L2 and the carrier using the escalation matrix.\n6. Record approved actions and communication commitments.\n7. Validate service restoration before resolving the incident.", "risk": "Read-only guidance", "owner": "Network operations", "site": "Tripoli DC", "review_date": Stamp(t.now.Add(90 * 24 * time.Hour))})
			if err = t.Put(ctx, "runbooks", runbook, 0); err != nil {
				return err
			}
			return t.Audit(ctx, "bootstrap", "training.initialized", ws, Object{"assets": 9, "source": "synthetic"})
		})
		if err != nil {
			return err
		}
		for _, event := range seeds {
			if _, err = s.Store.Accept(ctx, ws, connectorID, event); err != nil {
				return err
			}
		}
		for range seeds {
			job, err := s.Store.Claim(ctx, ws, "seed", 30*time.Second)
			if err != nil {
				return err
			}
			if err = s.Store.Process(ctx, job); err != nil {
				return err
			}
		}
	}
	return nil
}
