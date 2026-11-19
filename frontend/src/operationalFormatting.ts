// Presentation helpers only. Exact samples, raw byte counts, and ISO-8601 UTC
// timestamps remain preserved in evidence records, tables, and tooltips.

export type TimezoneMode = "utc" | "local";

const precision: Record<string, number> = {
  percent: 1,
  milliseconds: 1,
  ms: 1,
  seconds: 3,
  s: 3,
  bytes: 0,
  bytes_per_second: 1,
  per_second: 2,
  count: 0,
  ticks: 0,
};

const fixedCache = new Map<string, Intl.NumberFormat>();
const sigCache = new Map<string, Intl.NumberFormat>();
let timezoneMode: TimezoneMode = "utc";

function activeNumberLocale(): string {
  if (typeof document !== "undefined" && document.documentElement?.lang) {
    const lang = document.documentElement.lang.trim();
    if (lang && !lang.toLowerCase().startsWith("en")) {
      try {
        new Intl.NumberFormat(lang);
        return lang;
      } catch {
        return "en-US";
      }
    }
  }
  return "en-US";
}

export function setOperationalTimezoneMode(mode: TimezoneMode): void {
  timezoneMode = mode === "local" ? "local" : "utc";
}

export function getOperationalTimezoneMode(): TimezoneMode {
  return timezoneMode;
}

export function metricNumber(value: number, unit = "unspecified"): string {
  if (!Number.isFinite(value)) return "Unrepresentable";
  const locale = activeNumberLocale();
  const digits = precision[unit];
  if (digits === undefined) {
    let sig = sigCache.get(locale);
    if (!sig) {
      sig = new Intl.NumberFormat(locale, { maximumSignificantDigits: 6 });
      sigCache.set(locale, sig);
    }
    return sig.format(Object.is(value, -0) ? 0 : value);
  }
  const cacheKey = `${locale}:${digits}`;
  let formatter = fixedCache.get(cacheKey);
  if (!formatter) {
    formatter = new Intl.NumberFormat(locale, {
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
    });
    fixedCache.set(cacheKey, formatter);
  }
  // Do not imply zero for a measured small nonzero value. Exact raw evidence
  // remains available; small/huge magnitudes use bounded scientific notation.
  if (value !== 0 && (Math.abs(value) < 10 ** -digits || Math.abs(value) >= 1e12)) {
    return value.toExponential(2);
  }
  return formatter.format(Object.is(value, -0) ? 0 : value);
}

const BYTE_UNITS = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"] as const;

export function formatBytes(value: number): string {
  if (!Number.isFinite(value)) return "Unrepresentable";
  const normalized = Object.is(value, -0) ? 0 : value;
  const abs = Math.abs(normalized);
  if (abs === 0) return "0 B";
  if (abs < 1) return `${normalized.toExponential(2)} B`;
  if (abs < 1024) return `${metricNumber(normalized, "bytes")} B`;
  const maxIndex = BYTE_UNITS.length - 1;
  const exponent = Math.min(Math.floor(Math.log(abs) / Math.log(1024)), maxIndex);
  const scaled = normalized / 1024 ** exponent;
  if (Math.abs(scaled) >= 1e6) return `${normalized.toExponential(2)} B`;
  const digits = Math.abs(scaled) >= 100 ? 0 : Math.abs(scaled) >= 10 ? 1 : 2;
  const locale = activeNumberLocale();
  const key = `${locale}:${digits}`;
  let formatter = fixedCache.get(key);
  if (!formatter) {
    formatter = new Intl.NumberFormat(locale, {
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
    });
    fixedCache.set(key, formatter);
  }
  return `${formatter.format(scaled)} ${BYTE_UNITS[exponent]}`;
}

export function formatMetricDisplay(value: number, unit = "unspecified"): string {
  if (!Number.isFinite(value)) return "Unrepresentable";
  if (unit === "bytes") return formatBytes(value);
  if (unit === "bytes_per_second") return `${formatBytes(value)}/s`;
  if (unit === "per_second") return `${metricNumber(value, "per_second")}/s`;
  if (unit === "percent") return `${metricNumber(value, "percent")}%`;
  if (unit === "ms" || unit === "milliseconds") return `${metricNumber(value, unit)} ms`;
  if (unit === "s" || unit === "seconds") return `${metricNumber(value, unit)} s`;
  const base = metricNumber(value, unit);
  return unit && unit !== "unspecified" ? `${base} ${unit}` : base;
}

function formatOffset(offsetMinutesEast: number): string {
  if (offsetMinutesEast === 0) return "UTC";
  const sign = offsetMinutesEast >= 0 ? "+" : "-";
  const abs = Math.abs(offsetMinutesEast);
  const hh = String(Math.floor(abs / 60)).padStart(2, "0");
  const mm = String(abs % 60).padStart(2, "0");
  return `UTC${sign}${hh}:${mm}`;
}

function pad2(n: number): string {
  return String(n).padStart(2, "0");
}

export function operationalTimestamp(input?: string, full = false, mode: TimezoneMode = timezoneMode): string {
  if (!input) return "Not observed";
  const date = new Date(input);
  if (!Number.isFinite(date.getTime())) return "Unknown";
  const iso = date.toISOString();
  if (mode !== "local") {
    return full ? `${iso.slice(0, 10)} ${iso.slice(11, 19)} UTC` : `${iso.slice(11, 16)} UTC`;
  }
  const offsetEast = -date.getTimezoneOffset();
  const offset = formatOffset(offsetEast);
  const y = date.getFullYear();
  const mo = pad2(date.getMonth() + 1);
  const d = pad2(date.getDate());
  const h = pad2(date.getHours());
  const mi = pad2(date.getMinutes());
  const s = pad2(date.getSeconds());
  if (offsetEast === 0) {
    return full ? `${iso.slice(0, 10)} ${iso.slice(11, 19)} UTC` : `${iso.slice(11, 16)} UTC`;
  }
  return full
    ? `${y}-${mo}-${d} ${h}:${mi}:${s} ${offset} (${iso.slice(11, 16)} UTC)`
    : `${h}:${mi} ${offset}`;
}

// Chart time-axis label: includes calendar date whenever range spans >= 6h or crosses midnight.
export function axisTimestamp(input: string, rangeStartIso?: string, rangeEndIso?: string): string {
  const date = new Date(input);
  if (!Number.isFinite(date.getTime())) return "Unknown";
  const start = rangeStartIso ? new Date(rangeStartIso) : undefined;
  const end = rangeEndIso ? new Date(rangeEndIso) : undefined;
  const spansMultipleDays = Boolean(
    start && end && Number.isFinite(start.getTime()) && Number.isFinite(end.getTime()) &&
      (end.getTime() - start.getTime() >= 6 * 3_600_000 ||
        start.toISOString().slice(0, 10) !== end.toISOString().slice(0, 10)),
  );
  if (!spansMultipleDays) return operationalTimestamp(input, false);
  const iso = date.toISOString();
  if (timezoneMode === "local" && date.getTimezoneOffset() !== 0) {
    const offset = formatOffset(-date.getTimezoneOffset());
    return `${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())} ${offset}`;
  }
  return `${iso.slice(5, 10)} ${iso.slice(11, 16)} UTC`;
}

// Converts ISO-8601 UTC string into value suitable for <input type="datetime-local"> (UTC).
export function isoToUtcDateTimeLocal(iso: string): string {
  const parsed = new Date(iso);
  if (!Number.isFinite(parsed.getTime())) return "";
  return parsed.toISOString().slice(0, 16);
}

// Converts <input type="datetime-local"> (treated as UTC) or ISO string to canonical ISO-8601 Z.
export function utcDateTimeLocalToIso(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  const candidate = /(?:Z|[+-]\d{2}:\d{2})$/i.test(trimmed)
    ? trimmed
    : /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(trimmed)
      ? `${trimmed}:00Z`
      : /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?$/.test(trimmed)
        ? `${trimmed}Z`
        : trimmed;
  const parsed = new Date(candidate);
  return Number.isFinite(parsed.getTime()) ? parsed.toISOString() : "";
}
