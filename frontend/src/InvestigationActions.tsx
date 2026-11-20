import type { View } from "./navigation";

// Navigation to the existing authorized forms, not parallel mutation controls.
export function InvestigationActions({ kind, writable }: { kind: View; writable: boolean }) {
  if (!["alerts", "incidents", "assets", "services", "connectors", "notifications"].includes(kind)) return null;
  const response = kind === "alerts" || kind === "incidents";
  const actions = [
    ["investigation-evidence", "Validate observation"],
    ["investigation-context", "Assess service impact"],
    ...(response ? [["investigation-response", writable ? "Assign ownership" : "Review ownership"], ["investigation-response", "Escalation & response"], [kind === "incidents" ? "investigation-decisions" : "investigation-history", kind === "incidents" && writable ? "Record resolution" : "Track resolution"]] : []),
  ];
  return <nav className="investigation-action-nav" aria-label="Investigation and response workflow">
    {actions.map(([id, label]) => <a href={`#${id}`} key={label} onClick={event => {
      const target = event.currentTarget.closest(".detail-content")?.querySelector<HTMLElement>(`#${id}`);
      if (!target) return;
      event.preventDefault(); target.scrollIntoView({ block: "start" }); target.focus({ preventScroll: true });
    }}>{label}</a>)}
  </nav>;
}
