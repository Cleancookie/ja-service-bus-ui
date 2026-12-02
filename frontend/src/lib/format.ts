import type { PropsTarget } from "./types";

/** Display helpers. Kept out of components so the table and the detail pane
    render timestamps and sizes identically. */

export function shortTime(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";

  const now = new Date();
  const sameDay =
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate();

  const time = d.toLocaleTimeString(undefined, {
    hour12: false,
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
  if (sameDay) return time;

  const date = d.toLocaleDateString(undefined, {
    day: "2-digit",
    month: "short",
  });
  return `${date} ${time}`;
}

export function fullTime(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toISOString().replace("T", " ").replace("Z", "Z");
}

/** relative renders a signed offset, so an expired lock reads as expired
    rather than as a timestamp the reader has to compare by hand. */
export function relative(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";

  const deltaMs = d.getTime() - Date.now();
  const past = deltaMs < 0;
  const secs = Math.abs(deltaMs) / 1000;

  let text: string;
  if (secs < 60) text = `${Math.round(secs)}s`;
  else if (secs < 3600) text = `${Math.round(secs / 60)}m`;
  else if (secs < 86400) text = `${Math.round(secs / 3600)}h`;
  else text = `${Math.round(secs / 86400)}d`;

  return past ? `${text} ago` : `in ${text}`;
}

export function bytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

export function count(n: number): string {
  return n.toLocaleString();
}

/** preview flattens a body to a single line for the table's last column. */
export function preview(body: string, limit = 160): string {
  const flat = body.replace(/\s+/g, " ").trim();
  return flat.length > limit ? `${flat.slice(0, limit)}…` : flat;
}

/** describeValue labels a property's JSON type, because a string "false" and a
    boolean false are different things when a SQL filter is involved. */
export function describeValue(v: unknown): string {
  if (v === null || v === undefined) return "null";
  if (Array.isArray(v)) return "array";
  return typeof v;
}

export function stringifyValue(v: unknown): string {
  if (v === null || v === undefined) return "null";
  if (typeof v === "object") return JSON.stringify(v);
  return String(v);
}

/** duration renders an ISO 8601 duration (PT1M, P14D) as "1m", "14d".
    .NET's TimeSpan.MaxValue, which ARM uses for "no limit", reads as "never". */
export function duration(iso: string): string | null {
  const m = /^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:([\d.]+)S)?)?$/.exec(iso);
  if (!m || iso === "P" || iso === "PT") return null;
  const [d, h, min, s] = m.slice(1).map((x) => Number(x ?? 0));
  if (d >= 10675199) return "never";
  const parts = [d && `${d}d`, h && `${h}h`, min && `${min}m`, s && `${+s.toFixed(3)}s`].filter(Boolean);
  return parts.length ? parts.join(" ") : "0s";
}

/** portalUrl links a tree node to its blade in the Azure portal. */
export function portalUrl(t: PropsTarget): string {
  const path = {
    namespace: "",
    topic: `/topics/${t.name}`,
    queue: `/queues/${t.name}`,
    subscription: `/topics/${t.topic}/subscriptions/${t.name}`,
  }[t.kind];
  return `https://portal.azure.com/#resource${t.nsId}${path}`;
}
