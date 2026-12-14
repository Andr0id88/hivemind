import type { Terminal } from "@xterm/xterm";
import { errText, service } from "./api/rpc";
import type { TerminalIO } from "./terminal-io";

const P = service("PasteService");

/** An image pasted into a terminal, shown as a chip until the prompt is sent. */
interface PastedImage { path: string; url: string }

const IMAGE = /^image\/(png|jpeg|gif|webp)$/;

function toBase64(buf: ArrayBuffer): string {
  let bin = "";
  const b = new Uint8Array(buf);
  for (let i = 0; i < b.length; i += 0x8000) bin += String.fromCharCode(...b.subarray(i, i + 0x8000));
  return btoa(bin);
}

function mimeOf(path: string): string {
  const ext = path.split(".").pop()?.toLowerCase();
  return ext === "jpg" ? "image/jpeg" : `image/${ext}`;
}

/** Each tab owns its chips and object URLs. */
export class TerminalPaste {
  images = $state.raw<PastedImage[]>([]);
  private inserting = false;
  private term: Terminal;
  private io: TerminalIO;
  private agent: () => Promise<string>;

  constructor(term: Terminal, io: TerminalIO, agent: () => Promise<string>) {
    this.term = term;
    this.io = io;
    this.agent = agent;
  }

  listen() {
    this.term.element?.addEventListener("paste", this.onPaste, true);
  }

  private onPaste = (e: ClipboardEvent) => {
    const items = [...(e.clipboardData?.items ?? [])];
    // Copied text often carries a picture of itself. Let xterm handle the text.
    if (items.some(i => i.type === "text/plain")) return;
    const image = items.find(i => IMAGE.test(i.type))?.getAsFile();
    if (!image) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    void this.files([image]);
  };

  input(text: string) {
    // xterm emits paste data synchronously through onData. It already owns
    // this place in the queue, including when bracketed paste is enabled.
    if (this.inserting) {
      void this.io.type(text);
      return;
    }
    void this.io.prepare(() => {
      const submitted = text === "\r" ? this.images : undefined;
      const result = this.io.type(text);
      if (submitted?.length) {
        void result.then(sent => { if (sent) this.clear(submitted); });
      }
    });
  }

  private insert(text: string) {
    this.inserting = true;
    try { this.term.paste(text); }
    finally { this.inserting = false; }
  }

  private async deliver(path: string, image: File | string, current: () => boolean) {
    const agent = await this.agent();
    if (!current()) return;
    if (agent === "copilot") this.insert(`@${path} `);
    else {
      // Claude Code and Codex need just the path inside the pasted range.
      this.insert(path);
      void this.io.type(" ");
    }
    const url = typeof image === "string" ? image : URL.createObjectURL(image);
    this.images = [...this.images, { path, url }];
    if (this.term.element?.isConnected && document.activeElement === document.body) this.term.focus();
  }

  files(files: File[]) {
    return this.io.prepare(async current => {
      const problems: string[] = [];
      for (const file of files) {
        if (!current()) return;
        if (!IMAGE.test(file.type)) {
          problems.push(`${file.name}: expected PNG, JPEG, GIF or WebP`);
          continue;
        }
        try {
          const saved = await P<{ path: string }>("Save", toBase64(await file.arrayBuffer()));
          if (current()) await this.deliver(saved.path, file, current);
        } catch (e) {
          problems.push(`${file.name}: ${errText(e)}`);
        }
      }
      if (problems.length) throw Error(problems.join(", "));
    });
  }

  clipboard() {
    return this.io.prepare(async current => {
      try {
        // The desktop WebView may lack access to text available to the native clipboard.
        const got = await P<{ path: string; data?: string; text?: string; read?: boolean }>("FromClipboard");
        if (!current()) return;
        if (got.path) {
          const url = got.data ? `data:${mimeOf(got.path)};base64,${got.data}` : "";
          await this.deliver(got.path, url, current);
        } else {
          const text = got.read ? got.text : await navigator.clipboard.readText();
          if (text && current()) this.insert(text);
        }
      } catch (e) {
        throw Error(`Could not paste from the clipboard: ${errText(e)}`);
      }
    });
  }

  clear(submitted = this.images) {
    this.images = this.images.filter(image => {
      if (!submitted.includes(image)) return true;
      if (image.url.startsWith("blob:")) URL.revokeObjectURL(image.url);
      return false;
    });
  }

  dispose() {
    this.term.element?.removeEventListener("paste", this.onPaste, true);
    this.clear();
  }
}
