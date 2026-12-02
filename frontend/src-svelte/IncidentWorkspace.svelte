<script lang="ts">
  import { onDestroy } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";
  import { parseIncidentCoordination, type IncidentCoordination } from "./operational-details";

  type Props = { rows?: Entity[]; base?: string; onOpen?: (row: Entity) => void };
  let { rows = [], base = "", onOpen = () => undefined }: Props = $props();
  let selected = $state.raw<Entity | null>(null);
  let coordination = $state.raw<IncidentCoordination | null>(null);
  type RootCauseResult = {
    scoring_model?: string;
    limitations?: string;
    items?: Array<{ alert_id: string; asset_name?: string; site?: string; severity?: string; state?: string; summary?: string; score: number; factors?: string[] }>;
  };
  let rootCause = $state.raw<RootCauseResult | null>(null);
  let loading = $state(false);
  let error = $state("");
  let cursor = $state("");
  let history = $state.raw<string[]>([]);
  let revision = $state<number | null>(null);
  let read: AbortController | undefined;
  onDestroy(() => read?.abort());

  function inspect(row: Entity) { selected = row; revision = null; void loadCoordination(row); onOpen(row); }
  function refresh() { if (selected) { revision = null; void loadCoordination(selected); } }

  async function loadCoordination(row: Entity, pageCursor = "", trail: string[] = []) {
    read?.abort();
    const controller = new AbortController(), scope = base; read = controller;
    coordination = null; error = ""; loading = true; cursor = pageCursor; history = trail;
    if (!pageCursor) rootCause = null;
    try {
      const params = pageCursor ? `?${new URLSearchParams({ before_version: pageCursor })}` : "";
      const [value, rcValue] = await Promise.all([
        request<unknown>(`${scope}/incidents/${encodeURIComponent(row.id)}/coordination${params}`, { signal: controller.signal, cache: "no-store" }),
        !pageCursor ? request<RootCauseResult>(`${scope}/incidents/${encodeURIComponent(row.id)}/root-cause`, { signal: controller.signal, cache: "no-store" }).catch(() => null) : Promise.resolve(rootCause),
      ]);
      if (controller.signal.aborted || base !== scope || selected?.id !== row.id || selected.version !== row.version) return;
      const result = parseIncidentCoordination(value, row);
      if (pageCursor && revision !== null && result.incident_version !== revision) throw new Error("The incident changed while paging. Refresh coordination to read the current revision.");
      coordination = result; revision = result.incident_version;
      if (!pageCursor) rootCause = rcValue;
    } catch (cause) {
      if (!controller.signal.aborted && base === scope) error = cause instanceof Error ? cause.message : "Incident coordination is unavailable.";
    } finally { if (!controller.signal.aborted && base === scope) loading = false; }
  }
</script>

<section class="incident-workspace">
  <div class="p0-intro"><p class="eyebrow">INCIDENT COMMAND</p><h2>Coordinate impact, evidence and restoration</h2><p>Incident records remain separate from alerts. Select an incident to read its current command, workstreams and append-only coordination entries.</p></div>
  <div class="incident-layout"><section class="panel incident-list"><div class="panel-head"><div><p class="eyebrow">OPEN INCIDENTS</p><h3>{rows.length} scoped record{rows.length === 1 ? "" : "s"}</h3></div></div>{#each rows as row (row.id)}<button class:active={selected?.id === row.id} class="p0-record" onclick={() => inspect(row)}><span class="severity warning"></span><span><strong>{label(row.name || row.summary || row.id)}</strong><small>{label(row.owner || row.site)} · {formatTime(String(row.updated_at || row.observed_at || ""))}</small></span><span class="state">{label(row.state || row.severity)}</span></button>{/each}{#if !rows.length}<div class="empty"><strong>No incident records returned</strong><p>An empty incident list does not prove the absence of impact; check alert and collection coverage.</p></div>{/if}</section>
    <section class="panel incident-detail" aria-label="Incident coordination">
      {#if !selected}
        <div class="empty"><strong>Select an incident</strong><p>The command context, linked workstreams and recent decisions will appear here.</p></div>
      {:else}
        <div class="panel-head"><div><p class="eyebrow">SELECTED INCIDENT</p><h3>{label(selected.name || selected.summary || selected.id)}</h3></div><button class="button" onclick={() => selected && onOpen(selected)}>Open evidence drawer</button><button class="button" onclick={refresh} disabled={loading}>Refresh coordination</button></div>
        <div class="incident-facts">
          <div><span>Severity</span><strong>{label(selected.severity)}</strong></div>
          <div><span>State</span><strong>{label(selected.state)}</strong></div>
          <div><span>Owner</span><strong>{label(selected.owner)}</strong></div>
          <div><span>Last update</span><strong>{formatTime(String(selected.updated_at || ""))}</strong></div>
        </div>
        {#if loading}
          <div class="loading-panel" aria-busy="true"><strong>Reading coordination evidence…</strong></div>
        {:else if error}
          <div class="notice error" role="alert"><strong>Coordination unavailable</strong><span>{error}</span><button class="button" onclick={() => selected && loadCoordination(selected, cursor, history)}>Retry coordination</button></div>
        {:else if coordination}
          <p class="measurement-note">Incident revision {coordination.incident_version} · as of {formatTime(coordination.as_of)}{#if coordination.incident_version !== selected.version} · Queue revision {selected.version}; refresh the queue before a response action.{/if}</p>
          <section class="coordination-section">
            <h4>Current command</h4>
            {#if Object.keys(coordination.major).length}
              <dl class="detail-list">
                <div><span>Major command</span><strong>{coordination.major.active === true ? "Active" : coordination.major.active === false ? "Stood down" : "Not recorded"}</strong></div>
                <div><span>Commander</span><strong>{label(coordination.major.commander_name || coordination.major.commander_id)}</strong></div>
                <div><span>Communications owner</span><strong>{label(coordination.major.communications_lead_name || coordination.major.communications_lead_id)}</strong></div>
                <div><span>Next update</span><strong>{formatTime(String(coordination.major.next_update_at || ""))}{#if coordination.major.update_overdue === true} · Overdue{/if}</strong></div>
                <div><span>Membership authority</span><strong>{label(coordination.major.membership_status)}</strong></div>
              </dl>
            {:else}<p class="notice">No major command recorded at this incident revision.</p>{/if}
            <h4>Workstreams and commitments</h4>
            {#if coordination.workstreams.length}
              <div class="workstream-list">{#each coordination.workstreams as task (task.id)}<div><span><strong>{label(task.name || task.id)}</strong><small>{label(task.kind)} · {label(task.lead_name || task.lead_id)}</small></span><span class="state">{label(task.state)} · {formatTime(String(task.due_at || ""))}{#if task.overdue === true} · Overdue{/if}</span></div>{/each}</div>
            {:else}<div class="empty"><strong>No workstreams returned</strong><p>No workstream evidence was returned at this incident revision.</p></div>{/if}
            <h4>Coordination history</h4>
            {#if coordination.items.length}
              <div class="decision-list">{#each coordination.items as entry (entry.id)}<article><strong>{entry.action.replaceAll("-", " ")}</strong><span>{label(entry.body || entry.evidence || entry.reason)}</span><small>{entry.author} · {formatTime(entry.at)} · revision {entry.incident_version}</small></article>{/each}</div>
            {:else}<div class="empty"><strong>No coordination entries returned on this page</strong><p>Only entries authorized for the current audience are returned.</p></div>{/if}
          </section>
        {/if}
        {#if rootCause}
          <section class="coordination-section" aria-label="Deterministic root-cause hypotheses">
            <h4>Causal hypotheses ({label(rootCause.scoring_model)})</h4>
            {#if rootCause.items?.length}
              <div class="decision-list">
                {#each rootCause.items as cand (cand.alert_id)}
                  <article>
                    <strong>{label(cand.summary || cand.alert_id)} · score {cand.score}</strong>
                    <span>{label(cand.asset_name)} ({label(cand.site)}) · {label(cand.severity)} / {label(cand.state)}</span>
                    <small>{cand.factors?.length ? cand.factors.join(", ").replaceAll("_", " ") : "Rule correlation"}</small>
                  </article>
                {/each}
              </div>
            {:else}
              <div class="empty"><strong>No candidate upstream or service-shared hypotheses matched</strong></div>
            {/if}
            <p class="measurement-note">{label(rootCause.limitations)}</p>
          </section>
        {/if}
        <nav class="detail-pagination" aria-label="Coordination history pages">
          <button class="button" disabled={loading || !history.length} onclick={() => selected && loadCoordination(selected, history.at(-1) || "", history.slice(0, -1))}>Newer coordination</button>
          <span>Page {history.length + 1} · up to 200 entries</span>
          <button class="button" disabled={loading || !coordination?.next_cursor} onclick={() => selected && coordination && loadCoordination(selected, coordination.next_cursor, [...history, cursor])}>Older coordination</button>
        </nav>
      {/if}
    </section>
  </div>
</section>

<style>
  .incident-workspace { display: grid; gap: 16px; }
  .incident-layout { display: grid; grid-template-columns: minmax(280px, .85fr) minmax(0, 1.4fr); gap: 16px; align-items: start; }
  .incident-list { overflow: hidden; }
  .incident-list .p0-record.active { background: var(--elevated); box-shadow: inset 3px 0 var(--accent); }
  .incident-detail { min-height: 430px; padding: 20px; }
  .incident-detail > .panel-head { padding: 0 0 16px; flex-wrap: wrap; align-items: flex-start; }
  .incident-facts { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; margin: 18px 0; }
  .incident-facts div { border: 1px solid var(--border); padding: 12px; display: grid; gap: 6px; }
  .incident-facts span, .workstream-list small, .decision-list small { color: var(--muted); font-size: 11px; }
  .detail-pagination { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 16px; font-size: 11px; color: var(--muted); }
  .coordination-section { border-top: 1px solid var(--border); padding-top: 18px; }
  .coordination-section h4 { margin: 18px 0 10px; }
  .workstream-list, .decision-list { display: grid; gap: 8px; }
  .workstream-list > div { display: flex; justify-content: space-between; gap: 12px; padding: 12px; border: 1px solid var(--border); }
  .workstream-list span:first-child { display: grid; gap: 5px; }
  .decision-list article { display: grid; gap: 5px; padding: 10px 0; border-bottom: 1px solid var(--border); }
  @media (max-width: 900px) { .incident-layout { grid-template-columns: 1fr; } .incident-facts { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
