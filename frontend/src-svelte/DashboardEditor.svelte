<script lang="ts">
  import { onMount, untrack } from "svelte";
  import type { Membership } from "./api";
  import { dashboardBody, type DashboardBody, type DashboardCapabilities, type DashboardDefinition, type DashboardMode, type DashboardRecord, type DashboardWidget, type WidgetKind } from "./dashboards";
  import StatusNotice from "./StatusNotice.svelte";
  import NativeIcon from "./NativeIcon.svelte";
  type Props = { mode: DashboardMode; record: DashboardRecord | null; capabilities: DashboardCapabilities; membership: Membership; busy: boolean; locked: boolean; error: string; onSubmit: (body: DashboardBody | {reason:string}) => void; onClose: () => void };
  let { mode, record, capabilities, membership, busy, locked, error, onSubmit, onClose }: Props = $props();
  let dialog: HTMLDialogElement;
  const snapshot = untrack(() => record ? structuredClone(record) : null);
  const initialCapabilities = untrack(() => structuredClone(capabilities));
  let name = $state(untrack(() => mode === "duplicate" ? [...`Copy of ${record?.name || "dashboard"}`].slice(0,80).join("") : record?.name || ""));
  let site = $state(untrack(() => record?.site && (!membership.sites?.length || membership.sites.includes(record.site)) ? record.site : membership.sites?.[0] || ""));
  let reason = $state(""), validation = $state("");
  let refresh = $state(String(snapshot?.definition.dashboard.refresh_seconds || initialCapabilities.refresh_seconds[0]));
  let widgets = $state<DashboardWidget[]>(snapshot ? structuredClone(snapshot.definition.dashboard.widgets) : [newWidget()]);
  let lifecycle = $derived(mode === "retire" || mode === "restore");
  let heading = $derived(({create:"Create dashboard",edit:"Edit dashboard",duplicate:"Duplicate dashboard",rename:"Rename dashboard",retire:"Retire dashboard",restore:"Restore dashboard"})[mode]);

  function newWidget(): DashboardWidget { const cap = initialCapabilities.capabilities[0]; return {id:`widget_${crypto.randomUUID()}`,kind:cap.kind,capability_version:1,source:cap.sources[0],title:cap.label,width:1}; }
  function changeKind(index: number, value: string) { const cap = initialCapabilities.capabilities.find(cap => cap.kind === value); if (cap) widgets[index] = {...widgets[index],kind:cap.kind,source:cap.sources[0]}; }
  function move(index: number, step: number) { const other = index + step; if(other < 0 || other >= widgets.length) return; const next = [...widgets]; [next[index],next[other]] = [next[other],next[index]]; widgets = next; }
  onMount(() => { const previous = document.activeElement; dialog.showModal(); (dialog.querySelector<HTMLInputElement>('input:not([type="checkbox"])') || dialog.querySelector<HTMLTextAreaElement>("textarea"))?.focus(); return () => { dialog.close(); if(previous instanceof HTMLElement && previous.isConnected) previous.focus(); }; });
  function submit() {
    if(busy || locked) return; validation = "";
    try {
      if(lifecycle) { if(!reason.trim() || new TextEncoder().encode(reason.trim()).byteLength > 2000) throw new Error("A reason of at most 2,000 UTF-8 bytes is required."); onSubmit({reason:reason.trim()}); return; }
      const definition: DashboardDefinition = mode === "rename" && snapshot ? snapshot.definition : {schema_version:2,view:"dashboards",search:"",filter:"all",sort:"priority",panel_width:420,density:"comfortable",dashboard:{refresh_seconds:Number(refresh),widgets:$state.snapshot(widgets)}};
      onSubmit(dashboardBody(name,mode === "rename" && snapshot ? snapshot.site : site,definition,reason,membership,initialCapabilities));
    } catch(cause) { validation = cause instanceof Error ? cause.message : "Review the dashboard definition."; }
  }
</script>

<dialog class="dashboard-editor" bind:this={dialog} aria-labelledby="dashboard-editor-title" oncancel={(event) => {event.preventDefault();onClose();}}>
  <header><div><p class="eyebrow">GOVERNED DASHBOARD DEFINITION</p><h2 id="dashboard-editor-title">{heading}</h2><p>{snapshot ? `Captured revision ${snapshot.version} · ${snapshot.owner_name || snapshot.owner_id}` : "New definition · current operator becomes owner"}</p></div><button class="icon-button" aria-label="Close dashboard editor" onclick={onClose}><NativeIcon name="close" /></button></header>
  <p class="editor-note">Definitions store approved widget configuration. Live observations and credentials are never saved here. Changes require current backend authority and an audit reason.</p>
  {#if validation || error}<StatusNotice title={locked ? "Write outcome requires review" : "Dashboard review"} message={validation || error} tone="error" />{/if}
  <form onsubmit={(event) => {event.preventDefault();submit();}}>
    <fieldset disabled={busy || locked}>
      {#if lifecycle}<div class="lifecycle-summary"><strong>{snapshot?.name}</strong><p>{mode === "retire" ? "Retirement stops operational opening and preserves the name and revision history." : "Restoration reactivates this retained definition under current permissions."}</p></div>
      {:else}
        <div class="editor-fields"><label>Dashboard name<input bind:value={name} maxlength="160" required autocomplete="off" /></label><label>Sharing scope{#if membership.sites?.length}<select bind:value={site} disabled={mode === "rename"}>{#each membership.sites as item}<option value={item}>{item}</option>{/each}</select>{:else}<input bind:value={site} maxlength="256" placeholder="Empty = entire workspace" disabled={mode === "rename"} />{/if}</label></div>
        <p class="editor-note">{site ? `Shared with current readers of site ${site}. Data is re-authorized when opened.` : "Shared across the workspace. Each reader's current site access still bounds data."}</p>
        {#if mode !== "rename"}<div class="widget-editor-head"><h3>Approved widgets · {widgets.length} / {initialCapabilities.max_widgets}</h3><label>Saved refresh interval<select bind:value={refresh}>{#each initialCapabilities.refresh_seconds as seconds}<option value={String(seconds)}>{seconds} seconds</option>{/each}</select></label></div>
          <div class="widget-editor-list">{#each widgets as widget,index (widget.id)}<section class="widget-editor-row" aria-label={`Widget ${index+1}`}><div class="widget-row-head"><strong>Widget {index+1}</strong><div><button type="button" class="icon-button" aria-label={`Move widget ${index+1} up`} onclick={() => move(index,-1)} disabled={index === 0 || busy || locked}>↑</button><button type="button" class="icon-button" aria-label={`Move widget ${index+1} down`} onclick={() => move(index,1)} disabled={index === widgets.length-1 || busy || locked}>↓</button><button type="button" class="text-button" onclick={() => widgets = widgets.filter(item => item.id !== widget.id)} disabled={widgets.length === 1 || busy || locked}>Remove widget {index+1}</button></div></div><div class="widget-row-fields"><label>Widget {index+1} title<input bind:value={widget.title} maxlength="160" required /></label><label>Widget {index+1} kind<select value={widget.kind} onchange={(event) => changeKind(index,event.currentTarget.value)}>{#each initialCapabilities.capabilities as cap}<option value={cap.kind}>{cap.label}</option>{/each}</select></label><label>Widget {index+1} source<select bind:value={widget.source}>{#each initialCapabilities.capabilities.find(cap => cap.kind === widget.kind)?.sources || [] as source}<option value={source}>{source.replaceAll("_"," ")}</option>{/each}</select></label><label>Widget {index+1} width<select value={String(widget.width)} onchange={(event) => widget.width = Number(event.currentTarget.value) as 1|2}><option value="1">One column</option><option value="2">Two columns</option></select></label></div><small>{initialCapabilities.capabilities.find(cap => cap.kind === widget.kind)?.note}</small></section>{/each}</div>
          <button type="button" class="button" onclick={() => widgets = [...widgets,newWidget()]} disabled={widgets.length >= initialCapabilities.max_widgets || busy || locked}>Add approved widget</button>
        {:else}<p class="editor-note">Rename preserves the captured sharing scope and every widget/layout value.</p>{/if}
      {/if}
      <label class="reason-field">Reason<textarea bind:value={reason} rows="3" maxlength="2000" required placeholder="Explain this definition or lifecycle change"></textarea></label>
      <label class="review-check"><input type="checkbox" required />I reviewed the name, sharing scope and {lifecycle ? "lifecycle change" : "widget definition"} against the captured revision.</label>
    </fieldset>
      <footer><button type="button" class="button" onclick={onClose}>Close review</button><button class="button primary" disabled={busy || locked}>{busy ? "Awaiting confirmation…" : heading}</button></footer>
  </form>
</dialog>

<style>
  .dashboard-editor { position:fixed; top:5dvh; margin:0 auto; width:min(900px,calc(100vw - 32px)); max-height:90dvh; overflow:auto; padding:var(--space-5); color:var(--text); background:var(--elevated); border:1px solid var(--color-border-strong); border-radius:var(--radius-lg); box-shadow:var(--elevation-dialog); }
  .dashboard-editor::backdrop { background:var(--backdrop); }
  header { display:flex; align-items:start; justify-content:space-between; gap:var(--space-4); }h2 { margin:var(--space-1) 0; font-size:var(--font-size-lg); }header p:last-child { margin:0; color:var(--muted); font-size:var(--font-size-xs); }
  .editor-note,.lifecycle-summary p { color:var(--muted); font-size:var(--font-size-xs); overflow-wrap:anywhere; }
  fieldset { border:0; padding:0; margin:0; min-width:0; }label { display:grid; gap:var(--space-2); font-size:var(--font-size-xs); color:var(--muted); min-width:0; }input,select,textarea { width:100%; min-width:0; }
  .editor-fields { display:grid; grid-template-columns:1.5fr 1fr; gap:var(--space-4); }
  .widget-editor-head,.widget-row-head { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:var(--space-3); margin-block:var(--space-4); }.widget-editor-head h3 { font-size:var(--font-size-base); margin:0; }
  .widget-editor-list { display:grid; gap:var(--space-3); margin-block:var(--space-4); }.widget-editor-row { padding:var(--space-3); border:1px solid var(--border); border-radius:var(--radius-md); background:var(--surface); }.widget-row-head { margin:0 0 var(--space-3); }.widget-row-head > div { display:flex; gap:var(--space-2); align-items:center; }
  .widget-row-fields { display:grid; grid-template-columns:1.5fr 1fr 1fr 1fr; gap:var(--space-3); }.widget-editor-row small { display:block; color:var(--muted); margin-top:var(--space-3); font-size:var(--font-size-metadata); }
  .reason-field { margin-top:var(--space-5); }.review-check { display:flex; align-items:start; gap:var(--space-2); margin-block:var(--space-4); }.review-check input { width:18px; height:18px; min-height:0; flex-shrink:0; }
  footer { display:flex; align-items:center; justify-content:space-between; gap:var(--space-3); }
  @media(max-width:760px) { .editor-fields,.widget-row-fields { grid-template-columns:1fr; }.dashboard-editor { padding:var(--space-4); }.widget-row-head > div { flex-wrap:wrap; }.widget-editor-head { align-items:start; } }
</style>
