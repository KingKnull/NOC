<script lang="ts">
  import { untrack } from "svelte";
  import { formatTime, label, request, type Entity, type Membership } from "./api";
  import { formatDurationSeconds } from "./charts";

  interface Props {
    membership: Membership;
  }

  let { membership }: Props = $props();

  type ReportKind = "incidents" | "outcomes" | "acknowledgements" | "coverage" | "sla" | "mttd" | "noise" | "paging";
  let kind = $state<ReportKind>("incidents");
  let site = $state("");
  const defaultFrom = new Date(Date.now() - 7 * 86400_000).toISOString().slice(0, 19) + "Z";
  const defaultTo = new Date().toISOString().slice(0, 19) + "Z";
  let from = $state(defaultFrom);
  let to = $state(defaultTo);

  let report = $state.raw<Record<string, unknown> | null>(null);
  let loading = $state(false);
  let error = $state("");

  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}/reports/${kind}`);
  let queryString = $derived.by(() => {
    const p = new URLSearchParams();
    if (site.trim()) p.set("site", site.trim());
    if (kind !== "coverage") {
      p.set("from", from.trim());
      p.set("to", to.trim());
    }
    return p.toString();
  });
  let items = $derived(Array.isArray(report?.items) ? (report.items as Entity[]) : []);
  let stats = $derived((report?.summary && typeof report.summary === "object" ? report.summary : {}) as Record<string, unknown>);

  async function runReport() {
    loading = true;
    error = "";
    try {
      const sep = queryString ? `?${queryString}` : "";
      report = await request<Record<string, unknown>>(`${base}${sep}`, { cache: "no-store" });
    } catch (cause) {
      report = null;
      error = cause instanceof Error ? cause.message : "Report read failed.";
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const dep = `${membership.id}:${kind}`;
    if (dep) untrack(() => void runReport());
  });
</script>

<section class="reports-shell" aria-label="Scoped evidence reports">
  <form class="panel rep-controls" onsubmit={(e) => { e.preventDefault(); void runReport(); }}>
    <label>Report kind
      <select bind:value={kind}>
        <option value="incidents">Incident MTTR &amp; closure cohort</option>
        <option value="outcomes">Approved incident outcomes (MTTD/MTTR)</option>
        <option value="acknowledgements">Human alert acknowledgement latency</option>
        <option value="coverage">Monitoring check coverage snapshot</option>
        <option value="sla">Service SLA compliance cohort</option>
        <option value="mttd">Mean time to detect (MTTD cohort)</option>
        <option value="noise">Alert noise &amp; dedup effectiveness</option>
        <option value="paging">Paging delivery &amp; engagement</option>
      </select>
    </label>
    {#if kind !== "coverage"}
      <label>From (RFC3339 UTC)<input required bind:value={from} /></label>
      <label>To (RFC3339 UTC)<input required bind:value={to} /></label>
    {/if}
    <label>Site scope (optional)<input bind:value={site} placeholder={membership.sites?.join(", ") || "All permitted sites"} /></label>
    <button class="button primary" disabled={loading}>{loading ? "Loading…" : "Run report"}</button>
    <a class="button" href={`${base}?${queryString ? queryString + "&" : ""}format=csv`} download={`aether-${kind}-report.csv`}>Export CSV</a>
  </form>

  {#if error}<div class="notice error" role="alert"><strong>Report error</strong><span>{error}</span></div>
  {:else if loading}<div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Computing report cohort…</strong></div>
  {:else if report}
    <div class="rep-kpis">
      <article class="kpi"><span>Report ID</span><strong class="mono">{String(report.report_id || "").slice(0, 8)}</strong><small>Formula: {label(report.formula_version || report.kind)}</small></article>
      <article class="kpi"><span>Returned items</span><strong>{items.length}</strong><small>{report.truncated ? "Truncated to limit" : "Complete permitted cohort"}</small></article>
      {#if kind === "coverage"}
        <article class="kpi"><span>Profiled / Covered assets</span><strong>{String(stats.profiled_assets ?? 0)} / {String(stats.covered_assets ?? 0)}</strong><small>Unprofiled: {String(stats.unprofiled_assets ?? 0)}</small></article>
        <article class="kpi"><span>Current checks</span><strong>{String(stats.current_checks ?? 0)} / {String(stats.expected_checks ?? 0)}</strong><small>As of {formatTime(String(report.as_of || ""))}</small></article>
      {:else if kind === "acknowledgements"}
        <article class="kpi"><span>Ack samples</span><strong>{String(stats.acknowledged_samples ?? stats.samples ?? 0)}</strong><small>Unacked: {String(stats.unacknowledged ?? 0)}</small></article>
        <article class="kpi"><span>Mean time to ack</span><strong>{stats.mean_seconds !== undefined && stats.mean_seconds !== null ? formatDurationSeconds(Number(stats.mean_seconds)) : "Unmeasured"}</strong><small>As of {formatTime(String(report.as_of || ""))}</small></article>
      {:else if kind === "sla"}
        <article class="kpi"><span>Compliant / Breached</span><strong>{String(stats.compliant_services ?? 0)} / {String(stats.breached_services ?? 0)}</strong><small>Active SLOs: {String(stats.with_active_slo ?? 0)} · Unmeasured: {String(stats.insufficient_evidence_services ?? 0)}</small></article>
        <article class="kpi"><span>Mean availability</span><strong>{typeof stats.mean_measured_availability_pct === "number" ? `${stats.mean_measured_availability_pct.toFixed(2)}%` : "Insufficient evidence"}</strong><small>As of {formatTime(String(report.as_of || ""))}</small></article>
      {:else if kind === "mttd"}
        <article class="kpi"><span>Detection samples</span><strong>{String(stats.detection_samples ?? 0)} / {String(stats.cohort_alerts ?? 0)}</strong><small>Missing obs: {String(stats.missing_observation ?? 0)} · Source clocks: {String(stats.source_event_clocks ?? 0)}</small></article>
        <article class="kpi"><span>Mean / Max MTTD</span><strong>{stats.mean_detection_seconds !== undefined && stats.mean_detection_seconds !== null ? formatDurationSeconds(stats.mean_detection_seconds) : "Unmeasured"}</strong><small>Max: {stats.max_detection_seconds !== undefined && stats.max_detection_seconds !== null ? formatDurationSeconds(stats.max_detection_seconds) : "—"}</small></article>
      {:else if kind === "noise"}
        <article class="kpi"><span>Actionable vs Noise</span><strong>{typeof stats.actionable_rate_pct === "number" ? `${stats.actionable_rate_pct.toFixed(1)}%` : "Unmeasured"}</strong><small>Actionable: {String(stats.actionable_alerts ?? 0)} · Suppressed: {String(stats.maintenance_suppressed ?? 0)} · Retired: {String(stats.retired_alerts ?? 0)}</small></article>
        <article class="kpi"><span>Dedup reduction</span><strong>{typeof stats.dedup_reduction_pct === "number" ? `${stats.dedup_reduction_pct.toFixed(1)}%` : "Unmeasured"}</strong><small>{String(stats.coalesced_events ?? 0)} coalesced across {String(stats.total_receipts ?? 0)} receipts</small></article>
      {:else if kind === "paging"}
        <article class="kpi"><span>Confirmed delivery</span><strong>{typeof stats.delivery_confirmed_pct === "number" ? `${stats.delivery_confirmed_pct.toFixed(1)}%` : "Unmeasured"}</strong><small>Delivered: {String(stats.delivered_callback_count ?? 0)} · Gateway accepted: {String(stats.gateway_accepted_count ?? 0)} · Retry/DL: {String(Number(stats.retry_count ?? 0) + Number(stats.dead_letter_count ?? 0))}</small></article>
        <article class="kpi"><span>Responder engagement</span><strong>{typeof stats.responder_engagement_pct === "number" ? `${stats.responder_engagement_pct.toFixed(1)}%` : "Unmeasured"}</strong><small>Human acks: {String(stats.human_acknowledged_count ?? 0)} of {String(stats.cohort_notifications ?? 0)}</small></article>
      {:else}
        <article class="kpi"><span>Cohort incidents</span><strong>{String(stats.cohort_incidents ?? items.length)}</strong><small>Restoration samples: {String(stats.restoration_samples ?? 0)}</small></article>
        <article class="kpi"><span>Mean recorded restoration</span><strong>{formatDurationSeconds(stats.mean_recorded_restoration_seconds)}</strong><small>Missing/invalid stayed excluded from mean</small></article>
      {/if}
    </div>

    <div class="panel table-scroll">
      <div class="panel-head"><div><p class="eyebrow">{kind.toUpperCase()} COHORT ROWS</p><h3>{items.length} row{items.length === 1 ? "" : "s"}</h3></div></div>
      {#if items.length}
        <table><thead><tr><th>Record / Name</th><th>Site / Source</th><th>Status / Measurement</th><th>Duration / Clock</th></tr></thead><tbody>
          {#each items as row}
            <tr>
              <td><strong>{label(row.summary || row.name || row.asset_name || row.id)}</strong><small>{label(row.id || row.occurrence_id)}</small></td>
              <td>{label(row.site)} · {label(row.kind || row.state)}</td>
              <td><span class="state">{label(row.compliance_status || row.noise_classification || row.measurement_status || row.status || row.state)}</span></td>
              <td>{row.measured_availability_pct !== undefined && row.measured_availability_pct !== null ? `${Number(row.measured_availability_pct).toFixed(2)}% (unknown ${formatDurationSeconds(row.unknown_seconds)})` : row.recorded_detection_seconds !== undefined && row.recorded_detection_seconds !== null ? `${row.recorded_detection_seconds}s lag` : row.recorded_restoration_seconds !== undefined && row.recorded_restoration_seconds !== null ? formatDurationSeconds(row.recorded_restoration_seconds) : row.ack_seconds ? `${row.ack_seconds}s` : row.delivery_state ? `${row.delivery_state} (${row.ack_state || "unacked"})` : formatTime(String(row.detected_at || row.created_at || row.last_seen || ""))}</td>
            </tr>
          {/each}
        </tbody></table>
      {:else}<div class="empty"><strong>No rows matched this interval and site</strong><p>An empty cohort never implies zero historical operational activity outside the window.</p></div>{/if}
    </div>
    <p class="measurement-note">{label(report.measurement_note)}</p>
  {/if}
</section>

<style>
  .reports-shell { display: grid; gap: 14px; }
  .rep-controls { display: flex; flex-wrap: wrap; gap: 10px; align-items: end; padding: 14px; }
  .rep-controls label { display: grid; gap: 4px; font-size: 12px; flex: 1 1 190px; }
  .rep-controls input, .rep-controls select { padding: 8px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); }
  .rep-kpis { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
  .mono { font-family: var(--font-mono); font-size: 16px; }
  .measurement-note { color: var(--muted); font-size: 12px; margin: 0; }
  @media (max-width: 900px) { .rep-kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 600px) { .rep-kpis { grid-template-columns: 1fr; } }
</style>
