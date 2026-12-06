import { useEffect, useState } from "react";
import { Button, Callout, ChevronDownIcon, ChevronRightIcon, IconButton, Input, Pulse } from "@snowztech/ui";
import { Menu, toast } from "@snowztech/ui/client";
import { api, monitorInput, useApi, type Channel, type Check, type Day, type Monitor } from "../api";
import { DayBars, MiniBars, ResponseChart } from "../charts";
import { MonitorDialog, MonitorPagesDialog } from "../forms";
import { every, monitorState, ms, percent, slow, withScheme, relative, certificate, monitorName, siteName, stateColor, stateLabel, time } from "../format";
import { Link, navigate } from "../router";
import { Confirm, Dots, Loading, LoadError, PageHeader, SiteIcon, Stat } from "../ui";

export function MonitorsPage() {
  const { data: monitors, error, reload } = useApi<Monitor[]>("/monitors");
  const { data: channels } = useApi<Channel[]>("/channels", 0);
  const [adding, setAdding] = useState(false);
  // Kept here, not in QuickAdd: the first site moves the input from the empty
  // state to the header, and URLs that failed must survive the move.
  const quick = { text: useState(""), error: useState("") };

  const down = monitors?.filter((m) => monitorState(m) === "down").length ?? 0;
  const up = monitors?.filter((m) => monitorState(m) === "up").length ?? 0;
  useEffect(() => {
    document.title = down ? `(${down} down) PingBuddy` : "PingBuddy";
  }, [down]);

  if (error && !monitors) return <LoadError error={error} retry={reload} />;
  if (!monitors) return <Loading />;

  const watched = monitors.filter((m) => !m.paused && m.uptime.day != null);
  const avg = watched.length ? watched.reduce((n, m) => n + m.uptime.day!, 0) / watched.length : null;
  const added = (m: Monitor | Monitor[]) => {
    const list = Array.isArray(m) ? m : [m];
    reload();
    toast(list.length === 1 ? `Watching ${siteName(list[0].url)}` : `Watching ${list.length} sites`, { tone: "success" });
  };

  return (
    <>
      <PageHeader
        title="Monitors"
        action={monitors.length > 0 && <QuickAdd {...quick} onAdded={added} onMore={() => setAdding(true)} />}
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
          <p>Paste a URL, or several at once. PingBuddy checks them every 5 minutes and tells you when one stops answering.</p>
          <QuickAdd {...quick} onAdded={added} onMore={() => setAdding(true)} big />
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

/** One field and Enter: the fastest way to watch a site. Options live behind "More". */
// urls splits what someone typed or pasted into one URL per site.
const urls = (text: string) => text.split(/[\s,]+/).filter(Boolean);

type Pair = [string, (v: string) => void];

function QuickAdd({ text: [url, setUrl], error: [error, setError], onAdded, onMore, big }: { text: Pair; error: Pair; onAdded: (m: Monitor[]) => void; onMore: () => void; big?: boolean }) {
  const [busy, setBusy] = useState(false);
  return (
    <form
      className="pb-quick-add"
      data-big={big || undefined}
      onSubmit={async (e) => {
        e.preventDefault();
        const list = urls(url);
        if (!list.length) return;
        setBusy(true);
        setError("");
        // One at a time, so a bad URL doesn't stop the rest. The ones that fail stay in the box.
        const added: Monitor[] = [];
        const failed: string[] = [];
        let reason = "";
        for (const u of list) {
          try {
            added.push(await api<Monitor>("POST", "/monitors", { url: withScheme(u) }));
          } catch (err) {
            failed.push(u);
            reason = (err as Error).message;
          }
        }
        setUrl(failed.join(" "));
        if (failed.length) setError(list.length === 1 ? reason : `Couldn't add ${failed.length}: ${reason}`);
        setBusy(false);
        if (added.length) onAdded(added);
      }}
    >
      <div className="pb-quick-row">
        <Input
          aria-label="URL to watch"
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          onPaste={(e) => {
            // A one-line input drops the line breaks of a pasted list, gluing the URLs together.
            const pasted = urls(e.clipboardData.getData("text"));
            if (pasted.length < 2) return;
            e.preventDefault();
            setUrl([...urls(url), ...pasted].join(" "));
          }} placeholder="example.com" inputMode="url" autoComplete="off" spellCheck={false} size={big ? "lg" : undefined} aria-invalid={!!error || undefined} />
        <span className="pb-split">
          <Button type="submit" variant="primary" size={big ? "lg" : undefined} disabled={busy}>Watch</Button>
          <button type="button" className="pb-split-more" data-big={big || undefined} onClick={onMore} aria-label="More options" title="More options">
            <ChevronDownIcon size={14} />
          </button>
        </span>
      </div>
      {error && <p className="pb-quick-error">{error}</p>}
    </form>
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
  const cert = certificate(m.cert_expires);
  const last = m.last_check;
  return (
    <li>
      <Link to={`/monitors/${m.id}`} className="pb-row">
        <Pulse color={stateColor[state]} />
        <SiteIcon url={m.url} />
        <span className="pb-row-main">
          <span className="pb-row-title">{monitorName(m)}{m.name && <span className="pb-row-url">{siteName(m.url)}</span>}</span>
          <span className="pb-row-sub" data-tone={state === "down" ? "danger" : undefined}>
            {state === "down" && last?.error ? last.error : stateLabel[state]}
            {last && state !== "paused" ? ` · ${relative(last.at)}` : ""}
            {state === "up" && cert?.soon && <span data-tone="warning"> · {cert.text}</span>}
          </span>
        </span>
        <span className="pb-row-bars">{days && <MiniBars days={days} />}</span>
        <span className="pb-row-num">
          <b>{percent(m.uptime.day)}</b>
          <small>24h</small>
        </span>
        <span className="pb-row-num pb-hide-sm">
          <b data-tone={last?.up && slow(last.response_ms) ? "warning" : undefined}>{last?.up ? ms(last.response_ms) : "–"}</b>
          <small>response</small>
        </span>
        <ChevronRightIcon className="pb-chevron" aria-hidden="true" />
      </Link>
    </li>
  );
}

export function MonitorPage({ id }: { id: string }) {
  const { data: m, error, reload } = useApi<Monitor>(`/monitors/${id}`);
  const { data: checks, reload: reloadChecks } = useApi<Check[]>(`/monitors/${id}/checks?days=1`, 60_000);
  const { data: days, reload: reloadDays } = useApi<Day[]>(`/monitors/${id}/days`, 300_000);
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [clearing, setClearing] = useState(false);
  const [paging, setPaging] = useState(false);

  if (error && !m) return <LoadError error={error} retry={reload} />;
  if (!m) return <Loading rows={2} />;

  const state = monitorState(m);
  const cert = certificate(m.cert_expires);
  const failed = (checks ?? []).filter((c) => !c.up);

  async function setPaused(paused: boolean) {
    await api("PUT", `/monitors/${id}`, monitorInput({ ...m!, paused }));
    reload();
    reloadChecks();
    toast(paused ? "Paused. No checks and no alerts until you resume." : "Resumed. Checking now.");
  }

  return (
    <>
      <Link to="/" className="pb-back">← Monitors</Link>
      <PageHeader
        title={<span className="pb-title-with-icon"><SiteIcon url={m.url} size={28} />{monitorName(m)}</span>}
        action={
          <>
            <Button onClick={() => setPaused(!m.paused)}>{m.paused ? "Resume" : "Pause"}</Button>
            <Button onClick={() => setEditing(true)}>Edit</Button>
            <Menu
              trigger={<IconButton bordered aria-label="More actions"><Dots /></IconButton>}
              items={[
                { label: "Open site", onSelect: () => window.open(m.url, "_blank", "noopener") },
                { label: "Status pages", onSelect: () => setPaging(true) },
                { label: "Clear history", onSelect: () => setClearing(true) },
                "separator",
                { label: "Delete", danger: true, onSelect: () => setDeleting(true) },
              ]}
            />
          </>
        }
      >
        {m.name && <span className="pb-page-url">{siteName(m.url)}</span>}
        <Pulse color={stateColor[state]} label={stateLabel[state]} />
        <span className="pb-muted">
          {state === "paused" ? " · not checking" : ` · ${every(m.interval_minutes)}`}
          {m.last_check && ` · checked ${relative(m.last_check.at)}`}
          {cert && <span data-tone={cert.soon ? "warning" : undefined} title={`Until ${cert.date}`}> · {cert.text}</span>}
        </span>
      </PageHeader>

      {state === "down" && m.last_check?.error && (
        <Callout variant="danger" title="This site is down">
          The last check failed: <code>{m.last_check.error}</code>
          {m.last_check.error === "status 404" && <NotFoundHint monitor={m} onEdit={() => setEditing(true)} onChanged={() => { reload(); reloadChecks(); }} />}
        </Callout>
      )}

      <div className="pb-stats">
        <Stat label="24h uptime" value={percent(m.uptime.day)} />
        <Stat label="7-day uptime" value={percent(m.uptime.week)} />
        <Stat label="30-day uptime" value={percent(m.uptime.month)} />
        <Stat label="Response" value={m.last_check?.up ? ms(m.last_check.response_ms) : "–"} tone={m.last_check?.up && slow(m.last_check.response_ms) ? "warning" : undefined} />
      </div>

      <section className="pb-panel">
        {checks ? <ResponseChart checks={checks} /> : <div className="pb-skeleton" style={{ height: 240 }} />}
      </section>

      <section className="pb-panel">
        {days ? <DayBars days={days} /> : <div className="pb-skeleton" style={{ height: 90 }} />}
      </section>

      <section className="pb-panel">
        <div className="pb-panel-title"><h2>Failed checks · 24h</h2></div>
        {checks && failed.length === 0 && <p className="pb-muted">None. Every check passed.</p>}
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
        title={`Delete ${monitorName(m)}?`}
        action="Delete monitor"
        onClose={() => setDeleting(false)}
        onConfirm={async () => {
          await api("DELETE", `/monitors/${id}`);
          toast(`Deleted ${monitorName(m)}`);
          navigate("/");
        }}
      >
        Its check history goes with it. This can't be undone.
      </Confirm>
      <MonitorPagesDialog open={paging} monitor={m} onClose={() => setPaging(false)} />
      <Confirm
        open={clearing}
        title={`Clear the history of ${monitorName(m)}?`}
        action="Clear history"
        onClose={() => setClearing(false)}
        onConfirm={async () => {
          await api("DELETE", `/monitors/${id}/checks`);
          setClearing(false);
          reload();
          reloadChecks();
          reloadDays();
          toast("History cleared. Uptime starts fresh from the next check.");
        }}
      >
        Every past check is deleted, so uptime and charts start over. The monitor and its settings stay.
      </Confirm>
    </>
  );
}

/**
 * A 404 often means the address has no page, not that the server is down:
 * an API or a relay with nothing at its homepage. Offer the health page it
 * has instead, when PingBuddy finds one.
 */
function NotFoundHint({ monitor, onEdit, onChanged }: { monitor: Monitor; onEdit: () => void; onChanged: () => void }) {
  const { data } = useApi<{ url: string }>(`/monitors/${monitor.id}/health-path`, 0);
  if (!data) return null;
  const found = data.url;

  async function watch() {
    await api("PUT", `/monitors/${monitor.id}`, monitorInput({ ...monitor, url: found }));
    toast(`Now watching ${found.replace(/^https?:\/\//, "")}.`, { tone: "success" });
    onChanged();
  }

  return (
    <div className="pb-hint">
      {found ? (
        <>
          <p>The server answers, but has no page at this address. It does have <code>{new URL(found).pathname}</code>, which apps use to say they're fine.</p>
          <Button size="sm" onClick={watch}>Watch {new URL(found).pathname} instead</Button>
        </>
      ) : (
        <>
          <p>The server answers, but has no page at this address. Watch a page that exists, like your app's health check URL.</p>
          <Button size="sm" onClick={onEdit}>Change URL</Button>
        </>
      )}
    </div>
  );
}
