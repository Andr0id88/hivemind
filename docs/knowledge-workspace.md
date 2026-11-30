# Shared agent knowledge

Open **Knowledge → Instructions** or **Skills**. This is the common editor for personal and
project instructions, skill Markdown files and the shared memory vault.
Files stay on disk in readable formats, so a terminal editor still works.

See [development, approvals, and voice](agent-development.md) for the rebuild
button, Codex launch option, command rules, and microphone settings.

## Explore memory

**Knowledge → Memories** has five sections above the content: Home, Notes,
Health, Agent context and Learning. The memory vault is shared local knowledge;
its scope is independent of the work project selected elsewhere.

Home keeps the existing interactive memory graph inside a bounded stage, with
learning, health and recent-note actions alongside it. Click or Tab into the map
to engage wheel zoom. Expand map uses the same graph instance and camera; Escape
returns to the page and the expand control. The surrounding app is inert while
expanded. Motion follows the existing reduced-motion and atmosphere preferences.

Notes keeps search, linked notes, backlinks, source-session actions and external
file opening together. Locate in map returns to the Home stage. Health groups
real maintenance findings and shows the vault indexes used as starting context.
Agent context explains each configured agent's memory source for the selected
project; this does not prove what an already-running conversation loaded.

Learning separates Review, History and Failed reads. Candidate edits remain in
memory while moving between these sections or other Knowledge categories.
Preview/accept, dismiss, retry, settings and Undo work from each section.
These candidate drafts are not a durable recovery journal. The canonical file
editor's recovery and revision checks below remain separate.

The background sweep (**Settings → Knowledge → Sweep finished sessions**) skips
sessions older than an optional cutoff. To set one, put
`{"last_sweep":"YYYY-MM-DD"}` in `.vaultupdate-state.json` at the vault root,
for example after sweeping older sessions by hand or with another tool.
Without that file every finished session is a candidate.

## Set up once

1. Choose **Personal · all projects**, or a project folder.
2. Open **Shared instructions**. Import an existing agent file with **Review
   import**, or write and save a new source. Keep project-specific rules in
   the project scope.
3. Use **Review** beside each target to inspect its changes, then apply.
   This is the point at which Hivemind adopts that target. Existing rules
   can differ: read the diff and merge anything you want to retain first.
4. **Enable sync**. Source edits now flow to unchanged, adopted targets
   every five seconds while the app or sync worker runs.
5. For a portable skill, open its Markdown and choose **Share with every
   agent**. This links the whole directory, including supporting resources.
   Existing, different directories are preserved and reported. Consolidate
   those explicitly before linking; Hivemind does not guess which is right.
6. Open or create the memory vault. **Add memory reference** adds a draft
   paragraph to your shared instructions. Save it and review/sync the
   agent targets. Notes created here are added to the vault's `MEMORY.md`
   index; their text can then be edited in the same view.

You can switch files or views while editing: drafts stay in the current
window. Unsaved Library edits also get a local recovery copy after 400 ms
without typing. The editor reports when that copy is saved or if it fails;
a crash before the pending copy finishes can lose the latest keystrokes.
Save with Ctrl/Cmd+S. **Reload from disk** asks before discarding an unsaved draft.

On reopening Library, **Draft recovery** offers **Restore draft**, **Compare**,
and **Discard recovery**. Recovery never writes agent files. A changed revision
requires comparison before **Use recovered text as draft**; later edits on disk
still reject an ordinary save. Missing or retargeted files remain available for
comparison/copying and are never silently redirected. Saving or discarding
removes the matching recovery entry. **Clear all recovery data** has a separate
confirmation and leaves any open editor text in the window.

The journal lives in `$XDG_DATA_HOME/hivemind/knowledge-recovery` (default
`~/.local/share/hivemind/knowledge-recovery`). Its directory is mode 0700 and
individual records are mode 0600. Records retain original path, resolved path,
revision, original text and edited text. Each update uses file fsync, atomic
rename and directory fsync under a process lock. Copies expire after 30 days
without an edit, checked when the journal is accessed. At most 32 drafts and
16 MiB of encoded records are retained, with 512 KiB each for original and edited
text. Capacity errors preserve existing drafts and appear in the editor; they do
not silently evict another draft. A torn pending write preserves the previous
committed copy. Damaged records are reported individually while healthy drafts
remain available; **Clear all recovery data** also removes damaged records.
Drafts never use browser storage or leave this machine.
Saves reject stale revisions and keep the previous text in
`$XDG_DATA_HOME/hivemind/instructions-backups` (default
`~/.local/share/hivemind/instructions-backups`), retaining the latest 30
backups across edited files. This rolling history is not a full backup.

## Compare and maintain Claude and Codex

Expand **Compare Claude & Codex** in the Library. It shows expected startup
instruction files, ignored files, missing files, discovery settings and uncertainty.
Project scope includes inherited personal instructions and applicable ancestor files.
Use **Check CLI versions** when diagnosing discovery. This is a disk audit, not
proof of what an existing conversation loaded; imports, path-scoped rules, managed
configuration and launch overrides can add or change context. The workflow list
shows local skill availability, not guaranteed plugin compatibility.

Use **Review changes** before saving a draft to inspect its diff and the proposed
native agent outputs. The preview states which targets are adopted and eligible
for synchronization. Saving alone never adopts another agent's file. External
changes still stop automatic writes and remain available for reconciliation.

**File history & restore** lists earlier contents retained by the backup store.
Choose **Review version**, then **Use version as draft**. Nothing is overwritten
until you save; ordinary revision checks protect newer external edits. Restoration
also backs up the current file. History is bounded to 30 backups across all files,
records snapshots before overwrite, and does not identify an author or prove an
operation completed. It is not a full activity log. Unsaved drafts must be saved
or discarded before restoring another version.

**Add memory reference** adds a shared retrieval/update protocol: start at the
vault index, resolve the actual task repository (including home-started sessions
and worktrees), open relevant project notes, and verify dated facts. Its marker
prevents repeated clicks from appending duplicate protocols.

## What is shared

| Content | Shared representation | Behavior |
| --- | --- | --- |
| Personal instructions | `$XDG_CONFIG_HOME/hivemind/instructions/global.md` | Rendered to each agent's existing personal instructions location |
| Project instructions | A readable path and hash under `instructions/repos/` | Rendered to the project's `AGENTS.md` |
| Skills | A directory with `SKILL.md`, references and scripts | Linked into the agent discovery paths; changes are immediately the same file |
| Memories | The configured `[brain] vault` (any folder), default `~/claude-memory` | Shared by reference from instructions; notes remain normal Markdown |
| Plugins | Installer-owned cached manifests, where discovered | Read only; installation and authentication stay per agent |
| MCP connections | The existing Connections editor | Uses agent-specific configuration and review; not copied by the background worker |

New personal skills live in `~/.agents/skills`; **Share with every agent**
adds Claude's directory link. Project skills live in `.agents/skills` and
get a `.claude/skills` link. Sharing an existing personal skill keeps its
current folder as the source, and links other locations to it. Relative
links survive moving the whole home directory or repository together.

This is local file synchronization. It does not merge native chat histories,
translate vendor-specific tool names in skills, mirror hosted memories,
install plugins, copy credentials, or change context already loaded into
a running conversation. Start a new agent session to reliably load changed
instructions. Claude and Copilot behavior varies across CLI, IDE and hosted
surfaces; the built-in instruction matrix primarily describes local agents.
Codex's `AGENTS.override.md`, when present, takes precedence over `AGENTS.md`.

## Conflicts

The shared source is authoritative for automatic updates. The worker only
writes a target when its content still matches the revision Hivemind last
wrote. Edits made in an agent file appear as **Edited in agent**; edits in
both places appear as **Both versions changed**. Other unaffected targets
can continue syncing.

**Review agent version** previews taking that version into the shared
source. **Review** on the target previews rendering the shared source over
the agent copy. These are whole-file choices, not an automatic merge. To
combine versions, edit the shared source first, save it, then review the
target. Deleted targets and changed symlink destinations are never silently
recreated or followed by the worker. Read errors and corrupt state stop
writes instead of resetting ownership.

## Run while the window is closed

`hive sync` checks enabled scopes once. `hive sync --watch` keeps checking
until it receives SIGINT or SIGTERM. It does not launch agents or spend
model quota. Settings are reloaded on every check, so the Library's pause
control also affects a running worker.

For automatic startup on Linux, after installing the current `hive` binary
to `~/.local/bin/hive`:

```sh
mkdir -p ~/.config/systemd/user
install -m 0644 contrib/systemd/hivemind-knowledge-sync.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now hivemind-knowledge-sync.service
systemctl --user status hivemind-knowledge-sync.service
```

Adjust `ExecStart` if the binary lives elsewhere. If you override agent
homes or XDG directories in your shell, configure the same environment in
the user unit: a systemd user service does not inherit every shell setting.
The service runs during your user session. Running after logout additionally
requires user lingering (`loginctl enable-linger`), subject to your system's
policy. A sleeping or powered-off machine cannot sync; it catches up when
running again. To stop the worker:

```sh
systemctl --user disable --now hivemind-knowledge-sync.service
```

Desktop, web app and worker serialize instruction writes with an OS file
lock. Running more than one does not cause overlapping instruction writes.
The UI heartbeat shows the latest worker check, not a promise of uptime.

## Portable backups and moving machines

Open **Library → Portable backup**. Each ZIP covers one explicitly selected
Library scope: personal and project scopes are separate exports. Choose canonical
shared instructions, user-owned skill bundles (including supporting files), and/or
memory vault Markdown notes and indexes. The inventory lists every included file
and omission before you save a new local ZIP with mode 0600.

The versioned, human-readable manifest records selected categories, relative paths,
SHA-256 hashes, adapter format versions, executable flags, safe relative file links,
and whether sync was enabled for that scope. It contains no adoption records.
Native configuration, command approvals, conversations, caches, plugin-owned skills,
hidden configuration, known credential filenames, and recognized secret/private-key
material are excluded. Secret-bearing files are omitted intact, not silently
redacted. Arbitrary prose can still contain private information; this is not a
credential-proof archive. Memory attachments and Git history are not included.

Structured Markdown links and standalone inline paths under the old home, project
or vault use portable markers. Restore maps them to the current home, selected
project and explicitly entered vault. Code blocks, shell commands and other
unstructured machine paths are never globally rewritten: affected files are
omitted and reported. Unsupported/dangling/directory links are also reported.
Different copies of a skill with the same name require consolidation first.

**Restore a backup** validates the archive and previews every destination and
before/after text before applying an immutable snapshot. Existing unrelated files
remain. Changed files, adoption records or sync settings invalidate the preview.
Linked/special destination files are refused, including a safe link created by a
previous restore of the same bundle. Choose a fresh destination or review and
remove that existing link manually before retrying; restore never silently
replaces it. Shared skills land in
`.agents/skills`; use **Share with every agent** to review agent links afterward.
Vault mapping writes files there but does not change the configured vault setting.

Restore pauses only the selected scope's automatic sync and removes its adoption
records under the same process lock used by the worker. A previously queued worker
cannot forward restored instructions. Review and adopt each target again, then
enable sync when ready. Running sessions do not reload instructions automatically.
Editor drafts and durable recovery copies remain; saving an old draft against a
restored file reports a revision conflict.

Before changes, restore writes complete old files, original permissions and hashes,
previous sync/adoption documents, and a progress journal under
`$XDG_DATA_HOME/hivemind/knowledge-restores/<id>/` (0700 directory, 0600 files).
The exact directory is shown after restore. Each `before-NNNN` corresponds to the
same numbered `changes` entry in `journal.json`. Missing old files have no backup.
An interrupted restore can have applied some entries: inspect their destination
hashes and the journal before retrying or copying old data back. The operation is
not an atomic transaction across files. Recovery folders are retained until you
remove them; keep them private and do not re-enable sync by copying old adoption
state blindly.

Limits are 2,000 files, 8 MiB per file, 32 MiB total expanded content, 40 MiB ZIP,
and 1 MiB manifest. Invalid paths, unsafe links, duplicate names/JSON keys,
unmanifested content, wrong hashes, and unsupported versions are rejected.
Preview tokens expire after 15 minutes. Backups use local files only; transport,
account sign-in and plugin installation remain separate.

## Compatibility references

Checked against the official documentation while implementing this feature:

- [Codex skill discovery](https://learn.chatgpt.com/docs/build-skills)
- [Codex instruction files](https://learn.chatgpt.com/docs/agent-configuration/agents-md)
- [Claude skill locations and loading](https://code.claude.com/docs/en/skills)
- [Claude instructions and native auto memory](https://code.claude.com/docs/en/memory)
- [Copilot customization locations and support](https://docs.github.com/en/copilot/reference/customization-cheat-sheet)

## Testing

Backend tests cover stale edits, backups, concurrent writers, source-only
sync, conflicts, deleted targets, duplicate skills, supporting resources,
path escapes, retargeted links, note indexing and corrupt sync settings.
Race-detector tests cover knowledge, instruction sync and the CLI watcher.
A browser fixture exercises the production UI components with sample RPC
data: draft preservation, keyboard save, stale-save refusal, discard
confirmation, conflict previews, sync controls, skill creation, sharing
feedback and reading mode, at narrow widths and 160% text scale. It makes no
changes to live agent files.

## AI proposals for skills and instructions

Choose **AI proposal** in the Library, then select **Shared instructions**,
**New skill**, or (with an editable `SKILL.md` selected) **Improve**. Choose a
connected local agent and an explicit model, describe the change, and press
**Generate proposal**. Opening the panel does not start a model run. Generation
uses that agent's quota through the existing read-only CLI integration; no API
keys or vendor SDKs are added. Authentication and unavailable-model errors are
reported by the CLI.

Generation receives the current editor draft, scope instructions and skill
Markdown. Project proposals also receive the global shared source and bounded
root README/manifest context. Repository context is excluded from global
requests. A temporary working directory prevents the selected repository from
being loaded implicitly. Context is limited to 64 KiB; omitted files are listed
in the proposal notes. It is source material, not permission for the model to
write files. Existing CLI-level personal configuration still applies.

Review the proposed text, consolidation notes, affected files/agents and context
list. The draft is editable, with a reading mode. **Review diff** (or Ctrl/Cmd+S
inside the proposal) validates the edited text and compares it with the saved
file. Only **Apply reviewed proposal** writes that exact reviewed text. Editing
again invalidates the review. Instruction proposals always update the shared
source; they do not create a competing agent-specific file. Enabled sync can
then forward changes to unchanged, previously adopted targets. Other targets
still require the existing review/adoption flow. Skills affect existing links;
new links still use **Share with every agent**.

Validation checks portable skill names and descriptions, duplicate/unsupported
metadata, relative Markdown links and backtick references to `references/`,
`scripts/` and `assets/`, existing supporting files, scope and recognizable
agent-specific tool names. This workflow supports a single `SKILL.md` with
single-line `name` and `description` metadata; it does not generate supporting
scripts or rewrite entire bundles. Generic commands are allowed in reusable
skills. Global instruction checks reject recognizable project paths, build
commands and repository facts. Exact duplicate and simple opposing rules are
flagged alongside the agent's semantic review. These checks cannot establish
complete semantic compatibility or discover every conflict; review the wording
and tool requirements before applying.

The original document and included context revisions are checked again on
review and apply. A stale edit or changed link refuses the write. Keep the draft
and use **Use current file as new base**, then explicitly generate again and
review the new diff. Writes retain the Library's backup and revision protections.
An existing same-named skill must be improved/consolidated before a new one can
be created.

**Cancel generation** stops the proposal's CLI run. Failures, cancellation and
late results preserve edited text and existing files. If you type while a run
finishes, its output is offered separately instead of replacing your edits.
Hiding the panel, changing scopes or leaving the view preserves the proposal in
this window. Discarding requires a separate confirmation; the ordinary file
editor's draft is independent. Proposal drafts and review tokens are memory-only
and do not survive an app restart. Closing the application cancels its proposal
runs. CLI providers may retain their own session records.

Proposal verification uses temporary file fixtures and fake CLIs, with no live
agent generation. `internal/knowledge/proposal_test.go` covers malformed output,
scope separation, consolidation, portable metadata/references, cancellation,
late results, shutdown, stale documents/context, link escapes, duplicate skills,
exact review tokens and backups. The runner tests cover explicit model flags.
The fixture browser test can be run after a frontend build:

```sh
cd frontend
npm run build
# Use an existing Playwright installation; optionally set BROWSER_BIN.
PLAYWRIGHT_MODULE=/path/to/playwright/index.mjs node scripts/proposals.browser.mjs
```

That test mocks every RPC, starts only a temporary static frontend server, and
exercises keyboard generation/review/application, editable diffs, invalidated
reviews, stale errors, concurrent edits, preserved drafts, cancellation,
malformed results, and skill creation/improvement. It writes screenshots under
`/tmp` at normal and narrow widths and 160% UI text scale.
The narrow check uses Hivemind's existing Ctrl+Shift+B sidebar toggle. No physical
or manual keyboard testing is implied by this automated browser coverage.
