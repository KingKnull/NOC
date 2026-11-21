<script lang="ts">
  import { formatTime, label, request, type Entity } from "./api";
  export let rows: Entity[] = [];
  export let base = "";
  export let onOpen: (row: Entity) => void = () => undefined;
  let selected: Entity | null = null;
  let services: Entity[] = [];
  let loading = false;
  let error = "";
  let query = "";
  $: filtered = rows.filter((row) => !query.trim() || [row.name, row.hostname, row.ip, row.site, row.owner, row.operating_system].some((value) => String(value || "").toLowerCase().includes(query.trim().toLowerCase())));

  async function inspect(row: Entity) {
    selected = row; services = []; error = ""; loading = true; onOpen(row);
    try { const result = await request<{ items?: Entity[] }>(`${base}/assets/${encodeURIComponent(row.id)}/services`); services = result.items || []; }
    catch (cause) { error = cause instanceof Error ? cause.message : "Asset dependencies are unavailable."; }
    finally { loading = false; }
  }
</script>

<section class="asset-workspace">
  <div class="p0-intro"><p class="eyebrow">ASSET INVENTORY</p><h2>Identity, coverage and operational ownership</h2><p>Inventory identity is separate from measured health. Select an asset to inspect authorized service relationships and open its evidence drawer.</p></div>
  <div class="asset-toolbar"><div class="filter-search"><span>⌕</span><input bind:value={query} placeholder="Search hostname, IP, site or owner" aria-label="Search assets" /></div><span class="row-count">{filtered.length} shown · {rows.length} loaded</span></div>
  <div class="asset-layout">
    <section class="panel table-panel"><div class="table-scroll"><table><thead><tr><th>Asset</th><th>Type / OS</th><th>Site / network</th><th>Agent</th><th>Coverage</th><th>Security</th><th>Last seen</th></tr></thead><tbody>{#each filtered as row (row.id)}<tr tabindex="0" class:selected={selected?.id === row.id} on:click={() => inspect(row)} on:keydown={(event) => event.key === "Enter" && inspect(row)}><td><strong>{label(row.name || row.hostname || row.id)}</strong><small>{label(row.ip || row.mac)}</small></td><td>{label(row.asset_type || row.type)}<small>{label(row.operating_system || row.os)}</small></td><td>{label(row.site)}<small>{label(row.network_segment || row.segment)}</small></td><td>{label(row.agent_status || row.collector_state)}</td><td>{label(row.monitoring_coverage || row.coverage || row.freshness)}</td><td>{label(row.security_posture || row.vulnerability_status)}</td><td>{formatTime(String(row.last_seen || row.updated_at || ""))}</td></tr>{/each}</tbody></table></div>{#if !filtered.length}<div class="empty"><strong>No assets returned by this scoped read</strong><p>Inventory absence is not proof of an empty estate; verify discovery and source coverage.</p></div>{/if}</section>
    <aside class="panel asset-detail">
      {#if !selected}<div class="empty"><strong>Select an asset</strong><p>Dependencies and current identity evidence will appear here.</p></div>
      {:else}<div class="panel-head"><div><p class="eyebrow">ASSET DETAIL</p><h3>{label(selected.name || selected.hostname || selected.id)}</h3></div><button class="button" on:click={() => onOpen(selected)}>Open evidence drawer</button></div><dl class="detail-list"><div><span>Asset ID</span><strong>{selected.id}</strong></div><div><span>IP / MAC</span><strong>{label(selected.ip)} · {label(selected.mac)}</strong></div><div><span>Operating system</span><strong>{label(selected.operating_system || selected.os)}</strong></div><div><span>Owner</span><strong>{label(selected.owner)}</strong></div><div><span>Last seen</span><strong>{formatTime(String(selected.last_seen || ""))}</strong></div></dl><h4>Service dependencies</h4>{#if loading}<div class="loading-panel" aria-busy="true"><strong>Reading asset relationships…</strong></div>{:else if error}<div class="notice error" role="alert"><span>{error}</span><button class="button" on:click={() => inspect(selected as Entity)}>Retry</button></div>{:else if services.length}<div class="dependency-list">{#each services as service}<div><strong>{label(service.name || service.service)}</strong><span>{label(service.state || service.health)} · {label(service.criticality)}</span></div>{/each}</div>{:else}<div class="empty"><strong>No service relationships returned</strong><p>This completed read does not establish that the asset has no dependencies.</p></div>{/if}{/if}
    </aside>
  </div>
</section>

<style>
  .asset-workspace { display: grid; gap: 16px; }
  .asset-toolbar { display: flex; align-items: center; gap: 12px; }.asset-toolbar .filter-search { flex: 1; }
  .asset-layout { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(280px, .7fr); gap: 16px; align-items: start; }
  tr.selected { background: var(--elevated); box-shadow: inset 3px 0 var(--accent); }
  .asset-detail { padding: 18px; min-height: 420px; }.asset-detail h4 { margin: 22px 0 10px; }
  .dependency-list { display: grid; gap: 8px; }.dependency-list div { display: grid; gap: 4px; padding: 11px; border: 1px solid var(--border); }.dependency-list span { color: var(--muted); font-size: 11px; }
  @media (max-width: 1000px) { .asset-layout { grid-template-columns: 1fr; } }
  @media (max-width: 600px) { .asset-toolbar { align-items: stretch; flex-direction: column; } }
</style>
