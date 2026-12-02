export type Membership = { id: string; name: string; role: string; sites: string[] | null; state: string };
export type User = { id: string; name: string; username: string; csrf_token: string; workspaces: Membership[] };
export type AuthConfig = { mode: string; development: boolean; training_data: boolean; version: string; login_url: string };
export type Entity = { id: string; version: number; created_at?: string; updated_at?: string; name?: string; summary?: string; state?: string; severity?: string; site?: string; owner?: string; service?: string; type?: string; ip?: string; source_id?: string; asset_id?: string; observed_at?: string; last_seen?: string; freshness?: string; acknowledged?: boolean; [key: string]: unknown };
export type Snapshot = { workspace_id: string; workspace_name?: string; workspace_state: string; workspace_version: number; cursor?: string; server_time: string; counts: Record<string, number>; [key: string]: unknown };

export class APIError extends Error { constructor(message: string, public status: number) { super(message); } }

export async function request<T>(path: string, init: Omit<RequestInit, "body"> & { body?: unknown; csrf?: string; version?: number; idempotencyKey?: string } = {}): Promise<T> {
  const { csrf, version, idempotencyKey, ...fetchInit } = init;
  const headers = new Headers(fetchInit.headers);
  headers.set("Accept", "application/json");
  if (csrf) headers.set("X-CSRF-Token", csrf);
  if (version !== undefined) headers.set("If-Match", String(version));
  if (idempotencyKey) headers.set("Idempotency-Key", idempotencyKey);
  let body = fetchInit.body;
  if (body && typeof body !== "string") { headers.set("Content-Type", "application/json"); body = JSON.stringify(body); }
  const response = await fetch(path, { ...fetchInit, headers, body: body as BodyInit | null | undefined, credentials: "same-origin" });
  const text = await response.text();
  let value: unknown = null;
  try { value = text ? JSON.parse(text) : null; } catch { value = text; }
  if (!response.ok) {
    if (response.status === 401 && typeof window !== "undefined" && path !== "/auth/login") {
      window.dispatchEvent(new Event("atlas:session-expired"));
    }
    const message = typeof value === "object" && value && "message" in value ? String((value as { message: unknown }).message) : `Request failed (${response.status})`;
    throw new APIError(message, response.status);
  }
  return value as T;
}

export function formatTime(value?: string): string {
  if (!value) return "Not recorded";
  const time = Date.parse(value);
  return Number.isFinite(time) ? new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(time) : value;
}

export function label(value: unknown): string { return typeof value === "string" && value.trim() ? value : "Not recorded"; }
