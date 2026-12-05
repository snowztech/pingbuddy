import { useState } from "react";
import { Button, IconButton, TrashIcon } from "@snowztech/ui";
import { CopyButton, toast } from "@snowztech/ui/client";
import { api, useApi, type Monitor, type StatusPageConfig } from "../api";
import { StatusPageDialog } from "../forms";
import { Confirm, Loading, LoadError, PageHeader } from "../ui";

export function StatusPagesPage() {
  const { data: pages, error, reload } = useApi<StatusPageConfig[]>("/status-pages", 0);
  const { data: monitors } = useApi<Monitor[]>("/monitors", 0);
  const [editing, setEditing] = useState<StatusPageConfig | "new">();
  const [removing, setRemoving] = useState<StatusPageConfig>();
  const link = (p: StatusPageConfig) => `${location.origin}/status/${p.slug}`;
  const monitorCount = (p: StatusPageConfig) => (p.monitors.length === 1 ? "1 monitor" : `${p.monitors.length} monitors`);

  return (
    <>
      <PageHeader title="Status pages" action={pages && pages.length > 0 && <Button variant="primary" onClick={() => setEditing("new")}>New page</Button>}>
        Public pages with the uptime of the sites you pick. Visitors never see full URLs or errors.
      </PageHeader>

      {error && !pages && <LoadError error={error} retry={reload} />}
      {!pages && !error && <Loading rows={2} />}
      {pages?.length === 0 && (
        <div className="pb-empty">
          <h2>No status pages yet</h2>
          <p>Show your users how your sites are doing, on a page you can share.</p>
          <Button variant="primary" onClick={() => setEditing("new")}>Create a status page</Button>
        </div>
      )}
      {pages && pages.length > 0 && (
        <ul className="pb-list">
          {pages.map((p) => (
            <li key={p.id} className="pb-row pb-row--wrap">
              <span className="pb-row-main">
                <span className="pb-row-title">{p.title}</span>
                <span className="pb-row-sub">/status/{p.slug} · {monitorCount(p)}</span>
              </span>
              <CopyButton value={link(p)} />
              <Button size="sm" href={`/status/${p.slug}`} target="_blank" rel="noopener">Open</Button>
              <Button size="sm" onClick={() => setEditing(p)}>Edit</Button>
              <IconButton size="sm" aria-label={`Delete ${p.title}`} onClick={() => setRemoving(p)}><TrashIcon size={14} /></IconButton>
            </li>
          ))}
        </ul>
      )}

      <StatusPageDialog
        open={editing != null}
        page={editing === "new" ? undefined : editing}
        monitors={monitors ?? []}
        onClose={() => setEditing(undefined)}
        onSaved={(p) => {
          reload();
          toast(editing === "new" ? `${p.title} is live at /status/${p.slug}` : "Saved", { tone: "success" });
        }}
      />
      <Confirm
        open={removing != null}
        title={`Delete ${removing?.title}?`}
        action="Delete page"
        onClose={() => setRemoving(undefined)}
        onConfirm={async () => {
          await api("DELETE", `/status-pages/${removing!.id}`);
          setRemoving(undefined);
          reload();
        }}
      >
        Its link stops working. Your monitors and their history stay.
      </Confirm>
    </>
  );
}
