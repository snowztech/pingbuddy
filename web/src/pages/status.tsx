import { useEffect, useState } from "react";
import { Pulse } from "@snowztech/ui";
import { Segmented } from "@snowztech/ui/client";
import { useApi, type StatusPage as Page } from "../api";
import { DayBars } from "../charts";
import { relative, stateColor, stateLabel } from "../format";
import { Loading, LoadError } from "../ui";

const ranges = [
  { value: "7", label: "7 days" },
  { value: "30", label: "30 days" },
  { value: "90", label: "90 days" },
] as const;

/** The public page: no sign-in, no app chrome, only what was picked in Settings. */
export function StatusPage({ slug }: { slug: string }) {
  const { data, error, reload } = useApi<Page>(slug ? `/status/${slug}` : "/status", 60_000);
  const [range, setRange] = useState<"7" | "30" | "90">("90");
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
                <Pulse size={12} color={down.length ? "var(--sn-danger)" : "var(--sn-success)"} />
                <div>
                  <b>{headline}</b>
                  <span>Updated {relative(updated)}</span>
                </div>
              </div>

              <div className="pb-status-bar">
                <h2>Uptime</h2>
                <Segmented<"7" | "30" | "90"> label="Range" options={[...ranges]} value={range} onChange={setRange} />
              </div>

              <div className="pb-status-list">
                {data.monitors.map((m, i) => (
                  <section key={i} className="pb-panel">
                    <DayBars
                      days={m.days}
                      count={Number(range)}
                      title={
                        <span className="pb-status-name">
                          <Pulse color={stateColor[m.status]} />
                          {m.name}
                          {m.status !== "up" && <small>{stateLabel[m.status]}</small>}
                        </span>
                      }
                    />
                  </section>
                ))}
              </div>
            </>
          )}

          <footer className="pb-status-foot">
            Powered by <a href="https://github.com/snowztech/pingbuddy" target="_blank" rel="noopener">PingBuddy</a>
          </footer>
        </>
      )}
    </main>
  );
}
