<script lang="ts">
  import { onMount, onDestroy, tick } from "svelte";
  import { APIError, formatTime, request, type AuthConfig, type Entity, type Snapshot, type User } from "./api";
  import { routeFor } from "./routes";
  import SidebarNavigation from "./SidebarNavigation.svelte";
  import StatusNotice from "./StatusNotice.svelte";
  import ReadState from "./ReadState.svelte";
  import ShellToolbar from "./ShellToolbar.svelte";
  import DashboardsWorkspace from "./DashboardsWorkspace.svelte";
  import CommandWorkspace from "./CommandWorkspace.svelte";
  import DetectionRules from "./DetectionRules.svelte";
  import AnomalyDetectors from "./AnomalyDetectors.svelte";
  import LogExplorer from "./LogExplorer.svelte";
  import P0Workspaces from "./P0Workspaces.svelte";
  import InvestigationDrawer from "./InvestigationDrawer.svelte";
  import LogIntelligence from "./LogIntelligence.svelte";
  import AlertQueue from "./AlertQueue.svelte";
  import IncidentWorkspace from "./IncidentWorkspace.svelte";
  import AssetWorkspace from "./AssetWorkspace.svelte";
  import OperationsWorkspace from "./OperationsWorkspace.svelte";
  import DutyWorkspace from "./DutyWorkspace.svelte";
  import ChangeWorkspace from "./ChangeWorkspace.svelte";
  import MaturityWorkspace from "./MaturityWorkspace.svelte";
  import PageNavigation from "./PageNavigation.svelte";
  import { parseEntityPage } from "./entityPages";

  let config = $state.raw<AuthConfig | null>(null);
  let user = $state.raw<User | null>(null);
  let bootError = $state("");
  let loginError = $state("");
  let loginPending = $state(false);
  let username = $state("");
  let password = $state("");
  let theme = $state<"dark" | "light">("dark");
  let activeRoute = $state("overview");
  let workspace = $state("");
  let snapshot = $state.raw<Snapshot | null>(null);
  let rows = $state.raw<Entity[]>([]);
  let collectionCursor = $state(""), collectionNext = $state(""), collectionQuery = $state(""), collectionSearch = $state("");
  let collectionHistory = $state.raw<string[]>([]);
  let collectionPending = $state(false), collectionError = $state("");
  let collectionRead: AbortController | undefined;
  let collectionAttempt = { cursor: "", history: [] as string[], query: "" };
  let loading = $state(false);
  let loadError = $state("");
  let selected = $state.raw<Entity | null>(null);
  let navOpen = $state(false);
  let navCollapsed = $state(false);
  let sessionError = $state("");
  let preferenceError = $state("");
  let lastLoaded = $state("");
  let routeRead: AbortController | null = null;
  onDestroy(() => { routeRead?.abort(); collectionRead?.abort(); });

  let active = $derived(routeFor(activeRoute));
  let membership = $derived(user?.workspaces.find((item) => item.id === workspace) || null);
  let scopedWorkspaces = $derived(user?.workspaces.filter((item) => item.state === "active" || ["admin", "lead", "auditor"].includes(item.role)) || []);
  let canWrite = $derived(!!membership && membership.state === "active" && !["viewer", "auditor"].includes(membership.role) && snapshot?.workspace_state === "active");

  onMount(() => {
    try { if (localStorage.getItem("aether-atlas:theme") === "light") theme = "light"; }
    catch { preferenceError = "Theme preference could not be loaded. Changes apply to this session."; }
    const onPop = () => { if (user) { workspace = initialWorkspace(user); syncScopeUrl(false); } navOpen = false; activeRoute = routeFor(new URL(location.href).searchParams.get("view") || "overview").id; loadRoute(); };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape" && navOpen) closeNavigation();
    };
    const onExpired = () => { routeRead?.abort(); collectionRead?.abort(); user = null; snapshot = null; rows = []; selected = null; password = ""; };
    window.addEventListener("atlas:session-expired", onExpired);
    window.addEventListener("popstate", onPop);
    window.addEventListener("keydown", onKey);
    bootstrap();
    return () => { window.removeEventListener("atlas:session-expired", onExpired); window.removeEventListener("popstate", onPop); window.removeEventListener("keydown", onKey); };
  });

  $effect(() => { document.documentElement.classList.toggle("theme-light", theme === "light"); });

  async function bootstrap() {
    try {
      config = await request<AuthConfig>("/api/v1/auth/config");
      try { user = await request<User>("/api/v1/me"); } catch (error) {
        if (!(error instanceof APIError) || error.status !== 401) throw error;
      }
      if (user) {
        workspace = initialWorkspace(user); syncScopeUrl(false);
        activeRoute = routeFor(new URL(location.href).searchParams.get("view") || "overview").id;
        await loadRoute();
      }
    } catch (error) { bootError = error instanceof Error ? error.message : "The application API did not respond."; }
  }

  async function login() {
    loginError = ""; loginPending = true;
    try { user = await request<User>("/auth/login", { method: "POST", body: { username, password } }); workspace = initialWorkspace(user); syncScopeUrl(false); activeRoute = routeFor(new URL(location.href).searchParams.get("view") || "overview").id; await loadRoute(); }
    catch (error) { loginError = error instanceof Error ? error.message : "Sign-in failed"; }
    finally { loginPending = false; password = ""; }
  }

  async function logout() {
    sessionError = "";
    try { await request("/auth/logout", { method: "POST", body: {}, csrf: user?.csrf_token }); }
    catch (error) {
      if (!(error instanceof APIError) || error.status !== 401) {
        sessionError = error instanceof Error ? error.message : "Sign-out could not be confirmed.";
        return;
      }
    }
    routeRead?.abort(); collectionRead?.abort(); user = null; snapshot = null; rows = []; selected = null;
  }

  async function loadRoute() {
    routeRead?.abort();
    collectionRead?.abort(); collectionPending = false; collectionError = "";
    collectionCursor = ""; collectionNext = ""; collectionHistory = []; collectionQuery = ""; collectionSearch = "";
    const controller = new AbortController(); routeRead = controller;
    if (!workspace || !user) { loading = false; return; }
    loading = true; loadError = ""; selected = null; rows = []; snapshot = null;
    const requestedWorkspace = workspace, actor = user.id;
    const target = routeFor(activeRoute);
    const base = `/api/v1/workspaces/${encodeURIComponent(requestedWorkspace)}`;
    try {
      const current = await request<Snapshot>(`${base}/snapshot`, { signal: controller.signal, cache: "no-store" });
      if (controller.signal.aborted || workspace !== requestedWorkspace || user?.id !== actor) return;
      if (current.workspace_id !== requestedWorkspace) throw new Error("Snapshot evidence belongs to another workspace.");
      snapshot = current;
      if (target.collection && ["incidents", "assets"].includes(target.id)) {
        const result = parseEntityPage(await request<unknown>(`${base}/${target.collection}?limit=100`, { signal: controller.signal, cache: "no-store" }));
        if (controller.signal.aborted || workspace !== requestedWorkspace || user?.id !== actor) return;
        rows = result.items;
        collectionNext = result.next_cursor;
      }
      lastLoaded = new Date().toISOString();
    } catch (error) {
      if (controller.signal.aborted || workspace !== requestedWorkspace || user?.id !== actor) return;
      if (error instanceof APIError && error.status === 401) { user = null; return; }
      loadError = error instanceof Error ? error.message : "The scoped read failed.";
      snapshot = null; rows = [];
    } finally { if (!controller.signal.aborted) loading = false; }
  }

  async function loadCollectionPage(cursor = "", history: string[] = [], query = collectionQuery) {
    if (!user || !["assets", "incidents"].includes(activeRoute)) return;
    collectionRead?.abort();
    const controller = new AbortController(); collectionRead = controller;
    const ws = workspace, actor = user.id, kind = activeRoute;
    const current = () => !controller.signal.aborted && collectionRead === controller && workspace === ws && user?.id === actor && activeRoute === kind;
    collectionAttempt = { cursor, history, query };
    collectionPending = true; collectionError = ""; selected = null;
    try {
      const params = new URLSearchParams({ limit: "100", ...(cursor ? { cursor } : {}), ...(query ? { q: query } : {}) });
      const page = parseEntityPage(await request<unknown>(`/api/v1/workspaces/${encodeURIComponent(ws)}/${kind}?${params}`, { signal: controller.signal, cache: "no-store" }), 100, cursor);
      if (!current()) return;
      rows = page.items; collectionCursor = cursor; collectionNext = page.next_cursor; collectionHistory = history;
      collectionQuery = query; collectionSearch = query;
    } catch (error) {
      if (current()) { rows = []; collectionError = error instanceof Error ? error.message : "The server page is unavailable."; }
    } finally { if (current()) collectionPending = false; }
  }

  function initialWorkspace(account: User) {
    const requested = new URL(location.href).searchParams.get("workspace");
    return account.workspaces.find(item => item.id === requested && (item.state === "active" || ["admin", "lead", "auditor"].includes(item.role)))?.id ||
      account.workspaces.find(item => item.state === "active")?.id ||
      account.workspaces.find(item => ["admin", "lead", "auditor"].includes(item.role))?.id || "";
  }

  function syncScopeUrl(push: boolean) {
    const url = new URL(location.href), previous = url.searchParams.get("workspace");
    if (previous && previous !== workspace) url.searchParams.delete("dashboard");
    if (workspace) url.searchParams.set("workspace", workspace); else url.searchParams.delete("workspace");
    if (push) history.pushState({}, "", url); else history.replaceState({}, "", url);
  }

  function closeNavigation() {
    if (!navOpen) return;
    navOpen = false;
    void tick().then(() => document.getElementById("navigation-toggle")?.focus());
  }

  function navigate(id: string) {
    activeRoute = routeFor(id).id; navOpen = false;
    const url = new URL(location.href); url.searchParams.delete("dashboard"); url.searchParams.delete("view"); if (workspace) url.searchParams.set("workspace", workspace); url.searchParams.set("view", activeRoute); history.pushState({}, "", url);
    loadRoute();
    void tick().then(() => { document.querySelector("main.content")?.scrollTo(0, 0); document.getElementById("page-title")?.focus({ preventScroll: true }); });
  }

  function chooseWorkspace(id: string) {
    if (!scopedWorkspaces.some(item => item.id === id)) return;
    workspace = id;
    syncScopeUrl(true);
    loadRoute();
  }

  function toggleTheme() {
    theme = theme === "dark" ? "light" : "dark";
    try { localStorage.setItem("aether-atlas:theme", theme); preferenceError = ""; }
    catch { preferenceError = "Theme preference could not be saved. Changes apply to this session."; }
  }

</script>

<svelte:head><title>AETHER ATLAS · Operational console</title><meta name="theme-color" content={theme === "dark" ? "#0B0F14" : "#f4f7fb"} /></svelte:head>

{#if bootError}
  <main class="boot"><div class="brand"><span class="brand-mark">⌁</span><span><strong>AETHER <em>ATLAS</em></strong><small>Operational intelligence</small></span></div><h1>Local service unavailable</h1><p>{bootError}</p><button class="button primary" onclick={() => location.reload()}>Retry connection</button></main>
{:else if !config}
  <main class="boot"><div class="brand"><span class="brand-mark">⌁</span><span><strong>AETHER <em>ATLAS</em></strong><small>Operational intelligence</small></span></div><div class="loading-line"></div><p>Connecting to your local installation…</p></main>
{:else if !user}
  <main class="login-page" class:light={theme === "light"}>
    <section class="login-card">
      <div class="login-top"><div class="brand"><span class="brand-mark">⌁</span><span><strong>AETHER <em>ATLAS</em></strong><small>Operational intelligence</small></span></div><button class="icon-button" aria-label="Toggle theme" onclick={toggleTheme}>{theme === "dark" ? "☼" : "◐"}</button></div>
      <p class="eyebrow">ON-PREMISES OPERATIONS PLATFORM</p><h1>See the signal.<br />Understand impact.<br /><span>Coordinate response.</span></h1><p class="login-copy">Infrastructure, security and incident response in one local control plane.</p>
      {#if config.mode === "oidc"}<a class="button primary wide" href={config.login_url}>Sign in with identity provider <span>→</span></a>{:else}<form onsubmit={(event) => { event.preventDefault(); void login(); }}><label>Local account<input bind:value={username} autocomplete="username" placeholder="operator@local" required /></label><label>Password<input bind:value={password} type="password" autocomplete="current-password" required /></label>{#if loginError}<div class="error" role="alert">{loginError}</div>{/if}<button class="button primary wide" disabled={loginPending}>{loginPending ? "Signing in…" : "Enter command center"}<span>→</span></button></form>{/if}
      <footer>◈ {config.mode === "oidc" ? "Federated OIDC" : "Local identity"} · Local data · Local control</footer>
    </section>
    <section class="login-art"><div class="art-grid"></div><div class="art-orbit"><div class="orbit-core">AETHER<br /><small>signal → context → response</small></div><span class="orbit-node n1">Infrastructure</span><span class="orbit-node n2">Detect</span><span class="orbit-node n3">Investigate</span><span class="orbit-node n4">Respond</span></div></section>
  </main>
{:else}
  <a class="skip-link" href="#main-content">Skip to content</a>
  <div class="app-shell" class:light={theme === "light"} class:rail-collapsed={navCollapsed}>
    <ShellToolbar {config} {user} {membership} {active} {snapshot} {loading} error={loadError} {navOpen} {theme} onToggleNavigation={() => navOpen = !navOpen} onToggleTheme={toggleTheme} onNavigate={navigate} onLogout={logout} />
    <div class="shell-body">
      {#key user.id}<SidebarNavigation actorId={user.id} {workspace} {membership} workspaces={scopedWorkspaces} {activeRoute} open={navOpen} collapsed={navCollapsed} onNavigate={navigate} onWorkspace={chooseWorkspace} onClose={closeNavigation} onCollapsed={(value) => navCollapsed = value} />{/key}
      <main id="main-content" class="content" tabindex="-1"><div class="content-head"><div><nav class="page-breadcrumb" aria-label="Breadcrumb"><ol><li>{membership?.name || "No workspace"}</li><li>{active.group}</li><li aria-current="page">{active.label}</li></ol></nav><h1 id="page-title" tabindex="-1">{active.label}</h1><p class="subtitle">{active.description}</p></div><div class="head-actions"><span class="as-of">{snapshot ? `Snapshot ${formatTime(snapshot.server_time)}` : "No snapshot"}</span><button class="button" onclick={loadRoute} disabled={loading}>↻ Refresh</button></div></div>
        {#if sessionError}<StatusNotice title="Sign-out unconfirmed" message={sessionError} tone="error" />{/if}
        {#if preferenceError}<StatusNotice message={preferenceError} tone="warning" />{/if}
        {#if loadError}<StatusNotice title="Scoped read unavailable" message={loadError} tone="error" onRetry={loadRoute} />{/if}
        {#key JSON.stringify([user.id, membership, activeRoute, lastLoaded])}
        {#if !loading && !loadError && membership && ["assets", "incidents"].includes(activeRoute)}
          <form class="workspace-toolbar" onsubmit={(event) => { event.preventDefault(); void loadCollectionPage("", [], collectionSearch); }}>
            <label>Search {activeRoute} on the server<input type="search" maxlength="256" aria-label={`Search ${activeRoute} on the server`} bind:value={collectionSearch} disabled={collectionPending} /></label>
            <button class="button" disabled={collectionPending}>Search all permitted records</button>
          </form>
          <PageNavigation label={activeRoute === "assets" ? "Asset inventory" : "Incident inventory"} page={collectionHistory.length + 1} previous={!!collectionHistory.length} next={!!collectionNext} disabled={collectionPending} onPrevious={() => loadCollectionPage(collectionHistory[collectionHistory.length - 1], collectionHistory.slice(0, -1))} onNext={() => loadCollectionPage(collectionNext, [...collectionHistory, collectionCursor])} />
          {#if collectionError}<StatusNotice title="Server page unavailable" message={collectionError} tone="error" onRetry={() => loadCollectionPage(collectionAttempt.cursor, collectionAttempt.history, collectionAttempt.query)} />{/if}
        {/if}
        {#if loading || collectionPending}<ReadState state="loading" title="Reading permitted operational evidence…" detail="Values remain unknown until the read completes." />{:else if loadError || collectionError}<p class="muted">Current route data is unavailable. Retry the scoped read above.</p>{:else if !membership}<ReadState state="empty" title="No accessible workspace is selected." detail="Workspace access is determined by your current membership." />{:else if activeRoute === "alerts"}<AlertQueue actorId={user.id} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} csrf={user.csrf_token} sites={membership.sites} {canWrite} onOpen={(row) => selected = row} />{:else if activeRoute === "incidents"}<IncidentWorkspace {rows} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} onOpen={(row) => selected = row} />{:else if activeRoute === "assets"}<AssetWorkspace {rows} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} onOpen={(row) => selected = row} />{:else if ["response_dashboard", "service_dashboard", "services", "topology"].includes(activeRoute)}<OperationsWorkspace route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} onOpen={(row, kind) => selected = kind ? { ...row, __drawer_kind: kind } : row} />{:else if ["log_dashboard", "anomalies", "sources", "baselines", "saved_searches", "collection_dashboard"].includes(activeRoute)}<LogIntelligence route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} onOpen={(row, kind) => selected = { ...row, __drawer_kind: kind }} />{:else if ["notifications", "oncall_schedules", "notification_routes"].includes(activeRoute) && membership}<DutyWorkspace route={activeRoute as "notifications" | "oncall_schedules" | "notification_routes"} {user} {membership} workspaceState={snapshot?.workspace_state || "unknown"} />{:else if ["handovers", "maintenance"].includes(activeRoute) && membership}<ChangeWorkspace route={activeRoute as "handovers" | "maintenance"} {user} {membership} workspaceState={snapshot?.workspace_state || "unknown"} initialSnapshot={snapshot} />{:else if activeRoute === "detection_rules" && membership}{#key JSON.stringify([user.id, membership])}<DetectionRules {user} {membership} />{/key}
        {:else if activeRoute === "anomaly_detectors" && membership}{#key JSON.stringify([user.id, membership])}<AnomalyDetectors {user} {membership} />{/key}
        {:else if activeRoute === "overview" || activeRoute === "wallboard"}<CommandWorkspace route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} workspaceId={workspace} sites={membership.sites} onNavigate={navigate} onOpen={(row, kind) => selected = { ...row, __drawer_kind: kind }} />
        {:else if activeRoute === "dashboards" || activeRoute === "custom_dashboards"}<DashboardsWorkspace route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} {user} {membership} workspaceState={snapshot?.workspace_state || "unknown"} onNavigate={navigate} onOpen={(row, kind) => selected = { ...row, __drawer_kind: kind }} />
        {:else if activeRoute === "logs" && membership}{#key JSON.stringify([user.id, membership])}<LogExplorer {membership} />{/key}
        {:else if ["investigation", "infrastructure", "metrics", "flows", "network"].includes(activeRoute)}{#key activeRoute}<P0Workspaces route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} workspaceId={workspace} {snapshot} onOpen={(row) => selected = row} />{/key}
        {:else if ["inventory_candidates", "connectors", "forwarders", "monitoring_templates", "quarantine", "runbooks", "problems", "reports", "audit", "policies", "retention", "lifecycle", "platform"].includes(activeRoute)}<MaturityWorkspace route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} workspaceId={workspace} sites={membership.sites || []} serverTime={snapshot?.server_time || ""} />
        {:else}<p class="notice error" role="alert">This route is unavailable.</p>{/if}
        {/key}
      </main>
    </div>
    {#if selected}{#key JSON.stringify([workspace, selected.__drawer_kind, selected.id])}<InvestigationDrawer entity={selected} kind={String(selected.__drawer_kind || (activeRoute === "overview" ? "alerts" : active.collection || (activeRoute === "logs" ? "logs" : "assets")))} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} csrf={user.csrf_token} {canWrite} onClose={() => selected = null} onChanged={async () => { await loadRoute(); }} />{/key}{/if}
  </div>
{/if}
