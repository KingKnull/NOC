<script lang="ts">
  import { untrack } from "svelte";
  import { formatTime, label, request, type Entity, type Membership } from "./api";

  interface Props {
    membership: Membership;
    csrf: string;
    workspaceVersion: number;
    workspaceState: string;
    onChanged?: () => void;
  }

  let { membership, csrf, workspaceVersion, workspaceState, onChanged = () => undefined }: Props = $props();

  type Section = "status" | "policies" | "holds" | "inventory" | "runs" | "history" | "ledger" | "administrators";
  let section = $state<Section>("status");
  let data = $state.raw<Record<string, unknown> | null>(null);
  let loading = $state(false);
  let error = $state("");
  let notice = $state("");
  let busy = $state("");

  // Hold placement form
  let holdTargetKind = $state<"workspace" | "asset" | "incident" | "problem" | "inventory_snapshot">("workspace");
  let holdTargetID = $state("");
  let holdCaseRef = $state("");
  let holdReason = $state("");

  // Policy draft form
  let policyName = $state("Local retention baseline");
  let dataOwnerID = $state("");
  let effectiveAt = $state(new Date(Date.now() + 3600_000).toISOString());
  let invDays = $state("30");
  let monDays = $state("730");
  let opsDays = $state("730");
  let auditDays = $state("1095");
  let backupDays = $state("90");
  let policyReason = $state("Reviewed retention tier windows");

  // VictoriaMetrics telemetry purge form
  let confirmWsID = $state("");
  let purgeReason = $state("");

  // Shared review fields
  let reviewReason = $state("Independent admin verification");

  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}/retention`);
  let isWholeAdmin = $derived(membership.role === "admin" && (!membership.sites || membership.sites.length === 0));
  let rows = $derived(Array.isArray(data?.items) ? (data.items as Entity[]) : []);
  let adminRows = $derived(Array.isArray(data?.administrators) ? (data.administrators as Entity[]) : []);

  async function loadSection() {
    loading = true;
    error = "";
    try {
      data = await request<Record<string, unknown>>(`${base}?section=${section}&limit=50`, { cache: "no-store" });
    } catch (cause) {
      data = null;
      error = cause instanceof Error ? cause.message : "Retention control plane unavailable.";
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const dep = `${membership.id}:${section}`;
    if (dep) untrack(() => void loadSection());
  });

  async function createHold(event: Event) {
    event.preventDefault();
    if (busy) return;
    busy = "create-hold";
    error = "";
    notice = "";
    try {
      await request(`${base}/holds`, {
        method: "POST",
        csrf,
        idempotencyKey: `hold-${Date.now()}`,
        body: { target_kind: holdTargetKind, target_id: holdTargetID.trim() || membership.id, case_ref: holdCaseRef.trim(), reason: holdReason.trim() },
      });
      notice = "Legal hold placed cleanly.";
      holdCaseRef = "";
      holdReason = "";
      section = "holds";
      await loadSection();
      onChanged();
    } catch (cause) {
      error = cause instanceof Error ? cause.message : "Failed to place legal hold.";
    } finally {
      busy = "";
    }
  }

  async function createPolicy(event: Event) {
    event.preventDefault();
    if (busy) return;
    busy = "create-policy";
    error = "";
    notice = "";
    try {
      await request(`${base}/policies`, {
        method: "POST",
        csrf,
        idempotencyKey: `ret-policy-${Date.now()}`,
        body: {
          name: policyName.trim(),
          data_owner_id: dataOwnerID.trim(),
          effective_at: effectiveAt.trim(),
          inventory_payload_days: invDays,
          monitoring_evidence_days: monDays,
          operational_evidence_days: opsDays,
          audit_days: auditDays,
          backup_days: backupDays,
          reason: policyReason.trim(),
        },
      });
      notice = "Retention policy draft created. Designated independent data owner must approve.";
      section = "policies";
      await loadSection();
    } catch (cause) {
      error = cause instanceof Error ? cause.message : "Failed to create retention policy.";
    } finally {
      busy = "";
    }
  }

  async function runRowAction(sec: "policies" | "holds" | "runs", row: Entity, act: string) {
    if (busy) return;
    busy = `${row.id}:${act}`;
    error = "";
    notice = "";
    const hash = String(row.manifest_hash || row.release_hash || row.definition_hash || "");
    try {
      await request(`${base}/${sec}/${encodeURIComponent(String(row.id))}/${act}`, {
        method: "POST",
        csrf,
        version: Number(row.version),
        idempotencyKey: `ret-${act}-${row.id}-${row.version}`,
        body: hash ? { reason: reviewReason, review_hash: hash } : { reason: reviewReason },
      });
      notice = `Action "${act}" completed cleanly.`;
      await loadSection();
      onChanged();
    } catch (cause) {
      error = cause instanceof Error ? cause.message : `Failed to run ${act}.`;
    } finally {
      busy = "";
    }
  }

  async function purgeTelemetry(event: Event) {
    event.preventDefault();
    if (busy) return;
    busy = "telemetry-purge";
    error = "";
    notice = "";
    try {
      const res = await request<Record<string, unknown>>(`${base}/telemetry-purge`, {
        method: "POST",
        csrf,
        version: workspaceVersion,
        idempotencyKey: `vm-purge-${membership.id}-${workspaceVersion}-${Date.now()}`,
        body: { confirm_workspace_id: confirmWsID.trim(), reason: purgeReason.trim() },
      });
      notice = `VictoriaMetrics series purged for archived workspace (${label(res.deleted_at)}).`;
      confirmWsID = "";
      purgeReason = "";
      await loadSection();
      onChanged();
    } catch (cause) {
      error = cause instanceof Error ? cause.message : "Telemetry purge refused.";
    } finally {
      busy = "";
    }
  }
</script>

<section class="ret-shell" aria-label="Retention and legal hold workspace">
  <div class="ret-tabs" role="tablist" aria-label="Retention sections">
    {#each [["status", "Status & Purge"], ["policies", "Policies"], ["holds", "Legal Holds"], ["inventory", "Inventory"], ["runs", "Cleanup Runs"], ["history", "History"], ["ledger", "Deletion Ledger"], ["administrators", "Data Owners"]] as [id, text]}
      <button type="button" role="tab" aria-selected={section === id} class:active={section === id} onclick={() => section = id as Section}>{text}</button>
    {/each}
    <button class="button" type="button" onclick={loadSection} disabled={loading}>Refresh</button>
  </div>

  {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  {#if error}<div class="notice error" role="alert"><strong>Retention action error</strong><span>{error}</span></div>{/if}

  {#if loading}
    <div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Reading retention control state…</strong></div>
  {:else if section === "status" && data}
    <div class="ret-grid">
      <article class="kpi"><span>Workspace state</span><strong>{workspaceState}</strong><small>Version {workspaceVersion}</small></article>
      <article class="kpi"><span>Active legal holds</span><strong>{String(data.active_holds ?? "0")}</strong><small>Blocks inventory &amp; telemetry purge</small></article>
      <article class="kpi"><span>Telemetry purge capability</span><strong>{label(data.telemetry_retention)}</strong><small>Requires archived domain + expired floor + zero holds</small></article>
      <article class="kpi"><span>Workspace removal</span><strong>{label(data.workspace_removal)}</strong><small>SQL core removal remains explicit future gate</small></article>
    </div>

    {#if isWholeAdmin}
      <form class="panel ret-form" onsubmit={purgeTelemetry}>
        <h4>VictoriaMetrics archived telemetry purge</h4>
        <p class="muted">Enforces archived workspace state, expired <code>retention_until</code> floor, zero active holds, and VictoriaMetrics <code>delete_series</code> completion before committing ledger evidence.</p>
        <div class="form-row">
          <label>Confirm workspace UUID<input required placeholder={membership.id} bind:value={confirmWsID} /></label>
          <label>Audit reason<input required placeholder="Retention floor expired; clear VictoriaMetrics series" bind:value={purgeReason} maxlength="4000" /></label>
          <button class="button danger" disabled={!!busy}>{busy === "telemetry-purge" ? "Purging…" : "Purge archived VM telemetry"}</button>
        </div>
      </form>
    {/if}

    <details class="panel"><summary>Raw status snapshot</summary><pre>{JSON.stringify(data, null, 2)}</pre></details>
  {:else if section === "holds"}
    {#if isWholeAdmin}
      <form class="panel ret-form" onsubmit={createHold}>
        <h4>Place protective legal hold</h4>
        <div class="form-row">
          <label>Target kind
            <select bind:value={holdTargetKind}>
              <option value="workspace">workspace</option>
              <option value="asset">asset</option>
              <option value="incident">incident</option>
              <option value="problem">problem</option>
              <option value="inventory_snapshot">inventory_snapshot</option>
            </select>
          </label>
          <label>Target UUID<input placeholder={membership.id} bind:value={holdTargetID} /></label>
          <label>Case reference<input required placeholder="CASE-2026-001" bind:value={holdCaseRef} maxlength="256" /></label>
          <label>Hold reason<input required bind:value={holdReason} maxlength="4000" /></label>
          <button class="button primary" disabled={!!busy}>{busy === "create-hold" ? "Placing…" : "Place hold"}</button>
        </div>
      </form>
    {/if}
    {#if rows.length}
      <div class="panel table-scroll">
        <table><thead><tr><th>Case ref</th><th>Target</th><th>State</th><th>Placed</th><th>Actions</th></tr></thead><tbody>
          {#each rows as row}
            <tr>
              <td><strong>{label(row.case_ref)}</strong><small>{label(row.reason)}</small></td>
              <td>{label(row.target_kind)} · <code>{label(row.target_id)}</code></td>
              <td><span class="state">{label(row.state)}</span></td>
              <td>{formatTime(String(row.placed_at || row.created_at || ""))}</td>
              <td class="act-cell">
                {#if row.state === "active" && isWholeAdmin}<button class="button" type="button" disabled={!!busy} onclick={() => runRowAction("holds", row, "request-release")}>Request release</button>{/if}
                {#if row.state === "release_requested" && isWholeAdmin}
                  <button class="button primary" type="button" disabled={!!busy} onclick={() => runRowAction("holds", row, "release")}>Release (diff admin)</button>
                  <button class="button" type="button" disabled={!!busy} onclick={() => runRowAction("holds", row, "cancel-release")}>Cancel</button>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody></table>
      </div>
    {:else}<div class="empty panel"><strong>No legal holds returned</strong><p>Place a hold above to preserve workspace or resource evidence against purge and compaction.</p></div>{/if}
  {:else if section === "policies"}
    {#if isWholeAdmin}
      <form class="panel ret-form" onsubmit={createPolicy}>
        <h4>Propose retention tier policy</h4>
        <div class="form-row">
          <label>Policy name<input required bind:value={policyName} /></label>
          <label>Approving data owner UUID<input required placeholder="Different whole-workspace admin UUID" bind:value={dataOwnerID} /></label>
          <label>Effective UTC<input required bind:value={effectiveAt} /></label>
          <label>Inventory days<input required bind:value={invDays} /></label>
          <label>Reason<input required bind:value={policyReason} /></label>
          <button class="button primary" disabled={!!busy}>{busy === "create-policy" ? "Proposing…" : "Propose policy"}</button>
        </div>
      </form>
    {/if}
    {#if rows.length}
      <div class="panel table-scroll"><table><thead><tr><th>Name</th><th>State</th><th>Tiers (inv/mon/ops/audit)</th><th>Effective</th><th>Actions</th></tr></thead><tbody>
        {#each rows as row}
          <tr>
            <td><strong>{label(row.name)}</strong><small>Owner: {label(row.data_owner_id)}</small></td>
            <td><span class="state">{label(row.state)}</span></td>
            <td>{row.inventory_payload_days}d / {row.monitoring_evidence_days}d / {row.operational_evidence_days}d / {row.audit_days}d</td>
            <td>{formatTime(String(row.effective_at || ""))}</td>
            <td class="act-cell">
              {#if row.state === "draft" && isWholeAdmin}
                <button class="button primary" type="button" disabled={!!busy} onclick={() => runRowAction("policies", row, "approve")}>Approve</button>
                <button class="button" type="button" disabled={!!busy} onclick={() => runRowAction("policies", row, "withdraw")}>Withdraw</button>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody></table></div>
    {:else}<div class="empty panel"><strong>No retention policies returned</strong></div>{/if}
  {:else if section === "administrators"}
    {#if adminRows.length}
      <div class="panel table-scroll"><table><thead><tr><th>Name</th><th>ID (for Data Owner designation)</th><th>Role</th></tr></thead><tbody>
        {#each adminRows as adm}
          <tr><td><strong>{label(adm.name)}</strong></td><td><code>{label(adm.id)}</code></td><td>{label(adm.role)}</td></tr>
        {/each}
      </tbody></table></div>
    {:else}<div class="empty panel"><strong>No administrators returned</strong></div>{/if}
  {:else if rows.length}
    <div class="panel table-scroll"><table><thead><tr><th>ID</th><th>State / Action</th><th>Timestamp</th><th>Summary</th><th>Actions</th></tr></thead><tbody>
      {#each rows as row}
        <tr>
          <td><code>{label(row.id)}</code></td>
          <td><span class="state">{label(row.state || row.action || (row.held ? "held" : row.eligible ? "eligible" : "retained"))}</span></td>
          <td>{formatTime(String(row.created_at || row.recorded_at || row.completed_at || ""))}</td>
          <td>{label(row.reason || row.case_ref || row.source_id || row.summary)}</td>
          <td class="act-cell">
            {#if section === "runs" && isWholeAdmin}
              {#if row.state === "draft"}<button class="button primary" type="button" disabled={!!busy} onclick={() => runRowAction("runs", row, "approve")}>Approve</button>{/if}
              {#if row.state === "approved"}<button class="button danger" type="button" disabled={!!busy} onclick={() => runRowAction("runs", row, "execute")}>Execute</button>{/if}
            {/if}
          </td>
        </tr>
      {/each}
    </tbody></table></div>
  {:else}
    <div class="empty panel"><strong>No retention records returned for {section}</strong><p>Retention items appear only for active policies, holds, inventory cohorts, or executed ledgers.</p></div>
  {/if}
</section>

<style>
  .ret-shell { display: grid; gap: 14px; }
  .ret-tabs { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
  .ret-tabs button[role="tab"] { padding: 6px 12px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); font-size: 13px; }
  .ret-tabs button[role="tab"].active { border-color: var(--accent); background: var(--accent); color: var(--color-on-brand, #fff); }
  .ret-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
  .ret-form { padding: 14px; display: grid; gap: 10px; }
  .ret-form h4 { margin: 0; }
  .form-row { display: flex; flex-wrap: wrap; gap: 10px; align-items: end; }
  .form-row label { display: grid; gap: 4px; font-size: 12px; flex: 1 1 180px; }
  .form-row input, .form-row select { padding: 8px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); }
  .act-cell { display: flex; gap: 6px; flex-wrap: wrap; }
  @media (max-width: 900px) { .ret-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 600px) { .ret-grid { grid-template-columns: 1fr; } }
</style>
