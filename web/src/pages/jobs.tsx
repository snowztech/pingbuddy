import { useState } from "react";
import { Badge, Button, IconButton, Pulse, Switch } from "@snowztech/ui";
import { CopyButton, Menu, toast } from "@snowztech/ui/client";
import { api, useApi, type Job, type JobRun } from "../api";
import { RunBars } from "../charts";
import { JobDialog } from "../forms";
import { dateTime, jobName, ms, pingCommand, pingExpected, relative, scheduleLabel } from "../format";
import { Link, navigate } from "../router";
import { Confirm, Dots, Loading, LoadError, PageHeader } from "../ui";

function jobColor(j: Job) {
  if (!j.enabled || !j.last_run) return "var(--sn-fg-faint)";
  return j.last_run.ok ? "var(--sn-success)" : "var(--sn-danger)";
}

async function setEnabled(j: Job, enabled: boolean) {
  await api("PUT", `/jobs/${j.id}`, { url: j.url, method: j.method, body: j.body, headers: j.headers, schedule: j.schedule, name: j.name, grace_minutes: j.grace_minutes, enabled });
  if (j.token) toast(enabled ? "Heartbeat on. A missed ping alerts again." : "Heartbeat off. Missed pings won't alert.");
  else toast(enabled ? "Job on. It runs on its schedule." : "Job off. It won't run until you turn it back on.");
}

// when says what comes next: the next run, or the ping a heartbeat waits for.
const when = (j: Job) => !j.enabled ? " · off" : j.token ? ` · ping expected ${relative(pingExpected(j))}` : ` · next ${relative(j.next_run)}`;

export function JobsPage() {
  const { data: jobs, error, reload } = useApi<Job[]>("/jobs");
  const [adding, setAdding] = useState(false);

  if (error && !jobs) return <LoadError error={error} retry={reload} />;
  if (!jobs) return <Loading />;
  const failing = jobs.filter((j) => j.enabled && j.last_run && !j.last_run.ok).length;

  return (
    <>
      <PageHeader title="Jobs" action={jobs.length > 0 && <Button variant="primary" onClick={() => setAdding(true)}>Add job</Button>}>
        {jobs.length > 0 && (failing ? `${failing} failed or missed a ping` : "Scheduled work, and cron jobs that check in")}
      </PageHeader>

      {jobs.length === 0 ? (
        <div className="pb-empty">
          <h2>Keep an eye on scheduled work</h2>
          <p>PingBuddy can call a URL on a schedule, or wait for your cron jobs and backups to ping it. Either way, you hear about the run that failed or never came.</p>
          <Button variant="primary" size="lg" onClick={() => setAdding(true)}>Add a job</Button>
        </div>
      ) : (
        <ul className="pb-list">
          {jobs.map((j) => (
            <li key={j.id} className="pb-row">
              <Pulse color={jobColor(j)} />
              <span className="pb-row-main">
                <Link to={`/jobs/${j.id}`} className="pb-row-title pb-stretch">{j.token ? <span className="pb-tag">PING</span> : j.method === "POST" && <span className="pb-tag">POST</span>}{jobName(j)}</Link>
                <span className="pb-row-sub">
                  {scheduleLabel(j.schedule)}
                  {when(j)}
                </span>
              </span>
              <span className="pb-row-num pb-hide-sm">
                <b data-tone={j.last_run && !j.last_run.ok ? "danger" : undefined}>{!j.last_run ? "–" : j.token ? (j.last_run.ok ? "ok" : "missed") : (j.last_run.status_code || "error")}</b>
                <small>{j.last_run ? relative(j.last_run.at) : j.token ? "no ping yet" : "not run yet"}</small>
              </span>
              <Switch
                className="pb-above"
                aria-label={j.token ? `Watch ${j.name}` : `Run ${jobName(j)} on schedule`}
                checked={j.enabled}
                onChange={(e) => setEnabled(j, e.target.checked).then(reload)}
              />
            </li>
          ))}
        </ul>
      )}

      <JobDialog
        open={adding}
        onClose={() => setAdding(false)}
        onSaved={(j) => {
          // A heartbeat is no use until its job pings, so show where the ping URL is.
          if (j.token) return navigate(`/jobs/${j.id}`);
          reload();
          toast("Job scheduled", { tone: "success" });
        }}
      />
    </>
  );
}

export function JobPage({ id }: { id: string }) {
  const { data: j, error, reload } = useApi<Job>(`/jobs/${id}`);
  const { data: runs } = useApi<JobRun[]>(`/jobs/${id}/runs`);
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);

  if (error && !j) return <LoadError error={error} retry={reload} />;
  if (!j) return <Loading rows={2} />;

  return (
    <>
      <Link to="/jobs" className="pb-back">← Jobs</Link>
      <PageHeader
        title={<>{j.token ? <span className="pb-tag pb-tag-lg">PING</span> : j.method === "POST" && <span className="pb-tag pb-tag-lg">POST</span>}{jobName(j)}</>}
        action={
          <>
            <Switch label={j.enabled ? "On" : "Off"} checked={j.enabled} onChange={(e) => setEnabled(j, e.target.checked).then(reload)} />
            <Button onClick={() => setEditing(true)}>Edit</Button>
            <Menu
              trigger={<IconButton bordered aria-label="More actions"><Dots /></IconButton>}
              items={[{ label: "Delete", danger: true, onSelect: () => setDeleting(true) }]}
            />
          </>
        }
      >
        <span className="pb-muted">
          {scheduleLabel(j.schedule) !== j.schedule && <>{scheduleLabel(j.schedule)} · </>}<code>{j.schedule}</code>
          {when(j)}
        </span>
      </PageHeader>

      {j.token && (
        <section className="pb-panel">
          <div className="pb-panel-title"><h2>Ping URL</h2></div>
          <p className="pb-muted">Add this to the end of the job's line in your crontab, after <code>&&</code>, so it pings only when the job works.</p>
          <div className="pb-ping">
            <code>{pingCommand(j.token)}</code>
            <CopyButton value={pingCommand(j.token)} size={14} />
          </div>
        </section>
      )}

      <section className="pb-panel">
        {runs && runs.length === 0 && (
          <>
            <div className="pb-panel-title"><h2>{j.token ? "Check-ins" : "Runs"}</h2></div>
            <p className="pb-muted">{j.token ? `No ping yet. The first one is expected ${relative(pingExpected(j))}.` : `No runs yet. The first one is ${relative(j.next_run)}.`}</p>
          </>
        )}
        {runs && runs.length > 0 && <RunBars runs={runs} pings={!!j.token} />}
      </section>

      {runs && runs.length > 0 && (
        <section className="pb-panel">
          <div className="pb-panel-title"><h2>History</h2></div>
          <div className="sn-table-wrap">
            <table className="sn-table">
              <thead>
                <tr><th>When</th><th>Result</th>{!j.token && <><th className="sn-num">Status</th><th className="sn-num">Took</th></>}</tr>
              </thead>
              <tbody>
                {runs.map((r) => (
                  <tr key={r.at}>
                    <td>{dateTime(r.at)}</td>
                    {j.token ? (
                      <td>{r.ok ? <Badge variant="success">pinged</Badge> : <Badge variant="danger">missed</Badge>}</td>
                    ) : <>
                      <td>{r.ok ? <Badge variant="success">ok</Badge> : <><Badge variant="danger">failed</Badge> <span className="pb-muted">{r.error}</span></>}</td>
                      <td className="sn-num">{r.status_code || "–"}</td>
                      <td className="sn-num">{ms(r.response_ms)}</td>
                    </>}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      <JobDialog open={editing} job={j} onClose={() => setEditing(false)} onSaved={() => { reload(); toast("Saved"); }} />
      <Confirm
        open={deleting}
        title={j.token ? "Delete this heartbeat?" : "Delete this job?"}
        action={j.token ? "Delete heartbeat" : "Delete job"}
        onClose={() => setDeleting(false)}
        onConfirm={async () => {
          await api("DELETE", `/jobs/${id}`);
          toast(j.token ? "Heartbeat deleted" : "Job deleted");
          navigate("/jobs");
        }}
      >
        {j.token ? "Its ping URL stops working and its history goes with it." : "It stops running and its history goes with it."}
      </Confirm>
    </>
  );
}
