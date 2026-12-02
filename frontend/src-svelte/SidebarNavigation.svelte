<script lang="ts">
  import { onMount, onDestroy, tick, untrack } from "svelte";
  import type { Membership } from "./api";
  import { groups, routeFor, routes } from "./routes";
  import { parseNavigationPreferences, routeIconNames } from "./shell";
  import NativeIcon from "./NativeIcon.svelte";

  type Props = {
    actorId: string; workspace: string; membership: Membership | null; workspaces: Membership[];
    activeRoute: string; open: boolean; collapsed: boolean;
    onNavigate: (id: string) => void; onWorkspace: (id: string) => void;
    onClose: () => void; onCollapsed: (collapsed: boolean) => void;
  };
  let { actorId, workspace, membership, workspaces, activeRoute, open, collapsed,
    onNavigate, onWorkspace, onClose, onCollapsed }: Props = $props();
  let mobile = $state(false);
  let closedGroups = $state.raw(new Set<string>());
  let preferenceError = $state("");
  let dialog = $state<HTMLDialogElement | null>(null);
  let tooltip = $state<{ route: string; text: string; top: number; left: number } | null>(null);
  let storageKey = $derived(`aether-atlas:navigation:${encodeURIComponent(actorId)}`);

  onMount(() => {
    const media = matchMedia("(max-width: 760px)");
    const resize = () => { mobile = media.matches; tooltip = null; };
    resize(); media.addEventListener("change", resize);
    try {
      const preferences = parseNavigationPreferences(localStorage.getItem(storageKey));
      closedGroups = new Set(preferences.closedGroups); onCollapsed(preferences.collapsed);
    } catch { preferenceError = "Navigation preferences could not be loaded. Changes apply to this session."; }
    return () => media.removeEventListener("change", resize);
  });
  onDestroy(() => { if (dialog?.open) dialog.close(); });

  $effect(() => {
    if (!dialog || !mobile) return;
    if (open && !dialog.open) dialog.showModal();
    else if (!open && dialog.open) dialog.close();
  });
  $effect(() => {
    const route = activeRoute;
    untrack(() => {
      const group = routeFor(route).group;
      if (closedGroups.has(group)) { const next = new Set(closedGroups); next.delete(group); closedGroups = next; }
      void tick().then(() => { if (!mobile || open) document.getElementById(`navigation-${route}`)?.scrollIntoView({ block: "nearest" }); });
    });
  });

  function persist(rail = collapsed, closed = closedGroups) {
    try { localStorage.setItem(storageKey, JSON.stringify({ version: 1, collapsed: rail, closedGroups: [...closed] })); preferenceError = ""; }
    catch { preferenceError = "Navigation preferences could not be saved. Changes apply to this session."; }
  }
  function toggleRail() { const next = !collapsed; tooltip = null; onCollapsed(next); persist(next); }
  function toggleGroup(group: string) {
    const next = new Set(closedGroups); next.has(group) ? next.delete(group) : next.add(group);
    closedGroups = next; tooltip = null; persist(collapsed, next);
  }
  function showTooltip(event: MouseEvent | FocusEvent, route: string, text: string) {
    if (!collapsed || mobile) return;
    const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
    tooltip = { route, text, top: Math.min(rect.top, innerHeight - 48), left: rect.right + 8 };
  }
  function backdrop(event: MouseEvent) {
    const rect = dialog?.getBoundingClientRect();
    if (rect && (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom)) onClose();
  }
</script>

{#snippet contents()}
  <div class="navigation-controls">
    <span class:sr-only={collapsed && !mobile}>Navigation</span>
    {#if mobile}<button class="icon-button" aria-label="Close navigation" onclick={onClose}><NativeIcon name="close" /></button>
    {:else}<button class="icon-button" aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"} title={collapsed ? "Expand sidebar" : "Collapse sidebar"} onclick={toggleRail}><NativeIcon name={collapsed ? "expand" : "collapse"} /></button>{/if}
  </div>
  <div class="scope-select">
    {#if collapsed && !mobile}
      <button class="workspace-rail icon-button" aria-label={`Expand sidebar to change workspace: ${membership?.name || "No accessible workspace"}`} title={membership?.name || "No accessible workspace"} onclick={toggleRail}><NativeIcon name="layers" /></button>
    {:else}
      <label for="workspace-switcher" class="eyebrow">Workspace</label>
      <select id="workspace-switcher" aria-label="Workspace" value={workspace} disabled={!workspaces.length} onchange={(event) => onWorkspace(event.currentTarget.value)}>
        {#if !workspaces.length}<option value="">No accessible workspace</option>{/if}
        {#each workspaces as item (item.id)}<option value={item.id}>{item.name}</option>{/each}
      </select>
      <small>{membership?.role || "No role"} · {membership?.state || "unknown"}</small>
    {/if}
  </div>
  <nav aria-label="Primary navigation">
    {#each groups as group, index}
      <div class="nav-group">
        <button class="nav-group-heading" class:current-group={routeFor(activeRoute).group === group} aria-label={`${closedGroups.has(group) ? "Expand" : "Collapse"} ${group} navigation`} aria-expanded={!closedGroups.has(group)} aria-controls={`navigation-group-${index}`} title={group} onclick={() => toggleGroup(group)}>
          <span class:sr-only={collapsed && !mobile}>{group}</span><span class:closed={closedGroups.has(group)} class="group-chevron"><NativeIcon name="chevron" size={14} /></span>
        </button>
        <div id={`navigation-group-${index}`} hidden={closedGroups.has(group)}>
          {#each routes.filter(item => item.group === group) as item (item.id)}
            <button id={`navigation-${item.id}`} class="nav-link" class:active={activeRoute === item.id} aria-current={activeRoute === item.id ? "page" : undefined} aria-label={item.label} aria-describedby={tooltip?.route === item.id ? "navigation-tooltip" : undefined}
              onclick={() => { tooltip = null; onNavigate(item.id); }} onmouseenter={(event) => showTooltip(event, item.id, item.label)} onmouseleave={() => tooltip = null} onfocus={(event) => showTooltip(event, item.id, item.label)} onblur={() => tooltip = null}>
              <NativeIcon name={routeIconNames[item.id]} /><span class="nav-label" class:sr-only={collapsed && !mobile}>{item.label}</span>
            </button>
          {/each}
        </div>
      </div>
    {/each}
  </nav>
  <footer class="sidebar-footer">
    {#if preferenceError}<p class="preference-error" title={preferenceError}>{collapsed && !mobile ? "!" : preferenceError}</p>{:else}<span class:sr-only={collapsed && !mobile}>{routes.length} pages · scoped access</span>{/if}
  </footer>
{/snippet}

{#if mobile}
  <dialog class="sidebar-dialog" aria-label="Workspace navigation" bind:this={dialog} oncancel={(event) => { event.preventDefault(); onClose(); }} onclose={onClose} onclick={backdrop}>
    <aside id="workspace-navigation" class="sidebar open">{@render contents()}</aside>
  </dialog>
{:else}
  <aside id="workspace-navigation" class="sidebar" class:compact={collapsed}>{@render contents()}</aside>
{/if}
{#if tooltip}<div id="navigation-tooltip" class="navigation-tooltip" role="tooltip" style:top={`${tooltip.top}px`} style:left={`${tooltip.left}px`}>{tooltip.text}</div>{/if}

<style>
  .navigation-controls { min-height: 40px; padding: var(--space-1) var(--space-2) 0 var(--space-3); display: flex; align-items: center; justify-content: space-between; color: var(--muted); font-size: var(--font-size-metadata); }
  .compact .navigation-controls { justify-content: center; padding-inline: var(--space-2); }
  .compact .scope-select { padding: var(--space-2); text-align: center; }
  .nav-group-heading { display: flex; align-items: center; justify-content: space-between; width: 100%; min-height: 28px; gap: var(--space-2); border: 0; padding: var(--space-1) var(--space-2); border-radius: var(--radius-sm); background: transparent; color: var(--muted); font-size: var(--font-size-metadata); font-weight: var(--font-weight-semibold); letter-spacing: .04em; text-align: left; }
  .current-group { color: var(--text); }
  .group-chevron { display: flex; transition: transform var(--motion-fast); }
  .group-chevron.closed { transform: rotate(-90deg); }
  .compact .nav-group-heading { justify-content: center; }
  .nav-link :global(svg) { flex-shrink: 0; }
  .nav-label { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .compact .nav-link { justify-content: center; padding-inline: var(--space-2); }
  .sidebar-footer { padding: var(--space-2) var(--space-3); border-top: 1px solid var(--border); color: var(--muted); font-size: var(--font-size-metadata); }
  .preference-error { margin: 0; color: var(--color-medium-fg); line-height: 1.4; }
  .sidebar-dialog { position: fixed; inset: var(--layout-topbar) auto 0 0; margin: 0; width: min(320px, 88vw); height: calc(100dvh - var(--layout-topbar)); max-width: none; max-height: none; padding: 0; border: 0; background: var(--color-bg-primary); color: var(--text); }
  .sidebar-dialog::backdrop { background: var(--backdrop); }
  .navigation-tooltip { position: fixed; z-index: var(--layer-popover); max-width: 260px; padding: var(--space-2) var(--space-3); color: var(--text); background: var(--elevated); border: 1px solid var(--color-border-strong); border-radius: var(--radius-sm); box-shadow: var(--elevation-popover); font-size: var(--font-size-xs); pointer-events: none; }
</style>
