---
name: git-integrate-release
description: Reconcile work from multiple Git branches and worktrees, verify the combined result, publish an authorized release, and clean up accounted-for development branches. Use when collecting parallel agent work or finishing a repository-wide release.
---

# Integrate parallel work and release

Keep a concrete integration record: source branch, original tip, worktree, dirty
files, destination commit, verification and cleanup disposition. A clean checkout
does not establish that its agent has finished. Preserve the user's target branch,
release process and authorization; a request to inspect or integrate does not by
itself authorize publishing or deleting branches. Carry existing authorization
forward without asking for it again.

## Account for every source

Run `python3 scripts/inventory.py /path/to/repo --target main` from this skill's
directory, or use the equivalent Git reads. The helper is read-only, includes
registered worktrees, local branches, remote refs and stashes, and reports failed
reads explicitly. Adapt the target to the repository; do not assume main exists.

- Fetch the intended remote when permitted, then compare its target tip with the
  local target. Preserve local commits ahead of upstream.
- Inspect untracked work as well as commits. Distinguish source/design artifacts
  from generated builds, dependency directories, credentials and local config;
  “everything” does not mean blindly adding ignored files.
- Coordinate active writers before integrating their latest tip or removing their
  worktree. Check for additional clones when the user mentions agents outside the
  registered worktrees. Never treat an inaccessible worktree as clean.
- Checkpoint authorized changes before merges. Preserve signing and hooks. If the
  configured signing key is unavailable, report that blocker; do not disable it.

## Integrate without losing newer work

Choose a checkout that will survive cleanup. Merge independently completed work in
dependency order; resolve overlapping behavior using both implementations and
their tests. Do not reset a user's checkout or force-push the target to simplify
history. Preserve all original tips in the integration record until publication.

Cherry-picked or copied work can look unmerged. Use `git range-diff`, tree/path
comparisons and tests to establish what was incorporated. Patch identity is useful
evidence, but differing context or later fixes need inspection. Only after proving
that a source is already incorporated may an `ours` strategy merge record its
history without replaying obsolete code. Explain that accounting explicitly.
Never use that strategy to resolve an unknown conflict or to make cleanup easy.

Recheck branch tips and dirty worktrees before finalizing: parallel agents may have
added work after the first inventory. A changed tip invalidates earlier accounting.

## Verify and publish the actual combined commit

Read the repository's test/build/release instructions. Test the integration, not
only the source branches. Use isolated homes, configuration, sockets and fixtures
where tests could reach real sessions, infrastructure or credentials. Preserve
customized behavior and run relevant end-to-end paths after conflict resolution.

For an authorized release:

- Determine the next version from existing tags and project policy. Check for a
  collision immediately before tagging. Do not move a published tag.
- Push the reviewed target with an ordinary push, then verify CI for that exact
  commit, including platform builds. Resolve failures before tagging a release.
- Use the existing release workflow. Distinguish pushing a tag, a running build,
  and a published release. Verify the release's target, expected assets and
  checksums; do not report publication merely because a command was accepted.
- If a tag event does not start a job, inspect runs before using an existing manual
  dispatch. Avoid duplicate publication attempts or clobbering a release to retry.
- Report what shipped and what remains a proposal or known limitation. Do not
  automatically close issues whose acceptance criteria remain unfinished.

## Clean up only after verification and authorization

Re-read each candidate worktree's status, branch tip and ignored files. A worktree
may contain untracked source even if its branch is fully merged. Preserve that
source in the integration first and verify content identity. Retain private local
configuration outside the worktree if removing it would lose user settings.

Use normal `git worktree remove` and `git branch -d` for clean, accounted-for work.
Do not use forced deletion, `git clean`, or broad recursive removal as a shortcut.
If a worktree has preserved untracked files, commit them on its source branch and
integrate that commit before ordinary removal. Leave active or uncertain worktrees
in place and explain why. Remote branch deletion is a separate scope decision.

For stale registrations, inspect `git worktree prune --dry-run --verbose` and verify
that their directories do not contain unaccounted work before pruning. Keep the
primary checkout, active branches, release tags and any branch with unique work.
Conclude with the published version and the exact cleanup outcome, including any
retained items and the reason.
