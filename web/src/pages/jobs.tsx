import { useState } from "react";
import { Badge, Button, IconButton, Pulse, Switch } from "@snowztech/ui";
import { Menu, toast } from "@snowztech/ui/client";
import { api, useApi, type Job, type JobRun } from "../api";
import { RunBars } from "../charts";
import { JobDialog } from "../forms";
import { dateTime, ms, relative, scheduleLabel, siteName } from "../format";
import { Link, navigate } from "../router";
import { Confirm, Dots, Loading, LoadError, PageHeader } from "../ui";

function jobColor(j: Job) {
  if (!j.enabled || !j.last_run) return "var(--sn-fg-faint)";
  return j.last_run.ok ? "var(--sn-success)" : "var(--sn-danger)";
}

async function setEnabled(j: Job, enabled: boolean) {
  await api("PUT", `/jobs/${j.id}`, { url: j.url, schedule: j.schedule, enabled });
  toast(enabled ? "Job on. It runs on its schedule." : "Job off. It won't run until you turn it back on.");
}

export function JobsPage() {
  const { data: jobs, error, reload } = useApi<Job[]>("/jobs");
  const [adding, setAdding] = useState(false);

  if (error && !jobs) return <LoadError error={error} retry={reload} />;
  if (!jobs) return <Loading />;
  const failing = jobs.filter((j) => j.enabled && j.last_run && !j.last_run.ok).length;

  return (
    <>
      <PageHeader title="Jobs" action={jobs.length > 0 && <Button variant="primary" onClick={() => setAdding(true)}>Schedule job</Button>}>
        {jobs.length > 0 && (failing ? `${failing} failed on the last run` : "URLs PingBuddy calls on a schedule, like a crontab you can see")}
      </PageHeader>

      {jobs.length === 0 ? (
        <div className="pb-empty">
          <h2>Run something on a schedule</h2>
          <p>Give PingBuddy a URL and a schedule. It calls the URL, keeps the history, and shows you when a run fails. Handy for cleanups, digests and syncs.</p>
          <Button variant="primary" size="lg" onClick={() => setAdding(true)}>Schedule a job</Button>
        </div>
      ) : (
        <ul className="pb-list">
          {jobs.map((j) => (
            <li key={j.id} className="pb-row">
              <Pulse color={jobColor(j)} />
              <span className="pb-row-main">
                <Link to={`/jobs/${j.id}`} className="pb-row-title pb-stretch">{siteName(j.url)}</Link>
                <span className="pb-row-sub">
                  {scheduleLabel(j.schedule)}
                  {j.enabled ? ` · next ${relative(j.next_run)}` : " · off"}
                </span>
              </span>
              <span className="pb-row-num pb-hide-sm">
                <b data-tone={j.last_run && !j.last_run.ok ? "danger" : undefined}>{j.last_run ? (j.last_run.status_code || "error") : "–"}</b>
                <small>{j.last_run ? relative(j.last_run.at) : "not run yet"}</small>
              </span>
              <Switch
                className="pb-above"
                aria-label={`Run ${siteName(j.url)} on schedule`}
                checked={j.enabled}
                onChange={(e) => setEnabled(j, e.target.checked).then(reload)}
              />
            </li>
          ))}
        </ul>
      )}

      <JobDialog open={adding} onClose={() => setAdding(false)} onSaved={() => { reload(); toast("Job scheduled", { tone: "success" }); }} />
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
  const failed = runs?.filter((r) => !r.ok).length ?? 0;

  return (
    <>
      <Link to="/jobs" className="pb-back">← Jobs</Link>
      <PageHeader
        title={siteName(j.url)}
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
          {scheduleLabel(j.schedule)} · <code>{j.schedule}</code>
          {j.enabled ? ` · next run ${relative(j.next_run)}` : " · off"}
        </span>
      </PageHeader>

      <section className="pb-panel">
        <h2>Last {runs?.length || ""} runs</h2>
        {runs && runs.length === 0 && <p className="pb-muted">No runs yet. The first one is {relative(j.next_run)}.</p>}
        {runs && runs.length > 0 && (
          <>
            <RunBars runs={runs} />
            <div className="pb-chart-foot">
              <span>Oldest</span>
              <span><b>{failed ? `${failed} failed` : "All succeeded"}</b></span>
              <span>Latest</span>
            </div>
          </>
        )}
      </section>

      {runs && runs.length > 0 && (
        <section className="pb-panel">
          <h2>History</h2>
          <div className="sn-table-wrap">
            <table className="sn-table">
              <thead>
                <tr><th>When</th><th>Result</th><th className="sn-num">Status</th><th className="sn-num">Took</th></tr>
              </thead>
              <tbody>
                {runs.map((r) => (
                  <tr key={r.at}>
                    <td>{dateTime(r.at)}</td>
                    <td>{r.ok ? <Badge variant="success">ok</Badge> : <><Badge variant="danger">failed</Badge> <span className="pb-muted">{r.error}</span></>}</td>
                    <td className="sn-num">{r.status_code || "–"}</td>
                    <td className="sn-num">{ms(r.response_ms)}</td>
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
        title="Delete this job?"
        action="Delete job"
        onClose={() => setDeleting(false)}
        onConfirm={async () => {
          await api("DELETE", `/jobs/${id}`);
          toast("Job deleted");
          navigate("/jobs");
        }}
      >
        It stops running and its history goes with it.
      </Confirm>
    </>
  );
}
