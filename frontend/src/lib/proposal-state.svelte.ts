import { SvelteMap } from "svelte/reactivity";
import type { Document, Entry } from "./api/knowledge";
import type { Proposal, ProposalReview } from "./api/proposals";

export class ProposalDraft {
  visible = $state(true);
  operation = $state("instructions");
  name = $state("");
  brief = $state("");
  agent = $state("");
  model = $state("");
  text = $state("");
  submitted = $state("");
  candidate = $state<string | null>(null);
  job = $state<Proposal | null>(null);
  review = $state<ProposalReview | null>(null);
  error = $state("");
  busy = $state(false);
  selected: Entry | null;
  base: Document | null;
  initial: string;
  constructor(entry: Entry | null, doc: Document | null, text: string) {
    this.selected = entry; this.base = doc; this.initial = text;
    if (entry?.kind === "skills" && !entry.readOnly && entry.path.endsWith("/SKILL.md")) {
      this.operation = "improve";
    }
  }
}
export const proposalDrafts = new SvelteMap<string, ProposalDraft>();
export function hasUnsavedProposals() {
  return [...proposalDrafts.values()].some(d => d.job?.status !== "applied" &&
    !!(d.brief || d.text || d.candidate || d.job?.status === "running"));
}
export function openProposalDraft(scope: string, entry: Entry | null, doc: Document | null, text: string) {
  const existing = proposalDrafts.get(scope);
  if (existing) existing.visible = true;
  else proposalDrafts.set(scope, new ProposalDraft(entry, doc, text));
}
if (typeof window !== "undefined") window.addEventListener("beforeunload", e => {
  if (hasUnsavedProposals()) { e.preventDefault(); e.returnValue = ""; }
});
