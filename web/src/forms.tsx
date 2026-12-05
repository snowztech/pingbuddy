import { useEffect, useId, useState, type ReactNode } from "react";
import { Button, ChevronDownIcon, DiscordLogo, Field, IconButton, Input, MailIcon, Select, SlackLogo, Switch, Textarea, WebhookIcon, XIcon } from "@snowztech/ui";
import { Dialog, Segmented, toast } from "@snowztech/ui/client";
import { api, useApi, type Channel, type ChannelKind, type Job, type Monitor, type StatusPageConfig } from "./api";
import { intervals, schedules, siteName, withScheme } from "./format";
import { SiteIcon } from "./ui";

/** A dialog around one form: Enter submits, the server's error shows inline, Cancel closes. */
function FormDialog({ open, title, submit, onClose, onSubmit, children }: {
  open: boolean;
  title: string;
  submit: string;
  onClose: () => void;
  onSubmit: () => Promise<void>;
  children: ReactNode;
}) {
  const id = useId();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  useEffect(() => { if (open) setError(undefined); }, [open]);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={title}
      actions={
        <>
          <Button variant="ghost" onClick={onClose}>Cancel</Button>
          <Button variant="primary" type="submit" form={id} disabled={busy}>{busy ? "Saving…" : submit}</Button>
        </>
      }
    >
      <form
        id={id}
        className="pb-form"
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          setError(undefined);
          try {
            await onSubmit();
            onClose();
          } catch (err) {
            setError((err as Error).message);
          } finally {
            setBusy(false);
          }
        }}
      >
        {children}
        {error && <p className="pb-form-error" role="alert">{error}</p>}
      </form>
    </Dialog>
  );
}

export const channelNames: Record<ChannelKind, string> = { email: "Email", discord: "Discord", slack: "Slack", webhook: "Webhook" };

/** The channel's real logo, so a list of channels reads at a glance. */
export function ChannelMark({ kind, size = 16 }: { kind: ChannelKind; size?: number }) {
  if (kind === "discord") return <DiscordLogo size={size} />;
  if (kind === "slack") return <SlackLogo size={size} />;
  if (kind === "webhook") return <WebhookIcon size={size} />;
  return <MailIcon size={size} />;
}

/** "Email · me@example.com", short enough for one line. */
export function channelLabel(c: Channel) {
  if (c.kind === "email") return `Email · ${c.target}`;
  try {
    return `${channelNames[c.kind]} · ${new URL(c.target).host}`;
  } catch {
    return channelNames[c.kind];
  }
}

export function MonitorDialog({ open, monitor, onClose, onSaved }: {
  open: boolean;
  monitor?: Monitor;
  onClose: () => void;
  onSaved: (m: Monitor) => void;
}) {
  const { data: channels } = useApi<Channel[]>("/channels", 0);
  const [url, setUrl] = useState("");
  const [every, setEvery] = useState(5);
  const [status, setStatus] = useState("");
  const [body, setBody] = useState("");
  const [alertAll, setAlertAll] = useState(true);
  const [picked, setPicked] = useState<number[]>([]);
  useEffect(() => {
    if (!open) return;
    setUrl(monitor?.url ?? "");
    setEvery(monitor?.interval_minutes ?? 5);
    setStatus(monitor?.expect_status ? String(monitor.expect_status) : "");
    setBody(monitor?.expect_body ?? "");
    setAlertAll(monitor?.alert_all ?? true);
    setPicked(monitor?.channels ?? []);
  }, [open, monitor]);

  const toggle = (id: number, on: boolean) => setPicked((p) => (on ? [...p, id] : p.filter((x) => x !== id)));

  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title={monitor ? "Edit monitor" : "Add a monitor"}
      submit={monitor ? "Save" : "Start monitoring"}
      onSubmit={async () => {
        const input = {
          url: withScheme(url),
          interval_minutes: every,
          expect_status: Number(status) || 0,
          expect_body: body.trim(),
          paused: monitor?.paused ?? false,
          alert_all: alertAll,
          channels: alertAll ? [] : picked,
        };
        onSaved(monitor ? await api<Monitor>("PUT", `/monitors/${monitor.id}`, input) : await api<Monitor>("POST", "/monitors", input));
      }}
    >
      <Field label="URL" htmlFor="m-url">
        <Input id="m-url" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="example.com" inputMode="url" autoComplete="off" spellCheck={false} required />
      </Field>

      <Field label="Check every" htmlFor="m-every">
        <Select id="m-every" value={every} onChange={(e) => setEvery(Number(e.target.value))}>
          {intervals.map((i) => <option key={i.value} value={i.value}>{i.short}</option>)}
        </Select>
      </Field>

      {channels && channels.length > 0 && (
        <fieldset className="pb-fieldset">
          <legend className="sn-label">Alerts</legend>
          <Segmented<"all" | "some">
            label="Alerts"
            options={[{ value: "all", label: "All channels" }, { value: "some", label: "Choose" }]}
            value={alertAll ? "all" : "some"}
            onChange={(v) => setAlertAll(v === "all")}
          />
          {!alertAll && (
            <div className="pb-choices">
              {channels.map((c) => (
                <label key={c.id} className="pb-choice">
                  <ChannelMark kind={c.kind} />
                  <span>{channelLabel(c)}</span>
                  <Switch checked={picked.includes(c.id)} onChange={(e) => toggle(c.id, e.target.checked)} aria-label={channelLabel(c)} />
                </label>
              ))}
              {picked.length === 0 && <p className="pb-warn-text">No channel picked, so nobody hears about this one.</p>}
            </div>
          )}
        </fieldset>
      )}

      <details className="pb-advanced" open={!!(monitor?.expect_status || monitor?.expect_body)}>
        <summary>Advanced</summary>
        <div className="pb-form">
          <Field label="Expected status" htmlFor="m-status" hint="Empty means any status below 400.">
            <Input id="m-status" value={status} onChange={(e) => setStatus(e.target.value.replace(/\D/g, ""))} placeholder="200" inputMode="numeric" maxLength={3} />
          </Field>
          <Field label="Page must contain" htmlFor="m-body">
            <Input id="m-body" value={body} onChange={(e) => setBody(e.target.value)} placeholder="ok" autoComplete="off" />
          </Field>
        </div>
      </details>
    </FormDialog>
  );
}

export function JobDialog({ open, job, onClose, onSaved }: {
  open: boolean;
  job?: Job;
  onClose: () => void;
  onSaved: (j: Job) => void;
}) {
  const [url, setUrl] = useState("");
  const [preset, setPreset] = useState(schedules[1].value);
  const [cron, setCron] = useState("");
  useEffect(() => {
    if (!open) return;
    setUrl(job?.url ?? "");
    const known = !job || schedules.some((s) => s.value === job.schedule);
    setPreset(known ? job?.schedule ?? schedules[1].value : "custom");
    setCron(known ? "" : job!.schedule);
  }, [open, job]);

  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title={job ? "Edit job" : "Schedule a job"}
      submit={job ? "Save" : "Schedule"}
      onSubmit={async () => {
        const input = { url: withScheme(url), schedule: preset === "custom" ? cron.trim() : preset, enabled: job?.enabled ?? true };
        onSaved(job ? await api<Job>("PUT", `/jobs/${job.id}`, input) : await api<Job>("POST", "/jobs", input));
      }}
    >
      <Field label="URL to call" htmlFor="j-url" hint="A GET request. Any status below 400 is a success.">
        <Input id="j-url" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="example.com/cron/cleanup" inputMode="url" autoComplete="off" spellCheck={false} required />
      </Field>
      <Field label="Run" htmlFor="j-when">
        <Select id="j-when" value={preset} onChange={(e) => setPreset(e.target.value)}>
          {schedules.map((s) => <option key={s.value} value={s.value}>{s.label.toLowerCase()}</option>)}
          <option value="custom">on a custom schedule…</option>
        </Select>
      </Field>
      {preset === "custom" && (
        <Field label="Cron expression" htmlFor="j-cron" hint="minute · hour · day · month · weekday, in server time">
          <Input id="j-cron" className="pb-mono" value={cron} onChange={(e) => setCron(e.target.value)} placeholder="30 2 * * *" autoComplete="off" spellCheck={false} required />
        </Field>
      )}
    </FormDialog>
  );
}

const kinds: { value: ChannelKind; label: string; field: string; placeholder: string; hint: string }[] = [
  { value: "email", label: "Email", field: "Email address", placeholder: "you@example.com", hint: "Needs SMTP on the server." },
  { value: "discord", label: "Discord", field: "Webhook URL", placeholder: "https://discord.com/api/webhooks/…", hint: "Channel settings → Integrations → Webhooks." },
  { value: "slack", label: "Slack", field: "Webhook URL", placeholder: "https://hooks.slack.com/services/…", hint: "An incoming webhook from your Slack app." },
  { value: "webhook", label: "Webhook", field: "URL", placeholder: "https://example.com/hooks/pingbuddy", hint: "Gets a JSON POST on every alert." },
];

export function ChannelDialog({ open, start = "email", onClose, onSaved }: { open: boolean; start?: ChannelKind; onClose: () => void; onSaved: (c: Channel) => void }) {
  const [kind, setKind] = useState<ChannelKind>(start);
  const [target, setTarget] = useState("");
  useEffect(() => { if (open) { setTarget(""); setKind(start); } }, [open, start]);
  const k = kinds.find((x) => x.value === kind)!;

  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title="Add an alert channel"
      submit="Add channel"
      onSubmit={async () => onSaved(await api<Channel>("POST", "/channels", { kind, target: target.trim() }))}
    >
      <Segmented<ChannelKind> label="Channel type" options={kinds.map((x) => ({ value: x.value, label: <span className="pb-kind"><ChannelMark kind={x.value} size={14} />{x.label}</span> }))} value={kind} onChange={(v) => { setKind(v); setTarget(""); }} />
      <Field label={k.field} htmlFor="c-target" hint={k.hint}>
        <Input
          id="c-target"
          type={kind === "email" ? "email" : "url"}
          value={target}
          onChange={(e) => setTarget(e.target.value)}
          placeholder={k.placeholder}
          autoComplete="off"
          spellCheck={false}
          required
        />
      </Field>
    </FormDialog>
  );
}

type Picked = { monitor_id: number; name: string };

/** Create or edit a status page: what it's called, where it lives, and what it shows. */
export function StatusPageDialog({ open, page, monitors, start, onClose, onSaved }: {
  open: boolean;
  page?: StatusPageConfig;
  monitors: Monitor[];
  /** A monitor a new page starts with. */
  start?: number;
  onClose: () => void;
  onSaved: (p: StatusPageConfig) => void;
}) {
  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [description, setDescription] = useState("");
  const [logo, setLogo] = useState("");
  const [site, setSite] = useState("");
  const [picked, setPicked] = useState<Picked[]>([]);

  useEffect(() => {
    if (!open) return;
    setTitle(page?.title ?? "");
    setSlug(page?.slug ?? "");
    setDescription(page?.description ?? "");
    setLogo(page?.logo_url ?? "");
    setSite(page?.site_url ?? "");
    const first = start ?? (monitors.length === 1 ? monitors[0].id : undefined);
    setPicked(page?.monitors ?? (first ? [{ monitor_id: first, name: "" }] : []));
  }, [open, page, monitors, start]);

  const byID = new Map(monitors.map((m) => [m.id, m]));
  const rest = monitors.filter((m) => !picked.some((p) => p.monitor_id === m.id));
  const move = (i: number, by: number) => setPicked((list) => {
    const next = [...list];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    return next;
  });

  return (
    <FormDialog
      open={open}
      title={page ? "Edit status page" : "New status page"}
      submit={page ? "Save" : "Create page"}
      onClose={onClose}
      onSubmit={async () => {
        const body = { title, slug, description, logo_url: withScheme(logo.trim()), site_url: withScheme(site.trim()), monitors: picked.filter((p) => byID.has(p.monitor_id)) };
        onSaved(await api<StatusPageConfig>(page ? "PUT" : "POST", page ? `/status-pages/${page.id}` : "/status-pages", body));
      }}
    >
      <Field label="Title" htmlFor="sp-title">
        <Input id="sp-title" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Acme status" maxLength={60} required autoFocus />
      </Field>
      <Field label="Address" htmlFor="sp-slug" hint={slug ? undefined : "Made from the title if you leave it empty."}>
        <div className="pb-prefixed">
          <span>/status/</span>
          <Input id="sp-slug" value={slug} onChange={(e) => setSlug(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, "-"))} placeholder="acme" maxLength={40} />
        </div>
      </Field>

      <Field label="Monitors" hint={picked.length ? "Name them the way visitors know them, like API or Website." : undefined}>
        <div className="pb-picked">
          {picked.length > 0 && <div className="pb-picked-list">
          {picked.map((p, i) => {
            const m = byID.get(p.monitor_id);
            if (!m) return null;
            return (
              <div key={p.monitor_id} className="pb-picked-row">
                <SiteIcon url={m.url} size={16} />
                <Input
                  value={p.name}
                  placeholder={siteName(m.url)}
                  aria-label={`Name for ${siteName(m.url)}`}
                  maxLength={40}
                  onChange={(e) => setPicked((list) => list.map((x) => (x.monitor_id === p.monitor_id ? { ...x, name: e.target.value } : x)))}
                />
                <IconButton size="sm" aria-label="Move up" disabled={i === 0} onClick={() => move(i, -1)}><ChevronDownIcon size={14} className="pb-flip" /></IconButton>
                <IconButton size="sm" aria-label="Move down" disabled={i === picked.length - 1} onClick={() => move(i, 1)}><ChevronDownIcon size={14} /></IconButton>
                <IconButton size="sm" aria-label={`Remove ${siteName(m.url)}`} onClick={() => setPicked((list) => list.filter((x) => x.monitor_id !== p.monitor_id))}><XIcon size={14} /></IconButton>
              </div>
            );
          })}
          </div>}
          {rest.length > 0 && (
            <Select
              aria-label="Add a monitor"
              value=""
              onChange={(e) => setPicked((list) => [...list, { monitor_id: Number(e.target.value), name: "" }])}
            >
              <option value="" disabled>{picked.length ? "Add another monitor…" : "Add a monitor…"}</option>
              {rest.map((m) => <option key={m.id} value={m.id}>{siteName(m.url)}</option>)}
            </Select>
          )}
          {monitors.length === 0 && <p className="pb-muted">Add a monitor first.</p>}
        </div>
      </Field>

      <details className="pb-advanced" open={!!(page?.description || page?.logo_url || page?.site_url)}>
        <summary>Customize</summary>
        <div className="pb-form">
          <Field label="Logo" htmlFor="sp-logo" hint="A link to an image. Shown next to the title.">
            <div className="pb-logo-field">
              <span className="pb-logo-preview">{logo.trim() ? <img src={withScheme(logo.trim())} alt="" /> : null}</span>
              <Input id="sp-logo" value={logo} onChange={(e) => setLogo(e.target.value)} placeholder="https://acme.com/logo.svg" />
            </div>
          </Field>
          <Field label="Website" htmlFor="sp-site" hint="Visitors get a link back to it.">
            <Input id="sp-site" value={site} onChange={(e) => setSite(e.target.value)} placeholder="https://acme.com" />
          </Field>
          <Field label="Description" htmlFor="sp-desc" hint="Shown above the status.">
            <Textarea id="sp-desc" value={description} onChange={(e) => setDescription(e.target.value)} rows={2} maxLength={200} placeholder="Live status of the Acme apps." />
          </Field>
        </div>
      </details>
    </FormDialog>
  );
}

export function PasswordDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  useEffect(() => { if (open) { setCurrent(""); setNext(""); } }, [open]);

  return (
    <FormDialog
      open={open}
      title="Change password"
      submit="Change password"
      onClose={onClose}
      onSubmit={async () => {
        await api("PUT", "/me/password", { current, new: next });
        toast("Password changed. Other devices are signed out.", { tone: "success" });
      }}
    >
      <Field label="Current password" htmlFor="pw-current">
        <Input id="pw-current" type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} required autoFocus />
      </Field>
      <Field label="New password" htmlFor="pw-new" hint="At least 8 characters.">
        <Input id="pw-new" type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} minLength={8} required />
      </Field>
    </FormDialog>
  );
}

/** Switch a monitor on and off the status pages, or start a page with it. */
export function MonitorPagesDialog({ open, monitor, onClose }: { open: boolean; monitor: Monitor; onClose: () => void }) {
  const { data: pages, reload } = useApi<StatusPageConfig[]>("/status-pages", 0);
  const [creating, setCreating] = useState(false);

  async function toggle(p: StatusPageConfig, on: boolean) {
    const monitors = on ? [...p.monitors, { monitor_id: monitor.id, name: "" }] : p.monitors.filter((m) => m.monitor_id !== monitor.id);
    await api("PUT", `/status-pages/${p.id}`, { ...p, monitors });
    reload();
  }

  return (
    <>
      <Dialog
        open={open && !creating}
        onClose={onClose}
        title="Status pages"
        actions={
          <>
            <Button variant="ghost" onClick={() => setCreating(true)}>New page</Button>
            <Button variant="primary" onClick={onClose}>Done</Button>
          </>
        }
      >
        {pages?.length === 0 && <p className="pb-muted">No status pages yet. Start one with this monitor on it.</p>}
        {pages && pages.length > 0 && (
          <div className="pb-choices">
            {pages.map((p) => (
              <label key={p.id} className="pb-choice">
                <span>{p.title}</span>
                <Switch checked={p.monitors.some((m) => m.monitor_id === monitor.id)} onChange={(e) => toggle(p, e.target.checked)} aria-label={p.title} />
              </label>
            ))}
          </div>
        )}
      </Dialog>
      <StatusPageDialog
        open={open && creating}
        monitors={[monitor]}
        start={monitor.id}
        onClose={() => setCreating(false)}
        onSaved={(p) => {
          reload();
          toast(`${p.title} is live at /status/${p.slug}`, { tone: "success" });
        }}
      />
    </>
  );
}
