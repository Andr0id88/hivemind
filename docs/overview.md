# Overview and source diagnostics

Overview has two sections. Live brings running sessions, attention requests,
recent work evidence and account capacity together. Usage & history retains the
analytics filters, recorded usage, budgets and daily chart. Project selection
scopes work and recorded history; account quota remains account-wide.

## Data sources and limitations

Format warnings and quota warnings are different things: one concerns parsing
local records, the other concerns whether those records contain a usable
account-quota observation. Several warnings do not mean several separate
provider failures.

The parser's [format diagnostics](format-diagnostics.md) can describe
unrecognized records, malformed or oversized files, unexpected shapes, or a
changed file losing previously parsed activity. A diagnostic alone does not
prove a CLI upgrade caused it. Hivemind keeps those details in one expandable
Data sources & limitations section, along with scan errors and skipped-file
counts. Installation health is one action away. Hivemind never manufactures
missing provider data.

Claude quota requires the optional statusline tap. Other provider versions and
session formats may not contain quota at all. Starting a new session therefore
cannot promise a quota reading. Usage totals and account quota come from
different records and must not be treated as interchangeable.

## Reading the state

- Unknown means no valid observation; it does not mean zero usage.
- A passed reset time invalidates the previous percentage. Hivemind waits for a
  new observation instead of assuming the account has unused capacity.
- A reading older than five minutes is stale. Freshness advances with the UI
  clock even if a later scan fails.
- Forecast warnings appear only with a live quota observation and enough
  recorded history to predict exhaustion before reset. Stale, reset or unknown
  readings make no forecast promise.
- Failed reads retain labelled last-known records and a retry action. An empty
  view is shown only after a successful read.

Live sessions identifies each agent and project, keeps terminal/session access
near the work, and labels inferred attention. Reported plans, finished turns,
recorded check outcomes, local integration and publication are distinct states.
Context readings appear with the session and can be expanded. Terminal context
is also available through the Agent menu or command palette without a permanent
header above terminal output.

The Live view uses a shared control-center masthead with Settings. Mission
control lists observed agent activity and links to the existing workspace
actions. Missing or stale discovery is labelled Not verified.

## Terminal previews

List is the default layout: on wide screens, each session has a compact summary
beside a readable terminal preview. Grid shows cards in columns; Focus keeps a
compact roster beside one selected session. Narrow windows stack the content.
The main column uses the available width beside a smaller workspace-controls
column containing quick actions, real account capacity observations and recent
sessions. Genuine requests or passing recorded checks appear above running work;
the routine no-request state stays compact in the controls column. Task outcomes
remain below the live work. The controls column moves below the work when the
workspace is narrow. There are no invented aggregate health or utilization metrics.

Terminal snapshots show the **Whole pane** by default. Overview gives them a
height based on the pane's proportions rather than shrinking every terminal into
a short strip. Click the image, or focus it and press Enter/Space, to open that
exact terminal. One expand control appears on hover or keyboard focus, and remains
visible on touch devices. The mode toolbar, redundant open button, and routine
caption text are kept out of the way; failures and paused state remain visible.

**Settings → Terminals → Default terminal preview** saves the preference across
navigation and restarts. An optional Readable output setting keeps unscaled,
scrollable text and follows Claude's conversation above its composer/statusline.
Expand provides a larger view;
neither mode changes the real terminal size. Capture time is available on hover.
Reported plans, background activities and context remain alongside the snapshot.

Visible previews refresh about every five seconds, with at most two captures in
flight. Pause previews freezes them and Hide previews removes them. Hidden pages,
offscreen cards and closed hover previews stop requesting captures. A failed read
keeps a labelled last snapshot with Retry preview; a changed or ended terminal
clears it and says unavailable. No screenshot is stored in Previews or on disk.

Capture resolves the running agent/session before reading its pane. The read is
bounded by time and size, and verifies process start, terminal and tmux server
identity around capture. It never attaches, selects, resizes or types into a pane.
Only text and supported ANSI colors are rendered, with no clickable terminal
links, clipboard escape handlers or terminal input connection. Private screen
contents travel through the authenticated service call, never broadcast events.

## Verification boundary

Isolated browser fixtures exercise actual components with synthetic sources:
normal and missing quota, reset and stale readings, retained read failures,
project scope, Usage & history without account status, keyboard navigation and
390-pixel windows at 160% UI scale. These checks do not establish that every
installed CLI version produces every field. Missing or unfamiliar records remain
visible as unknown data or source diagnostics.

Terminal previews use the existing inbox background scan’s trusted mapping, which must be less than 15 seconds old. A cold, stale or busy mapping shows an unavailable state until that scan catches up; hovering or opening Overview never initiates extra discovery scans.

## Shared Codex daemon discovery

Recent Codex versions can host several conversations in a shared daemon. Process
and directory matching alone cannot identify the active root conversation when
older conversations or subagents share that process. Hivemind reads bounded
metadata from the existing local daemon, verifies its process and socket peer,
and includes explicitly active user conversations. It does not start, resume or
subscribe to a conversation. Independently identified Claude/Copilot terminals
retain their existing mappings.

The current protocol does not reliably associate idle loaded conversations with
an open terminal. Daemon-discovered sessions therefore have no inferred pane;
Open session remains available. In Overview's List layout, conversations without
a verified pane appear in a compact **Conversation activity** section with
expandable activity details. Physical terminals receive the same readable card
layout as mapped sessions. Overview and the Terminals sidebar preview show
Codex's physical workspace panes,
identified by process start and TTY. These captures need no conversation ID.
Each screen has its own Open terminal action; multiple terminals in one project
remain separate. Hivemind does not label one as a particular conversation using
its launch arguments, directory or most recent transcript: those can remain
unchanged while the TUI switches threads. A failed daemon read retains labelled stale
records and a retry action without hiding independently discovered agents.

Unlinked screens currently cover the app's own tmux workspace. A failed workspace
read retains labelled prior screens and pauses new captures until discovery
recovers. Reused process IDs, changed panes and stale targets are refused.

## Sidebar wire and navigation

**Settings → Sidebar → Sidebar theme** provides a visual picker for Glass Leaves
(the default), Orion Dark, Aurora Flow, Circuit Motion, Hive Spine, Hive Wall,
Living Spine, Obsidian Iris, Hive Vault, Tidal Glass and Night Scale. Presets
change the sidebar frame, panels, selection treatment and decorative artwork.
Living Spine, Obsidian Iris, Hive Vault, Tidal Glass and Night Scale also
respond to hover, focus and selection.

Each preset has its own frame and surfaces, not just an accent change. Orion
keeps a nearly black surface with an angular cyan frame and a diagonal band of
lit hexagons. Aurora uses fine blue-violet strands. Circuit Motion plays slow
cyan pulses along routed traces while the sidebar is visible and motion is
allowed, and shows a still frame otherwise. The optional themes use detailed
raster artwork; Glass Leaves keeps its own artwork and cable. Artwork fills the
navigation surface, adapts to the available height and recedes when the window
is too short, so controls retain their space. Agent usage meters keep their
cyan reading colour independently of decorative accents.

**Accent colour** can follow the theme or use Ice, Cyan, Gold, Violet or Green.
**Glow strength** offers Subtle, Balanced and Vivid. These preferences save
independently, apply immediately and can each be reset. A value set in
`config.toml` remains locked in the UI. A theme an older version saved but this
version no longer offers is ignored: from Settings the sidebar returns to Glass
Leaves, and from `config.toml` Settings also lists it as a problem to fix.
Provider logos and attention colours retain their meaning; terminal and
workspace appearance are separate.
Artwork yields its space in short windows. Workspace atmosphere and Reduce
motion apply to every preset. The icon rail inherits the palette and selection
style; its expanded sidebar shows the full artwork.

The glass leaves are connected by a shaded cable with a rounded jacket
and a fine inner conductor. Its ends taper into the leaf stems, sharing their
geometry as the sidebar resizes. Slow, staggered lights follow the existing
veins and junction dots, masked to the original artwork. A brief spark appears
at the divider beneath Overview. Navigation moves a short signal along the
cable without delaying the selected view; the selection marker follows it.

**Settings → Sidebar → Menu selection effect** offers **Selection light** (default)
and **Selection light and Matrix**. Glass Leaves also pulses its cable.
Matrix releases staggered trails around the
selection for 1.4 seconds. Characters drift above and below the row with soft
fades, without a rectangular backdrop or row clipping. They dim near labels and
icons to preserve readability. Choosing Matrix previews it immediately. It also
works in the icon rail and short windows where artwork has collapsed.
Both effects stop with Still artwork, Off, reduced motion,
a hidden window or an offscreen sidebar. Short windows spend decorative space
before reducing room for menu items.

Click a terminal snapshot to open its exact terminal, in Overview or the sidebar
preview. Enter and Space do the same when the snapshot has keyboard focus.
Dragging to select output and scrolling remain inspection gestures. The running
version at the bottom of the sidebar opens the build and update panel.

The Knowledge sidebar preview uses a compact document list instead of a miniature
vault animation. It shows recently changed notes with titles, descriptions and
types, plus direct links to Memories, Instructions, Skills and Prompts. Opening a
note uses its exact vault path. Failed reads remain visible; hovering never loads
the graph or writes to the vault.
