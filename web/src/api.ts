import { useCallback, useEffect, useState } from "react";

export interface Check {
  at: string;
  up: boolean;
  response_ms: number;
  error: string;
}

export interface Monitor {
  id: number;
  url: string;
  name: string;
  interval_minutes: number;
  expect_status: number;
  expect_body: string;
  paused: boolean;
  alert_all: boolean;
  channels: number[];
  status: "pending" | "up" | "down";
  next_check: string;
  cert_expires: string | null;
  last_check: Check | null;
  uptime: { day: number | null; week: number | null; month: number | null };
}

/** The fields PUT /monitors/{id} takes, from a monitor. */
export function monitorInput(m: Monitor) {
  const { url, name, interval_minutes, expect_status, expect_body, paused, alert_all, channels } = m;
  return { url, name, interval_minutes, expect_status, expect_body, paused, alert_all, channels };
}

export interface Day {
  date: string;
  uptime: number;
  checks: number;
  down: number;
  avg_ms: number;
}

export interface JobRun {
  at: string;
  ok: boolean;
  status_code: number;
  response_ms: number;
  error: string;
}

export interface Job {
  id: number;
  url: string;
  method: "GET" | "POST";
  body: string;
  headers: string;
  schedule: string;
  enabled: boolean;
  next_run: string; // for a heartbeat, when a missing ping counts as missed
  last_run: JobRun | null;
  name: string; // a heartbeat's name. A heartbeat has a token instead of a URL
  token: string;
  grace_minutes: number;
}

export type ChannelKind = "email" | "discord" | "slack" | "webhook";

export interface Channel {
  id: number;
  kind: ChannelKind;
  target: string;
  name: string;
}

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

// The server writes errors as plain lowercase sentences; they read better capitalized.
const sentence = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch("/api" + path, {
      method,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "Can't reach PingBuddy. Is the server running?");
  }
  if (res.status === 401 && path !== "/login") window.dispatchEvent(new Event("pingbuddy:signed-out"));
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new ApiError(res.status, sentence(data.error ?? `Something went wrong (${res.status})`));
  }
  return res.status === 204 ? (undefined as T) : res.json();
}

/** Loads path, then again every refresh ms and whenever the tab comes back. */
export function useApi<T>(path: string, refresh = 30_000) {
  const [data, setData] = useState<T>();
  const [error, setError] = useState<ApiError>();

  const load = useCallback(
    () => api<T>("GET", path).then((d) => { setData(d); setError(undefined); }, setError),
    [path],
  );

  useEffect(() => {
    setData(undefined);
    load();
    const onShow = () => { if (!document.hidden) load(); };
    document.addEventListener("visibilitychange", onShow);
    const timer = refresh ? setInterval(onShow, refresh) : undefined;
    return () => { document.removeEventListener("visibilitychange", onShow); clearInterval(timer); };
  }, [load, refresh]);

  return { data, error, reload: load };
}

export interface DataInfo {
  dir: string;
  size_bytes: number;
  checks: number;
  job_runs: number;
  oldest_check: string | null;
  retention_days: number;
}

export interface StatusPage {
  title: string;
  description: string;
  logo_url: string;
  site_url: string;
  monitors: { name: string; status: "up" | "down" | "pending" | "paused"; days: Day[] }[];
  incidents: { name: string; start: string; end: string | null }[];
}

/** Where visitors open a status page: its own domain, or its address here. */
export const statusPageURL = (p: StatusPageConfig) => (p.domain ? `https://${p.domain}` : `${location.origin}/status/${p.slug}`);

export interface StatusPageConfig {
  id: number;
  slug: string;
  title: string;
  description: string;
  logo_url: string;
  site_url: string;
  domain: string;
  monitors: { monitor_id: number; name: string }[];
}

export type Me = { email: string; version: string; domain: string; update: string; update_check: boolean; install: string; updater: boolean; update_error: string };

/** How PingBuddy sends email. Keys and passwords never come back from the server. */
export type EmailSetup = { source: "" | "file" | "dashboard"; provider: "resend" | "smtp"; from: string; smtp_host: string; smtp_port: number; smtp_username: string };
