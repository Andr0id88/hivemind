// Unit tests for the Settings view's pure model: what counts as changed,
// how values read, per-key TOML, search grouping and highlighting, undo.
import { test } from "node:test";
import assert from "node:assert/strict";
import { isChanged, rowChanged, groupStatus, formatValue, tomlSnippet, highlight, sectionFor, orderSections, searchGroups, undoAction, useSelect, matchesSetting, choicesFor, memberChoices } from "../src/lib/settings-model.ts";
import { requirement, settingCommands, settingsTools, toolKeywords } from "../src/lib/settings-navigation.ts";
import type { Def } from "../src/lib/settings.svelte.ts";

const def = (d: Partial<Def>): Def => ({ key: "x.y", group: "General", label: "X", kind: "string", default: "", toml: "", ...d });

test("only values saved here count as changed", () => {
  assert.equal(isChanged("ui"), true);
  assert.equal(isChanged("default"), false);
  assert.equal(isChanged("toml"), false);
});

test("group status counts changed rows and marks locked groups", () => {
  const rows = [def({ key: "a", group: "Terminals" }), def({ key: "b", group: "Terminals" }), def({ key: "c", group: "Sidebar" }), def({ key: "d", group: "Agents" })];
  const src: Record<string, "ui" | "toml" | "default"> = { a: "ui", b: "ui", c: "toml", d: "default" };
  const s = groupStatus(rows, (k) => src[k]);
  assert.deepEqual(s.get("Terminals"), { changed: 2, locked: false });
  assert.deepEqual(s.get("Sidebar"), { changed: 0, locked: true });
  assert.deepEqual(s.get("Agents"), { changed: 0, locked: false });
});

test("values read the way the controls show them", () => {
  assert.equal(formatValue(def({ kind: "enum", choices: [{ value: "compact", label: "Compact" }] }), "compact"), "Compact");
  assert.equal(formatValue(def({ key: "ui.scale", kind: "float" }), 1.1), "110 %");
  assert.equal(formatValue(def({ key: "terminal.wallpaper_opacity", kind: "float" }), 0.2), "20 %");
  assert.equal(formatValue(def({ key: "terminal.scrollback", kind: "int" }), 10000), "10 000");
  assert.equal(formatValue(def({ kind: "int" }), 12), "12");
  assert.equal(formatValue(def({ kind: "bool" }), false), "Off");
  assert.equal(formatValue(def({ kind: "bool" }), true), "On");
  assert.equal(formatValue(def({ kind: "list" }), []), "None");
  assert.equal(formatValue(def({ kind: "list" }), ["a", "b"]), "a, b");
  assert.equal(formatValue(def({ kind: "string" }), ""), "Built-in");
  assert.equal(formatValue(def({ kind: "string", placeholder: "Claude Code's default" }), ""), "Claude Code's default");
  assert.equal(formatValue(def({ kind: "enum", choices: [{ value: "", label: "First installed" }] }), ""), "First installed");
  assert.equal(formatValue(def({ kind: "string", choices: [{ value: "no", label: "Norwegian" }] }), "no"), "Norwegian");
  assert.equal(formatValue(def({ kind: "string", choices: [{ value: "no", label: "Norwegian" }] }), "haw"), "haw");
});

test("a saved legacy start view keeps its label and stays selectable, hidden otherwise", () => {
  const d = def({ key: "startup.view", kind: "enum", choices: [{ value: "overview", label: "Overview" }, { value: "hive", label: "Work" }], legacy: [{ value: "tasks", label: "Work: Queue" }] });
  assert.equal(formatValue(d, "tasks"), "Work: Queue");
  assert.deepEqual(choicesFor(d, "overview").map((c) => c.value), ["overview", "hive"]);
  assert.deepEqual(choicesFor(d, "tasks").map((c) => c.value), ["overview", "hive", "tasks"]);
});

test("one key as config.toml text", () => {
  assert.equal(tomlSnippet(def({ key: "terminal.font_size", kind: "float" }), 13), "[terminal]\nfont_size = 13\n");
  assert.equal(tomlSnippet(def({ key: "notify.waiting", kind: "bool" }), true), "[notify]\nwaiting = true\n");
  assert.equal(tomlSnippet(def({ key: "terminal.font_family" }), "Hack"), '[terminal]\nfont_family = "Hack"\n');
  assert.equal(tomlSnippet(def({ key: "council.leave_out", kind: "list" }), ["a", "b"]), '[council]\nleave_out = ["a", "b"]\n');
  assert.equal(tomlSnippet(def({ key: "a.b.c", toml: "keys.go.hive" }), "g z"), '[keys.go]\nhive = "g z"\n');
  assert.equal(tomlSnippet(def({ key: "top", toml: "top" }), 1), "top = 1\n");
  assert.equal(tomlSnippet(def({ key: "x.y", toml: "-" }), 1), "");
});

test("highlight splits text into literal hits", () => {
  assert.deepEqual(highlight("Background opacity", ["opa"]), [{ text: "Background ", hit: false }, { text: "opa", hit: true }, { text: "city", hit: false }]);
  assert.deepEqual(highlight("a(b)<b>", ["(b)<b>"]), [{ text: "a", hit: false }, { text: "(b)<b>", hit: true }]);
  assert.deepEqual(highlight("aaaa", ["aa", "aaa"]), [{ text: "aaaa", hit: true }]);
  assert.deepEqual(highlight("Font Size", ["size"]), [{ text: "Font ", hit: false }, { text: "Size", hit: true }]);
  assert.deepEqual(highlight("Plain", []), [{ text: "Plain", hit: false }]);
  assert.deepEqual(highlight("", ["a"]), []);
});

test("terminal settings fall into their sections", () => {
  const s = (key: string) => sectionFor(def({ key, group: "Terminals" }), "Terminals");
  assert.equal(s("terminal.line_background_opacity"), "Coloured lines");
  assert.equal(s("terminal.blend_neutral_backgrounds"), "Coloured lines");
  assert.equal(s("terminal.hive_logo"), "Hive art");
  assert.equal(s("terminal.motion"), "Hive art");
  assert.equal(s("terminal.font_size"), "Text and history");
  assert.equal(s("terminal.copy_on_select"), "Text and history");
  assert.equal(s("terminal.wallpaper_opacity"), "Background");
  assert.equal(s("terminal.background_focus"), "Background");
  assert.equal(sectionFor(def({key:"defaults.codex_permissions",group:"Agents"}), "Agents"), "Agent defaults");
  assert.equal(s("terminal.confirm_close"), "Interaction");
  assert.equal(sectionFor(def({ key: "sidebar.theme", group: "Sidebar" }), "Sidebar"), "Theme");
  assert.equal(sectionFor(def({ key: "notify.waiting", group: "Notifications" }), "Notifications"), "Activity");
});

test("search groups matches by category and section in input order", () => {
  const rows = [
    def({ key: "terminal.wallpaper_opacity", group: "Terminals", label: "Background opacity" }),
    def({ key: "terminal.font_size", group: "Terminals", label: "Font size" }),
    def({ key: "sidebar.glow", group: "Sidebar", label: "Glow strength", help: "Light and opacity of the glow" }),
  ];
  const g = searchGroups(rows, ["opacity"], (d) => sectionFor(d, d.group));
  assert.deepEqual(g.map((x) => [x.group, x.section, x.rows.map((r) => r.key)]), [
    ["Terminals", "Background", ["terminal.wallpaper_opacity"]],
    ["Sidebar", "Colour & light", ["sidebar.glow"]],
  ]);
  assert.deepEqual(searchGroups(rows, ["wallpaper"], (d) => d.group).map((x) => x.rows[0].key), ["terminal.wallpaper_opacity"]);
  assert.deepEqual(searchGroups(rows, ["nothing"], (d) => d.group), []);
});

test("search matches the category and section names shown on screen", () => {
  const rows = [
    def({ key: "terminal.font_size", group: "Terminals", label: "Font size" }),
    def({ key: "terminal.confirm_close", group: "Terminals", label: "Ask before closing" }),
    def({ key: "brain.vault", group: "Knowledge", label: "Memory vault" }),
    def({ key: "brain.sweep", group: "Knowledge", label: "Sweep finished sessions" }),
    def({ key: "startup.recovery", group: "Startup", label: "Workspace recovery at startup" }),
    def({ key: "updates.check", group: "About", label: "Check for updates daily" }),
  ];
  const keys = (q: string) => rows.filter((d) => matchesSetting(d, q.split(" "))).map((d) => d.key);
  assert.deepEqual(keys("terminals"), ["terminal.font_size", "terminal.confirm_close"]);
  assert.deepEqual(keys("knowledge"), ["brain.vault", "brain.sweep"]);
  assert.deepEqual(keys("interaction"), ["terminal.confirm_close"]);
  assert.deepEqual(keys("session sweep"), ["brain.sweep"]);
  assert.deepEqual(keys("updates"), ["updates.check"]);
  assert.deepEqual(searchGroups(rows, ["knowledge"], (d) => sectionFor(d, d.group)).map((g) => g.section), ["Memory vault", "Session sweep"]);
});

test("agents, startup and knowledge pages have their own sections", () => {
  const s = (key: string, group: string) => sectionFor(def({ key, group }), group);
  assert.equal(s("defaults.agent", "Agents"), "Agent defaults");
  assert.equal(s("defaults.codex_permissions", "Agents"), "Agent defaults");
  assert.equal(s("council.leave_out", "Agents"), "Pair & council");
  assert.equal(s("startup.view", "Startup"), "Views");
  assert.equal(s("startup.recovery", "Startup"), "Workspace recovery");
  assert.equal(s("brain.vault", "Knowledge"), "Memory vault");
  assert.equal(s("brain.sweep_model", "Knowledge"), "Session sweep");
  assert.equal(s("updates.check", "About"), "Updates");
});

test("undo resets a former default and restores a former value", () => {
  assert.deepEqual(undoAction(undefined), { kind: "reset" });
  assert.deepEqual(undoAction({ value: 1, source: "default" }), { kind: "reset" });
  assert.deepEqual(undoAction({ value: "a", source: "ui" }), { kind: "set", value: "a" });
});

test("terminal sections follow the page's reading order", () => {
  assert.deepEqual(orderSections(["Interaction", "Hive art", "Text and history", "Background"], "Terminals"), ["Text and history", "Background", "Hive art", "Interaction"]);
  assert.deepEqual(orderSections(["B", "A"], "Views"), ["B", "A"]);
});

test("the Views row counts as changed when only its hidden views changed", () => {
  const src: Record<string, "ui" | "default" | "toml"> = { "views.order": "default", "views.hidden": "ui", "ui.scale": "default" };
  assert.equal(rowChanged(def({ key: "views.order", group: "Startup" }), (k) => src[k] ?? "default"), true);
  assert.equal(rowChanged(def({ key: "ui.scale" }), (k) => src[k] ?? "default"), false);
  const rows = [def({ key: "views.order", group: "Startup" })];
  assert.deepEqual(groupStatus(rows, (k) => src[k] ?? "default").get("Startup"), { changed: 1, locked: false });
});

test("long or many choices use a dropdown", () => {
  const choices = (...l: string[]) => l.map((label) => ({ value: label, label }));
  assert.equal(useSelect(def({ kind: "enum", choices: choices("Ask at startup", "Resume automatically", "Start fresh") })), true);
  assert.equal(useSelect(def({ kind: "enum", choices: choices("Compact", "Comfortable", "Roomy") })), false);
  assert.equal(useSelect(def({ kind: "enum", choices: choices("A", "B", "C", "D") })), true);
});

test("council.leave_out keeps offering a manual agent it already lists, so it can be unticked", () => {
  const leave = def({ key: "council.leave_out", kind: "list", choices: [{ value: "claude", label: "Claude Code" }, { value: "codex", label: "Codex" }] });
  assert.deepEqual(memberChoices(leave, []).map((c) => c.value), ["claude", "codex"]);
  assert.deepEqual(memberChoices(leave, ["codex", "opencode"]).map((c) => c.value), ["claude", "codex", "opencode"]);
  assert.equal(memberChoices(leave, ["opencode"])[2].label, "opencode");
  assert.deepEqual(memberChoices(leave, ["not-an-agent", "gemini"]).map((c) => c.value), ["claude", "codex"], "only a manual agent is kept");
  const include = def({ key: "council.include", kind: "list", choices: [{ value: "opencode", label: "opencode" }] });
  assert.deepEqual(memberChoices(include, ["opencode"]).map((c) => c.value), ["opencode"]);
});

test("a saved order and pinned hidden views count as one changed and locked row", () => {
  const view = def({ key: "views.order", group: "Views", label: "Views" });
  assert.deepEqual(groupStatus([view], k => k === "views.hidden" ? "toml" : "ui").get("Views"), {changed:1,locked:true});
  assert.equal(searchGroups([view], ["views.hidden"], () => "Views").length, 1);
});

test("search finds choices, public TOML names, user-facing groups and tools", () => {
  const rows = [def({key:"internal",toml:"theme.sidebar",group:"Knowledge",choices:[{value:"iris",label:"Obsidian Iris"}]})];
  const found = searchGroups(rows, ["knowledge","obsidian","theme.sidebar"], () => "Theme");
  assert.equal(found[0].rows[0], rows[0]);
  assert.deepEqual(settingsTools.filter(t=>toolKeywords(t).includes("updates")).map(t=>t.group), ["About"]);
});

test("inactive controls keep their destination, with a readable prerequisite and no legacy duplicates", async () => {
  const settings = [
    def({key:"old",noRow:true}), def({key:"brain.sweep",label:"Sweep",kind:"bool"}),
    def({key:"brain.model",group:"Knowledge",label:"Model",when:"brain.sweep=true"}),
  ];
  const selected: string[] = [];
  const actions = settingCommands(settings,(group,key) => selected.push(group + "/" + key));
  assert.equal(actions.length,2);
  assert.equal(requirement(settings[2],settings)?.text,"Requires Sweep set to On.");
  assert.deepEqual(selected,[]);
  await actions[1].run({list:null});
  assert.deepEqual(selected,["Knowledge/brain.model"]);
});
