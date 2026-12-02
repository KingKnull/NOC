<script lang="ts">
  import { untrack } from "svelte";
  import { formatTime, label, request, type Entity, type Membership, type User } from "./api";
  import TopologyGraph from "./TopologyGraph.svelte";
  import TopologyHistoryPanel from "./TopologyHistoryPanel.svelte";
  import ServiceSLOPanel from "./ServiceSLOPanel.svelte";

  interface Props {
    route?: string;
    base?: string;
    onOpen?: (row: Entity, kind?: string) => void;
  }

  let { route = "response_dashboard", base = "", onOpen = () => undefined }: Props = $props();
  type Page = { items?: Entity[]; [key: string]: unknown };
  let topologyTab = $state<"graph" | "history">("graph");
  let sessionUser = $state.raw<User | null>(null);
  let wsMembership = $derived.by<Membership | null>(() => {
    if (!sessionUser || !base) return null;
    const wsId = decodeURIComponent(base.split("/").pop() || "");
    return sessionUser.workspaces.find((m) => m.id === wsId) || null;
  });
  let records = $state.raw<Entity[]>([]);
  let selected = $state.raw<Entity | null>(null);
  let related = $state.raw<Entity[]>([]);
  let summary = $state.raw<Record<string, unknown> | null>(null);
  let suppressions = $state.raw<{ suppressed_count?: number; items?: Entity[]; maintenance_windows?: Entity[]; measurement_note?: string } | null>(null);
  let loading = $state(true);
  let detailLoading = $state(false);
  let error = $state("");
  let detailError = $state("");
  let query = $state("");


  async function load() {
    loading = true; error = ""; records = []; summary = null;
    try {
      if (route === "response_dashboard") {
        const [alerts, incidents, notifications, sup] = await Promise.all([
          request<Page>(`${base}/alerts?limit=100&sort=priority`),
          request<Page>(`${base}/incidents?limit=100&sort=priority`),
          request<Page>(`${base}/notifications?limit=100&sort=updated`),
          request<{ suppressed_count?: number; items?: Entity[]; maintenance_windows?: Entity[]; measurement_note?: string }>(`${base}/suppressions?limit=50`).catch(() => null),
        ]);
        records = [...(incidents.items || []), ...(alerts.items || [])];
        suppressions = sup;
        summary = { alerts: alerts.items?.length ?? 0, incidents: incidents.items?.length ?? 0, notifications: notifications.items?.length ?? 0, suppressed: sup?.suppressed_count ?? 0 };
      } else if (route === "topology") {
        // TopologyGraph owns the bounded graph read. Avoid the legacy
        // asset-service relationship projection here. Do not infer dependencies
        // from an empty or partial graph response.
        records = [];
      } else {
        const services = await request<Page>(`${base}/services?limit=100&sort=updated`);
        records = services.items || [];
        summary = { services: records.length };
      }
    } catch (cause) { error = cause instanceof Error ? cause.message : "The operational read failed."; }
    finally { loading = false; }
  }

  async function inspect(row: Entity) {
    selected = row; related = []; detailError = ""; detailLoading = true;
    onOpen(row, route === "services" || route === "service_dashboard" ? "services" : undefined);
    if (route === "services" || route === "service_dashboard") {
      try { const result = await request<Page>(`${base}/services/${encodeURIComponent(row.id)}/components`); related = result.items || []; }
      catch (cause) { detailError = cause instanceof Error ? cause.message : "Service components are unavailable."; }
    }
    detailLoading = false;
  }

  function metric(key: string): string { const value = summary?.[key]; return typeof value === "number" ? value.toLocaleString() : "Unknown"; }
  let title = $derived(route === "response_dashboard" ? "Response operations" : route === "service_dashboard" ? "Service intelligence" : route === "services" ? "Business services" : route === "topology" ? "Dependency topology" : "Service intelligence");
  let filtered = $derived(records.filter((row) => !query.trim() || [row.name, row.summary, row.owner, row.site, row.state, row.criticality].some((value) => String(value || "").toLowerCase().includes(query.trim().toLowerCase()))));
  $effect(() => {
    if (route && base) untrack(() => { void load(); });
  });
  $effect(() => {
    if (base && !sessionUser) {
      untrack(() => {
        void request<User>("/api/v1/me").then((u) => { sessionUser = u; }).catch(() => undefined);
      });
    }
  });
</script>

<section class="operations-workspace">
  <div class="p0-intro"><p class="eyebrow">{route.replaceAll("_", " ").toUpperCase()}</p><h2>{title}</h2><p>Current scoped records, ownership and relationships remain separate from inferred health. Select a record for its authorized detail read.</p></div>
  {#if loading}
    <div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Reading operational evidence…</strong><span>Unknown values remain hidden until the request completes.</span></div>
  {:else if error}
    <div class="notice error" role="alert"><strong>{title} unavailable</strong><span>{error}</span><button class="button" onclick={load}>Retry</button></div>
  {:else if route === "response_dashboard"}
    <div class="kpi-row"><article class="kpi critical"><span>Incidents</span><strong>{metric("incidents")}</strong><small>Current scoped records</small></article><article class="kpi warning"><span>Alerts</span><strong>{metric("alerts")}</strong><small>Current scoped records</small></article><article class="kpi"><span>Notifications</span><strong>{metric("notifications")}</strong><small>Outbox records returned</small></article></div>
    <section class="panel table-panel"><div class="panel-head"><div><p class="eyebrow">RESPONSE QUEUE</p><h3>Signals requiring coordination</h3></div><button class="button" onclick={load}>Refresh</button></div><div class="table-scroll"><table><thead><tr><th>Record</th><th>Severity</th><th>Owner</th><th>State</th><th>Updated</th></tr></thead><tbody>{#each filtered as row (row.id)}<tr tabindex="0" onclick={() => inspect(row)} onkeydown={(event) => event.key === "Enter" && inspect(row)}><td><strong>{label(row.name || row.summary || row.id)}</strong><small>{label(row.type || row.source_name)}</small></td><td>{label(row.severity)}</td><td>{label(row.owner)}</td><td>{label(row.state || row.status)}</td><td>{formatTime(String(row.updated_at || row.observed_at || ""))}</td></tr>{/each}</tbody></table></div>{#if !filtered.length}<div class="empty"><strong>No response records returned</strong><p>An empty queue is not proof that response readiness is healthy.</p></div>{/if}</section>
    {#if suppressions}
      <section class="panel table-panel"><div class="panel-head"><div><p class="eyebrow">EXPLAINABLE SUPPRESSIONS &amp; MAINTENANCE</p><h3>{suppressions.suppressed_count ?? 0} suppressed / policy-routed alert{suppressions.suppressed_count === 1 ? "" : "s"}</h3></div></div>{#if suppressions.items?.length}<div class="table-scroll"><table><thead><tr><th>Alert / Asset</th><th>Reason</th><th>Explanation</th><th>Observed</th></tr></thead><tbody>{#each suppressions.items as item}<tr><td><strong>{label(item.summary || item.alert_id)}</strong><small>{label(item.asset_name)} · {label(item.site)}</small></td><td><span class="state">{label(item.suppression_reason)}</span></td><td>{label(item.explanation)}</td><td>{formatTime(String(item.observed_at || ""))}</td></tr>{/each}</tbody></table></div>{:else}<div class="empty"><strong>No suppressed alerts currently active</strong><p>{label(suppressions.measurement_note)}</p></div>{/if}</section>
    {/if}
  {:else if route === "topology"}
    <div class="topo-switcher" role="tablist" aria-label="Topology views">
      <button type="button" role="tab" aria-selected={topologyTab === "graph"} class:active={topologyTab === "graph"} onclick={() => topologyTab = "graph"}>Live dependency graph</button>
      <button type="button" role="tab" aria-selected={topologyTab === "history"} class:active={topologyTab === "history"} onclick={() => topologyTab = "history"}>Snapshot history &amp; diff</button>
    </div>
    {#if topologyTab === "graph"}
      <TopologyGraph {base} />
    {:else}
      <TopologyHistoryPanel {base} />
    {/if}
  {:else}
    <div class="workspace-toolbar"><div class="filter-search"><span>⌕</span><input bind:value={query} placeholder={`Filter ${title.toLowerCase()}`} aria-label={`Filter ${title}`} /></div><span class="row-count">{filtered.length} shown · {records.length} loaded</span><button class="button" onclick={load}>Refresh</button></div>
    <div class="service-layout"><section class="panel table-panel"><div class="table-scroll"><table><thead><tr><th>Service</th><th>Criticality</th><th>Owner</th><th>Health</th><th>Availability</th><th>Last change</th></tr></thead><tbody>{#each filtered as row (row.id)}<tr tabindex="0" class:selected={selected?.id === row.id} onclick={() => inspect(row)} onkeydown={(event) => event.key === "Enter" && inspect(row)}><td><strong>{label(row.name || row.service || row.id)}</strong><small>{label(row.environment || row.site)}</small></td><td>{label(row.criticality || row.business_criticality)}</td><td>{label(row.owner || row.technical_owner)}</td><td>{label(row.health || row.state)}</td><td>{label(row.availability || row.slo)}</td><td>{formatTime(String(row.last_change || row.updated_at || ""))}</td></tr>{/each}</tbody></table></div>{#if !filtered.length}<div class="empty"><strong>No services returned</strong><p>Service absence is distinct from healthy service operation.</p></div>{/if}</section>
      <aside class="panel service-detail">
        {#if !selected}
          <div class="empty"><strong>Select a service</strong><p>Components and current dependency evidence will appear here.</p></div>
        {:else}
          <div class="panel-head"><div><p class="eyebrow">SERVICE DETAIL</p><h3>{label(selected.name || selected.service || selected.id)}</h3></div><button class="button" onclick={() => selected && onOpen(selected, "services")}>Open evidence drawer</button></div>
          <dl class="detail-list"><div><span>Criticality</span><strong>{label(selected.criticality || selected.business_criticality)}</strong></div><div><span>Owner</span><strong>{label(selected.owner || selected.technical_owner)}</strong></div><div><span>SLO</span><strong>{label(selected.slo || selected.availability)}</strong></div></dl>
          <h4>Components and dependencies</h4>
          {#if detailLoading}<div class="loading-panel" aria-busy="true"><strong>Reading service components…</strong></div>
          {:else if detailError}<div class="notice error" role="alert"><span>{detailError}</span><button class="button" onclick={() => inspect(selected as Entity)}>Retry</button></div>
          {:else if related.length}<div class="dependency-list">{#each related as item}<div><strong>{label(item.name || item.component || item.asset_name || item.id)}</strong><span>{label(item.state || item.health)} · {label(item.relationship_type || item.provenance)}</span></div>{/each}</div>
          {:else}<div class="empty"><strong>No component records returned</strong><p>This completed read does not establish that the service has no dependencies.</p></div>{/if}
          {#if selected && wsMembership && sessionUser}
            <ServiceSLOPanel service={selected} membership={wsMembership} csrf={sessionUser.csrf_token} onUpdated={load} />
          {/if}
        {/if}
      </aside>
    </div>
  {/if}
</section>

<style>
  .operations-workspace { display: grid; gap: 16px; }
  .workspace-toolbar { display: flex; gap: 12px; align-items: center; }.workspace-toolbar .filter-search { flex: 1; }
  .service-layout { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(280px, .7fr); gap: 16px; align-items: start; }.service-detail { padding: 18px; min-height: 420px; }.service-detail h4 { margin: 22px 0 10px; }
  tr.selected { background: var(--elevated); box-shadow: inset 3px 0 var(--accent); }.dependency-list { display: grid; gap: 8px; }.dependency-list div { display: grid; gap: 4px; padding: 11px; border: 1px solid var(--border); }.dependency-list span { color: var(--muted); font-size: 11px; }
  .topo-switcher { display: flex; gap: 8px; flex-wrap: wrap; }
  .topo-switcher button { padding: 6px 12px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); font-size: 13px; }
  .topo-switcher button.active { border-color: var(--accent); background: var(--accent); color: var(--color-on-brand, #fff); }
  @media (max-width: 900px) { .service-layout { grid-template-columns: 1fr; } }
  @media (max-width: 600px) { .workspace-toolbar { align-items: stretch; flex-direction: column; } }
</style>
