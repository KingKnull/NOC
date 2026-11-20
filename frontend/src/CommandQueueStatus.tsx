import { createContext, useContext } from "react";
import type { CommandSummary } from "./CommandCenter";
import { validAttentionGroup } from "./commandSummary";
import { queueCounts, type QueuePage } from "./commandQueue";
import { dateLabel } from "./api";

export const CommandQueueContext = createContext<CommandSummary | null>(null);

export function CommandQueueStatus({ page, cursor, search, filter, pending, error, onRetry, onReset, onOpen }: {
  page: QueuePage | null; cursor: string; search: string; filter: string; pending: boolean; error: string;
  onRetry: () => void; onReset: () => void; onOpen: (id: string) => void;
}) {
  const summary = useContext(CommandQueueContext);
  const group = summary?.groups.priority_alerts;
  const total = validAttentionGroup(group) ? group.total : undefined;
  const counts = queueCounts(page, cursor, search, filter, total);
  const needsReview = !pending && (counts.mismatch || !!error);
  return <div className="command-queue-status" aria-label="Queue record counts">
    <p className="command-count-line" role="status">
      <span><b>{total?.toLocaleString() ?? "—"}</b> active in scope</span>
      <span><b>{counts.loaded?.toLocaleString() ?? "—"}</b> loaded on this page{pending ? " · refreshing" : ""}</span>
      <span>{counts.filtered ? "Filtered matches" : "Matching total"}: <b>{counts.mismatch ? "Needs reconciliation" : counts.matching?.toLocaleString() ?? "Unavailable"}</b></span>
      {counts.filtered && <button type="button" className="command-text-link" onClick={onReset}>Clear queue filters</button>}
    </p>
    {counts.matching === undefined && page && <p className="measurement-copy">This paginated API does not supply a filtered total. Next loads the next returned page.</p>}
    {needsReview && <div className="command-queue-discrepancy" role="alert">
      <strong>{error ? "Alert queue read failed" : "Queue and summary need reconciliation"}</strong>
      <p>{error || `The current page contains ${page?.items.length ?? 0} records; the independent summary reports ${total?.toLocaleString()} active faults. Refresh both reads before relying on an empty queue.`}</p>
      <button type="button" className="button" onClick={onRetry}>Retry queue and summary</button>
      {!!group?.items.length && <div className="command-summary-priorities"><p>Last summary priorities · {dateLabel(summary?.as_of, true)} · open a record to validate its current state.</p>
        {group.items.slice(0, 3).map(row => <button type="button" className={`command-priority-preview ${row.severity === "critical" ? "critical" : ""}`} key={row.id} onClick={() => onOpen(row.id)}><span>{row.severity || "Severity unknown"}</span><strong>{row.summary || row.name || "Operational record"}</strong></button>)}
      </div>}
    </div>}
  </div>;
}
