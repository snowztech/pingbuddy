import { useEffect, useId, useState, type ReactNode } from "react";
import { ArrowUpRightIcon, Button, DiscordLogo, Field, Input, MailIcon, Select, SlackLogo, Switch, Textarea, WebhookIcon } from "@snowztech/ui";
import { Dialog, Segmented, toast } from "@snowztech/ui/client";
import { api, statusPageURL, useApi, type Channel, type ChannelKind, type EmailSetup, type Job, type Monitor, type StatusPageConfig } from "./api";
import { graces, intervals, schedules, siteName, withScheme } from "./format";
import { navigate } from "./router";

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

/** The name it was given, or its kind. */
export const channelName = (c: Channel) => c.name || channelNames[c.kind];

/** "#ops · discord.com", short enough for one line. Never the full webhook link: it works like a password. */
export function channelLabel(c: Channel) {
  if (c.kind === "email") return `${channelName(c)} · ${c.target}`;
  try {
    return `${channelName(c)} · ${new URL(c.target).host}`;
  } catch {
    return channelName(c);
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
  const [name, setName] = useState("");
  const [every, setEvery] = useState(5);
  const [status, setStatus] = useState("");
  const [body, setBody] = useState("");
  const [alertAll, setAlertAll] = useState(true);
  const [picked, setPicked] = useState<number[]>([]);
  useEffect(() => {
    if (!open) return;
    setUrl(monitor?.url ?? "");
    setName(monitor?.name ?? "");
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
          name: name.trim(),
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
      <Field label="Name" htmlFor="m-name" hint="Optional. Shown instead of the URL, in alerts too.">
        <Input id="m-name" value={name} onChange={(e) => setName(e.target.value)} placeholder={url ? siteName(withScheme(url)) : "Website"} maxLength={80} autoComplete="off" />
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
  const [kind, setKind] = useState<"call" | "heartbeat">("call");
  const [name, setName] = useState("");
  const [grace, setGrace] = useState(60);
  const [url, setUrl] = useState("");
  const [method, setMethod] = useState<Job["method"]>("GET");
  const [body, setBody] = useState("");
  const [headers, setHeaders] = useState("");
  const [preset, setPreset] = useState(schedules[1].value);
  const [cron, setCron] = useState("");
  const heartbeat = kind === "heartbeat";
  useEffect(() => {
    if (!open) return;
    setKind(job?.token ? "heartbeat" : "call");
    setName(job?.name ?? "");
    setGrace(job?.grace_minutes || 60);
    setUrl(job?.url ?? "");
    setMethod(job?.method ?? "GET");
    setBody(job?.body ?? "");
    setHeaders(job?.headers ?? "");
    // The dialog focuses its first control. Typing the URL or the name comes first.
    requestAnimationFrame(() => document.getElementById(job?.token ? "j-name" : "j-url")?.focus());
    const known = !job || schedules.some((s) => s.value === job.schedule);
    setPreset(known ? job?.schedule ?? schedules[1].value : "custom");
    setCron(known ? "" : job!.schedule);
  }, [open, job]);

  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title={job ? (heartbeat ? "Edit heartbeat" : "Edit job") : "Add a job"}
      submit={job ? "Save" : heartbeat ? "Add heartbeat" : "Schedule"}
      onSubmit={async () => {
        const schedule = preset === "custom" ? cron.trim() : preset;
        const enabled = job?.enabled ?? true;
        const input = heartbeat
          ? { kind, name, schedule, grace_minutes: grace, enabled }
          : { kind, url: withScheme(url), method, body: method === "POST" ? body : "", headers, schedule, enabled };
        onSaved(job ? await api<Job>("PUT", `/jobs/${job.id}`, input) : await api<Job>("POST", "/jobs", input));
      }}
    >
      {!job && (
        <Segmented<"call" | "heartbeat">
          label="Kind of job"
          options={[{ value: "call", label: "Call a URL" }, { value: "heartbeat", label: "Wait for a ping" }]}
          value={kind}
          onChange={(v) => {
            setKind(v);
            // Most cron jobs worth watching run daily, like backups.
            setPreset(v === "heartbeat" ? "0 0 * * *" : schedules[1].value);
            requestAnimationFrame(() => document.getElementById(v === "heartbeat" ? "j-name" : "j-url")?.focus()); }}
        />
      )}
      {heartbeat ? (
        <Field label="Name" htmlFor="j-name" hint="Your job pings PingBuddy each time it works.">
          <Input id="j-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Nightly backup" maxLength={60} autoComplete="off" required />
        </Field>
      ) : <>
      <Field label="URL to call" htmlFor="j-url" hint="Any status below 400 is a success.">
        <div className="pb-request">
          <Select aria-label="Method" value={method} onChange={(e) => setMethod(e.target.value as Job["method"])}>
            <option>GET</option>
            <option>POST</option>
          </Select>
          <Input id="j-url" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="example.com/cron/cleanup" inputMode="url" autoComplete="off" spellCheck={false} required />
        </div>
      </Field>
      {method === "POST" && (
        <Field label="Body" htmlFor="j-body" hint="Optional. Sent as JSON when it's valid JSON, as plain text otherwise.">
          <Textarea id="j-body" className="pb-mono" value={body} onChange={(e) => setBody(e.target.value)} rows={4} placeholder={'{"task": "cleanup"}'} spellCheck={false} />
        </Field>
      )}
      <details className="pb-advanced" open={!!job?.headers}>
        <summary>Headers</summary>
        <div className="pb-form">
          <div className="sn-field">
            <Textarea aria-label="Headers" aria-describedby="j-headers-hint" className="pb-mono" value={headers} onChange={(e) => setHeaders(e.target.value)} rows={3} placeholder="Authorization: Bearer …" autoComplete="off" spellCheck={false} />
            <p id="j-headers-hint" className="sn-hint">One per line, for a token or a secret your endpoint checks.</p>
          </div>
        </div>
      </details>
      </>}
      <Field label={heartbeat ? "Runs" : "Run"} htmlFor="j-when" hint={heartbeat ? "The same schedule as the job. A missed ping alerts every channel." : "A failed run alerts every channel, and so does the next one that works."}>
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
      {heartbeat && (
        <Field label="Late after" htmlFor="j-grace" hint="How long a run can take before its ping counts as missed.">
          <Select id="j-grace" value={grace} onChange={(e) => setGrace(Number(e.target.value))}>
            {graces.map((g) => <option key={g.value} value={g.value}>{g.label}</option>)}
            {!graces.some((g) => g.value === grace) && <option value={grace}>{grace} minutes</option>}
          </Select>
        </Field>
      )}
    </FormDialog>
  );
}

const kinds: { value: ChannelKind; label: string; field: string; placeholder: string; hint: string }[] = [
  { value: "email", label: "Email", field: "Email address", placeholder: "you@example.com", hint: "Where the alerts go." },
  { value: "discord", label: "Discord", field: "Webhook URL", placeholder: "https://discord.com/api/webhooks/…", hint: "Channel settings → Integrations → Webhooks." },
  { value: "slack", label: "Slack", field: "Webhook URL", placeholder: "https://hooks.slack.com/services/…", hint: "An incoming webhook from your Slack app." },
  { value: "webhook", label: "Webhook", field: "URL", placeholder: "https://example.com/hooks/pingbuddy", hint: "Gets a JSON POST on every alert." },
];

type Sending = { provider: "resend" | "smtp"; from: string; key: string; host: string; port: string; username: string; password: string };

function sendingFrom(e?: EmailSetup): Sending {
  return { provider: e?.provider ?? "resend", from: e?.from ?? "", key: "", host: e?.smtp_host ?? "", port: String(e?.smtp_port || 587), username: e?.smtp_username ?? "", password: "" };
}

/** Saves how PingBuddy sends email. The server sends a test to testTo first and refuses a setup that can't send. */
function saveSending(s: Sending, testTo = "") {
  return api<EmailSetup>("PUT", "/email", {
    provider: s.provider, from: s.from.trim(), resend_api_key: s.key, smtp_host: s.host, smtp_port: Number(s.port) || 0,
    smtp_username: s.username, smtp_password: s.password, test_to: testTo,
  });
}

/** Resend or SMTP details. saved means a key or password is already stored and may be left empty. */
function SendingFields({ value, onChange, saved }: { value: Sending; onChange: (s: Sending) => void; saved: boolean }) {
  const set = (k: keyof Sending) => (e: { target: { value: string } }) => onChange({ ...value, [k]: e.target.value });
  const keep = saved ? "Leave empty to keep the saved one." : undefined;
  return (
    <>
      <Segmented<Sending["provider"]> label="Send with" options={[{ value: "resend", label: "Resend" }, { value: "smtp", label: "SMTP server" }]} value={value.provider} onChange={(provider) => onChange({ ...value, provider })} />
      {value.provider === "resend" ? (
        <Field label="Resend API key" htmlFor="m-key" hint={keep ?? <>From <a className="pb-link" href="https://resend.com/api-keys" target="_blank" rel="noopener">resend.com/api-keys</a>.</>}>
          <Input id="m-key" type="password" value={value.key} onChange={set("key")} placeholder="re_…" autoComplete="off" spellCheck={false} required={!saved} />
        </Field>
      ) : (
        <>
          <div className="pb-pair">
            <Field label="SMTP server" htmlFor="m-host">
              <Input id="m-host" value={value.host} onChange={set("host")} placeholder="smtp.example.com" autoComplete="off" spellCheck={false} required />
            </Field>
            <Field label="Port" htmlFor="m-port">
              <Input id="m-port" type="number" min={1} max={65535} value={value.port} onChange={set("port")} required />
            </Field>
          </div>
          <Field label="Username" htmlFor="m-user">
            <Input id="m-user" value={value.username} onChange={set("username")} autoComplete="off" spellCheck={false} />
          </Field>
          <Field label="Password" htmlFor="m-pass" hint={keep}>
            <Input id="m-pass" type="password" value={value.password} onChange={set("password")} autoComplete="off" />
          </Field>
        </>
      )}
      <Field label="From address" htmlFor="m-from" hint={value.provider === "resend" ? "On a domain you verified in Resend." : "An address your SMTP server may send from."}>
        <Input id="m-from" type="email" value={value.from} onChange={set("from")} placeholder="alerts@your-domain.com" autoComplete="off" required />
      </Field>
    </>
  );
}

/** Set up or change how PingBuddy sends email, from Settings. */
export function EmailSetupDialog({ open, email, onClose, onSaved }: { open: boolean; email?: EmailSetup; onClose: () => void; onSaved: () => void }) {
  const [sending, setSending] = useState(sendingFrom(email));
  useEffect(() => { if (open) setSending(sendingFrom(email)); }, [open, email]);
  const saved = email?.source === "dashboard";
  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title="Email sending"
      submit="Send a test and save"
      onSubmit={async () => {
        await saveSending(sending);
        toast("Saved. A test email is on its way to you.", { tone: "success" });
        onSaved();
      }}
    >
      <p className="pb-muted">Saving sends you a test email first.</p>
      <SendingFields value={sending} onChange={setSending} saved={saved && sending.provider === email?.provider} />
    </FormDialog>
  );
}

export function ChannelDialog({ open, start = "email", onClose, onSaved }: { open: boolean; start?: ChannelKind; onClose: () => void; onSaved: (c: Channel) => void }) {
  const [kind, setKind] = useState<ChannelKind>(start);
  const [target, setTarget] = useState("");
  const [name, setName] = useState("");
  const [sending, setSending] = useState(sendingFrom());
  const { data: email } = useApi<EmailSetup>("/email", 0);
  useEffect(() => { if (open) { setTarget(""); setName(""); setKind(start); setSending(sendingFrom()); } }, [open, start]);
  const k = kinds.find((x) => x.value === kind)!;
  // Sending is asked here only the first time, where it's needed, so nobody
  // has to know about it before they want email alerts.
  const needsSending = kind === "email" && email?.source === "";

  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title="Add an alert channel"
      submit={needsSending ? "Send a test and add" : "Add channel"}
      onSubmit={async () => {
        if (needsSending) await saveSending(sending, target.trim());
        onSaved(await api<Channel>("POST", "/channels", { kind, target: target.trim(), name: name.trim() }));
      }}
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
      <Field label="Name" htmlFor="c-name" hint="Optional. Helps when you have more than one.">
        <Input id="c-name" value={name} onChange={(e) => setName(e.target.value)} placeholder={kind === "email" ? "Work" : "#ops"} maxLength={40} autoComplete="off" />
      </Field>
      {needsSending && (
        <div className="pb-subform">
          <div className="pb-subform-head">
            <b>How PingBuddy sends it</b>
            <span>A one-time setup, also used for password reset codes. Change it later in Settings → Email.</span>
          </div>
          <SendingFields value={sending} onChange={setSending} saved={false} />
        </div>
      )}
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
  async function toggle(p: StatusPageConfig, on: boolean) {
    const monitors = on ? [...p.monitors, { monitor_id: monitor.id, name: "" }] : p.monitors.filter((m) => m.monitor_id !== monitor.id);
    await api("PUT", `/status-pages/${p.id}`, { ...p, monitors });
    reload();
  }

  return (
    <>
      <Dialog
        open={open}
        onClose={onClose}
        title="Status pages"
        actions={
          <>
            <Button variant="ghost" onClick={() => navigate(`/status-pages/new?monitor=${monitor.id}`)}>New page</Button>
            <Button variant="primary" onClick={onClose}>Done</Button>
          </>
        }
      >
        {pages?.length === 0 && <p className="pb-muted">No status pages yet. Start one with this monitor on it.</p>}
        {pages && pages.length > 0 && (
          <div className="pb-choices">
            {pages.map((p) => {
              const on = p.monitors.some((m) => m.monitor_id === monitor.id);
              return (
              <label key={p.id} className="pb-choice">
                <span>
                  {p.title}
                  {on && <a className="pb-link pb-choice-link" href={statusPageURL(p)} target="_blank" rel="noopener" aria-label={`Open ${p.title}`}><ArrowUpRightIcon size={12} /></a>}
                </span>
                <Switch checked={on} onChange={(e) => toggle(p, e.target.checked)} aria-label={p.title} />
              </label>
              );
            })}
          </div>
        )}
      </Dialog>

    </>
  );
}
