import { useState, type ReactNode } from "react";
import { ArrowUpRightIcon, BellIcon, Button, DatabaseIcon, IconButton, PlusIcon, Select, TrashIcon, UserIcon } from "@snowztech/ui";
import { CopyButton, toast } from "@snowztech/ui/client";
import { api, useApi, type Channel, type ChannelKind, type DataInfo } from "../api";
import { bytes, count, dateTime } from "../format";
import { ChannelDialog, ChannelMark, channelNames as names, PasswordDialog } from "../forms";
import { Confirm, Loading, LoadError, PageHeader } from "../ui";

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

/** A settings section: what it is on the left, the settings on the right. */
function Section({ icon, title, text, children }: { icon: ReactNode; title: string; text: string; children: ReactNode }) {
  return (
    <section className="pb-section">
      <div className="pb-section-head">
        <h2><span className="pb-section-icon">{icon}</span>{title}</h2>
        <p>{text}</p>
      </div>
      <div className="pb-section-body">{children}</div>
    </section>
  );
}

/** One line of a settings card: a label and hint, then its control. */
function Setting({ label, tag, hint, children, tone }: { label: string; tag?: string; hint?: ReactNode; children?: ReactNode; tone?: "danger" }) {
  return (
    <div className="pb-setting" data-tone={tone}>
      <div className="pb-setting-text">
        <b>{label}{tag && <code className="pb-tag">{tag}</code>}</b>
        {hint && <span>{hint}</span>}
      </div>
      {children && <div className="pb-setting-control">{children}</div>}
    </div>
  );
}

export function SettingsPage() {
  return (
    <>
      <PageHeader title="Settings" />
      <div className="pb-sections">
        <AlertsSection />
        <DataSection />
        <AccountSection />
      </div>
    </>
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
      toast(`Test sent to ${names[c.kind]}. Check that it arrived.`, { tone: "success" });
    } catch (err) {
      toast(`${names[c.kind]} refused the test: ${(err as Error).message}`, { tone: "danger", duration: 8000 });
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
                <b>{names[c.kind]}</b>
                <span>{shown(c)}</span>
              </div>
              <div className="pb-setting-control">
                <Button size="sm" variant="ghost" disabled={testing === c.id} onClick={() => test(c)}>{testing === c.id ? "Sending…" : "Send test"}</Button>
                <IconButton size="sm" aria-label={`Remove ${names[c.kind]} channel`} onClick={() => setRemoving(c)}><TrashIcon size={14} /></IconButton>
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

function AccountSection() {
  const { data: me } = useApi<{ email: string; version: string }>("/me", 0);
  const [password, setPassword] = useState(false);

  return (
    <Section icon={<UserIcon size={16} />} title="Account" text="The one account that signs in to this PingBuddy.">
      <div className="pb-card">
        <Setting label="Email" hint={me?.email ?? "\u00a0"} />
        <Setting label="Password" hint="Changing it signs out your other devices.">
          <Button size="sm" onClick={() => setPassword(true)}>Change</Button>
        </Setting>
        <Setting label="Version" hint={<a className="pb-link" href="https://github.com/snowztech/pingbuddy/releases" target="_blank" rel="noopener">Release notes <ArrowUpRightIcon size={12} /></a>}>
          <span className="pb-setting-value pb-mono">{me?.version}</span>
        </Setting>
      </div>
      <PasswordDialog open={password} onClose={() => setPassword(false)} />
    </Section>
  );
}
