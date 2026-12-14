# Hivemind architecture

Hivemind runs as a desktop app, a loopback web app or a standalone CLI.
All three use Go packages under [internal](../internal).

## Where a change starts

| If you are changing | Start here |
| --- | --- |
| The app window or server | [Desktop](../main.go) and [server](../main_server.go) embed the [same frontend](../assets.go) and register the same [Wails services](../internal/services/all.go). The [server gate](../server_gate.go) checks browser requests, including WebSockets. |
| A view or service call | [App.svelte](../frontend/src/App.svelte) selects the view. The [TypeScript API](../frontend/src/lib/api) calls Go methods [by name](../frontend/src/lib/api/rpc.ts). Keep method names, argument order and JSON fields in sync on both sides. |
| A CLI command | [cmd/hive/main.go](../cmd/hive/main.go) defines the command table and help. Commands such as `hive status` use Go packages directly without starting the app. |
| A setting | [internal/settings](../internal/settings) applies defaults, then saved preferences, then values pinned in read-only `config.toml`. See [Settings](settings.md). |

## Where session data comes from

[Agent adapters](../internal/agent) read local transcripts and databases.
The [scanner](../internal/ingest/ingest.go) turns changes into events for
the [SQLite store](../internal/store). The [overview hub](../internal/overview/overview.go)
connects these pieces for the Overview screen and `hive status`.

`cache.db` can be rebuilt from the remaining sources. Deleting a transcript
can remove its usage from the next scan. If a parser fix changes the meaning
of an already indexed file, check [ParserRevision](../internal/agent/format.go)
and the [reindexing tests](../internal/ingest/revision_test.go). Surface
[read failures](failure-states.md) so users can distinguish unavailable data
from an empty history.

## How a terminal stays live

The [terminal view](../frontend/src/views/Terminals.svelte) uses
[xterm.js](../frontend/src/lib/terminals.svelte.ts) to render output.
[TerminalService](../internal/services/terminals.go) connects it to a real
[pseudo-terminal](../internal/term). The [workspace](../internal/workspace/workspace.go)
runs tmux on a dedicated socket. Its windows can survive an app restart.
A separate terminal tab runs its own process. See [workspace recovery](workspace-recovery.md).

- [Input](../frontend/src/lib/terminal-io.ts) is ordered per terminal so
  Enter cannot overtake a paste. A failed acknowledgement pauses input.
  Replaying it could run a command twice.
- [Output](../internal/term/outbox.go) is buffered and numbered.
  `terminal:ready` carries only the terminal ID. The [feed](../frontend/src/lib/termfeed.ts)
  fetches entries after its last sequence number and can retry that read
  independently of input. See the [input](../frontend/scripts/terminal-io.test.ts)
  and [feed](../frontend/scripts/termfeed.test.ts) tests.

## Trace a keyboard action through the app

1. Press **Ctrl Space**, release, then press **b**. The [default binding](../frontend/src/lib/keys/bindings.ts)
   maps to `bug.hunt`. The [global command](../frontend/src/lib/keys/global.ts)
   sets `nav.bugHunt`, and the app opens [BugHunt.svelte](../frontend/src/lib/BugHunt.svelte).
2. The dialog loads the saved preference and eligible models. **Ctrl Enter**
   calls [startBugHunt](../frontend/src/lib/api/hive.ts) with the working
   directory, model and optional focus. [HiveService](../internal/services/bug_hunt.go)
   checks the Git working tree and inputs and builds the review prompt.
3. [StartLocalOpencode](../internal/hive/opencode.go) checks the model's
   loopback endpoint again and uses that same configuration for a headless,
   read-only OpenCode run. A local proxy may forward prompts and code upstream.
4. The dialog hands the returned run to [Work → Tools → Single run](../frontend/src/views/Hive.svelte)
   through `nav.pendingRun`. The view focuses the result and polls for
   updates. A history request started earlier cannot hide the new run.

The [service test](../internal/services/bug_hunt_test.go) changes an endpoint
between selection and launch. The [browser fixture](../frontend/scripts/bug-hunt.browser.mjs)
delays a history response to check that the new result stays visible.
The optional [real CLI tests](../internal/hive/opencode_real_test.go) run
an installed OpenCode binary against a fake provider. See [Contributing](../CONTRIBUTING.md)
for the standard checks.
