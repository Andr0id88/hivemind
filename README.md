# Hivemind

Run Claude Code, Codex, Copilot CLI, Gemini and OpenCode side by side on Linux.
Each agent runs in a real terminal. Hivemind shows who needs you, keeps your
workspace across restarts and lets you share project knowledge between agents.

[Install](#install) · [Quick start](#quick-start) · [Memory map](#memory-map) · [Documentation](#documentation)

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/screenshots/terminals-live-hive.webp">
  <img src="docs/screenshots/live-hive.gif" alt="A terminal running a pagination test beside the live hive, with six sessions connected to the central hub.">
</picture>

<sub>In Live Hive, open agent terminals stay visible between prompts. Short pulses
travel out and back while an agent works. Amber bars mark permission requests.
Activity shared by several sessions lights the hub. This example uses Normal
animation, the Classic wordmark and 80% background opacity. All screenshots
use sample data.</sub>

> [!NOTE]
> Hivemind is built for its author's own daily workflow and shared as-is.
> Issues and ideas are welcome, but there is no promise of support, fixes or
> a stable interface between releases.

## What it does

Hivemind hosts your terminals in its own tmux server. Each CLI uses its
configured provider and credentials. Hivemind reads local session files to
show activity, usage and account limits where available.

- **Overview** shows who needs your attention, live terminal previews,
  account limits, reset times and usage history.
- **Terminals** keeps agent and shell panes in named windows. Reopen your
  workspace after a restart or jump to the next agent waiting for you.
- **Work** runs tasks in separate Git worktrees. Set checks before merging,
  ask a second agent to review changes, start a team or work on a GitHub issue.
- **Sessions** lets you search conversations, inspect file changes, resume a
  session, hand it to another agent or export it as masked Markdown.
- **Knowledge** brings together instructions, skills, prompts and shared
  memories, with reviewed sync and backups.
- **Previews** opens images, Markdown, text, logs, diffs and source files
  sent with `hive preview`. Press `?` inside the viewer for local shortcuts.
  The [`hive` CLI](docs/cli.md) also exposes status and session data for scripts.

### Live sessions

Open **Overview → Live**. Use **List** for compact previews, **Grid** to
compare terminals or **Focus** to inspect one while keeping the others in
view. Choose **Open terminal** to answer a request.

![Overview in Focus mode with six sessions, a terminal asking for permission to build the docs and account limits for three agents.](docs/screenshots/overview-live-sessions.webp)

### Memory map

Open **Knowledge → Memories → Home** and choose **Expand map**. The map
groups notes by folder around the central hub. Each large node represents a
`MEMORY.md` index. Solid lines show links between notes and dotted lines show
how folders connect to the hub.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/screenshots/memory-map-expanded.webp">
  <img src="docs/screenshots/knowledge-memory-map.gif" alt="Expanded memory map with 680 sample notes grouped around a pulsing central hub. Points of light travel between the hub, folder indexes and notes.">
</picture>

[Full-size map](docs/screenshots/memory-map-expanded.webp) · [Memories home view](docs/screenshots/knowledge-memory-map.webp)

The animation shows 680 sample notes across the vault and 38 projects.
In the app, click or Tab into the map. Press `/` to find a note, `j` or `k` to
browse its links, **Enter** to follow one and `o` to read the note. **Esc**
returns to [Memories](docs/knowledge-workspace.md#explore-memory), where you
can check vault health and review recent additions.

## Supported agents

| Agent | Command | Reads from |
|---|---|---|
| Claude Code | `claude` | `~/.claude` (or `CLAUDE_CONFIG_DIR`) |
| Codex | `codex` | `~/.codex` (or `CODEX_HOME`) |
| Copilot CLI | `copilot` | `~/.copilot` (or `COPILOT_HOME`) |
| Gemini | `agy` (Antigravity CLI) | `~/.gemini/antigravity-cli` |
| OpenCode 2 | `opencode` | `~/.local/share/opencode` and `~/.config/opencode/opencode.json` |

Usage, quota and session history come from each agent's own transcripts and
session files. Claude Code reports its plan limits only to its statusline, so
Claude quota needs the optional statusline tap (`hive tap enable`, see
[docs/cli.md](docs/cli.md#claude-codes-quota)).

**Privacy.** Hivemind has no telemetry and never calls a vendor API for usage
data. It reads local files. Release builds check GitHub Releases for a newer
version about once a day (Settings → About & updates turns it off); development builds
never do. Features that run an agent (reviews, councils, teams) use that agent's
own CLI and quota.

## OpenCode 2

Hivemind looks for `opencode` on PATH first, then checks the official
installer location at `~/.opencode/bin/opencode`. It reads models from
`$XDG_CONFIG_HOME/opencode/opencode.json` (normally
`~/.config/opencode/opencode.json`) and reads sessions from a snapshot of
the OpenCode v2 database. It counts tokens and omits price and quota.

If you use Goophy as a local proxy, sign in with `goophy login` and
keep `goophy serve` running while you use the models. For a new setup,
preview `goophy configure opencode --dry-run` first. Running it without
`--dry-run` rewrites the JSON, selects Goophy as the only enabled provider
and sets a default model. Skip this step if you already have it configured.
The local proxy forwards model requests to the upstream service.

- Press **Ctrl Space**, release, then **n**, **o** for OpenCode. Press **m**
  to pick a `provider/model`, or **Enter** to use the default.
  Search by provider, model name, description or capabilities. Each row
  shows the configured context and output token limits when known.
- With a Goophy model selected, Hivemind checks `GET /v1/models` through
  the local proxy. Goophy can forward this request upstream using its own
  login. This checks model listing access without sending a prompt or any
  project files. A successful check cannot guarantee that generation will
  succeed. Use **Recheck** after starting the proxy or signing in. You can
  still open the terminal while offline.
- Press **Ctrl Space** then **b** for **Bug hunt**. Choose a Git working
  directory and model, optionally narrow the review, then press **Ctrl Enter**.
  **Settings → Agents → Bug hunt model** saves a preferred model. If that
  model disappears, select another explicitly before starting a review.
  The picker lists enabled OpenCode models with an explicit loopback `options.baseURL`
  in `opencode.json`, with the configured default first when eligible. A local
  endpoint may forward code upstream and use quota. The run is read-only.
  Read the results or cancel under **Work → Tools → Single run**.
- In **Sessions**, select **opencode**. Enable **Include short and automated**
  to see brief conversations, or run `hive sessions list --agent opencode --all`.
- **Ctrl Space** then **a** opens the Agent menu. Choosing OpenCode for a
  second opinion, review or pair opens an interactive terminal with the
  normal OpenCode permissions. Team and handover targets exclude OpenCode
  because it lacks the extra writable directory flag.
- Automatic routing skips OpenCode. Add `"opencode"` to `council.include`
  to opt in. Headless runs allow only read, list, grep and glob. They use
  an isolated database and ignore project config, plugins and MCP. Choose
  a model explicitly or set `model` in the JSON file. Authentication must
  work through the provider configuration, environment or local proxy.
  Logins saved only in the interactive database are unavailable.

## Requirements

- Linux, amd64 or arm64. Other platforms are not supported.
- tmux.
- At least one supported agent CLI on your `PATH` or OpenCode in its installer directory.
- For the desktop window: GTK 4 and WebKitGTK 6. Without them, use
  `hivemind-server`, the same app in your browser on a loopback address.
- Optional: `gh` for GitHub issues and pull requests, `fzf` for `hive pick`
  and project folder search, `notify-send` for desktop notifications,
  `wl-paste` or `xclip` for pasting images, and `ffmpeg`, `pactl` and
  whisper.cpp for local voice typing (`bash contrib/voice/setup.sh`, see
  [docs/agent-development.md](docs/agent-development.md#local-voice-typing)).

## Install

### From a release

Download the Linux archive for your processor and `checksums.txt` from the
same [release](https://github.com/Andr0id88/hivemind/releases). Use `amd64`
for x86-64 or `arm64` for AArch64. In the download directory, replace
`VERSION` and `ARCH` with the values from your archive name.

```sh
archive=hivemind-VERSION-linux-ARCH.tar.gz
awk -v name="$archive" '$2 == name' checksums.txt | sha256sum --check - &&
  mkdir -p "$HOME/.local/bin" &&
  tar -xzf "$archive" -C "$HOME/.local/bin" hive hivemind hivemind-server
```

If your shell does not find `hive`, add `$HOME/.local/bin` to your `PATH`.
For the current shell, run `export PATH="$HOME/.local/bin:$PATH"`.
Run `hive version` to confirm the installed version.

The archive holds `hivemind` (the desktop app), `hivemind-server` (the
browser version) and `hive` (the CLI). Keep the ones you want.

### From source

Needs Go 1.26+ and a compatible Node.js release, such as Node 22.12 or later in the 22.x series.

```sh
make install    # into ~/.local/bin, no sudo; PREFIX=... to change
```

This always installs `hive` and `hivemind-server`, and also the desktop app
when the GTK 4 and WebKitGTK 6 development packages are present: on Fedora
`gtk4-devel webkitgtk6.0-devel libsoup3-devel`, on Debian or Ubuntu
`libgtk-4-dev libwebkitgtk-6.0-dev`.

### Updating

```sh
hive update --check    # is there a newer release?
hive update            # download, verify against checksums.txt, replace
```

`hivemind update` does the same from the app binary. In the app, the version
at the bottom of the sidebar opens **Build & updates**. Settings → About & updates →
**Check for updates daily** turns the daily background check off (a manual
check still works). No sign-in is needed: requests are anonymous, and only
when GitHub answers with a rate limit is the request repeated once with a
token from `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token`, if there is one. A
development build is replaced only with `--force`.

## Quick start

```sh
hivemind                  # the desktop app
hivemind-server --open    # or the same app in your browser
hive status               # quota and today's usage in the terminal
```

Press and release **Ctrl Space** to open the leader menu from anywhere,
including inside a terminal. Press **n** to start an agent or choose another
action from the menu.

| Key | Action |
|---|---|
| `n` | Choose an agent, placement and repository for a new terminal |
| `t` | Switch terminals |
| `s` | Find and open a session |
| `j` | Jump to the next agent that needs you |
| `a` | Open the agent menu for reviews, pairing, councils and handovers |
| `m` | Go to any view |
| `b` | Review a repository with an OpenCode model on a local endpoint |
| `Space` | Search commands, settings and prompts. Tab switches to conversations and notes |

Press `?` for the active bindings. The leader key and every binding can be
changed. See the [keyboard reference](docs/keyboard.md).

## Server mode

`hivemind-server` serves the app to your browser on port 7431 (`--port` or
`HIVEMIND_PORT` to change) and prints a URL with an access key.

It is meant for your own machine. It listens only on a loopback address (a
random `127.x.y.z` per run unless you pass `--host`), and every request,
including its WebSockets, must come from the Hivemind page itself and carry a
session cookie that you get by opening the URL printed at startup. **Treat
that URL as a password**: anyone who has it can drive your terminals and run
commands as you, so do not paste it into chats, screenshots or shared logs.
`--open` hands the browser a one-time link instead, so the key never appears
in a process list. `--host 127.0.0.1` gives a fixed address that also accepts
`localhost`, for ssh port forwarding; non-loopback addresses are refused. On a
machine shared with other users, prefer the desktop app, since other local
accounts can still reach loopback ports and see when Hivemind is active.

## Configuration

Most options live in **Settings**, which can search, reset and copy any
setting as TOML. See [docs/settings.md](docs/settings.md).

Hand-written configuration goes in `~/.config/hivemind/config.toml`. Hivemind
reads it and never writes it; a value set there locks the matching setting in
the app:

```toml
[keys]
"sessions.open" = "leader s"

[notify]
waiting = true    # an agent asks permission or finished its turn

[brain]
vault = "~/notes/agent-memory"    # the shared memory vault, default ~/claude-memory
```

| File | What it is |
|---|---|
| `~/.config/hivemind/config.toml` | Hand-written settings; read only, and wins over the app |
| `~/.local/share/hivemind/prefs.json` | Settings changed in the app; safe to delete, which resets them |
| `~/.local/share/hivemind/cache.db` | Parsed usage; rebuilt from the agents' files if you delete it |

## Documentation

| Topic | |
|---|---|
| [Keyboard](docs/keyboard.md) | every shortcut and the leader menu |
| [The `hive` CLI](docs/cli.md) | all commands, generated from the command table |
| [Settings](docs/settings.md) | the Settings view and config.toml |
| [Overview](docs/overview.md), [Running-session context](docs/context-window.md) | quota, usage, data sources and their limits |
| [Workspace recovery](docs/workspace-recovery.md), [Named terminals](docs/editor-and-terminal-names.md) | terminals that survive a restart |
| [Work](docs/workspace.md), [Task checks](docs/task-checks.md), [Task archiving](docs/task-archiving.md) | tasks in worktrees and what must pass before merge |
| [Teams](docs/team-workflow.md), [Routing](docs/routing-record.md) | multi-agent teams and choosing an agent |
| [GitHub issues](docs/git-issues.md), [Issue publication](docs/issue-publication.md) | issue work and reviewed publishing |
| [Session search and export](docs/session-search-and-export.md) | finding, resuming and exporting conversations |
| [Knowledge](docs/knowledge-workspace.md) | shared instructions, skills, prompts and memories |
| [Previews](docs/previews.md) | image comparison and document reading |
| [Budgets](docs/budgets.md), [Digest](docs/digest.md) | weekly repository budgets and usage summaries |
| [Claude notifications](docs/claude-notifications.md) | reported permission requests through a Claude hook |
| [Failure states](docs/failure-states.md), [Format diagnostics](docs/format-diagnostics.md) | what happens when a read fails or a format changes |
| [Local development](docs/agent-development.md) | Rebuild & reload, approvals and voice typing |
| [Contributing](CONTRIBUTING.md), [Architecture](docs/architecture.md) | first build, focused tests and a keyboard action traced through the code |
| [Roadmap](docs/roadmap.md) | where it is going |

## Building and testing

```sh
make            # tests, the hive CLI and the browser version
make desktop    # bin/hivemind (needs the GTK 4 and WebKitGTK 6 headers)
make run        # build and open the browser version
make test       # Go tests and vet, Svelte checks, theme and contrast checks, frontend unit tests
make check      # run the local suite in a temporary profile, including race and browser tests
make profile-terminal  # measure idle rendering and repeated terminal navigation in Chromium
make test-browser  # build the frontend and run isolated Chromium checks
make test-race     # all Go packages under the race detector (requires cgo and desktop headers)
make staticcheck   # pinned Staticcheck release, server build tags
```

Both `make check` and `make test-race` need the [desktop development packages](#from-source).
The Go race detector enables cgo, which brings in GTK and WebKit even with the
server tag. For checks without desktop headers, use `make test`.

For the browser checks, install the matching Chromium headless shell once
with `make frontend/node_modules` followed by
`frontend/node_modules/.bin/playwright install --only-shell chromium`.
You can also set `BROWSER_BIN` to an existing Chromium executable. CI runs
these checks on pull requests and pushes to main. They cover terminal
startup, failed input and close requests, paste ordering, view loading,
Settings, session files, terminal creation, Leader navigation, terminal
context and partner selection, Bug hunt, transcripts, Work,
workspace recovery and retrying failed reads. The fixtures use synthetic
service responses and temporary profiles.

CI runs Staticcheck and the Go race detector in a separate job. The normal
test suite enforces the corrections latency budget. The race suite checks
the same prompts without the wall-clock limit. To measure the SQLite
queries on a temporary history of 60,000 turns, run
`go test -tags server ./internal/store -run '^$' -bench BenchmarkHistory`.

Only the desktop window needs cgo. Packages that import Wails are tested with
`CGO_ENABLED=0 go test -tags server ./...`. After changing a `hive` command,
run `make cli-docs`. Contributor rules, including test isolation, are in
[AGENTS.md](AGENTS.md).

## Maintainers

Pushing a `v*` tag runs `.github/workflows/release.yml`: `make test`, builds
for linux/amd64 and linux/arm64, and publishes the archives with
`checksums.txt`, which the updater requires. A tag with a suffix
(`v1.2.3-rc.1`) becomes a pre-release. If GitHub drops the tag event, run the
Release workflow by hand with the tag as input.

`contrib/skills/git-integrate-release` is an optional agent skill for
collecting work from parallel worktrees, verifying it and cutting a release.
Share it with your agents from Knowledge, Skills.

## License

MIT. See [LICENSE](LICENSE).
