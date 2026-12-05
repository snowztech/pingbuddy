import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Check, Day } from "./api";
import { dateTime, ms, percent, time } from "./format";

function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    if (!ref.current) return;
    const ro = new ResizeObserver(([e]) => setWidth(e.contentRect.width));
    ro.observe(ref.current);
    return () => ro.disconnect();
  }, []);
  return [ref, width] as const;
}

/** A small card that floats above the chart at x, kept inside the chart's edges. */
function Tip({ x, width, children }: { x: number; width: number; children: ReactNode }) {
  const w = 190;
  const left = Math.min(Math.max(x - w / 2, 0), Math.max(width - w, 0));
  return <div className="pb-tip" style={{ left, width: w }}>{children}</div>;
}

// Monotone cubic through the points: smooth, but never dips below the data the
// way a plain spline would, so a fast site never draws a negative response time.
function smooth(pts: [number, number][]) {
  if (pts.length < 2) return pts.length ? `M${pts[0][0]},${pts[0][1]}` : "";
  const n = pts.length;
  const d = pts.slice(1).map((p, i) => (p[1] - pts[i][1]) / (p[0] - pts[i][0] || 1));
  const m = pts.map((_, i) => (i === 0 ? d[0] : i === n - 1 ? d[n - 2] : d[i - 1] * d[i] <= 0 ? 0 : (d[i - 1] + d[i]) / 2));
  let path = `M${pts[0][0].toFixed(1)},${pts[0][1].toFixed(1)}`;
  for (let i = 0; i < n - 1; i++) {
    const [x0, y0] = pts[i];
    const [x1, y1] = pts[i + 1];
    const h = (x1 - x0) / 3;
    path += `C${(x0 + h).toFixed(1)},${(y0 + m[i] * h).toFixed(1)} ${(x1 - h).toFixed(1)},${(y1 - m[i + 1] * h).toFixed(1)} ${x1.toFixed(1)},${y1.toFixed(1)}`;
  }
  return path;
}

function niceMax(v: number) {
  const step = 10 ** Math.floor(Math.log10(v));
  return [1, 2, 2.5, 5, 10].map((k) => k * step).find((k) => k >= v)!;
}

interface Bucket {
  start: number;
  end: number;
  avg: number | null;
  max: number;
  failed: number;
  checks: number;
  error: string;
}

/** Response time over the last 24 hours, averaged into short buckets. */
export function ResponseChart({ checks }: { checks: Check[] }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number>();
  const height = 200;
  const pad = { top: 12, right: 0, bottom: 26, left: 44 };
  const end = Date.now();
  const start = end - 86_400_000;
  const count = Math.max(24, Math.min(144, Math.floor((width - pad.left) / 7)));
  const size = (end - start) / count;

  const buckets: Bucket[] = Array.from({ length: count }, (_, i) => ({
    start: start + i * size, end: start + (i + 1) * size, avg: null, max: 0, failed: 0, checks: 0, error: "",
  }));
  const sums = new Array(count).fill(0);
  const ups = new Array(count).fill(0);
  for (const c of checks) {
    const i = Math.floor((new Date(c.at).getTime() - start) / size);
    const b = buckets[i];
    if (!b) continue;
    b.checks++;
    if (c.up) {
      sums[i] += c.response_ms;
      ups[i]++;
      b.max = Math.max(b.max, c.response_ms);
    } else {
      b.failed++;
      b.error ||= c.error;
    }
  }
  buckets.forEach((b, i) => { if (ups[i]) b.avg = Math.round(sums[i] / ups[i]); });

  const okTimes = checks.filter((c) => c.up).map((c) => c.response_ms).sort((a, b) => a - b);
  const avg = okTimes.length ? Math.round(okTimes.reduce((a, b) => a + b, 0) / okTimes.length) : null;
  const p95 = okTimes.length ? okTimes[Math.floor(okTimes.length * 0.95)] : null;

  const top = niceMax(Math.max(100, ...buckets.map((b) => b.avg ?? 0)) * 1.1);
  const plotW = Math.max(width - pad.left - pad.right, 1);
  const plotH = height - pad.top - pad.bottom;
  const x = (i: number) => pad.left + ((i + 0.5) / count) * plotW;
  const y = (v: number) => pad.top + (1 - v / top) * plotH;

  const pts = buckets.flatMap((b, i) => (b.avg == null ? [] : [[x(i), y(b.avg)] as [number, number]]));
  const line = smooth(pts);
  const area = pts.length > 1 ? `${line}L${pts[pts.length - 1][0].toFixed(1)},${pad.top + plotH}L${pts[0][0].toFixed(1)},${pad.top + plotH}Z` : "";
  
  const step = plotW < 520 ? 21_600_000 : 10_800_000;
  const firstHour = Math.ceil(start / step) * step;
  const hours = Array.from({ length: 8 }, (_, i) => firstHour + i * step).filter((t) => t < end - step / 2);
  const tx = (t: number) => pad.left + ((t - start) / (end - start)) * plotW;
  const h = hover != null ? buckets[hover] : undefined;

  return (
    <div>
      <div className="pb-panel-title">
        <h2>Response time</h2>
        <div className="pb-panel-metric">
          <span><b>{avg != null ? ms(avg) : "–"}</b> avg</span>
          <span><b>{p95 != null ? ms(p95) : "–"}</b> p95</span>
        </div>
      </div>
      <div
        ref={ref}
        className="pb-chart"
        style={{ height }}
        onMouseMove={(e) => {
          const px = e.clientX - e.currentTarget.getBoundingClientRect().left - pad.left;
          const i = Math.floor((px / plotW) * count);
          setHover(i >= 0 && i < count ? i : undefined);
        }}
        onMouseLeave={() => setHover(undefined)}
        role="img"
        aria-label={`Response time over 24 hours: ${avg != null ? ms(avg) : "no data"} on average`}
      >
        {width > 0 && (
          <svg width={width} height={height}>
            <defs>
              <linearGradient id="pb-fade" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0" stopColor="var(--sn-fg)" stopOpacity="0.16" />
                <stop offset="1" stopColor="var(--sn-fg)" stopOpacity="0" />
              </linearGradient>
            </defs>
            {[0, 0.5, 1].map((f) => (
              <g key={f}>
                <line x1={pad.left} x2={width} y1={y(top * f)} y2={y(top * f)} className={f ? "pb-grid" : "pb-axis"} />
                <text x={pad.left - 8} y={y(top * f) + 4} className="pb-tick" textAnchor="end">{f ? ms(Math.round(top * f)) : "0"}</text>
              </g>
            ))}
            {hours.map((t) => (
              <text key={t} x={tx(t)} y={height - 6} className="pb-tick" textAnchor="middle">
                {new Date(t).toLocaleTimeString([], { hour: "numeric" })}
              </text>
            ))}
            <text x={width} y={height - 6} className="pb-tick" textAnchor="end">now</text>
            {buckets.map((b, i) => b.failed > 0 && (
              <rect key={i} x={pad.left + (i / count) * plotW} y={pad.top} width={Math.max(plotW / count, 3)} height={plotH} className="pb-fail-band" />
            ))}
            {area && <path d={area} fill="url(#pb-fade)" className="pb-area" />}
            {line && <path d={line} pathLength={1} className="pb-line" />}
            {pts.length === 1 && <circle cx={pts[0][0]} cy={pts[0][1]} r={3} className="pb-dot" />}
            {h && (
              <>
                <line x1={x(hover!)} x2={x(hover!)} y1={pad.top} y2={pad.top + plotH} className="pb-cursor" />
                {h.avg != null && <circle cx={x(hover!)} cy={y(h.avg)} r={5} className="pb-dot" />}
              </>
            )}
          </svg>
        )}
        {h && h.checks > 0 && (
          <Tip x={x(hover!)} width={width}>
            <div className="pb-tip-head">{time(new Date(h.start).toISOString())} – {time(new Date(h.end).toISOString())}</div>
            {h.avg != null && <div><b>{ms(h.avg)}</b> avg{h.max > h.avg ? <span className="pb-muted"> · {ms(h.max)} max</span> : null}</div>}
            {h.failed > 0 && <div className="pb-danger">{h.failed} failed{h.error ? `: ${h.error}` : ""}</div>}
          </Tip>
        )}
      </div>
    </div>
  );
}

function dayTone(d?: Day) {
  if (!d) return "none";
  if (d.down === 0) return "up";
  return d.uptime >= 95 ? "warn" : "down";
}

const utcDate = (offset: number) => new Date(Date.now() - offset * 86_400_000).toISOString().slice(0, 10);
const prettyDate = (iso: string) => new Date(iso + "T12:00:00Z").toLocaleDateString([], { weekday: "short", month: "short", day: "numeric" });

function uptimeOf(days: Day[]) {
  const checks = days.reduce((n, d) => n + d.checks, 0);
  return checks ? (days.reduce((n, d) => n + d.checks - d.down, 0) / checks) * 100 : null;
}

/** One pill per day, green when nothing failed, amber when a little did, red when a lot did. */
export function DayBars({ days, count = 90, title, foot = true }: { days: Day[]; count?: number; title?: React.ReactNode; foot?: boolean }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number>();
  const byDate = new Map(days.map((d) => [d.date, d]));
  const slots = Array.from({ length: count }, (_, i) => utcDate(count - 1 - i));
  const total = uptimeOf(slots.flatMap((s) => byDate.get(s) ?? []));
  const h = hover != null ? byDate.get(slots[hover]) : undefined;

  return (
    <div>
      <div className="pb-panel-title">
        <h2>{title ?? `Last ${count} days`}</h2>
        <div className="pb-panel-metric"><span><b>{percent(total)}</b> uptime</span></div>
      </div>
      <div ref={ref} className="pb-chart" role="img" aria-label={`${count}-day uptime ${percent(total)}`} onMouseLeave={() => setHover(undefined)}>
        <div className="pb-bars">
          {slots.map((date, i) => (
            <span
              key={date}
              data-tone={dayTone(byDate.get(date))}
              data-active={hover === i || undefined}
              style={{ "--i": i } as React.CSSProperties}
              onMouseEnter={() => setHover(i)}
            />
          ))}
        </div>
        {hover != null && width > 0 && (
          <Tip x={((hover + 0.5) / count) * width} width={width}>
            <div className="pb-tip-head">{prettyDate(slots[hover])}</div>
            {h ? (
              <>
                <div><b>{percent(h.uptime)}</b> uptime</div>
                <div className={h.down ? "pb-danger" : "pb-muted"}>{h.down ? `${h.down} of ${h.checks} checks failed` : "No failed checks"}</div>
              </>
            ) : (
              <div className="pb-muted">No data</div>
            )}
          </Tip>
        )}
      </div>
      {foot && (
        <div className="pb-chart-foot">
          <span>{count} days ago</span>
          <span>Today</span>
        </div>
      )}
    </div>
  );
}

/** The compact 30-day strip in a list row. */
export function MiniBars({ days, count = 30 }: { days: Day[]; count?: number }) {
  const byDate = new Map(days.map((d) => [d.date, d]));
  return (
    <div className="pb-bars pb-bars--mini" role="img" aria-label={`${count}-day uptime ${percent(uptimeOf(days))}`}>
      {Array.from({ length: count }, (_, i) => utcDate(count - 1 - i)).map((date) => (
        <span key={date} data-tone={dayTone(byDate.get(date))} />
      ))}
    </div>
  );
}

/** The last runs of a job, oldest to newest, one pill each. */
export function RunBars({ runs, pings }: { runs: { at: string; ok: boolean; status_code: number; response_ms: number; error: string }[]; pings?: boolean }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number>();
  const slots = [...runs].reverse();
  const r = hover != null ? slots[hover] : undefined;
  const failed = runs.filter((x) => !x.ok).length;

  return (
    <div>
      <div className="pb-panel-title">
        <h2>Last {runs.length} {pings ? "check-ins" : "runs"}</h2>
        <div className="pb-panel-metric"><span><b>{pings ? (failed ? `${failed} missed` : "None missed") : failed ? `${failed} failed` : "All passed"}</b></span></div>
      </div>
      <div ref={ref} className="pb-chart" onMouseLeave={() => setHover(undefined)} role="img" aria-label={`${failed} of the last ${runs.length} runs failed`}>
        <div className="pb-bars pb-bars--runs">
          {slots.map((run, i) => (
            <span key={run.at + i} data-tone={run.ok ? "up" : "down"} data-active={hover === i || undefined} style={{ "--i": i } as React.CSSProperties} onMouseEnter={() => setHover(i)} />
          ))}
        </div>
        {r && width > 0 && (
          <Tip x={((hover! + 0.5) / slots.length) * width} width={width}>
            <div className="pb-tip-head">{dateTime(r.at)}</div>
            {pings ? <div><b className={r.ok ? undefined : "pb-danger"}>{r.ok ? "pinged" : "missed"}</b></div> : <>
              <div><b className={r.ok ? undefined : "pb-danger"}>{r.status_code || "error"}</b> · {ms(r.response_ms)}</div>
              {r.error && <div className="pb-danger">{r.error}</div>}
            </>}
          </Tip>
        )}
      </div>
      <div className="pb-chart-foot">
        <span>Oldest</span>
        <span>Latest</span>
      </div>
    </div>
  );
}
