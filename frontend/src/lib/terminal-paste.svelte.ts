import type { Terminal } from "@xterm/xterm";
import { errText, service } from "./api/rpc";
import type { TerminalIO } from "./terminal-io";

const P = service("PasteService");

/** An image pasted into a terminal, shown as a chip until the prompt is sent. */
interface PastedImage { path: string; name: string; url: string }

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
  inspecting = $state.raw<PastedImage | null>(null);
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
    if (items.some(i => i.kind === "string" && i.type === "text/plain")) return;
    const images = items.filter(i => i.kind === "file").map(i => i.getAsFile());
    if (!images.length) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    if (images.some(file => !file)) {
      void this.io.prepare(() => { throw Error("Could not read a file from the clipboard"); });
      return;
    }
    void this.files(images.filter((file): file is File => file !== null));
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

  private deliver(path: string, image: File | string, agent: string) {
    if (agent === "copilot") this.insert(`@${path} `);
    else {
      // Claude Code and Codex need just the path inside the pasted range.
      this.insert(path);
      void this.io.type(" ");
    }
    const url = typeof image === "string" ? image : URL.createObjectURL(image);
    const name = typeof image === "string" ? path.split("/").pop() || path : image.name;
    this.images = [...this.images, { path, name, url }];
    if (this.term.element?.isConnected && document.activeElement === document.body) this.term.focus();
  }

  files(files: File[]) {
    return this.io.prepare(async current => {
      // Validate and save the whole batch before inserting any paths. Enter
      // stays behind this operation in the same per-terminal input queue.
      for (const file of files) {
        if (!IMAGE.test(file.type)) throw Error(file.name + ": expected PNG, JPEG, GIF or WebP");
        if (file.size > 20 * 1024 * 1024) throw Error(file.name + ": image exceeds 20 MiB");
      }
      const saved: { path: string; file: File }[] = [];
      for (const file of files) {
        if (!current()) return;
        try {
          const { path } = await P<{ path: string }>("Save", toBase64(await file.arrayBuffer()));
          saved.push({ path, file });
        } catch (e) {
          throw Error(file.name + ": " + errText(e));
        }
      }
      if (!current()) return;
      const agent = await this.agent();
      if (current()) for (const { path, file } of saved) this.deliver(path, file, agent);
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
          const agent = await this.agent();
          if (current()) this.deliver(got.path, url, agent);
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
    if (this.inspecting && submitted.includes(this.inspecting)) this.inspecting = null;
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
