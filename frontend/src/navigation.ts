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
  ] },
  { id: "operations", label: "Operations", icon: "bell", destinations: [
    { id: "alerts", label: "Alert queue", icon: "bell", keywords: "faults alarms triage" },
    { id: "incidents", label: "Incidents", icon: "incident", keywords: "outage sev major response" },
    { id: "response_dashboard", label: "Response overview", icon: "handover", keywords: "sla deadlines escalation automation" },
    { id: "notifications", label: "Paging outbox", icon: "pulse" },
    { id: "oncall_schedules", label: "On-call coverage", icon: "calendar" },
    { id: "handovers", label: "Shift handover", icon: "handover" },
    { id: "maintenance", label: "Maintenance", icon: "calendar" },
    { id: "notification_routes", label: "Paging routes", icon: "route" },
  ] },
  { id: "infrastructure", label: "Infrastructure", icon: "server", destinations: [
    { id: "assets", label: "Asset inventory", icon: "server", keywords: "cmdb compute virtual machines hypervisors storage databases on-premises" },
    { id: "infrastructure", label: "Infrastructure metrics", icon: "server", keywords: "cpu memory disk host utilization" },
    { id: "inventory_candidates", label: "Discovery review", icon: "discover", keywords: "scan onboarding candidates snmp" },
    { id: "flows", label: "Flow analytics", icon: "pulse", keywords: "ipfix netflow bandwidth connectivity" },
    { id: "network", label: "Network security", icon: "shield", keywords: "zeek suricata ids ndr sensors firewalls" },
  ] },
  { id: "observability", label: "Observability", icon: "pulse", destinations: [
    { id: "metrics", label: "Metric explorer", icon: "pulse", keywords: "telegraf timeseries performance" },
    { id: "logs", label: "Log Intelligence", icon: "terminal", keywords: "siem syslog search events rules evidence" },
    { id: "collection_dashboard", label: "Collection health", icon: "link", keywords: "monitoring coverage ingest pipeline heartbeat" },
    { id: "connectors", label: "Collectors & integrations", icon: "link", keywords: "telegraf snmp webhooks enrollment diagnostics" },
    { id: "sentinel", label: "Sentinel fleet", icon: "shield", keywords: "agents endpoints fim software certificates" },
    { id: "monitoring_templates", label: "Monitoring templates", icon: "template" },
    { id: "quarantine", label: "Event quarantine", icon: "quarantine" },
  ] },
  { id: "services", label: "Service intelligence", icon: "network", destinations: [
    { id: "service_dashboard", label: "Service overview", icon: "network", keywords: "service health availability evidence" },
    { id: "services", label: "Services", icon: "network", keywords: "inventory applications dependencies mapping" },
    { id: "topology", label: "Topology", icon: "network", keywords: "lldp cdp neighbors graph links" },
  ] },
  { id: "governance", label: "Knowledge & governance", icon: "book", destinations: [
    { id: "runbooks", label: "Runbooks", icon: "book", keywords: "knowledge response guidance" },
    { id: "problems", label: "Problems & known errors", icon: "book" },
    { id: "reports", label: "Evidence reports", icon: "report" },
    { id: "audit", label: "Audit trail", icon: "audit" },
    { id: "policies", label: "Classification policies", icon: "classify" },
    { id: "retention", label: "Evidence retention", icon: "archive" },
    { id: "lifecycle", label: "Workspace lifecycle", icon: "lifecycle", keywords: "rbac administration" },
    { id: "platform", label: "Local platform", icon: "settings" },
  ] },
];
export const navigation = navigationModes.flatMap((mode) => mode.destinations);
export const modeFor = (view: View) => navigationModes.find((mode) => mode.destinations.some((item) => item.id === view));
// Domain identification is separate from severity and never adds capabilities.
export function domainFor(view: View): { id: string; label: string } {
  if (["network", "sentinel"].includes(view)) return { id: "soc", label: "SOC" };
  if (view === "logs") return { id: "siem", label: "SIEM / observability" };
  if (["quarantine", "collection_dashboard"].includes(view)) return { id: "observability", label: "SIEM / observability" };
  if (["metrics", "connectors", "monitoring_templates", "custom_dashboards"].includes(view)) return { id: "observability", label: "Observability" };
  if (["alerts", "incidents", "response_dashboard", "problems"].includes(view)) return { id: "noc", label: "NOC / SOC operations" };
  if (["overview", "assets", "infrastructure", "inventory_candidates", "flows", "services", "service_dashboard", "topology", "dashboards"].includes(view)) return { id: "noc", label: "NOC" };
  if (["lifecycle", "audit"].includes(view)) return { id: "identity", label: "Governance" };
  if (["runbooks", "notifications", "notification_routes", "handovers", "maintenance", "oncall_schedules"].includes(view)) return { id: "automation", label: "Response operations" };
  return { id: "infrastructure", label: "Administration" };
}
export const visibleDestinations = (items: Destination[], member?: Membership) => items.filter((item) => item.id !== "retention" || (!!member && ["admin", "auditor"].includes(member.role) && !member.sites?.length));
