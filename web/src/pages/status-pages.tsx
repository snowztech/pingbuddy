import { useEffect, useState } from "react";
import { ActivityIcon, ArrowUpRightIcon, Button, CheckIcon, ChevronDownIcon, ChevronRightIcon, CodeIcon, EyeIcon, Field, IconButton, Input, LayersIcon, CloudIcon, Select, Textarea, XIcon } from "@snowztech/ui";
import { CopyButton, Menu, toast } from "@snowztech/ui/client";
import { api, ApiError, statusPageURL, useApi, type Monitor, type StatusPageConfig } from "../api";
import { monitorName, siteName, withScheme } from "../format";
import { Link, navigate } from "../router";
import { Confirm, Dots, Loading, LoadError, PageHeader, Section, SiteIcon } from "../ui";

const badge = (p: StatusPageConfig) => (p.domain ? `https://${p.domain}/api/status/badge.svg` : `${location.origin}/api/status/${p.slug}/badge.svg`);
const address = (p: StatusPageConfig) => p.domain || `/status/${p.slug}`;

export function StatusPagesPage() {
  const { data: pages, error, reload } = useApi<StatusPageConfig[]>("/status-pages", 0);
  const { data: monitors } = useApi<Monitor[]>("/monitors", 0);
  const [removing, setRemoving] = useState<StatusPageConfig>();
  const status = new Map(monitors?.map((m) => [m.id, m.paused ? "paused" : m.status]));

  function summary(p: StatusPageConfig) {
    if (p.monitors.length === 0) return { tone: "idle", text: "No services yet" };
    const down = p.monitors.filter((m) => status.get(m.monitor_id) === "down").length;
    if (down) return { tone: "down", text: down === 1 ? "1 service down" : `${down} services down` };
    return { tone: "up", text: p.monitors.length === 1 ? "1 service, all up" : `${p.monitors.length} services, all up` };
  }

  return (
    <>
      <PageHeader title="Status pages" action={pages && pages.length > 0 && <Button variant="primary" onClick={() => navigate("/status-pages/new")}>New page</Button>}>
        Public pages that show how your sites are doing. Visitors never see URLs or errors.
      </PageHeader>

      {error && !pages && <LoadError error={error} retry={reload} />}
      {!pages && !error && <Loading rows={2} />}
      {pages?.length === 0 && (
        <div className="pb-empty">
          <h2>No status pages yet</h2>
          <p>Show your users how your sites are doing, on a page you can share.</p>
          <Button variant="primary" onClick={() => navigate("/status-pages/new")}>Create a status page</Button>
        </div>
      )}
      {pages && pages.length > 0 && (
        <ul className="pb-list">
          {pages.map((p) => {
            const s = summary(p);
            return (
              <li key={p.id} className="pb-row pb-page-row">
                <span className="pb-status-dot" data-tone={s.tone} />
                <span className="pb-row-main">
                  <Link to={`/status-pages/${p.id}`} className="pb-row-title pb-stretch">{p.title}</Link>
                  <span className="pb-row-sub">{address(p)} · {s.text}</span>
                </span>
                <a className="sn-icon-btn sn-icon-btn--sm pb-above" href={statusPageURL(p)} target="_blank" rel="noopener" aria-label={`Open ${p.title}`} title="Open page">
                  <ArrowUpRightIcon size={15} />
                </a>
                <span className="pb-above">
                  <Menu
                    trigger={<IconButton size="sm" aria-label={`More for ${p.title}`}><Dots /></IconButton>}
                    items={[
                      { label: "Copy link", onSelect: () => { navigator.clipboard.writeText(statusPageURL(p)); toast("Link copied"); } },
                      { label: "Edit", onSelect: () => navigate(`/status-pages/${p.id}`) },
                      "separator",
                      { label: "Delete", danger: true, onSelect: () => setRemoving(p) },
                    ]}
                  />
                </span>
                <ChevronRightIcon size={16} className="pb-chevron" />
              </li>
            );
          })}
        </ul>
      )}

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

type Picked = { monitor_id: number; name: string };

/** One status page, edited in place, laid out like Settings. */
export function StatusPageEditor({ id }: { id: string }) {
  const isNew = id === "new";
  const { data: pages, error, reload } = useApi<StatusPageConfig[]>("/status-pages", 0);
  const { data: monitors } = useApi<Monitor[]>("/monitors", 0);
  const page = isNew ? undefined : pages?.find((p) => String(p.id) === id);

  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [description, setDescription] = useState("");
  const [logo, setLogo] = useState("");
  const [site, setSite] = useState("");
  const [domain, setDomain] = useState("");
  const [picked, setPicked] = useState<Picked[]>([]);
  const [saving, setSaving] = useState(false);
  const [problem, setProblem] = useState("");
  const [removing, setRemoving] = useState(false);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    if (ready || !monitors || (!isNew && !page)) return;
    setTitle(page?.title ?? "");
    setSlug(page?.slug ?? "");
    setDescription(page?.description ?? "");
    setLogo(page?.logo_url ?? "");
    setSite(page?.site_url ?? "");
    setDomain(page?.domain ?? "");
    const start = Number(new URLSearchParams(location.search).get("monitor")) || (monitors.length === 1 ? monitors[0].id : 0);
    setPicked(page?.monitors ?? (start ? [{ monitor_id: start, name: "" }] : []));
    setReady(true);
  }, [ready, monitors, page, isNew]);

  if (error && !pages) return <LoadError error={error} retry={reload} />;
  if (!pages || !monitors) return <Loading />;
  if (!isNew && !page) {
    return (
      <div className="pb-empty">
        <h2>Nothing here</h2>
        <p>This status page doesn't exist. It may have been deleted.</p>
        <Button onClick={() => navigate("/status-pages")}>Back to status pages</Button>
      </div>
    );
  }

  const byID = new Map(monitors.map((m) => [m.id, m]));
  const rest = monitors.filter((m) => !picked.some((p) => p.monitor_id === m.id));
  const move = (i: number, by: number) => setPicked((list) => {
    const next = [...list];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    return next;
  });

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setProblem("");
    try {
      const body = { title, slug, description, logo_url: withScheme(logo), site_url: withScheme(site), domain, monitors: picked.filter((p) => byID.has(p.monitor_id)) };
      const saved = await api<StatusPageConfig>(isNew ? "POST" : "PUT", isNew ? "/status-pages" : `/status-pages/${id}`, body);
      reload();
      if (isNew) {
        toast(`${saved.title} is live at /status/${saved.slug}`, { tone: "success" });
        navigate(`/status-pages/${saved.id}`);
      } else {
        setSlug(saved.slug);
        setDomain(saved.domain);
        toast("Saved", { tone: "success" });
      }
    } catch (err) {
      setProblem((err as ApiError).message);
    } finally {
      setSaving(false);
    }
  }

  const actions = (
    <>
      {page && (
        <Button href={statusPageURL(page)} target="_blank" rel="noopener">
          View page <ArrowUpRightIcon size={14} />
        </Button>
      )}
      <Button type="submit" variant="primary" disabled={saving}>{saving ? "Saving…" : isNew ? "Create page" : "Save"}</Button>
    </>
  );

  return (
    <form onSubmit={save} className="pb-editor">
      <Link to="/status-pages" className="pb-back">← Status pages</Link>
      <PageHeader title={isNew ? "New status page" : page!.title} action={actions}>
        {isNew ? "Pick what it shows, then share the link." : <>Live at <a className="pb-link" href={statusPageURL(page!)} target="_blank" rel="noopener">{address(page!)}</a></>}
      </PageHeader>
      {problem && <p className="pb-form-error" role="alert">{problem}</p>}

      <div className="pb-sections">
        <Section icon={<LayersIcon size={16} />} title="Page" text="The name visitors see and the link you share.">
          <div className="pb-card pb-card-form">
            <Field label="Title" htmlFor="sp-title">
              <Input id="sp-title" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Acme status" maxLength={60} required autoFocus={isNew} />
            </Field>
            <Field label="Address" htmlFor="sp-slug" hint={slug ? undefined : "Made from the title if you leave it empty."}>
              <div className="pb-prefixed">
                <span>/status/</span>
                <Input id="sp-slug" value={slug} onChange={(e) => setSlug(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, "-"))} placeholder="acme" maxLength={40} />
              </div>
            </Field>
          </div>
        </Section>

        <Section icon={<ActivityIcon size={16} />} title="Services" text="What the page shows, top to bottom. Name them the way visitors know them, like API or Website.">
          <div className="pb-card">
            {picked.map((p, i) => {
              const m = byID.get(p.monitor_id);
              if (!m) return null;
              return (
                <div key={p.monitor_id} className="pb-setting pb-service">
                  <SiteIcon url={m.url} size={22} />
                  <div className="pb-service-name">
                    <Input
                      value={p.name}
                      placeholder={monitorName(m)}
                      aria-label={`Name for ${siteName(m.url)}`}
                      maxLength={40}
                      onChange={(e) => setPicked((list) => list.map((x) => (x.monitor_id === p.monitor_id ? { ...x, name: e.target.value } : x)))}
                    />
                    {p.name && <span>{siteName(m.url)}</span>}
                  </div>
                  <div className="pb-setting-control pb-service-tools">
                    <IconButton size="sm" type="button" aria-label="Move up" disabled={i === 0} onClick={() => move(i, -1)}><ChevronDownIcon size={14} className="pb-flip" /></IconButton>
                    <IconButton size="sm" type="button" aria-label="Move down" disabled={i === picked.length - 1} onClick={() => move(i, 1)}><ChevronDownIcon size={14} /></IconButton>
                    <IconButton size="sm" type="button" aria-label={`Remove ${siteName(m.url)}`} onClick={() => setPicked((list) => list.filter((x) => x.monitor_id !== p.monitor_id))}><XIcon size={14} /></IconButton>
                  </div>
                </div>
              );
            })}
            {picked.length === 0 && <div className="pb-setting"><div className="pb-setting-text"><span>No services yet. Add one below.</span></div></div>}
            {rest.length > 0 && (
              <div className="pb-setting pb-service-add">
                <Select aria-label="Add a service" value="" onChange={(e) => setPicked((list) => [...list, { monitor_id: Number(e.target.value), name: "" }])}>
                  <option value="" disabled>Add a monitor…</option>
                  {rest.map((m) => <option key={m.id} value={m.id}>{monitorName(m)}</option>)}
                </Select>
              </div>
            )}
            {monitors.length === 0 && <div className="pb-setting"><div className="pb-setting-text"><span>Add a monitor first, then put it here.</span></div></div>}
          </div>
        </Section>

        <Section icon={<CloudIcon size={16} />} title="Domain" text="Show the page on your own domain, like status.acme.com. Optional.">
          <div className="pb-card pb-card-form">
            <Field label="Domain" htmlFor="sp-domain" hint={domain && domain !== page?.domain ? "Save to see how to set it up." : undefined}>
              <Input id="sp-domain" value={domain} onChange={(e) => setDomain(e.target.value)} placeholder="status.acme.com" autoComplete="off" spellCheck={false} />
            </Field>
            {page?.domain && domain === page.domain && <DomainSetup page={page} />}
          </div>
        </Section>

        <Section icon={<EyeIcon size={16} />} title="Branding" text="Make the page look like yours. All optional.">
          <div className="pb-card pb-card-form">
            <Field label="Logo" htmlFor="sp-logo" hint="A link to an image, shown next to the title.">
              <div className="pb-logo-field">
                <span className="pb-logo-preview">{logo.trim() ? <img src={withScheme(logo)} alt="" /> : null}</span>
                <Input id="sp-logo" value={logo} onChange={(e) => setLogo(e.target.value)} placeholder="https://acme.com/logo.svg" />
              </div>
            </Field>
            <Field label="Website" htmlFor="sp-site" hint="Visitors get a link back to it.">
              <Input id="sp-site" value={site} onChange={(e) => setSite(e.target.value)} placeholder="https://acme.com" />
            </Field>
            <Field label="Description" htmlFor="sp-desc" hint="A line above the status.">
              <Textarea id="sp-desc" value={description} onChange={(e) => setDescription(e.target.value)} rows={2} maxLength={200} placeholder="Live status of the Acme apps." />
            </Field>
          </div>
        </Section>

        {page && <ReadmeBadge page={page} />}
      </div>

      <div className="pb-editor-foot">
        {page && <Button type="button" variant="ghost" className="pb-danger-text" onClick={() => setRemoving(true)}>Delete page</Button>}
        <span className="pb-editor-foot-end">{actions}</span>
      </div>

      <Confirm
        open={removing}
        title={`Delete ${page?.title}?`}
        action="Delete page"
        onClose={() => setRemoving(false)}
        onConfirm={async () => {
          await api("DELETE", `/status-pages/${id}`);
          toast("Page deleted");
          navigate("/status-pages");
        }}
      >
        Its link stops working. Your monitors and their history stay.
      </Confirm>
    </form>
  );
}

/** A badge for a README that shows the page's status and links to it. */
function ReadmeBadge({ page }: { page: StatusPageConfig }) {
  const markdown = `[![status](${badge(page)})](${statusPageURL(page)})`;
  return (
    <Section icon={<CodeIcon size={16} />} title="README badge" text="Shows the page's status in a README and links to it.">
      <div className="pb-card pb-card-form">
        <img className="pb-badge-preview" src={`/api/status/${page.slug}/badge.svg`} alt="Status badge" />
        <div className="pb-code"><code>{markdown}</code><CopyButton value={markdown} size={14} /></div>
      </div>
    </Section>
  );
}

const isIP = (host: string) => /^[\d.]+$/.test(host) || host.includes(":");

/** The steps to put a page on its own domain, with a check that says what's left. */
function DomainSetup({ page }: { page: StatusPageConfig }) {
  const { data: me } = useApi<{ domain: string }>("/me", 0);
  const [checking, setChecking] = useState(false);
  const [result, setResult] = useState<{ ok: boolean; message: string }>();
  const auto = !!me?.domain; // PingBuddy handles HTTPS itself, no proxy step
  const here = me?.domain || location.hostname;
  // A CNAME follows the dashboard if it moves. Opened by IP, there's no name to point at.
  const record = isIP(here) ? { type: "A", value: here } : { type: "CNAME", value: here };
  const caddy = `${page.domain} {\n  reverse_proxy localhost:8080\n}`;

  async function check() {
    setChecking(true);
    try {
      setResult(await api("POST", `/status-pages/${page.id}/check`));
    } catch (err) {
      setResult({ ok: false, message: (err as ApiError).message });
    } finally {
      setChecking(false);
    }
  }

  return (
    <ol className="pb-steps">
      <li>
        <b>Add a DNS record</b> where you manage the domain.
        <div className="pb-dns">
          <span><small>Type</small><code>{record.type}</code></span>
          <span><small>Name</small><code>{page.domain}</code></span>
          <span><small>Value</small><span className="pb-dns-value"><code>{record.value}</code><CopyButton value={record.value} size={14} /></span></span>
        </div>
      </li>
      {!auto && (
        <li>
          <b>Add the domain to your proxy</b>, so it reaches PingBuddy and gets HTTPS. With Caddy:
          <div className="pb-code"><code>{caddy}</code><CopyButton value={caddy} size={14} /></div>
        </li>
      )}
      <li>
        <b>Check it.</b>{auto && " PingBuddy gets the HTTPS certificate on the first visit, which can take a few seconds."}
        <div className="pb-check">
          <Button type="button" onClick={check} disabled={checking}>{checking ? "Checking…" : "Check domain"}</Button>
          {result && <p role="status" data-tone={result.ok ? "up" : "down"}>{result.ok && <CheckIcon size={14} />}{result.message}</p>}
        </div>
      </li>
    </ol>
  );
}
