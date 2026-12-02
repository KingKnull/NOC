<script lang="ts">
  import { untrack } from "svelte";
  import { formatTime, label, request, type Entity, type Membership } from "./api";

  interface Props {
    base: string;
    connector: Entity;
    detail?: Record<string, unknown> | null;
    membership: Membership;
    csrf: string;
    onChanged?: () => void;
  }

  let { base, connector, detail = null, membership, csrf, onChanged = () => undefined }: Props = $props();

  type CondItem = {
    rule: Record<string, unknown>;
    phase: string;
    trust_state: string;
    sampled_at?: string;
    value?: number | null;
    alert_id?: string;
    enum_state?: { token?: string; state?: string };
    compound?: { operator?: string; true_count?: number; false_count?: number; unknown_count?: number; outcome?: string; clauses?: Record<string, string> };
    rate_of_change?: { status?: string; mode?: string };
    counter_rate?: { status?: string };
    coverage?: { enabled?: boolean; phase?: string; status?: string; alert_id?: string };
  };

  let data = $state.raw<Record<string, unknown> | null>(null);
  let loading = $state(false);
  let error = $state("");
  let rulesJSON = $state("");
  let reason = $state("");
  let qualEvidence = $state("");
  let actionBusy = $state(false);
  let actionError = $state("");
  let actionNotice = $state("");

  let canEdit = $derived(membership.state === "active" && ["engineer", "lead", "admin"].includes(membership.role));
  let items = $derived(Array.isArray(data?.items) ? (data.items as CondItem[]) : []);
  let policy = $derived((data?.policy && typeof data.policy === "object" ? data.policy : {}) as Record<string, unknown>);
  let collectorConfig = $derived(((detail?.collector_config || connector.collector_config || {}) as Record<string, unknown>));
  let collectorHash = $derived(String(collectorConfig.definition_hash || policy.collector_definition_hash || ""));
  let connectorVersion = $derived(Number(data?.connector_version || detail?.version || connector.version || 0));

  async function loadConditions() {
    if (!connector.id) return;
    loading = true;
    error = "";
    try {
      const res = await request<Record<string, unknown>>(`${base}/connectors/${encodeURIComponent(connector.id)}/conditions`, { cache: "no-store" });
      data = res;
      const existingRules = Array.isArray(res.items) ? (res.items as CondItem[]).map((item) => item.rule) : [];
      if (!rulesJSON.trim() && existingRules.length) {
        rulesJSON = JSON.stringify(existingRules, null, 2);
      }
    } catch (cause) {
      error = cause instanceof Error ? cause.message : "Metric condition context unavailable.";
      data = null;
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const dep = `${base}:${connector.id}`;
    if (dep) {
      rulesJSON = "";
      actionError = "";
      actionNotice = "";
      untrack(() => void loadConditions());
    }
  });

  function loadPreset(kind: "enum_state" | "compound" | "rate_of_change") {
    if (kind === "enum_state") {
      rulesJSON = JSON.stringify([{
        key: "oper_status_enum",
        name: "Discrete operational state",
        measurement: "cpu",
        field: "oper_code",
        identity_tags: { host: "approved-host", cpu: "cpu-total" },
        unit: "state",
        direction: "enum",
        fire_threshold: 0,
        clear_threshold: 0,
        fire_seconds: 0,
        recovery_seconds: 0,
        max_age_seconds: 180,
        severity: "critical",
        enum_state: { value_map: { "1": "up", "2": "down", "5": "dormant" }, fire_states: ["down"], clear_states: ["up"] },
      }], null, 2);
    } else if (kind === "rate_of_change") {
      rulesJSON = JSON.stringify([{
        key: "cpu_idle_roc",
        name: "CPU idle rate spike",
        measurement: "cpu",
        field: "usage_idle",
        identity_tags: { host: "approved-host", cpu: "cpu-total" },
        unit: "%/min",
        direction: "above",
        fire_threshold: 10,
        clear_threshold: 2,
        fire_seconds: 0,
        recovery_seconds: 0,
        max_age_seconds: 180,
        severity: "major",
        rate_of_change: { unit_seconds: 60, mode: "absolute" },
      }], null, 2);
    } else {
      rulesJSON = JSON.stringify([
        {
          key: "cpu_sat",
          name: "CPU saturation leaf",
          measurement: "cpu",
          field: "usage_idle",
          identity_tags: { host: "approved-host", cpu: "cpu-total" },
          unit: "%",
          direction: "below",
          fire_threshold: 10,
          clear_threshold: 20,
          fire_seconds: 0,
          recovery_seconds: 0,
          max_age_seconds: 180,
          severity: "major",
        },
        {
          key: "link_down",
          name: "Interface enum leaf",
          measurement: "cpu",
          field: "oper_code",
          identity_tags: { host: "approved-host", cpu: "cpu-total" },
          unit: "state",
          direction: "enum",
          fire_threshold: 0,
          clear_threshold: 0,
          fire_seconds: 0,
          recovery_seconds: 0,
          max_age_seconds: 180,
          severity: "major",
          enum_state: { value_map: { "1": "up", "2": "down" }, fire_states: ["down"], clear_states: ["up"] },
        },
        {
          key: "correlated_fault",
          name: "Compound CPU & state fault",
          measurement: "compound",
          field: "compound",
          identity_tags: {},
          unit: "clauses",
          direction: "compound",
          fire_threshold: 0,
          clear_threshold: 0,
          fire_seconds: 0,
          recovery_seconds: 0,
          max_age_seconds: 180,
          severity: "critical",
          compound: { operator: "all", clauses: ["cpu_sat", "link_down"] },
        },
      ], null, 2);
    }
    actionError = "";
    actionNotice = "";
  }

  async function validateRules() {
    if (!canEdit || !collectorHash || !connectorVersion) return;
    actionBusy = true;
    actionError = "";
    actionNotice = "";
    try {
      const res = await request<Record<string, unknown>>(`${base}/connectors/${encodeURIComponent(connector.id)}/condition-validate`, {
        method: "POST",
        csrf,
        version: connectorVersion,
        body: { rules_json: rulesJSON, collector_definition_hash: collectorHash },
      });
      actionNotice = `Validated ${String(res.validation_kind || "rules")} (SHA-256 ${String(res.canonical_rules_sha256 || "").slice(0, 12)}). Not proposed; no operational state changed.`;
    } catch (cause) {
      actionError = cause instanceof Error ? cause.message : "Validation failed.";
    } finally {
      actionBusy = false;
    }
  }

  async function proposeRules() {
    if (!canEdit || !collectorHash || !connectorVersion) return;
    if (!reason.trim() || !qualEvidence.trim()) {
      actionError = "Supply both reason and qualification evidence before proposing conditions.";
      return;
    }
    actionBusy = true;
    actionError = "";
    actionNotice = "";
    try {
      await request<Record<string, unknown>>(`${base}/connectors/${encodeURIComponent(connector.id)}/condition-propose`, {
        method: "POST",
        csrf,
        version: connectorVersion,
        idempotencyKey: crypto.randomUUID(),
        body: {
          rules_json: rulesJSON,
          collector_definition_hash: collectorHash,
          reason: reason.trim(),
          qualification_evidence: qualEvidence.trim(),
        },
      });
      actionNotice = "Candidate metric conditions proposed; independent lead/admin approval is required before activation.";
      reason = "";
      qualEvidence = "";
      await loadConditions();
      onChanged();
    } catch (cause) {
      actionError = cause instanceof Error ? cause.message : "Proposal failed.";
    } finally {
      actionBusy = false;
    }
  }

  function ruleKind(rule: Record<string, unknown>): string {
    if (rule.compound && typeof rule.compound === "object") return `compound (${String((rule.compound as Record<string, unknown>).operator || "all")})`;
    if (rule.enum_state) return "enum_state";
    if (rule.rate_of_change) return "rate_of_change";
    if (rule.counter_rate) return "counter_rate";
    return `numeric (${String(rule.direction || "above")})`;
  }
</script>

<section class="panel mcp-panel" aria-label="Governed metric conditions">
  <div class="mcp-head">
    <div>
      <p class="eyebrow">METRIC DETECTOR POLICY</p>
      <h4>{label(connector.name || connector.id)} conditions · {label(data?.evaluation_status || "unconfigured")}</h4>
    </div>
    <button class="button" type="button" disabled={loading || actionBusy} onclick={() => void loadConditions()}>Refresh conditions</button>
  </div>

  {#if error}<div class="notice error" role="alert">{error}</div>
  {:else if loading}<p role="status">Reading connector metric conditions…</p>
  {:else if data}
    <p class="muted">Revision {String(policy.revision ?? "0")} · Hash {String(policy.definition_hash || "none").slice(0, 12)} · Approved {formatTime(String(policy.approved_at || ""))}</p>
    {#if items.length}
      <div class="table-scroll">
        <table>
          <thead><tr><th>Rule / Mode</th><th>Phase &amp; Trust</th><th>Signal / Logic Value</th><th>Clock &amp; Coverage</th></tr></thead>
          <tbody>
            {#each items as item}
              <tr>
                <td><strong>{label(item.rule.name || item.rule.key)}</strong><small class="mono">{String(item.rule.key || "")} · {ruleKind(item.rule)}</small></td>
                <td><span class="state">{label(item.phase)}</span> · {label(item.trust_state)}</td>
                <td>
                  {#if item.enum_state}
                    {label(item.enum_state.token)} -&gt; {label(item.enum_state.state)}
                  {:else if item.compound}
                    {label(item.compound.outcome)} (T:{item.compound.true_count ?? 0} F:{item.compound.false_count ?? 0} U:{item.compound.unknown_count ?? 0})
                  {:else if item.value !== null && item.value !== undefined}
                    {item.value} {String(item.rule.unit || "")}
                  {:else}
                    Unmeasured / no sample
                  {/if}
                </td>
                <td>{formatTime(item.sampled_at)}{#if item.coverage}<small>Gap: {label(item.coverage.phase)} ({label(item.coverage.status)})</small>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <p class="muted">No active approved metric conditions on this collector. Missing rules are not healthy telemetry.</p>
    {/if}

    {#if data.candidate}
      <p class="notice" role="status">Pending candidate policy awaiting independent lead/admin approval.</p>
    {/if}
    {#if actionError}<div class="notice error" role="alert">{actionError}</div>{/if}
    {#if actionNotice}<p class="notice" role="status">{actionNotice}</p>{/if}

    {#if canEdit && collectorHash}
      <details class="mcp-author">
        <summary>Validate or propose deterministic rules (threshold, rate, counter, enum, compound)</summary>
        <div class="mcp-presets">
          <button class="button" type="button" onclick={() => loadPreset("enum_state")}>Enum preset</button>
          <button class="button" type="button" onclick={() => loadPreset("rate_of_change")}>Rate-of-change preset</button>
          <button class="button" type="button" onclick={() => loadPreset("compound")}>Compound (All) preset</button>
        </div>
        <label>Rules JSON definition<textarea rows="8" bind:value={rulesJSON}></textarea></label>
        <div class="mcp-actions">
          <button class="button" type="button" disabled={actionBusy || !rulesJSON.trim()} onclick={() => void validateRules()}>Validate rules</button>
        </div>
        <div class="mcp-propose">
          <label>Proposal reason<input bind:value={reason} maxlength="4000" placeholder="Change justification for lead/admin review" /></label>
          <label>Qualification evidence<input bind:value={qualEvidence} maxlength="4000" placeholder="Measured series identity, units, and backtest proof" /></label>
          <button class="button primary" type="button" disabled={actionBusy || !rulesJSON.trim()} onclick={() => void proposeRules()}>Propose candidate</button>
        </div>
      </details>
    {/if}
    <p class="muted">{label(data.measurement_note)}</p>
  {/if}
</section>

<style>
  .mcp-panel { padding: 18px; display: grid; gap: 12px; }
  .mcp-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; flex-wrap: wrap; }
  .mcp-head h4 { margin: 4px 0 0; }
  .mcp-presets, .mcp-actions { display: flex; gap: 8px; flex-wrap: wrap; margin: 8px 0; }
  .mcp-author label { display: grid; gap: 6px; font-size: 12px; margin-top: 8px; }
  .mcp-author textarea, .mcp-author input { padding: 8px; border: 1px solid var(--border); border-radius: 5px; background: var(--elevated); color: var(--text); font-family: inherit; }
  .mcp-author textarea { font-family: var(--font-mono); font-size: 12px; }
  .mcp-propose { display: grid; gap: 8px; margin-top: 8px; }
  .mono { font-family: var(--font-mono); }
</style>
