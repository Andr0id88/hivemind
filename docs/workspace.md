# Work and merged navigation

Work brings tasks, issues, reviews, teams and tools together. Its Tasks landing
combines current tasks, held and released queue entries, failed work, requests
for input and recorded local integrations in one searchable list. The selected
task stays open beside the list, or below it on narrow windows. Choose a project in the header or with **Leader D**; requests
from other projects remain discoverable through the cross-project attention
link. Recorded task worktrees count toward their repository's live agents.

| Destination | Capabilities |
| --- | --- |
| Work → Tasks | Scoped task and queue records, attention, search and filters, start task, queue/pause/concurrency, durable inspector with diffs/checks/reviews/checkpoints/history, explicit resume, merge/discard and integration records |
| Work → Issues | GitHub search, filters, creation, issue details and linked local tasks |
| Work → Review | Team reports and task changes for deliberate inspection |
| Work → Teams | Team roles, reports, sessions and pane actions |
| Work → Tools | Single read-only runs, routing, history, cancellation, pipelines and council |
| Knowledge → Memories | Browse linked vault notes, graph, maintenance, project folders and learning from sessions |
| Knowledge → Instructions / Skills / Prompts | Edit instructions, skills and shared configuration; inspect discovery, synchronization and related integrations |

Overview contains Live and Usage & history: current sessions and attention,
account capacity, data-source diagnostics and analytics charts.
Sessions contains Conversations and All activity, preserving global command
search and links from recorded actions to their conversation timeline.
Knowledge contains Memories, Instructions, Skills and Prompts, with the library
editors, revision checks, source management and advanced tools.
Terminals holds the actual running sessions. Navigation does not
move files or alter canonical instruction sources or synchronization behavior.

## Evidence and actions

A finished agent turn, stopped process or available review is a reason to
inspect work, not a passing check. The work list explicitly marks checks unknown
where it has no verification record. A task recorded as merged is **integrated
locally**; this does not imply destination checks, pushed commits or a published
release. These states remain distinct in the UI. Open task details to inspect
the actual diff, recorded review output and [required command evidence](task-checks.md).
Only a current recorded pass gives the Checks passed state; an agent or board
review finishing does not. Missing, failed or stale checks block backend integration.

Opening a waiting agent does not approve its request. Open terminal uses a
unique-pane lookup and fails visibly if it cannot identify a live
pane. Resuming stopped work is a separate explicit task action. Browsing
Work or Tools starts no agent.

The Work landing uses the task, queue and inbox reads. It refreshes while
visible and retains previously read records with an error if a later read
fails. An initial failure is unavailable information, not an empty workspace.
Selected work, its inspector section, search filters and a new-task draft survive
Work section changes. Hidden work suspends its task/queue reads and releases
its local keyboard commands while Tools is open. The issue-control,
checks, checkpoint and publication mechanisms remain authoritative.

New task opens a focused editor. Closing it retains the draft within this
Work visit. If task creation succeeds but the CLI launch fails, Retry start
launches the same task rather than creating another worktree. Queue controls are
explicit and global across projects; the project filter only changes what is
shown. Running the queue never releases held issue entries implicitly.

Use `j`/`k` to move through records and `l` to enter the selected inspector.
Escape closes the inspector and restores the selected row. Enter reopens it.
`[`/`]` move between the five Work sections; Tools keeps its own arrow-key
tab navigation. Search and editable controls retain normal typing. The primary
project selector uses the shared project scope, including deep links that
switch to a task's repository.

## Issues, Review, Teams and Tools

Issues separates its GitHub search from local work counts. The counts cover all
recorded issue work in the selected scope, regardless of the current search.
Selecting issue checkboxes reveals the batch review bar; selection itself starts
nothing. List/Board, saved view options, local drafts, label imports and the
reviewed launch workflow are available.

Review puts task changes and their inspector first, followed by unread team
reports. It does not display the ordinary Work filters, since its list already
contains tasks awaiting a decision. Inspect the diff, checks and independent
findings before choosing an integration action.

Teams provides goal/project/specialist search and an unread-report filter. Roster
cards show saved roles, unread reports and member panes still present on the
recorded tmux server. The inspector separates specialists from reports and
handoffs. Use `j`/`k` through teams, `l` to enter the inspector and Escape to close
it and return focus. Report acknowledgments still use the exact opened version.

Tools keeps Single run, Pipelines and Council together. Each mode separates its
preparation form from history and output. Pipeline role cards show the order of
responsibilities; Council shows independent respondents and the synthesis agent.
Drafts and repository fields survive switching modes and Work sections in
the current window. Hidden modes stop polling. These are in-memory drafts, not
restart recovery. Runs keep their read-only restrictions and quota
costs; a pipeline implementation handoff still opens an interactive terminal.

## Memory overview and agent previews

Knowledge's Memories landing shows the memory graph using the vault's
real notes and links. Home, Notes, Health, Agent context and Learning stay above the content. The
bounded Home map has its full interactive controls; click or Tab into it before
wheel zoom takes over. **Expand map** enlarges the same graph without resetting
the camera. Escape returns to the page and restores focus. Its animation respects
reduced motion and Still/Off atmosphere settings, and pauses while hidden. Learning now, Memory health and Recently learned
provide direct actions beside it. Recently learned uses recorded saved learning,
excludes undone or already-present entries, and links back to the source session.
Failed reads remain unavailable rather than appearing healthy or empty.

Hover or keyboard-focus a sidebar agent for a compact usage preview. Click or
press Enter on the row for full details; Escape dismisses the preview. The Agents
heading previews each provider's primary limit separately and opens Usage &
history. Different provider limits are never added together. Reset and stale
observations are labelled explicitly; a reset does not imply zero usage.

## View IDs and aliases

The `hive` view ID means Work, opened by `go.hive` (`g h`). `go.tasks` (`g w`)
and `go.board` (`g b`) also open Work, and the startup destinations `tasks` and
`board` work too. Issue, team and tool commands open the matching Work section. Custom
bindings continue to override defaults.

Knowledge uses the `brain` ID and `go.brain` (`g m`) for Memories. The
`config` destination and `go.config` (`g c`) open Instructions; specific
config commands choose their tools. Sessions uses `sessions`, while
`commands` opens All activity. Overview uses `overview`; `analytics` opens
Usage & history. The palette keeps these alias names searchable.

When a saved sidebar order names both IDs of a hub, the first position
becomes its single entry. A hub is visible if either of its IDs is
visible. The Settings checkbox manages both IDs together. Hand-written
`views.hidden` must include both `overview`/`analytics`, `sessions`/`commands`,
`brain`/`config`, or `hive`/`tasks` to hide that hub. Configuration files are never
rewritten for this, and alias startup destinations open their corresponding
section. `workTab=overview` and `attention` open the Work landing; `tasks` remains its stable internal ID.

## Testing

Pure-state tests cover task/queue deduplication, project boundaries, honest
state labels and navigation aliases. Isolated browser fixtures exercise the
actual rendered application with synthetic task, session and service replies,
including keyboard navigation, refresh failures and narrow large-text layouts.
They do not cover live provider execution, real terminal attachment, native
WebKit rendering or GitHub publication.
