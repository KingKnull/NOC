<script lang="ts">
  type Props = { label: string; page: number; previous: boolean; next: boolean; disabled?: boolean; onPrevious: () => void; onNext: () => void };
  let { label, page, previous, next, disabled = false, onPrevious, onNext }: Props = $props();
</script>

<nav class="workspace-toolbar" aria-label={`${label} pages`}>
  <button class="button" aria-label={`Previous ${label} page`} disabled={disabled || !previous} onclick={onPrevious}>Previous</button>
  <span class="row-count">{label} · server page {page}{next ? " · more records available" : ""}</span>
  <button class="button" aria-label={`Next ${label} page`} disabled={disabled || !next} onclick={onNext}>Next</button>
</nav>
