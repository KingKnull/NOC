<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { APIError, request, type Membership, type User } from "./api";
  import { catalogueAttackReference, historicalTestBounds, readRulePages, ruleActionHeaders, ruleEnableBlocker, techniqueURL, type LogRule } from "./logRules";

  interface Props {
    user: User;
    membership: Membership;
  }

  let { user, membership }: Props = $props();
  let rules = $state.raw<LogRule[]>([]);
  let loading = $state(true), busy = $state(false), complete = $state(true), alive = false, permissionRefused = $state(false);
  let readError = $state(""), actionError = $state(""), notice = $state(""), reason = $state("");
  let readAbort: AbortController | null = null, actionAbort: AbortController | null = null;
  const localTime = (date: Date) => new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
  let from = $state(localTime(new Date(Date.now() - 3600000))), to = $state(localTime(new Date()));
  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}/logs`);
  let canConfigure = $derived(membership.state === "active" && ["admin", "lead"].includes(membership.role) && !permissionRefused);

  onMount(() => { alive = true; void load(); });
  onDestroy(() => { alive = false; readAbort?.abort(); actionAbort?.abort(); rules = []; });

  async function load() {
    readAbort?.abort();
    const controller = new AbortController(); readAbort = controller;
    loading = true; readError = ""; rules = [];
    try {
      const page = await readRulePages(cursor => request<unknown>(`${base}/rules${cursor ? `?cursor=${encodeURIComponent(cursor)}` : ""}`, { signal: controller.signal }));
      if (!alive || controller.signal.aborted) return;
      rules = page.rows; complete = page.complete;
    } catch (cause) {
      if (alive && !controller.signal.aborted) { rules = []; readError = cause instanceof Error ? cause.message : "Rule metadata is unavailable."; }
    } finally { if (alive && !controller.signal.aborted) loading = false; }
  }

  async function change(row: LogRule, action: "enable" | "disable" | "test") {
    if (busy || !canConfigure) return;
    actionError = ""; notice = "";
    if (action === "enable" && ruleEnableBlocker(row, user.id)) { actionError = ruleEnableBlocker(row, user.id); return; }
    if (action !== "test" && (!reason.trim() || reason.length > 2048)) { actionError = "Enter a review reason of 1–2048 characters."; return; }
    let body: unknown;
    try { body = action === "test" ? historicalTestBounds(from, to) : { reason: reason.trim() }; }
    catch (cause) { actionError = (cause as Error).message; return; }
    const controller = new AbortController(); actionAbort = controller; busy = true;
    try {
      const result = await request<Record<string, unknown>>(`${base}/rules/${encodeURIComponent(row.id)}/${action}`, {
        method: "POST", headers: ruleActionHeaders(user.csrf_token, row.version, crypto.randomUUID()),
        body: JSON.stringify(body), signal: controller.signal,
      });
      if (!alive || controller.signal.aborted) return;
      if (action === "test") {
        const coverage = result.coverage as { state?: string; explanation?: string } | undefined;
        if (result.complete !== true || !Array.isArray(result.detections) || !coverage || typeof coverage.state !== "string") {
          throw new Error("The historical test returned incomplete or malformed evidence. Refresh the rule before retrying.");
        }
        notice = `Historical test completed: ${result.detections.length} detection(s). Coverage: ${coverage.state.replaceAll("_", " ")}. ${coverage.explanation || ""} No alerts or incidents were created by this test.`;
      } else {
        const expectedState = action === "enable" ? "enabled" : "disabled";
        if (result.id !== row.id || result.state !== expectedState || !Number.isSafeInteger(result.version) || Number(result.version) <= row.version) {
          throw new Error("The API did not confirm the requested rule revision. Refresh before retrying.");
        }
        notice = `Recorded ${expectedState} state for ${row.name || row.id}.`; reason = "";
      }
      await load();
    } catch (cause) {
      if (!alive || controller.signal.aborted) return;
      if (cause instanceof APIError && [401, 403].includes(cause.status)) permissionRefused = true;
      actionError = `${cause instanceof Error ? cause.message : "The request could not be confirmed."} Current state will be read again; no automatic retry was sent.`;
      await load();
    } finally { if (alive && !controller.signal.aborted) busy = false; }
  }
</script>

<section class="rules-workspace" aria-label="Detection rule workspace" aria-busy={loading || busy}>
  <div class="rule-toolbar"><p class="muted">Versioned rules use complete historical tests and independent activation. ATT&amp;CK references do not prove an attack or measured detection coverage.</p><button class="button" disabled={loading || busy} onclick={load}>Refresh rules</button></div>
  {#if actionError}<div class="notice error" role="alert">{actionError}</div>{/if}
  {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  {#if permissionRefused}<p class="notice" role="status">Configuration permission was refused. Refresh your session before making further changes.</p>{/if}
  {#if canConfigure}
    <fieldset class="rule-review"><legend>Rule review and historical testing</legend>
      <label>Configuration review reason<input bind:value={reason} maxlength="2048" placeholder="Record the reviewed reason for enabling or disabling" /></label>
      <label>Historical test from<input type="datetime-local" bind:value={from} /></label>
      <label>Historical test to<input type="datetime-local" bind:value={to} /></label>
    </fieldset>
  {/if}
  {#if loading}<p role="status">Reading authorized detection rules…</p>
  {:else if readError}<div class="notice error" role="alert"><strong>Rule read unavailable</strong><span>{readError}</span><button class="button" onclick={load}>Retry rule read</button></div>
  {:else}
    <p class="muted">{rules.length} rule(s) loaded. {complete ? "All pages returned by this scoped read are shown." : "The 10-page read budget was reached; additional rules are not shown."}</p>
    {#if !rules.length}<div class="empty"><strong>No detection rules configured in this scope</strong><p>An empty rule list does not establish detection coverage.</p></div>{/if}
    {#each rules as row (row.id)}
      {@const mapping = catalogueAttackReference(row.catalogue_id || "")}
      {@const blocker = ruleEnableBlocker(row, user.id)}
      <article class="panel rule-card" aria-labelledby={`rule-name-${row.id}`}>
        <header><h2 id={`rule-name-${row.id}`}>{row.name || row.id}</h2><span class="state">{row.state} · revision {row.version}</span></header>
        <p>{String(row.definition?.description || "No rule description recorded.")}</p>
        <dl class="rule-facts"><div><dt>Scope</dt><dd>{row.site || "Whole workspace"}</dd></div><div><dt>Severity</dt><dd>{String(row.definition?.severity || "Not recorded")}</dd></div><div><dt>Historical test</dt><dd>{row.last_test_state || "Not run"}</dd></div></dl>
        <section class="attack-reference" aria-label="MITRE ATT&CK mapping"><h3>MITRE ATT&amp;CK</h3>
          {#if mapping}
            <p class="muted">Enterprise v{mapping.version} · Catalogue reference · {mapping.status === "mapped" ? "Conditional technique relevance" : "Not mapped"}</p>
            {#each mapping.techniques as technique}
              <div><a href={techniqueURL(technique.id)} target="_blank" rel="noopener noreferrer">{technique.id} · {technique.name}</a><p class="muted">Tactics: {technique.tactics.map(tactic => tactic.replaceAll("-", " ")).join(", ")}</p></div>
            {/each}
            <p>{mapping.note}</p><p class="muted">Custom rule edits may no longer match this catalogue reference.</p>
          {:else}<p>No catalogue mapping for this custom or unrecognized rule.</p>{/if}
        </section>
        {#if canConfigure && row.state !== "archived"}
          <div class="rule-actions" role="group" aria-label="Rule state">
            <button class="button" disabled={busy || !!blocker} aria-describedby={`rule-state-${row.id}`} onclick={() => change(row, "enable")}>Enable</button>
            <button class="button" disabled={busy || row.state !== "enabled"} aria-describedby={`rule-state-${row.id}`} onclick={() => change(row, "disable")}>Disable</button>
            <button class="button" disabled={busy} onclick={() => change(row, "test")}>Test historical logs</button>
          </div>
          <p id={`rule-state-${row.id}`} class="muted">{row.state === "enabled" ? "Enabled for scheduled evaluation. Enter a review reason to disable." : `Disabled for scheduled evaluation. ${blocker || "Ready for independent enablement; enter a review reason."}`}</p>
        {/if}
      </article>
    {/each}
  {/if}
</section>

<style>
  .rules-workspace { display: grid; gap: 16px; min-width: 0; }
  .rule-toolbar, .rule-card header, .rule-actions { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; }
  .rule-toolbar > p { flex: 1; min-width: 200px; }
  .rule-review { display: grid; grid-template-columns: minmax(220px, 2fr) repeat(2, minmax(180px, 1fr)); gap: 12px; border: 1px solid var(--border); border-radius: 7px; padding: 16px; min-width: 0; }
  .rule-review legend { color: var(--muted); padding: 0 6px; }
  .rule-review label { display: grid; gap: 8px; min-width: 0; }
  .rule-review input { width: 100%; min-width: 0; padding: 10px; color: var(--text); background: var(--elevated); border: 1px solid var(--border); border-radius: 6px; }
  .rule-review input:focus-visible, button:focus-visible, a:focus-visible { outline: 2px solid var(--color-border-focus); outline-offset: 3px; }
  .rule-card { padding: 20px; overflow-wrap: anywhere; }
  .rule-card header { justify-content: space-between; }
  .rule-card h2 { font-size: 18px; margin: 0; }
  .rule-card h3 { font-size: 15px; margin: 0 0 12px; }
  .rule-card p { line-height: 1.65; }
  .rule-facts { display: flex; gap: 24px; flex-wrap: wrap; }
  .rule-facts dt { color: var(--muted); font-size: 12px; }
  .rule-facts dd { margin: 6px 0 0; }
  .attack-reference { border-top: 1px solid var(--border); padding-top: 16px; margin: 18px 0; }
  .attack-reference a { color: var(--text); text-decoration: underline; text-underline-offset: 3px; }
  .rule-actions button:disabled { cursor: not-allowed; }
  @media (max-width: 1000px) { .rule-review { grid-template-columns: 1fr; } }
</style>
