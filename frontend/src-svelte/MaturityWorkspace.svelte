<script lang="ts">
  import { onMount, onDestroy, untrack } from "svelte";
  import { formatTime, label, request, type Entity, type Membership, type User } from "./api";
  import RetentionWorkspace from "./RetentionWorkspace.svelte";
  import ReportsWorkspace from "./ReportsWorkspace.svelte";
  import PlatformHealthWorkspace from "./PlatformHealthWorkspace.svelte";
  import SnmpDiscoveryWorkspace from "./SnmpDiscoveryWorkspace.svelte";
  import MetricConditionsPanel from "./MetricConditionsPanel.svelte";

  interface Props {
    route: string;
    base: string;
    workspaceId: string;
    sites: string[];
    serverTime: string;
  }

  let {
    route,
    base,
    workspaceId,
    sites,
    serverTime
  }: Props = $props();

  type Payload = Record<string, unknown>;
  const metadata: Record<string, { title: string; path: string; paged?: boolean }> = {
    inventory_candidates: { title: "Unmanaged inventory candidates", path: "/inventory_candidates", paged: true },
    connectors: { title: "Collector inventory", path: "/connectors", paged: true },
    forwarders: { title: "Forwarder source health", path: "/logs/sources", paged: true },
    monitoring_templates: { title: "Monitoring template library", path: "/monitoring_templates", paged: true },
    quarantine: { title: "Quarantined event evidence", path: "/quarantine" },
    runbooks: { title: "Approved operational guidance", path: "/runbooks", paged: true },
    problems: { title: "Problems and known errors", path: "/problems", paged: true },
    reports: { title: "Scoped evidence reports", path: "/reports" },
    audit: { title: "Operational audit records", path: "/audit" },
    policies: { title: "Severity and routing policies", path: "/policies", paged: true },
    retention: { title: "Retention controls", path: "/retention" },
    lifecycle: { title: "Workspace lifecycle", path: "/lifecycle" },
    platform: { title: "Installation diagnostics", path: "/api/v1/platform/health" },
  };
  let meta = $derived(metadata[route]);
  const currentTime = untrack(() => Date.parse(serverTime));
  let from = $state(Number.isFinite(currentTime) ? new Date(currentTime - 86400000).toISOString().slice(0, 16) : "");
  let to = $state(Number.isFinite(currentTime) ? new Date(currentTime).toISOString().slice(0, 16) : "");
  let selectedSite = $state(untrack(() => sites[0] || ""));
  let reportKind = $state("incidents"), retentionSection = $state("status");
  let loadedReportKind = $state(""), loadedRetentionSection = $state("");
  let loading = $state(false);
  let error = $state(""), query = $state(""), cursor = "", nextCursor = $state("");
  let history = $state.raw<string[]>([]);
  let sessionUser = $state.raw<User | null>(null);
  let wsLifecycle = $state.raw<Record<string, unknown> | null>(null);
  let inspectedCandidate = $state.raw<Entity | null>(null);
  let wsMembership = $derived.by<Membership | null>(() => {
    if (!sessionUser) return null;
    return sessionUser.workspaces.find((m) => m.id === workspaceId) || null;
  });

  function loadSessionAndLifecycle() {
    if (!base) return;
    void request<User>("/api/v1/me").then((u) => { sessionUser = u; }).catch(() => undefined);
    void request<Record<string, unknown>>(`${base}/lifecycle`).then((lc) => { wsLifecycle = lc; }).catch(() => undefined);
  }
  $effect(() => {
    const dep = `${workspaceId}:${base}`;
    if (dep) untrack(() => loadSessionAndLifecycle());
  });
  let payload = $state.raw<Payload | null>(null), detail = $state.raw<Payload | null>(null);
  let selected = $state.raw<Entity | null>(null);
  let rows = $state.raw<Entity[]>([]);
  let listRead: AbortController | undefined;

  let filtered = $derived(rows.filter(row => {
    const needle = query.trim().toLowerCase();
    return !needle || [row.id, row.name, row.summary, row.state, row.status, row.owner, row.site, row.source_name, row.reason, row.action]
      .some(value => typeof value === "string" && value.toLowerCase().includes(needle));
  }));

  onMount(() => {
    if (route !== "reports") void load();
  });
  onDestroy(() => { listRead?.abort(); });

  function object(value: unknown): value is Payload {
    return !!value && typeof value === "object" && !Array.isArray(value);
  }

  function reportParams() {
    const params = new URLSearchParams();
    if (selectedSite) params.set("site", selectedSite);
    if (reportKind !== "coverage") {
      const start = Date.parse(`${from}Z`), end = Date.parse(`${to}Z`);
      if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start || end - start > 366 * 86400000) {
        throw new Error("Choose UTC report bounds in ascending order, at most 366 days apart.");
      }
      params.set("from", new Date(start).toISOString());
      params.set("to", new Date(end).toISOString());
    }
    return params;
  }

  async function load() {
    listRead?.abort();
   
    const read = new AbortController();
    listRead = read;
    loading = true;
    error = ""; payload = null; detail = null; selected = null; nextCursor = ""; rows = [];
    const section = retentionSection, kind = reportKind;
    try {
      let path = route === "platform" ? meta.path : `${base}${meta.path}`;
      const pagination = new URLSearchParams({ limit: "50" });
      if (cursor) pagination.set("cursor", cursor);
      if (route === "reports") path += `/${kind}?${reportParams()}`;
      else if (route === "retention") {
        pagination.set("section", section);
        path += `?${pagination}`;
      } else if (meta.paged) path += `?${pagination}`;

      const result = await request<unknown>(path, { signal: read.signal, cache: "no-store" });
      if (read.signal.aborted) return;
      if (!object(result)) throw new Error("The API returned an invalid response.");
      const projection = route === "lifecycle" || route === "platform" || (route === "retention" && section === "status");
      if (route === "reports" && (result.workspace_id !== workspaceId || result.kind !== kind || !object(result.summary))) {
        throw new Error("The report does not match the requested workspace and report type.");
      }
      if (route === "lifecycle" && (result.id !== workspaceId || typeof result.state !== "string")) {
        throw new Error("The lifecycle response does not match the selected workspace.");
      }
      if (route === "platform" && (typeof result.database !== "string" || !object(result.workers))) {
        throw new Error("Platform diagnostics are incomplete.");
      }
      if (route === "retention" && section === "status" && typeof result.workspace_state !== "string") {
        throw new Error("Retention status is incomplete.");
      }
      if (!projection) {
        if (!Array.isArray(result.items) || !result.items.every(item => object(item) && typeof item.id === "string" && !!item.id)) {
          throw new Error("The API did not return a valid record list.");
        }
        rows = result.items as Entity[];
        nextCursor = typeof result.next_cursor === "string" ? result.next_cursor : "";
      }
      loadedRetentionSection = section;
      loadedReportKind = kind;
      payload = result;
    } catch (cause) {
      if (!read.signal.aborted) error = cause instanceof Error ? cause.message : "The workspace read failed.";
    } finally {
      if (!read.signal.aborted) loading = false;
    }
  }

  function refresh() { cursor = ""; history = []; void load(); }
  function next() { if (nextCursor) { history = [...history, cursor]; cursor = nextCursor; void load(); } }
  function previous() {
    if (!history.length) return;
    cursor = history[history.length - 1]; history = history.slice(0, -1); void load();
  }

  function inspect(row: Entity) { selected = row; detail = row; }

  function title(row: Entity) {
    return label(row.name || row.summary || row.title || row.asset_name || row.action || row.event_type || row.number || row.id);
  }
</script>

<section class="maturity-workspace" aria-busy={loading}>
  <div class="p0-intro"><h2>{meta.title}</h2></div>
  {#if route === "retention" && wsMembership}
    <RetentionWorkspace membership={wsMembership} csrf={sessionUser?.csrf_token || ""} workspaceVersion={Number(wsLifecycle?.version || 1)} workspaceState={String(wsLifecycle?.state || "active")} onChanged={loadSessionAndLifecycle} />
  {:else if route === "reports" && wsMembership}
    <ReportsWorkspace membership={wsMembership} />
  {:else}
    {#if route === "reports"}
      <form class="workspace-toolbar" onsubmit={(event) => { event.preventDefault(); void refresh(); }}>
        <label>Report<select bind:value={reportKind}><option value="incidents">Incident closure</option><option value="outcomes">Incident outcomes</option><option value="acknowledgements">Acknowledgements</option><option value="coverage">Coverage</option></select></label>
        {#if sites.length}
          <label>Site<select bind:value={selectedSite}><option value="">All permitted sites</option>{#each sites as site}<option value={site}>{site}</option>{/each}</select></label>
        {:else}
          <label>Site<input bind:value={selectedSite} maxlength="256" placeholder="All permitted sites" /></label>
        {/if}
        {#if reportKind !== "coverage"}
          <label>From (UTC)<input type="datetime-local" bind:value={from} required /></label>
          <label>To (UTC)<input type="datetime-local" bind:value={to} required /></label>
        {/if}
        <button class="button primary" disabled={loading}>Generate report</button>
      </form>
    {:else if route === "retention"}
      <form class="workspace-toolbar" onsubmit={(event) => { event.preventDefault(); void refresh(); }}>
        <label>Section<select bind:value={retentionSection} disabled={loading}>{#each ["status", "policies", "holds", "runs", "ledger", "history", "inventory"] as section}<option value={section}>{section}</option>{/each}</select></label>
        <button class="button" disabled={loading}>Read section</button>
      </form>
    {:else}
      <div><button class="button" onclick={refresh} disabled={loading}>Refresh records</button></div>
    {/if}

    {#if error}
      <div class="notice error" role="alert"><strong>{meta.title} unavailable</strong><span>{error}</span></div>
    {:else if loading}
      <p role="status">Reading {meta.title.toLowerCase()}…</p>
    {:else if payload}
      {#if route === "platform"}
        <PlatformHealthWorkspace health={payload} onRefresh={refresh} {loading} />
      {:else if route === "inventory_candidates" && wsMembership}
        <SnmpDiscoveryWorkspace membership={wsMembership} csrf={sessionUser?.csrf_token || ""} candidates={rows} onRefreshCandidates={refresh} onOpenCandidate={(row) => inspectedCandidate = row} />
        {#if inspectedCandidate}
          <section class="panel projection">
            <div class="panel-head"><h4>Selected candidate: {label(inspectedCandidate.name || inspectedCandidate.id)}</h4><button class="button" type="button" onclick={() => inspectedCandidate = null}>Close</button></div>
            <pre>{JSON.stringify(inspectedCandidate, null, 2)}</pre>
          </section>
        {/if}
      {:else if route === "lifecycle" || (route === "retention" && loadedRetentionSection === "status")}
        <section class="panel projection">
          <h3>{route === "lifecycle" ? "Workspace state" : "Current retention policy"}</h3>
          <dl><dt>State</dt><dd>{label(payload.state || payload.workspace_state)}</dd><dt>Retain until</dt><dd>{formatTime(String(payload.retention_until || ""))}</dd></dl>
          <details><summary>Response details</summary><pre>{JSON.stringify(payload, null, 2)}</pre></details>
        </section>
      {:else}
        {#if route === "reports"}
          <section class="panel projection">
            <h3>{loadedReportKind.replaceAll("_", " ")} report</h3>
            <p>{label(payload.measurement_note)}</p>
            {#if payload.truncated}<p role="status">The report reached its collection limit.</p>{/if}
            <dl>{#each Object.entries(payload.summary || {}) as [key, value]}{#if typeof value === "number" || typeof value === "string"}<dt>{key.replaceAll("_", " ")}</dt><dd>{value}</dd>{/if}{/each}</dl>
          </section>
        {/if}
        <section class="panel table-panel">
          <div class="panel-head">
            <label>Filter returned records<input bind:value={query} maxlength="256" /></label>
            <span>{filtered.length} shown · {rows.length} returned</span>
          </div>
          {#if filtered.length}
            <div class="table-scroll">
              <table>
                <thead><tr><th>Record</th><th>State</th><th>Owner / site</th><th>Revision</th><th>Observed</th></tr></thead>
                <tbody>{#each filtered as row}
                  <tr>
                    <td><button class="text-button" onclick={() => inspect(row)}>{title(row)}</button></td>
                    <td>{label(row.state || row.status || row.health || row.freshness)}</td>
                    <td>{label(row.owner || row.site || row.actor || row.source_name)}</td>
                    <td>{row.version ?? row.revision ?? "Not recorded"}</td>
                    <td>{formatTime(String(row.updated_at || row.observed_at || row.created_at || row.recorded_at || row.last_seen || ""))}</td>
                  </tr>
                {/each}</tbody>
              </table>
            </div>
          {:else}<p class="empty">{rows.length ? "No records match this filter" : "No records returned by this scoped read"}</p>{/if}
          {#if history.length || nextCursor}
            <div class="panel-head"><button class="button" onclick={previous} disabled={!history.length}>Previous page</button><button class="button" onclick={next} disabled={!nextCursor}>Next page</button></div>
          {/if}
        </section>
        {#if selected}
          <section class="panel projection" aria-label="Selected record">
            <h3>{title(selected)}</h3>
            {#if detail}
              <details><summary>Record details</summary><pre>{JSON.stringify(detail, null, 2)}</pre></details>
            {/if}
          </section>
          {#if route === "connectors" && String(selected.kind || "") === "telegraf" && wsMembership}
            <MetricConditionsPanel {base} connector={selected} {detail} membership={wsMembership} csrf={sessionUser?.csrf_token || ""} onChanged={refresh} />
          {/if}
        {/if}
      {/if}
    {/if}
  {/if}
</section>

<style>
  .maturity-workspace { display: grid; gap: 16px; }
  .workspace-toolbar { display: flex; gap: 12px; align-items: end; flex-wrap: wrap; }
  .projection { padding: 18px; }
  .projection dl { display: grid; grid-template-columns: auto 1fr; gap: 8px 16px; }
  .projection dd { margin: 0; }
  .projection pre { max-height: 420px; overflow: auto; color: var(--muted); white-space: pre-wrap; overflow-wrap: anywhere; }
  td .text-button { text-align: left; }
</style>
