package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"sync"
	"time"
)

type LoginState struct {
	Verifier, Nonce string
	Expires         time.Time
}
type Auth struct {
	Store       *Store
	mu          sync.Mutex
	Users       map[string]User
	Memberships map[string][]Membership
	Sessions    map[string]Session
	States      map[string]LoginState
}

func NewAuth(s *Store) *Auth {
	a := &Auth{Store: s, Users: map[string]User{}, Memberships: map[string][]Membership{}, Sessions: map[string]Session{}, States: map[string]LoginState{}}
	s.Identity = a
	return a
}
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func (a *Auth) User(ctx context.Context, username, issuer, subject string) (User, error) {
	if a.Store.Pool != nil {
		var u User
		err := a.Store.Pool.QueryRow(ctx, "SELECT id,name,username,password_hash,issuer,subject,active FROM users WHERE ($1<>'' AND username=$1) OR ($2<>'' AND issuer=$2 AND subject=$3)", username, issuer, subject).Scan(&u.ID, &u.Name, &u.Username, &u.Hash, &u.Issuer, &u.Subject, &u.Active)
		if err == pgx.ErrNoRows {
			return u, ErrNotFound
		}
		return u, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, u := range a.Users {
		if (username != "" && u.Username == username) || (issuer != "" && u.Issuer == issuer && u.Subject == subject) {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}
func (a *Auth) Login(ctx context.Context, username, password string) (User, error) {
	if len(password) > 72 {
		return User{}, ErrNotFound
	}
	u, err := a.User(ctx, username, "", "")
	if err != nil || !u.Active || u.Issuer != "local" { // Equalize unknown-user password work.
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$7EqJtq98hPqEX7fNZaFWoO/5RxfK96yvMLQoHu.C97oLCX/JrwCxm"), []byte(password))
		return User{}, ErrNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(password)) != nil {
		return User{}, ErrNotFound
	}
	return u, nil
}
func (a *Auth) CreateSession(ctx context.Context, u User) (string, Session, error) {
	if err := a.Store.RecoveryReady(ctx); err != nil {
		return "", Session{}, err
	}
	token := Token()
	session := Session{u.ID, HashToken(token), Token(), time.Now().Add(8 * time.Hour)}
	if a.Store.Pool != nil {
		_, err := a.Store.Pool.Exec(ctx, "INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES($1,$2,$3,$4)", session.TokenHash, u.ID, session.CSRF, session.Expires)
		return token, session, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Sessions[session.TokenHash] = session
	return token, session, nil
}
func (a *Auth) Principal(ctx context.Context, token string) (Principal, error) {
	if err := a.Store.RecoveryReady(ctx); err != nil {
		return Principal{}, err
	}
	if token == "" || len(token) > 128 {
		return Principal{}, ErrNotFound
	}
	hash := HashToken(token)
	var session Session
	var u User
	if a.Store.Pool != nil {
		err := a.Store.Pool.QueryRow(ctx, "SELECT s.user_id,s.csrf,s.expires_at,u.name,u.username,u.active FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()", hash).Scan(&session.UserID, &session.CSRF, &session.Expires, &u.Name, &u.Username, &u.Active)
		if err != nil || !u.Active {
			return Principal{}, ErrNotFound
		}
		u.ID = session.UserID
	} else {
		a.mu.Lock()
		session = a.Sessions[hash]
		u = a.Users[session.UserID]
		a.mu.Unlock()
		if session.UserID == "" || session.Expires.Before(time.Now()) || !u.Active {
			return Principal{}, ErrNotFound
		}
	}
	p := Principal{ID: u.ID, Name: u.Name, Username: u.Username, CSRF: session.CSRF, Memberships: []Membership{}}
	if a.Store.Pool != nil {
		rows, err := a.Store.Pool.Query(ctx, "SELECT w.id,w.name,m.role,m.sites,w.state FROM memberships m JOIN workspaces w ON w.id=m.workspace_id WHERE m.user_id=$1 AND m.active ORDER BY w.name", u.ID)
		if err != nil {
			return p, err
		}
		defer rows.Close()
		for rows.Next() {
			var m Membership
			if err = rows.Scan(&m.ID, &m.Name, &m.Role, &m.Sites, &m.State); err != nil {
				return p, err
			}
			p.Memberships = append(p.Memberships, m)
		}
		return p, rows.Err()
	}
	a.mu.Lock()
	p.Memberships = append(p.Memberships, a.Memberships[u.ID]...)
	a.mu.Unlock()
	a.Store.mu.Lock()
	for i, m := range p.Memberships {
		workspace := a.Store.mem.Workspaces[m.ID]
		if workspace == nil {
			p.Memberships[i].State = "unavailable"
		} else if m.State == "active" {
			p.Memberships[i].State = Str(workspace, "state")
			p.Memberships[i].Name = Str(workspace, "name")
		}
	}
	a.Store.mu.Unlock()
	return p, nil
}
func (a *Auth) Logout(ctx context.Context, token string) error {
	hash := HashToken(token)
	if a.Store.Pool != nil {
		_, err := a.Store.Pool.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", hash)
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.Sessions, hash)
	return nil
}
func (a *Auth) SaveState(ctx context.Context, state string, s LoginState) error {
	if err := a.Store.RecoveryReady(ctx); err != nil {
		return err
	}
	if a.Store.Pool != nil {
		_, err := a.Store.Pool.Exec(ctx, "INSERT INTO oidc_states(state_hash,verifier,nonce,expires_at) VALUES($1,$2,$3,$4)", HashToken(state), s.Verifier, s.Nonce, s.Expires)
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.States[HashToken(state)] = s
	return nil
}
func (a *Auth) ConsumeState(ctx context.Context, state string) (LoginState, error) {
	var s LoginState
	if a.Store.Pool != nil {
		err := a.Store.Pool.QueryRow(ctx, "DELETE FROM oidc_states WHERE state_hash=$1 AND expires_at>now() RETURNING verifier,nonce,expires_at", HashToken(state)).Scan(&s.Verifier, &s.Nonce, &s.Expires)
		return s, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.States[HashToken(state)]
	delete(a.States, HashToken(state))
	if !ok || s.Expires.Before(time.Now()) {
		return s, errors.New("expired sign-in state")
	}
	return s, nil
}
func membership(p Principal, ws string) (Membership, bool) {
	for _, m := range p.Memberships {
		if m.ID == ws && m.State == "active" {
			return m, true
		}
	}
	return Membership{}, false
}
func allowed(m Membership, action string) bool {
	switch action {
	case "read":
		return true
	case "audit":
		return m.Role == "admin" || m.Role == "lead" || m.Role == "auditor"
	case "approve", "configure":
		return m.Role == "admin" || m.Role == "lead"
	case "engineer":
		return m.Role == "admin" || m.Role == "lead" || m.Role == "engineer"
	default:
		return m.Role == "admin" || m.Role == "lead" || m.Role == "engineer" || m.Role == "operator"
	}
}
func sharedReadTable(table string) bool {
	return table == "monitoring_templates" || table == "services"
}

func visible(m Membership, o Object) bool {
	if len(m.Sites) == 0 {
		return true
	}
	site := Str(o, "site")
	if site == "" {
		// Shared catalogue knowledge remains governed by whole-workspace writes.
		if Str(o, "record_type") == "monitoring_template" || Str(o, "record_type") == "service" {
			return true
		}
		return false
	}
	for _, s := range m.Sites {
		if s == site {
			return true
		}
	}
	return false
}
