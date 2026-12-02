<script lang="ts">
  import { onMount } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";

  interface Props {
    base: string;
  }

  let { base }: Props = $props();

  type Snapshot = {
    snapshot_id: string;
    revision: number;
    recorded_at: string;
    origin?: { kind?: string; resource_id?: string; site?: string };
  };

  type CompareDiffItem = {
    profile_id?: string;
    source_row_id?: string;
    kind?: string;
    changed_fields?: string[];
  };

  type CompareResult = {
    from_snapshot: Snapshot;
    to_snapshot: Snapshot;
    counts: Record<string, number>;
    items: CompareDiffItem[];
    limitations?: string;
  };

  let snapshots = $state.raw<Snapshot[]>([]);
  let fromID = $state("");
  let toID = $state("");
  let compare = $state.raw<CompareResult | null>(null);
  let loading = $state(false);
  let comparing = $state(false);
  let error = $state("");
  let limitations = $state("");

  async function loadSnapshots() {
    loading = true;
    error = "";
    try {
      const res = await request<{ items?: Snapshot[]; limitations?: string }>(`${base}/topology/history/snapshots?limit=50`, { cache: "no-store" });
      snapshots = res.items || [];
      limitations = res.limitations || "";
      if (snapshots.length >= 2) {
        fromID = snapshots[1].snapshot_id;
        toID = snapshots[0].snapshot_id;
      } else if (snapshots.length === 1) {
        fromID = snapshots[0].snapshot_id;
        toID = snapshots[0].snapshot_id;
      }
    } catch (cause) {
      error = cause instanceof Error ? cause.message : "Topology snapshot history unavailable.";
    } finally {
      loading = false;
    }
  }

  async function runCompare() {
    if (!fromID || !toID) return;
    comparing = true;
    error = "";
    try {
      const q = new URLSearchParams({ from_snapshot_id: fromID, to_snapshot_id: toID, limit: "100" });
      compare = await request<CompareResult>(`${base}/topology/history/compare?${q}`, { cache: "no-store" });
    } catch (cause) {
      compare = null;
      error = cause instanceof Error ? cause.message : "Snapshot comparison failed.";
    } finally {
      comparing = false;
    }
  }

  onMount(loadSnapshots);
</script>

<section class="topo-history panel" aria-label="Topology snapshot history and diff">
  <div class="th-head">
    <div>
      <p class="eyebrow">TOPOLOGY SNAPSHOT HISTORY</p>
      <h3>Compare bounded LLDP/CDP generations</h3>
    </div>
    <button class="button" type="button" onclick={loadSnapshots} disabled={loading}>{loading ? "Refreshing…" : "Refresh snapshots"}</button>
  </div>

  {#if limitations}<p class="muted">{limitations}</p>{/if}
  {#if error}<div class="notice error" role="alert"><strong>Topology history unavailable</strong><span>{error}</span></div>{/if}

  {#if loading}
    <p class="muted" role="status">Reading retained topology generations…</p>
  {:else if !snapshots.length}
    <div class="empty"><strong>No retained topology snapshots returned</strong><p>Approved LLDP/CDP batches populate versioned topology snapshots here.</p></div>
  {:else}
    <div class="compare-controls">
      <label>Baseline snapshot (older revision)
        <select bind:value={fromID}>
          {#each snapshots as snap (snap.snapshot_id)}
            <option value={snap.snapshot_id}>rev {snap.revision} · {formatTime(snap.recorded_at)} · {label(snap.origin?.site || snap.origin?.kind)}</option>
          {/each}
        </select>
      </label>
      <label>Target snapshot (newer revision)
        <select bind:value={toID}>
          {#each snapshots as snap (snap.snapshot_id)}
            <option value={snap.snapshot_id}>rev {snap.revision} · {formatTime(snap.recorded_at)} · {label(snap.origin?.site || snap.origin?.kind)}</option>
          {/each}
        </select>
      </label>
      <button class="button primary" type="button" disabled={comparing || !fromID || !toID} onclick={runCompare}>
        {comparing ? "Comparing…" : "Compare snapshots"}
      </button>
    </div>

    {#if compare}
      <div class="diff-kpis">
        {#each [["Added", "added"], ["No longer selected", "no_longer_selected"], ["Observation changed", "observation_changed"], ["Evidence refreshed", "evidence_refreshed"], ["Unchanged", "unchanged"]] as [title, key]}
          <div class="dkpi"><span>{title}</span><strong>{compare.counts?.[key] ?? 0}</strong></div>
        {/each}
      </div>
      {#if compare.items?.length}
        <div class="table-scroll"><table><thead><tr><th>Change kind</th><th>Source row / Profile</th><th>Changed fields</th></tr></thead><tbody>
          {#each compare.items as item}
            <tr>
              <td><span class="state">{label(item.kind)}</span></td>
              <td><strong>{label(item.source_row_id)}</strong><small>{label(item.profile_id)}</small></td>
              <td>{item.changed_fields?.length ? item.changed_fields.join(", ") : "Link set changed"}</td>
            </tr>
          {/each}
        </tbody></table></div>
      {:else}<div class="empty"><strong>No link changes between selected snapshots</strong></div>{/if}
    {/if}
  {/if}
</section>

<style>
  .topo-history { padding: 14px; display: grid; gap: 12px; }
  .th-head { display: flex; justify-content: space-between; align-items: center; gap: 10px; flex-wrap: wrap; }
  .th-head h3 { margin: 2px 0 0; }
  .compare-controls { display: flex; flex-wrap: wrap; gap: 10px; align-items: end; }
  .compare-controls label { display: grid; gap: 4px; font-size: 12px; flex: 1 1 240px; }
  .compare-controls select { padding: 8px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); }
  .diff-kpis { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 8px; }
  .dkpi { border: 1px solid var(--border); border-radius: 6px; padding: 8px 10px; background: var(--bg); display: grid; gap: 2px; }
  .dkpi span { color: var(--muted); font-size: 11px; }
  .dkpi strong { font-size: 16px; font-variant-numeric: tabular-nums; }
  @media (max-width: 760px) { .diff-kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
