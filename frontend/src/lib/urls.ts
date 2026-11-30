export interface URLItem { url: string; title: string }

export function webURL(raw: string): string | null {
  try {
    const url = new URL(raw);
    return ["http:", "https:"].includes(url.protocol) && url.hostname ? url.href : null;
  } catch { return null; }
}

/** Keep balanced URL parentheses, but discard punctuation surrounding prose links. */
export function extractURLs(text: string): URLItem[] {
  const found = new Map<string, URLItem>();
  for (const match of text.matchAll(/https?:\/\/[^\s<>"'`\x00-\x1f]+/gi)) {
    let raw = match[0].replace(/[.,;:!?]+$/, "");
    for (const [open, close] of [["(", ")"], ["[", "]"], ["{", "}"]]) {
      while (raw.endsWith(close) && raw.split(close).length > raw.split(open).length) raw = raw.slice(0, -1);
    }
    raw = raw.replace(/[.,;:!?]+$/, "");
    const url = webURL(raw);
    if (url && !found.has(url)) found.set(url, { url, title: new URL(url).host });
  }
  return [...found.values()];
}

interface BufferLine { isWrapped: boolean; translateToString(trimRight?: boolean): string }
interface Buffer { length: number; viewportY: number; getLine(index: number): BufferLine | undefined }
/** Rejoin xterm's soft wraps before extracting URLs, without joining separate lines. */
export function terminalURLText(buffer: Buffer, rows: number, scrollback: boolean): string {
  const start = scrollback ? 0 : buffer.viewportY, end = scrollback ? buffer.length : Math.min(buffer.length, start + rows);
  let text = "";
  for (let i = start; i < end; i++) {
    const line = buffer.getLine(i);
    if (!line) continue;
    text += (i > start && !line.isWrapped ? "\n" : "") + line.translateToString(true);
  }
  return text;
}

/** Only the visible app view, not hidden dialogs or background navigation. */
export function pageURLs(root: HTMLElement | null): URLItem[] {
  if (!root) return [];
  const found = new Map(extractURLs(root.innerText).map(r => [r.url, r]));
  for (const a of root.querySelectorAll<HTMLAnchorElement>("a[href]")) {
    if (!a.getClientRects().length) continue;
    const url = webURL(a.href);
    if (url) found.set(url, { url, title: a.innerText.trim() || new URL(url).host });
  }
  return [...found.values()];
}
