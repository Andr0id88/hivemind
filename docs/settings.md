# Settings

Most of how Hivemind looks and behaves is a setting. Each setting has a
built-in default; a value chosen in the Settings view overrides it, and a value
in config.toml overrides both:

    default < Settings view (prefs.json) < config.toml

| File | What it holds |
|---|---|
| `~/.config/hivemind/config.toml` | Hand-written settings. Hivemind reads it and never writes it; a value set here locks the matching row in the app. |
| `~/.local/share/hivemind/prefs.json` | Settings changed in the app, under keys starting with `set.`. Safe to delete: it resets them to their defaults. |

Every setting, with its default, label and help, is defined in
[`internal/settings/defs.go`](../internal/settings/defs.go). A setting's
config.toml key is its name split at the first dot (a few that only hold app
state, such as the microphone, have none): `terminal.font_size` is

```toml
[terminal]
font_size = 13
```

## Categories

The rail lists General, Appearance, Sidebar, Terminals, Agents, Startup,
Notifications, Keyboard, Voice and Knowledge, then the tool pages Health,
Build & updates and About below a separator. It shows how many settings are
changed in each category, and a lock where config.toml sets a value. Only
changed, at the bottom of the rail, limits every category and search to
changed settings.

- **General** holds Startup (open at start, workspace recovery, default agent),
  Changed from default (each change with its default, its value and Reset, plus
  Copy changes as TOML), Interface, and Notifications and closing. A Tools strip
  links to Build & updates (with the running version), Installation health, the
  saved workspace (with its session count) and keyboard shortcuts.
- **Terminals** has five sections: Text and history, Background, Coloured lines,
  Hive art and Interaction. Its font list starts with Hack Nerd Font and falls
  back to other monospace fonts; a Nerd Font shows the agents' icons.
- **Agents** holds the default agent (empty means the first installed one:
  Claude Code, Codex, Copilot, then Gemini), Codex session permissions, the
  projects folder the folder picker searches, the saved prompts folder, where a
  partner opens, the council members, and the Approvals panel.
- **Startup** holds the views in the sidebar, the one that opens first, and
  workspace recovery with the saved sessions.
- **Voice** tests the microphone and sets the spoken language: Detect
  automatically, English, about fifteen common languages, or any whisper.cpp
  language code.
- **Knowledge** holds the memory vault (`[brain] vault`, default
  `~/claude-memory`) and the session sweep. The vault is optional: without
  one, Installation health reports it as "Not set up (optional)".
- **Notifications**: when one is on and `notify-send` is missing, the
  notification cards and Installation health say so instead of dropping
  them silently.
- **Build & updates** shows the version and update controls to everyone. The
  source folder and branch build tools appear only when a Hivemind checkout
  is detected or a source folder is saved, so a release install never sees
  them.
- **About** shows the version and update controls, with the daily update check
  (GitHub Releases, once a day, no GitHub token unless GitHub rate-limits it).
  Off, only **Check for updates** asks.

## Search and rows

Search sits in the header: press `/` to focus it. It matches setting names,
descriptions, TOML keys, and the category and section names shown on screen,
so "terminals" finds every terminal setting.

Every row uses the same layout: label and help on the left, the control
right-aligned, then Reset. A row changed here has an accent bar and a
labelled Reset button. Hovering or focusing a row shows its TOML key, a Copy
as TOML button for that one key, and its default. A row set in config.toml
is locked, says "Set in config.toml", and has an Open button for the file.
Enums with many or long choices use a dropdown, so labels never wrap.

A category with several sections has a row of section chips at the top.
Clicking a chip scrolls to that card. Reset <Category>… asks before it
resets every changed setting in the category; values set in config.toml stay.

The footer stays at the bottom of the window. It shows the config.toml path,
Open, Copy as TOML, and counts of settings changed here and set in
config.toml. On narrow windows the footer scrolls with the page, the cards
stack, and the category rail becomes a horizontal scrolling strip.

A config.toml value that is not valid is shown on its row and ignored; the
setting falls back to the app's value or its default. Older values that are no
longer offered, such as a former start view or theme, still load.

## config.toml-only sections

These have no rows in the Settings view:

| Section | What it does | Documented in |
|---|---|---|
| `[keys]` | Rebinds shortcuts and adds keys to commands | [keyboard.md](keyboard.md#custom-bindings-and-commands-without-default-keys) |
| `[editor]` | The editor command and Nvim server that open files | [editor-and-terminal-names.md](editor-and-terminal-names.md) |
| `[checks]` | Verification commands per repository for tasks | [task-checks.md](task-checks.md) |
| `[budgets]` | Weekly per-repository budgets | [budgets.md](budgets.md) |
| `[commands] risky` | Regular expressions that mark risky commands in the command index; set, they replace the built-in ones | [cli.md](cli.md) (`hive commands --risky`) |
