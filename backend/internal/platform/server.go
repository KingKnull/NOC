package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/sentinel"
)

type Server struct {
	Config                   Config
	Store                    *Store
	Auth                     *Auth
	Provider                 *oidc.Provider
	OIDCClient               *http.Client
	OAuth                    *oauth2.Config
	Telemetry                TelemetryStore
	Logs                     *LogRuntime
	Sentinel                 *SentinelRuntime
	TelemetryCapacity        TelemetryCapacityPolicy
	CollectorRepairPublicKey ed25519.PublicKey
	instrumentation          *processMetrics
	mux                      *http.ServeMux
	mu                       sync.Mutex
	credential               map[string]struct{ WS, Hash string }
	topologyCursorKey        []byte
	*networkEngine
	logins map[string]struct {
		Count int
		At    time.Time
	}
	loginTotal struct {
		Count int
		At    time.Time
	}
}

func NewServer(ctx context.Context, cfg Config, store *Store, auth *Auth) (*Server, error) {
	if cfg.AuthMode != "local" && cfg.AuthMode != "oidc" {
		return nil, fmt.Errorf("authentication mode must be local or oidc")
	}
	public, err := url.Parse(cfg.PublicURL)
	if err != nil || public.Host == "" || public.User != nil || public.RawQuery != "" || public.Fragment != "" || (public.Path != "" && public.Path != "/") || (!cfg.Dev && public.Scheme != "https") || (cfg.Dev && public.Scheme != "https" && public.Scheme != "http") {
		return nil, fmt.Errorf("public URL must be an HTTPS origin (HTTP allowed in development)")
	}
	s := &Server{Config: cfg, Store: store, Auth: auth, networkEngine: &networkEngine{Store: store}, instrumentation: newProcessMetrics(), topologyCursorKey: []byte(Token()), credential: map[string]struct{ WS, Hash string }{}, logins: map[string]struct {
		Count int
		At    time.Time
	}{}}
	s.TelemetryCapacity, err = telemetryCapacityFromEnv()
	if err != nil {
		return nil, err
	}
	if cfg.AuthMode == "oidc" {
		s.Provider, s.OIDCClient, err = discoverOIDC(ctx, cfg)
		if err != nil {
			return nil, err
		}
		s.OAuth = &oauth2.Config{ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret, Endpoint: s.Provider.Endpoint(), RedirectURL: strings.TrimSuffix(cfg.PublicURL, "/") + "/auth/callback", Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}
	}
	s.Telemetry, err = TelemetryFromEnv()
	if err != nil {
		return nil, err
	}
	s.Logs, err = LogsFromEnv()
	if err != nil {
		return nil, err
	}
	if path := cfg.CollectorRepairPublicKeyFile; path != "" {
		s.CollectorRepairPublicKey, err = evidence.PublicKey(path)
		if err != nil {
			return nil, fmt.Errorf("collector repair signing trust unavailable: %w", err)
		}
		if cfg.CollectorRepairPublicKeyID != evidence.Hash(s.CollectorRepairPublicKey) {
			return nil, fmt.Errorf("collector repair signing key differs from independently provisioned key ID")
		}
	}
	if cfg.AuthMode == "local" && !cfg.Dev {
		return nil, fmt.Errorf("native password login is a development profile; configure local OIDC for production")
	}
	s.Sentinel, err = sentinelRuntimeForConfig(cfg)
	if err != nil {
		return nil, err
	}
	s.snmpSecrets, err = snmpSecretsFromEnv()
	if err != nil {
		return nil, err
	}
	s.collectSNMP = collectSNMPLive
	s.mux = http.NewServeMux()
	s.registerLogRoutes()
	s.registerDiscoveryRoutes()
	s.registerSnmpRoutes()
	s.registerLinkClaimRoutes()
	s.registerInterfaceEntityRoutes()
	s.registerVlanEntityRoutes()
	s.registerOsqueryRoutes()
	s.registerZeekRoutes()
	s.registerTopologyRoutes()
	s.RegisterSentinelRoutes()
	s.mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, Object{"status": "ok", "version": "0.1.0"})
	})
	s.mux.HandleFunc("GET /metrics", s.metrics)
	s.mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		challenge, err := readinessChallenge(r)
		if err != nil {
			problem(w, 400, "invalid_health_challenge", "Supply one 64-character lowercase hexadecimal health challenge.")
			return
		}
		ctx, cancel := boundedHealthContext(r.Context())
		defer cancel()
		if store.Pool != nil && store.Pool.Ping(ctx) != nil {
			problem(w, 503, "dependency_unavailable", "Database is unavailable.")
			return
		}
		if store.Pool != nil {
			if store.SchemaReady(ctx) != nil {
				problem(w, 503, "schema_unavailable", "Database schema is incompatible with this application.")
				return
			}
			health, err := store.WorkerHealth(ctx)
			if err != nil || Num(health, "event_workers") == 0 {
				problem(w, 503, "worker_unavailable", "Event worker heartbeat is unavailable.")
				return
			}
			if os.Getenv("NOC_REQUIRE_PAGING_READY") == "1" && Num(health, "paging_workers") == 0 {
				problem(w, 503, "paging_worker_unavailable", "Paging worker heartbeat is unavailable.")
				return
			}
			if os.Getenv("NOC_REQUIRE_COVERAGE_READY") == "1" && Num(health, "coverage_workers") == 0 {
				problem(w, 503, "coverage_worker_unavailable", "Coverage worker heartbeat is unavailable.")
				return
			}
		}
		result := Object{"status": "ready", "database": "postgresql"}
		if challenge != "" {
			result["health_protocol"], result["health_challenge"] = "challenge-v1", challenge
		}
		respond(w, 200, result)
	})
	s.mux.HandleFunc("GET /api/v1/auth/config", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, Object{"mode": cfg.AuthMode, "development": cfg.Dev, "training_data": cfg.Seed, "version": "0.1.0", "login_url": "/auth/login"})
	})
	s.mux.HandleFunc("POST /auth/login", s.localLogin)
	s.mux.HandleFunc("GET /auth/login", s.oidcLogin)
	s.mux.HandleFunc("GET /auth/callback", s.oidcCallback)
	s.mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.authenticate(w, r)
		if !ok || !s.csrf(w, r, p) {
			return
		}
		cookie, _ := r.Cookie("noc_session")
		if err := s.Auth.Logout(r.Context(), cookie.Value); err != nil {
			failure(w, err)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "noc_session", Path: "/", MaxAge: -1, HttpOnly: true, Secure: !cfg.Dev, SameSite: http.SameSiteLaxMode})
		respond(w, 200, Object{"ok": true})
	})
	s.mux.HandleFunc("GET /api/v1/me", func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.authenticate(w, r)
		if ok {
			respond(w, 200, p)
		}
	})
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/snapshot", s.snapshot)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/shared-views", s.sharedViews)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/shared-views", s.sharedViews)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/shared-views/{id}", s.sharedViews)
	s.mux.HandleFunc("PATCH /api/v1/workspaces/{ws}/shared-views/{id}", s.sharedViews)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/shared-views/{id}/{action}", s.sharedViews)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/shared-views/{id}/history", s.sharedViewHistory)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/command-center", s.commandCenter)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/dashboard-widgets", s.dashboardWidgetCapabilities)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/dashboards", s.dashboards)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/dashboards", s.dashboards)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/dashboards/{id}", s.dashboards)
	s.mux.HandleFunc("PATCH /api/v1/workspaces/{ws}/dashboards/{id}", s.dashboards)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/dashboards/{id}/data", s.dashboardData)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/dashboards/{id}/history", func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("action", "history"); s.dashboards(w, r) })
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/dashboards/{id}/{action}", s.dashboards)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/alerts/{id}/response", s.alertResponseContext)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/alerts/{id}/network", func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("kind", "alerts")
		s.responseNetwork(w, r)
	})
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/incidents/{id}/network", func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("kind", "incidents")
		s.responseNetwork(w, r)
	})
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/network/sources/{id}", s.sourceNetworkEvidence)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/network/findings/{id}/{action}", s.networkFindingAction)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/alerts/bulk-triage", s.bulkAlertTriage)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/incidents/{id}/response", s.incidentResponseContext)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/incidents/{id}/outcome-propose", s.incidentOutcome)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/incidents/{id}/outcome-approve", s.incidentOutcome)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/notifications/{id}/paging-evidence", s.pagingEvidence)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/lifecycle", s.workspaceLifecycle)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/lifecycle", s.workspaceTransition)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/retention", s.retentionRead)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/retention/checkpoints", s.captureEvidenceCheckpoint)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/retention/checkpoints/{id}", s.evidenceCheckpoint)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/retention/telemetry-purge", s.retentionTelemetryPurge)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/retention/{section}", s.retentionMutation)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/retention/{section}/{id}/{action}", s.retentionMutation)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-authority", s.collectorHostAuthority)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-claim", s.collectorHostAuthority)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-claim-review", s.collectorHostAuthority)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-propose", s.collectorBackout)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-approve", s.collectorBackout)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-authority", s.collectorBackout)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-claim", s.collectorBackout)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-report", s.collectorBackout)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-claim-review", s.collectorBackout)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/reports/{report}", s.report)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/stream", s.stream)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/audit", s.audit)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/oncall-members", s.oncallMembers)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/oncall-calendar", s.oncallCalendar)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/oncall-calendar/preview", s.previewOncallCalendar)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/catalog-members", s.oncallMembers)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/incidents/{id}/coordination", s.incidentCoordination)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/incidents/{id}/links", s.relatedIncidentLinks)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/incidents/{id}/link-review", s.incidentLinkReview)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/problems/{id}/incidents", s.relatedIncidentLinks)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/problems/{id}/investigation", s.problemInvestigation)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/assets/{id}/coverage", s.assetCoverage)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/assets/{id}/coverage-history", s.assetCoverageHistory)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/connectors/{id}/diagnostics", s.collectorServiceDiagnostics)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/assets/{id}/monitoring-timeline", s.assetMonitoringTimeline)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/assets/{id}/services", s.serviceRelationships)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/services/{id}/components", s.serviceRelationships)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/services/{id}/catalog-history", s.serviceCatalogHistory)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/services/{id}/availability", s.serviceAvailability)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/services/{id}/slo-propose", s.serviceSLOMutation("slo-propose"))
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/services/{id}/slo-approve", s.serviceSLOMutation("slo-approve"))
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/services/{id}/slo-retire", s.serviceSLOMutation("slo-retire"))
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/services/{id}/evaluate-burn-alert", s.serviceEvaluateBurnAlert)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/maintenance/simulate-impact", s.simulateMaintenanceImpact)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/suppressions", s.workspaceSuppressions)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/incidents/{id}/root-cause", s.incidentRootCause)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/connectors/{id}/inventory", s.connectorInventory)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/connectors/{id}/conditions", s.metricConditionContext)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/alerts/rule-health", s.alertRuleHealth)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/condition-validate", s.validateMetricConditions)
	s.mux.HandleFunc(metricBacktestRoute, s.backtestMetricConditions)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/connectors/{id}/collector-config", s.collectorConfig)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/connectors/{id}/telemetry", s.collectorTelemetry)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/connectors/{id}/admission-capacity", s.collectorAdmissionCapacity)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/connectors/{id}/replay-review", s.reviewCollectorReplay)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/inventory_candidates/bulk-import", s.bulkInventoryImport)
	s.mux.HandleFunc("POST /api/v1/callbacks/{gateway}", s.pagingCallback)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/quarantine", s.quarantine)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/quarantine/{id}/replay", s.replay)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/{kind}", s.collection)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/{kind}/{id}", s.detail)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/{kind}", s.create)
	s.mux.HandleFunc("POST /api/v1/workspaces/{ws}/{kind}/{id}/{action}", s.action)
	s.mux.HandleFunc("POST /api/v1/ingest/{connector}/events", s.ingest)
	s.mux.HandleFunc("POST /api/v1/ingest/{connector}/heartbeat", s.ingest)
	s.mux.HandleFunc("POST /api/v1/ingest/{connector}/observations", s.ingest)
	s.mux.HandleFunc("POST /api/v1/ingest/{connector}/inventory", s.ingest)
	s.mux.HandleFunc("POST /api/v1/ingest/{connector}/telegraf", s.ingest)
	s.mux.HandleFunc("POST /api/v1/ingest/{connector}/flows", s.ingest)
	s.mux.HandleFunc("GET /api/v1/workspaces/{ws}/connectors/{id}/flows", s.queryFlows)
	s.mux.HandleFunc("GET /api/v1/platform/health", s.platformHealth)
	if cfg.FrontendDir != "" {
		s.mux.Handle("/", newFrontendFileHandler(cfg.FrontendDir))
	}
	return s, nil
}

// noListFileSystem serves static console files and root index.html while
// refusing automatic directory listings for subdirectories such as /fonts/.
type noListFileSystem struct {
	base http.FileSystem
}

func (fs noListFileSystem) Open(name string) (http.File, error) {
	f, err := fs.base.Open(name)
	if err != nil {
		return nil, err
	}
	stat, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if stat.IsDir() {
		index := strings.TrimSuffix(name, "/") + "/index.html"
		idx, idxErr := fs.base.Open(index)
		if idxErr != nil {
			_ = f.Close()
			return nil, os.ErrNotExist
		}
		_ = idx.Close()
	}
	return f, nil
}

func isImmutableConsoleAsset(urlPath string) bool {
	if strings.HasPrefix(urlPath, "/assets/") && len(urlPath) > len("/assets/") {
		return strings.HasSuffix(urlPath, ".js") ||
			strings.HasSuffix(urlPath, ".css") ||
			strings.HasSuffix(urlPath, ".woff2") ||
			strings.HasSuffix(urlPath, ".svg")
	}
	return strings.HasPrefix(urlPath, "/fonts/") && strings.HasSuffix(urlPath, ".woff2")
}

func newFrontendFileHandler(dir string) http.Handler {
	fs := noListFileSystem{base: http.Dir(dir)}
	files := http.FileServer(fs)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && isImmutableConsoleAsset(r.URL.Path) {
			if f, err := fs.Open(r.URL.Path); err == nil {
				if stat, statErr := f.Stat(); statErr == nil && !stat.IsDir() {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				_ = f.Close()
			}
		}
		files.ServeHTTP(w, r)
	})
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	tracked := &statusWriter{ResponseWriter: w}
	forward := http.ResponseWriter(tracked)
	if _, supportsFlush := w.(http.Flusher); supportsFlush {
		forward = &flushStatusWriter{tracked}
	}
	bodyLimit := int64(262144)
	if _, pattern := s.mux.Handler(r); pattern == metricBacktestRoute {
		bodyLimit = maxMetricBacktestBody
	} else if pattern == "POST /api/v1/sentinel/{ws}/agents/{id}/samples" || pattern == "POST /api/v1/sentinel/{ws}/agents/{id}/records" {
		bodyLimit = sentinel.MaxSampleBytes
	} else if pattern == "POST /api/v1/sentinel/{ws}/agents/{id}/logs" || pattern == "POST /api/v1/logs/ingest" || pattern == "POST /api/v1/logs/ingest/batch" {
		bodyLimit = 1 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("request panic", "path", r.URL.Path)
			problem(forward, 500, "internal_error", "The request could not be completed.")
		}
		s.instrumentation.observe(r, tracked.status, time.Since(started))
	}()
	if r.URL.Path != "/health/live" && r.URL.Path != "/metrics" {
		if err := s.Store.RecoveryReady(r.Context()); err != nil {
			if errors.Is(err, ErrRecoveryQuarantined) {
				failure(forward, err)
			} else {
				problem(forward, 503, "recovery_guard_unavailable", "The installation recovery fence is unavailable.")
			}
			return
		}
	}
	s.mux.ServeHTTP(forward, r)
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, Object{"code": code, "message": message, "request_id": ID()})
}
func failure(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrRecoveryQuarantined) {
		problem(w, 503, "recovery_quarantined", "The installation is quarantined for recovery. Operational release requires completed reconciliation.")
		return
	}
	if err == ErrWorkspaceInactive {
		problem(w, 503, "workspace_paused", "Workspace operations are paused. Retain local delivery intents and retry after activation.")
		return
	}
	switch {
	case errors.Is(err, errAssessmentCapacity):
		problem(w, 503, "assessment_capacity", "The complete assessment exceeds its retained-data budget. No assessment was produced. Use bounded inventory and alert views for investigation.")
	case errors.Is(err, ErrDatabaseBusy):
		problem(w, 503, "database_busy", "Database capacity is temporarily unavailable. Refresh current state before retrying.")
	case errors.Is(err, ErrNotFound):
		problem(w, 404, "not_found", "The resource is unavailable.")
	case errors.Is(err, ErrIdempotency):
		problem(w, 409, "idempotency_conflict", "Idempotency key was reused with different request content.")
	case errors.Is(err, ErrSeparation):
		problem(w, 403, "separation_of_duties", "A different authorized person must approve this request.")
	case errors.Is(err, ErrConflict):
		problem(w, 412, "conflict", "The resource changed or the transition conflicts. Refresh and try again.")
	case errors.Is(err, ErrPageQuery):
		problem(w, 400, "invalid_cursor", "Queue ordering or pagination changed. Return to the first page under the current query and scope.")
	default:
		slog.Error("request failed", "error", err.Error())
		problem(w, 500, "internal_error", "The request could not be completed.")
	}
}
func decode(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return fmt.Errorf("Content-Type must be application/json")
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("invalid or oversized JSON request")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("request must contain one bounded JSON value")
	}
	return nil
}
func (s *Server) originOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return (origin == "" && r.Header.Get("Sec-Fetch-Site") != "cross-site") || origin == strings.TrimSuffix(s.Config.PublicURL, "/")
}
func (s *Server) csrf(w http.ResponseWriter, r *http.Request, p Principal) bool {
	if !s.originOK(r) || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(p.CSRF)) != 1 {
		problem(w, 403, "csrf_denied", "Request authenticity could not be verified.")
		return false
	}
	return true
}
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	cookie, err := r.Cookie("noc_session")
	if err != nil {
		problem(w, 401, "unauthenticated", "Sign in to continue.")
		return Principal{}, false
	}
	p, err := s.Auth.Principal(r.Context(), cookie.Value)
	if err != nil {
		problem(w, 401, "unauthenticated", "Your session ended. Sign in again.")
		return p, false
	}
	if p.ID == DevReviewerUser && (!s.Config.Dev || s.Config.AuthMode != "local") {
		problem(w, 401, "unauthenticated", "Development test identities are unavailable in this profile.")
		return Principal{}, false
	}
	return p, true
}
func (s *Server) scope(w http.ResponseWriter, r *http.Request, action string) (Principal, Membership, bool) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return p, Membership{}, false
	}
	m, exists := membership(p, r.PathValue("ws"))
	if r.Method == "GET" {
		m, exists = readMembership(p, r.PathValue("ws"))
	}
	if !exists {
		problem(w, 404, "not_found", "The workspace is unavailable.")
		return p, m, false
	}
	if !allowed(m, action) {
		problem(w, 403, "forbidden", "Your role cannot perform this action.")
		return p, m, false
	}
	if r.Method != "GET" && !s.csrf(w, r, p) {
		return p, m, false
	}
	*r = *r.WithContext(context.WithValue(r.Context(), workspaceAccessKey{}, workspaceAccess{Membership: m, ReadOnly: r.Method == "GET"}))
	return p, m, true
}
func (s *Server) session(w http.ResponseWriter, r *http.Request, u User) {
	token, session, err := s.Auth.CreateSession(r.Context(), u)
	if err != nil {
		failure(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "noc_session", Value: token, Path: "/", HttpOnly: true, Secure: !s.Config.Dev, SameSite: http.SameSiteLaxMode, MaxAge: 8 * 3600})
	p, err := s.Auth.Principal(r.Context(), token)
	if err != nil {
		failure(w, err)
		return
	}
	p.CSRF = session.CSRF
	respond(w, 200, p)
}
func (s *Server) localLogin(w http.ResponseWriter, r *http.Request) {
	if s.Config.AuthMode != "local" || !s.Config.Dev {
		problem(w, 404, "not_found", "Use the local identity provider.")
		return
	}
	if !s.originOK(r) {
		problem(w, 403, "csrf_denied", "Sign-in origin is invalid.")
		return
	}
	s.mu.Lock()
	now := time.Now()
	address, _, parseErr := net.SplitHostPort(r.RemoteAddr)
	if parseErr != nil {
		address = r.RemoteAddr
	}
	attempt := s.logins[address]
	if now.Sub(attempt.At) > time.Minute {
		attempt.Count = 0
		attempt.At = now
	}
	attempt.Count++
	_, knownAddress := s.logins[address]
	if knownAddress || len(s.logins) < 4096 {
		s.logins[address] = attempt
	}
	if now.Sub(s.loginTotal.At) > time.Minute {
		s.loginTotal.Count = 0
		s.loginTotal.At = now
	}
	s.loginTotal.Count++
	limited := attempt.Count > 10 || s.loginTotal.Count > 300 || (!knownAddress && len(s.logins) >= 4096)
	for address, entry := range s.logins {
		if now.Sub(entry.At) > time.Minute {
			delete(s.logins, address)
		}
	}
	s.mu.Unlock()
	if limited {
		w.Header().Set("Retry-After", "60")
		problem(w, 429, "rate_limit", "Too many sign-in attempts. Try again shortly.")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(r, &body); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	u, err := s.Auth.Login(r.Context(), body.Username, body.Password)
	if err != nil {
		problem(w, 401, "invalid_credentials", "The sign-in details could not be verified.")
		return
	}
	s.session(w, r, u)
}
func (s *Server) oidcLogin(w http.ResponseWriter, r *http.Request) {
	if s.OAuth == nil {
		problem(w, 404, "not_found", "OIDC is not configured.")
		return
	}
	state, verifier, nonce := Token(), oauth2.GenerateVerifier(), Token()
	if err := s.Auth.SaveState(r.Context(), state, LoginState{verifier, nonce, time.Now().Add(5 * time.Minute)}); err != nil {
		failure(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "noc_oidc_state", Value: state, Path: "/auth", HttpOnly: true, Secure: !s.Config.Dev, SameSite: http.SameSiteLaxMode, MaxAge: 300})
	http.Redirect(w, r, s.OAuth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce)), http.StatusFound)
}
func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	if s.OAuth == nil {
		problem(w, 404, "not_found", "OIDC is not configured.")
		return
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(r.Context(), s.OIDCClient), 15*time.Second)
	defer cancel()
	state := r.URL.Query().Get("state")
	cookie, err := r.Cookie("noc_oidc_state")
	if err != nil || state == "" || cookie.Value != state {
		problem(w, 403, "invalid_state", "Sign-in state is invalid.")
		return
	}
	saved, err := s.Auth.ConsumeState(r.Context(), state)
	if err != nil {
		problem(w, 403, "invalid_state", "Sign-in state expired.")
		return
	}
	token, err := s.OAuth.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(saved.Verifier))
	if err != nil {
		problem(w, 401, "identity_error", "The identity exchange failed.")
		return
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		problem(w, 401, "identity_error", "Identity token missing.")
		return
	}
	verified, err := s.Provider.Verifier(&oidc.Config{ClientID: s.Config.OIDCClientID}).Verify(ctx, raw)
	if err != nil || verified.Nonce != saved.Nonce {
		problem(w, 401, "identity_error", "Identity verification failed.")
		return
	}
	u, err := s.Auth.User(r.Context(), "", s.Config.OIDCIssuer, verified.Subject)
	if err != nil || !u.Active {
		problem(w, 403, "membership_required", "Ask a local administrator to enroll your identity.")
		return
	}
	sessionToken, _, err := s.Auth.CreateSession(r.Context(), u)
	if err != nil {
		failure(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "noc_session", Value: sessionToken, Path: "/", HttpOnly: true, Secure: !s.Config.Dev, SameSite: http.SameSiteLaxMode, MaxAge: 8 * 3600})
	http.SetCookie(w, &http.Cookie{Name: "noc_oidc_state", Path: "/auth", MaxAge: -1, HttpOnly: true, Secure: !s.Config.Dev, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/", 303)
}
func (s *Server) collection(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	kind := r.PathValue("kind")
	if !tableOK(kind) {
		problem(w, 404, "not_found", "The collection is unavailable.")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	options := PageOptions{Limit: limit, Cursor: r.URL.Query().Get("cursor"), Query: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status"), Site: r.URL.Query().Get("site"), Severity: r.URL.Query().Get("severity"), AllowedSites: m.Sites}
	for _, key := range []string{"owner_id", "priority", "rule_id", "group"} {
		values := r.URL.Query()[key]
		if len(values) > 1 || len(r.URL.Query().Get(key)) > 256 {
			problem(w, 400, "invalid_request", "Invalid repeated or oversized queue refinement.")
			return
		}
	}
	options.OwnerID, options.Priority, options.RuleID, options.Group = r.URL.Query().Get("owner_id"), r.URL.Query().Get("priority"), r.URL.Query().Get("rule_id"), r.URL.Query().Get("group")
	if options.OwnerID == "me" {
		options.OwnerID = p.ID
	}
	if err := validateQueueRefinements(kind, options); err != nil {
		problem(w, 400, "invalid_request", err.Error())
		return
	}
	options.Acknowledged = r.URL.Query().Get("acknowledged")
	options.KnownError = r.URL.Query().Get("known_error")
	options.Sort = r.URL.Query().Get("sort")
	options.Authority = p.ID + ":" + m.Role + ":" + m.State
	if !validPageSort(kind, options.Sort) {
		problem(w, 400, "invalid_request", "Choose a supported queue order; acknowledgement deadlines apply only to alerts.")
		return
	}
	if options.KnownError != "" && (kind != "problems" || (options.KnownError != "true" && options.KnownError != "false")) {
		problem(w, 400, "invalid_request", "Invalid known-error filter.")
		return
	}
	if kind == "asset_service_links" {
		options.AssetID = r.URL.Query().Get("asset_id")
		options.ServiceID = r.URL.Query().Get("service_id")
		if options.AssetID != "" && !validID.MatchString(options.AssetID) || options.ServiceID != "" && !validID.MatchString(options.ServiceID) {
			problem(w, 400, "invalid_request", "Invalid relationship parent identity.")
			return
		}
	}
	if len(options.Query) > 256 || (options.Acknowledged != "" && options.Acknowledged != "true" && options.Acknowledged != "false") {
		problem(w, 400, "invalid_request", "Invalid search or acknowledgement filter.")
		return
	}
	var page Page
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	err := s.Store.With(ctx, m.ID, func(t *Tx) error {
		var err error
		page, err = t.Page(ctx, kind, options)
		if err != nil {
			return err
		}
		out := []Object{}
		for _, o := range page.Items {
			if visible(m, o) {
				out = append(out, s.present(t, kind, o, m))
			}
		}
		page.Items = out
		return nil
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			problem(w, 503, "query_timeout", "The queue query timed out. Retry or narrow the query; no partial result was returned.")
			return
		}
		failure(w, err)
		return
	}
	respond(w, 200, page)
}
func (s *Server) detail(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	var object Object
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		var err error
		object, err = t.Get(r.Context(), r.PathValue("kind"), r.PathValue("id"))
		if err == nil && !visible(m, object) {
			return ErrNotFound
		}
		if err == nil {
			object = s.present(t, r.PathValue("kind"), object, m)
		}
		return err
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, object)
}
func (s *Server) present(t *Tx, kind string, o Object, m Membership) Object {
	out := filterAudience(o, m)
	if kind == "oncall_schedules" {
		status := Str(out, "state")
		if status == "approved" {
			from, until, err := dutyActivationBounds(out)
			if err != nil {
				status = "invalid_activation"
			} else if !until.IsZero() && !t.now.Before(until) {
				status = "replaced"
			} else if !from.IsZero() && t.now.Before(from) {
				status = "scheduled"
			}
		}
		out["duty_status"] = status
	}
	if kind == "problems" {
		out["known_error_usable"] = problemKnownError(out, t.now)
	}
	if kind == "services" {
		out["catalog_qualification_current"] = catalogQualified(catalogSnapshot(out), t.now)
	}
	if kind == "incidents" && len(majorState(out)) > 0 {
		out["major"] = majorPresentation(out, t.now)
	}
	if kind == "monitoring_templates" {
		out["usable"] = templateUsable(out, t.now)
		due, err := time.Parse(time.RFC3339Nano, Str(templateDefinition(out), "review_due_at"))
		out["review_overdue"] = err != nil || !t.now.Before(due)
	}
	if kind == "alerts" && Str(out, "routing") == "maintenance_suppressed" {
		window, err := t.Get(context.Background(), "maintenance", Str(out, "maintenance_id"))
		if err != nil || !maintenanceActive(window, t.now) {
			out["routing"] = "active"
		}
	}
	if kind == "assets" {
		at, err := time.Parse(time.RFC3339Nano, Str(out, "last_seen"))
		if err != nil || at.After(t.now.Add(time.Minute)) || t.now.Sub(at) > 5*time.Minute {
			out["freshness"] = "stale"
			out["observed_state"] = out["state"]
			out["state"] = "unknown"
		} else {
			out["freshness"] = "current"
		}
	}
	if kind == "connectors" && Str(out, "state") != "disabled" {
		at, err := time.Parse(time.RFC3339Nano, Str(out, "last_seen"))
		if err != nil || at.After(t.now.Add(time.Minute)) || t.now.Sub(at) > 2*time.Minute {
			out["freshness"] = "stale"
			out["state"] = "disconnected"
		} else {
			out["freshness"] = "current"
		}
	}
	return out
}
func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "read")
	if !ok {
		return
	}
	out := Object{"workspace_id": m.ID, "workspace_name": m.Name, "training_data": s.Config.Seed, "server_time": Stamp(time.Now()), "version": "0.1.0"}
	counts := Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		workspace, err := t.Workspace(r.Context())
		if err != nil {
			return err
		}
		out["workspace_state"], out["workspace_version"] = Str(workspace, "state"), Num(workspace, "version")
		for _, kind := range Tables {
			page, err := t.Page(r.Context(), kind, PageOptions{Limit: 200, AllowedSites: m.Sites})
			if err != nil {
				return err
			}
			items := []Object{}
			total, err := t.Count(r.Context(), kind, m.Sites)
			if err != nil {
				return err
			}
			for _, o := range page.Items {
				items = append(items, s.present(t, kind, o, m))
			}
			out[kind] = items
			counts[kind] = total
		}
		var latest int64
		if t.sql != nil {
			if err := t.sql.QueryRow(r.Context(), "SELECT cursor FROM ui_cursors WHERE workspace_id=$1", m.ID).Scan(&latest); err != nil {
				return err
			}
		} else {
			latest = t.mem.Cursor[m.ID]
		}
		out["cursor"] = m.ID + ":" + strconv.FormatInt(latest, 10)
		summary, err := t.SummaryCounts(r.Context(), m.Sites)
		if err != nil {
			return err
		}
		for key, value := range summary {
			counts[key] = value
		}
		out["counts"] = counts
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}

const operationalStreamTimeout = 10 * time.Second

// A stream's HTTP scope is an initial authorization observation, not authority
// for future frames. Recheck the same originating session after retrieval and
// between emissions without retaining a database transaction across a write.
func (s *Server) operationalStreamMembership(ctx context.Context, r *http.Request, originating Principal, workspace string) (Membership, error) {
	if err := ctx.Err(); err != nil {
		return Membership{}, err
	}
	cookie, err := r.Cookie("noc_session")
	if err != nil {
		return Membership{}, ErrNotFound
	}
	p, err := s.Auth.Principal(ctx, cookie.Value)
	if err != nil {
		return Membership{}, err
	}
	if p.ID != originating.ID {
		return Membership{}, ErrNotFound
	}
	m, ok := membership(p, workspace)
	if !ok || !allowed(m, "read") {
		return Membership{}, ErrNotFound
	}
	return m, ctx.Err()
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	startup, stopStartup := context.WithTimeout(r.Context(), operationalStreamTimeout)
	p, m, ok := s.scope(w, r.WithContext(startup), "read")
	stopStartup()
	if !ok {
		return
	}
	if m.State != "active" {
		problem(w, 409, "workspace_paused", "Live updates require an active workspace. Read retained evidence through snapshots.")
		return
	}
	workspaceID := m.ID
	if _, ok := w.(http.Flusher); !ok {
		problem(w, 500, "unsupported", "Streaming is unavailable.")
		return
	}
	cursor := r.Header.Get("Last-Event-ID")
	if cursor == "" {
		cursor = r.URL.Query().Get("cursor")
	}
	var after int64
	if cursor != "" {
		parts := strings.Split(cursor, ":")
		if len(parts) != 2 || parts[0] != m.ID {
			problem(w, 400, "invalid_cursor", "Cursor belongs to a different stream.")
			return
		}
		var err error
		after, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil || after < 0 {
			problem(w, 400, "invalid_cursor", "Invalid cursor.")
			return
		}
	}
	controller := http.NewResponseController(w)
	// Refuse streaming transports that cannot provide the required deadline.
	// The controller unwraps middleware for the actual HTTP/1 or HTTP/2 writer.
	if err := controller.SetWriteDeadline(time.Now().Add(operationalStreamTimeout)); err != nil {
		problem(w, 500, "unsupported", "Bounded streaming is unavailable.")
		return
	}
	defer func() {
		if err := controller.SetWriteDeadline(time.Time{}); err != nil && r.Context().Err() == nil {
			slog.Debug("operational stream deadline reset failed", "workspace", workspaceID)
		}
	}()
	current := func() (Membership, error) {
		ctx, cancel := context.WithTimeout(r.Context(), operationalStreamTimeout)
		defer cancel()
		return s.operationalStreamMembership(ctx, r, p, workspaceID)
	}
	write := func(frame string) error {
		if err := r.Context().Err(); err != nil {
			return err
		}
		if err := controller.SetWriteDeadline(time.Now().Add(operationalStreamTimeout)); err != nil {
			return err
		}
		n, err := io.WriteString(w, frame)
		if err != nil {
			return err
		}
		if n != len(frame) {
			return io.ErrShortWrite
		}
		return controller.Flush()
	}
	stopped := func(phase string, err error) {
		if r.Context().Err() == nil {
			// Do not log session values, resource IDs, frames or database errors.
			slog.Debug("operational stream stopped", "workspace", workspaceID, "phase", phase, "cancelled", errors.Is(err, context.Canceled), "timeout", errors.Is(err, context.DeadlineExceeded))
		}
	}
	var err error
	if m, err = current(); err != nil {
		stopped("authority", err)
		failure(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	if err := write("event: ready\ndata: {}\n\n"); err != nil {
		stopped("ready", err)
		return
	}
	for {
		queryCtx, cancel := context.WithTimeout(r.Context(), operationalStreamTimeout)
		m, err = s.operationalStreamMembership(queryCtx, r, p, workspaceID)
		if err != nil {
			cancel()
			stopped("authority", err)
			return
		}
		queryCtx = context.WithValue(queryCtx, workspaceAccessKey{}, workspaceAccess{Membership: m, ReadOnly: true})
		changes, latest, err := s.Store.Changes(queryCtx, m.ID, after)
		cancel()
		if err != nil {
			stopped("query", err)
			return
		}
		if after > latest || latest-after > 10000 {
			if m, err = current(); err != nil {
				stopped("authority", err)
				return
			}
			if err := write("event: resync\ndata: {}\n\n"); err != nil {
				stopped("resync", err)
			}
			return
		}
		for _, c := range changes {
			if m, err = current(); err != nil {
				stopped("authority", err)
				return
			}
			after = c.Cursor
			if len(m.Sites) > 0 && !(sharedReadTable(c.Kind) && c.Site == "") {
				if c.Site == "" {
					continue
				}
				allowedSite := false
				for _, site := range m.Sites {
					if site == c.Site {
						allowedSite = true
					}
				}
				if !allowedSite {
					continue
				}
			}
			data, err := json.Marshal(c)
			if err != nil {
				stopped("encoding", err)
				return
			}
			if err := write(fmt.Sprintf("id: %s:%d\nevent: change\ndata: %s\n\n", m.ID, c.Cursor, data)); err != nil {
				stopped("change", err)
				return
			}
		}
		if m, err = current(); err != nil {
			stopped("authority", err)
			return
		}
		if err := write(": heartbeat\n\n"); err != nil {
			stopped("heartbeat", err)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.scope(w, r, "audit")
	if !ok {
		return
	}
	if len(m.Sites) > 0 {
		problem(w, 403, "scope_denied", "Workspace-wide audit access requires an unscoped audit role.")
		return
	}
	out := []Object{}
	err := s.Store.With(r.Context(), m.ID, func(t *Tx) error {
		if t.sql != nil {
			rows, err := t.sql.Query(r.Context(), "SELECT id,actor,action,resource_id,data,created_at FROM audit_records WHERE workspace_id=$1 ORDER BY created_at DESC LIMIT 200", m.ID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, actor, action, res string
				var raw []byte
				var at time.Time
				if err = rows.Scan(&id, &actor, &action, &res, &raw, &at); err != nil {
					return err
				}
				var data Object
				_ = json.Unmarshal(raw, &data)
				out = append(out, Object{"id": id, "actor": actor, "action": action, "resource_id": res, "data": data, "created_at": Stamp(at)})
			}
			return rows.Err()
		}
		records := t.mem.Audit[m.ID]
		for i := len(records) - 1; i >= 0 && len(out) < 200; i-- {
			out = append(out, Clone(records[i]))
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, Page{Items: out})
}
func (s *Server) platformHealth(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	admin := false
	for _, m := range p.Memberships {
		if m.Role == "admin" && m.State == "active" && len(m.Sites) == 0 {
			admin = true
		}
	}
	if !admin {
		problem(w, 403, "forbidden", "Platform access requires administration permission.")
		return
	}
	database := "ready"
	ctx, cancel := boundedHealthContext(r.Context())
	defer cancel()
	if s.Store.Pool != nil && s.Store.Pool.Ping(ctx) != nil {
		database = "unavailable"
	}
	paging := "unconfigured"
	if pager, err := PagingFromEnv(); err == nil && pager != nil {
		paging = "configured_delivery_unverified"
	}
	health, err := s.Store.WorkerHealth(ctx)
	measurement := "available"
	if err != nil {
		health = Object{}
		measurement = "unavailable"
	}
	if paging == "unconfigured" && Num(health, "paging_workers") > 0 {
		paging = "active_worker_delivery_unverified"
	}
	respond(w, 200, Object{"version": "0.1.0", "database": database, "auth_mode": s.Config.AuthMode, "worker_enabled": Num(health, "event_workers") > 0, "workers": health, "workers_measurement": measurement, "as_of": Stamp(time.Now()), "development": s.Config.Dev, "training_data": s.Config.Seed, "paging": paging, "backup": "restore_not_verified", "ha": "not_verified"})
}
