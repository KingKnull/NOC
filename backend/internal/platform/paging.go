package platform

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"
)

// PageTransport returns gateway acceptance, never a human delivery claim.
// A qualified gateway must deduplicate the stable notification id.
type PageTransport interface {
	Send(context.Context, Object) error
}
type routeNamedTransport interface {
	RouteName() string
}
type channelRouteNamedTransport interface {
	RouteNameForChannel(string) string
}
type WebhookPager struct {
	URL, Token string
	Client     *http.Client
}
type ChannelPager struct{ Primary, Fallback PageTransport }

func (p *WebhookPager) RouteName() string { return "local_webhook" }

func (p *ChannelPager) RouteNameForChannel(channel string) string {
	transport := p.Primary
	if channel == "fallback" {
		transport = p.Fallback
	}
	if named, ok := transport.(routeNamedTransport); ok {
		return named.RouteName()
	}
	return "local_webhook"
}

func pagingRouteName(pager PageTransport, channel string) string {
	if byChannel, ok := pager.(channelRouteNamedTransport); ok {
		return byChannel.RouteNameForChannel(channel)
	}
	if named, ok := pager.(routeNamedTransport); ok {
		return named.RouteName()
	}
	return "local_webhook"
}

func (p *ChannelPager) Send(ctx context.Context, notice Object) error {
	transport := p.Primary
	if Str(notice, "channel") == "fallback" {
		transport = p.Fallback
	}
	if transport == nil {
		return fmt.Errorf("approved paging channel is unconfigured")
	}
	return transport.Send(ctx, notice)
}

func NewWebhookPager(endpoint, token string, allowedHosts []string, dev bool) (*WebhookPager, error) {
	if endpoint == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("invalid local paging URL")
	}
	loopback := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(dev && loopback && u.Scheme == "http") {
		return nil, fmt.Errorf("local paging requires HTTPS (HTTP loopback allowed in development)")
	}
	allowed := false
	for _, host := range allowedHosts {
		if strings.EqualFold(strings.TrimSpace(host), u.Hostname()) {
			allowed = true
		}
	}
	if !allowed {
		return nil, fmt.Errorf("paging host must be in NOC_PAGING_ALLOWED_HOSTS")
	}
	if len(token) < 24 || strings.ContainsAny(token, "\r\n") {
		return nil, fmt.Errorf("paging gateway token must contain 24+ characters")
	}
	return &WebhookPager{endpoint, token, &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (p *WebhookPager) Send(ctx context.Context, notice Object) error {
	body := Object{"schema_version": 1, "notification_id": Str(notice, "id"), "workspace_id": Str(notice, "workspace_id"), "alert_id": Str(notice, "alert_id"), "summary": Str(notice, "summary"), "site": Str(notice, "site")}
	body["recipient_id"] = Str(notice, "recipient_id")
	body["root_id"] = Str(notice, "root_id")
	body["stage"] = Num(notice, "stage")
	body["severity"], body["policy_definition_hash"] = Str(notice, "severity"), Str(notice, "policy_definition_hash")
	body["ack_deadline_at"] = Str(notice, "ack_deadline_at")
	body["callback_path"] = "/api/v1/callbacks/" + Str(notice, "channel")
	body["route_ref"] = Str(notice, "primary_route")
	if Str(notice, "channel") == "fallback" {
		body["route_ref"] = Str(notice, "fallback_route")
	}
	if Str(notice, "delivery_id") != "" {
		body["schema_version"] = 2
		body["delivery_id"] = deliveryIdentity(notice)
		body["delivery_revision"] = Num(notice, "delivery_revision")
	}
	request, err := http.NewRequestWithContext(ctx, "POST", p.URL, bytes.NewReader(Marshal(body)))
	if err != nil {
		return fmt.Errorf("paging request invalid")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+p.Token)
	request.Header.Set("Idempotency-Key", deliveryIdentity(notice))
	response, err := p.Client.Do(request)
	if err != nil {
		return fmt.Errorf("local paging gateway unavailable")
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("paging gateway returned HTTP %d", response.StatusCode)
	}
	return nil
}
func (s *Store) DispatchOne(ctx context.Context, ws, owner string, pager PageTransport) error {
	if pager == nil {
		return nil
	}
	if err := s.ReevaluateRouting(ctx, ws); err != nil {
		return err
	}
	var claimed Object
	err := s.With(ctx, ws, func(t *Tx) error {
		if err := t.RequireActive(ctx); err != nil {
			return err
		}
		return t.pagingDispatchCandidates(ctx, func(notice Object) (bool, error) {
			if Str(notice, "ack_state") == "acknowledged" {
				return false, nil
			}
			state := Str(notice, "state")
			due, _ := time.Parse(time.RFC3339Nano, Str(notice, "next_attempt_at"))
			lease, _ := time.Parse(time.RFC3339Nano, Str(notice, "lease_until"))
			if (state != "pending" && state != "retry" && !(state == "dispatching" && !lease.After(t.now))) || due.After(t.now) {
				return false, nil
			}
			alert, err := t.Get(ctx, "alerts", Str(notice, "alert_id"))
			if err != nil {
				return false, err
			}
			if Str(alert, "state") != "firing" || Str(alert, "routing") != "active" {
				return false, nil
			}
			before := Clone(notice)
			if Num(notice, "attempts") == 0 {
				notice["severity"], notice["policy_id"], notice["policy_definition_hash"] = Str(alert, "severity"), Str(alert, "policy_id"), Str(alert, "policy_definition_hash")
			}
			if err = t.configureNotice(ctx, notice); err != nil {
				return false, err
			}
			if Str(notice, "routing_status") != "configured" {
				if !reflect.DeepEqual(before, notice) {
					if err = t.Put(ctx, "notifications", notice, Num(notice, "version")); err != nil {
						return false, err
					}
					if err = t.Change(ctx, "notifications", Str(notice, "id"), Str(notice, "site")); err != nil {
						return false, err
					}
				}
				return false, nil
			}
			if _, err = t.PagingMember(ctx, Str(notice, "recipient_id"), Str(notice, "site")); err == ErrNotFound {
				notice["routing_status"] = "recipient_unavailable"
				notice["last_error"] = "Assigned paging recipient is no longer authorized."
				if !reflect.DeepEqual(before, notice) {
					if err = t.Put(ctx, "notifications", notice, Num(notice, "version")); err != nil {
						return false, err
					}
					if err = t.Change(ctx, "notifications", Str(notice, "id"), Str(notice, "site")); err != nil {
						return false, err
					}
				}
				return false, nil
			} else if err != nil {
				return false, err
			}
			notice["state"] = "dispatching"
			notice["owner"] = owner
			notice["lease_until"] = Stamp(t.now.Add(30 * time.Second))
			notice["generation"] = Num(notice, "generation") + 1
			notice["attempts"] = Num(notice, "attempts") + 1
			notice["route"] = pagingRouteName(pager, Str(notice, "channel"))
			if err = t.Put(ctx, "notifications", notice, Num(notice, "version")); err != nil {
				return false, err
			}
			if err = t.Audit(ctx, "worker", "notification.dispatch_claimed", Str(notice, "id"), pagingAttemptEvidence(notice, "not_observed")); err != nil {
				return false, err
			}
			claimed = Clone(notice)
			claimed["workspace_id"] = ws
			return true, nil
		}) // Commit visible coverage gaps even when no intent can be claimed.
	})
	if err != nil {
		return err
	}
	if claimed == nil {
		return ErrNotFound
	}
	sendErr := s.sendRecoveryFenced(ctx, claimed, pager)
	return s.With(ctx, ws, func(t *Tx) error {
		notice, err := t.Get(ctx, "notifications", Str(claimed, "id"))
		if err != nil {
			return err
		}
		lease, _ := time.Parse(time.RFC3339Nano, Str(notice, "lease_until"))
		if Str(notice, "state") != "dispatching" || Str(notice, "owner") != owner || Num(notice, "generation") != Num(claimed, "generation") || !lease.After(t.now) {
			return ErrConflict
		}
		notice["lease_until"] = ""
		notice["owner"] = ""
		if sendErr == nil || (Num(notice, "delivery_callback_version") > Num(claimed, "delivery_callback_version") && Str(notice, "delivery_state") == "delivered") {
			notice["state"] = "gateway_accepted"
			if sendErr == nil {
				notice["gateway_accepted_at"] = Stamp(t.now)
			}
			notice["last_error"] = ""
		} else if Str(notice, "ack_state") == "acknowledged" {
			notice["state"] = "cancelled"
			notice["last_error"] = "Human acknowledgement received during gateway request."
		} else {
			// Persist a fixed error class; gateway response bodies/credentials are never stored.
			notice["last_error"] = "Local gateway request failed; retry requires gateway deduplication."
			if Num(notice, "delivery_callback_version") <= Num(claimed, "delivery_callback_version") {
				notice["delivery_state"] = "ambiguous"
			}
			notice["state"] = "retry"
			notice["next_attempt_at"] = Stamp(t.now.Add(time.Duration(Num(notice, "attempts")*Num(notice, "attempts")) * time.Minute))
			if Num(notice, "attempts") >= 5 {
				notice["state"] = "dead_letter"
			}
		}
		if err = t.Put(ctx, "notifications", notice, Num(notice, "version")); err != nil {
			return err
		}
		sendResult := "accepted"
		if sendErr != nil {
			sendResult = "unconfirmed"
		}
		if err = t.Audit(ctx, "worker", "notification."+Str(notice, "state"), Str(notice, "id"), pagingAttemptEvidence(notice, sendResult)); err != nil {
			return err
		}
		return t.Change(ctx, "notifications", Str(notice, "id"), Str(notice, "site"))
	})
}

// Retain the normal-installation lock through gateway I/O. Quarantine waits
// for admitted requests to return before committing its cancellation fence;
// dispatches that have only claimed an intent must obtain fresh admission.
// The gateway transport has its own timeout. No workspace/cursor lock is held
// here, so callbacks and independent domain work can continue normally.
func (s *Store) sendRecoveryFenced(ctx context.Context, claimed Object, pager PageTransport) error {
	if s.Pool == nil {
		if err := s.RecoveryReady(ctx); err != nil {
			return err
		}
		return pager.Send(ctx, claimed)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT require_normal_installation()"); err != nil {
		return recoveryError(err)
	}
	ws := Str(claimed, "workspace_id")
	if _, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id',$1,true)", ws); err != nil {
		return err
	}
	var allowed bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM notifications n JOIN workspaces w ON w.id=n.workspace_id
 WHERE n.workspace_id=$1 AND n.id=$2 AND w.state='active' AND n.data->>'state'='dispatching'
 AND n.data->>'owner'=$3 AND (n.data->>'generation')::bigint=$4 AND (n.data->>'lease_until')::timestamptz>clock_timestamp())`, ws, Str(claimed, "id"), Str(claimed, "owner"), Num(claimed, "generation")).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return ErrConflict
	}
	sendErr := pager.Send(ctx, claimed)
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return sendErr
}
func (s *Store) PagingWorker(ctx context.Context, pager PageTransport, onError func(error)) {
	if pager == nil {
		return
	}
	owner := "pager:" + ID()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			workspaces, err := s.OperationalWorkspaces(ctx)
			if err != nil {
				onError(err)
				continue
			}
			if err = s.Heartbeat(ctx, owner, "paging"); err != nil {
				onError(err)
				continue
			}
			for _, ws := range workspaces {
				if err = s.DispatchOne(ctx, ws, owner, pager); err != nil && err != ErrNotFound && err != ErrWorkspaceInactive {
					onError(err)
				}
			}
		}
	}
}
