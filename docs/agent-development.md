# Local development, approvals, and voice

## Rebuild from source in the app

Open **Build & updates** beside the running version at the bottom of the sidebar,
then choose **Rebuild & reload**. The icon rail opens the same panel. The full-width
workspace puts release updates and one local build card on the same page, with running-build
details alongside the source and progress. Before starting, it shows the source
branch, full revision, working-file status and running executable. A checkout build
includes uncommitted files.

If the source folder is wrong, choose **Source & branch options**. This opens
**Settings → About & updates**. Under **Where your changes are built**, enter
the full path in **Source-folder override** and choose **Save source**. Return
to **Build & updates** and check the source before rebuilding. An isolated
revision build includes only committed changes.

Local Makefile builds record their original checkout. Discovery prefers a valid
saved choice, then that checkout, then parents of the executable and working
directory. Missing checkouts are
rejected rather than treating the installed binary as source. You can edit the
folder; delayed status reads preserve your typing, including slashes and spaces.
The app remembers it and runs `make desktop hive` into a private `bin/rebuild-*`
directory. Build output and errors appear in the dialog. Cancel terminates the
build process group. A failed build leaves the running executable unchanged.

After a successful build, the desktop app checks for active work before restarting:

- Agents in the tmux workspace survive; the app only detaches its tmux client.
- Separate terminal tabs must be closed, and Hivemind-owned jobs must finish.
- New jobs and terminals are gated while restart proceeds.
- Unsaved Knowledge/AI proposal drafts and retained voice transcripts block the
  restart. Save other forms and editor files first.

If a separate shell blocks restart, choose **Force restart…** after the build is
ready, or after an update is installed. Review the listed terminal names, folders
and process IDs, then choose **Close N terminals & restart**. Commands in those
tabs stop. The tmux workspace attachment and its agents are excluded. Cancel closes
nothing; opening the confirmation pauses an automatic restart countdown.

The backend checks that the reviewed terminal set and process identities still
match. New or changed tabs require a fresh review. Saved recovery entries are
removed before closing, so the tabs do not return at startup. If that save fails,
nothing closes. The app waits for terminal shutdown, then uses the ordinary restart
checks. Force restart does not bypass unsaved drafts, active jobs, build validation
or unsupported server restarts. If new unsaved work appears while tabs are closing,
the tabs remain closed and restart pauses for review.

Restart atomically updates the current executable and relaunches it after Wails
shuts down. A `previous-hivemind-*` backup remains in that build's directory.
The executable's directory must be writable by your user. No sudo is attempted.
Normal desktop launchers keep using the updated executable. The built `hive` CLI
is left alongside the new desktop artifact; this action does not overwrite a
separately installed CLI. Successful build directories are kept for recovery and
can be cleaned up later when their binaries are no longer running.

The loopback browser version builds `server hive`; automatic server restart is
not yet supported, so it explains that the server must be restarted from its launcher.

## Switching a local build to a stable release

In **Build & updates**, check for updates and choose **Install VERSION &
restart** to replace the running local build with the latest stable release.
**Install release only** leaves restart manual. The action explicitly opts into
replacing local binaries; changes not present in that release stop being active,
while the source checkout stays intact. Background checks never replace a local
build. The updater retains stable-only selection, checksum verification,
cancellation, recovery receipts, and the usual restart guards.

## Codex session permissions

New Codex terminals and **Resume in terminal** offer three permission choices:

- **Use configured defaults** leaves Codex configuration intact. It can inherit
  automatic review or broader access; it does not imply human review.
- **Automatic review** passes `--approve-for-me`, requesting workspace-write and
  on-request approvals with the automatic reviewer.
- **Ask me** passes `--sandbox workspace-write --ask-for-approval on-request`
  plus `-c 'approvals_reviewer="user"'`. It explicitly selects human review.

Automatic review evaluates eligible permission requests, not every command,
and can require extra model calls. Both explicit modes keep a workspace sandbox;
neither supplies full-access or approval-bypass flags. These choices affect
interactive terminals, not Hivemind's headless runner or already running sessions.
See the [official CLI options](https://learn.chatgpt.com/docs/developer-commands?surface=cli)
and [reviewer configuration](https://learn.chatgpt.com/docs/config-file/config-reference).

**Guardrails and sources** distinguishes requested launch values, locally
configured values and unknown runtime values. It reads bounded local TOML,
including user/system configuration and project layers with a local trust
declaration. It shows configured automatic review even when the dropdown uses
configured defaults. Project config is omitted when trust is unknown or untrusted.
Known managed allowlists and disabled automatic-review settings block conflicting
explicit choices. Profile-based or legacy managed configurations require configured
defaults instead of guessing how legacy sandbox flags combine with those policies.

This is a local preview, not a full effective-policy query. Cloud policy, managed
trust, selected profiles, the login shell, OS restrictions and saved session state
can affect the actual policy. Writable roots are candidates, including temporary
roots; protected subpaths and unobserved roots remain subject to Codex. Unknowns
stay visible, and the CLI still enforces its administrator restrictions. See
[configuration precedence](https://learn.chatgpt.com/docs/config-file/config-basic).

**Save choice as default** stores a Hivemind preference. A pinned
`defaults.codex_permissions` value in Hivemind's config (one of `configured`,
`automatic`, or `ask`) overrides that saved preference; a session-specific choice overrides both.
This never edits native Codex config or policy files. A `codexReview: true`
request is treated as automatic unless an explicit `codexPermission` is supplied.

Hivemind checks the installed CLI's advertised flags before explicit launches.
Missing capabilities or unreadable local policy are visible errors.
Go fixtures cover precedence and restrictions. The rendered browser fixture uses
synthetic RPCs for new/resume requests, saved defaults, errors, keyboard controls,
and a 600 px layout at 160% scale.

## Project command rules

The reviewed source is [`contrib/codex/hivemind.rules`](../contrib/codex/hivemind.rules),
installed locally as `.codex/rules/hivemind.rules`. It allows narrow command
prefixes for Git status/file listing, file discovery, Go tests/vet, local make
targets, frontend checks/build/preview, and policy inspection. These rules were
checked with `codex execpolicy check` against allowed and excluded examples.

Build/test commands execute this trusted checkout's code. Prefix rules are not
argument validators and do not make arbitrary repository code harmless. The file
does not add broad shell, interpreter, install, push, deletion, or deployment
approvals. It does not change existing global rules or copy permissions to Claude
or Copilot. More restrictive managed policy still applies.

Start a new Codex session in a trusted Hivemind checkout to load project rules.
Existing sessions may continue using their startup policy. A restored checkout
needs the rules installed again and its trust reviewed. See the
[official rules documentation](https://learn.chatgpt.com/docs/agent-configuration/rules).

### Inspect approvals in Hivemind

Open **Settings → Command approvals**, or use **Command approvals** in Knowledge.
The Knowledge shortcut keeps your selected project and retains unsaved drafts in
this window. Choose a project folder to inspect its configuration alongside
personal files, or choose personal files to see saved Copilot locations together.
Filter by agent, command, decision, or source path. **Refresh** rereads files;
responses for a previously selected scope are discarded.

Each source shows its agent, scope, full path (and symlink destination), inspection
status, and session reload guidance. Rules include their exact pattern, Allow / Ask /
Deny decision, explanation, and line or JSON field. **Read source** reveals the
original snapshot and SHA-256 revision. Source text may contain private settings.
Missing, empty, unreadable, malformed, and unsupported files are identified without
inferring permission from their absence or failure.

Inspection is read-only. **Edit command rules** opens a separate editor for supported
personal/project sources, with **Review changes → Apply**, stale-revision checks,
private recovery copies and reviewed restore. Choose an agent to create a new source.
Project presets fill individual inspection/build/test commands for review. The optional
Codex checker evaluates one source snapshot without executing the sample command.
See [Editing command rules](#editing-command-rules) below.

Supported formats and limits:

- **Codex:** literal `prefix_rule` calls in personal and selected-project
  `.codex/rules/` files, including argument alternatives and the native `prompt`
  (Ask) / `forbidden` (Deny) names. Expressions, unfamiliar fields, and other
  Starlark functions remain source only. Inline examples are not evaluated.
  `config.toml` shows approval/sandbox context; managed requirements are source
  only. See [Codex rules](https://learn.chatgpt.com/docs/agent-configuration/rules).
- **Claude:** `permissions.allow`, `ask`, and `deny` in personal `settings.json`,
  project `settings.json` / `settings.local.json`, and the standard local managed
  file. Unrelated keys remain in source. See [Claude permissions](https://code.claude.com/docs/en/permissions)
  and [settings reload behavior](https://code.claude.com/docs/en/settings#when-edits-take-effect).
- **Copilot CLI:** `locations.<absolute path>.tool_approvals` entries with
  `kind: "commands"` and `commandIdentifiers` in personal `permissions-config.json`.
  The extensionless legacy file is used only when the JSON file is absent. These
  are project approvals even though stored in a personal directory; linked Git
  worktrees resolve to their main repository location. Only Allow is stored in
  this format. Settings files provide context, and local managed JSON permission
  lists are separate policy sources. JSONC and unfamiliar approval shapes remain
  source only. See the [Copilot configuration reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-config-dir-reference).

Configured rules **do not establish effective session permissions**. An Allow
never overrides administrator or host policy. Trust, sandbox limits, launch flags,
hooks and remote policy may still require approval or block an action. This view
inspects the selected folder and listed personal/managed files; it does not fully
inspect ancestor/team layers, managed drop-ins, MDM/registry, alternate CLI config
paths, or remote policy. Files are limited to 256 KiB and Codex rule directories
to 100 entries. Inspection executes nothing. The explicit Codex checker invokes only
its nonexecuting native evaluator. Builds and tests
execute repository code and must be treated accordingly.

#### Editing command rules

The flow is **Edit → Review changes → Apply**, with a separate acknowledgement
for personal rules that affect all projects. Select a source's **Edit command
rules**, or choose an agent and **New rule source**.

Supported edits preserve unrelated source text. Claude's command rules use native
`Bash(...)` syntax in JSON permission arrays. Codex supports literal `prefix_rule`
statements; comments and checked examples survive decision edits, and rules are
removed by commenting out their statement. A Codex pattern containing comments or
checked examples must be updated in the source together with those examples.
Copilot supports only saved per-project command identifiers with Allow decisions.
JSONC, expressions, unfamiliar rule shapes, linked paths and managed sources remain
read-only. Provider settings and launch modes are separate from command rules.

Project presets fill one inspection, build or test command for editing and review.
They do not grant broad shell or interpreter permissions. Build and test commands
execute project code. Codex prefixes also cover additional arguments.

Unapplied drafts can be kept when closing and resumed from Approvals. They remain
in window memory across navigation. Rebuild and Settings update restart wait until
these drafts are applied or explicitly discarded. Drafts are not written to browser
storage.

Review stores an immutable operation for 15 minutes. Apply checks source revisions,
creates a durable private recovery copy, then replaces the selected file atomically.
The last 30 copies are retained across sources. Restore is reviewed too. Copilot
history is scoped to the selected project and restoration changes only that saved
location, preserving other projects and unrelated settings in its shared file.

Copilot sessions must be stopped before Apply; a detected running Copilot process
blocks it. This observation and acknowledgement do not lock the CLI's writer.
Revision checks detect observed external changes but are not an atomic
compare-and-swap against an uncooperative external writer. No running agent is
stopped or restarted by the editor.

The optional Codex command checker invokes only `codex execpolicy check` against a
private temporary copy of the selected saved or reviewed source. It uses an isolated
home/configuration, bounded output and a timeout. It never executes the sample
arguments. Other source files, sandbox, trust, launch settings and administrator
restrictions are excluded; this is not an effective-session permission prediction.
No nonexecuting evaluator is integrated for Claude or Copilot.

Codex loads rule changes at process startup, with trusted project configuration
required for project rules. Claude permission edits normally reload; confirm with
`/permissions`. Start a new Copilot session after external edits. Restarting Hivemind
may simply reattach the same agent process. See the
[Codex execpolicy implementation](https://github.com/openai/codex/tree/main/codex-rs/execpolicy)
for the native checker.

#### Approvals verification

The Go fixtures use temporary directories, including custom config homes, managed
files, symlinks, linked-worktree metadata, malformed formats, denied reads, and
size bounds. They verify inspection leaves files unchanged. The browser fixture
uses mocked RPC responses and a temporary browser profile; it never connects to
live agent services. With a Vite dev server on port 9262, run:

```sh
cd frontend
npm run dev -- --port 9262
# In another terminal; point PLAYWRIGHT_MODULE at an installed Playwright module
# if it is not available through normal Node module resolution.
node scripts/approvals.browser.mjs
```

Optional environment variables are `PLAYWRIGHT_MODULE`, `BROWSER_EXECUTABLE`,
`APPROVALS_URL`, and `APPROVALS_REVIEW_DIR` (screenshot folder, under `/tmp` by default).
The fixture checks the Knowledge shortcut and draft retention, keyboard source
expansion, scope/filter labels, missing/empty/unreadable/unknown sources, failed
refresh recovery, stale-response rejection, and Settings search. Screenshots cover
1440, 768, 375, and 812-pixel widths, plus 375 pixels at 160% UI scale. These are
browser checks, not physical keyboard, screen-reader, or desktop WebKit checks.
The editor fixture `frontend/scripts/approval-editor.browser.mjs` covers keyboard
editing, explicit application, stale/denied writes, draft retention, restore,
acknowledgements, native-checker argument boundaries, presets, read-only sources and
390-pixel layouts at 160% scale.

## Local voice typing

Open **Settings → Voice**. Select a microphone and press **Test microphone**.
The live meter and an eight-second recording let you check input and listen back.
Stop early with **Stop test**. Recording ends automatically after eight seconds;
leaving the section releases the microphone and discards its recording. Test
audio is held in backend memory and is never uploaded. **Play recording** lets
you listen through your system output; **Transcribe recording** tests recognition.

Linux devices come directly from PulseAudio/PipeWire through `pactl`, with their
real names. Output monitors are excluded. Refresh after connecting a microphone;
an unplugged saved device is identified rather than silently substituted. Capture
and playback use `ffmpeg`, so desktop WebKit browser codec support is not required.
Microphone identifiers are machine-local preferences, excluded from exported TOML.
Configure input gain and audio processing in system sound settings.

Focus an editor or terminal, then press **leader v** (normally **Ctrl Space**, then
**v**). Recording starts automatically. Press **Ctrl Enter** or **Stop & transcribe**
when finished. Review/edit the words and press **Insert text** or **Ctrl Enter**
again. Terminal insertion uses bracketed paste, flattens line breaks, and never
presses Enter. A missing pane or changed editor retains your transcript for copying.
**Esc** stops audio and closes the panel; the transcript stays in this app window
until inserted. It is not persisted across app restarts.

English is the default. The language list offers **Detect automatically**, English
and about fifteen common languages; **Other language code** takes any language code
whisper.cpp knows (for example `de` or `haw`). A fixed language is more reliable than
detection. English and Norwegian are the tested languages; recognition of
mixed-language phrases and code identifiers still needs real-speaker testing.
Dictation is limited to two minutes per recording. This is a start/stop workflow.

Run `bash contrib/voice/setup.sh` after reinstalling Hivemind. It builds a pinned
whisper.cpp release and verifies the SHA-256 of the approximately 190 MB multilingual
small model, installing both under `$XDG_DATA_HOME/hivemind/voice` (normally
`~/.local/share/hivemind/voice`). It needs Git, CMake, a C++ compiler, curl, sha256sum,
ffmpeg, and pactl. Downloads happen only during setup; dictation needs no network
or API key. Recognition uses a private temporary WAV file, removed after success,
failure, or cancellation. No audio history is maintained. Abrupt system failure
can leave temporary files for the operating system's temporary-directory cleanup.

This integration currently targets Linux with PulseAudio or PipeWire's PulseAudio
compatibility service. Other platforms still require their own dictation tool.

## Testing

The voice browser fixture uses mocked native RPC responses to exercise device
choices, playback controls, English/Norwegian transcript review, leader v from an
editor and xterm, Ctrl Enter, Escape, failed insertion recovery, and narrow/large-text
layouts. Microphone quality, accent and mixed-language accuracy depend on your
device and are not covered by tests. Rebuild UI tests covered failed builds, guarded
restart, keyboard dismissal, and narrow layouts. Backend tests cover staging,
concurrent builds, atomic executable replacement, rollback preservation, and
restart gates for separate terminals and ephemeral jobs.

Settings browser fixtures in `frontend/scripts/sidebar.browser.mjs` cover rail
counts, the Changed card, section chips, the group reset confirmation, locked
rows, the sticky footer, Only changed, search, keyboard changes, the recovery
action and responsive layouts (`SIDEBAR_SETTINGS_REVIEW=1`). Theme save,
reset and failure handling are covered with `SIDEBAR_THEME_REVIEW=1`. These
fixtures use synthetic configuration and do not modify installed preferences.
