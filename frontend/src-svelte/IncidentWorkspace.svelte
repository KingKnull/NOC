<script lang="ts">
  import { formatTime, label, request, type Entity } from "./api";

  export let rows: Entity[] = [];
  export let base = "";
  export let onOpen: (row: Entity) => void = () => undefined;

  type Coordination = { command?: Record<string, unknown>; workstreams?: Entity[]; entries?: Entity[]; tasks?: Entity[]; [key: string]: unknown };
  let selected: Entity | null = null;
  let coordination: Coordination | null = null;
  let loading = false;
  let error = "";
  $: activeWorkstreams = coordination?.workstreams || coordination?.tasks || [];

  async function inspect(row: Entity) {
    selected = row; coordination = null; error = ""; loading = true; onOpen(row);
    try { coordination = await request<Coordination>(`${base}/incidents/${encodeURIComponent(row.id)}/coordination`); }
    catch (cause) { error = cause instanceof Error ? cause.message : "Incident coordination is unavailable."; }
    finally { loading = false; }
  }
</script>

<section class="incident-workspace">
  <div class="p0-intro"><p class="eyebrow">INCIDENT COMMAND</p><h2>Coordinate impact, evidence and restoration</h2><p>Incident records remain separate from alerts. Select an incident to read its current command, workstreams and append-only coordination entries.</p></div>
  <div class="incident-layout"><section class="panel incident-list"><div class="panel-head"><div><p class="eyebrow">OPEN INCIDENTS</p><h3>{rows.length} scoped record{rows.length === 1 ? "" : "s"}</h3></div></div>{#each rows as row (row.id)}<button class:active={selected?.id === row.id} class="p0-record" on:click={() => inspect(row)}><span class="severity warning"></span><span><strong>{label(row.name || row.summary || row.id)}</strong><small>{label(row.owner || row.site)} · {formatTime(String(row.updated_at || row.observed_at || ""))}</small></span><span class="state">{label(row.state || row.severity)}</span></button>{/each}{#if !rows.length}<div class="empty"><strong>No incident records returned</strong><p>An empty incident list does not prove the absence of impact; check alert and collection coverage.</p></div>{/if}</section>
    <section class="panel incident-detail">{#if !selected}<div class="empty"><strong>Select an incident</strong><p>The command context, linked workstreams and recent decisions will appear here.</p></div>{:else}<div class="panel-head"><div><p class="eyebrow">SELECTED INCIDENT</p><h3>{label(selected.name || selected.summary || selected.id)}</h3></div><button class="button" on:click={() => onOpen(selected)}>Open evidence drawer</button></div><div class="incident-facts"><div><span>Severity</span><strong>{label(selected.severity)}</strong></div><div><span>State</span><strong>{label(selected.state)}</strong></div><div><span>Owner</span><strong>{label(selected.owner)}</strong></div><div><span>Last update</span><strong>{formatTime(String(selected.updated_at || ""))}</strong></div></div>{#if loading}<div class="loading-panel" aria-busy="true"><strong>Reading coordination evidence…</strong></div>{:else if error}<div class="notice error" role="alert"><strong>Coordination unavailable</strong><span>{error}</span><button class="button" on:click={() => inspect(selected as Entity)}>Retry</button></div>{:else if coordination}<section class="coordination-section"><h4>Current command</h4><dl class="detail-list"><div><span>Command state</span><strong>{label(coordination.command?.state)}</strong></div><div><span>Commander</span><strong>{label(coordination.command?.commander_name || coordination.command?.commander_id)}</strong></div><div><span>Communications owner</span><strong>{label(coordination.command?.communications_owner_name || coordination.command?.communications_owner_id)}</strong></div><div><span>Next update</span><strong>{formatTime(String(coordination.command?.next_update_at || ""))}</strong></div></dl><h4>Workstreams and commitments</h4>{#if activeWorkstreams.length}<div class="workstream-list">{#each activeWorkstreams as task}<div><span><strong>{label(task.name || task.title || task.id)}</strong><small>{label(task.kind || task.owner || task.lead_id)}</small></span><span class="state">{label(task.state || task.status)} · {formatTime(String(task.due_at || task.deadline || ""))}</span></div>{/each}</div>{:else}<div class="empty"><strong>No workstreams returned</strong><p>This is a complete coordination read; no workstream evidence was returned.</p></div>{/if}{#if coordination.entries?.length}<h4>Recent decisions</h4><div class="decision-list">{#each coordination.entries.slice(0, 8) as entry}<article><strong>{label(entry.type || entry.action || "Coordination entry")}</strong><span>{label(entry.body || entry.evidence || entry.reason)}</span><small>{formatTime(String(entry.created_at || entry.observed_at || ""))}</small></article>{/each}</div>{/if}</section>{/if}{/if}</section></div>
</section>

<style>
  .incident-workspace { display: grid; gap: 16px; }
  .incident-layout { display: grid; grid-template-columns: minmax(280px, .85fr) minmax(0, 1.4fr); gap: 16px; align-items: start; }
  .incident-list { overflow: hidden; }
  .incident-list .p0-record.active { background: var(--elevated); box-shadow: inset 3px 0 var(--accent); }
  .incident-detail { min-height: 430px; padding: 20px; }
  .incident-facts { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; margin: 18px 0; }
  .incident-facts div { border: 1px solid var(--border); padding: 12px; display: grid; gap: 6px; }
  .incident-facts span, .workstream-list small, .decision-list small { color: var(--muted); font-size: 11px; }
  .coordination-section { border-top: 1px solid var(--border); padding-top: 18px; }
  .coordination-section h4 { margin: 18px 0 10px; }
  .workstream-list, .decision-list { display: grid; gap: 8px; }
  .workstream-list > div { display: flex; justify-content: space-between; gap: 12px; padding: 12px; border: 1px solid var(--border); }
  .workstream-list span:first-child { display: grid; gap: 5px; }
  .decision-list article { display: grid; gap: 5px; padding: 10px 0; border-bottom: 1px solid var(--border); }
  @media (max-width: 900px) { .incident-layout { grid-template-columns: 1fr; } .incident-facts { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
