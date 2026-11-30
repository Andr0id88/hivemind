# Daily and weekly digest

`hive digest` prints yesterday's local calendar day as Markdown. Use
`--day YYYY-MM-DD` to choose a day, or `--week` for seven calendar days ending
on that day. Calendar boundaries respect the local timezone and daylight saving.

```sh
hive digest
hive digest --day 2026-10-01
hive digest --week > standup.md
```

In Analytics, **Daily digest** previews the selected period and saves it to a
chosen absolute `.md` path. The current project filter applies. Saving creates a
private file and preserves existing files. There is no automatic posting or
scheduling.

The digest contains sessions per recorded repository and agent, tokens and cache
reads, supported Claude API-equivalent estimates, task starts/merges, detected
correction counts, and the fifteen most-written files. Task titles are included;
prompt text, command bodies, correction text and transcript excerpts are not.
Known Hivemind task worktrees map to their main repository. Other paths use their
recorded directories, with concise repository labels rather than absolute paths.

This is a report of the local index, not a complete Git history. Deleted or
unindexed transcripts cannot contribute. Sessions are counted when a prompt,
usage, command or file-write event occurs in the period. Corrections use the
existing follow-up correction detector, so the count is heuristic. File counts
are recorded write operations, not changed lines; Copilot's write reporting may
be incomplete. Task counts come from Hivemind's task records.

Costs use the bundled, dated Claude price table and are API-equivalent values,
not subscription bills. Codex, Copilot and unsupported models remain explicitly
unpriced. Failed reads are errors, not empty successful digests.
