import { useEffect, useState } from "react";
import { Avatar, Button } from "@snowztech/ui";
import { Menu, ThemeToggle } from "@snowztech/ui/client";
import { api, ApiError } from "./api";
import { AuthPage } from "./pages/auth";
import { JobPage, JobsPage } from "./pages/jobs";
import { MonitorPage, MonitorsPage } from "./pages/monitors";
import { SettingsPage } from "./pages/settings";
import { StatusPageEditor, StatusPagesPage } from "./pages/status-pages";
import { StatusPage } from "./pages/status";
import { Link, navigate, usePath } from "./router";
import { LoadError } from "./ui";

type Session = { state: "loading" } | { state: "setup" } | { state: "signed-out" } | { state: "in"; email: string } | { state: "error"; error: ApiError };

export function App() {
  const m = usePath().match(/^\/status(?:\/([a-z0-9-]+))?\/?$/);
  return m ? <StatusPage key={m[1]} slug={m[1] ?? ""} /> : <Dashboard />;
}

function Dashboard() {
  const [session, setSession] = useState<Session>({ state: "loading" });

  async function check() {
    try {
      const me = await api<{ email: string }>("GET", "/me");
      setSession({ state: "in", email: me.email });
    } catch (err) {
      const e = err as ApiError;
      if (e.status !== 401) return setSession({ state: "error", error: e });
      const { needed } = await api<{ needed: boolean }>("GET", "/setup");
      setSession({ state: needed ? "setup" : "signed-out" });
    }
  }

  useEffect(() => {
    check();
    const out = () => setSession((s) => (s.state === "in" ? { state: "signed-out" } : s));
    addEventListener("pingbuddy:signed-out", out);
    return () => removeEventListener("pingbuddy:signed-out", out);
  }, []);

  switch (session.state) {
    case "loading":
      return null;
    case "error":
      return <main className="pb-auth"><LoadError error={session.error} retry={check} /></main>;
    case "setup":
    case "signed-out":
      return <AuthPage setup={session.state === "setup"} onDone={(email) => setSession({ state: "in", email })} />;
    case "in":
      return <Shell email={session.email} onSignOut={() => setSession({ state: "signed-out" })} />;
  }
}

const nav = [
  { to: "/", label: "Monitors", match: (p: string) => p === "/" || p.startsWith("/monitors") },
  { to: "/jobs", label: "Jobs", match: (p: string) => p.startsWith("/jobs") },
  { to: "/status-pages", label: "Status", match: (p: string) => p.startsWith("/status-pages") },
];

function Shell({ email, onSignOut }: { email: string; onSignOut: () => void }) {
  const path = usePath();

  return (
    <>
      <header className="pb-header">
        <div className="pb-header-inner">
          <Link to="/" className="pb-brand">
            <img src="/logo-dark.svg" alt="" className="pb-only-dark" />
            <img src="/logo-light.svg" alt="" className="pb-only-light" />
            PingBuddy
          </Link>
          <nav className="sn-segmented pb-nav" aria-label="Main">
            {nav.map((n) => (
              <Link key={n.to} to={n.to} aria-current={n.match(path) ? "page" : undefined}>{n.label}</Link>
            ))}
          </nav>
          <div className="pb-header-end">
            <ThemeToggle />
            <Menu
              trigger={<button type="button" className="pb-avatar-btn" aria-label={`Account, ${email}`}><Avatar name={email} size={28} /></button>}
              items={[
                { label: email, disabled: true, onSelect: () => {} },
                "separator",
                { label: "Settings", onSelect: () => navigate("/settings") },
                {
                  label: "Sign out",
                  onSelect: async () => {
                    await api("POST", "/logout");
                    navigate("/");
                    onSignOut();
                  },
                },
              ]}
            />
          </div>
        </div>
      </header>
      <main className="pb-main">
        <Page path={path} />
      </main>
    </>
  );
}

function Page({ path }: { path: string }) {
  let m: RegExpMatchArray | null;
  if (path === "/") return <MonitorsPage />;
  if ((m = path.match(/^\/monitors\/(\d+)$/))) return <MonitorPage key={m[1]} id={m[1]} />;
  if (path === "/jobs") return <JobsPage />;
  if ((m = path.match(/^\/jobs\/(\d+)$/))) return <JobPage key={m[1]} id={m[1]} />;
  if (path === "/status-pages") return <StatusPagesPage />;
  if ((m = path.match(/^\/status-pages\/(new|\d+)$/))) return <StatusPageEditor key={m[1]} id={m[1]} />;
  if (path === "/settings") return <SettingsPage />;
  return (
    <div className="pb-empty">
      <h2>Nothing here</h2>
      <p>This page doesn't exist. It may have been deleted.</p>
      <Button onClick={() => navigate("/")}>Back to monitors</Button>
    </div>
  );
}
