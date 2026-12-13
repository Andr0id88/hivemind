// What the Library says before sharing a skill: the agents whose folders a
// share links into (internal/knowledge ShareSkill). Gemini's link goes into
// ~/.gemini/config/skills, and only when that folder already exists. opencode
// needs no link of its own: it reads ~/.agents/skills, and a project's
// .claude/skills.
import { AGENTS } from "./agents.ts";

function names(): string {
  const n = AGENTS.map((a) => a.name);
  return n.length < 2 ? n.join("") : `${n.slice(0, -1).join(", ")} and ${n[n.length - 1]}`;
}

export function shareSkillText(): { body: string; button: string } {
  return {
    body: `Use the same folder in ${names()}. Gemini gets a link in ~/.gemini/config/skills only when that folder exists. Supporting files stay together. Existing copies need consolidation first.`,
    button: "Share with every agent",
  };
}
