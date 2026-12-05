import { useState, type ReactNode } from "react";
import { Button, Callout } from "@snowztech/ui";
import { Dialog } from "@snowztech/ui/client";
import type { ApiError } from "./api";

export function PageHeader({ title, children, action }: { title: ReactNode; children?: ReactNode; action?: ReactNode }) {
  return (
    <header className="pb-page-head">
      <div>
        <h1>{title}</h1>
        {children && <div className="pb-page-sub">{children}</div>}
      </div>
      {action && <div className="pb-page-action">{action}</div>}
    </header>
  );
}

/** The site's own favicon, straight from the site, or its first letter when it has none. */
export function SiteIcon({ url, size = 20 }: { url: string; size?: number }) {
  const [failed, setFailed] = useState(false);
  let origin = "";
  let letter = "?";
  try {
    const u = new URL(url);
    origin = u.origin;
    letter = u.hostname.replace(/^www\./, "").charAt(0).toUpperCase();
  } catch {}
  return (
    <span className="pb-site-icon" style={{ width: size, height: size, fontSize: size * 0.55 }} aria-hidden="true">
      {failed || !origin ? letter : <img src={`${origin}/favicon.ico`} alt="" onError={() => setFailed(true)} />}
    </span>
  );
}

export function Loading({ rows = 3 }: { rows?: number }) {
  return (
    <div className="pb-loading" aria-busy="true" aria-label="Loading">
      <div className="pb-skeleton" style={{ width: 180, height: 28 }} />
      {Array.from({ length: rows }, (_, i) => <div key={i} className="pb-skeleton" style={{ height: 56 }} />)}
    </div>
  );
}

export function LoadError({ error, retry }: { error: ApiError; retry: () => void }) {
  return (
    <Callout variant="danger" title={error.status === 404 ? "Not found" : "Couldn't load this"}>
      <p>{error.status === 404 ? "It may have been deleted." : error.message}</p>
      {error.status !== 404 && <Button size="sm" onClick={retry}>Try again</Button>}
    </Callout>
  );
}

export function Stat({ label, value, tone }: { label: string; value: ReactNode; tone?: "success" | "warning" | "danger" }) {
  return (
    <div className="pb-stat">
      <div className="pb-stat-label">{label}</div>
      <div className="pb-stat-value" data-tone={tone}>{value}</div>
    </div>
  );
}

export function Confirm({ open, title, children, action, onConfirm, onClose }: {
  open: boolean;
  title: string;
  children: ReactNode;
  action: string;
  onConfirm: () => Promise<unknown>;
  onClose: () => void;
}) {
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={title}
      actions={
        <>
          <Button variant="ghost" onClick={onClose}>Cancel</Button>
          <Button
            variant="danger"
            disabled={busy}
            onClick={async () => {
              setBusy(true);
              try { await onConfirm(); } finally { setBusy(false); }
            }}
          >
            {action}
          </Button>
        </>
      }
    >
      {children}
    </Dialog>
  );
}

export function Dots() {
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
      <circle cx="3" cy="8" r="1.4" /><circle cx="8" cy="8" r="1.4" /><circle cx="13" cy="8" r="1.4" />
    </svg>
  );
}

/** A settings section: what it is on the left, the settings on the right. */
export function Section({ icon, title, text, children }: { icon: ReactNode; title: string; text: string; children: ReactNode }) {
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
export function Setting({ label, tag, hint, children, tone }: { label: string; tag?: string; hint?: ReactNode; children?: ReactNode; tone?: "danger" }) {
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
