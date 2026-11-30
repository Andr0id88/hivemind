# Running-session context

Overview shows a context gauge below each running session. Terminals shows the
reading for the active agent pane or the exact process behind a separate terminal.
Two sessions in the same repository are never matched by directory alone. Expand
the gauge with Enter to read its source, observation time and limitations.

A percentage needs both an observed token count and a reported window size. When
the limit is missing, Hivemind shows the measured tokens with “window unknown”.
It does not infer capacity from a model name: extended-context variants, gateways
and session configuration can change the actual limit.

Transcript reads are limited to the latest 1 MiB. An older reading outside that
tail is unavailable until the provider reports a new one; it is not inferred from
stored billing totals.

- **Claude Code:** the latest main-session request's input plus cache reads and
  writes. Response output and subagent usage are excluded. The existing optional
  statusline tap supplies the session's reported context window size. Without it,
  transcript input can still be shown with an unknown window. Claude documents
  this input-only calculation in its [statusline fields](https://code.claude.com/docs/en/statusline#context-window-fields).
- **Codex:** `last_token_usage.total_tokens` and `model_context_window`, when
  present. `total_token_usage` is accumulated billing usage and is never used as
  context. These meanings match the [Codex token usage model](https://github.com/openai/codex/blob/main/codex-rs/tui/src/token_usage.rs).
- **Copilot:** only recorded `session.usage_info.currentTokens` and `tokenLimit`.
  The [event is ephemeral](https://docs.github.com/en/copilot/how-tos/copilot-sdk/features/streaming-events), so many transcript files do not contain it. Those sessions show
  unavailable rather than a percentage derived from per-call billing records.

Readings older than ten minutes, or older than the current process, are marked
“Last observed”. Compaction clears earlier usage until a new observation arrives.
A fresh reading at 80% or more displays “High context”. This is a Hivemind warning,
not a prediction of the exact auto-compact point, which depends on the provider
and session configuration. No action compacts or restarts an agent.

## Local capture and privacy

Context capture uses the already enabled Claude statusline tap. Viewing a gauge
never installs a tap, executes an agent or calls a vendor API. The quota history
keeps its original format. A separate `claude-quota.jsonl.context.json` cache
contains hashed session identifiers, model names, numeric readings and timestamps.
It excludes prompts, working directories, transcript paths and raw payloads.

The cache uses private file permissions, retains at most 128 sessions for 24 hours,
and rejects oversized files. A writer waits at most 100ms for another writer;
capture can miss a reading rather than stall the statusline. The next update can
supply it. The cache is disposable and is never treated as a fresh observation
merely because Hivemind reread it.

## Testing

Focused Go tests cover current versus cumulative usage, compaction, model changes,
synthetic errors, stale and resumed processes, missing limits, bounded reads,
private sidecar data, concurrent writers and delayed observations. The rendered
fixture is `frontend/scripts/context-window.browser.mjs`, served through Vite
with synthetic RPCs. It exercises actual Overview and terminal gauge components,
exact session/process matching, unknown and stale states, and narrow layouts at
160% text. These fixtures do not run real agents or exercise live compaction.
