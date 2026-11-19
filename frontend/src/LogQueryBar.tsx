import { useId, useRef, useState } from "react";
import type { LogEvent } from "./LogIntelligence";
import { observedLogFields, pageFieldStats } from "./LogExplorerTools";

export function queryTokens(query: string) {
  return (query.match(/"(?:\\.|[^"\\])*"|\b(?:AND|OR|NOT)\b|[A-Za-z_][A-Za-z0-9_.]*(?=:)|[():]|[^\s():"]+|\s+|"/g) || [])
    .map((text) => ({
      text,
      kind: /^(AND|OR|NOT)$/.test(text)
        ? "operator"
        : text.startsWith('"')
          ? "string"
          : /^[():]$/.test(text)
            ? "punctuation"
            : "field",
    }));
}

export function queryCompletions(prefix: string, events: LogEvent[]) {
  const field = prefix.match(/([A-Za-z_][A-Za-z0-9_.]*):([^\s()]*)$/);
  if (field) {
    const name = field[1] === "host" ? "hostname" : field[1].replace(/^structured_fields\./, "structured.");
    const values =
      name === "severity"
        ? ["critical", "error", "warning", "info", "notice", "debug", "unknown"]
        : pageFieldStats(events, name).values.map(([value]) => value);
    return values
      .filter((value) => value.toLowerCase().startsWith(field[2].replace(/^"/, "").toLowerCase()))
      .slice(0, 8)
      .map((value) => `${field[1]}:${JSON.stringify(value)}`);
  }
  const fragment = prefix.match(/[A-Za-z_][A-Za-z0-9_.]*$/)?.[0] || "";
  return [
    ...observedLogFields(events).map((name) => `${name.replace(/^structured\./, "structured_fields.")}:`),
    "AND ",
    "OR ",
    "NOT ",
  ]
    .filter((value) => value.toLowerCase().startsWith(fragment.toLowerCase()))
    .slice(0, 8);
}

export function LogQueryBar({
  query,
  onQuery,
  events,
  filters,
  onRemove,
}: {
  query: string;
  onQuery: (value: string) => void;
  events: LogEvent[];
  filters: Record<string, string>;
  onRemove: (field: string) => void;
}) {
  const id = useId();
  const input = useRef<HTMLTextAreaElement>(null);
  const mirrorRef = useRef<HTMLPreElement>(null);
  const [caret, setCaret] = useState(query.length);
  const [open, setOpen] = useState(false);
  // -1 means no suggestion explicitly highlighted yet so plain Enter will not
  // accidentally clobber typed text; Tab or ArrowDown + Enter accepts explicitly.
  const [active, setActive] = useState(-1);

  const suggestions = queryCompletions(query.slice(0, caret), events);
  const listboxOpen = open && suggestions.length > 0;
  const listboxId = `${id}-suggestions`;

  function complete(value: string) {
    const before = query.slice(0, caret);
    const fragment = before.match(/(?:[A-Za-z_][A-Za-z0-9_.]*:[^\s()]*|[A-Za-z_][A-Za-z0-9_.]*)$/)?.[0] || "";
    const next = before.slice(0, before.length - fragment.length) + value;
    onQuery((next + query.slice(caret)).slice(0, 4096));
    setCaret(next.length);
    setOpen(false);
    setActive(-1);
    requestAnimationFrame(() => {
      input.current?.focus();
      input.current?.setSelectionRange(next.length, next.length);
    });
  }

  return (
    <div className="log-command-bar">
      <div className="log-query-editor" dir="ltr">
        <pre ref={mirrorRef} className="log-query-highlight" aria-hidden="true" dir="ltr">
          {queryTokens(query).map((token, i) => (
            <span key={i} className={`query-${token.kind}`}>{token.text}</span>
          ))}
          {"\n"}
        </pre>
        <textarea
          ref={input}
          role="combobox"
          dir="ltr"
          aria-label="AETHER query"
          rows={2}
          aria-expanded={listboxOpen}
          aria-controls={listboxOpen ? listboxId : undefined}
          aria-autocomplete="list"
          aria-activedescendant={listboxOpen && active >= 0 && suggestions[active] ? `${id}-${active}` : undefined}
          value={query}
          maxLength={4096}
          placeholder="Search all logs, or type field:value · Tab completes · Ctrl+Enter runs"
          spellCheck={false}
          onScroll={(event) => {
            if (mirrorRef.current) {
              mirrorRef.current.scrollTop = event.currentTarget.scrollTop;
              mirrorRef.current.scrollLeft = event.currentTarget.scrollLeft;
            }
          }}
          onChange={(event) => {
            const nextValue = event.target.value;
            const pos = event.target.selectionStart;
            onQuery(nextValue);
            setCaret(pos);
            setActive(-1);
            // Open suggestions when typing an active field/value token.
            const token = nextValue.slice(0, pos).match(/(?:[A-Za-z_][A-Za-z0-9_.]*:[^\s()]*|[A-Za-z_][A-Za-z0-9_.]{1,})$/);
            setOpen(Boolean(token));
          }}
          onSelect={(event) => setCaret(event.currentTarget.selectionStart)}
          onBlur={() => {
            setOpen(false);
            setActive(-1);
          }}
          onKeyDown={(event) => {
            if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
              event.preventDefault();
              setOpen(false);
              setActive(-1);
              event.currentTarget.form?.requestSubmit();
            } else if (event.key === "Escape" && listboxOpen) {
              event.preventDefault();
              event.stopPropagation();
              setOpen(false);
              setActive(-1);
            } else if (event.key === "ArrowDown" && suggestions.length) {
              event.preventDefault();
              setOpen(true);
              setActive((value) => (value + 1) % suggestions.length);
            } else if (event.key === "ArrowUp" && listboxOpen) {
              event.preventDefault();
              setActive((value) => (value <= 0 ? suggestions.length - 1 : value - 1));
            } else if (event.key === "Tab" && listboxOpen && !event.shiftKey) {
              const target = suggestions[active >= 0 ? active : 0];
              if (target) {
                event.preventDefault();
                complete(target);
              }
            } else if (event.key === "Enter" && !event.shiftKey && listboxOpen && active >= 0 && suggestions[active]) {
              event.preventDefault();
              complete(suggestions[active]);
            } else if (event.key === "Enter" && !event.shiftKey && !query.includes("\n")) {
              event.preventDefault();
              setOpen(false);
              setActive(-1);
              event.currentTarget.form?.requestSubmit();
            }
          }}
        />
        {listboxOpen ? (
          <ul id={listboxId} role="listbox" aria-label="Query suggestions" className="query-completions">
            {suggestions.map((value, i) => (
              <li
                role="option"
                aria-selected={active === i}
                id={`${id}-${i}`}
                key={value}
                onMouseDown={(event) => {
                  event.preventDefault();
                  complete(value);
                }}
                onMouseEnter={() => setActive(i)}
              >
                {value}
              </li>
            ))}
          </ul>
        ) : null}
      </div>
      {Object.values(filters).some(Boolean) ? (
        <div className="log-facet-pills" aria-label="Applied field filters">
          {Object.entries(filters)
            .filter(([, value]) => value)
            .map(([field, value]) => (
              <button
                type="button"
                key={field}
                onClick={() => onRemove(field)}
                aria-label={`Remove filter ${field}: ${value}`}
              >
                <span>
                  {field}: <strong>{value}</strong>
                </span>
                <span aria-hidden="true">×</span>
              </button>
            ))}
        </div>
      ) : null}
    </div>
  );
}
