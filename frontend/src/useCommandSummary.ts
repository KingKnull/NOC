import { useEffect, useState } from "react";
import { APIError, request } from "./api";
import type { CommandSummary } from "./CommandCenter";
import { commandSummaryValid } from "./commandSummary";

export function useCommandSummary(base: string, authorityKey: string, refreshKey: string, sites?: string[]) {
  const identity = JSON.stringify([base, authorityKey, sites || null]);
  const [loaded, setLoaded] = useState<{ identity: string; data: CommandSummary } | null>(null);
  const [failure, setFailure] = useState<{ identity: string; message: string } | null>(null);
  const [pending, setPending] = useState("");
  const [cycle, setCycle] = useState(0);
  const [now, setNow] = useState(Date.now());
  const [available, setAvailable] = useState(() => navigator.onLine && document.visibilityState !== "hidden");
  useEffect(() => {
    const changed = () => setAvailable(navigator.onLine && document.visibilityState !== "hidden");
    window.addEventListener("online", changed); window.addEventListener("offline", changed); document.addEventListener("visibilitychange", changed);
    return () => { window.removeEventListener("online", changed); window.removeEventListener("offline", changed); document.removeEventListener("visibilitychange", changed); };
  }, []);
  useEffect(() => {
    if (!available) return;
    const timer = setInterval(() => setCycle(old => old + 1), 30_000);
    const clock = setInterval(() => setNow(Date.now()), 15_000);
    setNow(Date.now());
    return () => { clearInterval(timer); clearInterval(clock); };
  }, [identity, available]);
  useEffect(() => {
    if (!available) return;
    const abort = new AbortController(); setFailure(null); setPending(identity);
    request<CommandSummary>(`${base}/command-center`, { signal: abort.signal }).then(data => {
      if (abort.signal.aborted) return;
      if (!commandSummaryValid(data, base.split("/").at(-1) || "", sites)) throw new Error("The returned priorities do not match this workspace and site scope, or contain malformed evidence.");
      setLoaded({ identity, data });
    }).catch((cause: Error) => {
      if (abort.signal.aborted) return;
      setLoaded(null);
      const message = cause instanceof APIError && cause.status === 401 ? "Your session expired. Sign in again to read current priorities." : cause instanceof APIError && [403, 404].includes(cause.status) ? "Current workspace or site access could not be confirmed. Refresh your access." : cause.message;
      setFailure({ identity, message });
    }).finally(() => { if (!abort.signal.aborted) setPending(""); });
    return () => abort.abort();
  }, [identity, base, refreshKey, cycle, available]);
  return { data: loaded?.identity === identity ? loaded.data : null, error: failure?.identity === identity ? failure.message : "", refreshing: available && pending === identity, paused: !available, now, retry: () => setCycle(old => old + 1) };
}
