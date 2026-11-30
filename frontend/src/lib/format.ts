export function dur(ms: number): string {
  const m = Math.round(ms / 60000);
  const d = Math.floor(m / 1440), h = Math.floor((m % 1440) / 60), mm = m % 60;
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${String(mm).padStart(2, "0")}m`;
  return `${mm}m`;
}

export function ago(iso: string, now: number): string {
  const ms = now - Date.parse(iso);
  if (ms < 60000) return "just now";
  return `${dur(ms)} ago`;
}

export function clock(iso: string): string {
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
}

// "as of 10:05", "as of yesterday 16:40", "as of Mon 09:12"
export function asOf(iso: string, now: number): string {
  const t = new Date(iso), n = new Date(now);
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((day(n) - day(t)) / 86400000);
  if (diff === 0) return clock(iso);
  if (diff === 1) return `yesterday ${clock(iso)}`;
  if (diff < 7) return `${t.toLocaleDateString([], { weekday: "short" })} ${clock(iso)}`;
  return t.toLocaleDateString([], { day: "numeric", month: "short" });
}

// "14:58", or "Thu 02:00" when it is not today.
export function when(iso: string, now: number): string {
  const t = new Date(iso);
  if (t.toDateString() === new Date(now).toDateString()) return clock(iso);
  if (Math.abs(Date.parse(iso) - now) > 6 * 86400000) return t.toLocaleDateString([], { day: "numeric", month: "short" });
  return `${t.toLocaleDateString([], { weekday: "short" })} ${clock(iso)}`;
}

export function resetText(iso: string, now: number, verb = "resets"): string {
  const ms = Date.parse(iso) - now;
  return ms > 0 && ms < 86400000 ? `${verb} ${when(iso, now)} · in ${dur(ms)}` : `${verb} ${when(iso, now)}`;
}

export function human(n: number): string {
  if (n >= 1e9) return `${(n / 1e9).toFixed(1)}B`;
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)}M`;
  if (n >= 1e3) return `${(n / 1e3).toFixed(1)}k`;
  return String(n);
}

/** The directory a path lives in: "/work/projects" for ".../repo/hivemind". */
export function parent(p: string): string {
  const t = p.replace(/\/+$/, "");
  if (!t) return p ? "/" : "";
  const i = t.lastIndexOf("/");
  return i <= 0 ? "/" : t.slice(0, i);
}

export function base(p: string): string {
  return p ? p.replace(/\/+$/, "").split("/").pop() || p : "—";
}

// A path's last component, or its last two when another path in the list
// ends the same way.
export function label(path: string, all: string[]): string {
  const b = base(path);
  if (all.filter((p) => base(p) === b).length <= 1) return b;
  const parts = path.replace(/\/+$/, "").split("/");
  return parts.slice(-2).join("/");
}

export function bytes(n: number): string {
  return n < 1024 ? `${n} B` : `${(n / 1024).toFixed(1)} kB`;
}

/** "1 prompt", "2 prompts"; the plural form when it is not just +s. */
export function plural(n: number, one: string, many = one + "s"): string {
  return `${n.toLocaleString()} ${n === 1 ? one : many}`;
}

/** The exact value behind an abbreviated one, for a tooltip: "47,212,330". */
export function exact(n: number): string {
  return n.toLocaleString();
}

/** A path cut from the front, where paths are alike: "…/repo/hivemind/frontend". */
export function tail(path: string, max = 48): string {
  if (!path || path.length <= max) return path;
  const parts = path.split("/");
  let out = parts.pop()!;
  // "…/" is two characters and each joined part adds a "/".
  while (parts.length && out.length + parts[parts.length - 1].length + 3 <= max) out = parts.pop() + "/" + out;
  return "…/" + out;
}
