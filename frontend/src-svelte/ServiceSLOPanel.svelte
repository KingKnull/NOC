<script lang="ts">
  import { untrack } from "svelte";
  import { formatTime, label, request, type Entity, type Membership } from "./api";
  import { formatDurationSeconds } from "./charts";

  interface Props {
    service: Entity;
    membership: Membership;
    csrf: string;
    onUpdated?: () => void;
  }

  let { service, membership, csrf, onUpdated = () => undefined }: Props = $props();

  type SLOReport = {
    workspace_id: string;
    service_id: string;
    service_name: string;
    service_version: number;
    from: string;
    to: string;
    as_of: string;
    component_count: number;
    components_truncated: boolean;
    available_seconds: number;
    unavailable_seconds: number;
    unknown_seconds: number;
    excluded_maintenance_seconds: number;
    sli: {
      slo_configured: boolean;
      observed_seconds: number;
      measured_availability_pct: number | null;
      burn_alert_state: string;
      policy_name?: string;
      target_availability_pct?: number;
      unknown_handling?: string;
      eligible_seconds?: number;
      bad_seconds?: number;
      allowed_error_budget_seconds?: number;
      consumed_error_budget_seconds?: number;
      remaining_error_budget_seconds?: number;
      error_budget_consumed_pct?: number;
      window_burn_rate?: number | null;
      short_window_burn_rate?: number | null;
    };
    slo_policy?: { state?: string; revision?: number; definition_hash?: string; policy?: Record<string, unknown> } | null;
    slo_candidate?: { state?: string; revision?: number; definition_hash?: string; requested_by?: string; policy?: Record<string, unknown> } | null;
    measurement_note: string;
  };

  let windowRange = $state<"1h" | "24h" | "7d" | "30d">("24h");
  let report = $state.raw<SLOReport | null>(null);
  let loading = $state(false);
  let error = $state("");
  let mutationError = $state("");
  let mutationNotice = $state("");
  let busyAction = $state("");

  // Proposal draft controls
  let showPropose = $state(false);
  let sloName = $state("Primary availability objective");
  let targetPct = $state("99.9");
  let windowDays = $state("7");
  let unknownHandling = $state<"exclude" | "count_as_bad">("exclude");
  let excludeMaintenance = $state(true);
  let slowBurn = $state("2");
  let fastBurn = $state("10");
  let qualEvidence = $state("Verified synthetic check coverage mapped to approved service components.");
  let reason = $state("Service availability objective proposed by engineering");
  let actionReason = $state("Reviewed SLO denominator and burn thresholds");

  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}/services/${encodeURIComponent(String(service.id))}`);
  let canPropose = $derived(["engineer", "lead", "admin"].includes(membership.role));
  let canApprove = $derived(["lead", "admin"].includes(membership.role));
  let totalSpanSeconds = $derived(
    report ? Math.max(1, report.available_seconds + report.unavailable_seconds + report.excluded_maintenance_seconds + report.unknown_seconds) : 1
  );

  async function loadAvailability() {
    if (!service?.id) return;
    loading = true;
    error = "";
    try {
      report = await request<SLOReport>(`${base}/availability?window=${windowRange}`, { cache: "no-store" });
    } catch (cause) {
      report = null;
      error = cause instanceof Error ? cause.message : "Service availability is unavailable.";
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const dep = `${membership.id}:${service.id}:${windowRange}`;
    if (dep) untrack(() => void loadAvailability());
  });

  async function proposeSLO(event: Event) {
    event.preventDefault();
    if (busyAction || !report) return;
    busyAction = "slo-propose";
    mutationError = "";
    mutationNotice = "";
    try {
      const policy = {
        name: sloName.trim(),
        target_availability_pct: Number(targetPct),
        window_days: Number(windowDays),
        exclude_maintenance: excludeMaintenance,
        unknown_handling: unknownHandling,
        fast_burn_threshold: Number(fastBurn),
        slow_burn_threshold: Number(slowBurn),
        qualification_evidence: qualEvidence.trim(),
      };
      await request(`${base}/slo-propose`, {
        method: "POST",
        csrf,
        version: report.service_version,
        idempotencyKey: `slo-propose-${report.service_id}-${report.service_version}-${Date.now()}`,
        body: { policy_json: JSON.stringify(policy), reason: reason.trim() },
      });
      mutationNotice = "Candidate SLO policy submitted. A different lead or administrator must approve before activation.";
      showPropose = false;
      await loadAvailability();
      onUpdated();
    } catch (cause) {
      mutationError = cause instanceof Error ? cause.message : "Failed to submit SLO proposal.";
    } finally {
      busyAction = "";
    }
  }

  async function runSLOAction(kind: "slo-approve" | "slo-retire", hash: string) {
    if (busyAction || !report || !hash) return;
    busyAction = kind;
    mutationError = "";
    mutationNotice = "";
    try {
      await request(`${base}/${kind}`, {
        method: "POST",
        csrf,
        version: report.service_version,
        idempotencyKey: `${kind}-${hash.slice(0, 12)}-${report.service_version}`,
        body: { definition_hash: hash, reason: actionReason.trim() || "SLO governance action" },
      });
      mutationNotice = kind === "slo-approve" ? "SLO policy approved and activated." : "Active SLO policy retired.";
      await loadAvailability();
      onUpdated();
    } catch (cause) {
      mutationError = cause instanceof Error ? cause.message : `Failed to execute ${kind}.`;
    } finally {
      busyAction = "";
    }
  }

  async function evaluateBurnAlert() {
    if (busyAction || !report) return;
    busyAction = "evaluate-burn-alert";
    mutationError = "";
    mutationNotice = "";
    try {
      const res = await request<{ burn_alert_state: string; action_taken: string; alert_state?: string }>(`${base}/evaluate-burn-alert`, {
        method: "POST",
        csrf,
        version: report.service_version,
        idempotencyKey: `burn-eval-${report.service_id}-${report.service_version}-${Date.now()}`,
        body: {},
      });
      mutationNotice = `Burn check (${res.burn_alert_state}): ${res.action_taken.replaceAll("_", " ")}${res.alert_state ? ` (${res.alert_state})` : ""}.`;
      await loadAvailability();
      onUpdated();
    } catch (cause) {
      mutationError = cause instanceof Error ? cause.message : "Failed to evaluate burn alert.";
    } finally {
      busyAction = "";
    }
  }

  function pct(sec: number): string {
    return `${((sec / totalSpanSeconds) * 100).toFixed(2)}%`;
  }
</script>

<section class="slo-panel" aria-label="Service availability and SLO budget">
  <div class="slo-head">
    <div>
      <p class="eyebrow">SERVICE AVAILABILITY &amp; ERROR BUDGET</p>
      <h4>Deterministic interval SLI &amp; burn state</h4>
    </div>
    <div class="slo-controls">
      <label>
        <span>Window</span>
        <select bind:value={windowRange}>
          <option value="1h">Last 1h</option>
          <option value="24h">Last 24h</option>
          <option value="7d">Last 7d</option>
          <option value="30d">Last 30d</option>
        </select>
      </label>
      <button class="button" type="button" onclick={loadAvailability} disabled={loading}>Refresh</button>
      {#if canPropose}
        <button class="button primary" type="button" onclick={() => showPropose = !showPropose}>
          {showPropose ? "Cancel proposal" : "Propose SLO"}
        </button>
      {/if}
    </div>
  </div>

  {#if mutationNotice}<p class="notice" role="status">{mutationNotice}</p>{/if}
  {#if mutationError}<p class="notice error" role="alert">{mutationError}</p>{/if}

  {#if loading}
    <p class="muted" role="status">Evaluating component availability intervals…</p>
  {:else if error}
    <div class="notice error" role="alert"><strong>Availability unavailable</strong><span>{error}</span></div>
  {:else if report}
    <div class="slo-kpis">
      <div class="kpi-box">
        <span>Measured availability</span>
        <strong>{report.sli.measured_availability_pct === null ? "Insufficient evidence" : `${report.sli.measured_availability_pct.toFixed(3)}%`}</strong>
        <small>{report.component_count} approved component{report.component_count === 1 ? "" : "s"}{report.components_truncated ? " (capped)" : ""}</small>
      </div>
      <div class="kpi-box">
        <span>Burn state</span>
        <strong><span class="state">{label(report.sli.burn_alert_state)}</span></strong>
        <small>{report.sli.window_burn_rate !== undefined && report.sli.window_burn_rate !== null ? `${report.sli.window_burn_rate.toFixed(2)}x budget burn` : "No active target or evidence"}</small>
      </div>
      <div class="kpi-box">
        <span>Remaining budget</span>
        <strong>{report.sli.slo_configured ? formatDurationSeconds(report.sli.remaining_error_budget_seconds) : "No SLO"}</strong>
        <small>{report.sli.slo_configured ? `Target ${report.sli.target_availability_pct}%` : "Propose an objective to track budget"}</small>
      </div>
      <div class="kpi-box">
        <span>Unknown / stale span</span>
        <strong>{formatDurationSeconds(report.unknown_seconds)}</strong>
        <small>Never coerced to healthy</small>
      </div>
    </div>

    <div class="interval-bar" role="img" aria-label="Availability interval breakdown bar">
      {#if report.available_seconds > 0}<span class="seg avail" style:width={pct(report.available_seconds)} title={`Available: ${formatDurationSeconds(report.available_seconds)}`}></span>{/if}
      {#if report.unavailable_seconds > 0}<span class="seg unavail" style:width={pct(report.unavailable_seconds)} title={`Unavailable: ${formatDurationSeconds(report.unavailable_seconds)}`}></span>{/if}
      {#if report.excluded_maintenance_seconds > 0}<span class="seg maint" style:width={pct(report.excluded_maintenance_seconds)} title={`Maintenance excluded: ${formatDurationSeconds(report.excluded_maintenance_seconds)}`}></span>{/if}
      {#if report.unknown_seconds > 0}<span class="seg unknown" style:width={pct(report.unknown_seconds)} title={`Unknown/stale: ${formatDurationSeconds(report.unknown_seconds)}`}></span>{/if}
    </div>
    <div class="interval-legend">
      <span><i class="dot avail"></i>Available {formatDurationSeconds(report.available_seconds)}</span>
      <span><i class="dot unavail"></i>Unavailable {formatDurationSeconds(report.unavailable_seconds)}</span>
      <span><i class="dot maint"></i>Maintenance {formatDurationSeconds(report.excluded_maintenance_seconds)}</span>
      <span><i class="dot unknown"></i>Unknown {formatDurationSeconds(report.unknown_seconds)}</span>
    </div>

    {#if report.slo_candidate?.definition_hash}
      <div class="governance-box">
        <div>
          <strong>Pending SLO candidate (rev {report.slo_candidate.revision})</strong>
          <p class="muted">Hash <code>{report.slo_candidate.definition_hash.slice(0, 16)}…</code> · Target {report.slo_candidate.policy?.target_availability_pct}% · unknown handling: {report.slo_candidate.policy?.unknown_handling}</p>
        </div>
        {#if canApprove}
          <div class="gov-actions">
            <input aria-label="Approval reason" bind:value={actionReason} placeholder="Approval reason" />
            <button class="button primary" type="button" disabled={!!busyAction} onclick={() => runSLOAction("slo-approve", String(report?.slo_candidate?.definition_hash || ""))}>
              {busyAction === "slo-approve" ? "Approving…" : "Approve SLO"}
            </button>
          </div>
        {/if}
      </div>
    {/if}

    {#if report.slo_policy?.state === "active" && report.slo_policy.definition_hash}
      <div class="governance-box">
        <div>
          <strong>Active SLO: {report.slo_policy.policy?.name} ({report.slo_policy.policy?.target_availability_pct}% / {report.slo_policy.policy?.window_days}d)</strong>
          <p class="muted">Hash <code>{report.slo_policy.definition_hash.slice(0, 16)}…</code> · Unknown handling: {report.slo_policy.policy?.unknown_handling}</p>
        </div>
        <div class="gov-actions">
          {#if canPropose}
            <button class="button" type="button" disabled={!!busyAction} onclick={evaluateBurnAlert}>
              {busyAction === "evaluate-burn-alert" ? "Evaluating…" : "Evaluate burn alert"}
            </button>
          {/if}
          {#if canApprove}
            <button class="button" type="button" disabled={!!busyAction} onclick={() => runSLOAction("slo-retire", String(report?.slo_policy?.definition_hash || ""))}>
              {busyAction === "slo-retire" ? "Retiring…" : "Retire SLO"}
            </button>
          {/if}
        </div>
      </div>
    {/if}

    {#if showPropose}
      <form class="propose-form" onsubmit={proposeSLO}>
        <h5>Propose new SLO target (v{report.service_version})</h5>
        <div class="propose-grid">
          <label>Objective name<input required bind:value={sloName} maxlength="128" /></label>
          <label>Target %<input required type="number" step="0.001" min="0.001" max="99.999" bind:value={targetPct} /></label>
          <label>Window days<input required type="number" min="1" max="90" bind:value={windowDays} /></label>
          <label>Unknown intervals
            <select bind:value={unknownHandling}>
              <option value="exclude">Exclude from denominator</option>
              <option value="count_as_bad">Count unknown as bad</option>
            </select>
          </label>
          <label>Slow burn threshold<input required type="number" step="0.1" min="0.1" bind:value={slowBurn} /></label>
          <label>Fast burn threshold<input required type="number" step="0.1" min="0.1" bind:value={fastBurn} /></label>
        </div>
        <label class="check-row"><input type="checkbox" bind:checked={excludeMaintenance} />Exclude approved maintenance windows</label>
        <label>Qualification evidence<input required bind:value={qualEvidence} maxlength="2000" /></label>
        <label>Proposal reason<input required bind:value={reason} maxlength="4000" /></label>
        <button class="button primary" disabled={!!busyAction}>{busyAction === "slo-propose" ? "Submitting…" : "Submit SLO proposal"}</button>
      </form>
    {/if}

    <p class="measurement-note">{report.measurement_note} · Window {formatTime(report.from)} → {formatTime(report.to)}</p>
  {/if}
</section>

<style>
  .slo-panel { display: grid; gap: 12px; border-top: 1px solid var(--border); padding-top: 14px; margin-top: 14px; }
  .slo-head { display: flex; justify-content: space-between; align-items: end; flex-wrap: wrap; gap: 10px; }
  .slo-head h4, h5 { margin: 2px 0 0; }
  .slo-controls { display: flex; gap: 8px; align-items: end; flex-wrap: wrap; }
  .slo-controls label { display: grid; gap: 4px; font-size: 12px; }
  .slo-kpis { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; }
  .kpi-box { border: 1px solid var(--border); border-radius: 6px; padding: 10px; background: var(--bg); display: grid; gap: 4px; }
  .kpi-box span { color: var(--muted); font-size: 12px; }
  .kpi-box strong { font-size: 15px; font-variant-numeric: tabular-nums; }
  .kpi-box small { color: var(--muted); font-size: 11px; }
  .interval-bar { height: 12px; border-radius: 6px; overflow: hidden; display: flex; background: var(--elevated); border: 1px solid var(--border); }
  .seg { display: block; height: 100%; }
  .avail { background: #1a7f37; }
  .unavail { background: #cf222e; }
  .maint { background: #1f6feb; }
  .unknown { background: #8b949e; }
  .interval-legend { display: flex; flex-wrap: wrap; gap: 14px; font-size: 12px; color: var(--muted); }
  .dot { display: inline-block; width: 9px; height: 9px; border-radius: 50%; margin-right: 5px; }
  .governance-box { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 10px; padding: 10px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); }
  .gov-actions { display: flex; gap: 8px; flex-wrap: wrap; }
  .propose-form { display: grid; gap: 10px; padding: 12px; border: 1px solid var(--border); border-radius: 8px; background: var(--bg); }
  .propose-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
  .propose-form label { display: grid; gap: 4px; font-size: 12px; }
  .propose-form .check-row { display: flex; align-items: center; gap: 8px; }
  .propose-form input:not([type="checkbox"]), .propose-form select, .gov-actions input, .slo-controls select { padding: 7px 9px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); }
  .measurement-note { color: var(--muted); font-size: 12px; margin: 0; }
  @media (max-width: 760px) { .slo-kpis, .propose-grid { grid-template-columns: 1fr; } }
</style>
