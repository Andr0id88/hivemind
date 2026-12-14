# Contributing to Hivemind

Start with one workflow you can reproduce. The [architecture guide](docs/architecture.md)
traces **Ctrl Space** then **b** from the keyboard through Go and back to the
result view. You can test the whole dialog without an agent account.

## First build

Use Linux, Git, Make, Go 1.26 or later, npm and a recent Node 22 release
(22.12 or later in that series). Install tmux for workspace tests. From
the repository root, build the CLI and browser app without installing either.

```sh
make hive server
./bin/hive help
```

Make installs the locked frontend dependencies with `npm ci`. The server
and desktop app embed the frontend, so rebuild after changing Svelte files.
For the native window, see the [desktop dependencies](README.md#from-source)
and run `make desktop`.

## Test one change

For a bug fix, reproduce the failure in a test first. The Go example below
checks Bug hunt with a fake OpenCode executable. The frontend tests cover
keyboard bindings and command registration.

```sh
CGO_ENABLED=0 go test -tags server ./internal/services -run '^TestBugHunt$' -count=1
(cd frontend && node --experimental-strip-types --no-warnings --test scripts/keys.test.ts scripts/command-registry.test.ts)
```

The `server` tag lets packages using Wails compile without GTK. For the
rendered UI, install the matching Chromium shell once or set `BROWSER_BIN`
to an existing Chromium executable. The browser suite builds the frontend
and runs [these fixtures](frontend/scripts/test-browser.mjs) in a temporary
profile with synthetic service responses. Running `make run` uses your
current profile and can reach live sessions.

```sh
frontend/node_modules/.bin/playwright install --only-shell chromium
make test-browser
```

Run `make check` for the full local suite. It uses a temporary profile
for tests, builds the CLI and server, and includes browser tests, Staticcheck
and the Go race detector. The race detector needs cgo, a C compiler and the
[GTK and WebKit development packages](README.md#from-source), even with the
server tag. Use `make test` for the core checks without those headers.
See the [individual targets](README.md#building-and-testing) and
[CI jobs](.github/workflows/ci.yml) for the separate desktop checks.

## Measure terminal performance

Run `make profile-terminal` with the same Chromium setup. The fixture
opens the production frontend with a simulated terminal, 5,000 lines of
scrollback, reduced motion and no backdrop. It measures 15 seconds of idle
browser main-thread work, then resizes the window and visits Sessions and
back 20 times. Each cycle checks that the original terminal regains focus.

For a longer run, use `PROFILE_CYCLES=300 PROFILE_IDLE_SECONDS=60 make profile-terminal`.
Compare runs on the same machine with the same renderer. Look at the heap,
node and listener samples after the first visit, when Sessions has loaded.
The fixture requests garbage collection before each memory sample.
These numbers exclude the Go backend, GPU memory and native WebKit processes.

## Before opening a pull request

- Keep tests away from live sessions. Follow the [isolation rules](AGENTS.md#test-isolation)
  for temporary homes and XDG directories. Use [`tmuxtest.Socket(t)`](internal/tmuxtest/socket.go)
  for real tmux tests and `httptest` for HTTP services. Keep agent history
  local and use synthetic data in fixtures, logs and screenshots.
- For UI changes, use the shared [controls](frontend/src/lib/ui) and theme
  tokens. Try the workflow from a focused terminal using only the keyboard.
  Check cancellation, restored focus, visible errors and a narrow window.
  Update the [shortcut reference](docs/keyboard.md) for changed bindings.
- For `hive` commands, run `make cli-docs` and include the generated changes
  to [docs/cli.md](docs/cli.md).
- Describe what changed, how to reproduce it and which checks you ran.
  Say which parts used fixtures, which ran against an installed CLI and
  whether you checked the native window. Include screenshots for visual changes.
