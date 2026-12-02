import type { Entity } from "./api";

export type EntityPage<T extends Entity = Entity> = { items: T[]; next_cursor: string };

export function parseEntityPage<T extends Entity = Entity>(value: unknown, limit = 100, cursor = ""): EntityPage<T> {
  const invalid = () => new Error("The server page is malformed or its continuation did not advance.");
  if (!value || typeof value !== "object" || Array.isArray(value)) throw invalid();
  const page = value as Record<string, unknown>;
  if (!Array.isArray(page.items) || page.items.length > limit) throw invalid();
  const ids = new Set<string>();
  for (const item of page.items) {
    if (!item || typeof item !== "object" || Array.isArray(item) || typeof item.id !== "string" || !item.id || item.id.length > 256 || ids.has(item.id)) throw invalid();
    ids.add(item.id);
  }
  const next = page.next_cursor === undefined ? "" : page.next_cursor;
  if (typeof next !== "string" || next.length > 4096 || (next !== "" && next === cursor)) throw invalid();
  return { items: page.items as T[], next_cursor: next };
}
