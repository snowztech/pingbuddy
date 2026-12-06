import { useEffect, useRef, useState } from "react";
import { ArrowUpRightIcon, BellIcon, Button, Pulse, DatabaseIcon, IconButton, MailIcon, PlusIcon, Select, Switch, TerminalIcon, TrashIcon, UserIcon } from "@snowztech/ui";
import { CopyButton, Dialog, toast } from "@snowztech/ui/client";
import { api, useApi, type Channel, type ChannelKind, type DataInfo, type EmailSetup, type Me } from "../api";
import { bytes, count, dateTime } from "../format";
import { ChannelDialog, ChannelMark, channelName, channelNames as names, EmailSetupDialog, PasswordDialog } from "../forms";
import { navigate } from "../router";
import { Confirm, Loading, LoadError, PageHeader, Section, Setting } from "../ui";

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

const repo = "https://github.com/snowztech/pingbuddy";

// The command that updates each kind of install, as the server reports it.
const updateCommands: Record<string, string> = {
  docker: "docker compose pull && docker compose up -d",
  script: "curl -fsSL https://raw.githubusercontent.com/snowztech/pingbuddy/main/install.sh | sh",
};

export function SettingsPage() {
  const { data: me, reload } = useApi<Me>("/me", 0);
  useEffect(() => {
    // Set before the page reloads on the new version, to say it worked.
    const updated = sessionStorage.getItem("pb-updated");
    if (updated) {
      sessionStorage.removeItem("pb-updated");
      toast(`Updated to ${updated}. Your data and settings stayed.`, { tone: "success" });
    }
  }, []);
  return (
    <>
      <PageHeader title="Settings" />
      {me?.update && <UpdateNotice me={me} />}
      <div className="pb-sections">
        <AlertsSection />
        <EmailSection />
        <DataSection />
        <ServerSection me={me} reload={reload} />
        <AccountSection me={me} />
      </div>
    </>
  );
}

/** Renames in place: click the name, type, press Enter or click away. */
function ChannelNameInput({ channel, onSaved }: { channel: Channel; onSaved: () => void }) {
  const [name, setName] = useState(channel.name);
  async function save() {
    const next = name.trim();
    if (next === channel.name) return setName(next);
    try {
      await api("PUT", `/channels/${channel.id}`, { name: next });
      onSaved();
    } catch (err) {
      setName(channel.name);
      toast((err as Error).message, { tone: "danger" });
    }
  }
  return (
    <input
      className="pb-inline-name"
      value={name}
      placeholder={names[channel.kind]}
      aria-label={`Name for ${channelName(channel)}`}
      title="Rename"
      maxLength={40}
      onChange={(e) => setName(e.target.value)}
      onBlur={save}
      onKeyDown={(e) => { if (e.key === "Enter") e.currentTarget.blur(); if (e.key === "Escape") { setName(channel.name); e.currentTarget.blur(); } }}
    />
  );
}

function AlertsSection() {
  const { data: channels, error, reload } = useApi<Channel[]>("/channels", 0);
  const [adding, setAdding] = useState(false);
  const [start, setStart] = useState<ChannelKind>();
  const [removing, setRemoving] = useState<Channel>();
  const [testing, setTesting] = useState<number>();

  async function test(c: Channel) {
    setTesting(c.id);
    try {
      await api("POST", `/channels/${c.id}/test`);
      toast(`Test sent to ${channelName(c)}. Check that it arrived.`, { tone: "success" });
    } catch (err) {
      toast(`${channelName(c)} refused the test: ${(err as Error).message}`, { tone: "danger", duration: 8000 });
    } finally {
      setTesting(undefined);
    }
  }
  const add = (k?: ChannelKind) => { setStart(k); setAdding(true); };

  return (
    <Section icon={<BellIcon size={16} />} title="Alerts" text="Where PingBuddy tells you a monitor went down or came back. Every monitor uses all of these unless you pick others on the monitor.">
      {error && !channels && <LoadError error={error} retry={reload} />}
      {!channels && !error && <Loading rows={1} />}
      {channels?.length === 0 && (
        <div className="pb-card pb-card-empty">
          <b>Add your first channel</b>
          <p>Pick where alerts should go. You can add more later.</p>
          <div className="pb-kinds">
            {kinds.map((k) => (
              <button key={k} type="button" className="pb-kind-card" onClick={() => add(k)}>
                <ChannelMark kind={k} size={24} />
                {names[k]}
              </button>
            ))}
          </div>
        </div>
      )}
      {channels && channels.length > 0 && (
        <div className="pb-card">
          {channels.map((c) => (
            <div key={c.id} className="pb-setting">
              <span className="pb-channel-icon"><ChannelMark kind={c.kind} size={18} /></span>
              <div className="pb-setting-text">
                <ChannelNameInput channel={c} onSaved={reload} />
                <span>{shown(c)}</span>
              </div>
              <div className="pb-setting-control">
                <Button size="sm" variant="ghost" disabled={testing === c.id} onClick={() => test(c)}>{testing === c.id ? "Sending…" : "Send test"}</Button>
                <IconButton size="sm" aria-label={`Remove ${channelName(c)}`} onClick={() => setRemoving(c)}><TrashIcon size={14} /></IconButton>
              </div>
            </div>
          ))}
          <button type="button" className="pb-card-add" onClick={() => add()}>
            <PlusIcon size={14} /> Add channel
          </button>
        </div>
      )}

      <ChannelDialog
        open={adding}
        start={start ?? "email"}
        onClose={() => setAdding(false)}
        onSaved={(c) => { reload(); toast(`${channelName(c)} added. Send a test to make sure it arrives.`, { tone: "success" }); }}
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
    </Section>
  );
}

const keepFor = [
  { days: 7, label: "7 days" },
  { days: 30, label: "30 days" },
  { days: 90, label: "90 days" },
  { days: 180, label: "6 months" },
  { days: 365, label: "1 year" },
];

function DataSection() {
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
    <Section icon={<DatabaseIcon size={16} />} title="Data" text="Everything lives in one SQLite file on your server. Nothing leaves it.">
      {error && !data && <LoadError error={error} retry={reload} />}
      {!data && !error && <Loading rows={1} />}
      {data && (
        <div className="pb-card">
          <Setting label="Stored" hint={`${count(data.checks)} checks · ${count(data.job_runs)} job runs`}>
            <span className="pb-setting-value">{bytes(data.size_bytes)}</span>
          </Setting>
          <Setting label="Keep history for" hint={data.oldest_check ? `Oldest check ${dateTime(data.oldest_check)}` : "No checks yet"}>
            <Select
              aria-label="Keep history for"
              value={data.retention_days}
              onChange={(e) => {
                const days = Number(e.target.value);
                if (days < data.retention_days) setShorter(days);
                else save(days);
              }}
            >
              {options.map((k) => <option key={k.days} value={k.days}>{k.label}</option>)}
            </Select>
          </Setting>
          <Setting label="Backup" hint="To restore one, stop PingBuddy and put it in the folder below as pingbuddy.db.">
            <Button size="sm" href="/api/data/backup" download>Download</Button>
          </Setting>
          <Setting label="Folder" tag="DATA_DIR" hint={<span className="pb-setting-path"><code>{data.dir}</code><CopyButton value={data.dir} size={14} /></span>} />
          <Setting label="Delete all history" hint="Checks and job runs. Monitors, jobs and channels stay." tone="danger">
            <Button size="sm" variant="danger" onClick={() => setWiping(true)} disabled={!data.checks && !data.job_runs}>Delete</Button>
          </Setting>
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
    </Section>
  );
}

function EmailSection() {
  const { data: email, reload } = useApi<EmailSetup>("/email", 0);
  const [open, setOpen] = useState(false);
  const how = email && `${email.provider === "resend" ? "Resend" : email.smtp_host}, from ${email.from}`;
  const hint = !email ? "\u00a0"
    : email.source === "" ? "Not set up yet. Email alerts and password reset codes need it."
    : email.source === "file" ? `${how}. Set in the server's settings file.`
    : how;

  return (
    <Section icon={<MailIcon size={16} />} title="Email" text="How PingBuddy sends email: alerts to email channels, and password reset codes.">
      <div className="pb-card">
        <Setting label="Email sending" hint={hint}>
          {email && email.source !== "file" && <Button size="sm" onClick={() => setOpen(true)}>{email.source ? "Change" : "Set up"}</Button>}
        </Setting>
      </div>
      <EmailSetupDialog open={open} email={email} onClose={() => setOpen(false)} onSaved={() => { setOpen(false); reload(); }} />
    </Section>
  );
}

type UpdateState = "idle" | "updating" | "slow" | "failed";

function UpdateNotice({ me }: { me: Me }) {
  const command = updateCommands[me.install];
  const [state, setState] = useState<UpdateState>(me.update_error ? "failed" : "idle");
  const [error, setError] = useState(me.update_error);

  // Waits for the new version to answer, then loads its dashboard. The old
  // one stops answering for a few seconds in between, so errors mean wait.
  useEffect(() => {
    if (state !== "updating" && state !== "slow") return;
    const started = Date.now();
    const timer = setInterval(async () => {
      if (Date.now() - started > 3 * 60_000) setState("slow");
      try {
        const now = await api<Me>("GET", "/me");
        if (now.version === me.update) {
          sessionStorage.setItem("pb-updated", now.version);
          location.reload();
        } else if (now.update_error) {
          setError(now.update_error);
          setState("failed");
        }
      } catch {
        // restarting
      }
    }, 2000);
    return () => clearInterval(timer);
  }, [state, me.update]);

  async function update() {
    try {
      await api("POST", "/me/update");
      setState("updating");
    } catch (e) {
      toast((e as Error).message, { tone: "danger" });
    }
  }

  const links = (
    <span className="pb-links">
      <a className="pb-link" href={`${repo}/releases/tag/${me.update}`} target="_blank" rel="noopener">What's new <ArrowUpRightIcon size={12} /></a>
      {!me.updater && <a className="pb-link" href={`${repo}#updating`} target="_blank" rel="noopener">{command ? "Other ways" : "How to update"} <ArrowUpRightIcon size={12} /></a>}
    </span>
  );
  const manual = command && <div className="pb-code"><code>{command}</code><CopyButton value={command} size={14} /></div>;

  if (state === "updating" || state === "slow") {
    return (
      <div className="pb-card pb-update" aria-live="polite">
        <div className="pb-update-row">
          <Pulse color="var(--sn-fg)" />
          <div className="pb-setting-text">
            <b>Updating to {me.update}…</b>
            <span>{state === "slow" ? "This is taking longer than usual. If it's stuck, run this on your server:" : "PingBuddy restarts on the new version. It takes about a minute, and this page reloads by itself."}</span>
          </div>
        </div>
        {state === "slow" && manual}
      </div>
    );
  }

  if (!me.updater) {
    return (
      <div className="pb-card pb-update">
        <div className="pb-setting-text">
          <b>PingBuddy {me.update} is out</b>
          <span>
            {me.install === "script" ? "Run this on your server to update. It also lets you update from here next time." : command ? "Run this on your server to update. Your data and settings stay." : "Your data and settings stay."}{" "}
            {links}
          </span>
        </div>
        {manual}
      </div>
    );
  }

  return (
    <div className="pb-card pb-update" aria-live="polite">
      <div className="pb-update-row">
        <div className="pb-setting-text">
          <b>{state === "failed" ? `The update to ${me.update} didn't work` : `PingBuddy ${me.update} is out`}</b>
          <span>
            {state === "failed" ? <><span data-tone="danger">{error}</span> You're still on {me.version}.</> : "Your data and settings stay."}{" "}
            {links}
          </span>
        </div>
        <Button size="sm" variant={state === "failed" ? "secondary" : "primary"} onClick={update}>{state === "failed" ? "Try again" : "Update"}</Button>
      </div>
      {state === "failed" && manual && <details className="pb-update-manual"><summary>Update by hand instead</summary>{manual}</details>}
    </div>
  );
}

function ServerSection({ me, reload }: { me?: Me; reload: () => void }) {
  const [logs, setLogs] = useState(false);
  const [checking, setChecking] = useState(false);

  async function setUpdateCheck(check: boolean) {
    await api("PUT", "/me/update-check", { check });
    reload();
    dispatchEvent(new Event("pingbuddy:me"));
  }

  async function checkNow() {
    setChecking(true);
    try {
      const fresh = await api<Me>("POST", "/me/update-check");
      if (!fresh.update) toast(`You're on the latest version, ${fresh.version}.`, { tone: "success" });
      reload();
      dispatchEvent(new Event("pingbuddy:me"));
    } catch (e) {
      toast((e as Error).message, { tone: "danger" });
    } finally {
      setChecking(false);
    }
  }

  return (
    <Section icon={<TerminalIcon size={16} />} title="Server" text="This PingBuddy: its version, updates and logs.">
      <div className="pb-card">
        <Setting label="Version" hint={<span className="pb-links">
          <a className="pb-link" href="https://github.com/snowztech/pingbuddy/releases" target="_blank" rel="noopener">Release notes <ArrowUpRightIcon size={12} /></a>
          <a className="pb-link" href="https://github.com/snowztech/pingbuddy/issues/new" target="_blank" rel="noopener">Report a problem <ArrowUpRightIcon size={12} /></a>
          <a className="pb-link" href="https://github.com/snowztech/pingbuddy" target="_blank" rel="noopener">GitHub <ArrowUpRightIcon size={12} /></a>
        </span>}>
          <span className="pb-setting-value pb-mono">{me?.version}</span>
        </Setting>
        <Setting label="Check for updates" hint="Asks GitHub once a day if a new version is out.">
          <Button size="sm" variant="ghost" onClick={checkNow} disabled={checking}>{checking ? "Checking…" : "Check now"}</Button>
          <Switch checked={me?.update_check ?? true} onChange={(e) => setUpdateCheck(e.target.checked)} aria-label="Check for updates" />
        </Setting>
        <Setting label="HTTPS" hint={me?.domain ? "PingBuddy gets and renews the certificates itself." : "From your proxy. Set DOMAIN to let PingBuddy do it."}>
          <span className="pb-setting-value pb-mono">{me?.domain || "–"}</span>
        </Setting>
        <Setting label="Logs" hint="Alerts it sent, certificates and errors, since it started.">
          <Button size="sm" onClick={() => setLogs(true)}>View</Button>
        </Setting>
      </div>
      <LogsDialog open={logs} onClose={() => setLogs(false)} />
    </Section>
  );
}

function LogsDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [lines, setLines] = useState<string[]>();
  const end = useRef<HTMLDivElement>(null);

  async function load() {
    setLines((await api<{ lines: string[] }>("GET", "/logs")).lines);
  }
  useEffect(() => { if (open) load(); }, [open]);
  useEffect(() => { end.current?.scrollTo(0, end.current.scrollHeight); }, [lines]);

  const text = (lines ?? []).join("\n");
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Logs"
      className="pb-logs-dialog"
      actions={<>
        <CopyButton value={text} size={14} />
        <Button onClick={load}>Refresh</Button>
        <Button variant="primary" onClick={onClose}>Done</Button>
      </>}
    >
      <p className="pb-muted">The last 500 lines, newest at the bottom.</p>
      <div ref={end} className="pb-logs" role="log">
        {lines === undefined ? "Loading…" : lines.length === 0 ? "Nothing yet." : lines.map((line, i) => <LogLine key={i} line={line} />)}
      </div>
    </Dialog>
  );
}

/** One log line: "2026/12/05 18:11:10 message", with the time dimmed and failures in red. */
function LogLine({ line }: { line: string }) {
  const m = /^\d{4}\/(\d\d\/\d\d \d\d:\d\d:\d\d) (.*)$/s.exec(line);
  const [time, msg] = m ? [m[1], m[2]] : ["", line];
  const bad = /error|fail|couldn't|can't|refused|is down|timed out/i.test(msg);
  return (
    <div className="pb-log-line" data-tone={bad ? "danger" : undefined}>
      <time>{time}</time>
      <span>{msg}</span>
    </div>
  );
}

function AccountSection({ me }: { me?: Me }) {
  const [password, setPassword] = useState(false);

  async function signOut() {
    await api("POST", "/logout");
    navigate("/");
    dispatchEvent(new Event("pingbuddy:signed-out"));
  }

  return (
    <Section icon={<UserIcon size={16} />} title="Account" text="The one account that signs in to this PingBuddy.">
      <div className="pb-card">
        <Setting label="Signed in as" hint={me?.email ?? "\u00a0"}>
          <Button size="sm" onClick={signOut}>Sign out</Button>
        </Setting>
        <Setting label="Password" hint="Changing it signs out your other devices.">
          <Button size="sm" onClick={() => setPassword(true)}>Change</Button>
        </Setting>
      </div>
      <PasswordDialog open={password} onClose={() => setPassword(false)} />
    </Section>
  );
}
