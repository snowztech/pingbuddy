import { useState } from "react";
import { Button, Field, IconButton, Input, Select, Switch } from "@snowztech/ui";
import { TrashIcon } from "@snowztech/ui";
import { CopyButton, toast } from "@snowztech/ui/client";
import { api, useApi, type Channel, type ChannelKind, type DataInfo, type Monitor, type StatusPage } from "../api";
import { bytes, count, dateTime, siteName } from "../format";
import { ChannelDialog, ChannelMark, channelNames as names } from "../forms";
import { Confirm, Loading, LoadError, PageHeader, SiteIcon, Stat } from "../ui";

const kinds: ChannelKind[] = ["email", "discord", "slack", "webhook"];

// Webhook URLs carry their secret in the path, so show only where they go.
function shown(c: Channel) {
  if (c.kind === "email") return c.target;
  try {
    return `${new URL(c.target).host}/…`;
  } catch {
    return c.target;
  }
}

export function SettingsPage() {
  const { data: channels, error, reload } = useApi<Channel[]>("/channels", 0);
  const [adding, setAdding] = useState(false);
  const [start, setStart] = useState<ChannelKind>("email");
  const [removing, setRemoving] = useState<Channel>();
  const [testing, setTesting] = useState<number>();

  async function test(c: Channel) {
    setTesting(c.id);
    try {
      await api("POST", `/channels/${c.id}/test`);
      toast(`Test sent to ${names[c.kind]}. Check that it arrived.`, { tone: "success" });
    } catch (err) {
      toast(`${names[c.kind]} refused the test: ${(err as Error).message}`, { tone: "danger", duration: 8000 });
    } finally {
      setTesting(undefined);
    }
  }

  return (
    <>
      <PageHeader title="Settings" />

      <section className="pb-panel">
        <div className="pb-panel-head">
          <div>
            <h2>Alerts</h2>
            <p className="pb-muted">Monitors alert all of these when they go down and come back, unless a monitor picks its own.</p>
          </div>
          {channels && channels.length > 0 && <Button onClick={() => setAdding(true)}>Add channel</Button>}
        </div>

        {error && !channels && <LoadError error={error} retry={reload} />}
        {!channels && !error && <Loading rows={1} />}
        {channels?.length === 0 && (
          <div className="pb-empty pb-empty--inline">
            <p>Where should PingBuddy tell you about an outage?</p>
            <div className="pb-kinds">
              {kinds.map((k) => (
                <button key={k} type="button" className="pb-kind-card" onClick={() => { setStart(k); setAdding(true); }}>
                  <ChannelMark kind={k} size={24} />
                  {names[k]}
                </button>
              ))}
            </div>
          </div>
        )}
        {channels && channels.length > 0 && (
          <ul className="pb-list pb-list--flat">
            {channels.map((c) => {
              return (
                <li key={c.id} className="pb-row">
                  <span className="pb-channel-icon"><ChannelMark kind={c.kind} size={18} /></span>
                  <span className="pb-row-main">
                    <span className="pb-row-title">{names[c.kind]}</span>
                    <span className="pb-row-sub">{shown(c)}</span>
                  </span>
                  <Button size="sm" disabled={testing === c.id} onClick={() => test(c)}>{testing === c.id ? "Sending…" : "Send test"}</Button>
                  <IconButton size="sm" aria-label={`Remove ${names[c.kind]} channel`} onClick={() => setRemoving(c)}><TrashIcon size={14} /></IconButton>
                </li>
              );
            })}
          </ul>
        )}
      </section>

      <StatusPanel />

      <DataPanel />

      <ChannelDialog
        open={adding}
        start={start}
        onClose={() => setAdding(false)}
        onSaved={(c) => { reload(); toast(`${names[c.kind]} added. Send a test to make sure it arrives.`, { tone: "success" }); }}
      />
      <Confirm
        open={!!removing}
        title="Remove this channel?"
        action="Remove"
        onClose={() => setRemoving(undefined)}
        onConfirm={async () => {
          await api("DELETE", `/channels/${removing!.id}`);
          setRemoving(undefined);
          reload();
          toast("Channel removed");
        }}
      >
        PingBuddy stops sending alerts to {removing && shown(removing)}.
      </Confirm>
    </>
  );
}

const keepFor = [
  { days: 7, label: "7 days" },
  { days: 30, label: "30 days" },
  { days: 90, label: "90 days" },
  { days: 180, label: "6 months" },
  { days: 365, label: "1 year" },
];

function DataPanel() {
  const { data, error, reload } = useApi<DataInfo>("/data", 60_000);
  const [shorter, setShorter] = useState<number>();
  const [wiping, setWiping] = useState(false);

  async function save(days: number) {
    await api("PUT", "/data", { retention_days: days });
    reload();
    toast(`History is kept for ${label(days)}`, { tone: "success" });
  }
  const label = (days: number) => keepFor.find((k) => k.days === days)?.label ?? `${days} days`;
  const options = data && !keepFor.some((k) => k.days === data.retention_days)
    ? [...keepFor, { days: data.retention_days, label: label(data.retention_days) }].sort((a, b) => a.days - b.days)
    : keepFor;

  return (
    <section className="pb-panel">
      <div className="pb-panel-head">
        <div>
          <h2>Data</h2>
          <p className="pb-muted">Everything lives in one SQLite file on your server.</p>
        </div>
        <Button href="/api/data/backup" download>Download backup</Button>
      </div>

      {error && !data && <LoadError error={error} retry={reload} />}
      {!data && !error && <Loading rows={1} />}
      {data && (
        <div className="pb-form">
          <div className="pb-stats">
            <Stat label="Database" value={bytes(data.size_bytes)} />
            <Stat label="Checks" value={count(data.checks)} />
            <Stat label="Job runs" value={count(data.job_runs)} />
          </div>

          <Field label="Keep history for" htmlFor="d-keep" hint={data.oldest_check ? `Oldest check: ${dateTime(data.oldest_check)}` : "No checks yet."}>
            <Select
              id="d-keep"
              value={data.retention_days}
              onChange={(e) => {
                const days = Number(e.target.value);
                if (days < data.retention_days) setShorter(days);
                else save(days);
              }}
            >
              {options.map((k) => <option key={k.days} value={k.days}>{k.label}</option>)}
            </Select>
          </Field>

          <Field label="Location" hint="Set with DATA_DIR. To restore, stop PingBuddy, put a backup here as pingbuddy.db, and start it again.">
            <code className="pb-path">{data.dir}</code>
          </Field>

          <div className="pb-danger-row">
            <div>
              <b>Delete all history</b>
              <p className="pb-muted">Every check and job run. Monitors, jobs, channels and your account stay.</p>
            </div>
            <Button variant="danger" onClick={() => setWiping(true)} disabled={!data.checks && !data.job_runs}>Delete history</Button>
          </div>
        </div>
      )}

      <Confirm
        open={wiping}
        title="Delete all history?"
        action="Delete all history"
        onClose={() => setWiping(false)}
        onConfirm={async () => {
          await api("DELETE", "/data/history");
          setWiping(false);
          reload();
          toast("History deleted. Uptime starts fresh from the next check.");
        }}
      >
        Every check and job run is deleted, so uptime and charts start over. Download a backup first if you might want them.
      </Confirm>

      <Confirm
        open={shorter != null}
        title={`Keep only ${shorter != null ? label(shorter) : ""}?`}
        action="Delete older history"
        onClose={() => setShorter(undefined)}
        onConfirm={async () => {
          await save(shorter!);
          setShorter(undefined);
        }}
      >
        Checks and job runs older than that are deleted within the hour. Download a backup first if you might want them.
      </Confirm>
    </section>
  );
}

function StatusPanel() {
  const { data: monitors, error, reload } = useApi<Monitor[]>("/monitors");
  const { data: page, reload: reloadPage } = useApi<StatusPage>("/status");
  const [title, setTitle] = useState<string>();
  const link = `${location.origin}/status`;
  const shown = monitors?.filter((m) => m.public).map((m) => m.id) ?? [];

  async function save(next: { title?: string; monitors?: number[] }) {
    await api("PUT", "/status", { title: next.title ?? page?.title, monitors: next.monitors ?? shown });
    reload();
    reloadPage();
  }

  return (
    <section className="pb-panel">
      <div className="pb-panel-head">
        <div>
          <h2>Status page</h2>
          <p className="pb-muted">A public page with the uptime of the sites you pick.</p>
        </div>
        {shown.length > 0 && <Button href="/status" target="_blank" rel="noopener">Open page</Button>}
      </div>

      {error && !monitors && <LoadError error={error} retry={reload} />}
      {(!monitors || !page) && !error && <Loading rows={1} />}
      {monitors && page && monitors.length === 0 && <p className="pb-muted">Add a monitor first, then pick it here.</p>}
      {monitors && page && monitors.length > 0 && (
        <div className="pb-form">
          <Field label="Title" htmlFor="s-title">
            <Input
              id="s-title"
              value={title ?? page.title}
              maxLength={60}
              onChange={(e) => setTitle(e.target.value)}
              onBlur={async () => {
                if (title == null || title.trim() === page.title) return;
                await save({ title });
                setTitle(undefined);
                toast("Title saved", { tone: "success" });
              }}
              onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
            />
          </Field>

          <Field label="Shown on the page">
            <div className="pb-choices">
              {monitors.map((m) => (
                <label key={m.id} className="pb-choice">
                  <SiteIcon url={m.url} size={16} />
                  <span>{siteName(m.url)}</span>
                  <Switch
                    checked={m.public}
                    aria-label={siteName(m.url)}
                    onChange={(e) => save({ monitors: e.target.checked ? [...shown, m.id] : shown.filter((id) => id !== m.id) })}
                  />
                </label>
              ))}
            </div>
          </Field>

          <Field label="Link" hint="Anyone with it can see the page. Visitors see names and uptime, never full URLs or errors.">
            <div className="pb-link">
              <code className="pb-path">{link}</code>
              <CopyButton value={link} />
            </div>
          </Field>
        </div>
      )}
    </section>
  );
}
