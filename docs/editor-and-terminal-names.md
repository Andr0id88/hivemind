# Editor actions and named terminals

New terminal (`leader n`, also `g n`, unless overridden in personal keybindings)
always starts with **New window** selected. A new window's proposed
name uses the project and agent. Change the repository or agent to update the suggestion, or type your own
name to keep it through subsequent changes and a failed launch/retry. Splits and
separate terminal tabs remain explicit placement choices.

Names are trimmed, accept 1–80 Unicode characters, and reject control characters.
Two windows can have the same name; Hivemind always addresses panes by their tmux
ID. Open the terminal picker (`leader t`), select a workspace pane, then choose
**Rename window** or press `Ctrl R`. Enter saves, Escape cancels. Renaming affects
the whole containing window, including its split panes. Workspace recovery saves
the actual name and restores it with the existing layout.

## Open a file in an editor

File actions in session files, transcript references, search, command definitions,
review findings and Brain notes expose **Open in editor** or a file:line button.
Focus a button and press Enter. Explicit relative references use their view's
project folder; absent files and unknown folders report an error next to the action.

The default editor is `nvim`. A reachable configured socket, or `NVIM` inherited
by the originating Hivemind terminal, reuses that editor. Otherwise Hivemind opens
a terminal tab running `nvim +line -- file`, in the nearest Git repository or the
file's folder. Reusing Nvim uses a single `--remote-expr` request because Nvim's
`--remote` does not support `+cmd`; the expression escapes the file path and
positions the cursor without interpreting path characters as commands.

Optional personal `config.toml` configuration:

```toml
[editor]
server = "/tmp/my-editor.sock"
# Use a custom editor instead of Nvim:
# command = "code --goto {file}:{line} --wait"
```

`server` accepts an absolute socket path or `~/...`. A custom `command` is a
trusted shell command. `{file}` is replaced with a shell-quoted absolute file
path, and `{line}` with its number. Without `{file}`, Hivemind appends `+line` and
the quoted path. A custom command skips Nvim socket reuse. A reachable socket
whose editor command fails reports the error rather than silently opening a
second editor.

## Named saved prompts

The command palette includes each valid saved prompt by name. Selecting one
opens its existing review and substitution form; it does not paste or launch
anything. The existing saved-prompt shortcut remains `leader p`, including
personal keybinding overrides. Missing or invalid saved prompts report a visible
error and can be edited through the existing prompt library.

## Testing

`internal/services/window_names_test.go` exercises duplicate names, exact pane
identity, initial shell naming, rename and recovery using a dedicated tmux
socket. `internal/editor`, `internal/userconfig/editor_test.go` and
`internal/services/editor_test.go` use temporary files, fake editor executables
and a private Unix listener. No test contacts a real editor.

`frontend/scripts/editor-names.browser.mjs` renders the actual components with
synthetic RPC responses. `frontend/scripts/transcripts.browser.mjs` verifies
named prompt selection opens review without sending. These fixtures supplement
unit and Svelte checks; they do not establish real Nvim or real agent behavior.
