import { useLayoutEffect, useRef, useState } from "react";
import type { Check, Day } from "./api";
import { dateTime, ms, percent } from "./format";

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

function dayTone(d?: Day) {
  if (!d) return "none";
  if (d.down === 0) return "up";
  return d.uptime >= 95 ? "warn" : "down";
}

const utcDate = (offset: number) => new Date(Date.now() - offset * 86_400_000).toISOString().slice(0, 10);
const prettyDate = (iso: string) =>
  new Date(iso + "T12:00:00Z").toLocaleDateString([], { month: "short", day: "numeric", year: "numeric" });

/** One bar per day: green when nothing failed, amber when a little did, red when a lot did. */
export function DayBars({ days, count = 90, compact = false }: { days: Day[]; count?: number; compact?: boolean }) {
  const byDate = new Map(days.map((d) => [d.date, d]));
  const slots = Array.from({ length: count }, (_, i) => utcDate(count - 1 - i));
  const [hover, setHover] = useState<string>();
  const checks = days.reduce((n, d) => n + d.checks, 0);
  const up = days.reduce((n, d) => n + (d.checks - d.down), 0);
  const total = checks ? (up / checks) * 100 : null;
  const h = hover ? byDate.get(hover) : undefined;

  const bars = (
    <div className={compact ? "pb-bars pb-bars--compact" : "pb-bars"} onMouseLeave={() => setHover(undefined)}>
      {slots.map((date) => (
        <span key={date} data-tone={dayTone(byDate.get(date))} data-active={hover === date || undefined} onMouseEnter={() => setHover(date)} />
      ))}
    </div>
  );
  if (compact) return <div role="img" aria-label={`${count}-day uptime ${percent(total)}`}>{bars}</div>;

  return (
    <div role="img" aria-label={`${count}-day uptime ${percent(total)}`}>
      {bars}
      <div className="pb-chart-foot">
        {hover ? (
          <span>
            <b>{prettyDate(hover)}</b>
            {h ? ` · ${percent(h.uptime)} up · ${h.down ? `${h.down} failed of ${h.checks} checks` : `${h.checks} checks, none failed`} · avg ${ms(h.avg_ms)}` : " · no checks"}
          </span>
        ) : (
          <>
            <span>{count} days ago</span>
            <span><b>{percent(total)}</b> uptime</span>
            <span>Today</span>
          </>
        )}
      </div>
    </div>
  );
}

/** Response time over the last 24 hours. Failed checks show as red marks along the bottom. */
export function ResponseChart({ checks }: { checks: Check[] }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<Check>();
  const height = 160;
  const pad = { top: 12, bottom: 18 };
  const end = Date.now();
  const start = end - 86_400_000;
  const points = [...checks].reverse();
  const ups = points.filter((c) => c.up);
  const max = Math.max(100, ...ups.map((c) => c.response_ms)) * 1.15;
  const x = (c: Check) => ((new Date(c.at).getTime() - start) / (end - start)) * width;
  const y = (c: Check) => pad.top + (1 - c.response_ms / max) * (height - pad.top - pad.bottom);

  const line = ups.map((c, i) => `${i ? "L" : "M"}${x(c).toFixed(1)},${y(c).toFixed(1)}`).join("");
  const area = ups.length ? `${line}L${x(ups[ups.length - 1]).toFixed(1)},${height - pad.bottom}L${x(ups[0]).toFixed(1)},${height - pad.bottom}Z` : "";
  const avg = ups.length ? Math.round(ups.reduce((n, c) => n + c.response_ms, 0) / ups.length) : 0;

  function onMove(e: React.MouseEvent) {
    const px = e.clientX - e.currentTarget.getBoundingClientRect().left;
    let best: Check | undefined;
    let dist = Infinity;
    for (const c of points) {
      const d = Math.abs(x(c) - px);
      if (d < dist) { dist = d; best = c; }
    }
    setHover(dist < 24 ? best : undefined);
  }

  return (
    <div>
      <div ref={ref} className="pb-response" onMouseMove={onMove} onMouseLeave={() => setHover(undefined)} role="img" aria-label={`Average response ${ms(avg)} over 24 hours`}>
        {width > 0 && (
          <svg width={width} height={height}>
            <line x1={0} x2={width} y1={height - pad.bottom} y2={height - pad.bottom} className="pb-axis" />
            <text x={4} y={pad.top + 4} className="pb-tick">{ms(Math.round(max / 1.15))}</text>
            {area && <path d={area} className="pb-area" />}
            {line && <path d={line} className="pb-line" />}
            {points.filter((c) => !c.up).map((c) => (
              <rect key={c.at} x={x(c) - 1.5} y={height - pad.bottom - 10} width={3} height={10} rx={1} className="pb-fail" />
            ))}
            {hover && (
              <>
                <line x1={x(hover)} x2={x(hover)} y1={pad.top} y2={height - pad.bottom} className="pb-cursor" />
                {hover.up && <circle cx={x(hover)} cy={y(hover)} r={4} className="pb-dot" />}
              </>
            )}
          </svg>
        )}
      </div>
      <div className="pb-chart-foot">
        {hover ? (
          <span>
            <b>{dateTime(hover.at)}</b> · {hover.up ? ms(hover.response_ms) : <span className="pb-danger">{hover.error || "down"}</span>}
          </span>
        ) : (
          <>
            <span>24 hours ago</span>
            <span>avg <b>{ups.length ? ms(avg) : "–"}</b></span>
            <span>Now</span>
          </>
        )}
      </div>
    </div>
  );
}

/** The last runs of a job, oldest to newest, one bar each. */
export function RunBars({ runs }: { runs: { at: string; ok: boolean }[] }) {
  const slots = [...runs].reverse();
  return (
    <div className="pb-bars pb-bars--runs" role="img" aria-label={`${runs.filter((r) => !r.ok).length} of the last ${runs.length} runs failed`}>
      {slots.map((r) => <span key={r.at} data-tone={r.ok ? "up" : "down"} title={dateTime(r.at)} />)}
    </div>
  );
}
