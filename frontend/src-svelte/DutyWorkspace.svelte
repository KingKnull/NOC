<script lang="ts">
  import { onMount, onDestroy, tick, untrack } from "svelte";
  import { APIError, request, formatTime, label, type Entity, type User, type Membership } from "./api";
  import PagingEvidence from "./PagingEvidence.svelte";
  import { calendarParameters, parseDutyCalendar, currentDuty, calendarDays, coverageLabel, parseDutyRecord, parseDutyPage, mayConfigureDuty, dutyActionBlocker, dutyDraftBody, confirmDutyMutation, type DutyPage, type DutyCalendar, type DutyKind, type DutyDraft, type CoverageStatus } from "./duty";

  interface Props {
    route: "notifications" | "oncall_schedules" | "notification_routes";
    user: User;
    membership: Membership;
    workspaceState: string;
  }

  let {
    route,
    user,
    membership,
    workspaceState
  }: Props = $props();
  type Pending = { path: string; key: string; body: Record<string, string>; expected: string; previous?: Entity };
  let page = $state.raw<DutyPage | null>(null), calendar = $state.raw<DutyCalendar | null>(null);
  let selected = $state.raw<Entity | null>(null);
  let review = $state.raw<{ row: Entity; action: "approve" | "cancel" } | null>(null);
  let pending = $state.raw<Pending | null>(null);
  let reviewed = $state(false), showDraft = $state(false), drafting = $state(false);
  let alive = false, loading = $state(true), calendarLoading = $state(false), detailLoading = $state(false), busy = $state(false), denied = $state(false);
  let listError = $state(""), calendarError = $state(""), detailError = $state(""), actionError = $state(""), notice = $state(""), memberError = $state("");
  let cursor = "", history = $state.raw<string[]>([]);
  let search = $state(""), appliedSearch = "";
  let site = $state(untrack(() => membership.sites?.[0] || "")), appliedSite = $state(untrack(() => site));
  let horizon = $state(7);
  const today = new Date(); today.setUTCHours(0, 0, 0, 0);
  let from = $state(today.toISOString().slice(0, 10));
  let members = $state.raw<Array<{ id: string; name: string }>>([]);
  let draft: DutyDraft = $state(untrack(() => ({ name: "", site, from: "", to: "", reason: "", primary: "", secondary: "", primaryRoute: "", fallbackRoute: "", timeout: "300" })));
  let draftStart = $state(""), draftEnd = $state("");
  const reads = new Set<AbortController>();
  let listRead: AbortController | null = null, calendarRead: AbortController | null = null, detailRead: AbortController | null = null, memberRead: AbortController | null = null;

  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}`);
  let canConfigure = $derived(workspaceState === "active" && mayConfigureDuty(membership, user.csrf_token) && !denied);
  let dutyKind = $derived(route as DutyKind);
  let current = $derived(calendar ? currentDuty(calendar) : null);
  let days = $derived(calendar ? calendarDays(calendar) : []);
  let warningSegments = $derived(calendar?.segments.filter(segment => segment.status !== "covered").length ?? 0);

  onMount(() => { alive = true; void loadList(); if (route === "oncall_schedules") void loadCalendar(); });
  onDestroy(() => { alive = false; reads.forEach(read => read.abort()); page = null; selected = null; calendar = null; pending = null; });
  function controller() { const read = new AbortController(); reads.add(read); return read; }
  function message(cause: unknown) { return cause instanceof Error ? cause.message : "The current-authority read failed."; }
  function refuse(cause: unknown) { if (cause instanceof APIError && [401, 403].includes(cause.status)) denied = true; }

  async function loadList() {
    listRead?.abort(); const read = controller(); listRead = read;
    loading = true; page = null; listError = ""; review = null; reviewed = false; selected = null;
    detailRead?.abort(); detailError = "";
    const params = new URLSearchParams({ limit: "50", sort: "updated" });
    if (cursor) params.set("cursor", cursor);
    if (appliedSearch) params.set("q", appliedSearch);
    if (appliedSite) params.set("site", appliedSite);
    try {
      const result = await request<unknown>(`${base}/${route}?${params}`, { signal: read.signal, cache: "no-store" });
      if (alive && !read.signal.aborted) page = parseDutyPage(result, membership.id);
    } catch (cause) { if (alive && !read.signal.aborted) { refuse(cause); listError = message(cause); } }
    finally { reads.delete(read); if (alive && !read.signal.aborted) loading = false; }
  }

  async function loadCalendar() {
    calendarRead?.abort(); const read = controller(); calendarRead = read;
    calendarLoading = true; calendar = null; calendarError = "";
    try {
      if (!/^\d{4}-\d{2}-\d{2}$/.test(from)) throw new Error("Choose the first UTC calendar date.");
      const start = new Date(`${from}T00:00:00Z`);
      const params = calendarParameters(start.toISOString(), new Date(start.getTime() + horizon * 86400000).toISOString(), appliedSite);
      const result = await request<unknown>(`${base}/oncall-calendar?${params}`, { signal: read.signal, cache: "no-store" });
      if (alive && !read.signal.aborted) calendar = parseDutyCalendar(result, membership.id, params);
    } catch (cause) { if (alive && !read.signal.aborted) { refuse(cause); calendarError = message(cause); } }
    finally { reads.delete(read); if (alive && !read.signal.aborted) calendarLoading = false; }
  }

  function applyScope() {
    if (busy || pending) return;
    appliedSearch = search.trim(); appliedSite = site; cursor = ""; history = [];
    memberRead?.abort();
    showDraft = false; members = []; draft.primary = ""; draft.secondary = "";
    void loadList(); if (route === "oncall_schedules") void loadCalendar();
  }
  function refresh() { if (busy || pending) return; cursor = ""; history = []; void loadList(); if (route === "oncall_schedules") void loadCalendar(); }
  function next() { if (!page?.next_cursor) return; history = [...history, cursor]; cursor = page.next_cursor; void loadList(); }
  function previous() { if (!history.length) return; cursor = history[history.length - 1]; history = history.slice(0, -1); void loadList(); }

  async function inspect(row: Entity) {
    if (busy || pending) return;
    detailRead?.abort(); const read = controller(); detailRead = read;
    detailLoading = true; selected = null; detailError = ""; review = null; reviewed = false; actionError = "";
    try {
      const result = await request<unknown>(`${base}/${route}/${encodeURIComponent(row.id)}`, { signal: read.signal, cache: "no-store" });
      if (!alive || read.signal.aborted) return;
      const detail = parseDutyRecord(result, membership.id);
      if (detail.id !== row.id) throw new Error("The detail read returned another record.");
      selected = detail;
      await tick(); document.getElementById("duty-detail-title")?.focus();
    } catch (cause) { if (alive && !read.signal.aborted) { refuse(cause); detailError = message(cause); } }
    finally { reads.delete(read); if (alive && !read.signal.aborted) detailLoading = false; }
  }

  async function openDraft() {
    if (!canConfigure || pending || busy) return;
    showDraft = !showDraft; review = null; reviewed = false; actionError = "";
    if (!showDraft || route !== "oncall_schedules") return;
    memberRead?.abort(); const read = controller(); memberRead = read; members = []; memberError = ""; drafting = true;
    try {
      const result = await request<{ items?: Array<{ id: string; name: string }> }>(`${base}/oncall-members${appliedSite ? `?${new URLSearchParams({ site: appliedSite })}` : ""}`, { signal: read.signal, cache: "no-store" });
      if (!alive || read.signal.aborted) return;
      if (!Array.isArray(result.items) || !result.items.every(member => typeof member.id === "string" && typeof member.name === "string")) throw new Error("Eligible responders could not be established.");
      members = result.items;
    } catch (cause) { if (alive && !read.signal.aborted) { refuse(cause); memberError = message(cause); } }
    finally { reads.delete(read); if (alive && !read.signal.aborted) drafting = false; }
  }

  async function propose() {
    if (!canConfigure || busy || pending || !reviewed) return;
    actionError = ""; notice = "";
    try {
      const body = dutyDraftBody(dutyKind, { ...draft, site: appliedSite, from: `${draftStart}:00Z`, to: `${draftEnd}:00Z` });
      if (route === "oncall_schedules" && (!members.some(member => member.id === body.primary_id) || !members.some(member => member.id === body.secondary_id))) throw new Error("Read current eligible responders and select both tiers.");
      pending = { path: `${base}/${route}`, key: crypto.randomUUID(), body, expected: "requested" };
      await submitPending();
    } catch (cause) { actionError = message(cause); }
  }

  async function act() {
    if (!review || !reviewed || !canConfigure || busy || pending || dutyActionBlocker(review.row, review.action, user.id)) return;
    pending = { path: `${base}/${route}/${encodeURIComponent(review.row.id)}/${review.action}`, body: {}, key: crypto.randomUUID(), previous: review.row, expected: review.action === "approve" ? "approved" : "cancelled" };
    await submitPending();
  }

  async function submitPending() {
    if (!pending || !canConfigure || busy) return;
    const operation = pending, write = controller(); busy = true; actionError = ""; notice = "";
    try {
      const response = await request<unknown>(operation.path, { method: "POST", body: operation.body, csrf: user.csrf_token, ...(operation.previous ? { version: operation.previous.version } : {}), idempotencyKey: operation.key, signal: write.signal });
      if (!alive || write.signal.aborted) return;
      const acknowledged = confirmDutyMutation(response, membership.id, operation.expected, operation.previous);
      if (!operation.previous && Object.entries(operation.body).some(([key, value]) => {
        if (["starts_at", "ends_at"].includes(key)) return Date.parse(String(acknowledged[key])) !== Date.parse(value);
        if (key === "ack_timeout_seconds") return acknowledged[key] !== Number(value);
        return acknowledged[key] !== value;
      })) throw new Error("The API acknowledged a different proposal. Inspect stored records before retrying.");
      pending = null; showDraft = false; review = null; reviewed = false;
      const current = parseDutyRecord(await request<unknown>(`${base}/${route}/${encodeURIComponent(acknowledged.id)}`, { signal: write.signal, cache: "no-store" }), membership.id);
      if (!alive || write.signal.aborted) return;
      if (current.id !== acknowledged.id || current.version !== acknowledged.version || current.state !== operation.expected) throw new Error("The action was acknowledged, but the latest stored revision could not be confirmed. Refresh and inspect current state.");
      notice = `Confirmed ${operation.expected} state for ${String(current.name || current.id)} at revision ${current.version}.`;
      draft.name = ""; draft.reason = "";
      cursor = ""; history = []; await loadList();
      if (route === "oncall_schedules") await loadCalendar();
    } catch (cause) {
      if (!alive || write.signal.aborted) return;
      refuse(cause);
      if (cause instanceof APIError && cause.status >= 400 && cause.status < 500) { pending = null; review = null; reviewed = false; selected = null; }
      actionError = `${message(cause)} No automatic retry was sent. ${pending ? "The request identity is retained for an explicit retry of the exact submission; its outcome is unconfirmed." : "Refresh and inspect current state before making another change."}`;
    } finally { reads.delete(write); if (alive && !write.signal.aborted) busy = false; }
  }

  function abandonPending() {
    if (busy) return;
    pending = null; review = null; reviewed = false; showDraft = false;
    notice = "Unconfirmed request set aside. No reversal was sent; inspect stored records before submitting another proposal.";
    refresh();
  }
</script>

<section class="duty-workspace" aria-label="Paging and duty workspace">
  <div class="workspace-heading"><div><p class="eyebrow">RESPONSE CONTINUITY</p><h2>{route === "notifications" ? "Follow the page through delivery" : route === "oncall_schedules" ? "Know who has the next shift" : "Review the escalation path"}</h2><p>{route === "notifications" ? "A recorded intent does not establish delivery or human response." : route === "oncall_schedules" ? "Approved duty, current responder eligibility and explicit coverage gaps." : "Local gateway destinations, effective windows and independent approval."}</p></div><button class="button" disabled={loading || busy || !!pending} onclick={refresh}>Refresh workspace</button></div>
  <form class="scope-bar panel" onsubmit={(event) => { event.preventDefault(); void applyScope(); }}>
    <label>Site{#if membership.sites?.length}<select bind:value={site} aria-label="Site" disabled={busy || !!pending}>{#each membership.sites as allowedSite}<option value={allowedSite}>{allowedSite}</option>{/each}</select>{:else}<input bind:value={site} placeholder="Whole-workspace duty" maxlength="256" disabled={busy || !!pending} />{/if}</label>
    <label class="search-label">Search records<input bind:value={search} maxlength="256" placeholder="Name, owner or state" disabled={busy || !!pending} /></label>
    {#if route === "oncall_schedules"}<label>First date (UTC)<input type="date" bind:value={from} disabled={busy || !!pending} /></label><label>Horizon<select bind:value={horizon} aria-label="Horizon" disabled={busy || !!pending}><option value={7}>Week · 7 days</option><option value={31}>Month · 31 days</option></select></label>{/if}
    <button class="button" disabled={busy || !!pending}>Apply scope</button>
  </form>
  {#if actionError}<p class="notice error" role="alert">{actionError}</p>{/if}
  {#if notice}<p class="notice" role="status">{notice}</p>{/if}
  {#if denied}<p class="notice error" role="alert">Current permission was refused. Session refresh is required before further configuration changes.</p>{/if}
  {#if pending && !busy}<div class="notice" role="status"><span>Submission outcome is unconfirmed. No new payload will be substituted.</span><button class="button" disabled={!canConfigure} onclick={submitPending}>Retry exact submission</button><button class="button" onclick={abandonPending}>Inspect without resubmitting</button></div>{/if}

  {#if route === "oncall_schedules"}
    <section class="panel calendar-panel" aria-label="Approved duty coverage" aria-busy={calendarLoading}>
      {#if calendarLoading}<p role="status">Reading approved duty and current responder authority…</p>
      {:else if calendarError}<div class="notice error" role="alert"><strong>Coverage unavailable</strong><span>{calendarError}</span><button class="button" disabled={busy || !!pending} onclick={loadCalendar}>Retry coverage read</button></div>
      {:else if calendar}
        <header class="coverage-head"><div><p class="eyebrow">DUTY AT EVALUATION TIME</p><h3>{current ? coverageLabel(current.status) : "Evaluation time is outside this calendar window"}</h3><p>As of {formatTime(calendar.as_of)} · {calendar.site || "Whole workspace"}</p></div><div><span>Primary</span><strong>{current?.status === "covered" ? current.primary_name || "Name not recorded" : "No confirmed current responder"}</strong><span>Secondary</span><strong>{current?.status === "covered" ? current.secondary_name || "Name not recorded" : "No confirmed current responder"}</strong></div></header>
        <div class="calendar-summary"><span>{calendar.occurrences} approved occurrences</span><span>{warningSegments} intervals require review</span><span>Times shown in UTC</span></div>
        <div class="legend" aria-label="Coverage legend">{#each ["covered", "coverage_gap", "ambiguous_coverage", "recipient_unavailable"] as status}<span><i class={status}></i>{coverageLabel(status as CoverageStatus)}</span>{/each}</div>
        <div class="calendar-grid" role="list" aria-label="Daily duty coverage">{#each days as day}<div class="calendar-day" role="listitem"><strong>{day.date}</strong><div class="calendar-track" aria-hidden="true">{#each day.segments as segment}<span class={segment.status} style={`left:${segment.offset}%;width:${segment.width}%`}></span>{/each}</div><ul>{#each day.segments as segment}<li><span class={`coverage-text ${segment.status}`}>{coverageLabel(segment.status)}</span><span>{segment.status === "covered" ? `${segment.primary_name || "Name not recorded"} / ${segment.secondary_name || "Name not recorded"}` : segment.name || "Review coverage"}</span><time>{segment.starts_at.slice(11, 16)} → {segment.ends_at.slice(0, 10) > day.date ? "24:00" : segment.ends_at.slice(11, 16)} UTC</time></li>{/each}</ul></div>{/each}</div>
        <p>Duty is evaluated under current membership. Paging routes are not evaluated; this calendar does not establish delivery, historical availability or future responder eligibility.</p>
      {/if}
    </section>
  {/if}

  <div class="list-heading"><h3>{route === "notifications" ? "Paging outbox" : route === "oncall_schedules" ? "Duty requests and rotations" : "Gateway routing policies"}</h3>{#if canConfigure && route !== "notifications"}<button class="button primary" disabled={busy || !!pending} onclick={openDraft}>{showDraft ? "Close proposal" : route === "oncall_schedules" ? "Propose shift" : "Propose route"}</button>{/if}</div>
  {#if showDraft && canConfigure && route !== "notifications"}
    <form class="panel proposal" onsubmit={(event) => { event.preventDefault(); void propose(); }} aria-label="Coordination proposal">
      <h3>{route === "oncall_schedules" ? "Propose an absolute duty window" : "Propose a paging route"}</h3><p>Site: {appliedSite || "Whole workspace"}. The proposal remains requested until a different current lead or administrator approves it.</p>
      <fieldset disabled={busy || !!pending}><div class="form-grid" oninput={() => reviewed = false}><label>Name<input bind:value={draft.name} maxlength="256" required /></label><label>Starts (UTC)<input type="datetime-local" bind:value={draftStart} required /></label><label>Ends (UTC)<input type="datetime-local" bind:value={draftEnd} required /></label>
      {#if route === "oncall_schedules"}{#if drafting}<p role="status">Reading eligible responders…</p>{/if}{#if memberError}<p class="notice error" role="alert">{memberError}</p>{/if}<label>Primary responder<select bind:value={draft.primary} aria-label="Primary responder" required><option value="">Choose primary</option>{#each members as member}<option value={member.id}>{member.name}</option>{/each}</select></label><label>Secondary responder<select bind:value={draft.secondary} aria-label="Secondary responder" required><option value="">Choose secondary</option>{#each members as member}<option value={member.id}>{member.name}</option>{/each}</select></label>
      {:else}<label>Primary gateway route<input bind:value={draft.primaryRoute} placeholder="gateway-owned reference" maxlength="256" required /></label><label>Fallback gateway route<input bind:value={draft.fallbackRoute} placeholder="gateway-owned reference" maxlength="256" required /></label><label>Acknowledgement timeout (seconds)<input type="text" inputmode="numeric" bind:value={draft.timeout} required /></label>{/if}
      <label class="full-width-field">Review reason<textarea bind:value={draft.reason} maxlength="4000" rows="3" required></textarea></label></div><label class="review-check"><input type="checkbox" bind:checked={reviewed} required /> I reviewed the site, UTC interval and {route === "oncall_schedules" ? "two responder identities" : "gateway references and timeout"}.</label><button class="button primary" disabled={!reviewed || drafting || !!memberError}>Submit proposal</button></fieldset>
      <p class="muted">Recurring shift editing and replacement gap-impact approval remain open migration work. Existing recurring and replacement records are retained in the list.</p>
    </form>
  {/if}

  {#if loading}<div class="loading-panel" role="status" aria-busy="true"><strong>Reading authorized {route === "notifications" ? "notifications" : "coordination records"}…</strong></div>
  {:else if listError}<div class="notice error" role="alert"><strong>Records unavailable</strong><span>{listError}</span><button class="button" disabled={busy || !!pending} onclick={loadList}>Retry records read</button></div>
  {:else if page}
    <p class="muted">Page {history.length + 1} · {page.items.length} records returned · {page.next_cursor ? "more records available" : "end of this scoped page sequence"}. This is not a total inventory or a frozen snapshot.</p>
    <div class="duty-split" class:has-detail={detailLoading || !!detailError || !!selected}><section class="panel table-panel" aria-label="Coordination records"><div class="table-scroll"><table><thead>{#if route === "notifications"}<tr><th>Notification</th><th>Recipient / channel</th><th>Gateway / delivery</th><th>Attempts</th><th>Acknowledgement</th><th>Deadline</th></tr>{:else}<tr><th>{route === "oncall_schedules" ? "Duty" : "Policy"}</th><th>State</th><th>{route === "oncall_schedules" ? "Primary / secondary" : "Primary / fallback"}</th><th>Effective interval (UTC)</th></tr>{/if}</thead><tbody>{#each page.items as row (row.id)}<tr class:chosen={selected?.id === row.id}><td><button class="record-link" disabled={busy || !!pending} onclick={() => inspect(row)}>{label(row.name || row.id)}</button><small>{label(row.site || "Whole workspace")}</small></td>{#if route === "notifications"}<td>{label(row.recipient_name)}<small>{label(row.channel)}</small></td><td>{label(row.state)}<small>{label(row.delivery_state)}</small></td><td>{typeof row.attempts === "number" ? row.attempts : "Unknown"}</td><td>{label(row.ack_state)}</td><td>{formatTime(String(row.ack_deadline_at || ""))}</td>{:else}<td>{label(row.duty_status || row.state)}</td><td>{route === "oncall_schedules" ? label(row.primary_name) : label(row.primary_route)}<small>{route === "oncall_schedules" ? label(row.secondary_name) : label(row.fallback_route)}</small></td><td>{String(row.starts_at || "Not recorded")}<small>{String(row.ends_at || "Not recorded")}</small></td>{/if}</tr>{/each}</tbody></table></div>{#if !page.items.length}<div class="empty"><strong>No {route === "notifications" ? "paging records" : "coordination records"} returned</strong><p>This completed read does not establish delivery, coverage or service health.</p></div>{/if}</section>
    {#if detailLoading || detailError || selected}<section class="panel record-detail" aria-label="Selected coordination record">
      {#if detailLoading}<p role="status">Reading current record version…</p>{:else if detailError}<p class="notice error" role="alert">{detailError}</p>
      {:else if selected}
        <div class="detail-heading"><p class="eyebrow">CURRENT RECORD · REVISION {selected.version}</p><h3 id="duty-detail-title" tabindex="-1">{label(selected.name || selected.id)}</h3><p>{label(selected.state)} · {label(selected.site || "Whole workspace")}</p></div>
        {#if route === "notifications"}{#key selected.id}<PagingEvidence {base} workspace={membership.id} notification={selected} />{/key}
        {:else}
          <dl class="record-facts"><div><dt>Requested by</dt><dd>{label(selected.requester || selected.requester_id)}</dd></div><div><dt>Approved by</dt><dd>{label(selected.approver)}</dd></div><div><dt>Effective from</dt><dd>{String(selected.starts_at || "Not recorded")}</dd></div><div><dt>Effective to</dt><dd>{String(selected.ends_at || "Not recorded")}</dd></div>{#if route === "notification_routes"}<div><dt>Acknowledgement timeout</dt><dd>{typeof selected.ack_timeout_seconds === "number" ? `${selected.ack_timeout_seconds} seconds` : "Unknown"}</dd></div>{/if}</dl>
          {#if selected.replaces_id}<p class="notice">Replacement for {String(selected.replaces_id)}. This record requires the separate exact replacement-impact review; ordinary approval and cancellation are blocked here.</p>{/if}
          {#if canConfigure}<div class="action-controls"><button class="button" disabled={busy || !!pending || !!dutyActionBlocker(selected, "approve", user.id)} onclick={() => { review = { row: selected as Entity, action: "approve" }; reviewed = false; }}>Review approval</button><button class="button" disabled={busy || !!pending || !!dutyActionBlocker(selected, "cancel", user.id)} onclick={() => { review = { row: selected as Entity, action: "cancel" }; reviewed = false; }}>Review cancellation</button></div><p class="muted">{dutyActionBlocker(selected, "approve", user.id) || "Independent approval is available for this current revision."}</p>{/if}
          {#if review}<form class="action-review" onsubmit={(event) => { event.preventDefault(); void act(); }}><h4>{review.action === "approve" ? "Approve reviewed configuration" : "Cancel configuration"}</h4><p>Record revision {review.row.version}. {review.action === "cancel" ? "Cancelling approved duty or routing can leave coverage gaps and affect future paging. Existing attempted delivery evidence remains historical." : "The backend rechecks current membership, independent approval and overlapping effective intervals."}</p><label class="review-check"><input type="checkbox" bind:checked={reviewed} disabled={busy || !!pending} required /> I reviewed this exact configuration and its operational consequences.</label><button class="button primary" disabled={!reviewed || busy || !!pending}>Confirm {review.action === "approve" ? "approval" : "cancellation"}</button></form>{/if}
          <details><summary>Stored configuration and history</summary><pre>{JSON.stringify(selected, null, 2)}</pre></details>
        {/if}
      {:else}<div class="empty"><strong>Select a record</strong><p>Read current configuration or inspect delivery evidence without leaving the queue.</p></div>{/if}
    </section>{/if}</div>
    <nav class="page-controls" aria-label="Coordination record pages"><button class="button" disabled={!history.length || busy || !!pending} onclick={previous}>Previous records</button><button class="button" disabled={!page.next_cursor || busy || !!pending} onclick={next}>Next records</button></nav>
  {/if}
</section>

<style>
  .duty-workspace { display: grid; gap: 18px; min-width: 0; }.workspace-heading, .list-heading { display: flex; gap: 18px; align-items: start; justify-content: space-between; }.workspace-heading h2 { margin: 8px 0; font-size: 24px; }.workspace-heading p, .calendar-panel p, .proposal p, .action-review p { color: var(--muted); font-size: 13px; line-height: 1.65; }.workspace-heading > button { flex-shrink: 0; }h3 { margin: 0 0 12px; }h4 { margin: 0 0 12px; }
  .scope-bar { padding: 16px; display: flex; gap: 12px; align-items: end; flex-wrap: wrap; }label { display: grid; gap: 8px; font-size: 12px; color: var(--muted); min-width: 130px; }.search-label { flex: 1; }input, select, textarea { width: 100%; min-width: 0; border: 1px solid var(--border); background: var(--elevated); color: var(--text); border-radius: 5px; padding: 10px; font: inherit; }button { min-height: 38px; }button:focus-visible, input:focus-visible, select:focus-visible, textarea:focus-visible, summary:focus-visible { outline: 2px solid var(--color-brand-primary); outline-offset: 3px; }
  .calendar-panel { padding: 20px; }.coverage-head { display: grid; grid-template-columns: 1.1fr 1fr; gap: 24px; }.coverage-head h3 { font-size: 24px; }.coverage-head > div:last-child { display: grid; gap: 7px; align-content: start; border-left: 2px solid var(--color-brand-primary); padding-left: 18px; }.coverage-head span { color: var(--muted); font-size: 12px; }.calendar-summary, .legend { display: flex; flex-wrap: wrap; gap: 16px; margin: 18px 0; font-size: 12px; color: var(--muted); }.legend > span { display: flex; align-items: center; gap: 6px; }.legend i { display: inline-block; width: 10px; height: 10px; }.covered { background-color: var(--color-brand-primary); }.coverage_gap { background-color: var(--color-high-fg); }.ambiguous_coverage { background-color: var(--color-medium-fg); }.recipient_unavailable { background-color: var(--color-critical-fg); }
  .calendar-grid { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 10px; }.calendar-day { min-width: 0; border: 1px solid var(--border); border-radius: 5px; padding: 12px; }.calendar-day > strong { font-size: 11px; }.calendar-track { height: 7px; margin: 12px 0; position: relative; background: var(--border); border-radius: 2px; overflow: hidden; }.calendar-track > span { position: absolute; height: 100%; }.calendar-day ul { list-style: none; padding: 0; margin: 0; display: grid; gap: 12px; }.calendar-day li { display: grid; gap: 5px; font-size: 12px; color: var(--muted); overflow-wrap: anywhere; }.calendar-day li .coverage-text { color: var(--text); background: none; font-weight: 600; }.calendar-day li time { font-size: 11px; }
  .duty-split { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; align-items: start; }.duty-split.has-detail { grid-template-columns: minmax(0, 1.4fr) minmax(300px, 1fr); }.table-panel { min-width: 0; }.record-link { border: 0; background: transparent; color: var(--text); padding: 4px 0; text-decoration: underline; text-underline-offset: 4px; text-align: left; overflow-wrap: anywhere; }.chosen { background: var(--elevated); }.table-panel tbody tr { cursor: default; }.record-detail { min-width: 0; }.detail-heading, .record-detail > .empty, .record-detail > p, .record-detail > details { margin: 0; padding: 20px; }.detail-heading h3 { overflow-wrap: anywhere; }.detail-heading p { color: var(--muted); font-size: 12px; }.record-facts { margin: 0; padding: 0 20px; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }dt { color: var(--muted); font-size: 12px; }dd { margin: 6px 0 0; font-size: 13px; overflow-wrap: anywhere; }.action-controls, .page-controls { display: flex; flex-wrap: wrap; gap: 10px; padding: 16px 20px; }.page-controls { padding: 0; }.action-review { padding: 20px; border-top: 1px solid var(--border); }.action-review button { margin-top: 14px; }pre { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 320px; overflow: auto; color: var(--muted); font-size: 12px; }
  .proposal { padding: 20px; }fieldset { border: 0; padding: 0; margin: 0; min-width: 0; }.form-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; }.full-width-field { grid-column: 1 / -1; }.review-check { display: flex; align-items: start; gap: 10px; margin: 18px 0; line-height: 1.65; }.review-check input { width: 18px; flex-shrink: 0; accent-color: var(--color-brand-primary); }summary { cursor: pointer; }.duty-workspace > .notice { flex-wrap: wrap; }
  @media (max-width: 1200px) { .duty-split, .duty-split.has-detail { grid-template-columns: 1fr; }.form-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 900px) { .calendar-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 600px) { .calendar-grid { grid-template-columns: 1fr; }.workspace-heading { flex-direction: column; }.scope-bar > label, .scope-bar > button { width: 100%; }.coverage-head, .form-grid { grid-template-columns: 1fr; }.coverage-head > div:last-child { margin: 8px 0; }.record-facts { grid-template-columns: 1fr; }.calendar-panel, .proposal { padding: 14px; } }
</style>
