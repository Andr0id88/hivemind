// OSC 52 is how tmux (and anything else in a terminal) copies to the
// clipboard: "<selection>;<base64>". Only a copy has text; a query does not.
import { test } from "node:test";
import assert from "node:assert/strict";
import { osc52Text, osc52Clipboard } from "../src/lib/osc52.ts";

const b64 = (s: string) => Buffer.from(s, "utf8").toString("base64");

test("a copy to the clipboard carries its text, decoded as UTF-8", () => {
  assert.equal(osc52Text("c;" + b64("hei på deg\n  innrykk\n")), "hei på deg\n  innrykk\n");
});

test("any selection, or none, is a copy", () => {
  assert.equal(osc52Text("ps;" + b64("primary too")), "primary too");
  assert.equal(osc52Text(";" + b64("default")), "default");
});

test("a query for the clipboard is not a copy", () => {
  assert.equal(osc52Text("c;?"), null);
});

test("an empty payload clears the clipboard", () => {
  assert.equal(osc52Text("c;"), "");
});

test("what is not base64 is not a copy", () => {
  assert.equal(osc52Text("c;not base64!"), null);
  assert.equal(osc52Text("no separator"), null);
});

// Only the focused terminal may write the clipboard, and every write says
// so; a write from any other terminal is dropped with a quiet note.
test("the focused terminal's copy is written, with a notice naming it", () => {
  assert.deepEqual(osc52Clipboard("text", true, "claude · api"), { write: true, notice: "Copied to clipboard from claude · api" });
  assert.deepEqual(osc52Clipboard("", true, "shell"), { write: true, notice: "Clipboard cleared from shell" });
});

test("an unfocused terminal's copy is dropped, and says so", () => {
  const r = osc52Clipboard("secret", false, "build log");
  assert.equal(r.write, false);
  assert.match(r.notice, /build log/);
  assert.match(r.notice, /focused/);
});

test("a query or malformed sequence writes nothing and says nothing", () => {
  assert.deepEqual(osc52Clipboard(null, true, "shell"), { write: false, notice: "" });
  assert.deepEqual(osc52Clipboard(null, false, "shell"), { write: false, notice: "" });
});
