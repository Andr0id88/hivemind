# Settings

Most of how Hivemind looks and behaves is a setting. Each setting has a
built-in default; a value chosen in the Settings view overrides it, and a value
in config.toml overrides both:

    default < Settings view (prefs.json) < config.toml

| File | What it holds |
|---|---|
| `~/.config/hivemind/config.toml` | Hand-written settings. Hivemind reads it and never writes it; a value set here locks the matching row in the app. |
| `~/.local/share/hivemind/prefs.json` | Settings changed in the app, under keys starting with `set.`. Safe to delete: it resets them to their defaults. |

Settings reloads saved preferences on refresh and when Bug hunt opens.
If a read fails, Bug hunt requires a valid model preference or a valid
configuration pin. If the app starts with damaged JSON, the first save
preserves the original file alongside it as `prefs.json.invalid-*`.

Every setting, with its default, label and help, is defined in
[`internal/settings/defs.go`](../internal/settings/defs.go). A setting's
config.toml key is its name split at the first dot (a few that only hold app
state, such as the microphone, have none): `terminal.font_size` is

```toml
[terminal]
font_size = 13
```

Open Settings with **Ctrl ,**. Press **/** to search names, descriptions,
choice labels, tools and TOML keys across categories. Use the arrow keys
to select a result and **Enter** to reveal its control. An inactive control
explains what enables it and links to that setting. Opening a result leaves
its value unchanged.

You can also use **Leader Space** from anywhere. Press **Alt 3** for the
Settings filter or search directly for a key like `terminal.font_size`.
On larger windows, the preview shows the current value, its source and the
default. Press **Enter** to open the matching row.

## Where to look

- **General** collects startup, interface, notification and closing preferences.
  In **Changed from default**, select a name to visit the control, reset an
  individual change or copy your changes as TOML.
- **Workspace** controls the opening view and saved sessions. **Agents**
  holds the default agent, Codex session permissions, Bug hunt model,
  pairing, council membership, projects folder and saved prompts folder.
  First installed tries Claude Code, Codex, Copilot and Gemini in that
  order. Select OpenCode explicitly to make it your default.
- **Terminals** includes fonts, scrollback, backgrounds and key interactions.
  Hack Nerd Font is the default, with monospace fallbacks.
  Turn off **Blink cursor** under **Text and history** to reduce idle redraws
  while keeping the artwork animated. **Reduce motion** also gives the terminal
  a steady cursor. The change applies to open tabs.
- **Knowledge** holds your memory vault and the options for the background
  session sweep. Enabling the sweep uses Claude Code quota or credit.
- **Appearance** controls scale, spacing and motion. **Sidebar** holds
  themes, sizing and selection effects. **Views** controls order and visibility.
- In **System**, **Command approvals** opens the rule inspector.
  **About & updates** shows the version, release notes and updater.
  When a source checkout is available, you can also configure local rebuilds here.
  **Installation health** checks the local installation.

Under **Agents**, **Bug hunt model** can remember a preferred OpenCode
model for Leader B. An empty preference uses the first eligible local
endpoint model. If the saved model is unavailable, select one explicitly
before starting. A local endpoint can forward prompts and code upstream.

## Older sidebar preferences

Hivemind reads these previous selections as the corresponding current theme.
It leaves saved preferences and `config.toml` intact. A theme set in
`config.toml` stays locked until you edit or remove that entry.

| Previous selection | Current theme |
| --- | --- |
| Hivemind Core (`core`) | Glass Leaves (`leaves`) |
| Circuit Motion (`motion`) | Circuit Nexus (`circuit`) |
| Hive Spine (`spine`) | Living Spine (`living`) |
| Prism Glass (`prism`) | Tidal Glass (`tidal`) |

## Changes and defaults

The navigation shows a count of changes per category and a lock where
config.toml sets a value. **Only changed** and **Only config.toml** filter
the selected category. Select **General** to see filtered results across all
categories. Both filters include saved controls that are currently inactive.

Hover or focus a row to see its TOML key, **Copy as TOML** and default.
Values pinned in config.toml have a link to open the file. In categories
with multiple sections, use the section buttons to jump between them.
Resetting a category asks for confirmation and keeps pinned values.
Press **u** to undo the last individual change while its notice is visible.

## config.toml-only sections

These have no rows in the Settings view:

| Section | What it does | Documented in |
|---|---|---|
| `[keys]` | Rebinds shortcuts and adds keys to commands | [keyboard.md](keyboard.md#custom-bindings-and-commands-without-default-keys) |
| `[editor]` | The editor command and Nvim server that open files | [editor-and-terminal-names.md](editor-and-terminal-names.md) |
| `[checks]` | Verification commands per repository for tasks | [task-checks.md](task-checks.md) |
| `[budgets]` | Weekly per-repository budgets | [budgets.md](budgets.md) |
| `[commands] risky` | Regular expressions that mark risky commands in the command index; set, they replace the built-in ones | [cli.md](cli.md) (`hive commands --risky`) |
