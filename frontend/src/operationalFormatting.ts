// Presentation only. Exact samples/counters stay available in evidence views.
const precision: Record<string, number> = {
  percent: 1, milliseconds: 1, ms: 1, seconds: 3, s: 3,
  bytes: 0, count: 0, ticks: 0,
};
const fixed = new Map<number, Intl.NumberFormat>();
const significant = new Intl.NumberFormat("en-US", { maximumSignificantDigits: 6 });

export function metricNumber(value: number, unit = "unspecified"): string {
  if (!Number.isFinite(value)) return "Unrepresentable";
  const digits = precision[unit];
  if (digits === undefined) return significant.format(value);
  let formatter = fixed.get(digits);
  if (!formatter) {
    formatter = new Intl.NumberFormat("en-US", { minimumFractionDigits: digits, maximumFractionDigits: digits });
    fixed.set(digits, formatter);
  }
  // Do not imply zero for a measured small nonzero value. Exact raw evidence
  // remains available; small/huge magnitudes use bounded scientific notation.
  if (value !== 0 && (Math.abs(value) < 10 ** -digits || Math.abs(value) >= 1e12)) return value.toExponential(2);
  return formatter.format(Object.is(value, -0) ? 0 : value);
}

export function operationalTimestamp(input?: string, full = false): string {
  if (!input) return "Not observed";
  const date = new Date(input);
  if (!Number.isFinite(date.getTime())) return "Unknown";
  const iso = date.toISOString();
  return full ? `${iso.slice(0, 10)} ${iso.slice(11, 19)} UTC` : `${iso.slice(11, 16)} UTC`;
}
