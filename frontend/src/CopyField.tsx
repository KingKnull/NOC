import { useEffect, useRef, useState, type ReactNode } from "react";
import { copyText } from "./api";
import { Icon } from "./icons";

/** A visible value remains selectable even when browser clipboard access fails. */
export function CopyField({ value, label, children }: { value: string; label: string; children?: ReactNode }) {
  const [status, setStatus] = useState(""), [pending, setPending] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; if (timer.current) clearTimeout(timer.current); }; }, []);
  async function copy() {
    if (pending) return;
    setPending(true);
    const copied = await copyText(value);
    if (!mounted.current) return;
    setPending(false);
    setStatus(copied ? `${label} copied` : "Clipboard unavailable. Select and copy the displayed value.");
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => { if (mounted.current) setStatus(""); }, 3000);
  }
  return <span className="copy-field">
    {children || <bdi className="technical-value" dir="ltr">{value}</bdi>}
    <button type="button" className="icon-button copy-field-button" aria-label={`Copy ${label}`} title={`Copy ${label}`} disabled={pending} onClick={() => void copy()}><Icon name={status.endsWith(" copied") ? "check" : "copy"} width="12" height="12" /></button>
    <span role="status" className={status && !status.endsWith(" copied") ? "copy-field-error" : "sr-only"}>{status}</span>
  </span>;
}
