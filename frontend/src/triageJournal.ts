import type { TriageAttempt } from "./BulkAlertTriage";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const limit = 16_384;
export const triageStorageKey = (actor: string, workspace: string, authority: string) =>
  `aether-atlas:pending-triage:v1:${encodeURIComponent(actor)}:${encodeURIComponent(workspace)}:${encodeURIComponent(authority)}`;
type Scope = { actor: string; workspace: string; authority: string };
type BrowserStore = Pick<Storage, "getItem" | "setItem" | "removeItem">;

function object(value: unknown, fields: string[]): Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("Invalid pending batch.");
  const record = value as Record<string, unknown>;
  if (Object.keys(record).length !== fields.length || fields.some((key) => !Object.hasOwn(record, key))) throw new Error("Invalid pending batch fields.");
  return record;
}

// Browser storage is untrusted. Reconstruct an exact, bounded request; never
// load credentials, extra mutation fields, record bodies or another scope.
export function parseTriageJournal(raw: string | null, scope: Scope): TriageAttempt | null {
  if (raw === null) return null;
  if (raw.length > limit) throw new Error("Pending batch exceeds its limit.");
  const envelope = object(JSON.parse(raw), ["schema", "actor", "workspace", "authority", "attempt"]);
  if (envelope.schema !== 1 || envelope.actor !== scope.actor || envelope.workspace !== scope.workspace || envelope.authority !== scope.authority) throw new Error("Pending batch scope changed.");
  const attempt = object(envelope.attempt, ["key", "body"]);
  if (typeof attempt.key !== "string" || !/^[\x21-\x7e]{1,128}$/.test(attempt.key)) throw new Error("Invalid batch identity.");
  const candidate = attempt.body as Record<string, unknown>;
  const body = object(candidate, candidate?.operation === "assign-owner" ? ["operation", "items", "reason", "owner_id"] : ["operation", "items", "reason"]);
  if (body.operation !== "acknowledge" && body.operation !== "assign-owner") throw new Error("Invalid response action.");
  if (typeof body.reason !== "string" || !body.reason.trim() || new TextEncoder().encode(body.reason).length > 4000 || body.reason.includes("\0")) throw new Error("Invalid response reason.");
  if (body.operation === "assign-owner" && (typeof body.owner_id !== "string" || !uuid.test(body.owner_id))) throw new Error("Invalid response owner.");
  if (!Array.isArray(body.items) || body.items.length < 1 || body.items.length > 50) throw new Error("Invalid batch size.");
  const seen = new Set<string>();
  const items = body.items.map((value: unknown) => {
    const row = object(value, ["id", "version"]);
    if (typeof row.id !== "string" || !uuid.test(row.id) || seen.has(row.id) || !Number.isSafeInteger(row.version) || (row.version as number) < 1) throw new Error("Invalid selected alert version.");
    seen.add(row.id);
    return { id: row.id, version: row.version as number };
  });
  return { key: attempt.key, body: { operation: body.operation, reason: body.reason, items, ...(body.operation === "assign-owner" ? { owner_id: body.owner_id as string } : {}) } };
}

export class TriageJournal {
  attempt: TriageAttempt | null = null;
  error = "";
  private observed: string | null = null;
  readonly key: string;
  constructor(private scope: Scope, private storage: () => BrowserStore) {
    this.key = triageStorageKey(scope.actor, scope.workspace, scope.authority);
    this.reload();
  }
  reload() {
    try {
      const raw = this.storage().getItem(this.key);
      this.observed = raw;
      const attempt = parseTriageJournal(raw, this.scope);
      this.observed = raw; this.attempt = attempt; this.error = "";
    } catch {
      this.error = "Pending batch recovery is unavailable. No new batch will be sent until this tab's storage can be checked.";
    }
  }
  write(attempt: TriageAttempt | null): boolean {
    if (this.error) return false;
    try {
      const storage = this.storage();
      if (storage.getItem(this.key) !== this.observed) throw new Error("Pending batch changed.");
      const raw = attempt ? JSON.stringify({ schema: 1, ...this.scope, attempt }) : null;
      const validated = parseTriageJournal(raw, this.scope);
      if (raw === null) storage.removeItem(this.key); else storage.setItem(this.key, raw);
      if (storage.getItem(this.key) !== raw) throw new Error("Pending batch write was not retained.");
      this.observed = raw; this.attempt = validated;
      return true;
    } catch {
      this.error = "Pending batch storage could not be updated. Check storage and recover the retained batch before sending another.";
      return false;
    }
  }
  forget(): boolean {
    try {
      const storage = this.storage();
      if (storage.getItem(this.key) !== this.observed) throw new Error("Pending batch changed.");
      storage.removeItem(this.key);
      if (storage.getItem(this.key) !== null) throw new Error("Pending batch was not removed.");
      this.observed = null; this.attempt = null; this.error = "";
      return true;
    } catch {
      this.error = "Pending batch could not be released. Check this tab's storage before sending another batch.";
      return false;
    }
  }
}
