# Working on Hivemind

Guidance for contributors and coding agents working in this repository.

Hivemind is a Linux workspace for CLI coding agents. It uses Go, Wails 3 and
Svelte 5, with real terminal sessions hosted in its own tmux server. Start with
README.md and the relevant file in docs/. Look for an existing implementation
before adding another mechanism.

## Build and test

- `make` runs the tests and builds `bin/hive` and `bin/hivemind-server`.
- `make hive`, `make server` and `make desktop` build one binary each into
  `bin/` (override with `BIN=`). `make desktop` needs the GTK 4 and WebKitGTK 6
  development packages; nothing else needs cgo.
- `make test` runs Go tests and vet, svelte-check, the theme token and contrast
  checks, and the frontend unit tests.
- Packages that import Wails only compile without GTK under the `server` tag.
  Run focused Go tests first:
  `CGO_ENABLED=0 go test -tags server ./internal/<package>/`.
- Frontend: `cd frontend && npm run check` and `npm run build`. Browser
  fixtures live in `frontend/scripts`.
- The CLI reference in docs/cli.md is generated from the command table. After
  changing a `hive` command, run `make cli-docs`; a test fails when it drifts.

## Test isolation

- Automated tests and browser, server or terminal fixtures run against
  temporary directories: point `HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`,
  `XDG_CACHE_HOME` and `XDG_STATE_HOME` at a fresh `mktemp -d`.
- Use a dedicated tmux socket (`HIVEMIND_TMUX_SOCKET`) or a fake. Never stop,
  attach to, rename or reuse a live tmux server or session, and unset `TMUX`
  when running tests from inside one.
- Tests that talk to GitHub or another service use `httptest` fakes, never the
  real API.
- If `git` commands in tests pick up an unrelated repository above the temp
  directory, set `GIT_CEILING_DIRECTORIES=/tmp`.

## Changes

- Fix causes, not just symptoms. For a nontrivial bug, reproduce it first and
  add a regression test that fails without the fix.
- Verify behaviour rather than only matching the implementation. Say what was
  tested, and distinguish fixture checks from behaviour against a real agent
  CLI.
- A failed read of external state (a file, a CLI, an API) is reported as a
  failure, never as an empty or successful result.
- Preserve unrelated working-tree changes.

## UI

- Reuse the theme tokens, existing UI components and the keyboard action
  registry. `make test` checks tokens and contrast.
- Every interaction needs a keyboard path, sensible focus restoration and a
  visible error state. Follow [docs/keyboard.md](docs/keyboard.md) for the
  shortcut scheme and keep it up to date.
- Terminal work is central. Keep routine chrome minimal; put optional
  configuration in Settings or Knowledge rather than persistent banners.
- Check UI changes in the rendered app, including narrow layouts.

## Data and privacy

- Keep real hostnames, IP addresses, usernames, home directory paths, tokens
  and other credentials out of code, tests, fixtures, docs and screenshots. Use
  neutral values such as `example.com`, `/home/user` and `demo-cluster`.
- Hivemind reads the agents' own files locally. Do not add network calls that
  send usage, prompts or session content anywhere.
