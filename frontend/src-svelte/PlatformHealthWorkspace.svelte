<script lang="ts">
  import { label, formatTime } from "./api";

  interface Props {
    health: Record<string, unknown>;
    onRefresh: () => void;
    loading: boolean;
  }

  let { health, onRefresh, loading }: Props = $props();

  let worker = $derived((health.worker && typeof health.worker === "object" ? health.worker : {}) as Record<string, unknown>);
  let logs = $derived((health.logs && typeof health.logs === "object" ? health.logs : {}) as Record<string, unknown>);
</script>

<section class="plat-shell" aria-label="Platform runtime health diagnostics">
  <div class="plat-head">
    <div><p class="eyebrow">INSTALLATION DIAGNOSTICS</p><h3>Core subsystems &amp; workers</h3></div>
    <button class="button" type="button" onclick={onRefresh} disabled={loading}>{loading ? "Checking…" : "Re-check health"}</button>
  </div>
  <div class="plat-grid">
    <article class="kpi"><span>PostgreSQL / store</span><strong>{label(health.database)}</strong><small>Verified via transactional ping</small></article>
    <article class="kpi"><span>Paging transport</span><strong>{label(health.paging)}</strong><small>Gateway acceptance != human ack</small></article>
    <article class="kpi"><span>Worker measurement</span><strong>{label(health.workers_measurement || worker.status || health.worker_status)}</strong><small>Pending jobs: {String(worker.pending_jobs ?? "—")} · Oldest: {formatTime(String(worker.oldest_job_at || ""))}</small></article>
    <article class="kpi"><span>Backup / Log store</span><strong>{label(health.backup)}</strong><small>{logs.available === true ? "VictoriaLogs reachable" : label(logs.status || logs.backend || "Metadata reported")}</small></article>
  </div>
  <details class="panel"><summary>Full platform diagnostic JSON</summary><pre>{JSON.stringify(health, null, 2)}</pre></details>
</section>

<style>
  .plat-shell { display: grid; gap: 14px; }
  .plat-head { display: flex; justify-content: space-between; align-items: center; }
  .plat-head h3 { margin: 2px 0 0; }
  .plat-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
  @media (max-width: 900px) { .plat-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 600px) { .plat-grid { grid-template-columns: 1fr; } }
</style>
