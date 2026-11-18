import { SentinelFIMIncidentSource } from "./SentinelFIMIncident";
import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
  type CSSProperties,
} from "react";
import {
  APIError,
  request,
  value,
  dateLabel,
  age,
  type User,
  type AuthConfig,
  type Entity,
  type Snapshot,
  type Collection,
} from "./api";
import { Icon } from "./icons";
import { OperatorQueueTools, operatorFilterParameters } from "./OperatorQueueTools";
import { IncidentTemplateLibrary, IncidentTemplatePicker } from "./IncidentTemplates";
import type { GroupReview } from "./ProblemManagementPanel";
import { OncallReplacementPanel, replacementDraftValues } from "./OncallReplacementPanel";
import { PRODUCT_NAME, PRODUCT_DESCRIPTOR, PRODUCT_TAGLINE } from "./brand";
import type { DashboardView } from "./DashboardWorkspace";
import { CommandPalette } from "./CommandPalette";
import { AccountPreferences, InvestigationSplitter, OncallStatus, OperatorClock, ShortcutHelp } from "./OperatorPreferences";

import { navigation, navigationModes, modeFor, visibleDestinations, canReadWorkspace, type View } from "./navigation";
import { useConsoleLocation, recordCollection, consoleAuthorityKey, consolePageScope, type SortKey } from "./consoleLocation";
import { SavedQueueViews } from "./SavedQueueViews";
import { SharedQueueViews } from "./SharedQueueViews";
import { BulkAlertTriage, selectTriagePage, toggleTriageSelection } from "./BulkAlertTriage";
import { TriageJournal } from "./triageJournal";
import { OperationalRefresh } from "./operationalRefresh";

// Keep the initial operator shell small; load substantial workspaces only when
// selected. The shared shell and navigation remain mounted while a view loads.
const CommandCenter = lazy(() => import("./CommandCenter").then(({ CommandCenter }) => ({ default: CommandCenter })));
const DashboardWorkspace = lazy(() => import("./DashboardWorkspace").then(({ DashboardWorkspace }) => ({ default: DashboardWorkspace })));
const CustomDashboards = lazy(() => import("./CustomDashboards").then(({ CustomDashboards }) => ({ default: CustomDashboards })));
const OperationsWallboard = lazy(() => import("./OperationsWallboard").then(({ OperationsWallboard }) => ({ default: OperationsWallboard })));
const MetricExplorer = lazy(() => import("./MetricExplorer").then(({ MetricExplorer }) => ({ default: MetricExplorer })));
const LogIntelligence = lazy(() => import("./LogIntelligence").then(({ LogIntelligence }) => ({ default: LogIntelligence })));
const TopologyPanel = lazy(() => import("./TopologyPanel").then(({ TopologyPanel }) => ({ default: TopologyPanel })));
const RetentionPanel = lazy(() => import("./RetentionPanel").then(({ RetentionPanel }) => ({ default: RetentionPanel })));
const LifecyclePanel = lazy(() => import("./OperationalPanels").then(({ LifecyclePanel }) => ({ default: LifecyclePanel })));
const ReportsPanel = lazy(() => import("./OperationalPanels").then(({ ReportsPanel }) => ({ default: ReportsPanel })));
const AssetCoveragePanel = lazy(() => import("./AssetCoveragePanel").then(({ AssetCoveragePanel }) => ({ default: AssetCoveragePanel })));
const CollectorPanel = lazy(() => import("./CollectorPanel").then(({ CollectorPanel }) => ({ default: CollectorPanel })));
const DiscoveryPanel = lazy(() => import("./DiscoveryPanel").then(({ DiscoveryPanel }) => ({ default: DiscoveryPanel })));
const SnmpPanel = lazy(() => import("./SnmpPanel").then(({ SnmpPanel }) => ({ default: SnmpPanel })));
const SentinelPanel = lazy(() => import("./SentinelPanel").then(({ SentinelPanel }) => ({ default: SentinelPanel })));
const IncidentClosureSummary = lazy(() => import("./IncidentClosureSummary").then(({ IncidentClosureSummary }) => ({ default: IncidentClosureSummary })));
const InfrastructureMetrics = lazy(() => import("./InfrastructureMetrics").then(({ InfrastructureMetrics }) => ({ default: InfrastructureMetrics })));
const RetiredConditionValidation = lazy(() => import("./MetricConditions").then(({ RetiredConditionValidation }) => ({ default: RetiredConditionValidation })));
const ServiceCataloguePanel = lazy(() => import("./ServiceContextPanel").then(({ ServiceCataloguePanel }) => ({ default: ServiceCataloguePanel })));
const ServiceRelationshipPanel = lazy(() => import("./ServiceContextPanel").then(({ ServiceRelationshipPanel }) => ({ default: ServiceRelationshipPanel })));
const IncidentPriorityPanel = lazy(() => import("./ServiceContextPanel").then(({ IncidentPriorityPanel }) => ({ default: IncidentPriorityPanel })));
const InventoryReviewPanel = lazy(() => import("./InventoryPanels").then(({ InventoryReviewPanel }) => ({ default: InventoryReviewPanel })));
const IncidentLinksPanel = lazy(() => import("./ProblemManagementPanel").then(({ IncidentLinksPanel }) => ({ default: IncidentLinksPanel })));
const ProblemManagementPanel = lazy(() => import("./ProblemManagementPanel").then(({ ProblemManagementPanel }) => ({ default: ProblemManagementPanel })));
const MajorIncidentPanel = lazy(() => import("./MajorIncidentPanel").then(({ MajorIncidentPanel }) => ({ default: MajorIncidentPanel })));
const InventoryBatchPanel = lazy(() => import("./InventoryBatchPanel").then(({ InventoryBatchPanel }) => ({ default: InventoryBatchPanel })));
const MonitoringTemplateLibrary = lazy(() => import("./MonitoringTemplateLibrary").then(({ MonitoringTemplateLibrary }) => ({ default: MonitoringTemplateLibrary })));
const DutyCalendarSummary = lazy(() => import("./OncallCalendarPanel").then(({ DutyCalendarSummary }) => ({ default: DutyCalendarSummary })));
const OncallCalendarPanel = lazy(() => import("./OncallCalendarPanel").then(({ OncallCalendarPanel }) => ({ default: OncallCalendarPanel })));
const WeeklyDutyEditor = lazy(() => import("./OncallCalendarPanel").then(({ WeeklyDutyEditor }) => ({ default: WeeklyDutyEditor })));
const PagingReconciliationPanel = lazy(() => import("./PagingReconciliationPanel").then(({ PagingReconciliationPanel }) => ({ default: PagingReconciliationPanel })));
const ResponseCockpit = lazy(() => import("./ResponseCockpit").then(({ ResponseCockpit }) => ({ default: ResponseCockpit })));
const IncidentOutcomePanel = lazy(() => import("./IncidentOutcomePanel").then(({ IncidentOutcomePanel }) => ({ default: IncidentOutcomePanel })));

type Dialog = { kind: Collection; values?: Record<string, string> } | null;
function browserSetting(key: string): string | null {
  try { return localStorage.getItem(key); } catch { return null; }
}
const descriptions: Record<string, string> = {
  dashboards: "Choose a focused operational view and follow the evidence to its underlying records.",
  custom_dashboards: "Save a focused operational workspace using scoped, source-approved widgets.",
  service_dashboard: "Recorded service state, ownership and faults requiring impact assessment.",
  collection_dashboard: "Source heartbeat gaps and registered infrastructure, with explicit collection limits.",
  response_dashboard: "Response ownership, original paging deadlines and active major incident command.",
  infrastructure: "Verified Linux Telegraf CPU and memory readings across your permitted collector page.",
  logs: "Search operational logs, test deterministic detections, and preserve supporting investigation evidence.",
  metrics: "Explore scoped metric readings over time, with explicit units, resolution and missing evidence.",
  retention: "Legal holds, independently reviewed retention policies and recorded cleanup of expired inventory bodies.",
  problems: "Owned investigations, reviewed cause confidence, workarounds and corrective commitments.",
  monitoring_templates: "Qualified check definitions, immutable revisions and explicit per-device bindings.",
  reports:
    "Recorded restoration times and current observations, with explicit missing evidence.",
  lifecycle:
    "Controlled activation, operational suspension, and retained workspace evidence.",
  policies:
    "Preview, approve, and activate a versioned severity classification for an exact source and condition.",
  oncall_schedules:
    "Approved primary and secondary duty coverage, with explicit effective intervals.",
  notification_routes:
    "Local paging destinations, acknowledgement deadlines, and fallback ownership.",
  quarantine:
    "Review unmapped events, correct source identity, and request an audited replay.",
  overview: "Current faults, service context, and response ownership.",
  alerts: "Validate the signal. Establish ownership. Coordinate the response.",
  incidents:
    "One shared record for impact, decisions, and service restoration.",
  assets: "Device identity, ownership, monitoring scope, and observed health.",
  inventory_candidates:
    "Review discovered devices, ownership, source lifecycle, and configuration drift.",
  services: "Business context and accountable ownership across your network.",
  maintenance: "Approved scope, controlled suppression, and absolute expiry.",
  handovers: "Carry incident context and commitments into the next shift.",
  runbooks: "Versioned guidance for a consistent operational response.",
  connectors: "Locally owned signal sources and their collection boundaries.",
  topology: "Reported neighbor relationships with retained source evidence and current authority.",
  notifications: "Durable notification intent and human acknowledgement.",
  audit: "A recorded history of operational changes and decisions.",
  platform: "Local dependencies and the readiness of this installation.",
};
const createLabels: Partial<Record<View, string>> = {
  assets: "Add asset",
  services: "Add service",
  incidents: "Create incident",
  problems: "Open problem investigation",
  maintenance: "Plan maintenance",
  handovers: "Prepare handover",
  runbooks: "Add runbook",
  connectors: "Add integration",
  oncall_schedules: "Plan on-call shift",
  notification_routes: "Request paging route",
  policies: "Draft classification policy",
};
function Badge({ text, tone = "" }: { text: string; tone?: string }) {
  return (
    <span className={`badge ${tone}`}>
      <span className="badge-dot" />
      {text}
    </span>
  );
}
function entityTone(e: Entity) {
  return e.state === "recovered" ||
    e.state === "healthy" ||
    e.state === "accepted"
    ? "healthy"
    : e.severity === "critical" || e.priority === "P1" || e.state === "down"
      ? "critical"
      : e.severity === "major" || e.severity === "high" || e.priority === "P2"
        ? "high"
      : e.state === "suppressed" || e.state === "maintenance"
        ? "suppressed"
      : e.severity === "info"
        ? "info"
      : e.state === "unknown" || e.freshness === "stale"
        ? "neutral"
        : "warning";
}
function stateLabel(e: Entity) {
  if (e.acknowledged && e.state === "firing") return "Acknowledged";
  return (e.duty_status || e.state || e.ack_state || "Unknown").replaceAll("_", " ");
}
export function App() {
  const [config, setConfig] = useState<AuthConfig | null>(null);
  const [user, setUser] = useState<User | null>(null);
  const [booting, setBooting] = useState(true);
  const [startupError, setStartupError] = useState("");
  useEffect(() => {
    Promise.all([
      request<AuthConfig>("/api/v1/auth/config").then(setConfig),
      request<User>("/api/v1/me")
        .then(setUser)
        .catch((error) => {
          if (!(error instanceof APIError) || error.status !== 401) throw error;
        }),
    ])
      .catch((error) => setStartupError(error.message))
      .finally(() => setBooting(false));
  }, []);
  if (booting)
    return (
      <div className="boot-screen">
        <Brand />
        <div className="loading-line" />
        <p>Connecting to your local installation…</p>
      </div>
    );
  if (startupError || !config)
    return (
      <div className="boot-screen">
        <Brand />
        <h2>Local service unavailable</h2>
        <p>{startupError || "The application API did not respond."}</p>
        <button className="button primary" onClick={() => location.reload()}>
          <Icon name="refresh" />
          Retry connection
        </button>
      </div>
    );
  return user ? (
    <Workspace config={config} user={user} onSignOut={() => setUser(null)} />
  ) : (
    <Login config={config} onLogin={setUser} />
  );
}
function Brand() {
  return (
    <div className="brand">
      <div className="brand-mark" aria-hidden="true">
        <svg viewBox="0 0 40 40" fill="none" focusable="false"><path d="M5 29L13 11L21 29M21 29L29 11L37 29M8 23H18M24 23H34" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" /></svg>
      </div>
      <span className="brand-copy">
        <strong>AETHER <span className="brand-atlas">ATLAS</span></strong>
        <small>{PRODUCT_DESCRIPTOR}</small>
      </span>
    </div>
  );
}
function Login({
  config,
  onLogin,
}: {
  config: AuthConfig;
  onLogin: (user: User) => void;
}) {
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setPending(true);
    const fields = new FormData(event.currentTarget);
    try {
      onLogin(
        await request<User>("/auth/login", {
          method: "POST",
          body: {
            username: fields.get("username"),
            password: fields.get("password"),
          },
        }),
      );
    } catch (error) {
      setError((error as Error).message);
    } finally {
      setPending(false);
    }
  }
  return (
    <main className="login-page">
      <section className="login-form">
        <Brand />
        <div className="login-copy">
          <span className="eyebrow">{PRODUCT_DESCRIPTOR}</span>
          <h1>
            <span>See Everything.</span>
            <span>Understand Everything.</span>
            <span>Control Everything.</span>
          </h1>
          <p>Sign in to {PRODUCT_NAME}, your on-premises infrastructure intelligence platform.</p>
        </div>
        {config.mode === "oidc" ? (
          <a className="button primary login-button" href={config.login_url}>
            <Icon name="lock" />
            Sign in with local identity
            <Icon name="arrow" />
          </a>
        ) : (
          <form onSubmit={submit}>
            <label>
              Local account
              <input
                name="username"
                autoComplete="username"
                required
                placeholder="operator@local"
              />
            </label>
            <label>
              Password
              <input
                name="password"
                type="password"
                autoComplete="current-password"
                required
                placeholder="Enter your password"
              />
            </label>
            {error && (
              <div className="form-error" role="alert">
                {error}
              </div>
            )}
            <button className="button primary login-button" disabled={pending}>
              {pending ? "Signing in…" : "Enter command center"}
              <Icon name="arrow" />
            </button>
            <p className="form-note">
              Development credentials are stored in the installation’s local
              credentials file.
            </p>
          </form>
        )}
        <footer>
          <Icon name="shield" />
          <span>Local identity · Local data · Local control</span>
          <span className="version">v{config.version}</span>
        </footer>
      </section>
      <section
        className="login-visual"
        aria-label="Network operations illustration"
      >
        <div className="visual-grid" />
        <span className="eyebrow visual-caption">
          SIGNAL → CONTEXT → RESPONSE
        </span>
        <div className="network-illustration">
          <div className="visual-node top">
            <Icon name="network" />
            <span>Infrastructure</span>
          </div>
          <div className="visual-spine" />
          <div className="visual-node central">
            <Brand />
            <span>Operational intelligence</span>
          </div>
          <div className="visual-branches">
            <div className="visual-node">
              <Icon name="pulse" />
              <span>Detect</span>
            </div>
            <div className="visual-node">
              <Icon name="incident" />
              <span>Coordinate</span>
            </div>
            <div className="visual-node">
              <Icon name="shield" />
              <span>Verify</span>
            </div>
          </div>
        </div>
        <p className="visual-foot">
          An on-premises operating platform
          <br />
          built around the people who run your network.
        </p>
      </section>
    </main>
  );
}

function Workspace({
  config,
  user,
  onSignOut,
}: {
  config: AuthConfig;
  user: User;
  onSignOut: () => void;
}) {
  const [principal, setPrincipal] = useState(user);
  const consoleLocation = useConsoleLocation(principal.workspaces);
  const { workspace, view, search, filter, sort: sortKey, cursor: pageCursor, trail: pageHistory, record: selectedID, panelWidth } = consoleLocation.state;
  const { setWorkspace, setView, setSearch, setFilter, setSort: setSortKey } = consoleLocation;
  const active = principal.workspaces.find((w) => w.id === workspace);
  const authorityKey = consoleAuthorityKey(principal.id, workspace, active);
  const authorityRef = useRef(authorityKey); authorityRef.current = authorityKey;
  const [snapshotState, setSnapshotState] = useState<{ key: string; data: Snapshot } | null>(null);
  const data = snapshotState?.key === authorityKey ? snapshotState.data : null;
  const setData = (value: Snapshot | null) => setSnapshotState(value ? { key: authorityKey, data: value } : null);
  const [error, setError] = useState("");
  const [toast, setToast] = useState("");
  const [connection, setConnection] = useState<
    "connecting" | "live" | "disconnected" | "paused"
  >("connecting");
  const [refreshing, setRefreshing] = useState(false);
  const [viewRefresh, setViewRefresh] = useState(0);
  const [selection, setSelection] = useState<{ key: string; entity: Entity } | null>(null);
  const selectionRef = useRef(selection); selectionRef.current = selection;
  const locationRef = useRef(consoleLocation.state); locationRef.current = consoleLocation.state;
  const [selectionError, setSelectionError] = useState<{ key: string; message: string } | null>(null);
  const [dialog, setDialog] = useState<Dialog>(null);
  const [palette, setPalette] = useState(false);
  const [wallboardOpen, setWallboardOpen] = useState(false);
  const [page, setPage] = useState<{
    items: Entity[];
    next_cursor?: string;
    scope: string;
  } | null>(null);
  const [pageLoading, setPageLoading] = useState(false);
  const [quarantined, setQuarantined] = useState<Entity[]>([]);
  const [audit, setAudit] = useState<Entity[]>([]);
  const [platform, setPlatform] = useState<Record<string, unknown> | null>(
    null,
  );
  const [rotatedCredential, setRotatedCredential] = useState("");
  const [busy, setBusy] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() => browserSetting("aether-atlas:sidebar") === "rail");
  const [expandedModes, setExpandedModes] = useState<Record<string, boolean>>({ [modeFor(view)?.id || "command"]: true });
  const [shortcutHelp, setShortcutHelp] = useState(false);
  const [clockZone, setClockZone] = useState<"UTC" | "local">("UTC");
  const queueRowsRef = useRef<Entity[]>([]);
  useEffect(() => { setExpandedModes(current => ({ ...current, [modeFor(view)?.id || "command"]: true })); }, [view]);
  useEffect(() => { try { localStorage.setItem("aether-atlas:sidebar", sidebarCollapsed ? "rail" : "expanded"); } catch { /* Session preference remains usable. */ } }, [sidebarCollapsed]);
  const navigationPanel = useRef<HTMLElement>(null);
  const searchInput = useRef<HTMLInputElement>(null);
  const investigationOrigin = useRef<{ element: HTMLElement | null; authority: string; view: View; record: string; control: string | null } | null>(null);
  const investigationClosing = useRef(false);
  const [triageSelection, setTriageSelection] = useState<Map<string, Entity>>(new Map());
  const selectedRows = new Set(triageSelection.keys());
  const [bulkLocked, setBulkLocked] = useState(false);
  const triageJournals = useRef(new Map<string, TriageJournal>());
  const [, updateJournal] = useState(0);
  let triageJournal = triageJournals.current.get(authorityKey);
  if (!triageJournal) {
    triageJournal = new TriageJournal({ actor: principal.id, workspace, authority: authorityKey }, () => sessionStorage);
    triageJournals.current.set(authorityKey, triageJournal);
  }
  const currentJournal = triageJournal;
  const [theme, setTheme] = useState<"dark" | "light">(() => { const saved = browserSetting("aether-atlas:theme"); return saved === "light" || saved === "dark" ? saved : matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark"; });
  const [density, setDensity] = useState<"comfortable" | "compact">(() => (browserSetting("aether-atlas:density") === "compact" ? "compact" : "comfortable"));
  const currentWorkspace = useRef(workspace);
  currentWorkspace.current = workspace;
  const requestGeneration = useRef(0);
  const operational =
    active?.state === "active" && data?.workspace_state === "active";
  const canWrite =
    operational && !!active && !["viewer", "auditor"].includes(active.role);
  const canEngineer =
    operational &&
    !!active &&
    ["engineer", "lead", "admin"].includes(active.role);
  const canConfigure =
    operational && !!active && ["admin", "lead"].includes(active.role);
  const canCreate =
    view !== "topology" &&
    view !== "metrics" &&
    view !== "monitoring_templates" &&
    canWrite &&
    (!["assets", "services", "runbooks", "policies", "problems"].includes(view) ||
      canEngineer) &&
    (!["connectors", "oncall_schedules", "notification_routes"].includes(
      view,
    ) ||
      canConfigure);
  const base = `/api/v1/workspaces/${workspace}`;
  useEffect(() => { setWallboardOpen(false); }, [authorityKey]);
  useEffect(() => {
    if (!sidebarOpen) return;
    const origin = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    navigationPanel.current?.querySelector<HTMLButtonElement>("button")?.focus();
    return () => { if (origin?.isConnected) origin.focus(); };
  }, [sidebarOpen]);
  useEffect(() => {
    try {
      localStorage.setItem("aether-atlas:theme", theme);
      localStorage.removeItem("aether-atlas:direction");
      localStorage.setItem("aether-atlas:density", density);
    } catch { /* Presentation choices remain usable for this session. */ }
  }, [theme, density]);
  useEffect(() => {
    document.documentElement.classList.toggle("theme-light", theme === "light");
    document.documentElement.classList.toggle("theme-dark", theme === "dark");
    const shell = document.querySelector(".app-shell");
    if (shell) document.querySelector('meta[name="theme-color"]')?.setAttribute("content", getComputedStyle(shell).getPropertyValue("--bg").trim());
  }, [theme]);
  useEffect(() => {
    setTriageSelection(new Map());
  }, [workspace, view, search, filter, sortKey, pageCursor, authorityKey]);
  useEffect(() => { setBulkLocked(view === "alerts" && (!!currentJournal.attempt || !!currentJournal.error)); }, [authorityKey, view]);
  const selectionKey = `${authorityKey}:${view}:${selectedID}`;
  const selected = selection?.key === selectionKey ? selection.entity : null;
  const selectedProblem = selectionError?.key === selectionKey ? selectionError.message : "";
  function rememberInvestigationOrigin(record: string, destination = view) {
    const element = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    // Pivots inside an investigation retain the original queue control.
    if (element?.closest(".investigation-panel") && investigationOrigin.current?.authority === authorityKey) {
      const origin = investigationOrigin.current;
      if (origin.view !== destination) investigationOrigin.current = { ...origin, view: destination, record };
      return;
    }
    investigationOrigin.current = {
      element: element && element !== document.body ? element : null,
      authority: authorityKey, view: destination, record,
      control: element?.getAttribute("data-record-control") || null,
    };
  }
  function openRecord(destination: View, record: string) {
    rememberInvestigationOrigin(record, destination);
    consoleLocation.open(destination, record);
  }
  useEffect(() => {
    if (selectedID || !investigationClosing.current) return;
    investigationClosing.current = false;
    const origin = investigationOrigin.current;
    investigationOrigin.current = null;
    if (origin && (origin.authority !== authorityKey || origin.view !== view)) return;
    const available = (element: HTMLElement | null): element is HTMLElement => !!element?.isConnected && !!element.getClientRects().length && !element.closest("[inert], [hidden], [aria-hidden='true']") && !element.matches(":disabled") && getComputedStyle(element).visibility !== "hidden";
    // Refreshed queues may replace the original DOM node. Prefer the same
    // record/control before falling back to this scope's table or search.
    const replacement = origin ? document.querySelector<HTMLElement>(`.queue-panel [data-record-id="${CSS.escape(origin.record)}"]${origin.control ? `[data-record-control="${CSS.escape(origin.control)}"]` : ""}`) : null;
    const targets = [origin?.element || null, replacement, document.querySelector<HTMLElement>(".queue-panel .table-scroll"), searchInput.current, document.getElementById("workspace-content")];
    targets.find(available)?.focus();
  }, [selectedID, authorityKey, view]);
  function setSelected(value: Entity | null | ((current: Entity | null) => Entity | null)) {
    const currentLocation = locationRef.current;
    if (currentLocation.workspace !== workspace || currentLocation.view !== view || authorityRef.current !== authorityKey) return;
    const currentKey = `${authorityKey}:${view}:${currentLocation.record}`;
    const current = selectionRef.current?.key === currentKey ? selectionRef.current.entity : null;
    const entity = typeof value === "function" ? value(current) : value;
    if (entity && current?.id === entity.id && current.version > entity.version) return;
    const id = entity?.id || "";
    if (id !== currentLocation.record) {
      if (id) rememberInvestigationOrigin(id);
      else if (currentLocation.record) investigationClosing.current = true;
      consoleLocation.select(id);
    }
    setSelection(entity ? { key: `${authorityKey}:${view}:${id}`, entity } : null);
  }
  useEffect(() => {
    const kind = recordCollection(view);
    if (!selectedID || !kind || !workspace) return;
    const abort = new AbortController();
    setSelectionError(null);
    request<Entity>(`${base}/${kind}/${selectedID}`, { signal: abort.signal }).then((entity) => {
      if (!abort.signal.aborted) setSelection((current) => current?.key === selectionKey && current.entity.version > entity.version ? current : { key: selectionKey, entity });
    }).catch((cause: Error) => {
      if (!abort.signal.aborted) { setSelection(null); setSelectionError({ key: selectionKey, message: cause.message }); setError(`Selected record unavailable: ${cause.message}`); }
    });
    return () => abort.abort();
  }, [selectedID, workspace, view, base, authorityKey, data?.cursor]);
  const load = useCallback(async (signal?: AbortSignal) => {
    if (!workspace) return;
    const generation = ++requestGeneration.current;
    setRefreshing(true);
    try {
      const [snapshot] = await Promise.all([
        request<Snapshot>(`${base}/snapshot`, { signal }),
        request<User>("/api/v1/me", { signal }).then((refreshed) => {
          if (
            workspace === currentWorkspace.current &&
            generation === requestGeneration.current
          )
            setPrincipal(refreshed);
        }),
      ]);
      if (
        workspace !== currentWorkspace.current ||
        generation !== requestGeneration.current
      )
        return;
      setData(snapshot);
      setError("");
      return snapshot;
    } catch (error) {
      if (
        workspace !== currentWorkspace.current ||
        generation !== requestGeneration.current
      )
        return;
      if (error instanceof APIError && error.status === 401) onSignOut();
      else {
        if (error instanceof APIError && [403, 404].includes(error.status))
          setData(null);
        setError((error as Error).message);
      }
    } finally {
      if (
        workspace === currentWorkspace.current &&
        generation === requestGeneration.current
      )
        setRefreshing(false);
    }
  }, [workspace, base, onSignOut, authorityKey]);
  const collection = (view === "overview" ? "alerts" : view) as Collection;
  const pageScope = consolePageScope(authorityKey, collection, pageCursor, search, filter, sortKey);
  const pageScopeRef = useRef(pageScope); pageScopeRef.current = pageScope;
  const hasCollection = ![
    "topology",
    "dashboards",
    "custom_dashboards",
    "service_dashboard",
    "collection_dashboard",
    "response_dashboard",
    "infrastructure",
    "logs",
    "metrics",
    "audit",
    "platform",
    "quarantine",
    "reports",
    "lifecycle",
    "retention",
    "monitoring_templates",
  ].includes(view);
  useEffect(() => {
    if (workspace && (!active || !canReadWorkspace(active))) {
      setWorkspace(principal.workspaces.find(canReadWorkspace)?.id || "");
      setSelected(null);
      setDialog(null);
      setData(null);
    }
  }, [principal, workspace, active]);
  useEffect(() => { setPage(null); }, [workspace, view, search, filter, sortKey, pageCursor, authorityKey]);
  useEffect(() => {
    if (!hasCollection || !workspace) return;
    const abort = new AbortController();
    let closed = false;
    const timeout = setTimeout(
      async () => {
        setPageLoading(true);
        const params = new URLSearchParams({
          limit: "200",
          cursor: pageCursor,
          q: search.slice(0, 256),
          sort: sortKey,
        });
        for (const [key,value] of Object.entries(operatorFilterParameters(filter))) params.set(key,value);
        if (view === "problems") {
          if (filter === "known-error") params.set("known_error", "true");
          else if (filter !== "all") params.set("status", filter);
        }
        if (filter === "critical") params.set("severity", "critical");
        if (filter === "recovered") params.set("status", "recovered");
        if (filter === "unacknowledged") {
          params.set("status", "firing");
          params.set("acknowledged", "false");
        }
        try {
          const result = await request<{
            items: Entity[];
            next_cursor?: string;
          }>(`${base}/${collection}?${params}`, { signal: abort.signal });
          if (!closed && pageScopeRef.current === pageScope)
            setPage({ ...result, scope: pageScope });
        } catch (error) {
          if (!closed && error instanceof APIError && error.status === 400 && pageCursor && pageScopeRef.current === pageScope) {
            consoleLocation.firstPage();
            setError("The queue query or access changed. Pagination returned to the first page; review the current records.");
          } else if (!closed && (error as Error).name !== "AbortError")
            setError((error as Error).message);
        } finally {
          if (!closed) setPageLoading(false);
        }
      },
      search ? 250 : 0,
    );
    return () => {
      closed = true;
      clearTimeout(timeout);
      abort.abort();
    };
  }, [
    base,
    collection,
    view,
    hasCollection,
    workspace,
    pageCursor,
    search,
    filter,
    sortKey,
    data?.cursor,
    authorityKey,
  ]);
  useEffect(() => {
    if (page?.scope === pageScope && selected) {
      const updated = page.items.find((row) => row.id === selected.id);
      if (updated) setSelected(updated);
    }
  }, [page]);
  const loadRef = useRef(load);
  loadRef.current = load;
  const refreshStreamRef = useRef<() => Promise<unknown>>(load);
  useEffect(() => {
    let closed = false;
    let source: EventSource | undefined;
    let connectionGeneration = 0;
    let paused = false;
    let refreshAbort: AbortController | null = null;
    const refresh = new OperationalRefresh(async () => {
      if (closed || authorityRef.current !== authorityKey) return undefined;
      const abort = new AbortController();
      refreshAbort = abort;
      try { return await loadRef.current(abort.signal); }
      finally { if (refreshAbort === abort) refreshAbort = null; }
    }, cause => {
      if (!closed && authorityRef.current === authorityKey) setError((cause as Error).message);
    });
    setData(null);
    setQuarantined([]);
    setAudit([]);
    setPlatform(null);
    setDialog(null);
    setRotatedCredential("");
    setSelection(null);
    setError("");
    setConnection("connecting");
    async function connect() {
      const generation = ++connectionGeneration;
      refresh.cancel();
      ++requestGeneration.current;
      refreshAbort?.abort();
      source?.close();
      if (!navigator.onLine) {
        setConnection(paused ? "paused" : "disconnected");
        return;
      }
      setConnection("connecting");
      const snapshot = await refresh.refresh();
      const current = () => !closed && generation === connectionGeneration && authorityRef.current === authorityKey;
      if (!current()) return;
      if (!snapshot) {
        setConnection("disconnected");
        return;
      }
      paused = snapshot.workspace_state !== "active";
      if (snapshot.workspace_state !== "active") {
        setConnection("paused");
        return;
      }
      source = new EventSource(
        `${base}/stream?cursor=${encodeURIComponent(snapshot.cursor)}`,
      );
      source.addEventListener("ready", () => {
        if (current()) setConnection("live");
      });
      source.addEventListener("change", () => {
        if (!current()) return;
        setConnection("live");
        refresh.notify();
      });
      source.addEventListener("resync", () => {
        if (!current()) return;
        source?.close();
        if (!closed) {
          setConnection("connecting");
          void connect();
        }
      });
      source.onerror = () => {
        if (current()) {
          setConnection("disconnected");
          refresh.notify();
        }
      };
    }
    const manualRefresh = () => {
      if (closed || authorityRef.current !== authorityKey) return Promise.resolve(undefined);
      // Native CONNECTING streams already retry with Last-Event-ID. Explicit
      // refresh reopens an absent/permanently CLOSED stream from a fresh snapshot.
      return !source || source.readyState === 2 ? connect() : refresh.refresh();
    };
    refreshStreamRef.current = manualRefresh;
    const offline = () => {
      ++connectionGeneration;
      ++requestGeneration.current;
      refreshAbort?.abort();
      source?.close();
      refresh.cancel();
      setRefreshing(false);
      setConnection(paused ? "paused" : "disconnected");
    };
    const online = () => { if (!closed) void connect(); };
    window.addEventListener("offline", offline);
    window.addEventListener("online", online);
    void connect();
    return () => {
      closed = true;
      ++connectionGeneration;
      ++requestGeneration.current;
      refreshAbort?.abort();
      source?.close();
      window.removeEventListener("offline", offline);
      window.removeEventListener("online", online);
      refresh.cancel();
      if (refreshStreamRef.current === manualRefresh) refreshStreamRef.current = async () => undefined;
    };
  }, [workspace, base, authorityKey]);
  useEffect(() => {
    let closed = false;
    setSidebarOpen(false);
    setQuarantined([]);
    setAudit([]);
    setPlatform(null);
    if (view === "audit")
      request<{ items: Entity[] }>(`${base}/audit`)
        .then((result) => {
          if (!closed) setAudit(result.items);
        })
        .catch((error) => {
          if (!closed) setError(error.message);
        });
    if (view === "quarantine")
      request<{ items: Entity[] }>(`${base}/quarantine`)
        .then((result) => {
          if (!closed) setQuarantined(result.items);
        })
        .catch((error) => {
          if (!closed) setError(error.message);
        });
    if (view === "platform")
      request<Record<string, unknown>>("/api/v1/platform/health")
        .then((result) => {
          if (!closed) setPlatform(result);
        })
        .catch((error) => {
          if (!closed) setError(error.message);
        });
    return () => {
      closed = true;
    };
  }, [view, workspace, base, viewRefresh]);
  useEffect(() => {
    if (!toast) return;
    const timeout = setTimeout(() => setToast(""), 5000);
    return () => clearTimeout(timeout);
  }, [toast]);
  useEffect(() => {
    const handler = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      const editing = target?.closest("input, textarea, select, [contenteditable]:not([contenteditable='false'])");
      const popup = target?.closest("dialog[open], [popover]:popover-open");
      if (!editing && !popup && !event.altKey && !event.ctrlKey && !event.metaKey) {
        if (event.key === "?") { event.preventDefault(); setShortcutHelp(true); return; }
        if (["j", "k", "x", "a"].includes(event.key) && !pageLoading && !busy && !bulkLocked && !dialog && !wallboardOpen && !sidebarOpen && !shortcutHelp) {
          const buttons = [...document.querySelectorAll<HTMLButtonElement>(".queue-panel .record-link[data-record-id]")];
          const row = target?.closest("tr"), focused = row?.querySelector<HTMLButtonElement>(".record-link[data-record-id]");
          if (event.key === "j" || event.key === "k") { if (!buttons.length) return; event.preventDefault(); const index = focused ? buttons.indexOf(focused) : -1; buttons[index < 0 ? (event.key === "j" ? 0 : buttons.length - 1) : Math.max(0, Math.min(buttons.length - 1, index + (event.key === "j" ? 1 : -1)))]?.focus(); return; }
          if (!focused) return;
          if (event.key === "x" && view === "alerts" && canWrite) { event.preventDefault(); row?.querySelector<HTMLInputElement>("input[type=checkbox]:not(:disabled)")?.click(); return; }
          const entity = queueRowsRef.current.find(item => item.id === focused.dataset.recordId);
          if (event.key === "a" && ["alerts", "overview"].includes(view) && canWrite && entity?.state === "firing" && !entity.acknowledged) { event.preventDefault(); void action(entity, "acknowledge"); return; }
        }
      }
      if ((event.ctrlKey || event.metaKey) && event.key === "k") {
        event.preventDefault();
        setPalette((value) => !value);
      }
      if (!editing && event.key === "/") {
        if (!searchInput.current || target?.closest("dialog[open]")) return;
        event.preventDefault();
        setPalette(false);
        searchInput.current?.focus();
      }
      if (event.key === "Escape") {
        // Native dialogs own cancellation and restore their opening control.
        if (event.defaultPrevented || target?.closest("dialog[open]")) return;
        if (shortcutHelp) { setShortcutHelp(false); return; }
        if (palette) { setPalette(false); return; }
        if (dialog) { setDialog(null); return; }
        if (wallboardOpen) { setWallboardOpen(false); return; }
        if (sidebarOpen) { setSidebarOpen(false); return; }
        setSelected(null);
      }
    };
    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, [workspace, view, authorityKey, palette, dialog, wallboardOpen, sidebarOpen, shortcutHelp, pageLoading, busy, bulkLocked, canWrite]);
  useEffect(() => {
    if (data && selected) {
      const table = view === "overview" ? "alerts" : view;
      if (table in data) {
        const updated = (data[table as Collection] || []).find(
          (row) => row.id === selected.id,
        );
        if (updated) setSelected(updated);
      }
    }
  }, [data]);
  async function perform(path: string, body: unknown, version?: number) {
    const actionAuthority = authorityKey;
    setBusy(true);
    setError("");
    try {
      const result = await request<Entity>(path, {
        method: "POST",
        body,
        csrf: user.csrf_token,
        version,
      });
      await loadRef.current();
      if (view === "quarantine" && workspace === currentWorkspace.current) {
        const result = await request<{ items: Entity[] }>(`${base}/quarantine`);
        setQuarantined(result.items);
      }
      if (authorityRef.current === actionAuthority) {
        const operation = path.split("/").at(-1)?.replaceAll("-", " ").replaceAll("_", " ") || "Change";
        setToast(`${operation.charAt(0).toUpperCase()}${operation.slice(1)} recorded${result.name || result.number ? ` for ${result.name || result.number}` : ""}.`);
      }
      return result;
    } catch (error) {
      setError((error as Error).message);
      throw error;
    } finally {
      setBusy(false);
    }
  }
  async function action(entity: Entity, operation: string, body: unknown = {}) {
    const kind = view === "overview" ? "alerts" : view;
    try {
      const result = await perform(
        `${base}/${kind}/${entity.id}/${operation}`,
        body,
        entity.version,
      );
      if (workspace === currentWorkspace.current)
        setSelected((current) =>
          current?.id === result.id ? result : current,
        );
      if (workspace === currentWorkspace.current && view === locationRef.current.view) {
        if (operation === "assign-owner") setToast(`${kind === "alerts" ? "Alert" : "Incident"} assigned to ${result.owner || "the selected responder"}.`);
        if (operation === "acknowledge" && kind === "alerts") setToast(`Alert acknowledged by ${user.name}. Response owner: ${result.owner || "unassigned"}.`);
        if (operation === "transition" && kind === "incidents") setToast(`${result.number || "Incident"} moved to ${result.state || "the confirmed state"}.`);
        const backoutFeedback: Record<string, string> = {
          "collector-repair-backout-propose": "Backout proposal recorded; telemetry admission remains fenced.",
          "collector-repair-backout-approve": "Independent restoration review recorded; local execution remains separate.",
          "collector-repair-backout-report": "Operator backout report recorded; admission and restart remain fenced.",
          "collector-repair-backout-claim-review": "Expired-claim review recorded; fresh signed host authority is still required.",
        };
        if (kind === "connectors" && backoutFeedback[operation]) setToast(backoutFeedback[operation]);
      }
      if (result.credential_token)
        setRotatedCredential(result.credential_token);
      return true;
    } catch {
      return false; // The error banner preserves the draft.
    }
  }
  async function signOut() {
    try {
      await request("/auth/logout", {
        method: "POST",
        body: {},
        csrf: user.csrf_token,
      });
      onSignOut();
    } catch (error) {
      setError((error as Error).message);
    }
  }
  const currentPage =
    page?.scope === pageScope ? page : null;
  const rows: Entity[] =
    (data &&
      (view === "overview"
        ? currentPage?.items || []
        : view === "audit"
          ? audit
          : view === "quarantine"
            ? quarantined
            : ["platform", "lifecycle", "retention", "reports", "metrics"].includes(view)
              ? []
              : currentPage?.items || [])) ||
    [];
  const visibleRows = hasCollection ? rows : rows.filter(
    (row) =>
      (filter === "all" ||
        (filter === "unacknowledged" &&
          row.state === "firing" &&
          !row.acknowledged) ||
        (filter === "critical" && row.severity === "critical") ||
        (filter === "recovered" && row.state === "recovered") ||
        (view === "problems" && (filter === "known-error" ? row.known_error === true : row.state === filter))) &&
      (!search ||
        [
          row.name,
          row.summary,
          row.site,
          row.owner,
          row.ip,
          row.source_id,
          value(row, "source_ip"),
          row.service,
          row.number,
        ].some((field) =>
          String(field || "")
            .toLowerCase()
            .includes(search.toLowerCase()),
        )),
  );
  const sortedRows = visibleRows;
  queueRowsRef.current = sortedRows;
  const activeAlerts =
    data?.alerts.filter((row) => row.state === "firing") || [];
  const openIncidents =
    data?.incidents.filter(
      (row) => row.state !== "closed" && row.state !== "resolved",
    ) || [];
  const heading =
    navigation.find((item) => item.id === view)?.label || "Command center";
  if (!workspace)
    return (
      <div className="boot-screen">
        <Brand />
        <h2>No accessible workspace</h2>
        <p>A local administrator must assign workspace membership.</p>
        <button className="button" onClick={signOut}>
          Sign out
        </button>
      </div>
    );
  return (
    <div className={`app-shell theme-${theme} density-${density} ${sidebarCollapsed ? "sidebar-rail" : ""}`} dir="ltr">
      <a className="skip-link" href="#workspace-content" onClick={() => document.getElementById("workspace-content")?.focus()}>Skip to content</a>
      <aside ref={navigationPanel} className={`sidebar ${sidebarOpen ? "mobile-open" : ""}`} aria-label="Primary navigation" onKeyDown={(event) => {
        if (!sidebarOpen || event.key !== "Tab") return;
        const controls = [...(navigationPanel.current?.querySelectorAll<HTMLElement>("button:not(:disabled), select:not(:disabled), a[href]") || [])].filter((control) => control.getClientRects().length > 0);
        const first = controls[0], last = controls.at(-1);
        if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
        else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
      }}>
        {sidebarOpen && <button type="button" className="button subtle sidebar-close" onClick={() => setSidebarOpen(false)}><Icon name="close" />Close navigation</button>}
        <Brand />
        <button type="button" className="button sidebar-collapse" aria-label={sidebarCollapsed ? "Expand sidebar" : "Collapse sidebar"} aria-expanded={!sidebarCollapsed} onClick={() => setSidebarCollapsed(value => !value)}><Icon name="panel" /><span>{sidebarCollapsed ? "Expand" : "Collapse"}</span></button>
        <div className="deployment-label">
          <span className="status-dot" />
          On-premises installation
        </div>
        <label className="workspace-picker">
          <span>Operational workspace</span>
          <select
            value={workspace}
            onChange={(event) => setWorkspace(event.target.value)}
          >
            {principal.workspaces.filter(canReadWorkspace).map((item) => (
              <option value={item.id} key={item.id}>
                {item.name}
                {item.state === "active" ? "" : ` · ${item.state}`}
              </option>
            ))}
          </select>
        </label>
        <nav aria-label="Main navigation">
          {navigationModes.map((mode) => {
            const items = visibleDestinations(mode.destinations, active);
            if (!items.length) return null;
            const isActive = modeFor(view)?.id === mode.id;
            const expanded = !!expandedModes[mode.id];
            return <div className="nav-mode" key={mode.id}>
              <button type="button" className={`nav-item ${isActive ? "active" : ""}`}
                aria-current={isActive && items.length === 1 ? "page" : undefined}
                aria-expanded={items.length > 1 ? expanded : undefined}
                aria-controls={items.length > 1 ? `mode-${mode.id}` : undefined}
                title={mode.label} onClick={() => items.length > 1 ? setExpandedModes(current => ({ ...current, [mode.id]: !current[mode.id] })) : setView(items[0].id)}>
                <Icon name={mode.icon} /><span>{mode.label}</span>
                {mode.id === "alerts" && activeAlerts.length > 0 && <span className="nav-count" aria-label={`${activeAlerts.length} active alerts`}>{activeAlerts.length}</span>}
                {mode.id === "incidents" && openIncidents.length > 0 && <span className="nav-count muted" aria-label={`${openIncidents.length} open incidents`}>{openIncidents.length}</span>}
                {items.length > 1 && <Icon name="chevron" width="12" height="12" className={`nav-mode-arrow ${expanded ? "open" : ""}`} />}
              </button>
              {items.length > 1 && expanded && <div className="nav-subitems" id={`mode-${mode.id}`}>
                {items.map((item) => <button type="button" key={item.id} className={`nav-subitem ${view === item.id ? "active" : ""}`} aria-current={view === item.id ? "page" : undefined} title={item.label} onClick={() => { setView(item.id); setSidebarOpen(false); }}><Icon name={item.icon} /><span>{item.label}</span></button>)}
              </div>}
            </div>;
          })}
        </nav>
        <div className="sidebar-footer">
          <AccountPreferences name={user.name} role={active?.role || ""} theme={theme} density={density}
            onTheme={() => setTheme(value => value === "dark" ? "light" : "dark")}
            onDensity={() => setDensity(value => value === "comfortable" ? "compact" : "comfortable")}
            onSignOut={() => void signOut()} />
          <div className="sidebar-version">
            <span>{PRODUCT_NAME} / v{config.version}</span>
            <Icon name="shield" width="12" height="12" />
          </div>
        </div>
      </aside>
      {sidebarOpen && (
        <button
          className="sidebar-scrim"
          type="button"
          aria-label="Close navigation"
          onClick={() => setSidebarOpen(false)}
        />
      )}
      <div className="main-shell" inert={sidebarOpen}>
        <header className="topbar">
          <div className="breadcrumb">
            <button
              className="icon-button mobile-toggle"
              aria-label={sidebarOpen ? "Close navigation" : "Open navigation"}
              aria-expanded={sidebarOpen}
              onClick={() => setSidebarOpen((value) => !value)}
            >
              <Icon name="menu" />
            </button>
            <Icon name="network" />
            <span>{active?.name}</span>
            <Icon name="chevron" width="12" />
            <strong>{heading}</strong>
          </div>
          <div className="topbar-actions">
            <span className={`connection-state ${connection}`}>
              <span className="status-dot" />
              {connection === "live"
                ? "Live updates"
                : connection === "connecting"
                  ? "Connecting"
                  : connection === "paused"
                    ? "Retained evidence"
                    : "Updates disconnected"}
            </span>
            <button type="button" className="preference-button wallboard-trigger" onClick={() => { setPalette(false); setSidebarOpen(false); setWallboardOpen(true); }} aria-label="Open operations wallboard" title="Open operations wallboard"><Icon name="wallboard" />Wallboard</button>
            <OperatorClock zone={clockZone} onChange={() => setClockZone(value => value === "UTC" ? "local" : "UTC")} />
            {operational && <OncallStatus key={authorityKey} base={base} site={active?.sites?.length ? active.sites.length === 1 ? active.sites[0] : null : ""} refreshKey={String(data?.cursor || "")} />}
            <button
              className="command-trigger"
              title="Search operations"
              onClick={() => setPalette(true)}
            >
              <Icon name="search" />
              <span>Search…</span>
              <kbd>{typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘ K" : "Ctrl K"}</kbd>
            </button>
          </div>
        </header>
        <main id="workspace-content" className="workspace-main" tabIndex={-1}>
          <div className="page-heading">
            <div>
              <div className="eyebrow">
                {view === "overview"
                  ? "Operations / live workspace"
                  : `Operations / ${heading}`}
              </div>
              <h1>
                {heading}
                <span className="heading-marker" aria-hidden="true">/</span>
              </h1>
              <p>{descriptions[view]}</p>
            </div>
            <div className="heading-actions">
              {view !== "logs" && <button
                className={`button subtle ${refreshing ? "refreshing" : ""}`}
                onClick={() => { setViewRefresh(value => value + 1); void refreshStreamRef.current(); }}
                disabled={refreshing}
              >
                <Icon name="refresh" />
                Refresh
              </button>}
              {createLabels[view] && canCreate && (
                <button
                  className="button primary"
                  onClick={() => setDialog({ kind: view as Collection })}
                >
                  <Icon name="plus" />
                  {createLabels[view]}
                </button>
              )}
            </div>
          </div>
          {config.training_data && (
            <div className="training-banner">
              <Icon name="terminal" />
              <strong>Local training workspace</strong>
              <span>
                Sample devices and synthetic events. Production monitoring is
                configured through integrations.
              </span>
            </div>
          )}
          {data && data.workspace_state !== "active" && (
            <div className="warning-banner" role="status">
              <Icon name="shield" />
              <span>
                <strong>
                  {data.workspace_state === "archived"
                    ? "Archived workspace"
                    : "Operations suspended"}
                </strong>{" "}
                · Evidence view from <bdi className="technical-value" dir="ltr">{dateLabel(data.server_time, true)}</bdi>. Live
                monitoring and operational actions are paused.
              </span>
            </div>
          )}
          {connection === "disconnected" && (
            <div className="warning-banner" role="status">
              <Icon name="pulse" />
              <span><strong>Live updates disconnected.</strong> Last snapshot:{" "}
              <bdi className="technical-value" dir="ltr">{dateLabel(data?.server_time, true)}</bdi>. Refresh to check current state.</span>
            </div>
          )}
          {error && (
            <div className="error-banner" role="alert">
              <Icon name="incident" />
              <span>{error}</span>
              <button
                className="icon-button"
                onClick={() => setError("")}
                aria-label="Dismiss error"
              >
                <Icon name="close" />
              </button>
            </div>
          )}
          <div className="sr-only" role="status" aria-live="polite">
            {connection === "disconnected" ? "Live updates disconnected." : connection === "live" ? "Live updates connected." : ""}
            {selectedRows.size > 0 ? ` ${selectedRows.size} record${selectedRows.size === 1 ? "" : "s"} selected.` : ""}
          </div>
          {!data || data.workspace_id !== workspace ? (
            <div className="loading-panel" role="status" aria-label="Loading operational state">
              <div className="loading-line" />
              <p>Reading local operational state…</p>
              <div className="loading-skeleton-grid" aria-hidden="true">
                {Array.from({ length: 4 }, (_, index) => <span key={index} />)}
              </div>
            </div>
          ) : (
            <>
              <Suspense fallback={<div className="loading-panel" role="status" aria-label="Loading selected view"><div className="loading-line" /><p>Loading selected operational view…</p></div>}>
              {(view === "alerts" || view === "incidents") && <OperatorQueueTools key={authorityKey} view={view} base={base} filter={filter} onFilter={setFilter} refreshKey={data.cursor} />}
              {view === "incidents" && <IncidentClosureSummary key={authorityKey} base={base} sites={[...new Set([...(active?.sites || []), ...data.incidents.map(row => row.site || "")].filter(Boolean))]} refreshKey={data.cursor} />}
              {view === "incidents" && <IncidentTemplateLibrary key={authorityKey} base={base} user={principal} membership={active!} refreshKey={data.cursor} onChanged={load} />}
              {view === "assets" && <InfrastructureMetrics key={authorityKey} base={base} refreshKey={data.cursor} onOpen={(id)=>openRecord("assets",id)} />}
              {view === "overview" && (
                <CommandCenter key={authorityKey} base={base} authorityKey={authorityKey} siteScope={active?.sites || []} connection={connection} refreshKey={`${data.cursor}:${data.workspace_version}:${viewRefresh}`} onNavigate={setView} onOpen={openRecord} />
              )}
              {["dashboards", "service_dashboard", "collection_dashboard", "response_dashboard"].includes(view) ? (
                <DashboardWorkspace key={authorityKey} view={view as DashboardView} snapshot={data} base={base} authorityKey={authorityKey} refreshKey={`${data.cursor}:${data.workspace_version}:${viewRefresh}`} sites={active?.sites || []} connection={connection} onNavigate={setView} onOpen={openRecord} onWallboard={() => setWallboardOpen(true)} />
              ) : view === "custom_dashboards" && active ? (
                <CustomDashboards key={authorityKey} base={base} member={active} csrf={principal.csrf_token} authorityKey={authorityKey} refreshKey={`${data.cursor}:${viewRefresh}`} dashboardId={consoleLocation.state.dashboard || ""} sites={[...new Set([...(active.sites || []), ...data.assets.map(row=>row.site || "")].filter(Boolean))]} onSelect={consoleLocation.selectDashboard} onNavigate={setView} onOpen={openRecord} />
              ) : view === "infrastructure" ? (
                <InfrastructureMetrics key={authorityKey} base={base} refreshKey={`${data.cursor}:${viewRefresh}`} onOpen={(id) => openRecord("assets", id)} />
              ) : view === "topology" && active ? (
                <TopologyPanel key={authorityKey} base={base} user={principal} member={active} authorityKey={authorityKey} refreshKey={`${data.workspace_version}:${viewRefresh}`} revalidateKey={data.cursor} sites={[...new Set([...(active.sites || []), ...data.assets.map(row => row.site || "")].filter(Boolean))]} assets={data.assets} connectors={data.connectors} onOpenAsset={id => openRecord("assets", id)} />
              ) : view === "logs" && active ? (
                <LogIntelligence key={authorityKey} base={base} user={principal} membership={active}
                  siteSuggestions={[...new Set(data.assets.map((row) => row.site || "").filter(Boolean))]}
                  incidents={data.incidents} initialQuery={search} onQueryChanged={setSearch}
                  onOpenIncident={(id) => openRecord("incidents", id)} />
              ) : view === "metrics" ? (
                <MetricExplorer key={authorityKey} base={base} refreshKey={data.cursor} live={!!operational && connection === "live"} />
              ) : view === "monitoring_templates" ? (
                <MonitoringTemplateLibrary
                  key={workspace} base={base} csrf={user.csrf_token} userId={user.id}
                  sites={active?.sites || []} canEngineer={canEngineer} canApprove={canConfigure}
                  refreshKey={`${data?.cursor || ""}:${active?.sites?.join("|") || ""}`}
                  onChanged={load}
                />
              ) : view === "retention" ? (
                active && ["admin", "auditor"].includes(active.role) && !active.sites?.length ?
                <RetentionPanel key={workspace} base={base} csrf={user.csrf_token} userId={user.id}
                  canAdminister={active.role === "admin"}
                  refreshKey={`${active.role}:${active.sites?.join("|") || ""}:${data?.cursor || ""}`} />
                  : <p>Whole-workspace administration or audit access is required.</p>
              ) : view === "lifecycle" ? (
                <LifecyclePanel
                  key={workspace}
                  base={base}
                  csrf={user.csrf_token}
                  canAdminister={
                    active?.role === "admin" && !active.sites?.length
                  }
                  onChanged={load}
                />
              ) : view === "reports" ? (
                <ReportsPanel
                  key={authorityKey}
                  base={base}
                  sites={[
                    ...new Set(
                      [
                        ...(active?.sites || []),
                        ...data.assets.map((row) => row.site || ""),
                      ].filter(Boolean),
                    ),
                  ]}
                />
              ) : view === "platform" ? (
                <PlatformPanel state={platform} />
              ) : view === "runbooks" ? (
                <div className="knowledge-grid">
                  {rows.map((row) => (
                    <button
                      className="knowledge-card"
                      key={row.id}
                      onClick={() => setSelected(row)}
                    >
                      <span className="knowledge-symbol">
                        <Icon name="book" />
                      </span>
                      <Badge text={row.risk || "Guidance"} tone="neutral" />
                      <h2>{row.name}</h2>
                      <p>{row.summary}</p>
                      <footer>
                        {row.owner}
                        <span>
                          v{row.version}
                          <Icon name="arrow" />
                        </span>
                      </footer>
                    </button>
                  ))}
                  {rows.length === 0 && (
                    <Empty
                      title="No runbooks yet"
                      detail="Add owned, reviewed guidance for the operational checks your team performs."
                    />
                  )}
                </div>
              ) : (
                <div
                  className={`operational-grid ${selected || selectedID ? "has-selection" : ""}`}
                  style={{ "--investigation-width": `${panelWidth}px` } as CSSProperties}
                >
                    <section className="queue-panel" aria-busy={pageLoading}>
                    <header className="panel-heading">
                      <div>
                        <Icon
                          name={
                            view === "overview"
                              ? "bell"
                              : navigation.find((item) => item.id === view)
                                  ?.icon || "grid"
                          }
                        />
                        <h2>
                          {view === "overview"
                            ? "Actionable alert queue"
                            : heading}
                        </h2>
                        <span className="quantity">{visibleRows.length}</span>
                      </div>
                      <span className="panel-meta">
                        {view === "overview"
                          ? "OBSERVATION → RESPONSE"
                          : "LOCAL OPERATIONAL RECORDS"}
                      </span>
                    </header>
                    <div className="table-controls">
                      <div className="filter-tabs">
                        {(view === "overview" || view === "alerts"
                          ? [
                              ["all", "All signals"],
                              ["unacknowledged", "Unacknowledged"],
                              ["critical", "Critical"],
                              ["recovered", "Recovered"],
                            ]
                          : view === "problems" ? [["all", "All investigations"], ["investigating", "Investigating"], ["verification", "Verification"], ["known-error", "Known errors"], ["closed", "Closed"]] : [["all", "All records"]]
                        ).map(([id, label]) => (
                           <button
                             type="button"
                             className={filter === id ? "selected" : ""}
                             aria-pressed={filter === id}
                             key={id}
                            onClick={() => setFilter(id)}
                          >
                            {label}
                          </button>
                        ))}
                      </div>
                      <label className="table-search">
                        <Icon name="search" />
                        <input
                          ref={searchInput}
                          value={search}
                          onChange={(event) => setSearch(event.target.value)}
                          placeholder={
                            hasCollection
                              ? "Search workspace records…"
                              : "Filter loaded records…"
                          }
                          aria-label="Search operational records"
                        />
                        {search && <button type="button" className="table-search-clear" onClick={() => setSearch("")} aria-label="Clear search"><Icon name="close" width="12" height="12" /></button>}
                        <kbd>/</kbd>
                      </label>
                    </div>
                    <div className="queue-tools">
                      <SavedQueueViews actorId={principal.id} member={active} state={consoleLocation.state} onRestore={(query) => { const restored = consoleLocation.restoreQuery(query); if (restored) setTriageSelection(new Map()); return restored; }} onMessage={setToast} />
                      <SharedQueueViews key={authorityKey} base={base} csrf={principal.csrf_token} member={active} state={consoleLocation.state} density={density} sites={[...new Set([...(active?.sites || []), ...data.assets.map((item) => item.site || "")].filter(Boolean))]} refreshKey={data.cursor} onRestore={(query, nextDensity) => { const restored = consoleLocation.restoreSharedQuery(query); if (restored) { setTriageSelection(new Map()); setDensity(nextDensity); } return restored; }} onMessage={setToast} />
                      <label className="sort-control">Sort by
                        <select value={sortKey} onChange={(event) => setSortKey(event.target.value as SortKey)} aria-label="Sort records">
                          <option value="priority">Response priority</option>
                          <option value="age">Oldest first</option>
                          <option value="owner">Owner</option>
                          <option value="updated">Recently updated</option>
                          {collection === "alerts" && <option value="deadline">Acknowledgement deadline</option>}
                          <option value="id">Record identifier</option>
                        </select>
                      </label>
                    </div>
                    {view === "alerts" && canWrite && <BulkAlertTriage
                      key={authorityKey} rows={[...triageSelection.values()]} base={base} csrf={principal.csrf_token}
                      actorId={principal.id} authorityKey={authorityKey} onLock={setBulkLocked}
                      initialAttempt={currentJournal.attempt || undefined} storageError={currentJournal.error}
                      onAttempt={(attempt) => { const stored = currentJournal.write(attempt); updateJournal((value) => value + 1); return stored; }}
                      onStorageCheck={() => { currentJournal.reload(); updateJournal((value) => value + 1); return { attempt: currentJournal.attempt, error: currentJournal.error }; }}
                      onStorageRelease={() => { const released = currentJournal.forget(); updateJournal((value) => value + 1); return released; }}
                      onClear={() => setTriageSelection(new Map())} onChanged={load}
                    />}
                    {view === "inventory_candidates" && canEngineer && (
                      <InventoryBatchPanel
                        key={`${authorityKey}:${pageCursor}:${search}:${filter}`}
                        rows={visibleRows}
                        base={base}
                        csrf={principal.csrf_token}
                        authorityKey={authorityKey}
                        onChanged={load}
                      />
                    )}
                    {view === "connectors" && (
                      <details open className="sentinel-integration">
                        <summary>Sentinel fleet · endpoint enrollment and configuration</summary>
                        <SentinelPanel
                          base={base}
                          authorityKey={authorityKey}
                          actorId={principal.id}
                          csrf={principal.csrf_token}
                          canEngineer={canEngineer}
                          canApprove={canConfigure}
                          assets={data.assets}
                        />
                      </details>
                    )}
                    {view === "connectors" && (
                      <details className="discovery-integration">
                        <summary>Network discovery and inventory review</summary>
                        <DiscoveryPanel
                          key={authorityKey}
                          base={base}
                          authorityKey={authorityKey}
                          actorId={principal.id}
                          csrf={principal.csrf_token}
                          canEngineer={canEngineer}
                          canApprove={canConfigure}
                          sites={[...new Set([...(active?.sites || []), ...data.assets.map((row) => row.site || "")].filter(Boolean))]}
                          onInventory={() => { setView("inventory_candidates"); setSearch(""); setFilter("all"); void load(); }}
                        />
                      </details>
                    )}
                    {view === "connectors" && (
                      <details className="snmp-integration">
                        <summary>SNMP collection workflow</summary>
                        <SnmpPanel
                          key={`${authorityKey}-snmp`}
                          base={base}
                          authorityKey={authorityKey}
                          actorId={principal.id}
                          csrf={principal.csrf_token}
                          canEngineer={canEngineer}
                          canApprove={canConfigure}
                          sites={[...new Set([...(active?.sites || []), ...data.assets.map((row) => row.site || "")].filter(Boolean))]}
                        />
                      </details>
                    )}
                    <ResourceTable
                      kind={view === "overview" ? "alerts" : view}
                      rows={sortedRows}
                      selected={selected?.id}
                      onSelect={setSelected}
                      selectable={view === "alerts" && canWrite}
                      selectedRows={selectedRows}
                      selectionDisabled={busy || bulkLocked || !!currentJournal.attempt || !!currentJournal.error}
                      selectionLimit={50}
                      hasQuery={Boolean(search || filter !== "all")}
                      onToggleRow={(id) => {
                        const row = sortedRows.find((item) => item.id === id);
                        if (row && !busy && !bulkLocked) setTriageSelection((current) => toggleTriageSelection(current, row));
                      }}
                      onToggleAll={() => { if (!busy && !bulkLocked) setTriageSelection((current) => selectTriagePage(current, sortedRows)); }}
                    />
                    {view === "oncall_schedules" && (
                      <OncallCalendarPanel
                        key={`${workspace}:${active?.sites?.join("|") || ""}`}
                        base={base}
                        sites={[...new Set([...(active?.sites || []), ...data.assets.map((row) => row.site || "")].filter(Boolean))]}
                        scoped={Boolean(active?.sites?.length)}
                        refreshKey={String(data.cursor)}
                      />
                    )}
                    {hasCollection && (
                      <div
                        className="page-controls"
                        aria-label="Record pagination"
                      >
                        <span>
                          {pageLoading
                            ? "Reading records…"
                            : `${pageCursor && !pageHistory.length ? "Linked page" : `Page ${pageHistory.length + 1}${pageHistory.length === 100 ? "+" : ""}`} · ${rows.length} records`}
                        </span>
                        <button
                          className="button subtle"
                          disabled={!pageHistory.length || pageLoading}
                          onClick={() => {
                            consoleLocation.previousPage();
                          }}
                        >
                          Previous
                        </button>
                        <button
                          className="button subtle"
                          disabled={!currentPage?.next_cursor || pageLoading}
                          onClick={() => {
                            if (currentPage?.next_cursor) {
                              consoleLocation.nextPage(currentPage.next_cursor);
                            }
                          }}
                        >
                          Next
                        </button>
                      </div>
                    )}
                    <footer className="table-footer">
                      <span>
                        <span className="status-dot" />
                        Snapshot <bdi className="technical-value" dir="ltr">{dateLabel(data.server_time)}</bdi>
                      </span>
                      <span>
                        {rows.length} loaded
                        {view !== "audit" &&
                        view !== "overview" &&
                        data.counts[view] > rows.length
                          ? ` / ${data.counts[view]} total`
                          : ""}{" "}
                        · Up to 200 per page
                      </span>
                    </footer>
                  </section>
                  {(view === "overview" || selected || selectedID) && (
                    <aside className="investigation-panel" aria-label="Investigation panel">
                      <InvestigationSplitter width={panelWidth} onChange={consoleLocation.setPanelWidth} />
                      {selected ? (
                        <Detail
                          key={`${selected.id}:${active?.role || ""}:${active?.sites?.join("|") || ""}`}
                          actorId={user.id}
                          csrf={user.csrf_token} sites={active?.sites || []} onRefresh={load}
                          authorityKey={authorityKey} onOpen={openRecord}
                          entity={selected}
                          kind={view === "overview" ? "alerts" : view}
                          data={data}
                          canWrite={canWrite}
                          canEngineer={canEngineer}
                          canConfigure={canConfigure}
                          busy={busy || bulkLocked}
                          onClose={() => setSelected(null)}
                          onAction={action}
                          onDutyReplacement={(source) => setDialog({ kind: "oncall_schedules", values: replacementDraftValues(source) })}
                          onPolicyRevision={(policy) =>
                            setDialog({
                              kind: "policies",
                              values: {
                                base_policy_id: policy.id,
                                name: `${policy.name || "Policy"} revision`,
                                site: policy.site || "",
                                connector_id: policy.connector_id || "",
                                condition_key: policy.condition_key || "",
                                severity: policy.severity || "major",
                              },
                            })
                          }
                          onIncident={(alert) =>
                            setDialog({
                              kind: "incidents",
                              values: {
                                summary: alert.summary || "",
                                alert_id: alert.id,
                                priority: "P3",
                              },
                            })
                          }
                        />
                      ) : (
                        <div className="investigation-idle">
                          <span className="eyebrow">
                            Investigation workspace
                          </span>
                          <div className="signal-motif">
                            <div />
                            <Icon name="pulse" width="34" height="34" />
                            <div />
                          </div>
                          <h2>{selectedProblem ? "Selected record unavailable" : selectedID ? "Loading selected record" : "Choose the next response"}</h2>
                          <p role={selectedProblem ? "alert" : undefined}>{selectedProblem || (selectedID ? "Reading the current record under your workspace and site permissions." : "Select an alert to check the source observation, assess affected services and establish response ownership.")}</p>
                          {selectedID && <button type="button" className="button subtle" onClick={() => setSelected(null)}>Close selection</button>}
                          <div className="investigation-steps">
                            <span>
                              <b>01</b>Validate observation
                            </span>
                            <span>
                              <b>02</b>Assess service impact
                            </span>
                            <span>
                              <b>03</b>Assign response ownership
                            </span>
                          </div>
                          <footer>
                            <Icon name="shield" />
                            Operational actions are recorded.
                          </footer>
                        </div>
                      )}
                    </aside>
                  )}
                </div>
              )}
              </Suspense>
            </>
          )}
        </main>
        <footer className="main-footer">
          <span>
            <Icon name="lock" width="12" />
            Local control plane
          </span>
          <span>
            {PRODUCT_NAME} <span className="footer-divider">/</span>{" "}
            {active?.name}
          </span>
          <span className="platform-tagline">{PRODUCT_TAGLINE}</span>
        </footer>
      </div>
      {toast && (
        <div className="toast" role="status">
          <Icon name="check" />
          {toast}
        </div>
      )}
      {dialog && data && (
        <CreateDialog
          dialog={dialog}
          data={data}
          allowedSites={active?.sites || []}
          csrf={user.csrf_token}
          busy={busy}
          onClose={() => setDialog(null)}
          onSubmit={async (values) => {
            const result = await perform(`${base}/${dialog.kind}`, values);
            if (result.credential_token) return result;
            setDialog(null);
            return result;
          }}
        />
      )}
      {selected && view === "runbooks" && (
        <Modal
          title={selected.name || "Runbook"}
          onClose={() => setSelected(null)}
        >
          <Badge text={selected.risk || "Guidance"} tone="neutral" />
          <p className="form-note">
            Owner: {selected.owner} · Version {selected.version} · Review{" "}
            <bdi className="technical-value" dir="ltr">{dateLabel(selected.review_date, true)}</bdi>
          </p>
          <pre className="runbook-content">{selected.content}</pre>
        </Modal>
      )}
      {rotatedCredential && (
        <Modal
          title="New integration credential"
          onClose={() => setRotatedCredential("")}
        >
          <p className="form-note">
            The previous credential has been revoked. Save this credential in
            your local secrets system and update the connector.
          </p>
          <pre className="credential-block">{rotatedCredential}</pre>
          <button
            className="button primary"
            onClick={() => {
              void navigator.clipboard
                .writeText(rotatedCredential)
                .then(() => setToast("Credential copied."))
                .catch(() =>
                  setError(
                    "Clipboard access failed. Select and copy the credential.",
                  ),
                );
            }}
          >
            Copy credential
          </button>
        </Modal>
      )}
      {shortcutHelp && <ShortcutHelp onClose={() => setShortcutHelp(false)} />}
      {palette && (
        <CommandPalette key={authorityKey} base={base} onOpenRecord={(kind, id) => openRecord(kind, id)} destinations={visibleDestinations(navigation, active)} currentView={view} onNavigate={setView} onClose={() => setPalette(false)}
          actions={[{ id: "wallboard", label: "Open operations wallboard", icon: "wallboard", keywords: "screen dashboard display", onSelect: () => setWallboardOpen(true) }, { id: "refresh", label: "Refresh current view", icon: "refresh", onSelect: () => { setViewRefresh(value => value + 1); void refreshStreamRef.current(); } }, { id: "shortcuts", label: "Keyboard shortcut help", icon: "help", onSelect: () => setShortcutHelp(true) }, ...(canCreate && createLabels[view] ? [{ id: "create", label: createLabels[view]!, icon: "plus", onSelect: () => setDialog({ kind: view as Collection }) }] : []), ...(selected && canWrite && ["alerts", "overview"].includes(view) && selected.state === "firing" && !selected.acknowledged && !busy && !bulkLocked ? [{ id: "acknowledge", label: "Acknowledge selected alert", icon: "check", onSelect: () => { void action(selected, "acknowledge"); } }] : [])]} />
      )}
      {wallboardOpen && <Suspense fallback={<div className="loading-panel" role="status" aria-label="Loading operations wallboard"><div className="loading-line" /><p>Loading wallboard…</p></div>}><OperationsWallboard key={authorityKey} base={base} authorityKey={authorityKey} workspaceName={active?.name || "Operational workspace"} connection={connection} refreshKey={data?.cursor || ""} onExit={() => setWallboardOpen(false)} /></Suspense>}
    </div>
  );
}

function Empty({ title, detail }: { title: string; detail: string }) {
  return (
    <div className="empty-state">
      <Icon name="network" width="30" height="30" />
      <h3>{title}</h3>
      <p>{detail}</p>
    </div>
  );
}
export function ResourceTable({
  kind,
  rows,
  selected,
  onSelect,
  selectable = false,
  selectedRows = new Set<string>(),
  selectionDisabled = false,
  selectionLimit = 200,
  onToggleRow,
  onToggleAll,
  hasQuery = false,
}: {
  kind: View;
  rows: Entity[];
  selected?: string;
  onSelect: (row: Entity) => void;
  selectable?: boolean;
  selectedRows?: Set<string>;
  selectionDisabled?: boolean;
  selectionLimit?: number;
  onToggleRow?: (id: string) => void;
  onToggleAll?: () => void;
  hasQuery?: boolean;
}) {
  if (!rows.length)
    return (
      <Empty
        title="No matching records"
          detail={hasQuery
            ? "No records match the current search or filters. Clear a filter or broaden the search to continue."
            : kind === "incidents"
              ? "Create an incident from an actionable alert or record a manually detected service issue."
              : "Adjust the filter or add approved operational records to this workspace."
          }
      />
    );
  const alerts = kind === "alerts";
  return (
    <div className="table-scroll" tabIndex={0} role="region" aria-label={`${alerts ? "Alert queue" : `${kind} records`} · scroll to view all columns`}>
      <table aria-label={alerts ? "Alert queue" : `${kind} records`}>
        <thead>
          <tr>
            {selectable && <th scope="col" className="select-column"><input type="checkbox" disabled={selectionDisabled} checked={rows.length > 0 && rows.slice(0, selectionLimit).every((row) => selectedRows.has(row.id))} onChange={onToggleAll} aria-label={`Select up to ${selectionLimit} visible alerts`} /></th>}
            <th scope="col">
              {alerts
                ? "Signal / observation"
                : kind === "audit"
                  ? "Recorded action"
                  : "Operational record"}
            </th>
            <th scope="col">
              {kind === "audit"
                ? "Actor"
                : kind === "assets"
                  ? "Type / address"
                  : "Scope / context"}
            </th>
            <th scope="col">{kind === "audit" ? "Resource" : "State"}</th>
            <th scope="col">{kind === "audit" ? "Recorded" : "Owner / age"}</th>
            <th scope="col"><span className="sr-only">Open record</span></th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={row.id}
              className={`${selected === row.id ? "row-selected" : ""} ${entityTone(row)}`}
            >
              {selectable && <td className="select-column"><input type="checkbox" disabled={selectionDisabled || (!selectedRows.has(row.id) && selectedRows.size >= selectionLimit)} checked={selectedRows.has(row.id)} onChange={() => onToggleRow?.(row.id)} aria-label={`Select ${row.summary || row.name || "record"}`} /></td>}
              <td>
                <button type="button" className="record-link" data-record-id={row.id} data-record-control="record" onClick={() => onSelect(row)}>
                  <span className={`signal-indicator ${entityTone(row)}`} />
                  <span>
                    <strong dir="auto">
                      {row.summary ||
                        row.name ||
                        row.number ||
                        value(row, "action")}
                    </strong>
                    <small dir={alerts ? "auto" : row.number || row.source_id ? "ltr" : "auto"} className={!alerts && (row.number || row.source_id) ? "technical-value" : undefined}>
                      {alerts
                        ? `${row.asset_name} · ${row.service || "Unassigned service"}`
                        : row.number ||
                          row.source_id ||
                          value(row, "description") ||
                          value(row, "resource_id").slice(0, 18)}
                    </small>
                  </span>
                </button>
              </td>
              <td>
                <span className="cell-primary" dir="auto">
                  {kind === "audit"
                    ? value(row, "actor")
                    : kind === "assets"
                      ? row.type
                      : row.site || row.service || row.incoming || "Workspace"}
                </span>
                <span className="cell-secondary">
                  {kind === "assets"
                    ? row.ip ? <bdi className="technical-value" dir="ltr">{row.ip}</bdi> : "No address"
                    : kind === "maintenance"
                      ? <bdi className="technical-value" dir="ltr">{dateLabel(row.starts_at)} → <bdi className="technical-value" dir="ltr">{dateLabel(row.ends_at)}</bdi></bdi>
                      : kind === "incidents"
                        ? row.priority
                        : kind === "connectors"
                          ? row.kind
                          : ""}
                </span>
              </td>
              <td>
                {kind === "audit" ? (
                  <code className="resource-id" title={value(row, "resource_id")} aria-label={value(row, "resource_id")}>
                    {value(row, "resource_id").slice(0, 12)}
                  </code>
                ) : (
                  <Badge
                    text={
                      alerts && row.routing === "maintenance_suppressed"
                        ? "Maintenance"
                        : stateLabel(row)
                    }
                    tone={entityTone(row)}
                  />
                )}
              </td>
              <td>
                <span className="cell-primary" dir="auto">
                  {kind === "audit"
                    ? <bdi className="technical-value" dir="ltr">{dateLabel(row.created_at)}</bdi>
                    : row.owner ||
                      row.outgoing ||
                      row.requester ||
                      "Unassigned"}
                </span>
                <span className="cell-secondary">
                  <bdi className="technical-value" dir="ltr">{age(row.created_at)}</bdi>
                  {row.freshness === "stale" ? " · Stale source" : ""}
                </span>
                {alerts && <QueueDeadline row={row} />}
              </td>
              <td>
                <button
                  type="button"
                  className="icon-button"
                  aria-label={`Open ${row.summary || row.name || "record"}`}
                  data-record-id={row.id} data-record-control="open"
                  onClick={() => onSelect(row)}
                >
                  <Icon name="chevron" width="14" />
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
export function QueueDeadline({ row }: { row: Entity }) {
  const context = row.queue_order as { deadline_status?: string; ack_deadline_at?: string } | undefined;
  const status = context?.deadline_status;
  const due = context?.ack_deadline_at;
  const label = status === "untrusted" ? "Deadline untrusted" : status === "not_scheduled" ? "No acknowledgement deadline" : status === "not_applicable" ? "No pending acknowledgement" : due && ["scheduled", "overdue"].includes(status || "") ? `${status === "overdue" ? "Overdue" : "Ack due"} · ${dateLabel(due, true)}` : "Deadline not loaded";
  return <span className={`cell-secondary queue-deadline ${status === "overdue" || status === "untrusted" ? "attention" : ""}`}>{label}</span>;
}
function Detail({
  entity,
  kind,
  data,
  canWrite,
  canEngineer,
  canConfigure,
  actorId,
  csrf, sites, onRefresh,
  authorityKey, onOpen,
  busy,
  onClose,
  onAction,
  onIncident,
  onPolicyRevision,
  onDutyReplacement,
}: {
  entity: Entity;
  kind: View;
  data: Snapshot;
  canWrite: boolean;
  canEngineer: boolean;
  canConfigure: boolean;
  actorId: string;
  csrf: string; sites: string[]; onRefresh: () => Promise<unknown>;
  authorityKey: string; onOpen: (kind: Collection, id: string) => void;
  busy: boolean;
  onClose: () => void;
  onAction: (
    entity: Entity,
    action: string,
    body?: unknown,
  ) => Promise<boolean>;
  onIncident: (alert: Entity) => void;
  onPolicyRevision: (policy: Entity) => void;
  onDutyReplacement: (source: Entity) => void;
}) {
  const [groupReview, setGroupReview] = useState<GroupReview | null>(null);
  const [groupValidation, setGroupValidation] = useState("");
  useEffect(() => {setGroupValidation("");setGroupReview(null);}, [entity.id, entity.version]);
  useEffect(() => {setGroupValidation("");}, [groupReview?.group_review_hash]);
  const [evidence, setEvidence] = useState("");
  const [note, setNote] = useState("");
  const [audience, setAudience] = useState("operational");
  const nextStates: Record<string, string> = {
    open: "investigating",
    investigating: "monitoring",
    monitoring: "resolved",
    resolved: "closed",
    closed: "investigating",
  };
  const next = nextStates[entity.state || ""];
  return (
    <div className="detail-content">
      <header className="detail-header">
        <span className="eyebrow">
          {kind === "alerts" ? "SIGNAL INVESTIGATION" : "OPERATIONAL RECORD"}
        </span>
        <button
          className="icon-button"
          onClick={onClose}
          aria-label="Close investigation"
        >
          <Icon name="close" />
        </button>
      </header>
      <div className="detail-tags">
        <Badge
          text={entity.severity || entity.priority || kind}
          tone={entityTone(entity)}
        />
        <span>v{entity.version}</span>
      </div>
      <h2>
        {entity.summary ||
          entity.name ||
          entity.number ||
          value(entity, "action")}
      </h2>
      <div className="detail-identity">
        <Icon name={kind === "assets" ? "server" : "network"} />
        <span>
          {entity.asset_name ||
            entity.name ||
            entity.number ||
            "Local operational record"}
        </span>
      </div>
      {kind === "alerts" && <RetiredConditionValidation key={entity.id} alert={entity} permitted={canConfigure && data.workspace_state === "active"} busy={busy} onAction={onAction} />}
      <dl className="detail-facts">
        <div>
          <dt>State</dt>
          <dd>{stateLabel(entity)}</dd>
        </div>
        <div>
          <dt>Operational scope</dt>
          <dd>{entity.site || "Workspace"}</dd>
        </div>
        <div>
          <dt>Service context</dt>
          <dd>{entity.service || "Not assigned"}</dd>
        </div>
        <div>
          <dt>Response owner</dt>
          <dd>{entity.owner || "Unassigned"}</dd>
        </div>
        <div>
          <dt>Last observation</dt>
          <dd><bdi className="technical-value" dir="ltr">{dateLabel(entity.observed_at || entity.last_seen, true)}</bdi></dd>
        </div>
        {entity.ip && (
          <div>
            <dt>Management address</dt>
            <dd>
              <span className="technical-address" tabIndex={0} role="region" aria-label="Management address · scroll to read">
                <bdi className="technical-value" dir="ltr">{entity.ip}</bdi>
              </span>
            </dd>
          </div>
        )}
        {entity.routing && (
          <div>
            <dt>Routing</dt>
            <dd>{entity.routing.replaceAll("_", " ")}</dd>
          </div>
        )}
        {entity.source_severity && (
          <div>
            <dt>Original source severity</dt>
            <dd>{entity.source_severity}</dd>
          </div>
        )}
        {entity.ends_at && (
          <div>
            <dt>Window ends</dt>
            <dd><bdi className="technical-value" dir="ltr">{dateLabel(entity.ends_at, true)}</bdi></dd>
          </div>
        )}
      </dl>
      {(kind === "alerts" || kind === "incidents") && <ResponseCockpit
        csrf={csrf}
        entity={entity} kind={kind} base={`/api/v1/workspaces/${data.workspace_id}`} authorityKey={authorityKey}
        refreshKey={data.cursor} actorId={actorId} editable={canWrite} busy={busy}
        onAction={onAction} onOpen={onOpen} onIncident={onIncident}
      />}
      {kind === "inventory_candidates" && (
        <InventoryReviewPanel
          key={entity.id}
          candidate={entity}
          canEngineer={canEngineer}
          busy={busy}
          onAction={onAction}
        />
      )}
      {kind === "connectors" && entity.kind === "telegraf" && (
        <CollectorPanel wholeWorkspace={sites.length === 0} csrf={csrf} actorId={actorId} authorityKey={authorityKey} onOpen={onOpen} key={entity.id} connector={entity} assets={data.assets} base={`/api/v1/workspaces/${data.workspace_id}`} canEngineer={canEngineer && data.workspace_state === "active"} canApprove={canConfigure && data.workspace_state === "active"} busy={busy} onAction={onAction} />
      )}
      {kind === "assets" && (
        <AssetCoveragePanel
          key={entity.id}
          asset={entity}
          refreshKey={data.cursor}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          canEngineer={canEngineer && data.workspace_state === "active"}
          canApprove={canConfigure && data.workspace_state === "active"}
          busy={busy}
          onAction={onAction}
        />
      )}
      {(kind === "assets" || kind === "services") && <ServiceRelationshipPanel
        key={`relationships:${entity.id}`} entity={entity} kind={kind} base={`/api/v1/workspaces/${data.workspace_id}`}
        csrf={csrf} actorId={actorId} canEngineer={canEngineer} canApprove={canConfigure} refreshKey={data.cursor} onChanged={onRefresh}
      />}
      {kind === "services" && <ServiceCataloguePanel service={entity} base={`/api/v1/workspaces/${data.workspace_id}`} actorId={actorId} sites={sites} canEngineer={canEngineer} canApprove={canConfigure} busy={busy} onAction={onAction} />}
      {kind === "problems" && <ProblemManagementPanel problem={entity} base={`/api/v1/workspaces/${data.workspace_id}`} actorId={actorId} canWrite={canWrite} canEngineer={canEngineer} canConfigure={canConfigure} busy={busy} refreshKey={data.cursor} onAction={onAction} />}
      {kind === "incidents" && <SentinelFIMIncidentSource value={entity.sentinel_fim_reference} />}
      {kind === "incidents" && <IncidentLinksPanel record={entity} base={`/api/v1/workspaces/${data.workspace_id}`} canWrite={canWrite} canConfigure={canConfigure} busy={busy} refreshKey={data.cursor} onAction={onAction} onReview={setGroupReview} />}
      {kind === "incidents" && <IncidentPriorityPanel incident={entity} base={`/api/v1/workspaces/${data.workspace_id}`} canWrite={canWrite} refreshKey={data.cursor} busy={busy} onAction={onAction} />}
      {kind === "incidents" && <IncidentOutcomePanel key={entity.id} incident={entity} actorId={actorId} canWrite={canWrite} canApprove={canConfigure} busy={busy} scopeHash={groupReview?.group_review_hash} onAction={onAction} />}
      {kind === "incidents" && (
        <MajorIncidentPanel
          key={entity.id}
          incident={entity}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          actorId={actorId}
          canWrite={canWrite}
          canConfigure={canConfigure}
          busy={busy}
          onAction={onAction}
        />
      )}
      {entity.measurement_note && (
        <div className="context-note">
          <Icon name="pulse" />
          <p>{entity.measurement_note}</p>
        </div>
      )}
      {kind === "alerts" && (
        <div className="context-note">
          <Icon name="network" />
          <p>
            Component evidence. Confirm affected services and redundant paths
            before declaring business impact.
          </p>
        </div>
      )}
      {entity.evidence && (
        <section className="detail-section">
          <h3>Observation evidence</h3>
          <pre className="evidence-block">
            {JSON.stringify(entity.evidence, null, 2)}
          </pre>
        </section>
      )}
      {(entity.description || entity.reason || kind === "handovers") && (
        <section className="detail-section">
          <h3>Operational context</h3>
          <p className="pre-wrap">
            {entity.description || entity.reason || entity.summary}
          </p>
        </section>
      )}
      {kind === "runbooks" && entity.content && (
        <section className="detail-section">
          <h3>Runbook guidance</h3>
          <p className="pre-wrap">{entity.content}</p>
          <p className="form-note">
            Owner: {entity.owner || "Unassigned"} · Review:{" "}
            <bdi className="technical-value" dir="ltr">{dateLabel(entity.review_date, true)}</bdi>
          </p>
        </section>
      )}
      {kind === "oncall_schedules" && (
        <section className="detail-section">
          <h3>Duty coverage</h3>
          <dl className="detail-facts">
            <div>
              <dt>Primary</dt>
              <dd>{value(entity, "primary_name")}</dd>
            </div>
            <div>
              <dt>Secondary</dt>
              <dd>{value(entity, "secondary_name")}</dd>
            </div>
            <div>
              <dt>Starts</dt>
              <dd><bdi className="technical-value" dir="ltr">{dateLabel(entity.starts_at, true)}</bdi></dd>
            </div>
            <div>
              <dt>Ends</dt>
              <dd><bdi className="technical-value" dir="ltr">{dateLabel(entity.ends_at, true)}</bdi></dd>
            </div>
          </dl>
          {entity.calendar ? <DutyCalendarSummary calendar={entity.calendar} /> : <p className="form-note">This shift uses absolute start/end times.</p>}
          {entity.active_from && <p className="form-note">Incoming duty activates <bdi className="technical-value" dir="ltr">{dateLabel(entity.active_from, true)}</bdi>.</p>}
          {entity.active_until && <p className="form-note">This duty ends at the reviewed handoff: <bdi className="technical-value" dir="ltr">{dateLabel(entity.active_until, true)}</bdi>.</p>}
          <p className="form-note">Missing or overlapping coverage is held for review. A delivery attempt remains bound to its original duty shift.</p>
          {entity.replacement_review && <OncallReplacementPanel entity={entity} base={`/api/v1/workspaces/${data.workspace_id}`} refreshKey={String(data.oncall_schedules.find((row) => row.id === entity.replaces_id)?.version || "")} canApprove={canConfigure && canWrite} actorId={actorId} busy={busy} onApprove={(body) => onAction(entity, "approve", body)} />}
        </section>
      )}
      {kind === "notification_routes" && (
        <section className="detail-section">
          <h3>Escalation contract</h3>
          <dl className="detail-facts">
            <div>
              <dt>Primary gateway route</dt>
              <dd>{value(entity, "primary_route")}</dd>
            </div>
            <div>
              <dt>Fallback gateway route</dt>
              <dd>{value(entity, "fallback_route")}</dd>
            </div>
            <div>
              <dt>Human acknowledgement</dt>
              <dd>{value(entity, "ack_timeout_seconds")} seconds</dd>
            </div>
          </dl>
          <p className="form-note">
            Gateway acceptance and human acknowledgement remain separate.
            Retries preserve the original deadline.
          </p>
        </section>
      )}
      {kind === "policies" && (
        <section className="detail-section">
          <h3>Immutable classification rule</h3>
          <dl className="detail-facts">
            <div>
              <dt>Rule revision</dt>
              <dd>{value(entity, "policy_revision")}</dd>
            </div>
            <div>
              <dt>Exact condition</dt>
              <dd>{entity.condition_key}</dd>
            </div>
            <div>
              <dt>Classified severity</dt>
              <dd>{entity.severity}</dd>
            </div>
            <div>
              <dt>Starts</dt>
              <dd><bdi className="technical-value" dir="ltr">{dateLabel(entity.starts_at, true)}</bdi></dd>
            </div>
            <div>
              <dt>Ends</dt>
              <dd><bdi className="technical-value" dir="ltr">{dateLabel(entity.ends_at, true)}</bdi></dd>
            </div>
          </dl>
          <p className="form-note">
            The monitoring source severity remains evidence. Classification
            changes no observed state or maintenance routing.
          </p>
          {entity.preview && (
            <>
              <h3>Preview evidence</h3>
              <p>
                {entity.preview.matching_alerts} matching records ·{" "}
                {entity.preview.severity_changes} severity changes ·{" "}
                <bdi className="technical-value" dir="ltr">{dateLabel(entity.preview.generated_at, true)}</bdi>
              </p>
              {(entity.preview.truncated ||
                entity.preview.source_severity_missing > 0) && (
                <p className="form-error">
                  This sample is incomplete. Approval and activation are held.
                </p>
              )}
              <dl className="detail-facts">
                {Object.entries(entity.preview.diff).map(([key, diff]) => (
                  <div key={key}>
                    <dt>{key.replaceAll("_", " ")}</dt>
                    <dd>
                      {diff.before || "Unset"} → {diff.after}
                    </dd>
                  </div>
                ))}
              </dl>
              <p className="form-note">{entity.preview.limitation}</p>
            </>
          )}
        </section>
      )}
      {kind === "notifications" && (
        <section className="detail-section">
          <h3>Response deadline</h3>
          <dl className="detail-facts">
            <div>
              <dt>Recipient</dt>
              <dd>
                {value(entity, "recipient_name") || "Coverage not configured"}
              </dd>
            </div>
            <div>
              <dt>Channel / stage</dt>
              <dd>
                {value(entity, "channel")} / {value(entity, "stage")}
              </dd>
            </div>
            <div>
              <dt>Original deadline</dt>
              <dd><bdi className="technical-value" dir="ltr">{dateLabel(value(entity, "ack_deadline_at"), true)}</bdi></dd>
            </div>
            <div>
              <dt>Delivery evidence</dt>
              <dd>{value(entity, "delivery_state") || "Not confirmed"}</dd>
            </div>
            <div>
              <dt>Routing</dt>
              <dd>
                {value(entity, "routing_status").replaceAll("_", " ") ||
                  "Unconfigured"}
              </dd>
            </div>
          </dl>
        </section>
      )}
      {kind === "notifications" && <PagingReconciliationPanel entity={entity} actorId={actorId} canEngineer={canEngineer && data.workspace_state === "active"} canApprove={canConfigure && data.workspace_state === "active"} busy={busy} onAction={onAction} />}
      {kind === "handovers" &&
        !!entity.snapshot?.incident_workstreams?.length && (
          <section className="detail-section">
            <h3>Commitments frozen at handover</h3>
            <p className="measurement-copy">
              This evidence snapshot remains unchanged as the live workstreams
              progress.
            </p>
            {entity.snapshot.incident_workstreams.map((task) => (
              <article className="workstream-card" key={task.id}>
                <strong>{task.name}</strong>
                <Badge
                  text={`${value(task, "kind")} · ${task.state}`}
                  tone="neutral"
                />
                <p>{value(task, "objective")}</p>
                <small>
                  {value(task, "lead_name")} · due{" "}
                  <bdi className="technical-value" dir="ltr">{dateLabel(value(task, "due_at"), true)}</bdi>
                </small>
              </article>
            ))}
          </section>
        )}
      {kind === "handovers" && !!entity.snapshot?.problems?.length && <section className="detail-section"><h3>Problem investigations frozen at handover</h3><p className="measurement-copy">Accountability and commitments as recorded by the outgoing shift.</p>{entity.snapshot.problems.map((investigation) => <article className="problem-evidence" key={investigation.id}><strong>{investigation.summary}</strong><p>{investigation.owner} · {investigation.state} · due <bdi className="technical-value" dir="ltr">{dateLabel(value(investigation,"due_at"),true)}</bdi></p><p>{value(investigation,"action_plan")}</p></article>)}{entity.snapshot.problem_tasks?.map((task) => <article className="problem-evidence" key={task.id}><strong>{task.name}</strong><p>{task.owner} · {task.state} · due <bdi className="technical-value" dir="ltr">{dateLabel(value(task,"due_at"),true)}</bdi></p><p>{value(task,"objective")}</p><p>Validation: {value(task,"validation_criteria")}</p></article>)}</section>}
      {kind === "incidents" && <section id="incident-validation" tabIndex={-1} className="detail-section" aria-label="Recorded recovery and closure evidence">
        <h3>Recorded recovery and closure evidence</h3>
        <p className="form-note">Operator validation and decision records. Review their scope and remaining risk before advancing the incident.</p>
        <h4>{["resolved", "closed"].includes(entity.state || "") ? "Recovery validation" : "Previous recovery validation"}</h4>
        <p className="pre-wrap">{value(entity, "restoration_evidence") || (value(entity, "restoration_audience") === "restricted" ? "Recovery validation is restricted to authorized reviewers." : "No recovery validation recorded.")}</p>
        {!!value(entity, "restored_at") && <small>Recorded <bdi className="technical-value" dir="ltr">{dateLabel(value(entity, "restored_at"), true)}</bdi></small>}
        <h4>{entity.state === "closed" ? "Closure decision" : "Previous closure decision"}</h4>
        <p className="pre-wrap">{value(entity, "resolution_summary") || (value(entity, "resolution_audience") === "restricted" ? "Closure decision is restricted to authorized reviewers." : "No closure decision recorded.")}</p>
        {!!value(entity, "closed_at") && <small>Recorded <bdi className="technical-value" dir="ltr">{dateLabel(value(entity, "closed_at"), true)}</bdi></small>}
      </section>}
      {entity.timeline && (
        <section className="detail-section">
          <h3>Response timeline</h3>
          <div className="timeline">
            {entity.timeline.map((entry, index) => (
              <div key={index}>
                <span className="timeline-dot" />
                <span className="timeline-category">{entry.body ? "Operator note" : entry.evidence ? "Operator validation / decision" : "Recorded operational action"}</span>
                <strong>{entry.action || entry.body}</strong>
                <small>
                  {entry.author} · <bdi className="technical-value" dir="ltr">{dateLabel(entry.at)}</bdi>
                </small>
                {entry.evidence && <p>{entry.evidence}</p>}
              </div>
            ))}
          </div>
        </section>
      )}
      <div className="detail-actions">
        {kind === "incidents" && canWrite && next && (
          <>
            <label>
              Validation / decision evidence
              <textarea
                value={evidence}
                onChange={(event) => setEvidence(event.target.value)}
                placeholder="Record validation, restoration, or closure evidence."
                rows={3}
              />
            </label>
            {groupReview?.grouped && ["resolved", "closed"].includes(next) && <label>Grouped-signal restoration validation<textarea value={groupValidation} onChange={(event) => setGroupValidation(event.target.value)} rows={3} placeholder="Explain restoration validation for every grouped signal, including remaining firing conditions." /></label>}
            <button
              className="button primary"
              disabled={
                busy ||
                (["resolved", "closed"].includes(next) && (!groupReview || groupReview.incident_version !== entity.version || (groupReview.grouped && !groupValidation.trim()))) ||
                (next === "closed" && entity.major?.active === true) ||
                ((["resolved", "closed"].includes(next) || (next === "investigating" && ["resolved", "closed"].includes(entity.state || ""))) && !evidence.trim())
              }
              onClick={() =>
                void onAction(entity, "transition", { state: next, evidence, ...(groupReview?.grouped ? { group_validation: groupValidation, group_review_hash: groupReview.group_review_hash } : {}) })
              }
            >
              <Icon name="arrow" />
              {next === "investigating"
                ? ["resolved", "closed"].includes(entity.state || "") ? "Reopen investigation" : "Start investigation"
                : next === "monitoring"
                  ? "Move to validation"
                  : next === "resolved"
                    ? "Validate & resolve"
                    : "Close incident"}
            </button>
            {next === "closed" && entity.major?.active && (
              <p className="form-note">
                Stand down major command and schedule its review before closing
                this incident.
              </p>
            )}
          </>
        )}
        {kind === "incidents" && canWrite && (
          <>
            <label>
              Response note
              <textarea
                value={note}
                onChange={(event) => setNote(event.target.value)}
                rows={3}
                maxLength={16000}
                placeholder="Record observations and operational decisions."
              />
            </label>
            <label>
              Audience
              <select
                value={audience}
                onChange={(event) => setAudience(event.target.value)}
              >
                <option value="operational">Operational workspace</option>
                {canConfigure && (
                  <option value="restricted">
                    Restricted to leads and administrators
                  </option>
                )}
              </select>
            </label>
            <button
              className="button"
              disabled={busy || !note.trim()}
              onClick={() => {
                void onAction(entity, "note", { body: note, audience }).then(
                  (saved) => {
                    if (saved) setNote("");
                  },
                );
              }}
            >
              Add response note
            </button>
          </>
        )}
        {["maintenance", "oncall_schedules", "notification_routes"].includes(
          kind,
        ) &&
          canWrite && (
            <>
              {!(kind === "oncall_schedules" && entity.replacement_review) && <button
                className="button primary"
                disabled={
                  busy ||
                  !canConfigure ||
                  entity.requester_id === actorId ||
                  entity.state !== "requested"
                }
                onClick={() => void onAction(entity, "approve")}
              >
                <Icon name="check" />
                Approve{" "}
                {kind === "maintenance"
                  ? "maintenance"
                  : kind === "oncall_schedules"
                    ? "on-call shift"
                    : "paging route"}
              </button>}
              <button
                className="button"
                disabled={
                  busy ||
                  entity.state === "cancelled" ||
                  (kind !== "maintenance" && !canConfigure)
                }
                onClick={() => void onAction(entity, "cancel")}
              >
                Cancel {kind === "maintenance" ? "window" : "request"}
              </button>
              {kind === "oncall_schedules" && canConfigure && <button type="button" className="button" disabled={busy || entity.state !== "approved" || Boolean(entity.active_until || entity.replaced_by_id)} onClick={() => onDutyReplacement(entity)}>Plan reviewed replacement</button>}
              <p className="form-note">
                Approval requires a different authorized person.
              </p>
            </>
          )}
        {kind === "handovers" && canWrite && (
          <button
            className="button primary"
            disabled={busy || entity.state === "accepted"}
            onClick={() => void onAction(entity, "accept")}
          >
            <Icon name="handover" />
            Accept incoming handover
          </button>
        )}
        {kind === "notifications" && canWrite && (
          <>
            <p className="form-note">
              {entity.last_error ||
                "Gateway delivery and human acknowledgement are recorded separately."}
            </p>
            <button
              className="button"
              disabled={busy || entity.ack_state === "acknowledged"}
              onClick={() => void onAction(entity, "acknowledge")}
            >
              Record human acknowledgement
            </button>
          </>
        )}
        {kind === "policies" && canEngineer && (
          <>
            <button
              className="button"
              disabled={busy || entity.state === "retired"}
              onClick={() => void onAction(entity, "preview")}
            >
              <Icon name="search" />
              Preview current records
            </button>
            <button
              className="button primary"
              disabled={
                busy ||
                !canConfigure ||
                entity.requester_id === actorId ||
                entity.state !== "draft" ||
                !entity.preview ||
                entity.preview.truncated ||
                entity.preview.source_severity_missing > 0
              }
              onClick={() => void onAction(entity, "approve")}
            >
              <Icon name="check" />
              Approve definition
            </button>
            <button
              className="button primary"
              disabled={busy || !canConfigure || entity.state !== "approved"}
              onClick={() => void onAction(entity, "activate")}
            >
              <Icon name="pulse" />
              Activate within its interval
            </button>
            <button
              className="button"
              disabled={busy}
              onClick={() => onPolicyRevision(entity)}
            >
              Draft a new revision
            </button>
            {canConfigure && (
              <>
                <label>
                  Retirement reason
                  <textarea
                    rows={3}
                    value={evidence}
                    onChange={(event) => setEvidence(event.target.value)}
                    maxLength={16000}
                    placeholder="Record why this definition is being retired."
                  />
                </label>
                <button
                  className="button"
                  disabled={
                    busy || !evidence.trim() || entity.state === "retired"
                  }
                  onClick={() =>
                    void onAction(entity, "retire", { reason: evidence })
                  }
                >
                  Retire definition
                </button>
              </>
            )}
            <p className="form-note">
              A different lead or administrator approves. Preview evidence must
              be complete, unchanged, and at most 30 minutes old when approved
              or activated. Refreshing an approved preview requires approval
              again.
            </p>
          </>
        )}
        {kind === "connectors" && canConfigure && (
          <>
            <button
              className="button"
              disabled={busy}
              onClick={() => void onAction(entity, "rotate-credential")}
            >
              Rotate credential
            </button>
            <p className="form-note">
              Rotation immediately revokes the previous credential.
            </p>
            <button
              className="button"
              disabled={busy || entity.state === "disabled"}
              onClick={() => void onAction(entity, "disable")}
            >
              Disable integration
            </button>
          </>
        )}
        {kind === "quarantine" && canEngineer && (
          <>
            <label>
              Reconciliation reason
              <textarea
                value={evidence}
                onChange={(event) => setEvidence(event.target.value)}
                rows={3}
                maxLength={16000}
                placeholder="Record the corrected mapping and upstream reconciliation."
              />
            </label>
            <button
              className="button primary"
              disabled={busy || !evidence.trim()}
              onClick={() =>
                void onAction(entity, "replay", { reason: evidence })
              }
            >
              Replay verified event
            </button>
            <p className="form-note">
              Replay requires a known asset, proven source ordering, and a valid
              source clock.
            </p>
          </>
        )}
        {kind === "assets" && data.training_data && canEngineer && (
          <>
            <span className="eyebrow">Training controls</span>
            <button
              className="button"
              disabled={busy}
              onClick={() =>
                void onAction(entity, "simulate", {
                  state: entity.state === "down" ? "recovered" : "firing",
                })
              }
            >
              <Icon name="pulse" />
              {entity.state === "down"
                ? "Send training recovery"
                : "Send training failure"}
            </button>
          </>
        )}
      </div>
      <footer className="detail-footer">
        <Icon name="shield" width="13" />
        Changes retain actor, version, and evidence.
      </footer>
    </div>
  );
}
function PlatformPanel({ state }: { state: Record<string, unknown> | null }) {
  if (!state)
    return (
      <Empty
        title="Reading platform state"
        detail="Checking local application dependencies."
      />
    );
  const cards = [
    ["database", "Operational database", "Durable operational state"],
    ["auth_mode", "Identity profile", "Local sign-in configuration"],
    ["worker_enabled", "Event processing", "Receipt-to-alert worker"],
    ["paging", "Local paging", "Approved gateway configuration"],
    ["backup", "Backup readiness", "Recovery job configuration"],
    ["ha", "High availability", "Measured failover evidence"],
  ];
  const workers = (state.workers || {}) as Record<string, unknown>;
  return (
    <section className="platform-grid">
      {cards.map(([key, name, detail]) => (
        <div className="platform-card" key={key}>
          <Icon
            name={
              key === "database"
                ? "server"
                : key === "auth_mode"
                  ? "lock"
                  : "pulse"
            }
          />
          <h2>{name}</h2>
          <Badge
            text={state[key] == null ? "Unknown" : String(state[key]).replaceAll("_", " ")}
            tone={
              state[key] === "ready" || state[key] === true
                ? "healthy"
                : "neutral"
            }
          />
          <p>{detail}</p>
        </div>
      ))}
      {[
        [
          "pending_event_jobs",
          "Accepted backlog",
          "Pending or leased work, including inactive workspaces",
        ],
        [
          "oldest_accepted_job_age_seconds",
          "Oldest admission · seconds",
          "Original acceptance age, preserved across lease changes",
        ],
        [
          "overdue_publication_jobs",
          "Overdue accepted work",
          "Still pending more than five seconds; publication SLI remains unqualified",
        ],
        [
          "paused_event_jobs",
          "Paused backlog",
          "Retained accepted work in inactive workspaces",
        ],
        [
          "event_workers",
          "Event worker heartbeats",
          "Recent scan heartbeat within 30 seconds",
        ],
        [
          "paging_workers",
          "Paging worker heartbeats",
          "Scan liveness; delivery qualification is separate",
        ],
        ["coverage_workers","Coverage worker heartbeats","Recent detector scan heartbeat within 30 seconds"],
        ["coverage_due_assets","Coverage evaluations due","Active scheduled assets waiting for evaluation"],
        ["oldest_coverage_due_age_seconds","Coverage evaluation lag · seconds","Age of the oldest active evaluation deadline"],
        ["coverage_paused_assets","Paused coverage schedules","Retained detector work in inactive workspaces"],
      ].map(([key, name, detail]) => (
        <div className="platform-card" key={key}>
          <Icon name="pulse" />
          <h2>{name}</h2>
          <strong className="platform-measurement">
            {state.workers_measurement === "unavailable" || workers[key] == null
              ? "Unknown"
              : typeof workers[key] === "number"
                ? (workers[key] as number).toLocaleString(undefined, {
                    maximumFractionDigits: 1,
                  })
                : String(workers[key])}
          </strong>
          <p>{detail}</p>
        </div>
      ))}
    </section>
  );
}

function Modal({
  title,
  onClose,
  children,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const origin = useRef<HTMLElement | null>(null);
  useEffect(() => {
    const element = dialog.current;
    const opening = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    if (!origin.current && opening && !element?.contains(opening)) origin.current = opening;
    element?.showModal();
    const firstControl = element?.querySelector<HTMLElement>("input, select, textarea, button:not([aria-label='Close dialog'])");
    firstControl?.focus();
    return () => {
      element?.close();
      const target = origin.current;
      requestAnimationFrame(() => {
        if (target?.isConnected && !document.querySelector("dialog[open]")) target.focus();
      });
    };
  }, []);
  return (
    <dialog
      ref={dialog}
      className="modal"
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      onClick={(event) => {
        if (event.target === dialog.current) onClose();
      }}
    >
      <header>
        <h2 id={titleId}>{title}</h2>
        <button
          className="icon-button"
          aria-label="Close dialog"
          onClick={onClose}
        >
          <Icon name="close" />
        </button>
      </header>
      {children}
    </dialog>
  );
}
function CreateDialog({
  dialog,
  data,
  allowedSites,
  csrf,
  busy,
  onClose,
  onSubmit,
}: {
  dialog: NonNullable<Dialog>;
  data: Snapshot;
  allowedSites: string[];
  csrf: string;
  busy: boolean;
  onClose: () => void;
  onSubmit: (body: Record<string, string>) => Promise<Entity>;
}) {
  const [error, setError] = useState("");
  const [template,setTemplate] = useState<Entity | null>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const [credential, setCredential] = useState("");
  const [weeklyDuty, setWeeklyDuty] = useState(Boolean(dialog.values?.recurrence_json));
  const [calendarReady, setCalendarReady] = useState(false);
  const coordination = [
    "oncall_schedules",
    "notification_routes",
    "policies",
    "problems",
  ].includes(dialog.kind);
  const [dutySite, setDutySite] = useState(
    dialog.values?.site || allowedSites[0] || "",
  );
  const [members, setMembers] = useState<{ id: string; name: string; role?: string }[]>([]);
  const [memberLoading, setMemberLoading] = useState(false);
  const [primaryMember, setPrimaryMember] = useState("");
  const [secondaryMember, setSecondaryMember] = useState("");
  useEffect(() => {
    if (dialog.kind !== "oncall_schedules" && dialog.kind !== "problems") return;
    const abort = new AbortController();
    let closed = false;
    setMemberLoading(true);
    setMembers([]);
    setPrimaryMember("");
    setSecondaryMember("");
    const timer = setTimeout(() => {
      void request<{ items: { id: string; name: string; role?: string }[] }>(
        `/api/v1/workspaces/${data.workspace_id}/${dialog.kind === "problems" ? "catalog-members" : "oncall-members"}?site=${encodeURIComponent(dutySite)}`,
        { signal: abort.signal },
      )
        .then((result) => {
          if (!closed) {
            setMembers(result.items);
            const primary = dialog.values?.primary_id || "";
            const secondary = dialog.values?.secondary_id || "";
            setPrimaryMember(result.items.some((member) => member.id === primary) ? primary : "");
            setSecondaryMember(primary !== secondary && result.items.some((member) => member.id === secondary) ? secondary : "");
          }
        })
        .catch((error) => {
          if (!closed && error.name !== "AbortError") setError(error.message);
        })
        .finally(() => {
          if (!closed) setMemberLoading(false);
        });
    }, 180);
    return () => {
      closed = true;
      clearTimeout(timer);
      abort.abort();
    };
  }, [data.workspace_id, dialog.kind, dutySite, dialog.values?.primary_id, dialog.values?.secondary_id]);
  const recipes: Record<string, string[]> = {
    assets: [
      "name",
      "source_id",
      "connector_id",
      "ip",
      "type",
      "site",
      "owner",
      "service",
    ],
    services: ["name", "owner", "criticality", "description", "site"],
    incidents: ["summary", "priority", "description", "site"],
    problems: ["summary", "site", "owner_id", "impact", "risk", "action_plan", "due_at"],
    maintenance: ["name", "asset_id", "starts_at", "ends_at", "reason"],
    handovers: ["name", "summary", "incoming", "site"],
    runbooks: ["name", "summary", "content", "risk", "site"],
    connectors: ["name", "kind", "site"],
    oncall_schedules: [
      "name",
      "site",
      "primary_id",
      "secondary_id",
      "starts_at",
      "ends_at",
      "reason",
    ],
    notification_routes: [
      "name",
      "site",
      "primary_route",
      "fallback_route",
      "ack_timeout_seconds",
      "starts_at",
      "ends_at",
      "reason",
    ],
    policies: [
      "name",
      "connector_id",
      "site",
      "condition_key",
      "severity",
      "starts_at",
      "ends_at",
      "reason",
    ],
  };
  const labels: Record<string, string> = {
    owner_id: "Accountable investigation engineer",
    impact: "Observed service impact",
    action_plan: "Investigation and corrective plan",
    due_at: "Target due (local time)",
    condition_key: "Exact monitoring condition identity",
    severity: "Classified severity",
    primary_id: "Primary responder",
    secondary_id: "Secondary responder",
    primary_route: "Primary gateway route reference",
    fallback_route: "Fallback gateway route reference",
    ack_timeout_seconds: "Acknowledgement deadline (seconds)",
    source_id: "Upstream asset identity",
    connector_id: "Monitoring source",
    ip: "Management IP address",
    asset_id: "Asset in scope",
    starts_at: "Starts at (local time)",
    ends_at: "Ends at (local time)",
    name: "Name",
    summary: "Summary",
    content: "Runbook content",
    type: "Device type",
    owner: "Accountable owner",
    service: "Service context",
    criticality: "Criticality",
    priority: "Incident priority",
    reason: "Change reason / validation plan",
    incoming: "Incoming operator",
    risk: "Action risk",
    kind: "Integration type",
    site: "Site",
    description: "Description",
  };
  const optional = new Set([
    "ip",
    "service",
    "description",
    "summary",
    "incoming",
  ]);
  if (coordination && allowedSites.length === 0) optional.add("site");
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (dialog.kind === "oncall_schedules" && weeklyDuty && !calendarReady) {
      setError("Review a valid calendar preview before saving.");
      return;
    }
    const body = Object.fromEntries(
      new FormData(event.currentTarget).entries(),
    ) as Record<string, string>;
    if (dialog.values?.alert_id) body.alert_id = dialog.values.alert_id;
    if (dialog.values?.base_policy_id)
      body.base_policy_id = dialog.values.base_policy_id;
    if (dialog.kind === "oncall_schedules" && dialog.values?.replaces_id) {
      body.replaces_id = dialog.values.replaces_id;
      body.replaces_version = dialog.values.replaces_version;
    }
    for (const key of ["starts_at", "ends_at", "due_at", "cutover_at"])
      if (body[key]) body[key] = new Date(body[key]).toISOString();
    try {
      const result = await onSubmit(body);
      if (result.credential_token) setCredential(result.credential_token);
    } catch (error) {
      setError((error as Error).message);
    }
  }
  const sites = [...new Set(data.assets.map((row) => row.site || ""))].filter(
    Boolean,
  );
  return (
    <Modal
      title={
        credential
          ? "Integration credential"
          : dialog.values?.replaces_id ? "Plan on-call replacement" : createLabels[dialog.kind] || "Create record"
      }
      onClose={onClose}
    >
      {credential ? (
        <>
          <p className="form-note">
            This credential is shown once. Store it in your approved local
            secrets system.
          </p>
          <pre className="credential-block">{credential}</pre>
          <button
            className="button primary"
            onClick={() => {
              void navigator.clipboard.writeText(credential);
            }}
          >
            <Icon name="copy" />
            Copy credential
          </button>
        </>
      ) : (
        <form ref={formRef} onSubmit={submit} className="resource-form">
 {dialog.kind === "incidents" && <IncidentTemplatePicker base={`/api/v1/workspaces/${data.workspace_id}`} onPick={(preset)=>{ setTemplate(preset); if (preset && formRef.current) for (const [key,value] of Object.entries({summary:preset.summary,priority:preset.priority,description:preset.content,site:preset.site})) { const input=formRef.current.elements.namedItem(key) as HTMLInputElement | HTMLSelectElement | null;if(input) input.value=String(value || ""); } }} />}
 {template && <><input type="hidden" name="template_id" value={template.id} /><input type="hidden" name="template_version" value={template.version} /><p className="form-note">Using reviewed template v{template.version}. Confirm the summary and priority against this incident; the template site stays fixed.</p></>}
          {dialog.kind === "oncall_schedules" && dialog.values?.replaces_id && <><p className="form-note">The existing duty stays active while this replacement is reviewed. A different approver commits the handoff and explicitly reviews any lost duty periods.</p><label>Scheduled handoff<input type="datetime-local" name="cutover_at" required defaultValue={dialog.values.cutover_at} /></label></>}
          {dialog.kind === "oncall_schedules" && <label>Coverage pattern<select value={weeklyDuty ? "weekly" : "absolute"} onChange={(event) => { setWeeklyDuty(event.target.value === "weekly"); setCalendarReady(false); }}><option value="absolute">One shift</option><option value="weekly">Recurring weekly duty</option></select></label>}
          {dialog.values?.base_policy_id && (
            <p className="form-note">
              This creates a new immutable revision. Keep its source, site, and
              condition unchanged.
            </p>
          )}
          {(recipes[dialog.kind] || []).map((key) => {
            if (dialog.kind === "oncall_schedules" && weeklyDuty && (key === "starts_at" || key === "ends_at")) return null;
            let options: string[] | undefined;
            if (key === "site" && sites.length) options = sites;
            if (key === "priority") options = ["P1", "P2", "P3", "P4"];
            if (key === "severity")
              options = ["critical", "major", "warning", "info"];
            if (key === "type")
              options = [
                "Router",
                "Switch",
                "Firewall",
                "Server",
                "Storage",
                "Wireless",
                "Other",
              ];
            if (key === "risk" && dialog.kind !== "problems")
              options = [
                "Read-only guidance",
                "Reversible action",
                "Service-impacting action",
              ];
            if (key === "kind")
              options = data.training_data ? ["telegraf", "lab"] : ["telegraf"];
            if (key === "criticality")
              options = ["critical", "high", "medium", "low"];
            return (
              <label key={key}>
                {labels[key] || key}
                {key === "site" && coordination ? (
                  <>
                    <input
                      name="site"
                      list="coordination-sites"
                      value={dutySite}
                      readOnly={Boolean(dialog.values?.replaces_id)}
                      onChange={(event) => setDutySite(event.target.value)}
                      required={allowedSites.length > 0}
                      placeholder={
                        allowedSites.length
                          ? "Choose an assigned site"
                          : "Blank covers the entire workspace"
                      }
                      maxLength={256}
                    />
                    <datalist id="coordination-sites">
                      {(allowedSites.length ? allowedSites : sites).map(
                        (site) => (
                          <option key={site} value={site} />
                        ),
                      )}
                    </datalist>
                  </>
                ) : key === "owner_id" ? (<select name={key} required disabled={memberLoading}><option value="">{memberLoading ? "Reading eligible engineers…" : "Select accountable engineer"}</option>{members.filter((member) => ["engineer","lead","admin"].includes(member.role || "")).map((member) => <option key={member.id} value={member.id}>{member.name} · {member.role}</option>)}</select>) : key === "primary_id" || key === "secondary_id" ? (
                  <select
                    name={key}
                    required
                    value={
                      key === "primary_id" ? primaryMember : secondaryMember
                    }
                    onChange={(event) => {
                      if (key === "primary_id")
                        setPrimaryMember(event.target.value);
                      else setSecondaryMember(event.target.value);
                    }}
                    disabled={memberLoading}
                  >
                    <option value="" disabled>
                      {memberLoading
                        ? "Reading eligible responders…"
                        : "Select an enrolled responder"}
                    </option>
                    {members.map((member) => (
                      <option
                        key={member.id}
                        value={member.id}
                        disabled={
                          member.id ===
                          (key === "primary_id"
                            ? secondaryMember
                            : primaryMember)
                        }
                      >
                        {member.name}
                      </option>
                    ))}
                  </select>
                ) : key === "ack_timeout_seconds" ? (
                  <input
                    name={key}
                    type="number"
                    min={30}
                    max={3600}
                    defaultValue={300}
                    required
                  />
                ) : key === "asset_id" || key === "connector_id" ? (
                  <select
                    name={key}
                    required
                    defaultValue={dialog.values?.[key] || ""}
                  >
                    <option value="" disabled>
                      Select {key === "asset_id" ? "asset" : "source"}
                    </option>
                    {(key === "asset_id" ? data.assets : data.connectors).map(
                      (row) => (
                        <option key={row.id} value={row.id}>
                          {row.name}
                        </option>
                      ),
                    )}
                  </select>
                ) : options ? (
                  <select
                    name={key}
                    defaultValue={dialog.values?.[key] || options[0]}
                    required={!optional.has(key)}
                  >
                    {options.map((option) => (
                      <option key={option}>{option}</option>
                    ))}
                  </select>
                ) : ["description", "reason", "content", "summary", "impact", "action_plan", "risk"].includes(
                    key,
                  ) ? (
                  <textarea
                    name={key}
                    rows={key === "content" ? 7 : 3}
                    defaultValue={dialog.values?.[key]}
                    required={
                      !optional.has(key) ||
                      dialog.kind === "incidents" ||
                      dialog.kind === "handovers" || dialog.kind === "problems"
                    }
                    maxLength={16000}
                  />
                ) : (
                  <input
                    name={key}
                    data-technical={["ip", "source_id", "condition_key", "endpoint", "url"].includes(key) || undefined}
                    type={key.endsWith("_at") ? "datetime-local" : "text"}
                    defaultValue={dialog.values?.[key]}
                    required={!optional.has(key)}
                    maxLength={1024}
                  />
                )}
              </label>
            );
          })}
          {dialog.kind === "oncall_schedules" && weeklyDuty && <WeeklyDutyEditor base={`/api/v1/workspaces/${data.workspace_id}`} csrf={csrf} site={dutySite} onReady={setCalendarReady} initialRuleJSON={dialog.values?.recurrence_json} />}
          {dialog.kind === "oncall_schedules" &&
            !memberLoading &&
            members.length < 2 && (
              <p className="form-note">
                Enroll two eligible responders for this workspace/site before
                creating coverage.
              </p>
            )}
          {error && (
            <div className="form-error" role="alert">
              {error}
            </div>
          )}
          <div className="form-note">
            <Icon name="shield" />
            The record is saved to this workspace and audited.
          </div>
          <footer>
            <button type="button" className="button" onClick={onClose}>
              Cancel
            </button>
            <button
              className="button primary"
              disabled={
                busy ||
                (dialog.kind === "problems" && (memberLoading || !members.some((member) => ["engineer", "lead", "admin"].includes(member.role || "")))) ||
                (dialog.kind === "oncall_schedules" &&
                  (memberLoading || members.length < 2 || (weeklyDuty && !calendarReady)))
              }
            >
              {busy ? "Saving…" : "Create record"}
              <Icon name="arrow" />
            </button>
          </footer>
        </form>
      )}
    </Modal>
  );
}
