import { nav } from "./nav.svelte";
import { approvalDrafts } from "./approval-drafts.svelte";
import { drafts } from "./api/knowledge";
import { hasUnsavedProposals } from "./proposal-state.svelte";
import { dictation } from "./dictation.svelte";

// Read on demand, including immediately before requesting an application restart.
export function restartBlockers() {
  return { prompt: !!nav.promptEditor, approvals: approvalDrafts.size, knowledge: drafts.size, proposals: hasUnsavedProposals(), transcript: !!dictation.text.trim(), voiceOpen: dictation.open };
}
export function hasRestartBlockers(): boolean {
  const blockers = restartBlockers();
  return blockers.prompt || blockers.approvals > 0 || blockers.knowledge > 0 || blockers.proposals || blockers.transcript || blockers.voiceOpen;
}
