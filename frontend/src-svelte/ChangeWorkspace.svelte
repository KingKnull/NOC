<script lang="ts">
  import { onMount, onDestroy, tick, untrack } from "svelte";
  import { APIError, request, label, formatTime, type Entity, type User, type Membership } from "./api";
  import { type DutyPage } from "./duty";
  import { absoluteTime, parseChangePage, parseChangeRecord, parseContext, parsePacket, canWriteChanges, changeActionBlocker, handoverBody, maintenanceBody, maintenancePhase, maintenanceDays, confirmChange, sameCapturedPacket, type ChangeKind, type ChangeAction, type Context } from "./changes";
  import HandoverPacket from "./HandoverPacket.svelte";
  import MaintenanceAssetPicker from "./MaintenanceAssetPicker.svelte";

  interface Props {
    route: ChangeKind;
    user: User;
    membership: Membership;
    workspaceState: string;
    initialSnapshot: unknown;
  }

  let {
    route,
    user,
    membership,
    workspaceState,
    initialSnapshot
  }: Props = $props();
  type ImpactSim = {
    risk_level: string;
    direct_service_count: number;
    adjacent_service_count: number;
    overlapping_windows: unknown[];
    open_alerts_on_target: number;
    risk_factors?: string[];
    impacted_services?: Array<{ service_id: string; service_name: string; relation: string; criticality: string; would_exhaust_budget_if_counted?: boolean }>;
    limitations: string;
  };
  type Submission = { path: string; key: string; expected: string; body?: Record<string, string>; previous?: Entity; site: string };
  let context = $state.raw<Context | null>(null), page = $state.raw<DutyPage | null>(null), selected = $state.raw<Entity | null>(null), asset = $state.raw<Entity | null>(null);
  let simResult = $state.raw<ImpactSim | null>(null), simBusy = $state(false), simError = $state("");
  let review = $state.raw<{ row: Entity; action: ChangeAction } | null>(null), pending = $state.raw<Submission | null>(null);
  let loading = $state(true), contextLoading = $state(true), detailLoading = $state(false), busy = $state(false), alive = false, denied = $state(false), showDraft = $state(false), reviewed = $state(false);
  let listError = $state(""), contextError = $state(""), detailError = $state(""), actionError = $state(""), notice = $state("");
  let cursor = "", history = $state.raw<string[]>([]), search = $state(""), appliedSearch = "";
  let site = $state(untrack(() => membership.sites?.[0] || "")), appliedSite = $state(untrack(() => site));
  let name = $state(""), summary = $state(""), incoming = $state(""), reason = $state(""), starts = $state(""), ends = $state("");
  let calendarDate = $state(new Date().toISOString().slice(0, 10));
  const controllers = new Set<AbortController>();
  let listRead: AbortController | null = null, contextRead: AbortController | null = null, detailRead: AbortController | null = null;
  let base = $derived(`/api/v1/workspaces/${encodeURIComponent(membership.id)}`);
  let canWrite = $derived(canWriteChanges(membership, workspaceState, user.csrf_token) && context?.workspace_state === "active" && !denied);
  let clock = $derived(context?.server_time || "");
  let validCalendarDate = $derived(/^\d{4}-\d\d-\d\d$/.test(calendarDate) && Number.isFinite(Date.parse(`${calendarDate}T00:00:00Z`)));
  let days = $derived(route === "maintenance" && page && validCalendarDate ? maintenanceDays(page.items, calendarDate) : []);
  let selectedPacket = $derived(selected?.snapshot === undefined ? null : parsePacket(selected.snapshot, membership));
  let relatedAlerts = $derived(selected && route === "maintenance" ? (context?.packet.alerts || []).filter(row => row.asset_id === selected?.asset_id) : []);

  onMount(() => { alive = true; void loadList(); void loadContext(true); });
  onDestroy(() => { alive = false; controllers.forEach(controller => controller.abort()); selected = null; context = null; pending = null; });
  function controller() { const value = new AbortController(); controllers.add(value); return value; }
  function message(cause: unknown) { return cause instanceof Error ? cause.message : "The operational read could not be confirmed."; }
  function refused(cause: unknown) { if (cause instanceof APIError && [401, 403].includes(cause.status)) denied = true; }
  function utc(value: unknown) { return absoluteTime(value) ? new Date(value).toISOString() : "Time not recorded or invalid"; }

  async function loadList() {
    listRead?.abort(); const read = controller(); listRead = read;
    loading = true; listError = ""; page = null; selected = null; review = null; reviewed = false;
    detailRead?.abort(); detailLoading = false; detailError = "";
    const params = new URLSearchParams({ limit: "50", sort: "updated", ...(cursor ? { cursor } : {}), ...(appliedSearch ? { q: appliedSearch } : {}), ...(appliedSite ? { site: appliedSite } : {}) });
    try {
      if (new TextEncoder().encode(appliedSearch).length > 256 || new TextEncoder().encode(appliedSite).length > 256) throw new Error("Search and site must be at most 256 UTF-8 bytes.");
      const raw = await request<unknown>(`${base}/${route}?${params}`, { signal: read.signal, cache: "no-store" });
      if (!alive || read.signal.aborted) return;
      const parsed = parseChangePage(raw, membership, route);
      if (appliedSite && parsed.items.some(row => row.site !== appliedSite)) throw new Error("The records do not match the selected site.");
      page = parsed;
    } catch (cause) { if (alive && !read.signal.aborted) { refused(cause); listError = message(cause); } }
    finally { controllers.delete(read); if (alive && !read.signal.aborted) loading = false; }
  }

  async function loadContext(initial = false) {
    contextRead?.abort(); const read = controller(); contextRead = read;
    contextLoading = true; context = null; contextError = "";
    try {
      const raw = initial ? initialSnapshot : await request<unknown>(`${base}/snapshot`, { signal: read.signal, cache: "no-store" });
      if (!alive || read.signal.aborted) return;
      context = parseContext(raw, membership);
      if (initial) calendarDate = new Date(context.server_time).toISOString().slice(0, 10);
    } catch (cause) { if (alive && !read.signal.aborted) { refused(cause); contextError = message(cause); } }
    finally { controllers.delete(read); if (alive && !read.signal.aborted) contextLoading = false; }
  }

  function refresh() { if (busy || pending) return; cursor = ""; history = []; void loadList(); void loadContext(); }
  function applyScope() {
    if (busy || pending) return;
    appliedSite = site; appliedSearch = search.trim(); cursor = ""; history = [];
    showDraft = false; asset = null; name = ""; summary = ""; reason = ""; incoming = ""; starts = ""; ends = "";
    void loadList();
  }
  function next() { if (!page?.next_cursor) return; history = [...history, cursor]; cursor = page.next_cursor; void loadList(); }
  function previous() { if (!history.length) return; cursor = history[history.length - 1]; history = history.slice(0, -1); void loadList(); }

  async function inspect(row: Entity) {
    if (busy || pending) return;
    detailRead?.abort(); const read = controller(); detailRead = read;
    selected = null; review = null; reviewed = false; detailError = ""; actionError = ""; detailLoading = true;
    try {
      const raw = await request<unknown>(`${base}/${route}/${encodeURIComponent(row.id)}`, { signal: read.signal, cache: "no-store" });
      if (!alive || read.signal.aborted) return;
      const detail = parseChangeRecord(raw, membership, route);
      if (detail.id !== row.id || (appliedSite && detail.site !== appliedSite)) throw new Error("The current detail does not match the selected record and site.");
      selected = detail;
      await tick(); document.getElementById("change-record-title")?.focus();
    } catch (cause) { if (alive && !read.signal.aborted) { refused(cause); detailError = message(cause); } }
    finally { controllers.delete(read); if (alive && !read.signal.aborted) detailLoading = false; }
  }

  function blocker(row: Entity, action: ChangeAction) {
    if (action === "approve" && absoluteTime(row.ends_at) && absoluteTime(clock) && Date.parse(row.ends_at) <= Date.parse(clock)) return "Expired windows cannot be approved here.";
    return changeActionBlocker(route, row, action, user.id, membership);
  }
  function begin(row: Entity, action: ChangeAction) {
    if (!canWrite || busy || pending || blocker(row, action)) return;
    review = { row, action }; reviewed = false; showDraft = false; actionError = "";
  }
  function openDraft() { if (!canWrite || busy || pending) return; showDraft = !showDraft; review = null; reviewed = false; asset = null; simResult = null; simError = ""; }

  async function runSimulation() {
    if (!canWrite || simBusy || !asset || !starts || !ends) return;
    simBusy = true; simError = ""; simResult = null;
    try {
      simResult = await request<ImpactSim>(`${base}/maintenance/simulate-impact`, {
        method: "POST",
        csrf: user.csrf_token,
        body: { asset_id: asset.id, starts_at: `${starts}:00Z`, ends_at: `${ends}:00Z` },
      });
    } catch (cause) { simError = message(cause); }
    finally { simBusy = false; }
  }

  async function create() {
    if (!canWrite || busy || pending || !reviewed) return;
    actionError = ""; notice = "";
    try {
      const body = route === "handovers" ? handoverBody({ name, summary, incoming, site: appliedSite }, membership) : maintenanceBody({ name, reason, from: `${starts}:00Z`, to: `${ends}:00Z` }, asset, membership);
      pending = { path: `${base}/${route}`, key: crypto.randomUUID(), body, expected: route === "handovers" ? "awaiting_acceptance" : "requested", site: route === "handovers" ? appliedSite : String(asset?.site || "") };
      await submit();
    } catch (cause) { actionError = message(cause); }
  }
  async function act() {
    if (!canWrite || !review || !reviewed || busy || pending || blocker(review.row, review.action)) return;
    pending = { path: `${base}/${route}/${encodeURIComponent(review.row.id)}/${review.action}`, key: crypto.randomUUID(), previous: review.row, expected: review.action === "accept" ? "accepted" : review.action === "approve" ? "approved" : "cancelled", site: String(review.row.site || "") };
    await submit();
  }
  async function submit() {
    if (!canWrite || !pending || busy) return;
    const operation = pending, write = controller(); busy = true; actionError = ""; notice = "";
    try {
      const raw = await request<unknown>(operation.path, { method: "POST", body: operation.body || {}, csrf: user.csrf_token, ...(operation.previous ? { version: operation.previous.version } : {}), idempotencyKey: operation.key, signal: write.signal });
      if (!alive || write.signal.aborted) return;
      const acknowledged = confirmChange(raw, membership, route, operation.expected, operation.previous, operation.body);
      if (acknowledged.site !== operation.site) throw new Error("The acknowledged target moved to another site. Inspect stored state before retrying.");
      pending = null; showDraft = false; review = null; reviewed = false; selected = null;
      const stored = await request<unknown>(`${base}/${route}/${encodeURIComponent(acknowledged.id)}`, { signal: write.signal, cache: "no-store" });
      if (!alive || write.signal.aborted) return;
      const current = confirmChange(stored, membership, route, operation.expected, operation.previous, operation.body);
      if (current.id !== acknowledged.id || current.version !== acknowledged.version || current.site !== operation.site) throw new Error("The change was acknowledged, but its latest stored revision could not be confirmed. Inspect current state.");
      if (route === "handovers" && !sameCapturedPacket(current, acknowledged)) throw new Error("The stored handover packet differs from the acknowledged capture. Inspect current evidence.");
      notice = `Confirmed ${operation.expected.replaceAll("_", " ")} state for ${String(current.name || current.id)} at revision ${current.version}.`;
      cursor = ""; history = []; asset = null; name = ""; summary = ""; reason = "";
      await Promise.allSettled([loadList(), loadContext()]);
    } catch (cause) {
      if (!alive || write.signal.aborted) return;
      refused(cause);
      if (cause instanceof APIError && cause.status >= 400 && cause.status < 500) { pending = null; review = null; selected = null; reviewed = false; }
      actionError = `${message(cause)} No automatic retry was sent. ${pending ? "The exact submission identity is retained for an explicit retry; its outcome is unconfirmed." : "Refresh and inspect current state before making another change."}`;
    } finally { controllers.delete(write); if (alive && !write.signal.aborted) busy = false; }
  }
  function setAside() { if (busy) return; pending = null; review = null; showDraft = false; notice = "Unconfirmed submission set aside; no reversal was sent. Inspect stored state before another proposal."; refresh(); }
</script>

<section class="change-workspace" aria-label="Shift and maintenance workspace">
  <header class="workspace-heading"><div><p class="eyebrow">{route === "handovers" ? "SHIFT CONTINUITY" : "BOUNDED CHANGE CONTROL"}</p><h2>{route === "handovers" ? "Carry the operational picture into the next shift" : "Maintenance scope, expiry and routing"}</h2><p>{route === "handovers" ? "Prepare a packet from recorded context, preserve analyst notes and record incoming acceptance." : "Exact assets, independent approval and absolute end times. Fault evidence remains recorded."}</p></div><button class="button" disabled={busy || !!pending || loading} onclick={refresh}>Refresh workspace</button></header>
  <form class="panel scope-bar" onsubmit={(event) => { event.preventDefault(); void applyScope(); }}><label>Site{#if membership.sites?.length}<select aria-label="Site" bind:value={site} disabled={busy || !!pending}>{#each membership.sites as permitted}<option value={permitted}>{permitted}</option>{/each}</select>{:else}<input bind:value={site} maxlength="256" placeholder="Whole workspace" disabled={busy || !!pending} />{/if}</label><label class="search">Search history<input bind:value={search} maxlength="256" disabled={busy || !!pending} placeholder="Name, owner or state" /></label><button class="button" disabled={busy || !!pending}>Apply scope</button></form>
  {#if actionError}<p class="notice error" role="alert">{actionError}</p>{/if}{#if notice}<p class="notice" role="status">{notice}</p>{/if}
  {#if denied}<p class="notice error" role="alert">Current permission was refused. Refresh the session before making more changes.</p>{/if}
  {#if pending && !busy}<div class="notice" role="status"><span>Unconfirmed submission. Its target and payload remain fixed.</span><button class="button" disabled={!canWrite} onclick={submit}>Retry exact submission</button><button class="button" onclick={setAside}>Inspect without resubmitting</button></div>{/if}

  <section class="panel context-panel" aria-label="Current operational context">
    <div class="panel-head"><div><p class="eyebrow">CURRENT AUTHORIZED READ</p><h3>{route === "handovers" ? "Prepare with current context" : "Routing evidence clock"}</h3></div><button class="button" disabled={contextLoading || busy || !!pending} onclick={() => loadContext()}>Refresh context</button></div>
    {#if contextLoading}<p role="status">Reading current context…</p>{:else if contextError}<div class="notice error" role="alert"><strong>Context unavailable</strong><span>{contextError}</span></div>
    {:else if context}<div class="context-summary"><div><span>Context read</span><strong>{formatTime(context.server_time)}</strong></div><div><span>Collection gaps</span><strong>{context.counts.stale_collectors ?? "Unknown"}</strong></div><div><span>Workspace state</span><strong>{context.workspace_state}</strong></div></div><p class="context-note">This context spans your current permitted membership; list site/search filters do not narrow it. Separate reads are not an atomic live snapshot.</p>{#if route === "handovers"}<details><summary>Review current alerts, incidents, maintenance and problems</summary><HandoverPacket packet={context.packet} totals={context.counts} capturedAt={context.server_time} frozen={false} /></details>{/if}{/if}
  </section>

  <div class="section-heading"><h3>{route === "handovers" ? "Handover history" : "Maintenance windows"}</h3>{#if canWrite}<button class="button primary" disabled={busy || !!pending} onclick={openDraft}>{showDraft ? "Close preparation" : route === "handovers" ? "Prepare handover" : "Propose maintenance"}</button>{/if}</div>
  {#if showDraft && canWrite}<form class="panel preparation" aria-label={route === "handovers" ? "Prepare handover" : "Maintenance proposal"} onsubmit={(event) => { event.preventDefault(); void create(); }}><h3>{route === "handovers" ? "Prepare a frozen handover packet" : "Propose an exact maintenance window"}</h3>
    <fieldset disabled={busy || !!pending}><div class="form-grid" oninput={() => reviewed = false}><label>Name<input bind:value={name} maxlength="256" required /></label>
      {#if route === "handovers"}<label>Incoming shift label<input bind:value={incoming} maxlength="256" placeholder="Descriptive label; not an identity assignment" /></label><label class="full-width-field">Analyst summary and outstanding actions<textarea bind:value={summary} maxlength="16000" rows="5" required></textarea></label>
      {:else}<label>Starts (UTC)<input type="datetime-local" bind:value={starts} required /></label><label>Ends (UTC)<input type="datetime-local" bind:value={ends} required /></label><label class="full-width-field">Change reason<textarea bind:value={reason} maxlength="16000" rows="3" required></textarea></label>{/if}
    </div>{#if route === "maintenance"}<MaintenanceAssetPicker {base} {membership} site={appliedSite} {busy} onSelect={(next) => { asset = next; reviewed = false; simResult = null; simError = ""; }} />{#if asset}<p class="selected-target">Selected: {label(asset.name)} · {label(asset.site)} · {asset.id}</p><div class="sim-controls"><button class="button" type="button" disabled={simBusy || !starts || !ends} onclick={runSimulation}>{simBusy ? "Simulating…" : "Simulate impact"}</button></div>{/if}{#if simError}<p class="notice error" role="alert">{simError}</p>{/if}{#if simResult}<section class="panel sim-panel" aria-label="Maintenance impact simulation"><div class="sim-head"><strong>Predicted blast radius</strong><span class="state">{simResult.risk_level} risk</span></div><p class="muted">{simResult.direct_service_count} direct services · {simResult.adjacent_service_count} adjacent services · {simResult.overlapping_windows.length} overlapping windows · {simResult.open_alerts_on_target} active target alerts</p>{#if simResult.risk_factors?.length}<div class="sim-factors">{#each simResult.risk_factors as factor}<span class="state">{factor.replaceAll("_", " ")}</span>{/each}</div>{/if}{#if simResult.impacted_services?.length}<ul class="sim-list">{#each simResult.impacted_services as svc (svc.service_id)}<li><strong>{svc.service_name}</strong> ({svc.relation.replaceAll("_", " ")}, {svc.criticality}){#if svc.would_exhaust_budget_if_counted} · <span class="warn-text">Would exhaust SLO budget</span>{/if}</li>{/each}</ul>{/if}<p class="muted">{simResult.limitations}</p></section>{/if}{/if}
    <p>{route === "handovers" ? "At creation, Atlas captures permitted incidents, alerts, maintenance, problems and commitments. The selected site is a label; it does not narrow that membership-scoped packet. Acceptance records the signed-in incoming analyst, independently of the descriptive shift label." : "The asset determines the site. The interval must end in the future and span at most seven days. A different current lead or administrator must approve the proposal; creating it does not suppress routing."}</p>
    <label class="review-check"><input type="checkbox" bind:checked={reviewed} required /> {route === "handovers" ? "I reviewed the summary and membership-scoped capture boundary." : "I reviewed the exact target, site, UTC bounds and change reason."}</label><button class="button primary" disabled={!reviewed || (route === "maintenance" && !asset)}>{busy ? "Recording…" : route === "handovers" ? "Capture handover" : "Submit maintenance proposal"}</button></fieldset>
  </form>{/if}

  {#if loading}<div class="loading-panel" role="status" aria-busy="true"><strong>Reading authorized {route === "handovers" ? "handover history" : "maintenance windows"}…</strong></div>
  {:else if listError}<div class="notice error" role="alert"><strong>History unavailable</strong><span>{listError}</span><button class="button" disabled={busy || !!pending} onclick={loadList}>Retry history read</button></div>
  {:else if page}
    <p class="muted">Page {history.length + 1} · {page.items.length} returned records · {page.next_cursor ? "more records available" : "end of scoped page sequence"}. Not a full inventory or an immutable query snapshot.</p>
    {#if route === "maintenance"}<section class="panel calendar-panel" aria-label="Returned maintenance calendar"><div class="section-heading"><h3>Seven-day window calendar</h3><label>First UTC date<input type="date" bind:value={calendarDate} required /></label></div><p>Only windows on the current results page are shown. Empty cells do not establish the absence of other maintenance.</p>{#if !validCalendarDate}<p role="status">Choose a valid first UTC date to display loaded windows.</p>{/if}<div class="window-days">{#each days as day}<div class="window-day"><strong>{day.date}</strong>{#each day.items as row (row.id)}<button class="calendar-record" disabled={busy || !!pending} onclick={() => inspect(row)}><strong>{label(row.name || row.id)}</strong><span>{label(row.asset_name)}</span><small>{maintenancePhase(row, clock)}</small></button>{/each}{#if !day.items.length}<span class="muted">No loaded window</span>{/if}</div>{/each}</div></section>{/if}
    <section class="panel table-panel"><div class="table-scroll"><table><thead><tr><th>{route === "handovers" ? "Handover" : "Window / asset"}</th><th>State</th><th>{route === "handovers" ? "Outgoing / incoming" : "Requester / approver"}</th><th>{route === "handovers" ? "Captured / accepted" : "Absolute UTC bounds"}</th></tr></thead><tbody>{#each page.items as row (row.id)}<tr class:chosen={selected?.id === row.id}><td><button class="record-link" disabled={busy || !!pending} onclick={() => inspect(row)}>{label(row.name || row.id)}</button><small>{route === "handovers" ? label(row.site || "Whole workspace") : label(row.asset_name || row.asset_id)}</small></td><td>{label(row.state)}{#if route === "maintenance"}<small>{maintenancePhase(row, clock)}</small>{/if}</td><td>{route === "handovers" ? label(row.outgoing) : label(row.requester)}<small>{route === "handovers" ? label(row.incoming) : label(row.approver)}</small></td><td>{route === "handovers" ? formatTime(String(row.created_at || "")) : utc(row.starts_at)}<small>{route === "handovers" ? formatTime(String(row.accepted_at || "")) : utc(row.ends_at)}</small></td></tr>{/each}</tbody></table></div>{#if !page.items.length}<div class="empty"><strong>No {route === "handovers" ? "handovers" : "maintenance windows"} returned</strong><p>A completed empty read does not establish operational health or suppression coverage.</p></div>{/if}</section>
    <nav class="page-controls" aria-label="History pages"><button class="button" disabled={!history.length || busy || !!pending} onclick={previous}>Previous history page</button><button class="button" disabled={!page.next_cursor || busy || !!pending} onclick={next}>Next history page</button></nav>
  {/if}

  {#if detailLoading}<p role="status">Reading current record and permitted evidence…</p>{:else if detailError}<p class="notice error" role="alert">{detailError}</p>
  {:else if selected}<section class="panel selected-record" aria-label="Selected change record"><header><p class="eyebrow">CURRENT RECORD · REVISION {selected.version}</p><h3 id="change-record-title" tabindex="-1">{label(selected.name || selected.id)}</h3><p>{label(selected.state)} · {label(selected.site || "Whole workspace")}</p></header>
    {#if route === "handovers"}<p class="analyst-summary">{label(selected.summary)}</p><dl class="record-facts"><div><dt>Outgoing analyst</dt><dd>{label(selected.outgoing || selected.outgoing_id)}</dd></div><div><dt>{selected.state === "accepted" ? "Accepted by" : "Incoming shift label"}</dt><dd>{label(selected.incoming)}</dd></div><div><dt>Captured at</dt><dd>{formatTime(String(selected.created_at || ""))}</dd></div><div><dt>Acceptance recorded</dt><dd>{formatTime(String(selected.accepted_at || ""))}</dd></div></dl>{#if selectedPacket}{#key selected.id}<HandoverPacket packet={selectedPacket} capturedAt={String(selected.created_at || "")} />{/key}{:else}<p class="notice">Frozen packet unavailable. Acceptance is disabled until the captured evidence can be reviewed.</p>{/if}
    {:else}<div class="expiry-rail"><div><span>Window eligibility at context read</span><strong>{maintenancePhase(selected, clock)}</strong></div><div><span>Expires (UTC)</span><strong>{utc(selected.ends_at)}</strong></div></div><dl class="record-facts"><div><dt>Target asset</dt><dd>{label(selected.asset_name)} · {label(selected.asset_id)}</dd></div><div><dt>Site</dt><dd>{label(selected.site)}</dd></div><div><dt>Requested by</dt><dd>{label(selected.requester || selected.requester_id)}</dd></div><div><dt>Approved by</dt><dd>{label(selected.approver)}</dd></div><div><dt>Starts (UTC)</dt><dd>{utc(selected.starts_at)}</dd></div><div><dt>Change reason</dt><dd>{label(selected.reason)}</dd></div></dl><p class="context-note">Window eligibility is evaluated at {formatTime(clock)}. Refresh context to reevaluate. Security signals remain pageable. Window eligibility is not proof of suppressed delivery, restored service or device health.</p><section class="routing-evidence"><h4>Current asset alert routing</h4>{#if context}<p>{relatedAlerts.length} asset alerts matched within {context.packet.alerts?.length ?? "unknown"} returned / {context.counts.alerts ?? "unknown"} scoped alerts. This bounded context is separate from the window read.</p>{#each relatedAlerts as alert (alert.id)}<div><strong>{label(alert.name || alert.summary || alert.id)}</strong><span>{label(alert.state)} · {alert.routing === "maintenance_suppressed" && alert.maintenance_id === selected.id ? "Suppression attributed to this window at context read" : label(alert.routing)}</span></div>{/each}{:else}<p>Current alert-routing evidence is unavailable.</p>{/if}</section>{/if}
    {#if canWrite}<div class="action-controls">{#if route === "handovers"}<button class="button" disabled={busy || !!pending || !!blocker(selected, "accept")} onclick={() => begin(selected as Entity, "accept")}>Review acceptance</button><p>{blocker(selected, "accept") || "Acceptance records the incoming signed-in analyst without rewriting the packet."}</p>{:else}<button class="button" disabled={busy || !!pending || !!blocker(selected, "approve")} onclick={() => begin(selected as Entity, "approve")}>Review approval</button><button class="button" disabled={busy || !!pending || !!blocker(selected, "cancel")} onclick={() => begin(selected as Entity, "cancel")}>Review cancellation</button><p>{blocker(selected, "approve") || "Independent approval is available for this reviewed revision."}</p>{/if}</div>{/if}
    {#if review}<form class="action-review" aria-label="Change action review" onsubmit={(event) => { event.preventDefault(); void act(); }}><h4>{review.action === "accept" ? "Accept the captured shift packet" : review.action === "approve" ? "Approve the exact maintenance window" : "Cancel the exact maintenance window"}</h4><p>Record {review.row.id} · revision {review.row.version}. {review.action === "accept" ? `Incoming analyst: ${user.name || user.username}. The captured packet stays immutable.` : review.action === "approve" ? "Approval rechecks requester separation, current version and site authority." : "Cancellation stops this window from suppressing future asset alert routing. It does not undo earlier routing or guarantee a notification."}</p><label class="review-check"><input type="checkbox" bind:checked={reviewed} disabled={busy || !!pending} required /> I reviewed this exact record, evidence and operational consequences.</label><button class="button primary" disabled={!reviewed || busy || !!pending}>Confirm {review.action === "accept" ? "acceptance" : review.action === "approve" ? "approval" : "cancellation"}</button></form>{/if}
  </section>{/if}
</section>

<style>
  .change-workspace { display: grid; gap: 18px; min-width: 0; }.workspace-heading, .section-heading { display: flex; align-items: start; justify-content: space-between; gap: 18px; }.workspace-heading h2 { font-size: 24px; margin: 8px 0; }.workspace-heading p, .preparation p, .calendar-panel p { color: var(--muted); font-size: 13px; line-height: 1.65; }.workspace-heading > button { flex-shrink: 0; }h3, h4 { margin: 0 0 12px; }
  label { display: grid; gap: 8px; color: var(--muted); font-size: 12px; min-width: 0; }input, select, textarea { min-width: 0; width: 100%; padding: 10px; border: 1px solid var(--border); color: var(--text); background: var(--elevated); border-radius: 5px; font: inherit; }button { min-height: 38px; }button:focus-visible, input:focus-visible, select:focus-visible, textarea:focus-visible, summary:focus-visible { outline: 2px solid var(--color-brand-primary); outline-offset: 3px; }.scope-bar { display: flex; align-items: end; gap: 12px; padding: 16px; }.scope-bar .search { flex: 1; }.scope-bar label { min-width: 150px; }.change-workspace > .notice { flex-wrap: wrap; }
  .context-summary, .record-facts { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 18px; padding: 20px; }.context-summary span, dt, .expiry-rail span { display: block; color: var(--muted); font-size: 12px; }.context-summary strong { display: block; margin-top: 8px; font-size: 16px; }.context-note { color: var(--muted); font-size: 12px; line-height: 1.65; padding: 0 20px 18px; margin: 0; }.context-panel > p { padding: 20px; }.context-panel > details > summary { margin: 0 20px 20px; font-size: 13px; cursor: pointer; }
  .preparation, .calendar-panel { padding: 20px; }.preparation fieldset { padding: 0; border: 0; min-width: 0; }.form-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; }.full-width-field { grid-column: 1 / -1; }.review-check { display: flex; align-items: start; gap: 10px; line-height: 1.65; margin: 18px 0; }.review-check input { width: 18px; flex-shrink: 0; accent-color: var(--color-brand-primary); }.selected-target { overflow-wrap: anywhere; }
  .window-days { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 8px; }.window-day { padding: 12px; min-width: 0; border: 1px solid var(--border); border-radius: 5px; display: grid; align-content: start; gap: 12px; }.window-day > strong { font-size: 11px; }.calendar-record { border: 1px solid var(--border); border-left: 2px solid var(--color-severity-medium); color: var(--text); background: var(--elevated); border-radius: 4px; padding: 8px; display: grid; gap: 6px; font-size: 11px; text-align: left; overflow-wrap: anywhere; }.calendar-record span, .calendar-record small { color: var(--muted); }.table-panel tbody tr { cursor: default; }.record-link { border: 0; background: transparent; color: var(--text); text-align: left; padding: 4px 0; text-decoration: underline; text-underline-offset: 4px; }.chosen { background: var(--elevated); }.page-controls, .action-controls { display: flex; flex-wrap: wrap; gap: 12px; }.selected-record > header { padding: 20px; border-bottom: 1px solid var(--border); }.selected-record > header h3 { margin: 8px 0; overflow-wrap: anywhere; }.selected-record > header p:last-child { color: var(--muted); font-size: 12px; }.analyst-summary { padding: 0 20px; white-space: pre-wrap; overflow-wrap: anywhere; line-height: 1.65; }.record-facts { margin: 0; grid-template-columns: repeat(2, minmax(0, 1fr)); }dd { margin: 6px 0 0; font-size: 13px; overflow-wrap: anywhere; }.expiry-rail { padding: 20px; border-left: 3px solid var(--color-severity-medium); background: var(--elevated); display: grid; grid-template-columns: 1fr 1fr; gap: 18px; }.expiry-rail strong { display: block; font-size: 18px; margin-top: 8px; overflow-wrap: anywhere; }.routing-evidence, .action-controls, .action-review { padding: 20px; border-top: 1px solid var(--border); }.routing-evidence p, .action-controls p, .action-review p { color: var(--muted); font-size: 12px; line-height: 1.65; }.routing-evidence > div { padding: 12px 0; border-top: 1px solid var(--border); display: grid; gap: 6px; font-size: 13px; }.routing-evidence span { color: var(--muted); }  .selected-record > .notice { margin: 20px; }
  .sim-controls { margin-top: 10px; display: flex; gap: 10px; }
  .sim-panel { margin: 14px 0; padding: 16px; display: grid; gap: 10px; background: var(--elevated); }
  .sim-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
  .sim-factors { display: flex; flex-wrap: wrap; gap: 8px; }
  .sim-list { margin: 0; padding-left: 18px; display: grid; gap: 6px; font-size: 13px; }
  .warn-text { color: var(--color-severity-critical, #d9534f); font-weight: 600; }
  @media (max-width: 1000px) { .window-days { grid-template-columns: repeat(2, minmax(0, 1fr)); }.form-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 600px) { .workspace-heading, .scope-bar, .section-heading { flex-direction: column; align-items: stretch; }.context-summary, .record-facts, .expiry-rail, .window-days, .form-grid { grid-template-columns: 1fr; }.preparation, .calendar-panel { padding: 14px; } }
</style>
