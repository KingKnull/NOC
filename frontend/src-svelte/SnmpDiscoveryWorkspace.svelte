<script lang="ts">
  import { untrack } from "svelte";
  import { formatTime, label, request, type Entity, type Membership } from "./api";

  interface Props {
    membership: Membership;
    csrf: string;
    candidates: Entity[];
    onRefreshCandidates: () => void;
    onOpenCandidate: (row: Entity) => void;
  }

  let { membership, csrf, candidates, onRefreshCandidates, onOpenCandidate }: Props = $props();

  let tab = $state<"candidates" | "plans" | "groups">("candidates");
  let plans = $state.raw<Entity[]>([]);
  type CredentialReference = { credential_ref: string; credential_kind: string; credential_revision?: string };
  let creds = $state.raw<CredentialReference[]>([]);
  let loadGeneration = 0;
  let groups = $state.raw<Entity[]>([]);
  let loading = $state(false);
  let error = $state("");
  let notice = $state("");
  let selectedIDs = $state<string[]>([]);
  let importReason = $state("Reviewed discovery candidates for managed onboarding");

  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}`);
  let canWrite = $derived(["engineer", "lead", "admin"].includes(membership.role));
  let canApprove = $derived(["lead", "admin"].includes(membership.role));

  async function loadSnmp() {
    const requestBase = base;
    const generation = ++loadGeneration;
    loading = true;
    plans = [];
    creds = [];
    groups = [];
    error = "";
    try {
      const [planRes, credRes, grpRes] = await Promise.all([
        request<{ items?: Entity[] }>(`${requestBase}/snmp/plans`),
        request<{ credentials?: CredentialReference[] }>(`${requestBase}/snmp/credentials`),
        request<{ items?: Entity[] }>(`${requestBase}/snmp/endpoint-groups`),
      ]);
      if (generation !== loadGeneration || requestBase !== base) return;
      plans = planRes.items || [];
      creds = credRes.credentials || [];
      groups = grpRes.items || [];
    } catch (cause) {
      if (generation === loadGeneration && requestBase === base) {
        error = cause instanceof Error ? cause.message : "SNMP discovery read unavailable.";
      }
    } finally {
      if (generation === loadGeneration && requestBase === base) loading = false;
    }
  }

  $effect(() => {
    const dep = JSON.stringify([membership.id, membership.role, membership.sites, tab]);
    if (dep && tab !== "candidates") untrack(() => void loadSnmp());
    else untrack(() => { plans = []; creds = []; groups = []; loading = false; });
    return () => { loadGeneration += 1; };
  });

  function toggleSelect(id: string) {
    selectedIDs = selectedIDs.includes(id) ? selectedIDs.filter((x) => x !== id) : [...selectedIDs, id].slice(0, 50);
  }

  async function runBulkImport() {
    if (!selectedIDs.length) return;
    error = "";
    notice = "";
    try {
      const items = selectedIDs
        .map((id) => candidates.find((c) => String(c.id) === id))
        .filter((c): c is Entity => Boolean(c))
        .map((c) => ({
          candidate_id: String(c.id),
          version: Number(c.version),
          name: String(c.name || c.source_id || c.id),
          ip: String(c.ip || ""),
          type: String(c.type || "network_device"),
          owner: String(c.owner || "Network operations"),
          service: String(c.service || ""),
        }));
      await request(`${base}/inventory_candidates/bulk-import`, {
        method: "POST",
        csrf,
        idempotencyKey: `bulk-import-${Date.now()}`,
        body: { items, reason: importReason.trim() || "Reviewed bulk onboarding" },
      });
      notice = `Imported ${items.length} reviewed device${items.length === 1 ? "" : "s"} with unknown initial health.`;
      selectedIDs = [];
      onRefreshCandidates();
    } catch (cause) {
      error = cause instanceof Error ? cause.message : "Bulk import rejected.";
    }
  }

  async function actPlan(plan: Entity, action: "approve" | "revoke" | "runs") {
    error = "";
    notice = "";
    try {
      await request(`${base}/snmp/plans/${encodeURIComponent(String(plan.id))}/${action}`, {
        method: "POST",
        csrf,
        version: Number(plan.version),
        idempotencyKey: `snmp-${action}-${plan.id}-${plan.version}-${Date.now()}`,
        body: { reason: "Reviewed SNMP neighbor collection plan action" },
      });
      notice = `SNMP plan ${action} succeeded.`;
      await loadSnmp();
    } catch (cause) {
      error = cause instanceof Error ? cause.message : `SNMP ${action} failed.`;
    }
  }
</script>

<section class="disc-shell" aria-label="Discovery and SNMP verification">
  <div class="disc-tabs" role="tablist" aria-label="Discovery views">
    <button type="button" role="tab" aria-selected={tab === "candidates"} class:active={tab === "candidates"} onclick={() => tab = "candidates"}>Inventory candidates ({candidates.length})</button>
    <button type="button" role="tab" aria-selected={tab === "plans"} class:active={tab === "plans"} onclick={() => tab = "plans"}>SNMP Plans</button>
    <button type="button" role="tab" aria-selected={tab === "groups"} class:active={tab === "groups"} onclick={() => tab = "groups"}>SNMP Endpoint Groups</button>
  </div>

  {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  {#if error}<div class="notice error" role="alert"><strong>Discovery error</strong><span>{error}</span></div>{/if}

  {#if tab === "candidates"}
    {#if canWrite && candidates.length}
      <div class="panel bulk-bar">
        <label>Onboarding reason<input bind:value={importReason} maxlength="4000" /></label>
        <button class="button primary" type="button" disabled={!selectedIDs.length} onclick={runBulkImport}>
          Import selected ({selectedIDs.length}/50)
        </button>
      </div>
    {/if}
    {#if candidates.length}
      <div class="panel table-scroll">
        <table><thead><tr>{#if canWrite}<th>Select</th>{/if}<th>Candidate</th><th>IP / Type</th><th>Site / Source</th><th>State</th><th>Inspect</th></tr></thead><tbody>
          {#each candidates as row}
            {@const id = String(row.id)}
            <tr>
              {#if canWrite}<td><input type="checkbox" aria-label={`Select ${label(row.name || id)}`} checked={selectedIDs.includes(id)} onchange={() => toggleSelect(id)} /></td>{/if}
              <td><strong>{label(row.name || row.source_id || id)}</strong><small>v{row.version}</small></td>
              <td>{label(row.ip)} · {label(row.type)}</td>
              <td>{label(row.site)} · {label(row.source_id)}</td>
              <td><span class="state">{label(row.state)}</span></td>
              <td><button class="button" type="button" onclick={() => onOpenCandidate(row)}>Inspect</button></td>
            </tr>
          {/each}
        </tbody></table>
      </div>
    {:else}<div class="empty panel"><strong>No unmanaged inventory candidates returned</strong><p>Approved connector inventory batches populate candidates here for review before onboarding.</p></div>{/if}
  {:else if loading}
    <div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Reading SNMP discovery state…</strong></div>
  {:else if tab === "plans"}
    <div class="panel cred-note">
      <strong>SNMP credential references granted for this scope ({creds.length}):</strong>
      {#if creds.length}{creds.map((c) => `${c.credential_ref} (${c.credential_kind}, ${c.credential_revision || "revision unavailable"})`).join(", ")}{:else}No credential references are granted for your current workspace and site scope.{/if}
    </div>
    {#if plans.length}
      <div class="panel table-scroll"><table><thead><tr><th>Plan</th><th>Site</th><th>State</th><th>Expires</th><th>Actions</th></tr></thead><tbody>
        {#each plans as plan}
          <tr>
            <td><strong>{label(plan.name)}</strong><small>{label(plan.id)}</small></td>
            <td>{label(plan.site)}</td>
            <td><span class="state">{label(plan.state)}</span></td>
            <td>{formatTime(String(plan.expires_at || ""))}</td>
            <td class="act-cell">
              {#if plan.state === "proposed" && canApprove}<button class="button primary" type="button" onclick={() => actPlan(plan, "approve")}>Approve</button>{/if}
              {#if plan.state === "approved" && canWrite}<button class="button primary" type="button" onclick={() => actPlan(plan, "runs")}>Run</button>{/if}
              {#if plan.state !== "revoked" && canApprove}<button class="button" type="button" onclick={() => actPlan(plan, "revoke")}>Revoke</button>{/if}
            </td>
          </tr>
        {/each}
      </tbody></table></div>
    {:else}<div class="empty panel"><strong>No SNMP discovery plans returned</strong></div>{/if}
  {:else}
    {#if groups.length}
      <div class="panel table-scroll"><table><thead><tr><th>Physical identity</th><th>Addresses</th><th>Bindings / Agents</th><th>Presence</th><th>Last observed</th></tr></thead><tbody>
        {#each groups as g}
          <tr>
            <td><strong>{label(g.physical)}</strong><small>Group {label(g.group_id)}</small></td>
            <td>{Array.isArray(g.network_addresses) ? g.network_addresses.join(", ") : "—"}</td>
            <td>{g.binding_count} binding{g.binding_count === 1 ? "" : "s"} · {g.agent_count} agent{g.agent_count === 1 ? "" : "s"}</td>
            <td><span class="state">{label(g.presence)}</span></td>
            <td>{formatTime(String(g.observed_at || ""))}</td>
          </tr>
        {/each}
      </tbody></table></div>
    {:else}<div class="empty panel"><strong>No SNMP endpoint groups returned</strong><p>Groups aggregate evidence only and never adopt inventory or prove live device presence.</p></div>{/if}
  {/if}
</section>

<style>
  .disc-shell { display: grid; gap: 14px; }
  .disc-tabs { display: flex; flex-wrap: wrap; gap: 6px; }
  .disc-tabs button { padding: 6px 12px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); font-size: 13px; }
  .disc-tabs button.active { border-color: var(--accent); background: var(--accent); color: var(--color-on-brand, #fff); }
  .bulk-bar, .cred-note { padding: 12px; display: flex; flex-wrap: wrap; gap: 10px; align-items: end; }
  .bulk-bar label { display: grid; gap: 4px; font-size: 12px; flex: 1 1 260px; }
  .bulk-bar input { padding: 8px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); }
  .act-cell { display: flex; gap: 6px; flex-wrap: wrap; }
</style>
