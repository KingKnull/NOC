import { useId, useRef, useState } from "react";
import type { LogEvent } from "./LogIntelligence";
import { observedLogFields, pageFieldStats } from "./LogExplorerTools";

export function queryTokens(query: string) {
  return (query.match(/"(?:\\.|[^"\\])*"|\b(?:AND|OR|NOT)\b|[A-Za-z_][A-Za-z0-9_.]*(?=:)|[():]|[^\s():"]+|\s+|"/g) || [])
    .map(text => ({ text, kind: /^(AND|OR|NOT)$/.test(text) ? "operator" : text.startsWith('"') ? "string" : /^[():]$/.test(text) ? "punctuation" : "field" }));
}

export function queryCompletions(prefix: string, events: LogEvent[]) {
  const field = prefix.match(/([A-Za-z_][A-Za-z0-9_.]*):([^\s()]*)$/);
  if (field) {
    const name = field[1] === "host" ? "hostname" : field[1].replace(/^structured_fields\./, "structured.");
    const values = name === "severity" ? ["critical", "error", "warning", "info", "notice", "debug", "unknown"] : pageFieldStats(events, name).values.map(([value]) => value);
    return values.filter(value => value.toLowerCase().startsWith(field[2].replace(/^"/, "").toLowerCase())).slice(0, 8).map(value => `${field[1]}:${JSON.stringify(value)}`);
  }
  const fragment = prefix.match(/[A-Za-z_][A-Za-z0-9_.]*$/)?.[0] || "";
  return [...observedLogFields(events).map(field => `${field.replace(/^structured\./, "structured_fields.")}:`), "AND ", "OR ", "NOT "]
    .filter(value => value.toLowerCase().startsWith(fragment.toLowerCase())).slice(0, 8);
}

export function LogQueryBar({ query, onQuery, events, filters, onRemove }: {
  query: string; onQuery: (value: string) => void; events: LogEvent[];
  filters: Record<string, string>; onRemove: (field: string) => void;
}) {
  const id = useId(), input = useRef<HTMLTextAreaElement>(null);
  const [caret, setCaret] = useState(query.length), [open, setOpen] = useState(false), [active, setActive] = useState(0);
  const suggestions = queryCompletions(query.slice(0, caret), events);
  function complete(value: string) {
    const before = query.slice(0, caret), fragment = before.match(/(?:[A-Za-z_][A-Za-z0-9_.]*:[^\s()]*|[A-Za-z_][A-Za-z0-9_.]*)$/)?.[0] || "";
    const next = before.slice(0, before.length - fragment.length) + value;
    onQuery((next + query.slice(caret)).slice(0, 4096)); setCaret(next.length); setOpen(false);
    requestAnimationFrame(() => { input.current?.focus(); input.current?.setSelectionRange(next.length, next.length); });
  }
  return <div className="log-command-bar">
    <div className="log-query-editor"><pre className="log-query-highlight" aria-hidden="true">{queryTokens(query).map((token, i) => <span key={i} className={`query-${token.kind}`}>{token.text}</span>)}{"\n"}</pre>
      <textarea ref={input} aria-label="AETHER query" rows={2} aria-controls={open && suggestions.length ? `${id}-suggestions` : undefined} aria-autocomplete="list" aria-activedescendant={open && suggestions[active] ? `${id}-${active}` : undefined}
        value={query} maxLength={4096} placeholder="Search all logs, or type a field: · Ctrl+Enter to run" spellCheck={false}
        onScroll={event => { const mirror = event.currentTarget.previousElementSibling as HTMLElement; mirror.scrollTop = event.currentTarget.scrollTop; mirror.scrollLeft = event.currentTarget.scrollLeft; }}
        onChange={event => { onQuery(event.target.value); setCaret(event.target.selectionStart); setActive(0); setOpen(true); }}
        onSelect={event => setCaret(event.currentTarget.selectionStart)} onBlur={() => setOpen(false)}
        onKeyDown={event => {
          if ((event.ctrlKey || event.metaKey) && event.key === "Enter") { event.preventDefault(); setOpen(false); event.currentTarget.form?.requestSubmit(); }
          else if (event.key === "Escape") setOpen(false);
          else if (event.key === "ArrowDown" && suggestions.length) { event.preventDefault(); setOpen(true); setActive(value => (value + 1) % suggestions.length); }
          else if (event.key === "ArrowUp" && open) { event.preventDefault(); setActive(value => (value + suggestions.length - 1) % suggestions.length); }
          else if (event.key === "Enter" && open && suggestions[active]) { event.preventDefault(); complete(suggestions[active]); }
        }} />
      {open && !!suggestions.length && <ul id={`${id}-suggestions`} role="listbox" aria-label="Query suggestions" className="query-completions">{suggestions.map((value, i) => <li role="option" aria-selected={active === i} id={`${id}-${i}`} key={value}><button type="button" onMouseDown={event => event.preventDefault()} onClick={() => complete(value)}>{value}</button></li>)}</ul>}
    </div>
    {!!Object.keys(filters).length && <div className="log-facet-pills" aria-label="Applied field filters">{Object.entries(filters).filter(([, value]) => value).map(([field, value]) => <button type="button" key={field} onClick={() => onRemove(field)} aria-label={`Remove filter ${field}: ${value}`}><span>{field}: <strong>{value}</strong></span><span aria-hidden="true">×</span></button>)}</div>}
  </div>;
}
