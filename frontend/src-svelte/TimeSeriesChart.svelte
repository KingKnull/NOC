<script lang="ts">
  import type { ChartPoint, TelemetrySeries } from "./charts";

  interface Props {
    series: TelemetrySeries[];
    title?: string;
    emptyTitle?: string;
    emptyDetail?: string;
  }

  let {
    series,
    title = "Telemetry series",
    emptyTitle = "No valid numeric points in this window",
    emptyDetail = "Missing or non-numeric samples are left blank rather than interpolated or set to zero.",
  }: Props = $props();

  const width = 760;
  const height = 220;
  const padLeft = 56;
  const padRight = 18;
  const padTop = 18;
  const padBottom = 34;

  const palette = [
    "var(--color-telemetry, #1f6feb)",
    "var(--color-analytics, #8250df)",
    "#1a7f37",
    "#bc4c00",
    "#9a6700",
  ];

  let hovered = $state<{ seriesLabel: string; point: ChartPoint } | null>(null);

  let bounds = $derived.by(() => {
    const allPts = series.flatMap((s) => s.segments.flat());
    if (!allPts.length) return null;
    const minTs = Math.min(...allPts.map((p) => p.tsMs));
    const maxTs = Math.max(...allPts.map((p) => p.tsMs));
    let minVal = Math.min(...allPts.map((p) => p.value));
    let maxVal = Math.max(...allPts.map((p) => p.value));
    if (minVal === maxVal) {
      minVal -= 1;
      maxVal += 1;
    }
    const tsSpan = Math.max(1, maxTs - minTs);
    const valSpan = Math.max(1e-9, maxVal - minVal);
    return { minTs, maxTs, tsSpan, minVal, maxVal, valSpan };
  });

  function mapX(tsMs: number, minTs: number, tsSpan: number): number {
    const plotW = width - padLeft - padRight;
    return padLeft + ((tsMs - minTs) / tsSpan) * plotW;
  }

  function mapY(value: number, minVal: number, valSpan: number): number {
    const plotH = height - padTop - padBottom;
    return padTop + plotH - ((value - minVal) / valSpan) * plotH;
  }

  function segmentPath(points: ChartPoint[], b: NonNullable<typeof bounds>): string {
    return points
      .map((pt, i) => `${i === 0 ? "M" : "L"}${mapX(pt.tsMs, b.minTs, b.tsSpan).toFixed(1)},${mapY(pt.value, b.minVal, b.valSpan).toFixed(1)}`)
      .join(" ");
  }

  function fmtNum(v: number): string {
    if (!Number.isFinite(v)) return "—";
    if (Math.abs(v) >= 1000) return v.toFixed(0);
    if (Math.abs(v) >= 10) return v.toFixed(1);
    return v.toFixed(2);
  }
</script>

{#if !series.length || !bounds}
  <div class="empty">
    <strong>{emptyTitle}</strong>
    <p>{emptyDetail}</p>
  </div>
{:else}
  <div class="chart-card">
    <div class="chart-header">
      <div class="chart-legend" aria-label="Series legend">
        {#each series as item, idx (item.id)}
          {@const latestSeg = item.segments[item.segments.length - 1]}
          {@const latestPt = latestSeg?.[latestSeg.length - 1] || null}
          <button
            type="button"
            class="legend-item"
            onclick={() => { if (latestPt) hovered = { seriesLabel: item.label, point: latestPt }; }}
            onfocus={() => { if (latestPt) hovered = { seriesLabel: item.label, point: latestPt }; }}
          >
            <span class="swatch" style:background={palette[idx % palette.length]}></span>
            <span>{item.label}</span>
            <small>min {fmtNum(item.min)} · max {fmtNum(item.max)}{item.gapCount ? ` · ${item.gapCount} gap${item.gapCount === 1 ? "" : "s"}` : ""}</small>
          </button>
        {/each}
      </div>
      {#if hovered}
        <output class="chart-readout" aria-live="polite">
          <strong>{hovered.seriesLabel}</strong> · {hovered.point.label} · <b>{fmtNum(hovered.point.value)}</b>
        </output>
      {/if}
    </div>

    <svg class="ts-svg" viewBox={`0 0 ${width} ${height}`} role="img" aria-label={title}>
      <title>{title}</title>
      {#each [0, 0.5, 1] as frac}
        {@const y = padTop + (height - padTop - padBottom) * frac}
        {@const val = bounds.maxVal - frac * bounds.valSpan}
        <line x1={padLeft} y1={y} x2={width - padRight} y2={y} class="grid-line" />
        <text x={padLeft - 8} y={y + 4} text-anchor="end" class="axis-label">{fmtNum(val)}</text>
      {/each}

      <text x={padLeft} y={height - 10} text-anchor="start" class="axis-label">{new Date(bounds.minTs).toISOString().slice(11, 19)}Z</text>
      <text x={width - padRight} y={height - 10} text-anchor="end" class="axis-label">{new Date(bounds.maxTs).toISOString().slice(11, 19)}Z</text>

      {#each series as item, idx (item.id)}
        {@const color = palette[idx % palette.length]}
        {#each item.segments as seg, sIdx (sIdx)}
          {#if seg.length > 1}
            <path d={segmentPath(seg, bounds)} fill="none" stroke={color} stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
          {/if}
          {#if sIdx > 0 && item.segments[sIdx - 1].length > 0 && seg.length > 0}
            {@const prevEnd = item.segments[sIdx - 1][item.segments[sIdx - 1].length - 1]}
            {@const nextStart = seg[0]}
            <line
              x1={mapX(prevEnd.tsMs, bounds.minTs, bounds.tsSpan)}
              y1={mapY(prevEnd.value, bounds.minVal, bounds.valSpan)}
              x2={mapX(nextStart.tsMs, bounds.minTs, bounds.tsSpan)}
              y2={mapY(nextStart.value, bounds.minVal, bounds.valSpan)}
              stroke={color}
              stroke-width="1.2"
              stroke-dasharray="3 4"
              opacity="0.55"
            />
          {/if}
          {#each seg as pt (pt.tsMs)}
            {@const cx = mapX(pt.tsMs, bounds.minTs, bounds.tsSpan)}
            {@const cy = mapY(pt.value, bounds.minVal, bounds.valSpan)}
            <circle
              role="img"
              aria-label={`${item.label} at ${pt.label}: ${fmtNum(pt.value)}`}
              {cx}
              {cy}
              r={hovered?.point.tsMs === pt.tsMs && hovered?.seriesLabel === item.label ? 4.5 : 2.6}
              fill={color}
              onpointerenter={() => hovered = { seriesLabel: item.label, point: pt }}
              onpointerleave={() => hovered = null}
            >
              <title>{item.label} at {pt.label}: {fmtNum(pt.value)}</title>
            </circle>
          {/each}
        {/each}
      {/each}
    </svg>
  </div>
{/if}

<style>
  .chart-card { display: grid; gap: 10px; border: 1px solid var(--border); border-radius: 8px; padding: 12px; background: var(--bg); }
  .chart-header { display: flex; justify-content: space-between; align-items: flex-start; flex-wrap: wrap; gap: 10px; }
  .chart-legend { display: flex; flex-wrap: wrap; gap: 12px; font-size: 12px; }
  .legend-item { display: inline-flex; align-items: center; gap: 6px; flex-wrap: wrap; border: 1px solid var(--border); background: var(--elevated); color: var(--text); border-radius: 6px; padding: 4px 8px; min-height: 28px; }
  .legend-item small { color: var(--muted); }
  .swatch { width: 10px; height: 10px; border-radius: 2px; display: inline-block; }
  .chart-readout { font-family: var(--font-mono); font-size: 12px; background: var(--elevated); padding: 4px 8px; border-radius: 6px; border: 1px solid var(--border); }
  .ts-svg { width: 100%; height: auto; display: block; overflow: visible; }
  .grid-line { stroke: var(--border); stroke-width: 1; stroke-dasharray: 2 3; }
  .axis-label { fill: var(--muted); font-size: 11px; font-family: var(--font-mono); }
  circle { cursor: crosshair; }
</style>
