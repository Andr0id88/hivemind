# Local format diagnostics

Agent cards show **Local readings may be incomplete** when cached source files
contain unrecognized event envelopes, malformed JSON, records exceeding the line
limit, or accounting objects with unfamiliar fields. The disclosure explains the
counts. Existing readable totals remain visible, with their observation time;
the warning does not claim that an installed CLI version caused the change.
Installation health shows the same persistent evidence alongside the latest scan.

Known metadata, reasoning and tool lifecycle envelopes are intentionally ignored.
Unknown envelope types are distinct from malformed records. A file that previously
yielded activity but now contains complete records and produces no events gets
an additional zero-output warning. New metadata-only files and an unfinished final JSONL line do not invent a
previous-activity baseline. An established file being rewritten can temporarily
show the warning until its next readable events arrive. Blank appends preserve
existing evidence.

Diagnostics retain fixed reasons and numeric counters only. Raw event names,
private payloads and parser error excerpts are not persisted. Each file's counters,
activity baseline, offset and parsed events commit in one SQLite transaction.
Warnings survive unchanged scans and app restarts. Successful full reparsing can
clear them; deleted source files remove their cached evidence. Appending a blank
line cannot clear unreadable records that remain in the file. A failed file read
leaves the last successful cache and diagnostics intact and reports a read error.

The scanner checks inode, size and nanosecond modification time. Equal-size edits
are reparsed. In-place changes that preserve all three metadata values cannot be
detected without a full content rescan. Cache schema 11 migrates schemas 9 and 10 without
losing offsets, recorded events or the previous-activity baseline. When changing
adapter parsing rules, advance the parser revision so unchanged files are
actually reparsed before warnings can be cleared.

The Codex ignored-envelope catalog was checked against the upstream
[EventMsg protocol](https://github.com/openai/codex/blob/main/codex-rs/protocol/src/protocol.rs).
The catalog is not a claim that every event's contents are indexed. Tests use
synthetic transcripts, temporary homes and SQLite caches; no live CLI sessions
or vendor services are called. A mixed 3.15 MB Codex transcript benchmark also
compares classification with the existing parser path. Already decoded command
records reuse their validated envelope, avoiding another decode of large outputs.

## Supplementary accounting records

The catalog recognizes current provider lifecycle, attachment, request-shape,
worktree and agent-job metadata. Agent-job `started`, `failed` and `result` records
are recognized only with their ledger identity fields, so an unfamiliar API
result is not silently treated as bookkeeping. The catalog does not claim to
index the contents of every recognized envelope.

Some new records carry accounting, but are not interchangeable with the existing
per-call token stream:

- Codex `token_usage_record` carries response, turn and thread token totals.
  Thread totals can differ from the context-history totals in `token_count`,
  including across compaction. Hivemind validates the supplementary counters and
  continues to count the existing `event_msg/token_count` stream once.
- Claude `cost-state` is a cumulative model/cost summary. Hivemind validates its
  counters and continues to count `assistant.message.usage` records.
- Copilot `session.usage_checkpoint` is a durable billing aggregate, including
  nano-AI units, rather than another per-call token charge. Model-message output
  counts are also supplementary; successful model calls remain the token source.

Positive supplementary accounting without supported usage records in the same
file produces the specific warning **supplementary accounting without a supported
usage record**. Usage in another file cannot hide it. These counters do not prove
that every model call was captured; missing/malformed canonical data can still
limit the totals. Unknown and unexpected supplementary shapes still warn. No
supplementary counter is added to token totals or interpreted as account quota.

Cache schema 11 adds a parser revision and file-level accounting coverage through
an additive migration from schemas 9 and 10. Existing history, offsets, warnings
and the previous-activity baseline survive migration. The next ordinary scan
reparses each stale-revision file even if its size/mtime/inode did not change.
Replacement events, diagnostics and the successful parser revision commit
atomically. Read/write failures retain the previous cache; interrupted scans
resume the remaining files on a later scan. The first scan after upgrading can
therefore take longer than an incremental scan. No manual cache deletion is
needed, and merely upgrading does not clear warnings before verification.

Accounting semantics were checked against Codex's
[TokenUsageRecord definition](https://github.com/openai/codex/blob/main/codex-rs/protocol/src/protocol.rs)
and [session accumulation](https://github.com/openai/codex/blob/main/codex-rs/core/src/state/session.rs),
and GitHub's [session event reference](https://docs.github.com/en/copilot/how-tos/copilot-sdk/features/streaming-events).
The installed Copilot SDK's generated event definitions corroborate the durable
billing checkpoint contract. Tests cover mixed canonical/supplementary records,
replay without duplicate charges, per-file missing coverage, unchanged-file
reindexing, migration, preserved baselines and transactional rollback, using
synthetic fixtures and temporary caches.
