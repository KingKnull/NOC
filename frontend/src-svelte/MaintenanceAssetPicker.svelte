<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { request, type Entity, type Membership } from "./api";
  import { parseAssetPage } from "./changes";
  import type { DutyPage } from "./duty";
  interface Props {
    base: string;
    membership: Membership;
    site?: string;
    busy?: boolean;
    onSelect?: (asset: Entity | null) => void;
  }

  let {
    base,
    membership,
    site = "",
    busy = false,
    onSelect = () => undefined
  }: Props = $props();
  let page = $state.raw<DutyPage | null>(null), error = $state(""), query = $state(""), applied = $state(""), cursor = "", selected = $state("");
  let history = $state.raw<string[]>([]);
  let alive = false, loading = $state(true), read: AbortController | null = null;
  onMount(() => { alive = true; void load(); });
  onDestroy(() => { alive = false; read?.abort(); });

  function clear() { selected = ""; onSelect(null); }
  async function load() {
    read?.abort(); const controller = new AbortController(); read = controller;
    loading = true; page = null; error = ""; clear();
    try {
      if (new TextEncoder().encode(applied).length > 256) throw new Error("Asset search must be at most 256 UTF-8 bytes.");
      const params = new URLSearchParams({ limit: "50", sort: "id", ...(applied ? { q: applied } : {}), ...(site ? { site } : {}), ...(cursor ? { cursor } : {}) });
      const raw = await request<unknown>(`${base}/assets?${params}`, { signal: controller.signal, cache: "no-store" });
      if (alive && !controller.signal.aborted) {
        const parsed = parseAssetPage(raw, membership);
        if (site && parsed.items.some(row => row.site !== site)) throw new Error("The asset lookup does not match the selected site.");
        page = parsed;
      }
    } catch (cause) { if (alive && !controller.signal.aborted) error = cause instanceof Error ? cause.message : "Asset lookup unavailable."; }
    finally { if (alive && !controller.signal.aborted) loading = false; }
  }
  function search() { applied = query.trim(); cursor = ""; history = []; void load(); }
  function next() { if (!page?.next_cursor) return; history = [...history, cursor]; cursor = page.next_cursor; void load(); }
  function previous() { if (!history.length) return; cursor = history[history.length - 1]; history = history.slice(0, -1); void load(); }
  function choose() { onSelect(page?.items.find(row => row.id === selected) || null); }
</script>

<fieldset class="asset-picker" disabled={busy}>
  <legend>Exact maintenance target</legend>
  <div class="lookup-controls"><label>Search permitted assets<input type="search" bind:value={query} maxlength="256" oninput={clear} /></label><button class="button" type="button" onclick={search}>Search assets</button></div>
  <label>Asset in scope<select bind:value={selected} aria-label="Asset in scope" onchange={choose} disabled={loading || !page?.items.length || query.trim() !== applied} required><option value="">Choose an asset</option>{#each page?.items || [] as asset (asset.id)}<option value={asset.id}>{asset.name} · {asset.site} · {asset.ip || asset.id}</option>{/each}</select></label>
  {#if loading}<p role="status">Reading permitted assets…</p>{:else if error}<div class="notice error" role="alert"><span>{error}</span><button class="button" type="button" onclick={load}>Retry asset lookup</button></div>{:else if page}<p class="muted">Asset page {history.length + 1} · {page.items.length} records · {page.next_cursor ? "more available" : "end of scoped sequence"}. Search: {applied || "all permitted assets"}.</p>{#if !page.items.length}<p>No permitted assets on this results page.</p>{/if}{/if}
  {#if query.trim() !== applied}<p class="muted">Apply the asset search before selecting a target.</p>{/if}
  <div class="lookup-controls"><button class="button" type="button" disabled={loading || !history.length} onclick={previous}>Previous asset page</button><button class="button" type="button" disabled={loading || !page?.next_cursor} onclick={next}>Next asset page</button></div>
</fieldset>

<style>
  .asset-picker { margin: 12px 0 20px; padding: 16px; border: 1px solid var(--border); border-radius: 5px; min-width: 0; }.asset-picker legend { padding: 0 6px; color: var(--text); font-size: 13px; }
  .lookup-controls { display: flex; align-items: end; gap: 12px; margin: 12px 0; flex-wrap: wrap; }label { display: grid; gap: 8px; color: var(--muted); font-size: 12px; min-width: 0; }.lookup-controls label { flex: 1; min-width: 150px; }input, select { min-width: 0; width: 100%; border: 1px solid var(--border); color: var(--text); background: var(--elevated); border-radius: 5px; padding: 10px; font: inherit; }.asset-picker p { font-size: 12px; color: var(--muted); line-height: 1.65; }button:focus-visible, input:focus-visible, select:focus-visible { outline: 2px solid var(--color-brand-primary); outline-offset: 3px; }
  @media (max-width: 600px) { .lookup-controls { align-items: stretch; flex-direction: column; } }
</style>
