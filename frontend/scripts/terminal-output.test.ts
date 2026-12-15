import { test } from "node:test";
import assert from "node:assert/strict";
import xterm from "@xterm/xterm";
import { terminalOutput } from "../src/lib/terminal-output.ts";

test("restoring output renders text and modes without replying to old tmux queries", async () => {
  const term = new xterm.Terminal({ allowProposedApi: true });
  const sent: string[] = [];
  term.onData(data => sent.push(data));
  const clipboard: string[] = [];
  term.parser.registerOscHandler(52, data => { clipboard.push(data); return true; });
  const output = terminalOutput(term);
  const bytes = (s: string) => new TextEncoder().encode(s);
  const drained = () => new Promise<void>(resolve => term.write("", resolve));
  try {
    output(bytes("shell$ \x1b[?2004h\x1b["), "history");
    output(bytes("c\x1b[>c\x1b[?2026$p\x1b[6n\x1b]52;c;b2xk\x07"), "history");
    await drained();
    assert.equal(term.buffer.active.getLine(0)?.translateToString(true), "shell$ ");
    assert.equal(term.modes.bracketedPasteMode, true);
    assert.deepEqual(sent, []);
    assert.deepEqual(clipboard, []);
    // Live and replayed writes can be queued before xterm parses either.
    output(bytes("\x1b[c"));
    output(bytes("\x1b[>c\x1b[?2026$p"), "history");
    output(bytes("\x1b[6n\x1b]52;c;bmV3\x07"));
    await drained();
    assert.deepEqual(sent, ["\x1b[?1;2c", "\x1b[1;8R"]);
    assert.deepEqual(clipboard, ["c;bmV3"]);
  } finally { term.dispose(); }
});

test("a second reader can still copy from its focused live terminal", async () => {
  const term = new xterm.Terminal({ allowProposedApi: true });
  const clipboard: string[] = [];
  const sent: string[] = [];
  term.onData(data => sent.push(data));
  term.parser.registerOscHandler(52, data => { clipboard.push(data); return true; });
  const output = terminalOutput(term);
  try {
    // Another reader fetched this live chunk first. It already answered
    // the query but may be in the background and unable to copy.
    output(new TextEncoder().encode("\x1b[c\x1b]52;c;bmV3\x07"), "duplicate");
    term.input("user input", true);
    await new Promise<void>(resolve => term.write("", resolve));
    assert.deepEqual(clipboard, ["c;bmV3"]);
    assert.deepEqual(sent, ["user input"]);
  } finally { term.dispose(); }
});
