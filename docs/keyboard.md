# Hivemind keyboard shortcuts

These are the default bindings. The in-app `?` display uses the active
bindings, including overrides from `~/.config/hivemind/config.toml`.

`Leader` means press and release **Ctrl Space**, then press the action key.
Plain **Space** also starts the leader while navigating a list or a view
background. It keeps its ordinary behavior in terminals, text fields,
selects, buttons and other controls. **Alt G** is another leader alias.
The leader menu appears immediately and waits for an action or **Esc**.

## Failed reads

**Alt R** retries failed reads in the current view. Each error panel shows what
failed, the returned error and a Retry button with the effective shortcut. If
several reads failed, the shortcut retries all visible failure panels. It never
repeats a save, launch or terminal input. The button remains available through Tab
when typing into a terminal or editor. Override `view.retry` in the same key
configuration as other actions. See [failure states](failure-states.md).

## Settings

`/` focuses the settings search. In search results, ↑ and ↓ move between
settings, Enter opens the setting in its category, and Esc clears the search.
**u** undoes the last change made in Settings while its toast shows (six
seconds); it does nothing inside a text field, so typing `u` stays typing.
Override `settings.undo` like other actions.

## Workspace menu

Press **Ctrl Space**, release it, then choose a daily action.
The menu works from terminals and text fields. Search Commands for less
frequent actions, including analytics, settings, fullscreen and previews.

| Then | Action |
| --- | --- |
| `s` | Sessions: search recent sessions and open one directly |
| `t` | Go straight to the only terminal/pane, or pick when several are open |
| `n` | New terminal: Enter opens the defaults; single keys choose agent, placement and repository |
| `d` | Choose a project directory or All projects |
| `i` | Issues: find, create, start/resume and review issue work |
| `m` | Navigate Hivemind: choose any app view |
| `r` | Start a team: choose a lead and up to seven specialists in one tmux window |
| `b` | Bug hunt with a local OpenCode endpoint. Choose a repository, model and optional focus, then press **Ctrl Enter** to start. |
| `a` | Agent menu: take over, second opinion, review, pair, council, hand back |
| `p` | Saved prompts: fill one in, then paste it into the agent in focus or launch it |
| `P` | Search every prompt and vault note (as Ctrl P) |
| `w` | Working agents: current activity, reported plan progress and background tasks |
| `j` | Next agent that needs you: permission requests first, then finished turns, longest waiting first; again for the one after |
| `v` | Voice typing: start recording, or restore the minimized recording panel |
| Space | Search actions, settings and saved prompts. Tab switches to conversations and notes. |

**Leader Space** opens Commands. Type a setting name, a choice like
`Obsidian Iris`, or a key like `terminal.font_size` to jump to its control.
**Alt 3** shows common settings first. Direct settings links open the row
for review. Existing actions such as zoom still take effect immediately.

Set a preferred Bug hunt model in **Settings → Agents**. If unavailable,
the dialog waits for an explicit model choice.

**Leader B** starts a read-only review after confirmation and opens the run under Work → Tools →
Single run. Use **Cancel** there to stop it. A local proxy such as Goophy
can send code to an upstream service. Remap `"bug.hunt"` under `[keys]` to change the shortcut.

With no open terminals, **Leader T** opens the terminal start view. A workspace
with several tmux panes still offers a choice even though it has only one
terminal tab. **Esc** cancels a pending lookup. **g b** always opens the Tasks
Queue in Work, regardless of the last Work section visited.

### App navigation

**Leader M** opens **Navigate Hivemind**, with the current view selected.
Use **J/K** or **↑/↓** to move, **Home/End** for the first/last destination,
and **Enter**, **L**, or **→** to open it. **Esc** closes the menu and returns
to the terminal, field or control you came from. Tab and Shift Tab also move
between destinations. The menu includes every app view, Previews and Settings,
including views hidden from the sidebar. **Navigate Hivemind** is searchable in
the command palette.

Leader M opens this menu. **G M** opens Knowledge → Memories, and the other
direct navigation shortcuts work as listed above. An explicit `[keys]`
assignment to `leader m` takes precedence over this default, with conflicts
shown in keyboard help. Bind or unbind `navigation.menu` to choose a
different key. The plain **M** model picker inside New terminal and agent
submenus is unchanged.

### Voice typing

Focus an editor or terminal prompt, then press **Leader V**. In a terminal,
recording starts in the compact view, with the recording indicator and Stop
control visible and keyboard focus kept on your prompt. **Restore** or
**Leader V** opens the full panel for microphone options and transcript review
without interrupting the recording. **Minimize** returns to the compact view.
Dictation from an editor opens the full panel.

**Stop & transcribe** inserts the words into the original destination once
local transcription finishes. It never presses Enter or submits the prompt.
Choose **Review before inserting** in the expanded panel to edit the transcript
first. If insertion fails, the transcript stays available for copying or retrying.
Within the panel, **Ctrl Enter** stops recording (or inserts a ready transcript),
and **Esc** closes and stops audio. While typing in the terminal, those keys
keep their normal terminal behavior.

### Workspace recovery and rebuilding

In **Settings → General → Startup**, choose whether to ask which sessions to
resume, resume available sessions automatically, or start fresh without prompting.
Open **Saved workspace** in General to resume or remove saved entries later.
Start fresh keeps saved entries and leaves running tmux sessions untouched.

The running version at the bottom of the sidebar opens **Build & updates** by
click or Enter. Escape closes it and returns focus. This panel contains both
release updates and, when a checkout is available, **Rebuild & reload**.
Search **Build source** in Commands to open **About & updates** and review
the checkout. **Update & restart** is an explicit combined action and checks
unsaved work again immediately before restarting.
Release updates and local rebuilding share one page, reached with Tab. **Force restart…** opens a
keyboard-accessible review of separate terminal tabs; **Cancel force restart**
returns focus without closing any. Confirming closes only the reviewed tabs, then
checks the normal restart guards again.

**Rebuild & reload** starts immediately with the saved or detected source checkout
and opens the build console with progress stages, elapsed time and compiler output.
The desktop app reloads four seconds after a successful build; **Keep open** pauses
that countdown to review or copy the log, and **Reload now** continues when ready.
Scroll up to pause following output, or use **Follow output** to return to the end;
the browser version needs its server restarted from the launcher. Unsaved drafts
and voice transcripts must be handled before restarting. A failed build keeps its
output visible and offers Retry build.

### Brain graph

Knowledge → Memories → **Graph** draws a Matrix-style vault around the animated Hivemind core.
MEMORY.md indexes use the terminal's agent modules; notes retain their type colours.
Dashed spokes show folder structure, not additional note links. Problems are ringed
in red and notes without visible links use dashed outlines.

| Keys | Action |
| --- | --- |
| / | Find a note; ↑ / ↓ select a match, Enter selects and centres it |
| j / k, ↓ / ↑ | Step through the selected note's links (→) and backlinks (←) |
| Enter | Follow the highlighted link |
| Backspace | Back to the previous note |
| o | Read the note without leaving the graph (or double-click it) |
| f | Fit the graph to the view |
| + / - | Zoom in / out (or the mouse wheel, about the pointer) |
| s | Scope: all notes → this note's folder → around this note |
| i / p | Index links on/off · problems only on/off |
| Esc | Close the reader and restore graph focus; otherwise clear the selection |

Drag the background to pan and a note to move it; click selects. Click the central
hive to return to the overview. In the reader, j/k scroll and wikilinks open notes
in place; Escape preserves graph position, selection and link history.

Motion pauses while reading, while the app is hidden, or after 20 seconds without
interaction. The Motion control and reduced-motion preference disable flowing
light and core animation.

### Sessions: your work first, and favourites

The session picker (Ctrl Space **s**) and the Sessions view list favourites
first, then the sessions you worked in by last activity (your last prompt or
the agent's last turn, whichever is later). Short and automated sessions (two
prompts or fewer, and Codex's own Guardian reviews, sub-agents and `codex exec`
runs) come last: in the picker behind a **Short and automated (N)** row that
**Enter** opens, in the Sessions view behind a checkbox. A typed search covers
them all.

| Where | Keys | Action |
| --- | --- | --- |
| Session picker | Ctrl F | Favourite or unfavourite the selected session |
| Sessions view list | f or Ctrl F | The same, on the focused row (or click its star) |
| Saved prompts list | Ctrl F | Favourite or unfavourite the selected prompt |

Favourites are kept per machine in `marks.json` in Hivemind's data folder.
`hive sessions list` uses the same order and leaves short sessions out unless
`--all`.

### Saved prompts

Ctrl Space, then **p** opens your saved prompts: Markdown files in
`~/.config/hivemind/prompts/` (the `prompts.dir` setting), one per prompt.
`{{name}}` in a prompt is a blank you fill in; `{{name=default}}` comes
filled. With a space inside the braces (`{{ end }}`) it is left as text, so
template code stays as written. Type to search, **↑ / ↓** and **Enter** to choose one.

| In the form | Action |
| --- | --- |
| Tab, Shift Tab | Next or previous blank |
| Alt 1 / 2 / 3 / 4 | Where it goes: Paste (into the agent in focus, not sent), Pane, Task, Board |
| Alt M | The agent's model, for Pane, Task and Board |
| Enter | Paste or launch |
| Ctrl E | Edit this prompt (also in the list); back here when you save or close |
| Esc | Back to the list; again to close |

In the editor, **Ctrl Enter** saves and **Ctrl O** opens the file in your
editor (`$VISUAL`, else `$EDITOR`, else nvim) in a new workspace window; what
you save there shows up in Hivemind by itself. A broken file opens there
directly from **Ctrl E**.

**Ctrl S** on a prompt in Ctrl P search saves it as a new saved prompt, and
each prompt in a session has **Save as prompt**. Config → Saved prompts lists,
edits and deletes them; `hive prompts list` and `hive prompts fill` do the same
from a shell.

### Agent menu

Ctrl Space, then **a** acts on the session in the active pane:

| Then | Action |
| --- | --- |
| `t` | Take over: continue the session with another agent (also Ctrl Space `e`) |
| `o` | Second opinion: another agent gets your last question and its answer |
| `r` | Review the changes: another agent runs `git diff` here and reviews it |
| `p` | Pair on this: another agent joins with the task so far |
| `c` | Ask the council: every agent answers read-only, then one compares |
| `h` | Hand back: paste the partner's last answer into the original agent (only in a partner pane; not sent) |

For `o`, `r` and `p`, choose the partner (another vendor first) with
**↑ / ↓** and **Enter**; **m** picks its model. It opens in a pane to the
right, or in a new window when the session runs in a terminal tab.

Pickers use **↑ / ↓**, **Enter**, and **Esc**; Ctrl J / Ctrl K also move
between rows. Esc returns to the original terminal or input. The session
picker switches to running tmux sessions or resumes stopped sessions in a
new workspace window. It never starts a second copy of a session shown as
running outside tmux. **Browse history** opens the full Sessions page.

Working agents refresh every three seconds while the popup is open.
Progress uses completed plan-task counts when reported; otherwise the row
shows activity and time in that state. Enter switches to an agent's tmux
pane, or opens session details when it runs outside tmux.

## Navigation aliases

The complete binding list is available by expanding **All shortcuts and
aliases** in keyboard help. Existing `g` navigation sequences remain:
`g s` opens the full Sessions page, `g t` focuses the terminal, `g w` opens
Work → Queue (`g b`, the old Board key, goes there too), and `g a` opens Overview → Usage & history. These differ from the S/T/W/A pickers.
Other navigation aliases retain their leader equivalents, including
Leader `e` for agent handoff and `[` / `]` for terminal connections. Previews
uses `g p` (`g v` remains an alias); Leader `v` is Voice typing. Ctrl F toggles terminal fullscreen.
`g h` opens Work, `g m` opens Knowledge → Memories, and `g c` opens Knowledge → Instructions. `g x` opens Sessions → All activity. Existing command IDs and custom bindings remain supported under `[keys]`. See [Workspace destinations and migration](workspace.md).

## Direct shortcuts

These work outside terminals. Letter and punctuation shortcuts are
inactive while typing in text fields. Modifier shortcuts remain active
there, unless an open popup owns the key.

| Keys | Action |
| --- | --- |
| Ctrl K or `:` | Command palette; Ctrl K moves up when choosing in a dropdown or popup menu |
| Ctrl P or Ctrl F | Search every prompt and vault note |
| `?` | Keyboard help |
| `/` | Search this view; palette when no search field exists |
| `t t` | Next theme |
| Ctrl `,` | Settings |
| Ctrl Shift B | Toggle the sidebar, including from a terminal. In a narrow window the pinned sidebar temporarily becomes an icon rail. The shortcut opens it over the current view. |
| Ctrl `+`, Ctrl Shift `+`, or Ctrl `=` | Increase UI size |
| Ctrl `-` | Decrease UI size |
| Ctrl `0` | Reset UI size |
| Esc | Cancel a pending sequence or leave a focused input/control |

## Lists and view tabs

| Keys | Action |
| --- | --- |
| `j` or ↓ | Next item |
| `k` or ↑ | Previous item |
| `g g` or Home | First item |
| `G` (Shift G) or End | Last item |
| Enter or `l` | Open the focused item |
| `]` / `[` | Next/previous tab in the current view |
| → / ← | Next/previous tab while a tab button has focus |

With the view background focused, `j`/`k` enter its main list. Arrow keys
outside a list retain normal page scrolling. Enter on a button inside a
card activates that button. List and view-tab letter shortcuts are
inactive while typing or using a terminal.

## Session, Workspace and Activity actions

| Context | Keys | Action |
| --- | --- | --- |
| Selected session | `r` | Resume in terminal, if not already running |
| Selected session | `p` | Jump to its tmux pane, if available |
| Selected session | `y` | Copy its resume command, if not running |
| Selected session | `c` | Focus **Continue with**. On a narrower panel, press Enter to open the chooser, type to filter, then press Enter to prepare a draft or Esc to cancel. |
| Work Queue | `s` | Start/pause the board |
| Work Queue | `y` | Copy the task's branch |
| Work Queue | `o` | Go to the existing agent pane; explicitly Resume in task details if it stopped |
| Activity | Enter | Show the command or file write in full, with what happened around it in its session |
| Activity | `y` | Copy the command (as masked) or the file's path |
| Activity | `o` | Open its session on the Timeline, at that step |
| Activity | `d` | Only activity in its directory (a file's: the project it is in) |
| Activity | `s` | Only activity from its session |

## Palette, help and popups

| Context | Keys | Action |
| --- | --- | --- |
| Palette | ↓, Ctrl J or Ctrl N | Next result |
| Palette | ↑, Ctrl K or Ctrl P | Previous result |
| Palette | Enter | Run/open selected result |
| Palette search | Tab | Switch between commands and conversations |
| Palette search | Shift Tab | Focus filters |
| Commands | Alt 1 / 2 / 3 / 4 | All, Actions, Settings or Saved prompts |
| Palette search | Page Up / Page Down | Move six results |
| Conversation result | Ctrl S | Open the full prompt in the editor. If reading it fails, search stays open. Press Ctrl S to retry. |
| Palette | Esc | Close and restore focus |
| Keyboard help | Esc, `?` or `q` | Close |
| Image preview | `f` | Toggle fullscreen within the Hivemind window |
| Previews | `q` / Esc | Q closes (finishes an active review); Esc goes back through items/library, then closes; `g p` opens the library |
| Any focused dropdown, including Settings | Ctrl J / Ctrl K, ↓ / ↑ | Next/previous enabled value |
| Choice dropdown | Enter / Space / ↓ | Open choices; type to filter by name |
| Choice dropdown | Ctrl J / Ctrl K, ↓ / ↑ | Move through available choices without changing the saved value |
| Choice dropdown | Tab, then j / k or Home / End | Navigate the list directly |
| Choice dropdown | Enter / Esc | Select the highlighted choice / cancel and restore focus |
| Choice dropdown | Tab / Shift Tab | Leave the open list for the next / previous control |
| New terminal popup | Enter | Open with the shown agent, model, placement and repository. Works as soon as the popup opens, from the choice rows and text fields; a button with its own job (Find, Model, Cancel) keeps Enter |
| New terminal popup | Ctrl Enter or Meta Enter | Open from anywhere in the popup, including those buttons |
| New terminal popup | `c` / `x` / `p` / `g` / `o` / `s` | Agent: Claude Code, Codex, Copilot CLI, Gemini, opencode, Shell |
| New terminal popup | `w` / `r` / `d` / `t` | Placement: new window, split right, split down, separate tab |
| New terminal popup | ← / →, `h` / `l`, Home / End | Move within the focused agent or placement row |
| New terminal popup | `1`–`9` | Repository from the numbered chips: favourites first, then recent folders |
| New terminal popup | `f` or Ctrl F | Find a project folder |
| New terminal popup | `m` | Choose the model from a searchable list |
| New terminal popup | `n` | Edit the window name (new window only) |
| New terminal popup | Ctrl S | Star or unstar the repository |
| New terminal popup | Alt and any letter or digit above | The same choice while typing in Repository or Window name |
| New terminal popup | Tab / Shift Tab | Move between rows, fields and buttons; stay inside popup |
| New terminal popup | Esc | Cancel and restore focus; ignored during a launch |
| Agent handoff submenu | Tab / Shift Tab, Enter | Move between and activate agent/action buttons |
| Dialog buttons | Ctrl J / Ctrl K | Focus the next/previous control |
| Agent handoff draft | Ctrl Enter or Meta Enter | Send to the chosen agent |
| Agent handoff draft | Esc | Leave editing, then cancel draft; another Esc closes the submenu |
| Needs-you popover | Ctrl J / Ctrl K, ↓ / ↑, Enter | Move between and open waiting agents |
| Needs-you popover | Esc | Close and return focus to its trigger |
| Confirmation panels | Tab / Shift Tab, Enter | Select and activate confirm/cancel |
| Confirmation panels | Esc | Cancel |
| Work Queue prompt | Ctrl Enter or Meta Enter | Start now (Queue when the agent is Auto) |
| Work tools, Pipelines, Council prompt fields | Ctrl Enter or Meta Enter | Submit/start |
| Corrections rule field | Enter | Preview adding the rule |
| Corrections preview | Esc | Cancel preview |

The new terminal popup opens with focus on the chosen agent, so **Enter**
starts it at once; the line beside **Open** says what will start. Plain
letters and digits choose while focus is on a row or button. In a text
field they are typed, so hold **Alt** there.
Placement always starts on **New window**; press `r`, `d` or `t` for a
split or a separate tab. The popup uses your default agent and remembers
the agent you chose while this app window is open.
The active tmux pane supplies the repository when available; otherwise it
uses the active terminal, your previous choice, or a recent project.
Folders under your home folder are shown as `~/…`.
Choosing Codex adds a one-line permissions row; **Guardrails and sources**
holds the explanation, sources, **Refresh permissions** and **Save choice
as default**. Enter pressed while permissions are still being read waits
for them.
**Model** shows the model the agent starts with, read from its own settings
(Claude Code's project or user `settings.json`, Codex's `config.toml`,
Copilot's `settings.json`), marked *default*. Press **m** (or **Alt M**
while typing in a field) to choose another: the models that agent has
used come first, then the ones it offers. Type to narrow the list
fzf-style, choose with **Ctrl J / Ctrl K** or **↓ / ↑**, and press
**Enter**; a name the list does not have can be used as typed. **Default**
passes no `--model`, and **✕** next to a chosen model returns to it. The
choice resets each time the popup opens and when the agent changes.
For OpenCode, search the model list by provider, ID, display name or
description. A custom choice must include the provider, as in
`local/coder`. With Goophy selected, **Tab** to **Recheck** and press
**Enter** to refresh model access without launching the terminal.

Inside this popup, **Ctrl F** opens a project folder search using `fzf`.
It searches `~/repo` when that folder exists and your home directory
otherwise, skipping hidden directories. Change **Search folder** to search
elsewhere. Type an fzf query, choose with **Ctrl J / Ctrl K** or
**↓ / ↑**, and press **Enter** to fill the repository field. **Esc** returns
to the form without changing the repository; another **Esc** closes it.
The handoff submenu uses the agent and session in the active tmux pane.

## Inside a terminal

| Keys | Action |
| --- | --- |
| Ctrl Space, then an action | App leader menu |
| Ctrl Space, then Ctrl F | Toggle terminal fullscreen; repeat to restore the layout |
| Alt G, then an action | App leader menu alias |
| Ctrl Shift F | Command palette |
| Ctrl Shift B | Sidebar toggle |
| Alt C or Ctrl Shift C | Copy selected text |
| Alt V or Ctrl Shift V | Paste text or images |
| Ctrl `+`, Ctrl Shift `+`, or Ctrl `=` | Increase this terminal's font size |
| Ctrl `-` | Decrease this terminal's font size |
| Ctrl `0` | Reset this terminal's font size |

Other normal typing and shortcuts go to the program and tmux. The leader
and its action key are consumed by Hivemind. Esc cancels the leader and
leaves focus in the terminal. Selecting terminal text also copies it;
Ctrl-click follows a terminal link. A program's own copy (OSC 52, such as
tmux's `y`) reaches the clipboard only from the terminal that has the
keyboard, and a short note says "Copied to clipboard from" that terminal;
a copy from any other terminal is ignored, with a note saying so.

Paste or drop PNG, JPEG, GIF or WebP images up to 20 MiB each. Hivemind
inserts local paths into the prompt in order. It does not press Enter.
Click a thumbnail or use **Ctrl Shift F** and choose **Inspect pasted images**.
Left and Right move between images. Use `+` and `-` to zoom, `0` to fit,
`1` for actual size and Shift with the arrow keys to pan. Esc returns to
the prompt. **Hide** hides thumbnails and keeps the paths in the prompt.
Remove a path in the terminal to leave that image out of your message.

Typing and Enter wait for a pending paste. If the paste fails or Hivemind
cannot confirm that a keystroke reached the terminal, input pauses for that
tab. Check the prompt, then select **Resume input**. Hivemind discards queued
keystrokes, including Enter, and never resends uncertain input.
If Hivemind cannot check for running work when you close a tab, **Cancel** is
the default. Choose **Close anyway** only if you are ready to stop that work.
A failed close leaves the tab open. Switching tabs dismisses the previous
tab's close question.

Terminal fullscreen fills the Hivemind window. The terminal resizes to fit,
and its tmux windows and splits keep working normally. Switching to another
view restores the app controls; returning to Terminals restores fullscreen
until you toggle it off. Your sidebar settings are preserved.

## Custom bindings and commands without default keys

Change `[keys]` in `~/.config/hivemind/config.toml`, then restart the app:

```toml
[keys]
"keys.hints" = ["ctrl+space", "space"]
"view.input" = ["g i"]
"terminal.new" = "leader n"
"help.show" = ""  # unbind
```

An override replaces all of that command's default bindings. Write
`leader <key>` to bind a menu action. The palette also offers Knowledge tabs, Work tools, analytics ranges, task creation, pasted
image clearing and individual agent launchers. These have no default
shortcut but can be assigned one by command ID. Binding problems appear
in `?` and the status bar.

## Documents and teams

In **Previews**, press **?** for the current shortcuts. Use **/** to search,
**F** for fullscreen, **M** for focus mode and **I** for file details.
**W** fits an image to the available width. **Z** switches between fit and
actual size. **C** opens comparison setup and **V** toggles the divider.
Press **T** for image thumbnails or Markdown contents. For text and code,
use **#** for line numbers and **Shift + Left/Right** for long lines.
**Ctrl D/U** scrolls by half a page. **+**, **−** and **0** adjust or reset
the current image or text. **Q** finishes an active review. **Esc** backs
out without submitting. See [all viewer keys and overrides](previews.md#keyboard-navigation).

**Ctrl Space → R** opens team roles. Use **Tab** between fields, **Add specialist**
and **Remove** to adjust the roster, and **Ctrl Enter** to launch. A lead and up to
seven specialists share one tmux window. Your normal tmux prefix followed by
**z** zooms a pane. **Ctrl Space → A → H** in a specialist pane hands its last
answer back to the lead without sending Enter.

## Project scope and review

**Ctrl Space → D** opens the optional project picker. Type to filter, use arrows or
Ctrl J/K to choose, and Enter to apply. **All projects** is always available and
is the default at app startup. Choose a directory to scope Workspace, Overview, Sessions,
Activity and Analytics; their headers show the active scope. Directory scope
includes child directories. Linked worktrees can be selected individually.
Overview’s usage totals, cache-hit rates, daily chart, recent sessions and running
agents follow that scope. Account quotas, the shared vault and agent configuration
retain their existing scope. Existing terminals and draft launch directories are never moved by the picker.
New task/team/terminal forms can use the selected directory as their initial choice.

**Work → Teams** shows saved Ctrl Space R teams. **Work → Review** shows
unread reports and task changes. Switch sections with **[ / ]**, move through
lists with **J/K**, and open with **Enter**. The command palette also has
**Show team dashboard** and **Open review queue**.

**About this view** disclosures and empty-state actions use normal Tab/Enter
navigation. Shortcut hints reflect the current configured bindings.

## GitHub issue board

**Work → Issues** follows the selected project. **j/k** selects an issue and
updates the adjacent inspector; **l** or **Enter** enters the inspector and **h**
returns to the selected row. In Board layout, **h/l** moves between columns.
**/** focuses GitHub search and Enter submits it. Text fields keep normal typing.
**Esc** returns from search or the inspector without clearing the query.
**N** creates an issue and **R** refreshes the fetched list and its grouping.

Choose **List** or **Board** and filter to Needs input, Working, To inspect,
Integrated locally or Draft inbox. **View options** shows GitHub state and inspector
width, plus **Reset saved view**. Layout, filters, selection and scroll are stored
on this device per project (All projects has its own view).

The inspector separates Description from Local work. Local work exposes all linked
task attempts and lets you associate an existing session in the checkout. Linking
and unlinking are local metadata operations; they do not launch or stop agents.
Task inspection has Changes, Reviews and Checks sections. **Checks → Run checks**
runs the displayed required command in the task worktree. Missing, failed or stale
evidence blocks merge. **Cancel checks** stops a running check. Tab reaches each
control and Enter activates it. See [task checks](task-checks.md). **Open terminal** only opens an existing pane; **Resume** is a
separate action. **F** opens fullscreen; focus the document to scroll it with j/k.
**Ctrl Enter** submits the new-issue form with its displayed repository and content.

### Issues control center

Press **Ctrl Space**, release, then **i** to open Issues from any view, including a
terminal. Its actions are **s** start/resume, **b** board, **f** find, **n** create
and **r** review. **j/k**, arrows or Ctrl J/K select an action. **l** enters the
preview, **h** returns, and **Enter** opens the focused action. **/** focuses the
preview's local search. **Esc** returns from preview to actions, then closes the
menu and restores focus. Tab and Shift Tab reach preview controls and details.

The fixed-height menu previews waiting agents first, then other local work. Local
activity refreshes while open; GitHub loads when Board or Find is selected. Find
filters fetched issues by title, number or label; Search on GitHub opens the full
search. Expand Changes & saved reviews to fetch a dated snapshot. Read failures
remain visible. Long previews scroll; narrow layouts stack below the actions.

**Needs me** opens the Work attention section, with waiting agents, failed queue runs
and tasks to inspect. Inferred waiting states are marked as uncertain. Opening a
row never approves an agent request. **Review work** opens Work → Review; an Inspect task action selects the specific task there.

**g i** still focuses the current input. An explicit user binding for `leader i`
continues to win, and its conflict is shown in keyboard help. The root Leader menu
remains shortcut driven.

Local integration, passing checks and publication are separate states. Task
checks record exact-revision command evidence. See [GitHub issues](git-issues.md).

### Preview library

**Previews** in the sidebar and **Browse previews** in the command palette open
the saved library. Its default is **g p** (**g v** remains an alias), with personal overrides respected;
**Leader v** remains Voice typing. Search titles or source folders, then use
Up/Down and Enter to open a saved set in its own viewer. **Back to previews**
returns to the library and selected result. Previous/Next **item** and All items
navigate within the selected set. Escape steps back through item grid and library
before closing. Search text never triggers the viewer's single-letter shortcuts.
Images use **+ / −** to zoom, **0** to fit, **1** for actual size and **Shift +
arrows** to pan; Left/Right still changes items. Optional thumbnails have their
own arrow/Enter navigation. In comparison, zoom/pan and **P** apply to the focused
pane, and Escape exits comparison. Markdown uses **Ctrl/Cmd F** for document
search, Enter / Shift Enter for matches, and Escape to close search first.
On narrow windows, **Shortcuts** expands the in-view hints.

Historical sets are read-only. **Resume review** restores an unfinished image
pick request; **P** picks and **Finish review** completes it. Closing another
historical set, or returning to the library with Back/Escape, never completes
that request. See [Previews](previews.md) for
position persistence, incoming publications and the full review lifecycle.


Issue work plans in Work → Issues use the shared searchable selectors for
agent, model and prerequisites. Tab reaches the required scope, acceptance and
completion-check fields, then Start or Queue issue. Queueing is held by default.
The saved entry offers explicit Start, Release and dependency controls in Queue;
these do not change a paused queue into an automatically running queue.
Interrupted review recovery uses the same keyboard-accessible selector and
confirmation controls, preserving uncertain reservations until inspected.


## Merged view sections

Overview is the first default sidebar destination. Its Live section shows
running sessions, attention and account capacity; Usage & history contains the
existing analytics filters and charts. Sessions combines Conversations and All
activity. Knowledge combines Memories, Instructions, Skills and Prompts.
The primary section tabs use `[` / `]`; nested session and memory tabs use
Left/Right when focused. Old navigation commands and saved startup destinations
still open their original sections. User-defined sidebar ordering is retained.

Context details no longer take a permanent row above the terminal. Use
**Agent menu → Context details** (Leader `a`, then `x`) or **Show active terminal context** in the
command palette. Escape returns focus to the terminal. Compact context readings
also appear with their sessions in Overview and Sessions; missing or stale
readings remain labelled.
