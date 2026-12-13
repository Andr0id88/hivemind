// Use the same destinations, labels and vocabulary in Settings and Commands.
import type { Def } from "./settings.svelte";
import type { Command } from "./keys/commands.svelte";
import { formatValue, groupName, settingKeywords } from "./settings-model.ts";

export const groupIcons: Record<string, string> = {
  General: "hive", Appearance: "overview", Sidebar: "tasks", Views: "overview",
  Terminals: "terminals", Startup: "folder", Agents: "hive", Notifications: "bell",
  Keyboard: "commands", Knowledge: "brain", Voice: "commands", Health: "analytics",
  About: "config", Approvals: "review",
};

export const groupSections = [
  { label: "Workspace", groups: ["General", "Startup", "Agents", "Terminals", "Knowledge"] },
  { label: "Personalize", groups: ["Appearance", "Sidebar", "Views", "Keyboard", "Notifications", "Voice"] },
  { label: "System", groups: ["Approvals", "Health", "About"] },
];

export const settingsTools = [
  { group: "About", id: "updates.open", detail: "Running version, release notes, install updates and restart", aliases: "build source checkout rebuild reload development" },
  { group: "Approvals", id: "settings.approvals", detail: "Inspect agent permissions, allow and deny rules, policy and scope" },
  { group: "Voice", id: "settings.voice", detail: "Microphone, input device, spoken language and dictation test", aliases: "voice.language voice.input_device recording audio norsk norwegian english" },
  { group: "Health", id: "install.health", detail: "Check installation, agent binaries, paths, configuration, vault and cache", aliases: "health of this install setup tap schema diagnostics transcript" },
];

export function toolKeywords(tool: typeof settingsTools[number]) {
  return [groupName(tool.group), tool.group, tool.detail, tool.aliases].join(" ").toLowerCase();
}

export function requirement(d: Def, defs: Def[]) {
  if (!d.when) return;
  const [key, values] = d.when.split("=");
  const parent = defs.find(p => p.key === key);
  if (!parent) return;
  const choices = values.split("|").map(v => formatValue(parent, parent.kind === "bool" ? v === "true" : v));
  return { key, label: parent.label, text: `Requires ${parent.label} set to ${choices.join(" or ")}.` };
}

export function settingCommands(defs: Def[], open: (group: string, key?: string) => void): Command[] {
  return defs.filter(d => !d.noRow).map(d => ({
    id: "setting." + d.key, title: d.label, group: "Settings", settingKey: d.key, settingGroup: groupName(d.group),
    description: groupName(d.group) + " · " + d.key, keywords: settingKeywords(d),
    run: () => open(d.group, d.key),
  }));
}
