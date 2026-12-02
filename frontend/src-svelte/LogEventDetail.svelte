<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { request } from "./api";
  import { inspectOriginal, mayReadOriginal, parseLogEvent, type LogEvent } from "./logSearch";
  interface Props {
    base: string;
    eventID: string;
    role: string;
    onClose: () => void;
  }

  let {
    base,
    eventID,
    role,
    onClose
  }: Props = $props();
  let dialog: HTMLDialogElement;
  let previousFocus: HTMLElement | null = null;
  let alive = false, loading = $state(true), originalLoading = $state(false);
  let event = $state.raw<LogEvent | null>(null);
  let error = $state(""), originalError = $state("");
  let original = $state.raw<Awaited<ReturnType<typeof inspectOriginal>> | null>(null);
  let detailAbort: AbortController | null = null, originalAbort: AbortController | null = null;

  onMount(() => {
    alive = true; previousFocus = document.activeElement as HTMLElement | null;
    dialog.showModal(); void load();
  });
  onDestroy(() => {
    alive = false; detailAbort?.abort(); originalAbort?.abort(); original = null; event = null;
    if (dialog?.open) dialog.close();
    const restore = previousFocus;
    queueMicrotask(() => { if (restore?.isConnected) restore.focus(); });
  });

  async function load() {
    detailAbort?.abort(); originalAbort?.abort(); original = null; originalError = ""; originalLoading = false;
    const controller = new AbortController(); detailAbort = controller;
    loading = true; error = ""; event = null;
    try {
      const result = parseLogEvent(await request<unknown>(`${base}/events/${encodeURIComponent(eventID)}`, { signal: controller.signal, cache: "no-store" }));
      if (result.event_id !== eventID) throw new Error("The detail response belongs to another event.");
      if (alive && !controller.signal.aborted) event = result;
    } catch (cause) { if (alive && !controller.signal.aborted) error = cause instanceof Error ? cause.message : "Event detail unavailable."; }
    finally { if (alive && !controller.signal.aborted) loading = false; }
  }

  async function readOriginal() {
    originalAbort?.abort(); original = null; originalError = "";
    const controller = new AbortController(); originalAbort = controller; originalLoading = true;
    try {
      const payload = await request<unknown>(`${base}/events/${encodeURIComponent(eventID)}/original`, { signal: controller.signal, cache: "no-store" });
      const verified = await inspectOriginal(payload, eventID);
      if (alive && !controller.signal.aborted) original = verified;
    } catch (cause) { if (alive && !controller.signal.aborted) originalError = cause instanceof Error ? cause.message : "The original could not be read."; }
    finally { if (alive && !controller.signal.aborted) originalLoading = false; }
  }
</script>

<dialog bind:this={dialog} aria-label="Log event details" oncancel={(event) => { event.preventDefault(); onClose(); }}>
  <header><h2>Log event details</h2><button class="button" type="button" onclick={onClose}>Close log event details</button></header>
  {#if loading}<p role="status">Reading the authorized masked event…</p>
  {:else if error}<div class="notice error" role="alert">{error}<button class="button" onclick={load}>Retry event detail</button></div>
  {:else if event}
    <dl><div><dt>Event ID</dt><dd>{event.event_id}</dd></div><div><dt>Recorded event time</dt><dd>{event.timestamp}</dd></div><div><dt>Host / source</dt><dd>{event.hostname || "Not recorded"} · {event.source_name || "Not recorded"}</dd></div><div><dt>Parser / state</dt><dd>{event.parser_name || "Not recorded"} · {event.parse_status || "Not recorded"}</dd></div></dl>
    <h3>Masked message</h3><pre>{event.message}</pre>
    <details><summary>Structured fields</summary><pre>{JSON.stringify(event.structured_fields || {}, null, 2)}</pre></details>
    {#if mayReadOriginal(role)}
      <section aria-label="Restricted original"><h3>Authorized original</h3>
        <p>This separate read is audited and may reveal sensitive content. Searchability does not guarantee original retention.</p>
        <button class="button" disabled={originalLoading} onclick={readOriginal}>{originalLoading ? "Reading original…" : "Read authorized original"}</button>
        {#if originalError}<p class="notice error" role="alert">{originalError}</p>{/if}
        {#if original}<p>{original.bytes.toLocaleString()} exact bytes · SHA-256 matches the recorded digest. {original.truncated ? "Text preview is limited to at most 65,536 characters." : "Complete text preview when the bytes are UTF-8."}</p><p class="hash">{original.hash}</p><pre aria-label="Original text preview">{original.text}</pre><p>Checksum consistency is not proof of source truth or recovery. This preview is cleared when the dialog closes.</p>{/if}
      </section>
    {/if}
  {/if}
</dialog>

<style>
  dialog { width: min(900px, calc(100% - 32px)); max-height: 88vh; overflow: auto; padding: 24px; color: var(--text); background: var(--surface); border: 1px solid var(--border); border-radius: 8px; }
  dialog::backdrop { background: var(--backdrop); }
  header { display: flex; align-items: center; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
  h2 { font-size: 20px; margin: 0; } h3 { font-size: 16px; }
  dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
  dt, p { color: var(--muted); line-height: 1.6; } dd { margin: 5px 0 0; overflow-wrap: anywhere; }
  pre, .hash { font-family: var(--font-mono); font-size: var(--font-size-sm); line-height: 1.6; white-space: pre-wrap; overflow-wrap: anywhere; }
  pre { padding: 16px; background: var(--elevated); border-radius: 6px; max-height: 400px; overflow: auto; }
  section { border-top: 1px solid var(--border); margin-top: 24px; }
  button:focus-visible, summary:focus-visible { outline: 2px solid var(--color-border-focus); outline-offset: 3px; }
  @media (max-width: 600px) { dl { grid-template-columns: 1fr; } dialog { padding: 16px; } }
</style>
