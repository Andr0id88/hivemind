# Workspace recovery

At startup, **Resume last workspace** offers individual sessions. **Start fresh**
opens the app without attaching or launching any saved session. Unselected and
unavailable entries remain under **Settings → Workspace → Review workspace
recovery**, with Retry and Remove actions. Removing a recovery entry never kills
its process. Escape at startup has the same deferral behavior as Start fresh.
**Start fresh and open recovery settings** also defers saved sessions and
enables new workspace captures. Removing or retrying a session leaves
other unchecked sessions unchecked while the dialog is open.

**Settings → Workspace → Workspace recovery at startup** offers **Ask at
startup** (the default), **Resume automatically**, and **Start fresh**. The
corresponding `startup.recovery` values in config.toml are `"ask"`, `"automatic"`,
and `"fresh"`. Automatic restore only attempts available entries; failures remain
visible for review. Start fresh skips the prompt while keeping saved sessions
available for later recovery and leaving running tmux sessions untouched. The
legacy `startup.restore = true` preference still enables automatic resume until
an explicit `startup.recovery` choice is set.

## What is recovered

- The project filter, terminal tab order and active tab.
- tmux windows, pane layout, working directories, and selected panes/window.
- Agent types and conversation IDs observed through the existing conservative
  process/transcript matcher, or explicitly supplied when launching a resume.
- Surviving tmux panes are attached, preserving the running process. Pane IDs
  are checked against the Linux boot ID and tmux server identity. Recovery
  markers also recognize a pane created just before an app crash.
- After reboot, Claude Code uses `claude -r ID`, Codex uses
  `codex --no-alt-screen resume ID`, and Copilot uses `copilot --resume=ID`.
  These are the existing launch adapters. No prompt is appended or submitted.
- Shell entries open a new shell in their saved folder. The UI explicitly says
  that the previous process cannot be restored. Other interrupted processes,
  and agents without a known conversation ID, remain unavailable.

A restored window is tiled while only some of its panes are available. Once all
its panes are restored, tmux's saved layout is remapped to the new pane IDs.
Tmux adjusts dimensions to the current terminal size. A failed restored agent
keeps its exited pane and output; Retry can restart only that exited recovery
pane, never a live one.

## Storage and failure behavior

`workspace.json` is stored in Hivemind's application data directory. Captures run
on terminal mutations and every two seconds, independently of frontend focus.
UI selection changes are saved after a 200 ms debounce. Clean shutdown makes a
final capture before PTYs close; repeated shutdown callbacks cannot erase it.
A sudden power loss may lose changes since the most recent completed snapshot.

The versioned, bounded JSON schema contains no argv, prompt, shell history, or
terminal-input fields. Writes use a private 0600 temporary file, file fsync,
atomic rename, and directory fsync. Orphaned temporary files are ignored. Hash
revision checks reject stale writes/actions; an advisory recovery lock prevents
concurrent restore operations in separate app processes. Each successful launch
is saved before attempting the next entry. Tmux sets its recovery marker,
remain-on-exit option, and launch in one server command queue.

The first startup decision gates capture so it cannot overwrite the workspace
being offered. Invalid/unsupported snapshots are preserved as
`workspace.json.invalid-*` when Start fresh is chosen. Missing folders, missing
agent executables, missing indexed conversation files, and CLI failures remain
in recovery. Agent executables must be discoverable on Hivemind's PATH; the
agent itself handles authentication and validates its saved conversation.

You can also open **Settings → General → Saved workspace**. If the session
list could not load, use **Refresh** there to retry. When the backend has
already restored tabs, Refresh reconnects to them without launching another
process. A failed read preserves the last saved workspace.

Terminal scrollback, unsent input, arbitrary process memory, and in-flight tool
execution are not reconstructed after reboot. Restoring a conversation is a new
interactive process, not a guarantee that its interrupted work will continue.
No previous shell command or prompt is replayed.

## Testing

All integration tests use uniquely named tmux sockets with `/dev/null` config,
temporary repositories/data, and fake agent executables. No live Hivemind
instance is needed. The tests cover clean shutdown (including double shutdown),
periodic crash snapshots, incomplete temporary writes, corrupt/stale snapshots,
surviving tmux, reboot-style server loss, layout/selection, partial recovery,
missing folders/agents, resume arguments, failed launches, and recovery leases.
These simulate the failure boundaries; they do not cover a physical power cut.

Run the repository Go checks with a writable temporary cache. If `/tmp` itself
contains Git metadata, set `GIT_CEILING_DIRECTORIES=/tmp` so repository-discovery
fixtures cannot accidentally inherit that repository:

```sh
GIT_CEILING_DIRECTORIES=/tmp GOCACHE=/tmp/hivemind-test-cache CGO_ENABLED=0 go test -tags server ./...
GOCACHE=/tmp/hivemind-test-cache CGO_ENABLED=0 go vet -tags server ./...
cd frontend
npm run check
npm run build
node scripts/check-tokens.mjs
node scripts/contrast.mjs
node --experimental-strip-types --no-warnings --test scripts/*.test.ts
```

`make test-browser` includes `frontend/scripts/recovery-browser.mjs`, which
mounts the real recovery component with a fake RPC bridge. To run that check
alone, use `node scripts/recovery-browser.mjs` from `frontend` with Playwright
and Chromium installed. Set `BROWSER_BIN` to use an existing Chromium binary.
It exercises 1440×1000, 375×812, 160% text at 375×812,
and 812×375 landscape, with reduced motion; selection, Tab/Shift+Tab trapping,
Escape, retry/remove, opt-in restore and recovery after failed reads are checked.
Screenshots go to
`RECOVERY_SCREENSHOTS` (a folder under `/tmp` by default). This is automated
Chromium validation, not a physical keyboard or native WebKit manual check.
