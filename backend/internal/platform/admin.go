package platform

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/url"
	"strings"
)

func CreateWorkspace(ctx context.Context, dsn, name string) (string, error) {
	if strings.TrimSpace(name) == "" || len(name) > 256 {
		return "", fmt.Errorf("workspace name requires 1–256 bytes")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT require_normal_installation()"); err != nil {
		return "", recoveryError(err)
	}
	id := ID()
	if _, err = tx.Exec(ctx, "INSERT INTO workspaces(id,name,state,state_reason) VALUES($1,$2,'suspended','Awaiting local commissioning')", id, name); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", id); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO ui_cursors(workspace_id) VALUES($1)", id); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data) VALUES($1,$2,current_user,'workspace.commissioned',$1::text,'{}')", id, ID()); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO workspace_lifecycle(workspace_id,id,version,actor,previous_state,next_state,reason) VALUES($1,$2,1,current_user,'uncommissioned','suspended','Awaiting local commissioning')", id, ID()); err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

type Enrollment struct {
	Issuer, Subject, Username, Name, Workspace, Role string
	Sites                                            []string
}

func EnrollMember(ctx context.Context, dsn string, e Enrollment) (string, error) {
	if e.Sites == nil {
		e.Sites = []string{}
	}
	u, err := url.Parse(e.Issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || e.Subject == "" || len(e.Subject) > 512 || strings.TrimSpace(e.Username) == "" || e.Name == "" || !validID.MatchString(e.Workspace) {
		return "", fmt.Errorf("HTTPS issuer, explicit subject, username, name and workspace UUID are required")
	}
	roles := map[string]bool{"viewer": true, "operator": true, "engineer": true, "lead": true, "admin": true, "auditor": true}
	if !roles[e.Role] {
		return "", fmt.Errorf("invalid membership role")
	}
	if len(e.Sites) > 100 {
		return "", fmt.Errorf("site scope limit exceeded")
	}
	for _, site := range e.Sites {
		if strings.TrimSpace(site) == "" || len(site) > 256 {
			return "", fmt.Errorf("invalid site scope")
		}
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT require_normal_installation()"); err != nil {
		return "", recoveryError(err)
	}
	id := ID()
	var workspaceState string
	if err = tx.QueryRow(ctx, "SELECT state FROM workspaces WHERE id=$1 FOR SHARE", e.Workspace).Scan(&workspaceState); err != nil {
		return "", err
	}
	if workspaceState == "archived" {
		return "", fmt.Errorf("archived workspace enrollment is closed")
	}
	err = tx.QueryRow(ctx, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1,$2,$3,$4,$5) ON CONFLICT(issuer,subject) DO UPDATE SET name=EXCLUDED.name,active=true RETURNING id", id, e.Username, e.Name, e.Issuer, e.Subject).Scan(&id)
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES($1,$2,$3,$4) ON CONFLICT(user_id,workspace_id) DO UPDATE SET role=EXCLUDED.role,sites=EXCLUDED.sites,active=true", id, e.Workspace, e.Role, Marshal(e.Sites)); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", e.Workspace); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data) VALUES($1,$2,current_user,'membership.enrolled',$3,$4)", e.Workspace, ID(), id, Marshal(Object{"role": e.Role, "sites": e.Sites})); err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}
