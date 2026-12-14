# Required checks before task integration

Open a task in Work → Tasks or Review, then choose **Checks**. Hivemind
shows the required command before you run it. **Run checks** executes it in the
existing task worktree; **Cancel checks** stops its process group. Browsing a task,
reading evidence and refreshing Workspace do not run commands. Tests can change
files and run programs with your current user permissions, just as in a terminal.

The default command is `make test`. Set a repository override in your personal
`config.toml`, using the main repository's absolute path:

```toml
[checks]
"/home/me/repo/example" = "go test ./..."
```

**Edit check configuration** opens that file through your configured editor.
Hivemind reads it without rewriting comments or other preferences. A blank command
or invalid configuration blocks checks and integration; it does not disable the
gate. The CLI uses the same configuration and task store:

```sh
hive task check TASK_ID
hive task checks TASK_ID --json
```

`check` explicitly executes the command and returns failure for a failed,
cancelled or stale result. Ctrl C cancels it. `checks` only reads evidence.

## What a passing record proves

Each run records its exact command, worktree, task commit, current base commit,
index and tracked/untracked file fingerprint, timestamps, exit status and combined
output. Output is limited to 256 KiB and marked when truncated. Runs time out after
30 minutes. Records remain under the Hivemind data directory's `checks/TASK_ID/`,
including after the task is merged or discarded. The newest 20 records are kept
per task; older records are removed as new runs are recorded. Reads reject oversized
or damaged records. Run ordering is monotonic even if the wall clock moves backward. A process interrupted before
recording completion is shown as interrupted after restart, never as a pass.

A zero exit status counts as passed only if the final repository snapshot matches
the initial one. Editing a file, staging changes, adding an untracked file, changing
the task commit, advancing the base or changing the configured command invalidates
an earlier pass. A later failure does not fall back to an older passing run. The
UI says which command and exit status were recorded; agent claims and review
opinions do not establish passing checks.

The backend and CLI both refuse integration without a current passing record.
The app also refuses checks or integration while the task's observed agent is
working or waiting for permission. A per-task process lock keeps check, merge and
discard operations from overlapping. A repository lock also serializes task merges
sharing the same destination, and task state and Git facts are reread under those locks. Existing protections for uncommitted task
changes, dirty destination checkouts, unexpected branches, in-progress Git
operations and merge conflicts remain in place. The merge scan runs separately
before integration; passing checks do not bypass scan findings. The scanner examines added lines from
the actual merge base to the exact task commit. Built-in rules can be supplemented
with personal `[merge_scan.patterns]` name-to-regex entries. It blocks on findings,
invalid configuration, binary/special files or incomplete reads, including its
8 MiB patch, 1,024-file and 200-finding limits. Errors identify file, line and rule
only; they never echo matched secret text.

Before merging, Hivemind checks whether incoming changes could replace local
files in the destination, including files that Git ignores. Move any conflicting
local work aside and retry. Files added by other processes during the merge
can still change the outcome.

If the task worktree still contains untracked or ignored files after a merge,
Hivemind keeps the worktree and branch. This includes generated build output.
Check the task note or run `hive task list`. Copy anything you want to keep
before using the separate discard review to remove the remaining files.

Git can hide edits on paths marked `assume-unchanged` or `skip-worktree`.
Hivemind stops an incomplete task review when it sees these flags. Absent
sparse checkout files are allowed. Back up your edits and review the flags
in the task worktree with `git ls-files -v` before retrying. If a flag
appears during integration, Hivemind keeps the worktree for review.

Discard reviews include the Linux file identity and change time of ignored
files. If an ignored path exceeds 100,000 entries, move the directory out
of the worktree before reviewing again. Stop other writers before discard.

## Boundaries

The fingerprint covers Git's index and tracked/nonignored untracked file bytes,
permissions and symlink targets. It does not follow symlinks outside the worktree,
and refuses submodules or special files it cannot verify. Fingerprinting is bounded
at 256 MiB of files and a 256 KiB index/listing. Ignored build outputs, dependency
caches, external services and the execution environment are not fingerprinted.
This is recorded command evidence, not a guarantee that a test suite covers every
behavior. Repository Git reads disable executable helpers and read file bytes
directly, so browsing does not execute an agent-written filter or fsmonitor hook.
Git environment redirects are removed. Anchored, nonblocking, nofollow file reads
verify file identity, type, size and modification time before and after hashing; a
replacement, changing file or exceeded byte limit makes verification unavailable.

Pre-merge checks run on the task worktree. The base revision is pinned as evidence;
tests are not automatically rerun after integration. Explicit integrated-commit
retests are described below. Publication and release tracking remain separate. External
programs are not locked out of editing a repository; stop writers before checking
or merging. Hivemind revalidates the snapshot during merge preflight.

## Retained integration and explicit retest

Before merging, Hivemind writes a private integration journal and retains the
destination's previous commit and final task commit under
`refs/hivemind/checkpoints/TASK_ID/ATTEMPT/`. After a successful merge it records
the exact resulting commit and retains a `/result` ref before removing the task
worktree or branch. These local refs are checkpoints for manual recovery; they
are not pushed automatically. Hivemind never resets your branch to roll back
later work. The journal lives under `checks/TASK_ID/integration/journal.json`.

The task's **Local integration** panel distinguishes integration from validation.
**Retest integrated commit** explicitly runs the configured command in a temporary
local clone checked out at the recorded result. Your destination checkout's
tracked, untracked and dirty files are left in place. A pass proves the committed
result against that command, not your later working-directory edits. The result
becomes stale if the destination branch advances, the checked files change, or
the configured command changes. Output, timeout and cancellation use the same
bounds as pre-merge checks. Preparing the clone disables inherited Git hooks,
templates and global configuration; executing the chosen command remains an
explicit operation with your user's permissions.

If the app stops after Git integrates but before task metadata is saved, the
panel can offer **Recover integration record** only when the journal and current
Git graph prove the exact result. Fast-forward recovery requires the prior
destination to be an ancestor of the task commit. Merge-commit recovery requires
the recorded destination and task as its two parents. Recovery preserves any remaining task
worktree and branch and does not claim a passing retest. An ambiguous externally
moved destination stays unresolved for manual review. Checkpoints survive errors.
Older merged tasks without a journal show historical proof as unavailable.

## Testing

Isolated Go tests cover missing/stale evidence, configured-command changes, dirty
and staged changes, new files, moved base, edits during a check, failing exit status,
cancellation, concurrent operations, persisted/interrupted records, bounded output,
hostile Git helper configuration and existing merge safety behavior. Only temporary
Git repositories and shell fixtures are used.

`frontend/scripts/task-checks.browser.mjs` mounts actual TaskDetail and TaskChecks
components with fake RPC. It exercises missing evidence, explicit keyboard run,
pass, stale state, failed exit, cancellation, disabled merge and narrow 600px / 160%
rendering. No user agent, live tmux or real repository
check is started by that browser fixture.

Integration tests add exact fast-forward and merge-commit checkpoints, interrupted
recovery, refusal after a divergent external reset, dirty destination preservation,
failed/mutating/cancelled retests, destination changes, interrupted evidence and
hook isolation. `frontend/scripts/task-integration.browser.mjs` mounts the actual
merged TaskDetail and exercises explicit keyboard retesting, failure/cancellation,
recovery, read failure, legacy records and 390px layouts at 160% text. Its RPCs are
synthetic; no user repository is merged or checked by the browser fixture.
