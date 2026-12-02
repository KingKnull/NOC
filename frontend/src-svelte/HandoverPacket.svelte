<script lang="ts">
  import { formatTime, label } from "./api";
  import { packetGroups, type Packet, type PacketGroup } from "./changes";
  type Props = { packet: Packet; totals?: Record<string, number>; capturedAt: string; frozen?: boolean };
  let { packet, totals = {}, capturedAt, frozen = true }: Props = $props();
  let group = $state<PacketGroup>("incidents");
  let page = $state(0);
  const names: Record<PacketGroup, string> = { incidents: "Incidents", alerts: "Alerts", maintenance: "Maintenance", problems: "Problems", incident_workstreams: "Incident commitments", problem_tasks: "Corrective tasks" };
  let rows = $derived(packet[group]);
  let shown = $derived((rows || []).slice(page * 20, (page + 1) * 20));
  function choose(next: PacketGroup) { group = next; page = 0; }
</script>

<section class="packet" aria-label={frozen ? "Frozen handover packet" : "Current bounded context"}>
  <header><p class="eyebrow">{frozen ? "CAPTURED EVIDENCE" : "CURRENT CONTEXT · SEPARATE READ"}</p><h3>{frozen ? "Frozen shift packet" : "Current operational context"}</h3><p>{frozen ? "Captured" : "Read"} {formatTime(capturedAt)}. {frozen ? "Records reflect capture time and current permitted audience/site filtering." : "The snapshot returns at most 200 records per collection; missing tasks are not inferred from this read."}</p></header>
  <div class="packet-groups" role="group" aria-label="Packet categories">{#each packetGroups as category}<button class="button" aria-pressed={group === category} onclick={() => choose(category)}>{names[category]} <span>{packet[category]?.length ?? "—"}</span></button>{/each}</div>
  <h4>{names[group]}</h4>
  {#if rows === undefined}<p class="notice" role="status">This category was not captured or returned. It does not establish an empty queue.</p>
  {:else}<p class="muted">{rows.length} {frozen ? "captured" : "returned"} records{!frozen && totals[group] !== undefined ? ` / ${totals[group]} scoped records` : ""}. {rows.length ? `Showing ${page * 20 + 1}–${page * 20 + shown.length}.` : ""}</p>
    {#if !rows.length}<p>No records in this {frozen ? "captured category" : "returned category"}. This is not a health or recovery assessment.</p>
    {:else}<div class="packet-records">{#each shown as row (row.id)}<details><summary><span><strong>{label(row.name || row.summary || row.objective || row.id)}</strong><small>{label(row.state || row.status)} · {label(row.owner || row.lead_name || row.site)}</small></span><span>{formatTime(String(row.due_at || row.updated_at || row.created_at || ""))}</span></summary><dl><div><dt>Record ID</dt><dd>{row.id}</dd></div><div><dt>Entity / site</dt><dd>{label(row.asset_name || row.incident_id || row.site)}</dd></div><div><dt>Owner / lead</dt><dd>{label(row.owner || row.lead_name || row.lead_id || row.owner_id)}</dd></div><div><dt>Deadline / expiry</dt><dd>{formatTime(String(row.due_at || row.ends_at || ""))}</dd></div></dl><details class="fields"><summary>Permitted captured fields</summary><pre>{JSON.stringify(row, null, 2)}</pre></details></details>{/each}</div>{/if}
    <nav class="packet-pages" aria-label="Packet record pages"><button class="button" disabled={!page} onclick={() => page--}>Previous packet records</button><button class="button" disabled={(page + 1) * 20 >= rows.length} onclick={() => page++}>Next packet records</button></nav>
  {/if}
</section>

<style>
  .packet { min-width: 0; padding: 20px; }.packet header p:not(.eyebrow), .packet > p { color: var(--muted); font-size: 12px; line-height: 1.65; }h3 { margin: 8px 0; }h4 { margin: 22px 0 10px; }
  .packet-groups { display: flex; gap: 8px; flex-wrap: wrap; margin: 16px 0; }.packet-groups button { font-size: 12px; }.packet-groups button[aria-pressed="true"] { border-color: var(--color-brand-primary); box-shadow: inset 0 -2px var(--color-brand-primary); }.packet-groups span { margin-left: 7px; font-variant-numeric: tabular-nums; }.packet-records { display: grid; gap: 8px; }.packet-records > details { border: 1px solid var(--border); border-radius: 5px; padding: 12px; }summary { cursor: pointer; overflow-wrap: anywhere; }.packet-records > details > summary { display: flex; gap: 12px; justify-content: space-between; font-size: 12px; }.packet-records > details > summary > span:first-child { min-width: 0; flex: 1; }strong, small { display: block; }small, summary > span:last-child { color: var(--muted); margin-top: 5px; }dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; font-size: 12px; }dt { color: var(--muted); }dd { margin: 6px 0 0; overflow-wrap: anywhere; }.fields { margin-top: 14px; font-size: 12px; color: var(--muted); }pre { max-height: 320px; white-space: pre-wrap; overflow-wrap: anywhere; overflow: auto; }.packet-pages { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 16px; }button:focus-visible, summary:focus-visible { outline: 2px solid var(--color-brand-primary); outline-offset: 3px; }
  @media (max-width: 600px) { .packet { padding: 14px; }dl { grid-template-columns: 1fr; }.packet-records > details > summary { flex-direction: column; } }
</style>
