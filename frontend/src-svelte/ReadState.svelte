<script lang="ts">
  type Props = { state: "loading" | "empty"; title: string; detail?: string };
  let { state, title, detail = "" }: Props = $props();
</script>

<div class:loading-panel={state === "loading"} class:empty={state === "empty"} aria-busy={state === "loading"}>
  {#if state === "loading"}<div class="spinner" aria-hidden="true"></div>{/if}<strong>{title}</strong>{#if detail}<span>{detail}</span>{/if}
</div>
