# GitHub issues in Workspace

Open **Work → Issues**, or choose **Open GitHub issue board** in the command palette.
Use **J/K** to move through cards, **Enter** to open one, **N** to create an issue,
and **R** to refresh. **/** focuses search; Enter submits the query to GitHub.
The issue popup supports **F** fullscreen, **J/K** scrolling and **Q/Esc** to close.
Shortcuts can be changed through the existing key bindings.

## Repositories and login

With **All projects**, the board discovers GitHub repositories from running
agents, previously assigned open issue tasks and saved local drafts. **Ctrl Space → D** selects a
specific project, including one without a running agent. Child directories and
agent worktrees resolve to their original checkout. Repositories with the same
GitHub origin share one board; a new issue task starts from the original
checkout's current branch, not another agent's worktree branch.

This first version supports **github.com** origins over HTTPS or SSH and uses
the installed GitHub CLI (`gh`) and its existing login. If necessary, run
`gh auth login` in your terminal. Hivemind does not store a second token. The
remote is checked again before creating an issue or assigning work; a changed
repository requires refreshing the board.

Issue reads happen on opening the tab, changing project or issue state, submitting
a search, or refreshing. There is no background GitHub polling. A board loads at most 12
repositories using three concurrent requests; each returns up to 100
matching issues. Visible notices explain these limits. Narrow the project or
search when needed. This is an issue board, not a GitHub Projects/PR client;
GitLab and Enterprise hosts are not supported yet.

## Create and assign

**New issue** opens a form with the destination repository, title and description.
**Create issue on GitHub** (or Ctrl Enter) publishes it. Cancelling leaves the
remote unchanged. If a network failure makes creation uncertain, refresh before
submitting again to avoid a duplicate issue.

Open an issue and edit its **Scope**, **Acceptance criteria** and **Completion
checks**. Choose the agent and an optional model from that provider's catalog.
**Review launch** reads the issue again and shows the complete prompt, issue
identity, provider, model request, base branch and observed base commit. This
preview creates no queue entry, worktree or agent. It expires after 15 minutes;
changing any input cancels it. **Cancel launch review** returns to editing.

An observed configured model is resolved to an explicit model for this launch.
When no configured model can be observed, the review labels the provider default
as unknown until launch. Profiles, login-shell overrides and provider routing can
still affect the actual model. Codex reasoning can be selected from the exact model’s locally cached advertised
choices. An explicit effort pins the model and is reviewed, stored and checked
again at confirmation and launch. The cache is capability metadata, not proof
of account availability. Missing or changed metadata blocks an explicit choice;
provider configured reasoning remains available. Other providers keep their
configured reasoning because no per-issue override is implemented for them.

For Codex, reuse **Use configured defaults**, **Automatic review**, or **Ask me**.
The review shows the requested flags and locally inspected guardrails, without
claiming the complete effective host policy. The chosen mode is stored with the
queue and task; a later Hivemind default change does not alter it. A fingerprint
includes the inspected configuration contents, including profile details that
cannot be fully resolved in the display. Confirmation, dispatch and stopped-task
retry refuse if this inspected configuration changes. Codex still evaluates its
actual worktree, administrator, account and host restrictions when launched.
Other providers keep their native permission settings; there is no invented
shared approval switch.

**Queue issue** and **Start** confirm a server-owned review token. The server
rechecks the issue, origin, base commit and known permission configuration before
saving the reviewed prompt. Expired, consumed or stale reviews require a new
review; they cannot silently launch updated text. Tokens are local to this app
process and disappear on restart. Saved queue entries and task settings remain
durable.

**Start [agent] on #[number]** creates an isolated task branch/worktree and starts
that agent in a new tmux window, subject to the queue's concurrency limit and
prerequisites. **Queue issue** saves a held entry without starting anything or
enabling automatic dispatch. Issue text is checked against the version reviewed
in the popup before saving. A changed issue requires refreshing and reviewing it.
The held brief remains a snapshot; later GitHub edits never replace it silently.

**Import issues by label** finds open issues in one repository. Each **Review and
queue** action opens that issue's full brief form. This is reviewed, per-issue
import, not unattended label synchronization. Result limits are visible.

The observed base commit is checked when the review is confirmed. The reviewed
base branch is then saved with the queue entry and checked again at launch.
Switching branches stops preparation with a visible error. Held tasks use the
latest committed code from that branch at dispatch, including integrated
prerequisites; the review labels this explicitly. Uncommitted edits stay excluded.
The exact base commit, agent, optional model, issue URL and queue identity persist
on the task. Existing agents are not sent another prompt, and local assignment
does not change GitHub's human assignee field.

## Queue, dependencies and recovery

Open **Work → Tasks** to inspect held entries, edit prerequisites, **Start
this item**, or **Release to queue**. Releasing keeps a paused queue paused.
Starting the queue dispatches only released entries. Immediate starts and queue
dispatch share the configured limit; workers, active reviews and unresolved
launch reservations each occupy a slot. Unrelated terminal sessions are outside
this queue limit.

A prerequisite must be locally integrated before dependent work may start.
Passing task checks alone is insufficient. Missing, failed and discarded
prerequisites stay visible and block dispatch; dependency cycles are rejected.

An issue may have one active local queue/task record at a time. Preparation
failure before a task exists offers **Retry preparation** and keeps the reviewed
brief. If a task exists but its agent did not open, **Retry starting…** resumes
that task instead of creating another branch. On restart, an interrupted worker
start is reconciled using its exact persisted queue identity. Read failures or
unknown outcomes retain the slot rather than guessing that no agent started.

An interrupted review offers **Attach saved review** after inspecting the exact
saved run. **Inspect unstarted attempt** checks a durable attempt marker, saved
review records and runtime records. It releases a reservation only when these
prove the new attempt never entered launch, or recorded a failure before a run
was created. This does not launch a review or supply passing check evidence.
Legacy missing metadata, a crash during launch, corrupt history or a possibly
active run remain unknown and held. Inspect the corresponding run in **Tools**;
there is no automatic duplicate review or unsafe force-clear action.

Current required task checks must pass for the exact task/base/code and command
before the queue displays **checks passed** or permits integration. A failed
refresh demotes previously ready work until its evidence can be read again.
Review output, including failed review notices, is separate from check evidence.
See [task checks](task-checks.md) for merge guards and destination verification.

## Status and review

- **Open:** a GitHub issue with no active local task.
- **Assigned:** a task whose agent is working, pending or ready for a prompt.
- **Needs attention:** input is requested, an agent is idle/stopped, or a local
  merge still needs follow-up on GitHub. This is not an automatic approval.
- **Closed:** GitHub says the issue is closed.

Merging locally does not close, comment on or change the GitHub issue. Opening
and searching boards never launches agents or changes issues. Issue descriptions
use the same safe Markdown renderer as document previews: embedded HTML and
remote images are not executed or loaded in the app.

## Draft with an agent

In **New issue**, choose **Draft with an agent**, describe the bug or idea and
choose an installed agent. **Start drafting** runs it through Hivemind's existing
read-only runner and uses that agent's quota. The current title and description
are included as context. The agent proposes a title, Markdown description and
testable acceptance criteria; it cannot publish through this workflow.

The result appears in the **Draft inbox**. Open **Review draft**, edit it, then
explicitly **Create issue on GitHub**. Drafts survive leaving the view and app
restarts; their results never overwrite an open editor. Stop an active draft
with **Stop drafting**. If generation fails or returns malformed output, the
brief and available output remain accessible for manual recovery. A run
interrupted by an app shutdown is shown as failed rather than restarted
silently. Successful publication removes its local draft.

An ordinary agent session can prepare the same handoff. Ask the agent to write
an issue description to a Markdown file, then run:

```sh
hive issue draft --repo /path/to/project \
  --title 'Restore keyboard focus after closing a preview' \
  --body-file /tmp/issue.md
```

Use `--body-file -` to read stdin, or `--json` for a structured receipt. This
command saves a local draft only; it neither needs `gh` nor launches another
agent or publishes anything. The board includes repositories with saved drafts,
even without a running agent. Drafts refresh locally while this tab is visible;
press **R** to refresh repository boards too. Creating the actual issue still
requires your GitHub CLI login.


## Selected batches

Use the checkbox beside each issue to select up to 20 loaded open issues, then
**Review selected issues**. Review every issue’s scope, acceptance criteria,
checks, provider, model, reasoning and permission settings independently. Each
**Add reviewed launch to batch** retains the same immutable review token used by
a single launch. The final review lists every prompt before **Queue reviewed
batch** saves held work. It never starts or releases the global queue.

Confirmation returns a result for every issue. A changed issue, expired review,
duplicate task or changed configuration can fail while other entries succeed.
Successful entries remain held across app restarts. Reopen failed issues to
review them again; consumed tokens cannot duplicate completed queue actions.
Cancelling before confirmation saves no queue work. Unsaved review tokens expire
or disappear on app restart, while previously queued entries remain durable.

## Guidance, completion and reassignment

Task detail’s **Guidance and history** tab stores local user guidance,
cancellation requests and completion summaries. Records are append-only and
include the provider and time. Save does not send keystrokes, submit an approval,
stop an agent, or create passing check evidence. **Copy text** and **Open task
terminal** provide the explicit native-provider path to review and submit guidance
or use its stop controls. A cancellation request records intent; verify the
agent stopped in the terminal. The existing reviewed **Discard** action remains
separate because it deletes the task worktree and branch.

For a stopped task, **Review launch / reassign** reviews the full next prompt,
provider, model, optional Codex reasoning and current permission configuration.
Close its worktree terminals first. Confirmation consumes an expiring opaque
token, rechecks known sessions, terminal reads, task metadata, actual Git
repository identity, branch, HEAD, integration base and inspected policy, and
saves the choices without launching. **Resume** and failed-launch retry send only
the task identity. The server reads its current saved choices while holding the
same launch guard and refuses known worktree sessions before starting the prompt
in the retained worktree; the frontend then attaches that workspace. This starts the task’s next reviewed prompt; it does
not convert a provider’s conversation history or promise native conversation
resume semantics. The old and new providers and complete reviewed prompt/model/
reasoning/policy identity remain in local history. Re-review after policy changes
replaces the task’s saved launch review, preserving its branch and earlier records.

Task launch and checkpoint actions share an in-process guard. Known panes, managed
terminals and sessions in the worktree block changes; failed terminal reads are
errors, not an empty result. A narrowly verified absent dedicated tmux socket or
session is allowed. External writers and manual commands outside Hivemind remain
outside this process guard, so stop those before changing task files.

## Scoped local counts

The issue toolbar counts queued, running (including starting agents), input-requested, review, integrated
and stopped work across the selected local project, independently of GitHub’s
search and 100-result limit. Issue URLs are canonicalized and each issue counts
once, with active work preferred over historical attempts. A newer discarded
attempt does not make an older merged attempt look current. Held entries without
a task count as queued. Missing task associations or unreadable local stores
produce an explicit error instead of reassuring zero counts. These are local
work counts, not the number of all remote GitHub issues or PRs.

## Codex reasoning source and limits

The installed Codex CLI’s repeatable `-c key=value` option supplies an explicit
`model_reasoning_effort` together with `--model`. Hivemind reads the model’s exact
`supported_reasoning_levels` from its bounded local `models_cache.json`, validates
that requested effort again before launch, and keeps the provider setting when
no override was chosen. The cache fetch time is displayed. It does not contact a
provider or infer a universal list of efforts. Since overriding model or effort
can bypass the corresponding `[models.new_thread]` defaults, an explicit effort
always pins the reviewed model as well.

See the official [Codex configuration reference](https://learn.chatgpt.com/docs/config-file/config-reference)
and [model capability protocol](https://learn.chatgpt.com/docs/app-server).
The actual provider may still reject a cached advertised effort based on account,
model routing or a later CLI change; its terminal error remains visible. Explicit
effort is supported for reviewed task prompt launches. The separate generic
provider conversation-resume request rejects an explicit effort rather than
silently dropping it.

Conflicts continue to use the task terminal and Git. No universal provider stop,
turn boundary or conversation rewind is inferred by the control center. Publishing
and existing-PR text changes are separate reviewed actions documented in
[issue publication](issue-publication.md).
