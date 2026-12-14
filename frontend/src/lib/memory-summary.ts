import type { Problem, SweepCandidate, SweepLog } from "./api/brain";

export const kinds: Record<string, string> = {
  "dead-link": "Dead links",
  "index-missing-file": "MEMORY.md lines with no file",
  "not-indexed": "Notes missing from MEMORY.md",
  "near-duplicate": "Near duplicates",
  "gone-in-repo": "Paths gone from the repository",
  "past-date": "Dated ACTIVE or NEXT, long past",
  "index-over-budget": "MEMORY.md too long for Claude to load",
  "missing-memory-tag": "Notes without the memory tag",
};

// Sessions newest first, each with its candidates; low confidence apart.
export function sessionGroups(swept: SweepCandidate[] | null) {
  const m = new Map<string, SweepCandidate[]>();
  for (const c of swept ?? []) {
    const k = c.agent + "/" + c.session;
    if (!m.has(k)) m.set(k, []);
    m.get(k)!.push(c);
  }
  return [...m].map(([key, cs]) => ({
    key,
    cs,
    first: cs[0],
    high: cs.filter((c) => c.confidence !== "low"),
    low: cs.filter((c) => c.confidence === "low"),
  }));
}

export function recentNotes(recentLearning: SweepLog | null) {
  const seen = new Set<string>();
  return [...(recentLearning?.added ?? [])]
    .filter((c) => c.state === "applied" && c.path && !(!c.commit && c.reason?.startsWith("already in ")))
    .sort((a, b) => Date.parse(b.appliedAt) - Date.parse(a.appliedAt))
    .filter((c) => {
      if (seen.has(c.path)) return false;
      seen.add(c.path);
      return true;
    })
    .slice(0, 2);
}

export function groupHealth(health: Problem[] | null) {
  const groups = new Map<string, Problem[]>();
  for (const problem of health ?? []) {
    const group = groups.get(problem.kind);
    if (group) group.push(problem);
    else groups.set(problem.kind, [problem]);
  }
  return [...groups];
}

export function healthDescription(groups: [string, Problem[]][]) {
  const labels: Record<string, [string, string]> = {
    "dead-link": ["broken link", "broken links"],
    "not-indexed": ["unindexed note", "unindexed notes"],
    "index-missing-file": ["missing index target", "missing index targets"],
    "missing-memory-tag": ["missing memory tag", "missing memory tags"],
    "near-duplicate": ["possible duplicate", "possible duplicates"],
    "gone-in-repo": ["missing repository path", "missing repository paths"],
    "past-date": ["outdated note", "outdated notes"],
    "index-over-budget": ["oversized index", "oversized indexes"],
  };
  const categories = groups.map(([kind, issues]) => [kind, issues.length] as const);
  const summary = categories
    .slice(0, 3)
    .map(
      ([kind, count]) =>
        `${count} ${labels[kind]?.[count === 1 ? 0 : 1] ?? (count === 1 ? "other issue" : "other issues")}`,
    );
  const rest = categories.slice(3).reduce((total, [, count]) => total + count, 0);
  if (rest) summary.push(`${rest} other ${rest === 1 ? "issue" : "issues"}`);
  return summary.join(" · ");
}
