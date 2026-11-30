# Hivemind roadmap

Hivemind is a desktop app for the AI coding agents already installed on your
machine: Claude Code, Codex, GitHub Copilot CLI and Gemini. It reads what those
binaries leave on disk and drives them through their own command-line
interfaces. It never calls a vendor API.

Token and quota metrics are the first feature, not the product. The product is
agents working together: routed by who has headroom left, handing work to each
other, reviewing each other.

## Principles

- **Local only.** No telemetry and no account. Hivemind itself sends nothing
  except an update check against GitHub Releases in release builds.
  Transcripts contain whatever the user pasted into them: hostnames,
  credentials, internal names.
- **Read-only by default.** Hivemind reads agent state; it never edits another
  tool's files. Anything that writes (the Claude statusline hook, instruction
  sync) is an explicit opt-in with a stated undo.
- **Agents are adapters.** Each agent adapter probes for its binary, reports its
  version, and declares capabilities: `observe`, `sessions`, `run`, `handoff`.
  The on-disk formats are undocumented and change between releases, so each
  adapter is versioned and tested against fixtures. Fixtures are synthetic,
  never copied from real transcripts.
- **Last observed, never pretended current.** Quota comes from files the agents
  write while running. Between sessions the value is shown as stale, with its
  age.
- **Vendor-neutral core.** No organisation-specific code or defaults; paths
  come from probing or config.
- **One binary.** Go + Wails v3 + Svelte 5. One service set sits behind both the
  desktop window and the loopback browser mode. Agent adapters are compiled-in
  Go.

## Areas

| Area | Delivers |
|------|----------|
| Foundation | Wails/Svelte shell, agent sidebar, adapter probing, settings, local store, update check |
| Observe | Live quota gauges per agent, reset times, burn-rate forecast, stale marking, daily history, `hive status --json` |
| Sessions | Prompt and answer index across all agents, search palette with preview, resume in a terminal |
| Agent terminals | tmux-backed terminals running each agent CLI inside the app, with live-session detection and workspace recovery |
| Analytics | Per-project and per-model breakdowns, API-equivalent cost, cache efficiency, digests and budgets |
| Knowledge | One source for agent instructions, shared skills, a memory vault and saved prompts, rendered per agent |
| Work | Task worktrees, GitHub issues, queues, required checks, teams, reviews, pipelines and council runs |

All of these areas ship today. Work continues on each of them.

## Out of scope for now

- **Shared or multi-user deployment.** Hivemind stays personal and local. The
  loopback browser mode remains supported for a single user.
- **Hosted providers.** Hivemind drives local CLIs. It does not add API keys or
  vendor SDKs.

## Known data sources

| Agent | Tokens | Quota | Sessions |
|-------|--------|-------|----------|
| Claude Code | `usage` per message in `~/.claude/projects/**/*.jsonl` | Not on disk. The statusline command receives `rate_limits.five_hour` / `seven_day` with `used_percentage` on stdin | `~/.claude/history.jsonl` (prompt-level), titles in `sessions-index.json` or transcript title events. Resume: `claude -r ID` |
| Codex | `total_token_usage` in `~/.codex/sessions/YYYY/MM/DD/rollout-*.jsonl` | `rate_limits.primary`: `used_percent`, `window_minutes`, `resets_at`, `plan_type` in the same files | Same files; line 1 `session_meta` has `cwd`. Injected pseudo-user messages (`# AGENTS.md instructions`, `<environment_context>`, `<turn_aborted>`) must be filtered. Resume: `codex resume ID` |
| Copilot CLI | `inputTokens`, `outputTokens`, cache and reasoning counts in `~/.copilot/session-state/<uuid>/events.jsonl` | `quotaSnapshots`: `remainingPercentage`, `resetDate`, premium request counts | 1.0.x: per-session dirs, `session.start` has `cwd`. 0.0.x: flat files, no cwd anywhere. Resume: `copilot --resume=ID` |
| Gemini (`agy`) | Per-call usage in step protobufs inside one SQLite database per conversation under `~/.gemini/antigravity-cli` | Not on disk | A SQLite database of conversation summaries in the same folder; `history.jsonl` has one line per prompt, with no conversation id |

These formats are undocumented and can change with any CLI release. When a
format changes, Hivemind reports it as a format diagnostic rather than showing
missing data as zero. See [format diagnostics](format-diagnostics.md).
