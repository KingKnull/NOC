<script lang="ts">
  type Props = { title?: string; message: string; tone?: "error" | "warning" | "info"; onRetry?: () => void; retryLabel?: string };
  let { title = "", message, tone = "info", onRetry, retryLabel = "Retry" }: Props = $props();
</script>

<div class="notice" class:error={tone === "error"} class:warning={tone === "warning"} role={tone === "error" ? "alert" : undefined}>
  {#if title}<strong>{title}</strong>{/if}<span>{message}</span>{#if onRetry}<button class="button" onclick={onRetry}>{retryLabel}</button>{/if}
</div>
