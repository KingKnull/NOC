import type { Collection, Membership } from "./api";

export type View = "overview" | Collection | "audit" | "platform" | "quarantine" | "lifecycle" | "retention" | "reports" | "metrics" | "logs" | "dashboards" | "service_dashboard" | "collection_dashboard" | "response_dashboard" | "infrastructure" | "custom_dashboards" | "topology" | "sentinel" | "flows" | "network";
export const canReadWorkspace = (workspace: Membership) => workspace.state === "active" || (["suspended", "archived"].includes(workspace.state) && ["admin", "lead", "auditor"].includes(workspace.role));
export type Destination = { id: View; label: string; icon: string; keywords?: string };
export type NavigationMode = { id: string; label: string; icon: string; destinations: Destination[] };

export const navigationModes: NavigationMode[] = [
  { id: "command", label: "Command center", icon: "grid", destinations: [
    { id: "overview", label: "Command center", icon: "grid", keywords: "home noc status priority" },
    { id: "dashboards", label: "Dashboard directory", icon: "directory", keywords: "wallboard boards" },
    { id: "custom_dashboards", label: "Saved dashboards", icon: "dashboard", keywords: "widgets custom" },
    { id: "service_dashboard", label: "Service overview", icon: "network", keywords: "sla service health" },
    { id: "collection_dashboard", label: "Collection health", icon: "link", keywords: "ingest pipeline heartbeat" },
    { id: "response_dashboard", label: "Response overview", icon: "handover", keywords: "acknowledge sla paging" },
    { id: "infrastructure", label: "Infrastructure metrics", icon: "server", keywords: "cpu memory disk host utilization" },
  ] },
  { id: "alerts", label: "Alerts", icon: "bell", destinations: [{ id: "alerts", label: "Alert queue", icon: "bell", keywords: "faults alarms triage" }] },
  { id: "incidents", label: "Incidents", icon: "incident", destinations: [{ id: "incidents", label: "Incidents", icon: "incident", keywords: "outage sev major response" }] },
  { id: "services", label: "Services", icon: "network", destinations: [{ id: "services", label: "Services", icon: "network", keywords: "applications dependencies" }] },
  { id: "assets", label: "Infrastructure", icon: "server", destinations: [
    { id: "assets", label: "Asset inventory", icon: "server", keywords: "cmdb hosts devices routers" },
    { id: "sentinel", label: "Sentinel fleet", icon: "shield", keywords: "agents endpoints fim software certificates enrollment" },
    { id: "inventory_candidates", label: "Discovery review", icon: "discover", keywords: "scan onboarding candidates snmp" },
    { id: "topology", label: "Topology", icon: "network", keywords: "lldp cdp neighbors graph links" },
    { id: "flows", label: "Flow analytics", icon: "pulse", keywords: "ipfix netflow top talkers bandwidth traffic" },
    { id: "network", label: "Network security", icon: "shield", keywords: "zeek suricata ids ndr sensors dns tls findings" },
    { id: "metrics", label: "Metric explorer", icon: "pulse", keywords: "telegraf timeseries charts counters rate" },
    { id: "logs", label: "Log Intelligence", icon: "terminal", keywords: "siem syslog search events rules evidence" },
  ] },
  { id: "response", label: "Response", icon: "handover", destinations: [
    { id: "handovers", label: "Shift handover", icon: "handover" },
    { id: "notifications", label: "Paging outbox", icon: "pulse" },
    { id: "oncall_schedules", label: "On-call coverage", icon: "calendar" },
    { id: "maintenance", label: "Maintenance", icon: "calendar" },
  ] },
  { id: "knowledge", label: "Knowledge", icon: "book", destinations: [
    { id: "runbooks", label: "Runbooks", icon: "book" },
    { id: "problems", label: "Problems & known errors", icon: "book" },
  ] },
  { id: "administration", label: "Administration", icon: "settings", destinations: [
    { id: "connectors", label: "Collectors & integrations", icon: "link", keywords: "telegraf snmp webhooks enrollment" },
    { id: "monitoring_templates", label: "Monitoring templates", icon: "template" },
    { id: "notification_routes", label: "Paging routes", icon: "route" },
    { id: "policies", label: "Classification policies", icon: "classify" },
    { id: "reports", label: "Evidence reports", icon: "report" },
    { id: "quarantine", label: "Event quarantine", icon: "quarantine" },
    { id: "audit", label: "Audit trail", icon: "audit" },
    { id: "retention", label: "Evidence retention", icon: "archive" },
    { id: "lifecycle", label: "Workspace lifecycle", icon: "lifecycle" },
    { id: "platform", label: "Local platform", icon: "settings" },
  ] },
];
export const navigation = navigationModes.flatMap((mode) => mode.destinations);
export const modeFor = (view: View) => navigationModes.find((mode) => mode.destinations.some((item) => item.id === view));
export const visibleDestinations = (items: Destination[], member?: Membership) => items.filter((item) => item.id !== "retention" || (!!member && ["admin", "auditor"].includes(member.role) && !member.sites?.length));
