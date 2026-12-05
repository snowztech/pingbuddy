import { useEffect, useState, useSyncExternalStore } from "react";
import { ArrowUpRightIcon, CheckIcon } from "@snowztech/ui";
import { ThemeToggle } from "@snowztech/ui/client";
import { useApi, type StatusPage as Page } from "../api";
import { DayBars } from "../charts";
import { relative, stateColor, stateLabel, time } from "../format";
import { Loading, LoadError } from "../ui";

// Fewer days on smaller screens, so the bars stay thin and readable everywhere.
const days = () => (matchMedia("(max-width: 560px)").matches ? 30 : matchMedia("(max-width: 820px)").matches ? 60 : 90);
const onResize = (fn: () => void) => {
  addEventListener("resize", fn);
  return () => removeEventListener("resize", fn);
};

function dayLabel(iso: string) {
  const d = new Date(iso);
  const today = new Date();
  const yesterday = new Date(Date.now() - 86_400_000);
  if (d.toDateString() === today.toDateString()) return "Today";
  if (d.toDateString() === yesterday.toDateString()) return "Yesterday";
  return d.toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric" });
}

function byDay<T extends { start: string }>(list: T[]) {
  const groups: { label: string; items: T[] }[] = [];
  for (const it of list) {
    const label = dayLabel(it.start);
    if (groups.at(-1)?.label !== label) groups.push({ label, items: [] });
    groups.at(-1)!.items.push(it);
  }
  return groups;
}

function lasted(start: string, end: string) {
  const min = Math.round((new Date(end).getTime() - new Date(start).getTime()) / 60_000);
  if (min < 1) return "under a minute";
  if (min < 60) return `${min} min`;
  const h = Math.floor(min / 60);
  if (h < 48) return min % 60 ? `${h} h ${min % 60} min` : `${h} h`;
  return `${Math.round(h / 24)} days`;
}

/** The public page: no sign-in, no app chrome, only what was picked for it. */
export function StatusPage({ slug }: { slug: string }) {
  const { data, error, reload } = useApi<Page>(slug ? `/status/${slug}` : "/status", 60_000);
  const count = useSyncExternalStore(onResize, days);
  const [updated, setUpdated] = useState(new Date());
  const [logoFailed, setLogoFailed] = useState(false);

  useEffect(() => {
    if (!data) return;
    document.title = data.title;
    if (data.logo_url) document.querySelectorAll<HTMLLinkElement>('link[rel="icon"]').forEach((l) => (l.href = data.logo_url));
    setUpdated(new Date());
  }, [data]);

  const down = data?.monitors.filter((m) => m.status === "down") ?? [];
  const headline =
    down.length === 0 ? "All systems operational"
    : down.length === 1 ? `${down[0].name} is down`
    : `${down.length} services are down`;
  let site = "";
  try {
    if (data?.site_url) site = new URL(data.site_url).host.replace(/^www\./, "");
  } catch {}

  return (
    <div className="pb-status-page">
      <header className="pb-status-top">
        <div className="pb-status-top-inner">
          <span className="pb-status-brand">
            {data?.logo_url && !logoFailed && <img src={data.logo_url} alt="" onError={() => setLogoFailed(true)} />}
            {data && <b>{data.title}</b>}
          </span>
          <span className="pb-status-top-end">
            {site && (
              <a className="pb-status-site" href={data!.site_url} rel="noopener">
                {site} <ArrowUpRightIcon size={13} />
              </a>
            )}
            <ThemeToggle />
          </span>
        </div>
      </header>

      <main className="pb-status">
        {error?.status === 404 && (
          <div className="pb-empty">
            <h2>Nothing here</h2>
            <p>This status page doesn't exist. Check the link.</p>
          </div>
        )}
        {error && error.status !== 404 && !data && <LoadError error={error} retry={reload} />}
        {!data && !error && <Loading rows={3} />}
        {data && (
          <>
            {data.description && <p className="pb-status-lede">{data.description}</p>}

            {data.monitors.length === 0 ? (
              <div className="pb-empty">
                <h2>Nothing here yet</h2>
                <p>This page doesn't show any services yet.</p>
              </div>
            ) : (
              <>
                <div className="pb-status-banner" data-tone={down.length ? "down" : "up"} role="status">
                  <span className="pb-status-icon" aria-hidden="true">{down.length ? "!" : <CheckIcon size={12} />}</span>
                  <b>{headline}</b>
                  <span className="pb-status-updated">Updated {relative(updated)}</span>
                </div>

                <section className="pb-status-card" aria-label="Services">
                  {data.monitors.map((m, i) => (
                    <div key={i} className="pb-status-row">
                      <DayBars
                        days={m.days}
                        count={count}
                        foot={false}
                        title={
                          <span className="pb-status-name">
                            <span className="pb-status-dot" style={{ background: stateColor[m.status] }} />
                            {m.name}
                            {m.status !== "up" && <small data-tone={m.status}>{stateLabel[m.status]}</small>}
                          </span>
                        }
                      />
                    </div>
                  ))}
                  <div className="pb-chart-foot pb-status-axis">
                    <span>{count} days ago</span>
                    <span>Today</span>
                  </div>
                </section>

                <section className="pb-status-incidents">
                  <h2>Recent incidents</h2>
                  {data.incidents.length === 0 ? (
                    <p className="pb-status-quiet"><CheckIcon size={14} /> No incidents in the last 14 days.</p>
                  ) : (
<div className="pb-status-card">
                      {byDay(data.incidents).map((g) => (
                        <div key={g.label} className="pb-incident-day">
                          <h3>{g.label}</h3>
                          <ul>
                            {g.items.map((n, i) => (
                              <li key={i} className="pb-incident">
                                <span className="pb-incident-mark" data-open={!n.end || undefined} />
                                <b>{n.name}</b>
                                <span className="pb-incident-when">
                                  {n.end ? `Down ${lasted(n.start, n.end)} · ${time(n.start)}` : `Down since ${time(n.start)} · ${lasted(n.start, new Date().toISOString())} so far`}
                                </span>
                                {!n.end && <small>Ongoing</small>}
                              </li>
                            ))}
                          </ul>
                        </div>
                      ))}
                    </div>
                  )}
                </section>
              </>
            )}

            <footer className="pb-status-foot">
              <a href="https://github.com/snowztech/pingbuddy" target="_blank" rel="noopener">
                <img src="/logo-dark.svg" alt="" className="pb-only-dark" />
                <img src="/logo-light.svg" alt="" className="pb-only-light" />
                Powered by PingBuddy
              </a>
            </footer>
          </>
        )}
      </main>
    </div>
  );
}
