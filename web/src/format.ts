import type { Monitor } from "./api";

/** example.com/health, without the scheme and without a lone slash. */
export function siteName(url: string) {
  try {
    const u = new URL(url);
    const path = u.pathname === "/" ? "" : u.pathname;
    return u.host + path + u.search;
  } catch {
    return url;
  }
}

const rtf = new Intl.RelativeTimeFormat("en", { numeric: "auto" });
const steps: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
];

/** "3 minutes ago", "in 2 hours", "just now". */
export function relative(iso: string | Date) {
  const secs = (new Date(iso).getTime() - Date.now()) / 1000;
  if (Math.abs(secs) < 45) return secs > 1 ? "in a few seconds" : "just now";
  for (const [unit, size] of steps) {
    if (Math.abs(secs) >= size || unit === "minute") return rtf.format(Math.round(secs / size), unit);
  }
  return "";
}

export function time(iso: string) {
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function dateTime(iso: string) {
  return new Date(iso).toLocaleString([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

export function ms(n: number) {
  return n < 1000 ? `${n} ms` : `${(n / 1000).toFixed(1)} s`;
}

/** 100%, 99.98%, or a dash when there are no checks yet. */
export function percent(n: number | null | undefined) {
  if (n == null) return "–";
  if (n >= 99.995) return "100%";
  return `${n.toFixed(2)}%`;
}

export type State = "up" | "down" | "paused" | "pending";

export function monitorState(m: Monitor): State {
  return m.paused ? "paused" : m.status;
}

export const stateLabel: Record<State, string> = {
  up: "Up",
  down: "Down",
  paused: "Paused",
  pending: "Waiting for first check",
};

export const stateColor: Record<State, string> = {
  up: "var(--sn-success)",
  down: "var(--sn-danger)",
  paused: "var(--sn-fg-faint)",
  pending: "var(--sn-fg-faint)",
};

export const intervals = [
  { value: 1, short: "minute" },
  { value: 5, short: "5 minutes" },
  { value: 15, short: "15 minutes" },
  { value: 30, short: "30 minutes" },
  { value: 60, short: "hour" },
  { value: 1440, short: "day" },
];

/** "every 5 minutes", "every hour", "every day". */
export function every(minutes: number) {
  const known = intervals.find((i) => i.value === minutes);
  return `every ${known ? known.short : `${minutes} minutes`}`;
}

/** "certificate expires in 54 days", and whether it's close enough that PingBuddy warns about it. */
export function certificate(expires: string | null) {
  if (!expires) return null;
  const at = new Date(expires);
  const days = Math.floor((at.getTime() - Date.now()) / 86_400_000);
  const text =
    days < 0 ? "certificate expired"
    : days === 0 ? "certificate expires today"
    : days === 1 ? "certificate expires tomorrow"
    : `certificate expires in ${days} days`;
  return { text, soon: days <= 14, date: at.toLocaleDateString(undefined, { dateStyle: "long" }) };
}

/** Slow answers get a warning color, so they stand out before they turn into outages. */
export const slow = (n: number) => n >= 1000;

export const schedules = [
  { value: "* * * * *", label: "Every minute" },
  { value: "*/5 * * * *", label: "Every 5 minutes" },
  { value: "*/15 * * * *", label: "Every 15 minutes" },
  { value: "0 * * * *", label: "Every hour" },
  { value: "0 0 * * *", label: "Every day at midnight" },
  { value: "0 0 * * 1", label: "Every Monday at midnight" },
];

export const graces = [
  { value: 5, label: "5 minutes" },
  { value: 15, label: "15 minutes" },
  { value: 60, label: "1 hour" },
  { value: 360, label: "6 hours" },
  { value: 1440, label: "1 day" },
];

/** The name people gave a monitor, or its address. */
export const monitorName = (m: { name: string; url: string }) => m.name || siteName(m.url);

export const jobName = (j: { token: string; name: string; url: string }) => (j.token ? j.name : siteName(j.url));

/** When a heartbeat's next ping should come, before its grace time. */
export const pingExpected = (j: { next_run: string; grace_minutes: number }) => new Date(new Date(j.next_run).getTime() - j.grace_minutes * 60_000);

export const pingCommand = (token: string) => `curl -fsS -m 10 --retry 3 ${location.origin}/ping/${token}`;

export function scheduleLabel(cron: string) {
  return schedules.find((s) => s.value === cron)?.label ?? cron;
}

/** Adds https:// when someone types a bare domain, the way a browser would. */
export function withScheme(url: string) {
  const u = url.trim();
  // Any scheme:// stays, so ftp://x reaches the server and gets a clear "http or https only".
  if (!u || /^[a-z][a-z0-9+.-]*:\/\//i.test(u)) return u;
  return `${isLocal(u) ? "http" : "https"}://${u}`;
}

// Services on the same machine or network, like localhost:3000, a private IP
// or a Docker service name, rarely have HTTPS.
function isLocal(address: string) {
  if (address.startsWith("[")) return address.startsWith("[::1]");
  const host = address.split(/[/:?#]/)[0].toLowerCase();
  return (
    !host.includes(".") ||
    /\.(local|internal|lan)$/.test(host) ||
    /^(127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)[\d.]+$/.test(host)
  );
}

/** 840 KB, 12.4 MB, 1.2 GB. */
export function bytes(n: number) {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${i === 0 || n >= 100 ? Math.round(n) : n.toFixed(1)} ${units[i]}`;
}

export const count = (n: number) => n.toLocaleString();
