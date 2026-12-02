<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { request, type Membership } from "./api";
  import LogEventDetail from "./LogEventDetail.svelte";
  import { addLogFilter, logResultSummary, pageParameters, pageQuality, parseLogSearch, rollingParameters, searchParameters, type LogSearchPage } from "./logSearch";

  interface Props {
    membership: Membership;
  }

  let { membership }: Props = $props();
  let query = $state(""), range = $state("24"), limit = $state(100), ascending = $state(false), caseSensitive = $state(false);
  const localTime = (date: Date) => new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19);
  let from = $state(localTime(new Date(Date.now() - 86400000))), to = $state(localTime(new Date()));
  let result = $state.raw<LogSearchPage | null>(null);
  let applied = $state(""), appliedHours: number | null = $state(24);
  let trail = $state.raw<string[]>([]), expanded = $state(""), eventID = $state("");
  let loading = $state(false), alive = $state(false), visible = $state(true), online = $state(true), autoRefresh = $state(false);
  let error = $state(""), formError = $state("");
  let controller: AbortController | null = null;
  let generation = 0;
  let timer: ReturnType<typeof setTimeout> | null = null;

  onMount(() => {
    alive = true; visible = !document.hidden; online = navigator.onLine;
    const visibility = () => { visible = !document.hidden; };
    const connectivity = () => { online = navigator.onLine; };
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("online", connectivity); window.addEventListener("offline", connectivity);
    void search();
    return () => {
      document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("online", connectivity); window.removeEventListener("offline", connectivity);
    };
  });
  onDestroy(() => { alive = false; generation++; controller?.abort(); if (timer) clearTimeout(timer); result = null; eventID = ""; });

  function scheduleRefresh(mounted: boolean, enabled: boolean, pending: boolean, isVisible: boolean, isOnline: boolean,
    page: number, expandedID: string, detailID: string, parameters: string, hours: number | null) {
    if (timer) clearTimeout(timer); timer = null;
    if (!mounted || !enabled || pending || !isVisible || !isOnline || page !== 1 || expandedID || detailID || !parameters || hours === null) return;
    timer = setTimeout(() => { void fetchPage(rollingParameters(parameters, hours), [], hours); }, 10000);
  }

  function pauseDraft() { autoRefresh = false; formError = ""; }

  async function search() {
    try {
      const hours = range === "custom" ? null : Number(range);
      const params = searchParameters({ query, hours, from, to, limit: Number(limit), ascending, caseSensitive });
      formError = ""; await fetchPage(params, [], hours);
    } catch (cause) { formError = cause instanceof Error ? cause.message : "The query controls are invalid."; }
  }

  async function fetchPage(params: URLSearchParams, nextTrail: string[], hours: number | null) {
    controller?.abort();
    const requestController = new AbortController(); controller = requestController;
    const requestGeneration = ++generation;
    loading = true; error = ""; result = null; expanded = ""; eventID = "";
    try {
      const page = parseLogSearch(await request<unknown>(`${base}/search?${params}`, { signal: requestController.signal, cache: "no-store" }));
      if (params.has("as_of") && page.as_of !== params.get("as_of")) throw new Error("The cursor response changed its receipt cutoff. Start a fresh search.");
      if (page.next_cursor && page.next_cursor === params.get("cursor")) throw new Error("The log cursor did not advance. Start a fresh search.");
      if (!alive || requestController.signal.aborted || generation !== requestGeneration) return;
      result = page; applied = params.toString(); appliedHours = hours; trail = nextTrail;
    } catch (cause) {
      if (alive && !requestController.signal.aborted && generation === requestGeneration) {
        result = null; autoRefresh = false; error = cause instanceof Error ? cause.message : "The scoped query is unavailable.";
      }
    } finally { if (alive && !requestController.signal.aborted && generation === requestGeneration) loading = false; }
  }

  function next() {
    if (!result?.next_cursor || loading) return;
    autoRefresh = false;
    const params = pageParameters(applied, result.as_of, result.next_cursor);
    void fetchPage(params, [...trail, new URLSearchParams(applied).get("cursor") || ""], appliedHours);
  }

  function previous() {
    if (!result || !trail.length || loading) return;
    autoRefresh = false;
    void fetchPage(pageParameters(applied, result.as_of, trail[trail.length - 1]), trail.slice(0, -1), appliedHours);
  }

  function filter(field: "hostname" | "source_id" | "severity", value: string) {
    pauseDraft(); query = addLogFilter(new URLSearchParams(applied).get("q") || "", field, value);
    const params = new URLSearchParams(applied); params.set("q", query);
    params.delete("cursor"); params.delete("as_of");
    range = appliedHours === null ? "custom" : String(appliedHours);
    limit = Number(params.get("limit")); ascending = params.get("ascending") === "true"; caseSensitive = params.get("case_sensitive") === "true";
    void fetchPage(params, [], appliedHours);
  }
  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}/logs`);
  let pageNumber = $derived(trail.length + 1);
  let quality = $derived(result ? pageQuality(result.events) : null);
  let severityCounts = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const ev of result?.events || []) {
      const k = (ev.severity || "unknown").toLowerCase();
      counts.set(k, (counts.get(k) || 0) + 1);
    }
    return [...counts.entries()].sort((a, b) => b[1] - a[1]);
  });
  let pageHistogram = $derived.by(() => {
    const evs = result?.events || [];
    const stamps = evs.map((e) => Date.parse(e.timestamp)).filter(Number.isFinite);
    if (!stamps.length) return [];
    const minT = Math.min(...stamps);
    const maxT = Math.max(...stamps);
    const binCount = 24;
    const span = Math.max(1000, maxT - minT);
    const bins = Array.from({ length: binCount }, (_, i) => ({
      label: new Date(minT + (i / binCount) * span).toISOString().slice(11, 19) + "Z",
      count: 0,
    }));
    for (const t of stamps) {
      const idx = Math.min(binCount - 1, Math.floor(((t - minT) / span) * binCount));
      bins[idx].count++;
    }
    const maxC = Math.max(1, ...bins.map((b) => b.count));
    return bins.map((b) => ({ ...b, pct: (b.count / maxC) * 100 }));
  });
  $effect(() => {
    scheduleRefresh(alive, autoRefresh, loading, visible, online, pageNumber, expanded, eventID, applied, appliedHours);
  });
</script>

<section class="explorer" aria-label="Log explorer" aria-busy={loading}>
  <form class="search-controls panel" onsubmit={(event) => { event.preventDefault(); void search(); }}>
    <label class="query-field">AETHER query<input bind:value={query} maxlength="4096" oninput={pauseDraft} placeholder="message text or field:value" /></label>
    <label>Time range<select bind:value={range} onchange={pauseDraft}><option value="1">Last hour</option><option value="24">Last 24 hours</option><option value="168">Last 7 days</option><option value="744">Last 31 days</option><option value="custom">Custom interval</option></select></label>
    <label>Page size<select bind:value={limit} onchange={pauseDraft}><option value={50}>50 events</option><option value={100}>100 events</option><option value={200}>200 events</option></select></label>
    <label>Event order<select bind:value={ascending} onchange={pauseDraft}><option value={false}>Newest first</option><option value={true}>Oldest first</option></select></label>
    {#if range === "custom"}<label>From · local time<input type="datetime-local" step="1" bind:value={from} oninput={pauseDraft} /></label><label>To · local time<input type="datetime-local" step="1" bind:value={to} oninput={pauseDraft} /></label>{/if}
    <label class="check"><input type="checkbox" bind:checked={caseSensitive} onchange={pauseDraft} />Case sensitive</label>
    <button class="button primary" disabled={loading}>{loading ? "Searching…" : "Search logs"}</button>
  </form>
  <fieldset class="update-controls" aria-label="Log update controls"><legend>Updates</legend>
    <label><input type="checkbox" bind:checked={autoRefresh} disabled={!result || appliedHours === null || pageNumber !== 1} />Auto refresh · 10 seconds</label>
    <span class="muted">{!online ? "Offline; automatic reads paused." : !visible ? "Hidden; automatic reads paused." : expanded || eventID ? "Automatic reads paused while inspecting an event." : autoRefresh ? "Rolling applied query; search boundaries advance each cycle." : "Manual snapshot. Search indexing and collection health are separate."}</span>
  </fieldset>
  {#if formError}<p class="notice error" role="alert">{formError} Existing results still describe their applied query.</p>{/if}
  {#if error}<div class="notice error" role="alert"><strong>Log search unavailable</strong><span>{error}</span><button class="button" onclick={search}>Retry search</button></div>{/if}
  {#if loading}<p role="status">Reading the permitted stored-event projection…</p>
  {:else if result}
    <section class="panel results" aria-label="Log search results">
      <header><h2>Stored events</h2><p role="status">{logResultSummary(result, pageNumber)}</p></header>
      <details class="applied"><summary>Applied query, UTC bounds and completeness</summary><dl>
        <div><dt>Applied query</dt><dd>{new URLSearchParams(applied).get("q") || "All permitted events"}</dd></div>
        <div><dt>UTC interval</dt><dd>{new URLSearchParams(applied).get("from")} → {new URLSearchParams(applied).get("to")}</dd></div>
        <div><dt>Receipt cutoff</dt><dd>{result.as_of}</dd></div>
        <div><dt>Order</dt><dd>{new URLSearchParams(applied).get("ascending") === "true" ? "Oldest first" : "Newest first"}</dd></div>
      </dl><p class="muted">The receipt cutoff preserves paging boundaries; this is not a transactional store snapshot. Unsubmitted edits do not change these results.</p></details>
      <nav class="paging" aria-label="Log result pages"><button class="button" disabled={!trail.length || loading} onclick={previous}>Previous page</button><span>Page {pageNumber}</span><button class="button" disabled={!result.next_cursor || loading} onclick={next}>Next page</button></nav>
      {#if result.events.length && quality}
        <p class="quality muted">Displayed page: {quality.parsed} parsed · {quality.unparsed} unparsed · {quality.failed} failed parses · {quality.unknownSeverity} unknown severities. Missing metadata is not evidence of a harmless event.</p>
        <div class="page-visuals" aria-label="Displayed page severity and time distribution">
          <div class="sev-strip">
            {#each severityCounts as [sev, count] (sev)}
              <button type="button" class="sev-chip" disabled={sev === "unknown"} onclick={() => sev !== "unknown" && filter("severity", sev)}>
                <span>{sev}</span><b>{count}</b>
              </button>
            {/each}
          </div>
          {#if pageHistogram.length}
            <svg class="page-hist" viewBox="0 0 480 44" role="img" aria-label="Event density across displayed page">
              <title>Event density across displayed page ({result.events.length} events)</title>
              {#each pageHistogram as bin, i (i)}
                <rect x={i * 20 + 2} y={40 - Math.max(2, (bin.pct / 100) * 36)} width="16" height={Math.max(2, (bin.pct / 100) * 36)} rx="1.5" fill={bin.count ? "var(--color-analytics, #8250df)" : "var(--border)"}>
                  <title>{bin.label}: {bin.count} event{bin.count === 1 ? "" : "s"}</title>
                </rect>
              {/each}
            </svg>
          {/if}
        </div>
      {/if}
      {#if !result.events.length}<div class="empty"><strong>{result.complete ? "No events matched this query" : "No events returned; result is incomplete"}</strong><p>Review the applied interval, filters and source coverage. This result does not establish healthy ingestion.</p></div>
      {:else}<div class="table-scroll" role="region" aria-label="Scrollable log events"><table><thead><tr><th>Severity</th><th>Message</th><th>Host / source</th><th>Recorded time</th><th>Inspect</th></tr></thead><tbody>
        {#each result.events as event (event.event_id)}<tr>
          <td>{#if event.severity}<button class="pivot" onclick={() => filter("severity", event.severity || "")}>{event.severity}</button>{:else}Unknown{/if}</td>
          <td data-field="message"><button class="log-message" class:expanded={expanded === event.event_id} aria-label={expanded === event.event_id ? "Collapse event message" : "Expand event message"} aria-describedby={`message-${event.event_id}`} aria-expanded={expanded === event.event_id} onclick={() => expanded = expanded === event.event_id ? "" : event.event_id}><span id={`message-${event.event_id}`}>{event.message}</span></button><small>{event.parse_status || "Parse state not recorded"}</small></td>
          <td>{#if event.hostname}<button class="pivot" onclick={() => filter("hostname", event.hostname || "")}>{event.hostname}</button>{:else}<span>Host not recorded</span>{/if}{#if event.source_id}<button class="pivot source" onclick={() => filter("source_id", event.source_id || "")}>{event.source_name || event.source_id}</button>{:else}<small>Source not recorded</small>{/if}</td>
          <td class="clock">{event.timestamp}</td><td><button class="button" onclick={() => eventID = event.event_id}>Inspect event</button></td>
        </tr>{/each}
      </tbody></table></div>{/if}
    </section>
  {/if}
  {#if eventID}{#key eventID}<LogEventDetail {base} {eventID} role={membership.role} onClose={() => eventID = ""} />{/key}{/if}
</section>

<style>
  .explorer { display: grid; gap: 16px; min-width: 0; }
  .search-controls { display: flex; gap: 12px; align-items: end; flex-wrap: wrap; padding: 18px; }
  .search-controls label { display: grid; gap: 7px; min-width: 150px; font-size: 13px; }
  .query-field { flex: 1 1 350px; }
  .search-controls input:not([type="checkbox"]), select { min-width: 0; width: 100%; padding: 10px; border: 1px solid var(--border); border-radius: 6px; background: var(--elevated); color: var(--text); }
  .search-controls .check { display: flex; gap: 8px; align-items: center; }
  .update-controls { display: flex; gap: 18px; align-items: center; flex-wrap: wrap; border: 1px solid var(--border); border-radius: 6px; padding: 10px 14px; min-width: 0; }
  .update-controls legend { color: var(--muted); font-size: 12px; }
  .update-controls label { display: flex; align-items: center; gap: 8px; }
  .results header, .applied, .paging, .quality { padding: 0 18px; }
  .results header { padding-top: 18px; } h2 { font-size: 18px; margin: 0; }
  .applied dl { display: grid; gap: 12px; } dt { color: var(--muted); font-size: 12px; } dd { margin: 5px 0 0; overflow-wrap: anywhere; font-family: var(--font-mono); font-size: var(--font-size-sm); }
  .paging { display: flex; align-items: center; flex-wrap: wrap; gap: 14px; margin: 18px 0; }
  table { width: 100%; border-collapse: collapse; min-width: 800px; table-layout: fixed; }
  th { text-align: start; color: var(--muted); background: var(--elevated); padding: 12px; font-size: 12px; }
  td { border-top: 1px solid var(--border); padding: 12px; vertical-align: top; overflow-wrap: anywhere; }
  th:nth-child(1) { width: 10%; } th:nth-child(2) { width: 42%; } th:nth-child(3) { width: 19%; } th:nth-child(4) { width: 17%; } th:nth-child(5) { width: 12%; }
  .log-message { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; width: 100%; border: 0; background: transparent; color: var(--text); padding: 0; text-align: start; white-space: pre-wrap; overflow-wrap: anywhere; }
  .log-message.expanded { display: block; -webkit-line-clamp: unset; line-clamp: unset; }
  .log-message, .clock, .pivot { font-family: var(--font-mono); font-size: var(--font-size-sm); line-height: 1.6; }
  small { display: block; color: var(--muted); font-size: 12px; margin-top: 6px; }
  .pivot { border: 0; background: transparent; padding: 0; text-align: start; color: var(--text); overflow-wrap: anywhere; max-width: 100%; }
  .pivot:hover { text-decoration: underline; } .source { display: block; margin-top: 6px; color: var(--muted); }
  .page-visuals { display: grid; gap: 8px; padding: 0 18px 12px; }
  .sev-strip { display: flex; flex-wrap: wrap; gap: 6px; }
  .sev-chip { display: inline-flex; gap: 6px; align-items: center; padding: 3px 9px; border-radius: 999px; border: 1px solid var(--border); background: var(--elevated); color: var(--text); font-size: 12px; min-height: 26px; }
  .page-hist { width: 100%; height: 44px; display: block; }
  input:focus-visible, select:focus-visible, button:focus-visible, summary:focus-visible { outline: 2px solid var(--color-border-focus); outline-offset: 3px; }
  button:disabled { cursor: not-allowed; }
  @media (max-width: 760px) { .search-controls label { flex: 1 1 100%; min-width: 0; } .results header, .applied, .paging, .quality { padding-inline: 12px; } }
</style>
