<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { APIError, formatTime, label, request, type AuthConfig, type Entity, type Membership, type Snapshot, type User } from "./api";
  import { groups, routeFor, routes, type Route } from "./routes";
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

  let config: AuthConfig | null = null;
  let user: User | null = null;
  let bootError = "";
  let loginError = "";
  let loginPending = false;
  let username = "";
  let password = "";
  let theme: "dark" | "light" = "dark";
  let activeRoute = "overview";
  let workspace = "";
  let snapshot: Snapshot | null = null;
  let rows: Entity[] = [];
  let loading = false;
  let loadError = "";
  let search = "";
  let severity = "all";
  let selected: Entity | null = null;
  let navOpen = false;
  let lastLoaded = "";
  let routeRead: AbortController | null = null;
  onDestroy(() => routeRead?.abort());

  $: active = routeFor(activeRoute);
  $: membership = user?.workspaces.find((item) => item.id === workspace) || null;
  $: scopedWorkspaces = user?.workspaces.filter((item) => item.state === "active" || ["admin", "lead", "auditor"].includes(item.role)) || [];
  $: filteredRows = rows.filter((row) => {
    const query = search.trim().toLowerCase();
    const matchesQuery = !query || [row.name, row.summary, row.site, row.owner, row.asset_name, row.ip, row.service].some((value) => String(value || "").toLowerCase().includes(query));
    const matchesSeverity = severity === "all" || String(row.severity || "").toLowerCase() === severity;
    return matchesQuery && matchesSeverity;
  });
  $: activeCount = Number(snapshot?.counts?.alerts ?? rows.filter((row) => activeRoute === "alerts" && row.state === "firing").length);
  $: canWrite = !!membership && membership.state === "active" && !["viewer", "auditor"].includes(membership.role) && snapshot?.workspace_state === "active";

  onMount(() => {
    const savedTheme = localStorage.getItem("aether-atlas:theme");
    if (savedTheme === "light") theme = "light";
    const onPop = () => { activeRoute = new URL(location.href).searchParams.get("view") || "overview"; loadRoute(); };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape" && navOpen) { navOpen = false; document.getElementById("navigation-toggle")?.focus(); }
    };
    window.addEventListener("popstate", onPop);
    window.addEventListener("keydown", onKey);
    bootstrap();
    return () => { window.removeEventListener("popstate", onPop); window.removeEventListener("keydown", onKey); };
  });

  async function bootstrap() {
    try {
      config = await request<AuthConfig>("/api/v1/auth/config");
      try { user = await request<User>("/api/v1/me"); } catch (error) {
        if (!(error instanceof APIError) || error.status !== 401) throw error;
      }
      if (user) {
        workspace = user.workspaces[0]?.id || "";
        activeRoute = new URL(location.href).searchParams.get("view") || "overview";
        await loadRoute();
      }
    } catch (error) { bootError = error instanceof Error ? error.message : "The application API did not respond."; }
  }

  async function login() {
    loginError = ""; loginPending = true;
    try { user = await request<User>("/auth/login", { method: "POST", body: { username, password } }); workspace = user.workspaces[0]?.id || ""; await loadRoute(); }
    catch (error) { loginError = error instanceof Error ? error.message : "Sign-in failed"; }
    finally { loginPending = false; }
  }

  async function logout() {
    try { await request("/auth/logout", { method: "POST", body: {} }); } catch { /* session expiry still clears local state */ }
    routeRead?.abort(); user = null; snapshot = null; rows = []; selected = null;
  }

  async function loadRoute() {
    routeRead?.abort();
    const controller = new AbortController(); routeRead = controller;
    if (!workspace || !user) return;
    loading = true; loadError = ""; selected = null; rows = []; snapshot = null;
    const requestedWorkspace = workspace, actor = user.id;
    const target = routeFor(activeRoute);
    const base = `/api/v1/workspaces/${encodeURIComponent(requestedWorkspace)}`;
    try {
      const current = await request<Snapshot>(`${base}/snapshot`, { signal: controller.signal, cache: "no-store" });
      if (controller.signal.aborted || workspace !== requestedWorkspace || user?.id !== actor) return;
      if (current.workspace_id !== requestedWorkspace) throw new Error("Snapshot evidence belongs to another workspace.");
      snapshot = current;
      const independent = ["services", "notifications", "oncall_schedules", "notification_routes", "handovers", "maintenance"].includes(target.id);
      if (target.collection && !independent) {
        const result = await request<{ items: Entity[] }>(`${base}/${target.collection}?limit=100`, { signal: controller.signal, cache: "no-store" });
        if (controller.signal.aborted || workspace !== requestedWorkspace || user?.id !== actor) return;
        if (!Array.isArray(result.items)) throw new Error("The queue response is malformed; no empty result can be established.");
        rows = result.items;
      }
      lastLoaded = new Date().toISOString();
    } catch (error) {
      if (controller.signal.aborted || workspace !== requestedWorkspace || user?.id !== actor) return;
      if (error instanceof APIError && error.status === 401) { user = null; return; }
      loadError = error instanceof Error ? error.message : "The scoped read failed.";
      snapshot = null; rows = [];
    } finally { if (!controller.signal.aborted) loading = false; }
  }

  function navigate(id: string) {
    activeRoute = id; navOpen = false;
    const url = new URL(location.href); url.searchParams.set("view", id); history.pushState({}, "", url);
    loadRoute();
  }

  function chooseWorkspace(event: Event) {
    workspace = (event.currentTarget as HTMLSelectElement).value;
    loadRoute();
  }

  function toggleTheme() {
    theme = theme === "dark" ? "light" : "dark";
    localStorage.setItem("aether-atlas:theme", theme);
  }

  function rowTitle(row: Entity) { return label(row.name || row.summary || row.asset_name || row.id); }
  function rowState(row: Entity) { return String(row.state || row.freshness || row.severity || "unknown").replaceAll("_", " "); }
  function stateClass(row: Entity) { const value = rowState(row).toLowerCase(); return value.includes("critical") || value.includes("firing") ? "critical" : value.includes("warning") || value.includes("degraded") ? "warning" : value.includes("healthy") || value.includes("current") ? "healthy" : "unknown"; }
  function snapshotRows(key: string): Entity[] { const value = snapshot?.[key]; return Array.isArray(value) ? value as Entity[] : []; }
  function count(key: string): number | null { const value = snapshot?.counts?.[key]; return typeof value === "number" ? value : null; }
  function displayCount(key: string, fallback: number | null = null): number | string { const value = count(key); return value ?? fallback ?? "—"; }
</script>

<svelte:head><title>AETHER ATLAS · Operational console</title><meta name="theme-color" content={theme === "dark" ? "#0b1017" : "#f4f7fb"} /></svelte:head>

{#if bootError}
  <main class="boot"><div class="brand"><span class="brand-mark">⌁</span><span><strong>AETHER <em>ATLAS</em></strong><small>Operational intelligence</small></span></div><h1>Local service unavailable</h1><p>{bootError}</p><button class="button primary" on:click={() => location.reload()}>Retry connection</button></main>
{:else if !config}
  <main class="boot"><div class="brand"><span class="brand-mark">⌁</span><span><strong>AETHER <em>ATLAS</em></strong><small>Operational intelligence</small></span></div><div class="loading-line"></div><p>Connecting to your local installation…</p></main>
{:else if !user}
  <main class="login-page" class:light={theme === "light"}>
    <section class="login-card">
      <div class="login-top"><div class="brand"><span class="brand-mark">⌁</span><span><strong>AETHER <em>ATLAS</em></strong><small>Operational intelligence</small></span></div><button class="icon-button" aria-label="Toggle theme" on:click={toggleTheme}>{theme === "dark" ? "☼" : "◐"}</button></div>
      <p class="eyebrow">ON-PREMISES OPERATIONS PLATFORM</p><h1>See the signal.<br />Understand impact.<br /><span>Coordinate response.</span></h1><p class="login-copy">Infrastructure, security and incident response in one local control plane.</p>
      {#if config.mode === "oidc"}<a class="button primary wide" href={config.login_url}>Sign in with identity provider <span>→</span></a>{:else}<form on:submit|preventDefault={login}><label>Local account<input bind:value={username} autocomplete="username" placeholder="operator@local" required /></label><label>Password<input bind:value={password} type="password" autocomplete="current-password" required /></label>{#if loginError}<div class="error" role="alert">{loginError}</div>{/if}<button class="button primary wide" disabled={loginPending}>{loginPending ? "Signing in…" : "Enter command center"}<span>→</span></button></form>{/if}
      <footer>◈ {config.mode === "oidc" ? "Federated OIDC" : "Local identity"} · Local data · Local control</footer>
    </section>
    <section class="login-art"><div class="art-grid"></div><div class="art-orbit"><div class="orbit-core">AETHER<br /><small>signal → context → response</small></div><span class="orbit-node n1">Infrastructure</span><span class="orbit-node n2">Detect</span><span class="orbit-node n3">Investigate</span><span class="orbit-node n4">Respond</span></div></section>
  </main>
{:else}
  <div class="app-shell" class:light={theme === "light"}>
    <header class="topbar"><button id="navigation-toggle" class="mobile-menu" aria-controls="workspace-navigation" aria-expanded={navOpen} aria-label={navOpen ? "Close navigation" : "Open navigation"} on:click={() => navOpen = !navOpen}>☰</button><div class="brand"><span class="brand-mark">⌁</span><span><strong>AETHER <em>ATLAS</em></strong><small>Operational intelligence</small></span></div><div class="top-actions"><span class="connection"><i></i> Local control plane</span><button class="icon-button" aria-label="Toggle theme" on:click={toggleTheme}>{theme === "dark" ? "☼" : "◐"}</button><button class="avatar" title={user.name}>{(user.name || user.username).slice(0, 1).toUpperCase()}</button><button class="text-button" on:click={logout}>Sign out</button></div></header>
    <div class="shell-body">
      <aside id="workspace-navigation" class:open={navOpen} class="sidebar"><div class="scope-select"><span class="eyebrow">WORKSPACE</span><select value={workspace} on:change={chooseWorkspace}>{#each scopedWorkspaces as item}<option value={item.id}>{item.name}</option>{/each}</select><small>{membership?.role || "No role"} · {membership?.state || "unknown"}</small></div><nav aria-label="Primary navigation">{#each groups as group}<div class="nav-group"><p>{group}</p>{#each routes.filter((item) => item.group === group) as item}<button class:active={activeRoute === item.id} on:click={() => navigate(item.id)}><span class="nav-dot"></span>{item.label}</button>{/each}</div>{/each}</nav></aside>
      <main class="content"><div class="content-head"><div><p class="eyebrow">{active.group.toUpperCase()} / {active.id.toUpperCase()}</p><h1>{active.label}</h1><p class="subtitle">{active.description}</p></div><div class="head-actions"><span class="as-of">{snapshot ? `Snapshot ${formatTime(snapshot.server_time)}` : "No snapshot"}</span><button class="button" on:click={loadRoute} disabled={loading}>↻ Refresh</button></div></div>
        {#if loadError}<div class="notice error" role="alert"><strong>Scoped read unavailable</strong><span>{loadError}</span><button class="button" on:click={loadRoute}>Retry</button></div>{/if}
        {#key JSON.stringify([user.id, membership, activeRoute, lastLoaded])}
        {#if loading}<div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Reading permitted operational evidence…</strong><span>Values remain unknown until the read completes.</span></div>{:else if loadError}<p class="muted">Current route data is unavailable. Retry the scoped read above.</p>{:else if activeRoute === "alerts"}<AlertQueue {rows} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} csrf={user.csrf_token} {canWrite} onOpen={(row) => selected = row} onRefresh={loadRoute} />{:else if activeRoute === "incidents"}<IncidentWorkspace {rows} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} onOpen={(row) => selected = row} />{:else if activeRoute === "assets"}<AssetWorkspace {rows} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} onOpen={(row) => selected = row} />{:else if ["response_dashboard", "service_dashboard", "services", "topology", "wallboard"].includes(activeRoute)}<OperationsWorkspace route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} onOpen={(row, kind) => selected = kind ? { ...row, __drawer_kind: kind } : row} />{:else if ["log_dashboard", "anomalies", "sources", "baselines", "saved_searches", "collection_dashboard", "quarantine"].includes(activeRoute)}<LogIntelligence route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} onOpen={(row, kind) => selected = { ...row, __drawer_kind: kind }} />{:else if ["notifications", "oncall_schedules", "notification_routes"].includes(activeRoute) && membership}<DutyWorkspace route={activeRoute as "notifications" | "oncall_schedules" | "notification_routes"} {user} {membership} workspaceState={snapshot?.workspace_state || "unknown"} />{:else if ["handovers", "maintenance"].includes(activeRoute) && membership}<ChangeWorkspace route={activeRoute as "handovers" | "maintenance"} {user} {membership} workspaceState={snapshot?.workspace_state || "unknown"} initialSnapshot={snapshot} />{:else if activeRoute === "detection_rules" && membership}{#key JSON.stringify([user.id, membership])}<DetectionRules {user} {membership} />{/key}
        {:else if activeRoute === "anomaly_detectors" && membership}{#key JSON.stringify([user.id, membership])}<AnomalyDetectors {user} {membership} />{/key}
        {:else if activeRoute === "overview"}<section class="command-grid"><div class="kpi-row"><article class="kpi critical"><span>Critical attention</span><strong>{count("critical_unacknowledged") ?? "—"}</strong><small>Unacknowledged records</small></article><article class="kpi"><span>Active alerts</span><strong>{displayCount("alerts", activeCount)}</strong><small>Scoped queue total</small></article><article class="kpi warning"><span>Collection gaps</span><strong>{count("stale_collectors") ?? "—"}</strong><small>Stale collector records</small></article><article class="kpi"><span>Open incidents</span><strong>{count("incidents") ?? "—"}</strong><small>Current workspace total</small></article></div><div class="workbench"><section class="panel queue-panel"><div class="panel-head"><div><p class="eyebrow">ATTENTION QUEUE</p><h2>What needs action first</h2></div><button class="button" on:click={() => navigate("alerts")}>Open alert queue →</button></div>{#if snapshotRows("alerts").length}<div class="queue-list">{#each snapshotRows("alerts").slice(0, 6) as row}<button class="queue-row" on:click={() => selected = row}><span class={`severity ${stateClass(row)}`}></span><span class="queue-main"><strong>{rowTitle(row)}</strong><small>{label(row.asset_name || row.site)} · {formatTime(String(row.updated_at || row.observed_at || ""))}</small></span><span class={`state ${stateClass(row)}`}>{rowState(row)}</span></button>{/each}</div>{:else}<div class="empty"><strong>No active fault records returned</strong><p>Review collection coverage and source freshness before declaring the estate healthy.</p></div>{/if}</section><section class="panel priority-panel"><div class="panel-head"><div><p class="eyebrow">OPERATING CONTEXT</p><h2>Current signals</h2></div></div><div class="context-list"><div><span>Services requiring assessment</span><strong>{count("service_health") ?? "—"}</strong></div><div><span>Failed notifications</span><strong>{count("failed_pages") ?? "—"}</strong></div><div><span>Recent changes</span><strong>{count("recent_changes") ?? "—"}</strong></div><div><span>Data freshness</span><strong>{snapshot?.server_time ? formatTime(snapshot.server_time) : "Unknown"}</strong></div></div></section></div><section class="panel timeline-panel"><div class="panel-head"><div><p class="eyebrow">OPERATIONAL COVERAGE</p><h2>Evidence status</h2></div></div><div class="coverage-grid"><div><span>Security telemetry</span><strong>{snapshot ? (count("alerts") === null ? "Unknown" : "Recorded") : "Unavailable"}</strong><small>Source-backed only</small></div><div><span>Infrastructure health</span><strong>{snapshot ? (count("assets") === null ? "Unknown" : "Recorded") : "Unavailable"}</strong><small>Measured values require fresh readings</small></div><div><span>Response ownership</span><strong>{count("unowned") ?? "—"}</strong><small>Records without an owner</small></div></div></section></section>
        {:else if activeRoute === "logs" && membership}{#key JSON.stringify([user.id, membership])}<LogExplorer {membership} />{/key}
        {:else if ["investigation", "infrastructure", "metrics", "flows", "network"].includes(activeRoute)}{#key activeRoute}<P0Workspaces route={activeRoute} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} {snapshot} onOpen={(row) => selected = row} />{/key}
        {:else if active.collection}<section class="queue-layout"><div class="queue-toolbar"><div class="filter-search"><span>⌕</span><input bind:value={search} placeholder={`Search ${active.label.toLowerCase()}`} aria-label="Search records" /></div><select bind:value={severity} aria-label="Filter severity"><option value="all">All severities</option><option value="critical">Critical</option><option value="warning">Warning</option><option value="info">Informational</option></select><span class="row-count">{filteredRows.length} shown · {rows.length} loaded</span></div><section class="panel table-panel"><div class="table-scroll"><table><thead><tr><th>Priority</th><th>Record</th><th>Entity / site</th><th>Owner</th><th>State</th><th>Last seen</th></tr></thead><tbody>{#each filteredRows as row}<tr tabindex="0" on:click={() => selected = row} on:keydown={(event) => event.key === "Enter" && (selected = row)}><td><span class={`severity ${stateClass(row)}`}></span><span class={`state ${stateClass(row)}`}>{label(row.severity)}</span></td><td><strong>{rowTitle(row)}</strong><small>{label(row.id)}</small></td><td>{label(row.asset_name || row.site || row.ip || row.service)}</td><td>{label(row.owner)}</td><td><span class={`state ${stateClass(row)}`}>{rowState(row)}</span></td><td>{formatTime(String(row.last_seen || row.updated_at || row.observed_at || ""))}</td></tr>{/each}</tbody></table></div>{#if !filteredRows.length && !loadError}<div class="empty"><strong>{rows.length ? "No records match these filters" : "No records returned by this scoped read"}</strong><p>{rows.length ? "Adjust the query or severity filter." : "A successful empty result is different from unavailable telemetry."}</p></div>{/if}</section></section>
        {:else}<section class="archetype-grid"><div class="panel hero-panel"><p class="eyebrow">OPERATIONAL WORKSPACE</p><h2>{active.label} is ready for evidence-backed workflows</h2><p>{active.description}</p><div class="state-callout"><span class="status-ring"></span><div><strong>{snapshot ? "Scoped snapshot available" : "Data not loaded"}</strong><small>{snapshot ? `Last evaluated ${formatTime(snapshot.server_time)}` : "Use refresh to request the current permitted state."}</small></div></div></div><div class="panel metrics-panel"><h3>Known from this snapshot</h3><div class="mini-stat"><span>Workspace state</span><strong>{label(snapshot?.workspace_state)}</strong></div><div class="mini-stat"><span>Assets</span><strong>{count("assets") ?? "—"}</strong></div><div class="mini-stat"><span>Services</span><strong>{count("services") ?? "—"}</strong></div><div class="mini-stat"><span>Collectors</span><strong>{count("connectors") ?? "—"}</strong></div></div><div class="panel guidance-panel"><h3>Next operator actions</h3><ol><li>Confirm the selected workspace and site scope.</li><li>Inspect the source-backed records or open the related investigation.</li><li>Record ownership and response decisions in the existing workflow.</li></ol><p class="muted">This view does not substitute placeholders for telemetry that the API has not provided.</p></div></section>{/if}
        {/key}
      </main>
    </div>
    {#if selected}<InvestigationDrawer entity={selected} kind={String(selected.__drawer_kind || (activeRoute === "overview" ? "alerts" : active.collection || (activeRoute === "logs" ? "logs" : "assets")))} base={`/api/v1/workspaces/${encodeURIComponent(workspace)}`} csrf={user.csrf_token} {canWrite} onClose={() => selected = null} onChanged={async () => { await loadRoute(); }} />{/if}
  </div>
{/if}
