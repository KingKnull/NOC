<script lang="ts">
  import { onMount } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";

  export let route = "response_dashboard";
  export let base = "";
  export let onOpen: (row: Entity, kind?: string) => void = () => undefined;
  type Page = { items?: Entity[]; [key: string]: unknown };
  let records: Entity[] = [];
  let selected: Entity | null = null;
  let related: Entity[] = [];
  let summary: Record<string, unknown> | null = null;
  let loading = true;
  let detailLoading = false;
  let error = "";
  let detailError = "";
  let query = "";

  $: title = route === "response_dashboard" ? "Response operations" : route === "service_dashboard" ? "Service intelligence" : route === "services" ? "Business services" : route === "topology" ? "Dependency topology" : "Operations wallboard";
  $: filtered = records.filter((row) => !query.trim() || [row.name, row.summary, row.owner, row.site, row.state, row.criticality].some((value) => String(value || "").toLowerCase().includes(query.trim().toLowerCase())));
  onMount(load);

  async function load() {
    loading = true; error = ""; records = []; summary = null;
    try {
      if (route === "wallboard") {
        const command = await request<Record<string, unknown>>(`${base}/command-center`);
        summary = command;
        records = Array.isArray(command.attention) ? command.attention as Entity[] : Array.isArray(command.alerts) ? command.alerts as Entity[] : [];
      } else if (route === "response_dashboard") {
        const [alerts, incidents, notifications] = await Promise.all([
          request<Page>(`${base}/alerts?limit=100&sort=priority`),
          request<Page>(`${base}/incidents?limit=100&sort=priority`),
          request<Page>(`${base}/notifications?limit=100&sort=updated`),
        ]);
        records = [...(incidents.items || []), ...(alerts.items || [])];
        summary = { alerts: alerts.items?.length ?? 0, incidents: incidents.items?.length ?? 0, notifications: notifications.items?.length ?? 0 };
      } else if (route === "topology") {
        const links = await request<Page>(`${base}/asset_service_links?limit=100`);
        records = links.items || [];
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
</script>

<section class="operations-workspace">
  <div class="p0-intro"><p class="eyebrow">{route.replaceAll("_", " ").toUpperCase()}</p><h2>{title}</h2><p>Current scoped records, ownership and relationships remain separate from inferred health. Select a record for its authorized detail read.</p></div>
  {#if loading}
    <div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Reading operational evidence…</strong><span>Unknown values remain hidden until the request completes.</span></div>
  {:else if error}
    <div class="notice error" role="alert"><strong>{title} unavailable</strong><span>{error}</span><button class="button" on:click={load}>Retry</button></div>
  {:else if route === "wallboard"}
    <div class="kpi-row"><article class="kpi critical"><span>Critical attention</span><strong>{metric("critical_unacknowledged")}</strong><small>Command-center projection</small></article><article class="kpi warning"><span>Active alerts</span><strong>{metric("alerts")}</strong><small>Current scoped projection</small></article><article class="kpi"><span>Unhealthy assets</span><strong>{metric("unhealthy_assets")}</strong><small>Measured estate state</small></article><article class="kpi"><span>Collection gaps</span><strong>{metric("stale_collectors")}</strong><small>Freshness evidence</small></article></div><section class="panel table-panel"><div class="panel-head"><div><p class="eyebrow">WALLBOARD ATTENTION</p><h3>Problems requiring attention</h3></div><button class="button" on:click={load}>Refresh</button></div>{#if filtered.length}<div class="queue-list">{#each filtered.slice(0, 12) as row}<button class="queue-row" on:click={() => inspect(row)}><span class="severity critical"></span><span class="queue-main"><strong>{label(row.name || row.summary || row.id)}</strong><small>{label(row.asset_name || row.site)} · {label(row.state || row.severity)}</small></span><span class="state">{formatTime(String(row.updated_at || row.observed_at || ""))}</span></button>{/each}</div>{:else}<div class="empty"><strong>No attention records returned</strong><p>This is a completed command-center read, not a claim that the estate is healthy.</p></div>{/if}</section>
  {:else if route === "response_dashboard"}
    <div class="kpi-row"><article class="kpi critical"><span>Incidents</span><strong>{metric("incidents")}</strong><small>Current scoped records</small></article><article class="kpi warning"><span>Alerts</span><strong>{metric("alerts")}</strong><small>Current scoped records</small></article><article class="kpi"><span>Notifications</span><strong>{metric("notifications")}</strong><small>Outbox records returned</small></article></div>
    <section class="panel table-panel"><div class="panel-head"><div><p class="eyebrow">RESPONSE QUEUE</p><h3>Signals requiring coordination</h3></div><button class="button" on:click={load}>Refresh</button></div><div class="table-scroll"><table><thead><tr><th>Record</th><th>Severity</th><th>Owner</th><th>State</th><th>Updated</th></tr></thead><tbody>{#each filtered as row (row.id)}<tr tabindex="0" on:click={() => inspect(row)} on:keydown={(event) => event.key === "Enter" && inspect(row)}><td><strong>{label(row.name || row.summary || row.id)}</strong><small>{label(row.type || row.source_name)}</small></td><td>{label(row.severity)}</td><td>{label(row.owner)}</td><td>{label(row.state || row.status)}</td><td>{formatTime(String(row.updated_at || row.observed_at || ""))}</td></tr>{/each}</tbody></table></div>{#if !filtered.length}<div class="empty"><strong>No response records returned</strong><p>An empty queue is not proof that response readiness is healthy.</p></div>{/if}</section>
  {:else if route === "topology"}
    <section class="panel table-panel"><div class="panel-head"><div><p class="eyebrow">OBSERVED RELATIONSHIPS</p><h3>{records.length} relationship records</h3></div><div class="filter-search"><span>⌕</span><input bind:value={query} placeholder="Filter asset, service or provenance" aria-label="Filter topology records" /></div></div><div class="table-scroll"><table><thead><tr><th>Asset</th><th>Service</th><th>Relationship state</th><th>Provenance</th><th>Observed</th></tr></thead><tbody>{#each filtered as row (row.id)}<tr><td><strong>{label(row.asset_name || row.asset_id)}</strong></td><td>{label(row.service_name || row.service_id)}</td><td>{label(row.state || row.status)}</td><td>{label(row.provenance || row.relationship_type || row.source)}</td><td>{formatTime(String(row.observed_at || row.updated_at || row.created_at || ""))}</td></tr>{/each}</tbody></table></div>{#if !filtered.length}<div class="empty"><strong>No relationship records returned</strong><p>Do not infer dependencies from an empty relationship read.</p></div>{/if}</section>
  {:else}
    <div class="workspace-toolbar"><div class="filter-search"><span>⌕</span><input bind:value={query} placeholder={`Filter ${title.toLowerCase()}`} aria-label={`Filter ${title}`} /></div><span class="row-count">{filtered.length} shown · {records.length} loaded</span><button class="button" on:click={load}>Refresh</button></div>
    <div class="service-layout"><section class="panel table-panel"><div class="table-scroll"><table><thead><tr><th>Service</th><th>Criticality</th><th>Owner</th><th>Health</th><th>Availability</th><th>Last change</th></tr></thead><tbody>{#each filtered as row (row.id)}<tr tabindex="0" class:selected={selected?.id === row.id} on:click={() => inspect(row)} on:keydown={(event) => event.key === "Enter" && inspect(row)}><td><strong>{label(row.name || row.service || row.id)}</strong><small>{label(row.environment || row.site)}</small></td><td>{label(row.criticality || row.business_criticality)}</td><td>{label(row.owner || row.technical_owner)}</td><td>{label(row.health || row.state)}</td><td>{label(row.availability || row.slo)}</td><td>{formatTime(String(row.last_change || row.updated_at || ""))}</td></tr>{/each}</tbody></table></div>{#if !filtered.length}<div class="empty"><strong>No services returned</strong><p>Service absence is distinct from healthy service operation.</p></div>{/if}</section>
      <aside class="panel service-detail">
        {#if !selected}
          <div class="empty"><strong>Select a service</strong><p>Components and current dependency evidence will appear here.</p></div>
        {:else}
          <div class="panel-head"><div><p class="eyebrow">SERVICE DETAIL</p><h3>{label(selected.name || selected.service || selected.id)}</h3></div><button class="button" on:click={() => onOpen(selected, "services")}>Open evidence drawer</button></div>
          <dl class="detail-list"><div><span>Criticality</span><strong>{label(selected.criticality || selected.business_criticality)}</strong></div><div><span>Owner</span><strong>{label(selected.owner || selected.technical_owner)}</strong></div><div><span>SLO</span><strong>{label(selected.slo || selected.availability)}</strong></div></dl>
          <h4>Components and dependencies</h4>
          {#if detailLoading}<div class="loading-panel" aria-busy="true"><strong>Reading service components…</strong></div>
          {:else if detailError}<div class="notice error" role="alert"><span>{detailError}</span><button class="button" on:click={() => inspect(selected as Entity)}>Retry</button></div>
          {:else if related.length}<div class="dependency-list">{#each related as item}<div><strong>{label(item.name || item.component || item.asset_name || item.id)}</strong><span>{label(item.state || item.health)} · {label(item.relationship_type || item.provenance)}</span></div>{/each}</div>
          {:else}<div class="empty"><strong>No component records returned</strong><p>This completed read does not establish that the service has no dependencies.</p></div>{/if}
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
  @media (max-width: 900px) { .service-layout { grid-template-columns: 1fr; } }
  @media (max-width: 600px) { .workspace-toolbar { align-items: stretch; flex-direction: column; } }
</style>
