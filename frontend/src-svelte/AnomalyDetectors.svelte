<script lang="ts">
  import { onMount, onDestroy, tick } from "svelte";
  import { APIError, request, type Membership, type User } from "./api";
  import { confirmedDetector, detectorMethod, detectorStateBlocker, detectorStateBody, engineExplanation, mayConfigureDetectors, parseDetectorOverview, parseDetectorPage, type DetectorOverview, type DetectorPage, type DetectorState, type LogDetector } from "./logDetectors";

  interface Props {
    user: User;
    membership: Membership;
  }

  let { user, membership }: Props = $props();
  let page = $state.raw<DetectorPage | null>(null), overview = $state.raw<DetectorOverview | null>(null);
  let loading = $state(true), busy = $state(false), alive = false, permissionRefused = $state(false);
  let readError = $state(""), overviewError = $state(""), actionError = $state(""), notice = $state(""), filter = $state("");
  let review = $state.raw<{ row: LogDetector; target: DetectorState } | null>(null), reviewed = $state(false);
  let readAbort: AbortController | null = null, actionAbort: AbortController | null = null;
  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}/logs`);
  let canConfigure = $derived(mayConfigureDetectors(membership, user.csrf_token) && !permissionRefused);
  let rows = $derived((page?.items || []).filter(row => [row.definition.name, row.definition.type, row.site, row.state].some(value => value.toLowerCase().includes(filter.trim().toLowerCase()))));

  onMount(() => { alive = true; void load(); });
  onDestroy(() => { alive = false; readAbort?.abort(); actionAbort?.abort(); page = null; overview = null; review = null; });

  function refused(cause: unknown) { if (cause instanceof APIError && [401, 403].includes(cause.status)) permissionRefused = true; }

  async function load(): Promise<DetectorPage | null> {
    readAbort?.abort();
    const controller = new AbortController(); readAbort = controller;
    loading = true; page = null; overview = null; readError = ""; overviewError = ""; review = null; reviewed = false;
    const results = await Promise.allSettled([
      request<unknown>(`${base}/detectors`, { signal: controller.signal, cache: "no-store" }).then(value => parseDetectorPage(value, membership.id)),
      request<unknown>(`${base}/anomaly-overview`, { signal: controller.signal, cache: "no-store" }).then(parseDetectorOverview),
    ]);
    if (!alive || controller.signal.aborted) return null;
    const [detectors, engine] = results;
    if (detectors.status === "fulfilled") page = detectors.value;
    else { refused(detectors.reason); readError = detectors.reason instanceof Error ? detectors.reason.message : "Detector metadata is unavailable."; }
    if (engine.status === "fulfilled") overview = engine.value;
    else { refused(engine.reason); overviewError = engine.reason instanceof Error ? engine.reason.message : "Engine state is unavailable."; }
    loading = false;
    return page;
  }

  async function beginReview(row: LogDetector, target: DetectorState) {
    if (!canConfigure || loading || busy || row.state === target || detectorStateBlocker(row)) return;
    notice = ""; actionError = ""; review = { row, target }; reviewed = false;
    await tick(); document.getElementById(`review-${row.id}`)?.focus();
  }

  async function cancelReview() {
    const previous = review; review = null; reviewed = false;
    await tick();
    if (previous) document.getElementById(`${previous.target}-${previous.row.id}`)?.focus();
  }

  async function change() {
    if (!review || !reviewed || !canConfigure || busy || loading) return;
    const { row, target } = review;
    if (!page?.items.some(item => item.id === row.id && item.version === row.version && item.state === row.state)) return;
    let body: Record<string, unknown>;
    try { body = detectorStateBody(row, target); }
    catch (cause) { actionError = (cause as Error).message; return; }
    const controller = new AbortController(); actionAbort = controller; busy = true; actionError = ""; notice = "";
    let focusAfter = "", stateRead = false;
    try {
      const result = await request<unknown>(`${base}/detectors/${encodeURIComponent(row.id)}`, {
        method: "PUT", body, csrf: user.csrf_token, version: row.version, signal: controller.signal, cache: "no-store",
      });
      if (!alive || controller.signal.aborted) return;
      const confirmed = confirmedDetector(result, row, target, membership.id);
      stateRead = true;
      const current = await load();
      if (!alive || controller.signal.aborted) return;
      const latest = current?.items.find(item => item.id === row.id);
      if (!latest || latest.version !== confirmed.version || latest.state !== target) {
        actionError = "The update was acknowledged, but the latest stored revision could not be confirmed. Inspect current state before deciding whether to retry. No automatic retry was sent.";
        return;
      }
      confirmedDetector(latest, row, target, membership.id);
      notice = `Confirmed ${target} state for ${row.definition.name || row.id} at revision ${confirmed.version}. ${target === "enabled" ? "Scheduled evaluation still depends on retained evidence and baseline readiness." : "Previously stored evidence was not removed."}`;
      focusAfter = `${target === "enabled" ? "disabled" : "enabled"}-${row.id}`;
    } catch (cause) {
      if (!alive || controller.signal.aborted) return;
      refused(cause);
      actionError = `${cause instanceof Error ? cause.message : "The update outcome could not be confirmed."} ${stateRead ? "Current state was read again; inspect the displayed result." : "Current state will be read again."} No automatic retry was sent.`;
      if (!stateRead) await load();
    } finally {
      if (alive && !controller.signal.aborted) {
        busy = false;
        if (focusAfter) { await tick(); document.getElementById(focusAfter)?.focus(); }
      }
    }
  }
</script>

<section class="detectors-workspace" aria-label="Anomaly detector workspace" aria-busy={loading || busy}>
  <div class="detector-toolbar"><div><h2>Deterministic detector control</h2><p>Review persisted scope and settings before changing scheduled evaluation. Enabling is not proof of detection readiness or accuracy.</p></div><button class="button" disabled={loading || busy} onclick={() => { notice = ""; void load(); }}>Refresh detector state</button></div>
  {#if actionError}<p class="notice error" role="alert">{actionError}</p>{/if}
  {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  {#if permissionRefused}<p class="notice" role="status">Configuration permission was refused. Refresh your session before making further changes.</p>{/if}
  {#if loading}<p role="status">Reading authorized detector configurations and engine evidence…</p>
  {:else}
    {#if overview}<section class="panel engine-evidence" aria-label="Reported anomaly engine state"><h3>Reported engine state: {overview.engine_state.replaceAll("_", " ")}</h3><p>{engineExplanation(overview.engine_state)}</p>
      <dl><div><dt>Enabled detector configurations</dt><dd>{overview.detectors_enabled} / {overview.detectors_total}</dd></div><div><dt>Persisted baselines</dt><dd>{overview.baselines_total}</dd></div><div><dt>Persisted anomalies</dt><dd>{overview.total_anomalies}</dd></div><div><dt>Search storage</dt><dd>{overview.storage.available ? "Available" : "Unavailable"} · {overview.storage.backend}</dd></div><div><dt>Engine version</dt><dd>{overview.model_version}</dd></div><div><dt>Baseline states</dt><dd>{Object.entries(overview.baselines_by_state).map(([state, count]) => `${state}: ${count}`).join(" · ") || "No baseline states returned"}</dd></div></dl>
      {#if overview.storage.detail}<p>{overview.storage.detail}</p>{/if}
      {#if !overview.counts_complete}<p class="notice" role="status">Overview counts cover a bounded set of retained records; they are not complete workspace totals.</p>{/if}
      <p class="muted">Overview and configuration are separate reads, not a transactional snapshot. Anomaly counts and statistical scores do not prove compromise.</p>
    </section>{/if}
    {#if overviewError}<p class="notice error" role="alert">Engine state unavailable: {overviewError} Configuration state alone does not confirm detection readiness.</p>{/if}
    {#if readError}<div class="notice error" role="alert"><strong>Detector read unavailable</strong><span>{readError}</span><button class="button" disabled={busy} onclick={load}>Retry detector read</button></div>
    {:else if page}
      <p>{page.items.length} detector configuration(s) loaded · {page.items.filter(row => row.state === "enabled").length} enabled in this returned list. {page.complete ? "Complete scoped configuration read." : "Bounded read; additional configurations may exist."}</p>
      <p class="muted">{page.note}</p>
      <label class="detector-filter">Filter detectors<input bind:value={filter} oninput={() => { review = null; reviewed = false; }} placeholder="Name, family, site or state" /></label>
      {#if !page.items.length}<div class="empty"><strong>No detector configurations returned</strong><p>Defaults are created as disabled configurations by the worker. No detector or coverage is inferred from an empty list.</p></div>
      {:else if !rows.length}<p>No loaded detector matches this filter.</p>{/if}
      {#each rows as row (row.id)}
        {@const blocker = detectorStateBlocker(row)}
        <article class="panel detector-card" aria-labelledby={`detector-${row.id}`}>
          <header><h3 id={`detector-${row.id}`}>{row.definition.name || row.id}</h3><span class="state">{row.state} · revision {row.version}</span></header>
          <p>{detectorMethod(row.definition.type)}</p>
          <dl><div><dt>Family</dt><dd>{row.definition.type}</dd></div><div><dt>Scope</dt><dd>{row.site || "Whole workspace"}</dd></div><div><dt>Window</dt><dd>{row.definition.window_seconds} seconds</dd></div><div><dt>Minimum retained samples</dt><dd>{row.definition.min_samples}</dd></div><div><dt>History validity</dt><dd>{row.definition.learning_seconds} seconds</dd></div><div><dt>Paging cooldown</dt><dd>{row.definition.cooldown_seconds} seconds</dd></div></dl>
          <details><summary>Review stored configuration</summary><textarea readonly rows="12" aria-label={`Stored configuration for ${row.definition.name || row.id}`} value={JSON.stringify(row.definition, null, 2)}></textarea><p>These settings are read-only here. A state change preserves them and does not move site scope.</p></details>
          {#if blocker}<p class="notice">{blocker}</p>{/if}
          {#if canConfigure}<div class="detector-actions" role="group" aria-label="Detector state"><button id={`enabled-${row.id}`} class="button" disabled={busy || loading || row.state === "enabled" || !!blocker} onclick={() => beginReview(row, "enabled")}>Enable</button><button id={`disabled-${row.id}`} class="button" disabled={busy || loading || row.state === "disabled" || !!blocker} onclick={() => beginReview(row, "disabled")}>Disable</button></div>{/if}
          {#if review?.row.id === row.id && canConfigure}<section class="state-review" aria-label="Detector state review"><h4>Confirm {review.target === "enabled" ? "enable" : "disable"} · revision {review.row.version}</h4>
            <p>{review.target === "enabled" ? "This audited state change permits the worker to evaluate this configuration. Scheduled evaluation can persist baselines, anomalies and qualifying alerts; it still requires suitable retained source evidence." : "This audited state change stops subsequent evaluation under this configuration. Existing baselines, anomalies and alerts remain retained under their normal policies."}</p>
            <label class="review-check"><input id={`review-${row.id}`} type="checkbox" bind:checked={reviewed} disabled={busy} />I reviewed this revision, its source/site scope, settings and scheduling impact.</label>
            <div class="detector-actions"><button class="button primary" disabled={busy || !reviewed} onclick={change}>{busy ? "Recording state…" : review.target === "enabled" ? "Confirm enable" : "Confirm disable"}</button><button class="button" disabled={busy} onclick={cancelReview}>Cancel state change</button></div>
          </section>{/if}
        </article>
      {/each}
    {/if}
    <p class="muted">These statistical detector families are separate from catalogue detection rules. Deviation alone has no blanket MITRE ATT&amp;CK technique mapping. Reviewed catalogue references remain on Detection rules.</p>
  {/if}
</section>

<style>
  .detectors-workspace { display: grid; gap: 16px; min-width: 0; }
  .detector-toolbar, .detector-card header, .detector-actions { display: flex; gap: 12px; flex-wrap: wrap; align-items: center; }
  .detector-toolbar > div { flex: 1; min-width: 220px; } .detector-card header { justify-content: space-between; }
  h2 { font-size: 20px; margin: 0; } h3 { font-size: 18px; margin: 0; } h4 { font-size: 16px; margin: 0; }
  p { line-height: 1.65; } .detector-card, .engine-evidence { padding: 20px; overflow-wrap: anywhere; }
  dl { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; }
  dt { color: var(--muted); font-size: var(--font-size-sm); } dd { margin: 6px 0 0; overflow-wrap: anywhere; }
  .detector-filter { display: grid; gap: 8px; max-width: 640px; } .detector-filter input { min-width: 0; width: 100%; }
  details { border-top: 1px solid var(--border); padding-top: 14px; } summary { cursor: pointer; }
  textarea { display: block; width: 100%; min-width: 0; max-height: 320px; resize: vertical; margin-top: 12px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; padding: 14px; border: 1px solid var(--border); border-radius: 6px; color: var(--text); background: var(--elevated); font-family: var(--font-mono); font-size: var(--font-size-sm); line-height: 1.6; }
  .detector-actions { margin-top: 16px; } .state-review { margin-top: 18px; padding: 16px; border: 1px solid var(--border); border-radius: 6px; }
  .review-check { display: flex; align-items: start; gap: 10px; line-height: 1.6; } .review-check input { margin-top: 5px; flex: 0 0 auto; }
  button:focus-visible, input:focus-visible, textarea:focus-visible, summary:focus-visible { outline: 2px solid var(--color-border-focus); outline-offset: 3px; }
  @media (max-width: 760px) { dl { grid-template-columns: repeat(2, minmax(0, 1fr)); } .detector-card, .engine-evidence { padding: 16px; } }
  @media (max-width: 420px) { dl { grid-template-columns: 1fr; } .detector-toolbar > div { min-width: 0; } }
</style>
