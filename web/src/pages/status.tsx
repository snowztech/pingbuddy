import { useEffect, useState, useSyncExternalStore } from "react";
import { CheckIcon } from "@snowztech/ui";
import { useApi, type StatusPage as Page } from "../api";
import { DayBars } from "../charts";
import { relative, stateColor, stateLabel } from "../format";
import { Loading, LoadError } from "../ui";

// Fewer days on smaller screens, so the bars stay thin and readable everywhere.
const days = () => (matchMedia("(max-width: 560px)").matches ? 30 : matchMedia("(max-width: 820px)").matches ? 60 : 90);
const onResize = (fn: () => void) => {
  addEventListener("resize", fn);
  return () => removeEventListener("resize", fn);
};

/** The public page: no sign-in, no app chrome, only what was picked for it. */
export function StatusPage({ slug }: { slug: string }) {
  const { data, error, reload } = useApi<Page>(slug ? `/status/${slug}` : "/status", 60_000);
  const count = useSyncExternalStore(onResize, days);
  const [updated, setUpdated] = useState(new Date());

  useEffect(() => {
    if (!data) return;
    document.title = data.title;
    setUpdated(new Date());
  }, [data]);

  const down = data?.monitors.filter((m) => m.status === "down") ?? [];
  const headline =
    down.length === 0 ? "All systems operational"
    : down.length === 1 ? `${down[0].name} is down`
    : `${down.length} services are down`;

  return (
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
          <header className="pb-status-head">
            <h1>{data.title}</h1>
            {data.description && <p>{data.description}</p>}
          </header>

          {data.monitors.length === 0 ? (
            <div className="pb-empty">
              <h2>Nothing here yet</h2>
              <p>This page doesn't show any services yet.</p>
            </div>
          ) : (
            <>
              <div className="pb-status-banner" data-tone={down.length ? "down" : "up"}>
                <span className="pb-status-icon" aria-hidden="true">{down.length ? "!" : <CheckIcon size={16} />}</span>
                <b>{headline}</b>
                <span className="pb-status-updated">Updated {relative(updated)}</span>
              </div>

              <section className="pb-status-card">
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
  );
}
