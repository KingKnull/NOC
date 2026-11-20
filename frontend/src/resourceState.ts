// NOC-12: an explicit read state for a resource that is loaded separately from
// the workspace snapshot (platform health, audit trail, quarantine backlog).
//
// The defect these replace was structural, not cosmetic: a failure left the
// resource's value at `null`, which the views could not tell apart from "still
// reading". The panel then said "Reading platform state" forever, and nothing
// said the read had finished and failed. A dismissed shared banner made it
// unrecoverable.
//
// Each resource now reports one of four states, and only one of them may claim
// there is nothing to show.

export type ResourceState<T> =
  | { status: "loading" }
  | { status: "ready"; value: T }
  | { status: "failed"; message: string };

export const loading = <T>(): ResourceState<T> => ({ status: "loading" });
export const ready = <T>(value: T): ResourceState<T> => ({ status: "ready", value });
export const failed = <T>(message: string): ResourceState<T> => ({ status: "failed", message });

// What a surface is allowed to say. "empty" requires a completed, successful
// read: absence of evidence is never inferred from a failure or a pending read.
export type ResourceClaim = "reading" | "failed" | "empty" | "loaded";

export function resourceClaim<T>(state: ResourceState<T>, isEmpty: (value: T) => boolean): ResourceClaim {
  if (state.status === "loading") return "reading";
  if (state.status === "failed") return "failed";
  return isEmpty(state.value) ? "empty" : "loaded";
}

// A terminal failure must survive an unrelated success elsewhere. The snapshot
// reload clears the shared banner; it must not make a failed audit read look as
// though it succeeded. A failure keeps its original reason, and a later pending
// read does not erase it - only a successful retry does.
export function retainFailure<T>(state: ResourceState<T>, message: string): ResourceState<T> {
  if (state.status === "ready") return state;
  if (state.status === "failed") return state;
  return failed(message);
}

export function errorMessage(cause: unknown): string {
  const message = cause && typeof cause === "object" && "message" in cause ? (cause as { message?: unknown }).message : undefined;
  return typeof message === "string" && message !== "" ? message : "The request could not be completed.";
}
