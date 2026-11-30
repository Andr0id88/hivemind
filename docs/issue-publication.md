# Reviewed issue publication

An issue-linked task has a GitHub publication panel. Opening the task reads its local publication history only. Choose an action and review its repository, issue, task/base branches, exact commit and text. Confirmation consumes a server-created preview token, expires after 15 minutes, and rechecks local and remote evidence before writing.

- **Push task branch:** active tasks only, committed files and current independently recorded checks required. Pushes the reviewed SHA to that task branch without force. It never pushes the integrated base or configures an upstream. Raw working-file comparison does not invoke clean filters; repositories requiring transformed checkout content can be conservatively reported as dirty.
- **Create draft PR:** first push the exact reviewed commit. An existing PR is reused with explicit confirmation; its title and body are not changed. Creating a PR returns a receipt only when the response confirms its draft status and reviewed head commit.
- **Post issue comment:** review the full text, including a tracking marker used for recovery. A marker alone is not sufficient: reconciliation requires the full reviewed body hash.
- **Close issue:** only locally integrated tasks with recorded final task and integration SHAs qualify. Read-only GitHub comparison must confirm both commits in the remote base. Legacy tasks without this evidence cannot close an issue. This proves the observed remote state; a later force push can change remote history.

These are separate user actions. A worker saying it is done, a passing check, local merge, queue transition or review result cannot publish or close anything. Before local integration, publish the task branch and draft PR if desired. After integration Hivemind does not implicitly push the base; use the repository's normal reviewed integration process. Closing an issue is optional and does not assert that a PR was merged.

## Authentication and transport

GitHub reads and API writes use the existing `gh` authentication for github.com. Only conventional HTTPS or `git` SSH origin identities are accepted. Embedded HTTPS credentials, other SSH usernames, custom ports, multiple push URLs and mismatched repositories are rejected. The preview always shows the canonical HTTPS destination.

Read-only ref checks use the GitHub API, not `git ls-remote`. An explicit push uses a private temporary bare repository reading the task's existing object database, with an application-controlled `gh auth git-credential` helper. Task hooks, SSH commands, credential helpers, global configuration, URL rewrites and HTTP redirects cannot change that push destination. Git overrides inherited in the environment are removed. Original task objects are not changed by constructing this transport. No native `gh` or GitHub write is exercised in automated fixtures.

## Interrupted requests and local history

A private, fsynced operation record is written before any remote mutation. If the request fails or the application stops before recording its result, the outcome stays **unknown**, including across restarts. **Check remote status** is read-only. It can confirm the exact reviewed push ancestry, PR head, comment body or issue integration evidence. It cannot blindly repeat the write. An absent remote result is not proof that the original request failed: inspect GitHub manually if status remains unresolved. Unknown attempts block another preview of the same action for that task.

Records live under `publications/` in Hivemind's data directory (normally `$XDG_DATA_HOME/hivemind`, or `~/.local/share/hivemind`). Files are private JSON, mode 0600, with their directory mode 0700. They contain reviewed text and repository metadata; treat them as local private data, not public bug attachments. No authentication tokens are intentionally recorded.

The journal has a 1,000-record safety limit; the visible error gives its exact local directory. To archive, close Hivemind, copy the directory to a private local backup preserving permissions, then move only **confirmed** records or expired, never-attempted **preview** records out of the live directory. Keep every **pending** or **unknown** record: removing them discards duplicate-prevention evidence. Reopen Hivemind and refresh publication history. Corrupt or unreadable records remain visible errors and are never treated as empty history.

## Testing

Go fixtures use temporary repositories/homes and fake remote writes. They cover durable intent, crash/timeout reconciliation, stale commits and checks, exact PR/comment proof, integration requirements, hostile Git configuration, destination validation, environment cleanup and actual subprocess output bounds. The rendered Svelte fixture uses synthetic RPCs and checks keyboard review/focus, existing-PR wording, unknown-result recovery, read errors and narrow layouts at 160% scale. These tests do not prove real GitHub credentials or account permissions.


An explicit **Update PR text** action reviews the current and proposed title and
body of the existing open PR for the exact task commit. It requires the same
current checks as draft creation. The immutable preview retains the PR number,
head, text and updated timestamp; changed observations invalidate the review.
The transport reads again immediately before sending only title and body to the
specific PR endpoint. GitHub's [update API](https://docs.github.com/en/rest/pulls/pulls#update-a-pull-request)
does not document an atomic compare-and-swap for these fields. A simultaneous
edit between that last read and the write can still race; the review explicitly
discloses this limitation. Avoid editing the same PR concurrently.

The response must match the PR identity, head and exact requested text. A lost or
unverifiable response remains unknown in the durable journal. Reconciliation
only confirms the same PR with the same head and exact requested title/body,
without repeating the update. If somebody subsequently edits the text, inspect
GitHub manually; absence of matching text is not proof the update never happened.
Create draft PR continues to reuse an existing PR without changing its text.
