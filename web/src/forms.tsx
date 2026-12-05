import { useEffect, useId, useState, type ReactNode } from "react";
import { Button, Field, Input, Select } from "@snowztech/ui";
import { Dialog, Segmented } from "@snowztech/ui/client";
import { api, type Channel, type ChannelKind, type Job, type Monitor } from "./api";
import { intervals, schedules, withScheme } from "./format";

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

export function MonitorDialog({ open, monitor, onClose, onSaved }: {
  open: boolean;
  monitor?: Monitor;
  onClose: () => void;
  onSaved: (m: Monitor) => void;
}) {
  const [url, setUrl] = useState("");
  const [every, setEvery] = useState(5);
  const [status, setStatus] = useState("");
  const [body, setBody] = useState("");
  useEffect(() => {
    if (!open) return;
    setUrl(monitor?.url ?? "");
    setEvery(monitor?.interval_minutes ?? 5);
    setStatus(monitor?.expect_status ? String(monitor.expect_status) : "");
    setBody(monitor?.expect_body ?? "");
  }, [open, monitor]);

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
        };
        onSaved(monitor ? await api<Monitor>("PUT", `/monitors/${monitor.id}`, input) : await api<Monitor>("POST", "/monitors", input));
      }}
    >
      <Field label="URL" htmlFor="m-url" hint="The page PingBuddy loads. A health endpoint works best.">
        <Input id="m-url" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://example.com" inputMode="url" autoComplete="off" spellCheck={false} required />
      </Field>
      <Field label="Check" htmlFor="m-every">
        <Select id="m-every" value={every} onChange={(e) => setEvery(Number(e.target.value))}>
          {intervals.map((i) => <option key={i.value} value={i.value}>{i.label.toLowerCase()}</option>)}
        </Select>
      </Field>
      <details className="pb-advanced" open={!!(monitor?.expect_status || monitor?.expect_body)}>
        <summary>When does it count as up?</summary>
        <div className="pb-form">
          <p className="pb-muted">By default, any answer below 400 counts as up, and so do 401 and 403, since a login page still means the site is there.</p>
          <Field label="Expected status" htmlFor="m-status" hint="Only this status counts as up. Leave empty for the default.">
            <Input id="m-status" value={status} onChange={(e) => setStatus(e.target.value.replace(/\D/g, ""))} placeholder="200" inputMode="numeric" maxLength={3} />
          </Field>
          <Field label="Page must contain" htmlFor="m-body" hint="Text that must be in the response, like ok.">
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
      <Field label="URL to call" htmlFor="j-url" hint="PingBuddy sends a GET request. Any answer below 400 counts as a success.">
        <Input id="j-url" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://example.com/cron/cleanup" inputMode="url" autoComplete="off" spellCheck={false} required />
      </Field>
      <Field label="Run" htmlFor="j-when">
        <Select id="j-when" value={preset} onChange={(e) => setPreset(e.target.value)}>
          {schedules.map((s) => <option key={s.value} value={s.value}>{s.label.toLowerCase()}</option>)}
          <option value="custom">on a custom schedule…</option>
        </Select>
      </Field>
      {preset === "custom" && (
        <Field label="Cron expression" htmlFor="j-cron" hint="Five fields: minute, hour, day of month, month, day of week. Times are the server's.">
          <Input id="j-cron" className="pb-mono" value={cron} onChange={(e) => setCron(e.target.value)} placeholder="30 2 * * *" autoComplete="off" spellCheck={false} required />
        </Field>
      )}
    </FormDialog>
  );
}

const kinds: { value: ChannelKind; label: string; field: string; placeholder: string; hint: string }[] = [
  { value: "email", label: "Email", field: "Email address", placeholder: "you@example.com", hint: "Needs SMTP set up on the server." },
  { value: "discord", label: "Discord", field: "Webhook URL", placeholder: "https://discord.com/api/webhooks/…", hint: "In Discord: channel settings, Integrations, Webhooks, New Webhook, Copy URL." },
  { value: "slack", label: "Slack", field: "Webhook URL", placeholder: "https://hooks.slack.com/services/…", hint: "Create an incoming webhook in your Slack app and copy its URL." },
  { value: "webhook", label: "Webhook", field: "URL", placeholder: "https://example.com/hooks/pingbuddy", hint: "PingBuddy POSTs JSON: url, up, error, at." },
];

export function ChannelDialog({ open, onClose, onSaved }: { open: boolean; onClose: () => void; onSaved: (c: Channel) => void }) {
  const [kind, setKind] = useState<ChannelKind>("email");
  const [target, setTarget] = useState("");
  useEffect(() => { if (open) setTarget(""); }, [open]);
  const k = kinds.find((x) => x.value === kind)!;

  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title="Add an alert channel"
      submit="Add channel"
      onSubmit={async () => onSaved(await api<Channel>("POST", "/channels", { kind, target: target.trim() }))}
    >
      <Segmented<ChannelKind> label="Channel type" options={kinds} value={kind} onChange={(v) => { setKind(v); setTarget(""); }} />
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
