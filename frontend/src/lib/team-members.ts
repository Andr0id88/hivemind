// The agents a new team is offered and starts with. Every member writes into
// the team's handoff folder, which a manual agent (agents.ts) cannot be
// given, so it is neither offered nor picked.
import { AGENTS, isManual } from "./agents.ts";

export interface StartingMember { role: string; agent: string; model: string }

/** The agents a team member can be. */
export function teamAgents() {
  return AGENTS.filter((a) => !isManual(a.id));
}

/** A new team: the preferred agent leads when detected, another detected
 *  agent reviews. available is null when detection failed. */
export function defaultMembers(available: string[] | null, preferred: string): StartingMember[] {
  const usable = available?.filter((a) => !isManual(a)) ?? null;
  const fallback = isManual(preferred) ? teamAgents()[0].id : preferred;
  const lead = usable?.includes(preferred) ? preferred : usable?.[0] ?? fallback;
  const reviewer = usable?.find((a) => a !== lead) ?? lead;
  return [{ role: "lead", agent: lead, model: "" }, { role: "quality", agent: reviewer, model: "" }, { role: "experience", agent: lead, model: "" }];
}
