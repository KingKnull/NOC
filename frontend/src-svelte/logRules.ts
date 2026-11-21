import registryJSON from "../../backend/internal/logintel/attack_mappings.json";

export type LogRule = {
  id: string; version: number; state: string; name?: string; site: string;
  created_by?: string; catalogue_id?: string; definition_sha256?: string;
  last_test_sha256?: string; last_test_state?: string;
  definition?: Record<string, unknown>;
};
export type RulePage = { items: LogRule[]; next_cursor: string };
type Technique = { id: string; name: string; tactics: string[]; url: string };
type Mapping = { status: string; note: string; technique_ids: string[] };
const registry = registryJSON as {
  version: string; source_commit: string;
  techniques: Record<string, Technique>; rules: Record<string, Mapping>;
};
const states = new Set(["draft", "testing", "enabled", "disabled", "archived"]);

export function parseRulePage(value: unknown): RulePage {
  if (!value || typeof value !== "object") throw new Error("The rule API returned malformed metadata.");
  const page = value as Record<string, unknown>;
  if (!Array.isArray(page.items) || page.items.length > 100 || typeof page.next_cursor !== "string") {
    throw new Error("The rule API returned malformed pagination.");
  }
  for (const item of page.items) {
    const row = item as Record<string, unknown> | null;
    if (!row || typeof row !== "object" || typeof row.id !== "string" || !row.id ||
        !Number.isSafeInteger(row.version) || Number(row.version) < 1 ||
        typeof row.state !== "string" || !states.has(row.state) || typeof row.site !== "string") {
      throw new Error("The rule API returned a malformed rule revision.");
    }
  }
  return page as RulePage;
}

export async function readRulePages(read: (cursor: string) => Promise<unknown>) {
  const rows: LogRule[] = [], cursors = new Set<string>(), ids = new Set<string>();
  let cursor = "";
  for (let pageNumber = 0; pageNumber < 10; pageNumber++) {
    const page = parseRulePage(await read(cursor));
    for (const row of page.items) {
      if (ids.has(row.id)) throw new Error("Rule pagination repeated a revision. Refresh the rule list.");
      ids.add(row.id); rows.push(row);
    }
    if (!page.next_cursor) return { rows, complete: true };
    if (cursors.has(page.next_cursor)) throw new Error("Rule pagination did not advance.");
    cursors.add(page.next_cursor); cursor = page.next_cursor;
  }
  return { rows, complete: false };
}

export function ruleEnableBlocker(row: LogRule, actorID: string): string {
  if (row.state === "enabled") return "This rule is already enabled.";
  if (row.state === "archived") return "Archived rules cannot be enabled.";
  if (!["testing", "disabled"].includes(row.state) || row.last_test_state !== "complete" ||
      typeof row.definition_sha256 !== "string" || !row.definition_sha256 ||
      row.last_test_sha256 !== row.definition_sha256) {
    return "Run a complete historical test of this rule revision before enabling.";
  }
  if (!actorID || !row.created_by || row.created_by === actorID) {
    return "A different authorized administrator or lead must enable this rule.";
  }
  return "";
}

export function catalogueAttackReference(catalogueID: string) {
  if (!Object.hasOwn(registry.rules, catalogueID)) return null;
  const mapping = registry.rules[catalogueID];
  return { ...mapping, version: registry.version, source_commit: registry.source_commit,
    techniques: mapping.technique_ids.map(id => registry.techniques[id]) };
}

export function techniqueURL(id: string): string {
  return /^T\d{4}(\.\d{3})?$/.test(id) ? `https://attack.mitre.org/techniques/${id.replace(".", "/")}` : "";
}

export function historicalTestBounds(from: string, to: string) {
  const start = new Date(from), end = new Date(to);
  const duration = end.getTime() - start.getTime();
  if (!Number.isFinite(duration) || duration <= 0 || duration > 86_400_000) {
    throw new Error("Historical tests require a positive interval of at most 24 hours.");
  }
  return { from: start.toISOString(), to: end.toISOString() };
}

export function ruleActionHeaders(csrf: string, version: number, key: string): Record<string, string> {
  if (!csrf || !Number.isSafeInteger(version) || version < 1 || !key) throw new Error("Refresh the current session and rule revision.");
  return { "Content-Type": "application/json", "X-CSRF-Token": csrf, "If-Match": String(version), "Idempotency-Key": key };
}
