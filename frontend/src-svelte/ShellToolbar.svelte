<script lang="ts">
  import { onMount, tick } from "svelte";
  import type { AuthConfig, Membership, Snapshot, User } from "./api";
  import type { Route } from "./routes";
  import { environmentState, findPages, shellSnapshotState, snapshotCount } from "./shell";
  import NativeIcon from "./NativeIcon.svelte";

  type Props = { config: AuthConfig; user: User; membership: Membership | null; active: Route;
    snapshot: Snapshot | null; loading: boolean; error: string; navOpen: boolean;
    theme: "dark" | "light"; onToggleNavigation: () => void; onToggleTheme: () => void;
    onNavigate: (id: string) => void; onLogout: () => void; };
  let { config, user, membership, active, snapshot, loading, error, navOpen, theme,
    onToggleNavigation, onToggleTheme, onNavigate, onLogout }: Props = $props();
  let online = $state(true);
  let now = $state(new Date());
  let finder = $state<HTMLDialogElement | null>(null);
  let searchInput = $state<HTMLInputElement | null>(null);
  let sessionOpen = $state(false);
  let sessionDetails = $state<HTMLDetailsElement | null>(null);
  let query = $state("");
  let focusedIndex = $state(0);
  let finderOpen = $state(false);
  let restoreFocus: HTMLElement | null = null;
  let environment = $derived(environmentState(config));
  let connection = $derived(shellSnapshotState(loading, error, snapshot, online));
  let notifications = $derived(snapshotCount(snapshot, "notifications"));
  let matches = $derived(findPages(query));
  let clock = $derived(now.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }));

  onMount(() => {
    const connectivity = () => online = navigator.onLine;
    connectivity();
    window.addEventListener("online", connectivity); window.addEventListener("offline", connectivity);
    const interval = window.setInterval(() => now = new Date(), 1000);
    const shortcut = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !document.querySelector("dialog[open]")) dismissSession(event);
      if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === "k" && !event.isComposing) {
        if (document.querySelector("dialog[open]")) return;
        event.preventDefault(); void openFinder();
      }
    };
    window.addEventListener("keydown", shortcut);
    return () => { clearInterval(interval); window.removeEventListener("online", connectivity); window.removeEventListener("offline", connectivity); window.removeEventListener("keydown", shortcut); if (finder?.open) finder.close(); };
  });

  async function openFinder() {
    if (!finder) return;
    restoreFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    query = ""; focusedIndex = 0; finderOpen = true;
    finder.showModal(); await tick(); searchInput?.focus();
  }
  function closeFinder() { finderOpen = false; if (finder?.open) finder.close(); restoreFocus?.focus(); }
  function choose(id: string) { closeFinder(); onNavigate(id); }
  async function searchKey(event: KeyboardEvent) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      focusedIndex = matches.length ? (focusedIndex + (event.key === "ArrowDown" ? 1 : -1) + matches.length) % matches.length : 0;
      await tick(); document.getElementById(`page-result-${focusedIndex}`)?.scrollIntoView({ block: "nearest" });
    } else if (event.key === "Enter") { event.preventDefault(); const match = matches[focusedIndex]; if (match) choose(match.id); }
  }
  function dismissSession(event: KeyboardEvent) { if (event.key === "Escape" && sessionDetails?.open) { sessionDetails.open = false; sessionDetails.querySelector("summary")?.focus(); } }
</script>

<header class="topbar">
  <div class="shell-brand brand">
    <button id="navigation-toggle" class="mobile-menu icon-button" aria-controls="workspace-navigation" aria-expanded={navOpen} aria-label={navOpen ? "Close navigation" : "Open navigation"} onclick={onToggleNavigation}><NativeIcon name="menu" /></button>
    <span class="brand-mark" aria-hidden="true">⌁</span><span class="brand-name"><strong>AETHER <em>ATLAS</em></strong><small>Infrastructure operations</small></span>
  </div>
  <div class="toolbar">
    <div class="workspace-context" title={`${membership?.name || "No workspace"} · ${active.group} / ${active.label}`}>
      <strong>{membership?.name || "No workspace"}<span class="context-route"> / {active.label}</span></strong>
      <span class="environment" data-environment={environment.state} title={environment.detail}>{environment.label}</span>
    </div>
    <button class="page-search" aria-label="Search pages ⌘ / Ctrl K" aria-keyshortcuts="Control+k Meta+k" aria-haspopup="dialog" onclick={openFinder}><NativeIcon name="search" size={16} /><span>Search pages</span><kbd>⌘ / Ctrl K</kbd></button>
    <span class="snapshot-indicator" data-state={connection.state} title={connection.detail}><span class="snapshot-dot" aria-hidden="true"></span>{connection.label}</span>
    <time class="browser-clock technical" datetime={now.toISOString()} title="Browser local time. This is not a telemetry freshness measurement."><span>Local time</span>{clock}</time>
    <div class="top-actions">
      <button class="outbox-button icon-button" aria-label={notifications === null ? "Open paging outbox" : `Open paging outbox, ${notifications > 999 ? "999+" : notifications} snapshot records (not unread)`} title={notifications === null ? "Paging outbox · snapshot count unavailable" : `Paging outbox · ${notifications} snapshot records (not unread)`} onclick={() => onNavigate("notifications")}><NativeIcon name="inbox" />{#if notifications !== null}<span class="outbox-count">{notifications > 999 ? "999+" : notifications}</span>{/if}</button>
      <button class="icon-button desktop-action" aria-label="Toggle theme" title={`Switch to ${theme === "dark" ? "light" : "dark"} theme`} onclick={onToggleTheme}><NativeIcon name={theme === "dark" ? "sun" : "moon"} /></button>
      <details class="session-menu" bind:this={sessionDetails} bind:open={sessionOpen}>
        <summary class="avatar" aria-label="Session details" title={user.name || user.username}>{(user.name || user.username).slice(0, 1).toUpperCase()}</summary>
        {#if sessionOpen}<div class="session-panel">
          <strong>{user.name || user.username}</strong><span>{user.username}</span>
          <dl><div><dt>Workspace</dt><dd>{membership?.name || "None selected"}</dd></div><div><dt>Role</dt><dd>{membership?.role || "No role"}</dd></div><div><dt>Workspace state</dt><dd>{membership?.state || "unknown"}</dd></div><div><dt>API version</dt><dd>{config.version || "Not reported"}</dd></div><div><dt>Shell updates</dt><dd title={connection.detail}>{connection.label}</dd></div><div><dt>Browser local time</dt><dd class="technical">{clock}</dd></div></dl>
          <div class="mobile-session-actions"><button class="button" aria-label="Toggle theme" title={`Switch to ${theme === "dark" ? "light" : "dark"} theme`} onclick={onToggleTheme}>Toggle theme</button><button class="button" onclick={onLogout}>Sign out</button></div>
        </div>{/if}
      </details>
      <button class="text-button desktop-action" onclick={onLogout}>Sign out</button>
    </div>
  </div>
</header>
<dialog class="page-finder" aria-labelledby="page-finder-title" bind:this={finder} oncancel={(event) => { event.preventDefault(); closeFinder(); }} onclose={() => finderOpen = false}>
  <div class="finder-head"><h2 id="page-finder-title">Find a page</h2><button class="icon-button" aria-label="Close page finder" onclick={closeFinder}><NativeIcon name="close" /></button></div>
  <p id="page-finder-help">Search the 43 console pages by name or purpose. Record search is available within individual pages.</p>
  <input bind:this={searchInput} bind:value={query} oninput={() => focusedIndex = 0} onkeydown={searchKey} maxlength={128} type="search" role="combobox" aria-label="Find a page" aria-autocomplete="list" aria-expanded={finderOpen} aria-controls="page-results" aria-describedby="page-finder-help" aria-activedescendant={matches.length ? `page-result-${focusedIndex}` : undefined} autocomplete="off" placeholder="Try alerts, collection or topology" />
  <div id="page-results" class="page-results" role="listbox" aria-label="Console pages">
    {#each matches as item, index (item.id)}<button id={`page-result-${index}`} type="button" role="option" tabindex="-1" aria-selected={index === focusedIndex} class:chosen={index === focusedIndex} onclick={() => choose(item.id)}><NativeIcon name="chevron" size={14} /><span><strong>{item.label}</strong><small>{item.group} · {item.description}</small></span></button>{/each}
  </div>
  {#if !matches.length}<p class="finder-empty">No matching pages. Try another name or purpose.</p>{/if}
  <footer><span>{matches.length} {matches.length === 1 ? "page" : "pages"}</span><span>↑ ↓ to move · Enter to open · Esc to close</span></footer>
</dialog>

<style>
  .toolbar { display: flex; align-items: center; min-width: 0; height: 100%; gap: var(--space-4); padding-inline: var(--space-4); }
  .workspace-context { min-width: 60px; flex: 1; display: grid; gap: 2px; }
  .workspace-context strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--font-size-xs); font-weight: var(--font-weight-medium); }
  .context-route { color: var(--muted); font-weight: normal; }
  .environment { font-size: var(--font-size-metadata); color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .environment[data-environment="training"], .environment[data-environment="development"] { color: var(--color-medium-fg); }
  .page-search { display: flex; align-items: center; gap: var(--space-2); width: clamp(136px, 16vw, 220px); min-width: 0; padding: var(--space-1) var(--space-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--color-surface-primary); color: var(--muted); font-size: var(--font-size-xs); }
  .page-search kbd { margin-left: auto; font-family: var(--font-sans); font-size: 10px; white-space: nowrap; }
  .snapshot-indicator { display: flex; align-items: center; gap: var(--space-2); white-space: nowrap; color: var(--muted); font-size: var(--font-size-metadata); }
  .snapshot-dot { width: 6px; height: 6px; border-radius: 50%; background: var(--color-status-unknown); }
  [data-state="unavailable"] .snapshot-dot, [data-state="offline"] .snapshot-dot { background: var(--color-severity-medium); }
  .browser-clock { display: grid; gap: 2px; font-size: var(--font-size-metadata); min-width: 68px; }
  .browser-clock span { font-family: var(--font-sans); color: var(--muted); font-size: 10px; }
  .outbox-button { position: relative; }
  .outbox-count { position: absolute; top: -2px; right: -5px; min-width: 14px; height: 16px; padding-inline: 3px; border-radius: var(--radius-full); font-size: 9px; line-height: 16px; background: var(--elevated); border: 1px solid var(--border); color: var(--muted); }
  .session-menu { position: relative; }
  .session-menu summary { cursor: pointer; display: grid; place-items: center; list-style: none; border: 1px solid var(--border); font-size: var(--font-size-xs); }
  .session-menu summary::-webkit-details-marker { display: none; }
  .session-panel { position: absolute; right: 0; top: calc(100% + 12px); z-index: var(--layer-popover); width: 260px; max-width: calc(100vw - 32px); display: grid; padding: var(--space-4); background: var(--elevated); border: 1px solid var(--border); border-radius: var(--radius-md); box-shadow: var(--elevation-popover); }
  .session-panel > span { color: var(--muted); font-size: var(--font-size-xs); }
  .session-panel dl { margin-bottom: 0; font-size: var(--font-size-xs); }
  .session-panel dl div { display: flex; justify-content: space-between; gap: var(--space-3); padding-block: var(--space-1); }
  .session-panel dt { color: var(--muted); } .session-panel dd { margin: 0; text-align: right; overflow-wrap: anywhere; }
  .mobile-session-actions { display: none; }
  .page-finder { position: fixed; top: min(16vh, 120px); margin: 0 auto; width: min(600px, calc(100vw - 32px)); max-height: min(680px, 80dvh); padding: var(--space-5); border: 1px solid var(--color-border-strong); border-radius: var(--radius-lg); background: var(--elevated); color: var(--text); box-shadow: var(--elevation-dialog); }
  .page-finder::backdrop { background: var(--backdrop); }
  .finder-head { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); }
  .finder-head h2 { margin: 0; font-size: var(--font-size-lg); }
  .page-finder > p { color: var(--muted); font-size: var(--font-size-xs); }
  .page-finder input { width: 100%; }
  .page-results { max-height: min(380px, 46dvh); overflow-y: auto; margin-block: var(--space-3); }
  .page-results button { display: flex; align-items: center; gap: var(--space-2); width: 100%; padding: var(--space-3); border: 0; border-radius: var(--radius-sm); text-align: left; background: transparent; color: var(--text); }
  .page-results button.chosen, .page-results button:hover { background: var(--color-brand-bg); box-shadow: inset 2px 0 var(--color-brand-primary); }
  .page-results button span { display: grid; gap: var(--space-1); }
  .page-results small { color: var(--muted); font-size: var(--font-size-metadata); }
  .page-finder footer { display: flex; justify-content: space-between; gap: var(--space-3); color: var(--muted); font-size: var(--font-size-metadata); }
  .finder-empty { padding-block: var(--space-5); text-align: center; }
  @media (max-width: 1150px) { .browser-clock { display: none; } }
  @media (max-width: 1150px) { .toolbar { gap: var(--space-2); } .page-search { width: 136px; } .page-search kbd { display: none; } .context-route { display: none; } }
  @media (max-width: 900px) { .snapshot-indicator { display: none; } }
  @media (max-width: 760px) {
    .toolbar { padding-inline: var(--space-1) var(--space-2); gap: var(--space-2); }
    .page-search { width: var(--control-height); flex-shrink: 0; justify-content: center; padding: 0; }
    .page-search > span, .desktop-action { display: none; }
    .workspace-context { min-width: 0; }
    .environment { font-size: 10px; }
    .mobile-session-actions { display: grid; gap: var(--space-2); margin-top: var(--space-3); }
    .page-finder { padding: var(--space-4); }
    .page-finder footer { flex-wrap: wrap; }
  }
</style>
