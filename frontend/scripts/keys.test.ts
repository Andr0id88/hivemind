// Unit tests for the keyboard table, run by make test with
// node --experimental-strip-types (no test runner needed).
import { test } from "node:test";
import assert from "node:assert/strict";
import { DEFAULT_BINDINGS, chord, completions, leaderCompletions, effective, label } from "../src/lib/keys/bindings.ts";
import { fuzzy } from "../src/lib/keys/fuzzy.ts";
import { fieldJump } from "../src/lib/keys/menu.ts";

const ev = (key: string, mods: Partial<Record<"ctrlKey" | "shiftKey" | "altKey" | "metaKey", boolean>> = {}) =>
  ({ key, ctrlKey: false, shiftKey: false, altKey: false, metaKey: false, ...mods }) as KeyboardEvent;

test("chords name keys the way the table writes them", () => {
  assert.equal(chord(ev("g")), "g");
  assert.equal(chord(ev("G", { shiftKey: true })), "G");          // a shifted letter is the letter
  assert.equal(chord(ev("?", { shiftKey: true })), "?");
  assert.equal(chord(ev("K", { ctrlKey: true, shiftKey: true })), "ctrl+shift+k");
  assert.equal(chord(ev("f", { ctrlKey: true })), "ctrl+f");
  assert.equal(chord(ev("Enter")), "enter");
  assert.equal(chord(ev("ArrowDown")), "arrowdown");
  assert.equal(chord(ev(" ")), "space");
  assert.equal(chord(ev(" ", { ctrlKey: true })), "ctrl+space");
  assert.equal(chord(ev(" ", { shiftKey: true })), "shift+space");
});

test("every default command has keys, and no two share one in a scope", () => {
  const { problems } = effective({});
  assert.deepEqual(problems, []);
  for (const b of DEFAULT_BINDINGS) assert.ok(b.keys.length, b.command);
});

test("overrides replace, unbind and are checked", () => {
  const { bindings, problems } = effective({ "go.sessions": ["g  p"], "help.show": [], "no.such": ["x"] });
  assert.deepEqual(bindings.find((b) => b.command === "go.sessions")!.keys, ["g p"]);
  assert.deepEqual(bindings.find((b) => b.command === "help.show")!.keys, []);
  assert.ok(problems.some((p) => p.includes("no.such")));
  const clash = effective({ "go.hive": ["g o"] });
  assert.ok(clash.problems.some((p) => p.includes("g o") && p.includes("go.overview")), clash.problems.join("; "));
});

test("the new Previews shortcut preserves existing explicit assignments", () => {
  const { bindings, problems } = effective({ "go.sessions": ["g p"] });
  assert.equal(completions(bindings, "g").find(c => c.key === "p")?.command, "go.sessions");
  assert.equal(completions(bindings, "g").find(c => c.key === "v")?.command, "preview.show");
  assert.ok(problems.some(p => p.includes('"g p"') && p.includes("go.sessions wins")));

  const explicit = effective({ "go.sessions": ["g p"], "preview.show": ["g p"] });
  assert.equal(completions(explicit.bindings, "g").find(c => c.key === "p")?.command, "preview.show");
  const custom = effective({ "custom.open": ["g p"] }, ["custom.open"]);
  assert.equal(completions(custom.bindings, "g").find(c => c.key === "p")?.command, "custom.open");
  const unbound = effective({ "preview.show": [] });
  assert.ok(!completions(unbound.bindings, "g").some(c => c.command === "preview.show"));
});

test("fuzzy finds commands like fzf and ranks word starts first", () => {
  assert.equal(fuzzy("xyz", "Go to: Analytics"), null);
  assert.ok(fuzzy("ana30", "Go to: Analytics, last 30 days")! > 0);
  assert.ok(fuzzy("ses", "Go to: Sessions")! > fuzzy("ses", "Go to: Hive: pipelines (uses sessions)")!);
  assert.equal(fuzzy("", "anything"), 0);
});

test("overrides are written the way chord() names keys", () => {
  const { bindings, problems } = effective({ "palette.open": ["Ctrl+K", "Ctrl + Shift + P"], "list.last": ["shift+g"], "list.down": ["ArrowDown"] });
  assert.deepEqual(bindings.find((b) => b.command === "palette.open")!.keys, ["ctrl+k", "ctrl+shift+p"]);
  assert.deepEqual(bindings.find((b) => b.command === "list.last")!.keys, ["G"]);
  assert.deepEqual(bindings.find((b) => b.command === "list.down")!.keys, ["arrowdown"]);
  assert.deepEqual(problems, []);
  const bad = effective({ "help.show": ["ctrl+nosuchkey"] });
  assert.ok(bad.problems.some((p) => p.includes("nosuchkey")), bad.problems.join("; "));
});

test("a clash across scopes and a sequence cut off by a shorter one are reported", () => {
  assert.ok(effective({ "sidebar.toggle": ["j"] }).problems.some((p) => p.includes('"j"')));
  const cut = effective({ "go.sessions": ["g"] });
  assert.ok(cut.problems.some((p) => p.includes('"g"') && p.includes("g o")), cut.problems.join("; "));
});

test("Ctrl + is ctrl+plus, on layouts with a + key and with Shift =", () => {
  assert.equal(chord(ev("+", { ctrlKey: true })), "ctrl+plus");                  // Norwegian: + is its own key
  assert.equal(chord(ev("+", { ctrlKey: true, shiftKey: true })), "ctrl+shift+plus"); // US: Shift =
  assert.equal(chord(ev("=", { ctrlKey: true })), "ctrl+=");
  assert.equal(chord(ev("-", { ctrlKey: true })), "ctrl+-");
  assert.equal(chord(ev("+")), "+");                                            // typed alone it is just +
});

test("zoom keys can be written in config.toml", () => {
  const e = effective({ "ui.zoom.in": ["Ctrl+Plus"], "ui.zoom.out": ["ctrl+-"] });
  assert.deepEqual(e.problems, []);
  assert.deepEqual(e.bindings.find((b) => b.command === "ui.zoom.in")?.keys, ["ctrl+plus"]);
  assert.deepEqual(e.bindings.find((b) => b.command === "ui.zoom.out")?.keys, ["ctrl+-"]);
});

test("after a prefix, the keys that can follow, each with what it runs", () => {
  const bs = [
    { command: "go.overview", keys: ["g o"], group: "Go to", scope: "global" as const },
    { command: "go.sessions", keys: ["g s", "ctrl+1"], group: "Go to", scope: "global" as const },
    { command: "list.first", keys: ["g g", "home"], group: "In a list", scope: "list" as const },
    { command: "other", keys: ["g o"], group: "Go to", scope: "global" as const }, // a clash: the first wins, as when typed
    { command: "help.show", keys: ["?"], group: "Anywhere", scope: "global" as const },
  ];
  assert.deepEqual(completions(bs, "g"), [
    { key: "o", command: "go.overview" },
    { key: "s", command: "go.sessions" },
    { key: "g", command: "list.first" },
  ]);
  assert.deepEqual(completions(bs, "x"), []);
});

test("the leader opens with Ctrl Space or Space, with Alt G as an alias", () => {
  assert.deepEqual(DEFAULT_BINDINGS.find((b) => b.command === "keys.hints")?.keys, ["ctrl+space", "space", "alt+g"]);
  const listed = completions(DEFAULT_BINDINGS, "g").map((c) => c.command);
  for (const b of DEFAULT_BINDINGS) if (b.scope !== "preview" && b.keys.some((k) => /^g \S+$/.test(k))) assert.ok(listed.includes(b.command), b.command);
});

test("Ctrl K and : are commands; Ctrl P and Ctrl F search the prompts", () => {
  const keysOf = (c: string) => DEFAULT_BINDINGS.find((b) => b.command === c)?.keys;
  assert.deepEqual(keysOf("palette.open"), ["ctrl+k", ":", "leader space"]);
  assert.deepEqual(keysOf("prompts.open"), ["ctrl+p", "ctrl+f", "leader P"]);
  assert.deepEqual(keysOf("prompts.saved"), ["leader p"]);
});

test("a chord's letter is shown as on the key; a sequence's letters as typed", () => {
  assert.equal(label("ctrl+p"), "Ctrl P");
  assert.equal(label("alt+g"), "Alt G");
  assert.equal(label("g"), "g");
  assert.equal(label("g o"), "g then o");
  assert.equal(label("ctrl+space"), "Ctrl Space");
  assert.equal(label("leader space"), "Leader then Space");
});

test("the primary menu teaches daily workspace actions including team roles; navigation aliases stay available", () => {
  assert.deepEqual(leaderCompletions(DEFAULT_BINDINGS), [
    { key: "v", command: "voice.open" },
    { key: "s", command: "sessions.open" }, { key: "t", command: "terminal.switch" },
    { key: "n", command: "terminal.new" }, { key: "a", command: "agent.menu" }, { key: "b", command: "bug.hunt" }, { key: "p", command: "prompts.saved" },
    { key: "w", command: "agents.working" }, { key: "j", command: "needs.next" }, { key: "space", command: "palette.open" },
    { key: "r", command: "team.start" }, { key: "d", command: "project.choose" }, { key: "i", command: "issues.menu" }, { key: "u", command: "urls.open" }, { key: "m", command: "navigation.menu" },
  ]);
  const listed = new Map(completions(DEFAULT_BINDINGS.filter((b) => b.scope === "global"), "leader").map((c) => [c.key, c.command]));
  for (const [key, command] of Object.entries({ s: "sessions.open", t: "terminal.switch", w: "agents.working", a: "agent.menu", b: "bug.hunt", i: "issues.menu", u: "urls.open", n: "terminal.new", e: "terminal.continue", "]": "terminal.next", "[": "terminal.prev", p: "prompts.saved", P: "prompts.open", space: "palette.open", "?": "help.show" })) {
    assert.equal(listed.get(key), command);
  }
  for (const b of DEFAULT_BINDINGS.filter((b) => b.scope === "global")) {
    if (!["go.sessions", "go.terminals", "go.analytics", "go.tasks", "go.board", "inbox.show", "preview.show", "view.input", "go.brain"].includes(b.command))
      for (const k of b.keys.filter((k) => k.startsWith("g "))) assert.equal(listed.get(k.slice(2)), b.command);
  }
  assert.ok(DEFAULT_BINDINGS.find(b => b.command === "inbox.show")?.keys.includes("g u"));
  assert.ok(DEFAULT_BINDINGS.find(b => b.command === "preview.show")?.keys.includes("g v"));
  assert.equal(completions(DEFAULT_BINDINGS, "g").find(c => c.key === "b")?.command, "go.board");
  assert.equal(completions(DEFAULT_BINDINGS, "g").find(c => c.key === "p")?.command, "preview.show");
});

test("leader triggers and actions can be remapped or unbound independently", () => {
  const { bindings, problems } = effective({ "keys.hints": ["Ctrl + Space"], "sessions.open": ["Leader z"], "palette.open": ["leader space"], "help.show": [] });
  assert.deepEqual(problems, []);
  assert.deepEqual(bindings.find((b) => b.command === "keys.hints")?.keys, ["ctrl+space"]);
  assert.deepEqual(completions(bindings, "leader").find((c) => c.key === "z"), { key: "z", command: "sessions.open" });
  assert.ok(leaderCompletions(bindings).some((c) => c.key === "z"));
  assert.ok(!completions(bindings, "leader").some((c) => c.key === "s" || c.command === "help.show"));
  assert.ok(effective({ "go.hive": ["leader s"] }).problems.some((p) => p.includes("leader s") && p.includes("sessions.open")));
  assert.ok(effective({ "go.hive": ["leader"] }).problems.some((p) => p.includes("not a key")));
});

test("[keys] can bind any registered command, not only those with a default key", () => {
  const { bindings, problems } = effective({ "analytics.30": ["g 3"], "no.such": ["x"] }, ["analytics.30", "sidebar.toggle"]);
  assert.deepEqual(bindings.find((b) => b.command === "analytics.30")?.keys, ["g 3"]);
  assert.equal(bindings.find((b) => b.command === "analytics.30")?.scope, "global");
  assert.deepEqual(problems, ['[keys] "no.such" is not a command; see the list under ?']);
});

test("a view's keys act only in that view, so two views may share one", () => {
  const view = DEFAULT_BINDINGS.filter((b) => b.scope === "view").map((b) => b.command);
  for (const c of ["session.resume", "session.jump", "session.copy", "tabs.next", "tabs.prev", "board.toggle"]) assert.ok(view.includes(c), c);
  // session.copy moved onto session.resume's r: both are view keys, no clash said.
  const { problems } = effective({ "session.copy": ["r"] });
  assert.deepEqual(problems, []);
});

test("terminal tabs are reachable from inside a terminal through Alt G", () => {
  const keysOf = (c: string) => DEFAULT_BINDINGS.find((b) => b.command === c)?.keys ?? [];
  for (const c of ["terminal.next", "terminal.prev", "terminal.close", "terminal.new"]) {
    const g = keysOf(c).find((k) => /^g \S+$/.test(k));
    assert.ok(g, `${c} has a g sequence`);
    assert.equal(DEFAULT_BINDINGS.find((b) => b.command === c)?.scope, "global", c);
  }
});

test("a dialog field's letter jumps there unless it would be typed", () => {
  assert.equal(fieldJump(ev("m"), "m", false), true);                   // on a select or button
  assert.equal(fieldJump(ev("m"), "m", true), false);                   // typing in a text field
  assert.equal(fieldJump(ev("m", { altKey: true }), "m", true), true);  // Alt M from anywhere
  assert.equal(fieldJump(ev("M", { shiftKey: true }), "m", false), false);
  assert.equal(fieldJump(ev("m", { ctrlKey: true }), "m", false), false);
  assert.equal(fieldJump(ev("n"), "m", false), false);
});


test("Issues takes the default leader i, g i remains input, explicit overrides win", () => {
  assert.deepEqual(DEFAULT_BINDINGS.find(b=>b.command==='view.input')?.keys,['g i']);
  assert.equal(completions(DEFAULT_BINDINGS,'leader').find(c=>c.key==='i')?.command,'issues.menu');
  const custom=effective({'view.input':['g i','leader i']});
  assert.equal(completions(custom.bindings,'leader').find(c=>c.key==='i')?.command,'view.input');
  assert.ok(custom.problems.some(p=>p.includes('view.input wins')));
  assert.ok(!leaderCompletions(custom.bindings).some(c=>c.command==='issues.menu'));
  const moved=effective({'issues.menu':['leader z']});
  assert.equal(leaderCompletions(moved.bindings).find(c=>c.command==='issues.menu')?.key,'z');
});

test("Leader m opens navigation while direct Memory and explicit overrides remain available", () => {
  assert.deepEqual(DEFAULT_BINDINGS.find(b=>b.command==='go.brain')?.keys,['g m']);
  assert.equal(completions(DEFAULT_BINDINGS,'leader').find(c=>c.key==='m')?.command,'navigation.menu');
  for(const [id,registered] of [['go.brain',[]],['custom.destination',['custom.destination']]] as const){
    const custom=effective({[id]:['leader m']},[...registered]);
    assert.equal(completions(custom.bindings,'leader').find(c=>c.key==='m')?.command,id);
    assert.ok(custom.problems.some(p=>p.includes(id+' wins')));
    assert.ok(!leaderCompletions(custom.bindings).some(c=>c.command==='navigation.menu'));
  }
  const moved=effective({'navigation.menu':['leader z']});
  assert.equal(leaderCompletions(moved.bindings).find(c=>c.command==='navigation.menu')?.key,'z');
  assert.ok(!completions(effective({'navigation.menu':[]}).bindings,'leader').some(c=>c.command==='navigation.menu'));
});

test("preview shortcuts stay local, support remapping and leave other modes alone", () => {
  const {bindings, problems} = effective({
    "preview.width": ["ctrl+w", "u w"], "preview.compare": [], "preview.textLarger": ["+"],
  });
  assert.deepEqual(problems, []);
  const local = bindings.filter(b => b.scope === "preview");
  assert.deepEqual(local.find(b=>b.command === "preview.width")?.keys, ["ctrl+w", "u w"]);
  assert.deepEqual(local.find(b=>b.command === "preview.compare")?.keys, []);
  assert.deepEqual(local.find(b=>b.command === "preview.textLarger")?.keys, ["+"]);
  assert.ok(local.some(b=>b.command === "preview.help" && b.keys.includes("?")));
  assert.ok(effective({"preview.width":["z"]}).problems.some(p=>p.includes("preview.zoomToggle")));
  assert.ok(effective({"preview.copy":["ctrl+f"]}).problems.some(p=>p.includes("ctrl+f")));
  assert.equal(label("+"), "+");
  assert.equal(completions(bindings,"g").filter(b=>b.command === "preview.first").length,0);
});
