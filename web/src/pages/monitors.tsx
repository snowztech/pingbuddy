import { useEffect, useState } from "react";
import { Button, Callout, IconButton, Pulse } from "@snowztech/ui";
import { Menu, toast } from "@snowztech/ui/client";
import { api, useApi, type Channel, type Check, type Day, type Monitor } from "../api";
import { DayBars, ResponseChart } from "../charts";
import { MonitorDialog } from "../forms";
import { monitorState, ms, percent, relative, siteName, stateColor, stateLabel, time } from "../format";
import { Link, navigate } from "../router";
import { Confirm, Dots, Loading, LoadError, PageHeader, SiteIcon, Stat } from "../ui";

export function MonitorsPage() {
  const { data: monitors, error, reload } = useApi<Monitor[]>("/monitors");
  const { data: channels } = useApi<Channel[]>("/channels", 0);
  const [adding, setAdding] = useState(false);

  const down = monitors?.filter((m) => monitorState(m) === "down").length ?? 0;
  const up = monitors?.filter((m) => monitorState(m) === "up").length ?? 0;
  useEffect(() => {
    document.title = down ? `(${down} down) PingBuddy` : "PingBuddy";
  }, [down]);

  if (error && !monitors) return <LoadError error={error} retry={reload} />;
  if (!monitors) return <Loading />;

  const watched = monitors.filter((m) => !m.paused && m.uptime.day != null);
  const avg = watched.length ? watched.reduce((n, m) => n + m.uptime.day!, 0) / watched.length : null;
  const added = (m: Monitor) => {
    reload();
    toast(`Watching ${siteName(m.url)}`, { tone: "success" });
  };

  return (
    <>
      <PageHeader
        title="Monitors"
        action={monitors.length > 0 && <Button variant="primary" onClick={() => setAdding(true)}>Add monitor</Button>}
      >
        {monitors.length > 0 && (down ? `${down} of ${monitors.length} down right now` : "Everything is up")}
      </PageHeader>

      {channels?.length === 0 && monitors.length > 0 && (
        <Callout variant="warning" title="Nobody will hear about an outage">
          PingBuddy is checking your sites but has nowhere to send alerts. <Link to="/settings">Add an alert channel</Link> so you know before your users do.
        </Callout>
      )}

      {monitors.length === 0 ? (
        <div className="pb-empty">
          <img src="/logo-dark.svg" alt="" className="pb-empty-logo pb-only-dark" />
          <img src="/logo-light.svg" alt="" className="pb-empty-logo pb-only-light" />
          <h2>Watch your first site</h2>
          <p>PingBuddy loads it every few minutes and tells you the moment it stops answering.</p>
          <Button variant="primary" size="lg" onClick={() => setAdding(true)}>Add a monitor</Button>
        </div>
      ) : (
        <>
          <div className="pb-stats">
            <Stat label="Up" value={up} tone={up ? "success" : undefined} />
            <Stat label="Down" value={down} tone={down ? "danger" : undefined} />
            <Stat label="24h uptime" value={percent(avg)} />
          </div>
          <ul className="pb-list">
            {[...monitors].sort(byAttention).map((m) => <MonitorRow key={m.id} m={m} />)}
          </ul>
        </>
      )}

      <MonitorDialog open={adding} onClose={() => setAdding(false)} onSaved={added} />
    </>
  );
}

// Down first, then up, then waiting, then paused, so a problem is always at the top.
const order = { down: 0, up: 1, pending: 2, paused: 3 };
const byAttention = (a: Monitor, b: Monitor) => order[monitorState(a)] - order[monitorState(b)] || a.id - b.id;

function MonitorRow({ m }: { m: Monitor }) {
  // ponytail: one request per row. Fine for the dozens of sites one person runs;
  // add the days to the list endpoint if someone watches hundreds.
  const { data: days } = useApi<Day[]>(`/monitors/${m.id}/days?days=30`, 300_000);
  const state = monitorState(m);
  const last = m.last_check;
  return (
    <li>
      <Link to={`/monitors/${m.id}`} className="pb-row">
        <Pulse color={stateColor[state]} />
        <SiteIcon url={m.url} />
        <span className="pb-row-main">
          <span className="pb-row-title">{siteName(m.url)}</span>
          <span className="pb-row-sub" data-tone={state === "down" ? "danger" : undefined}>
            {state === "down" && last?.error ? last.error : stateLabel[state]}
            {last && state !== "paused" ? ` · ${relative(last.at)}` : ""}
          </span>
        </span>
        <span className="pb-row-bars">{days && <DayBars days={days} count={30} compact />}</span>
        <span className="pb-row-num">
          <b>{percent(m.uptime.day)}</b>
          <small>24h</small>
        </span>
        <span className="pb-row-num pb-hide-sm">
          <b>{last?.up ? ms(last.response_ms) : "–"}</b>
          <small>response</small>
        </span>
      </Link>
    </li>
  );
}

export function MonitorPage({ id }: { id: string }) {
  const { data: m, error, reload } = useApi<Monitor>(`/monitors/${id}`);
  const { data: checks, reload: reloadChecks } = useApi<Check[]>(`/monitors/${id}/checks?days=1`, 60_000);
  const { data: days } = useApi<Day[]>(`/monitors/${id}/days`, 300_000);
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);

  if (error && !m) return <LoadError error={error} retry={reload} />;
  if (!m) return <Loading rows={2} />;

  const state = monitorState(m);
  const failed = (checks ?? []).filter((c) => !c.up);

  async function setPaused(paused: boolean) {
    const { url, interval_minutes, expect_status, expect_body } = m!;
    await api("PUT", `/monitors/${id}`, { url, interval_minutes, expect_status, expect_body, paused });
    reload();
    reloadChecks();
    toast(paused ? "Paused. No checks and no alerts until you resume." : "Resumed. Checking now.");
  }

  return (
    <>
      <Link to="/" className="pb-back">← Monitors</Link>
      <PageHeader
        title={<span className="pb-title-with-icon"><SiteIcon url={m.url} size={28} />{siteName(m.url)}</span>}
        action={
          <>
            <Button onClick={() => setPaused(!m.paused)}>{m.paused ? "Resume" : "Pause"}</Button>
            <Button onClick={() => setEditing(true)}>Edit</Button>
            <Menu
              trigger={<IconButton bordered aria-label="More actions"><Dots /></IconButton>}
              items={[
                { label: "Open site", onSelect: () => window.open(m.url, "_blank", "noopener") },
                "separator",
                { label: "Delete", danger: true, onSelect: () => setDeleting(true) },
              ]}
            />
          </>
        }
      >
        <Pulse color={stateColor[state]} label={stateLabel[state]} />
        <span className="pb-muted">
          {state === "paused" ? " · not checking" : ` · every ${m.interval_minutes === 1 ? "minute" : `${m.interval_minutes} minutes`}`}
          {m.last_check && ` · checked ${relative(m.last_check.at)}`}
        </span>
      </PageHeader>

      {state === "down" && m.last_check?.error && (
        <Callout variant="danger" title="This site is down">
          The last check failed: <code>{m.last_check.error}</code>
        </Callout>
      )}

      <div className="pb-stats">
        <Stat label="24h uptime" value={percent(m.uptime.day)} />
        <Stat label="7-day uptime" value={percent(m.uptime.week)} />
        <Stat label="30-day uptime" value={percent(m.uptime.month)} />
        <Stat label="Response" value={m.last_check?.up ? ms(m.last_check.response_ms) : "–"} />
      </div>

      <section className="pb-panel">
        <h2>Response time</h2>
        {checks ? <ResponseChart checks={checks} /> : <div className="pb-skeleton" style={{ height: 180 }} />}
      </section>

      <section className="pb-panel">
        <h2>Last 90 days</h2>
        {days ? <DayBars days={days} /> : <div className="pb-skeleton" style={{ height: 60 }} />}
      </section>

      <section className="pb-panel">
        <h2>Failed checks · 24h</h2>
        {checks && failed.length === 0 && <p className="pb-muted">None. Every check in the last 24 hours passed.</p>}
        {failed.length > 0 && (
          <ul className="pb-events">
            {failed.slice(0, 20).map((c) => (
              <li key={c.at}>
                <span className="pb-mono pb-muted">{time(c.at)}</span>
                <span className="pb-danger">{c.error || "down"}</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      <MonitorDialog
        open={editing}
        monitor={m}
        onClose={() => setEditing(false)}
        onSaved={() => { reload(); reloadChecks(); toast("Saved"); }}
      />
      <Confirm
        open={deleting}
        title={`Delete ${siteName(m.url)}?`}
        action="Delete monitor"
        onClose={() => setDeleting(false)}
        onConfirm={async () => {
          await api("DELETE", `/monitors/${id}`);
          toast(`Deleted ${siteName(m.url)}`);
          navigate("/");
        }}
      >
        Its check history goes with it. This can't be undone.
      </Confirm>
    </>
  );
}
