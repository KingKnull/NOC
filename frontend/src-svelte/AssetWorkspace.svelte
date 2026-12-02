<script lang="ts">
  import { onDestroy } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";
  import { parseAssetRelationships, type AssetRelationshipPage } from "./operational-details";
  type Props = { rows?: Entity[]; base?: string; onOpen?: (row: Entity) => void };
  let { rows = [], base = "", onOpen = () => undefined }: Props = $props();
  let selected = $state.raw<Entity | null>(null);
  let relationships = $state.raw<AssetRelationshipPage | null>(null);
  let loading = $state(false);
  let error = $state("");
  let query = $state("");
  let cursor = $state("");
  let history = $state.raw<string[]>([]);
  let read: AbortController | undefined;
  let filtered = $derived(rows.filter((row) => !query.trim() || [row.name, row.hostname, row.ip, row.site, row.owner, row.operating_system].some((value) => String(value || "").toLowerCase().includes(query.trim().toLowerCase()))));
  onDestroy(() => read?.abort());

  function inspect(row: Entity) { selected = row; void loadRelationships(row); onOpen(row); }

  async function loadRelationships(row: Entity, pageCursor = "", trail: string[] = []) {
    read?.abort();
    const controller = new AbortController(), scope = base; read = controller;
    relationships = null; error = ""; loading = true; cursor = pageCursor; history = trail;
    try {
      const params = new URLSearchParams({ limit: "50", ...(pageCursor ? { cursor: pageCursor } : {}) });
      const value = await request<unknown>(`${scope}/assets/${encodeURIComponent(row.id)}/services?${params}`, { signal: controller.signal, cache: "no-store" });
      if (controller.signal.aborted || base !== scope || selected?.id !== row.id || selected.version !== row.version) return;
      relationships = parseAssetRelationships(value, row.id);
    } catch (cause) {
      if (!controller.signal.aborted && base === scope) error = cause instanceof Error ? cause.message : "Asset dependencies are unavailable.";
    } finally { if (!controller.signal.aborted && base === scope) loading = false; }
  }
</script>

<section class="asset-workspace">
  <div class="p0-intro"><p class="eyebrow">ASSET INVENTORY</p><h2>Identity, coverage and operational ownership</h2><p>Inventory identity is separate from measured health. Select an asset to inspect authorized service relationships and open its evidence drawer.</p></div>
  <div class="asset-toolbar"><div class="filter-search"><span>⌕</span><input bind:value={query} placeholder="Filter this page by hostname, IP, site or owner" aria-label="Filter loaded assets" /></div><span class="row-count">{filtered.length} shown · {rows.length} loaded</span></div>
  <div class="asset-layout">
    <section class="panel table-panel"><div class="table-scroll"><table><thead><tr><th>Asset</th><th>Type / OS</th><th>Site / network</th><th>Agent</th><th>Coverage</th><th>Security</th><th>Last seen</th></tr></thead><tbody>{#each filtered as row (row.id)}<tr tabindex="0" class:selected={selected?.id === row.id} onclick={() => inspect(row)} onkeydown={(event) => event.key === "Enter" && inspect(row)}><td><strong>{label(row.name || row.hostname || row.id)}</strong><small>{label(row.ip || row.mac)}</small></td><td>{label(row.asset_type || row.type)}<small>{label(row.operating_system || row.os)}</small></td><td>{label(row.site)}<small>{label(row.network_segment || row.segment)}</small></td><td>{label(row.agent_status || row.collector_state)}</td><td>{label(row.monitoring_coverage || row.coverage || row.freshness)}</td><td>{label(row.security_posture || row.vulnerability_status)}</td><td>{formatTime(String(row.last_seen || row.updated_at || ""))}</td></tr>{/each}</tbody></table></div>{#if !filtered.length}<div class="empty"><strong>No assets returned by this scoped read</strong><p>Inventory absence is not proof of an empty estate; verify discovery and source coverage.</p></div>{/if}</section>
    <aside class="panel asset-detail" aria-label="Asset relationships">
      {#if !selected}
        <div class="empty"><strong>Select an asset</strong><p>Dependencies and current identity evidence will appear here.</p></div>
      {:else}
        <div class="panel-head"><div><p class="eyebrow">ASSET DETAIL</p><h3>{label(selected.name || selected.hostname || selected.id)}</h3></div><button class="button" onclick={() => selected && onOpen(selected)}>Open evidence drawer</button></div>
        <dl class="detail-list">
          <div><span>Asset ID</span><strong>{selected.id}</strong></div>
          <div><span>IP / MAC</span><strong>{label(selected.ip)} · {label(selected.mac)}</strong></div>
          <div><span>Operating system</span><strong>{label(selected.operating_system || selected.os)}</strong></div>
          <div><span>Owner</span><strong>{label(selected.owner)}</strong></div>
          <div><span>Last seen</span><strong>{formatTime(String(selected.last_seen || ""))}</strong></div>
        </dl>
        <h4>Service dependencies</h4>
        {#if loading}
          <div class="loading-panel" aria-busy="true"><strong>Reading asset relationships…</strong></div>
        {:else if error}
          <div class="notice error" role="alert"><span>{error}</span><button class="button" onclick={() => selected && loadRelationships(selected, cursor, history)}>Retry relationships</button></div>
        {:else if relationships}
          <p class="measurement-note">As of {formatTime(relationships.as_of)} · {relationships.scope_limited ? "Site-limited evidence" : "Permitted workspace evidence"}</p>
          {#if relationships.items.length}
            <div class="dependency-list">{#each relationships.items as service (service.id)}
              <div><strong>{label(service.service_name)}</strong><span>{label(service.state)} · {service.catalog_qualification_current ? "Current catalog qualification" : "Catalog unqualified"}</span><span>Component observation: {label(service.component.observed_state)} · {label(service.component.freshness)}</span>{#if service.scope_conflict}<span class="notice">Asset and service scopes conflict; review the relationship.</span>{/if}</div>
            {/each}</div>
          {:else}
            <div class="empty"><strong>No service relationships returned on this page</strong><p>This completed, authorized page does not establish that the asset has no dependencies.</p></div>
          {/if}
          <p class="measurement-note">{relationships.definition}</p>
        {/if}
        <nav class="detail-pagination" aria-label="Asset relationship pages">
          <button class="button" disabled={loading || !history.length} onclick={() => selected && loadRelationships(selected, history.at(-1) || "", history.slice(0, -1))}>Previous relationships</button>
          <span>Page {history.length + 1} · up to 50 links</span>
          <button class="button" disabled={loading || !relationships?.next_cursor} onclick={() => selected && relationships && loadRelationships(selected, relationships.next_cursor, [...history, cursor])}>Next relationships</button>
        </nav>
      {/if}
    </aside>
  </div>
</section>

<style>
  .asset-workspace { display: grid; gap: 16px; }
  .asset-toolbar { display: flex; align-items: center; gap: 12px; }.asset-toolbar .filter-search { flex: 1; }
  .asset-layout { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(280px, .7fr); gap: 16px; align-items: start; }
  tr.selected { background: var(--elevated); box-shadow: inset 3px 0 var(--accent); }
  .asset-detail { padding: 18px; min-height: 420px; }.asset-detail h4 { margin: 22px 0 10px; }
  .asset-detail > .panel-head { padding: 0 0 16px; flex-wrap: wrap; align-items: flex-start; }
  .detail-pagination { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 16px; font-size: 11px; color: var(--muted); }
  .dependency-list { display: grid; gap: 8px; }.dependency-list div { display: grid; gap: 4px; padding: 11px; border: 1px solid var(--border); }.dependency-list span { color: var(--muted); font-size: 11px; }
  @media (max-width: 1000px) { .asset-layout { grid-template-columns: 1fr; } }
  @media (max-width: 600px) { .asset-toolbar { align-items: stretch; flex-direction: column; } }
</style>
