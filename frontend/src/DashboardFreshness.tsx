import { dateLabel } from "./api";
import type { CommandSummary } from "./CommandCenter";
import { summaryFreshness } from "./commandSummary";

export function DashboardFreshness({ summary, now, connection, refreshing = false, paused = false, connectionDetail = true }: { summary: CommandSummary; now: number; connection: string; refreshing?: boolean; paused?: boolean; connectionDetail?: boolean }) {
  const freshness = summaryFreshness(summary.as_of, now);
  const retained = summary.workspace_state !== "active" || connection === "paused";
  const label = retained ? "Retained workspace records" : paused ? "Automatic reads paused · retained snapshot" : freshness === "stale" ? "Snapshot is stale" : freshness === "unverified" ? "Snapshot clock needs validation" : refreshing ? "Refreshing priorities" : "Snapshot recently refreshed";
  return <div className={`dashboard-freshness ${retained || paused || freshness !== "current" || connection !== "live" ? "uncertain" : ""}`} role="status">
    <strong>{label}</strong><span>Snapshot <bdi className="technical-value" dir="ltr">{dateLabel(summary.as_of, true)}</bdi></span>{connectionDetail && <span>{connection === "live" ? "Live update stream connected" : connection === "connecting" ? "Connecting update stream" : connection === "paused" ? "Live updates paused" : "Live update stream disconnected"}</span>}
    <span>{summary.site_scope?.length ? `Permitted sites: ${summary.site_scope.join(", ")}` : "Permitted workspace scope"}</span>
  </div>;
}
