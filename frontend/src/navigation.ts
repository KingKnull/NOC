import type { Collection, Membership } from "./api";

export type View = "overview" | Collection | "audit" | "platform" | "quarantine" | "lifecycle" | "retention" | "reports" | "metrics" | "logs" | "dashboards" | "service_dashboard" | "collection_dashboard" | "response_dashboard" | "infrastructure" | "custom_dashboards" | "topology";
export const canReadWorkspace = (workspace: Membership) => workspace.state === "active" || (["suspended", "archived"].includes(workspace.state) && ["admin", "lead", "auditor"].includes(workspace.role));
export type Destination = { id: View; label: string; icon: string };
export type NavigationMode = { id: string; label: string; icon: string; destinations: Destination[] };

export const navigationModes: NavigationMode[] = [
  { id: "command", label: "Command center", icon: "grid", destinations: [
    { id: "overview", label: "Command center", icon: "grid" },
    { id: "dashboards", label: "Dashboard directory", icon: "grid" },
    { id: "custom_dashboards", label: "Saved dashboards", icon: "grid" },
    { id: "service_dashboard", label: "Service overview", icon: "network" },
    { id: "collection_dashboard", label: "Collection health", icon: "link" },
    { id: "response_dashboard", label: "Response overview", icon: "handover" },
    { id: "infrastructure", label: "Infrastructure metrics", icon: "server" },
  ] },
  { id: "alerts", label: "Alerts", icon: "bell", destinations: [{ id: "alerts", label: "Alert queue", icon: "bell" }] },
  { id: "incidents", label: "Incidents", icon: "incident", destinations: [{ id: "incidents", label: "Incidents", icon: "incident" }] },
  { id: "services", label: "Services", icon: "network", destinations: [{ id: "services", label: "Services", icon: "network" }] },
  { id: "assets", label: "Infrastructure", icon: "server", destinations: [{ id: "assets", label: "Asset inventory", icon: "server" }, { id: "inventory_candidates", label: "Discovery review", icon: "server" }, { id: "topology", label: "Topology", icon: "network" }, { id: "metrics", label: "Metric explorer", icon: "pulse" }, { id: "logs", label: "Log Intelligence", icon: "terminal" }] },
  { id: "response", label: "Response", icon: "handover", destinations: [{ id: "handovers", label: "Shift handover", icon: "handover" }, { id: "notifications", label: "Paging outbox", icon: "pulse" }, { id: "oncall_schedules", label: "On-call coverage", icon: "calendar" }, { id: "maintenance", label: "Maintenance", icon: "calendar" }] },
  { id: "knowledge", label: "Knowledge", icon: "book", destinations: [{ id: "runbooks", label: "Runbooks", icon: "book" }, { id: "problems", label: "Problems & known errors", icon: "book" }] },
  { id: "administration", label: "Administration", icon: "settings", destinations: [
    { id: "connectors", label: "Collectors & integrations", icon: "link" },
    { id: "monitoring_templates", label: "Monitoring templates", icon: "shield" },
    { id: "notification_routes", label: "Paging routes", icon: "settings" },
    { id: "policies", label: "Classification policies", icon: "shield" },
    { id: "reports", label: "Evidence reports", icon: "pulse" },
    { id: "quarantine", label: "Event quarantine", icon: "shield" },
    { id: "audit", label: "Audit trail", icon: "shield" },
    { id: "retention", label: "Evidence retention", icon: "shield" },
    { id: "lifecycle", label: "Workspace lifecycle", icon: "shield" },
    { id: "platform", label: "Local platform", icon: "settings" },
  ] },
];
export const navigation = navigationModes.flatMap((mode) => mode.destinations);
export const modeFor = (view: View) => navigationModes.find((mode) => mode.destinations.some((item) => item.id === view));
export const visibleDestinations = (items: Destination[], member?: Membership) => items.filter((item) => item.id !== "retention" || (!!member && ["admin", "auditor"].includes(member.role) && !member.sites?.length));
