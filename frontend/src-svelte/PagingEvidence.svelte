<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { request, formatTime, type Entity } from "./api";
  import { parsePagingEvidence, gatewayState, deliveryState, type PagingEvidence } from "./duty";

  interface Props {
    base: string;
    workspace: string;
    notification: Entity;
  }

  let { base, workspace, notification }: Props = $props();
  let evidence = $state.raw<PagingEvidence | null>(null);
  let loading = $state(true), alive = false;
  let error = $state(""), cursor = $state("");
  let history = $state.raw<string[]>([]);
  let controller: AbortController | null = null;
  onMount(() => { alive = true; void load(); });
  onDestroy(() => { alive = false; controller?.abort(); evidence = null; });

  async function load() {
    controller?.abort();
    const read = new AbortController(); controller = read;
    loading = true; evidence = null; error = "";
    try {
      const query = cursor ? `?${new URLSearchParams({ cursor })}` : "";
      const value = await request<unknown>(`${base}/notifications/${encodeURIComponent(notification.id)}/paging-evidence${query}`, { signal: read.signal, cache: "no-store" });
      if (alive && !read.signal.aborted) evidence = parsePagingEvidence(value, workspace, notification);
    } catch (cause) { if (alive && !read.signal.aborted) error = cause instanceof Error ? cause.message : "Paging evidence unavailable."; }
    finally { if (alive && !read.signal.aborted) loading = false; }
  }
  function older() { if (!evidence?.events.next_cursor) return; history = [...history, cursor]; cursor = evidence.events.next_cursor; void load(); }
  function newer() { if (!history.length) return; cursor = history[history.length - 1]; history = history.slice(0, -1); void load(); }
</script>

<section class="paging-evidence" aria-label="Delivery and callback evidence" aria-busy={loading}>
  <header><div><p class="eyebrow">PAGING EVIDENCE</p><h3>Delivery and callback history</h3></div><button class="button" disabled={loading} onclick={() => { cursor = ""; history = []; void load(); }}>Refresh evidence</button></header>
  <p>Gateway acceptance, gateway-reported delivery and human acknowledgement are separate evidence.</p>
  {#if loading}<p role="status">Reading current paging evidence…</p>
  {:else if error}<div class="notice error" role="alert"><strong>Paging evidence unavailable</strong><span>{error}</span><button class="button" onclick={load}>Retry evidence read</button></div>
  {:else if evidence}
    <div class="deliveries">{#each evidence.deliveries as delivery (delivery.delivery_id)}
      <article class:historical={delivery.historical}>
        <h4>{delivery.historical ? "Earlier delivery" : "Current delivery"}</h4><p>{delivery.recipient_name || "Recipient not recorded"} · {delivery.channel || "Channel not recorded"}</p>
        <code>{delivery.delivery_id}</code>
        <dl><div><dt>Gateway</dt><dd>{gatewayState(delivery.gateway_accepted_at)}</dd></div><div><dt>Delivery</dt><dd>{deliveryState(delivery.delivery_state)}</dd></div><div><dt>Engagement</dt><dd>{delivery.ack_state === "acknowledged" ? "Acknowledgement recorded" : "Awaiting acknowledgement"}</dd></div><div><dt>Recorded attempts</dt><dd>{delivery.attempts}</dd></div><div><dt>Original acknowledgement deadline</dt><dd>{formatTime(delivery.ack_deadline_at)}</dd></div></dl>
        {#if delivery.historical}<p>Retired {formatTime(delivery.retired_at)}. Earlier engagement reflects the retirement snapshot; late acknowledgements appear in the event history.</p>{/if}
      </article>
    {/each}</div>
    <h4>Retained events · newest first</h4>
    <p class="muted">{evidence.events.items.length} events on this page · {evidence.events.total} retained events · page {history.length + 1}</p>
    {#if !evidence.events.items.length}<p>No retained paging events on this page. Missing evidence does not establish delivery.</p>
    {:else}<ol class="event-rail">{#each evidence.events.items as event (event.id)}<li><strong>{event.action.replace(/^notification\./, "").replaceAll("_", " ")}</strong><span>{formatTime(event.recorded_at)} · {event.actor || "Actor not recorded"}</span><span>{event.delivery_binding === "unbound" ? "Delivery reference not recorded · event remains unbound" : event.delivery_binding === "historical" ? "Earlier delivery" : "Current delivery"}</span>{#if event.send_result}<span>Send result: {event.send_result}</span>{/if}{#if event.state}<span>Gateway assertion: {event.state} · {event.disposition || "Disposition not recorded"}</span>{/if}</li>{/each}</ol>{/if}
    <div class="controls"><button class="button" disabled={loading || !history.length} onclick={newer}>Newer events</button><button class="button" disabled={loading || !evidence.events.next_cursor} onclick={older}>Older events</button></div>
    <p>{evidence.measurement_note}</p><p class="muted">Evidence read {formatTime(evidence.as_of)}. Continuations recheck current authority and are not an immutable snapshot.</p>
  {/if}
</section>

<style>
  .paging-evidence { padding: 20px; min-width: 0; }
  header, .controls { display: flex; justify-content: space-between; gap: 12px; align-items: start; flex-wrap: wrap; }
  h3, h4 { margin: 0 0 10px; } p { color: var(--muted); line-height: 1.65; font-size: 13px; }
  .deliveries { display: grid; gap: 12px; margin: 20px 0; }.deliveries article { padding: 16px; border: 1px solid var(--border); border-left: 3px solid var(--color-brand-primary); border-radius: 5px; }.deliveries article.historical { border-left-color: var(--color-status-unknown); }
  code { overflow-wrap: anywhere; color: var(--muted); font-size: 12px; }
  dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }dt { color: var(--muted); font-size: 12px; }dd { margin: 6px 0 0; font-size: 14px; overflow-wrap: anywhere; }
  .event-rail { padding: 0 0 0 18px; list-style: none; border-left: 1px solid var(--border); }.event-rail li { padding: 0 0 20px; display: grid; gap: 6px; }.event-rail span { color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
  button:focus-visible { outline: 2px solid var(--color-brand-primary); outline-offset: 3px; }
  @media (max-width: 600px) { dl { grid-template-columns: 1fr; }.paging-evidence { padding: 14px; } }
</style>
