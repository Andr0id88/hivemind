# Claude notification integration

Hivemind can use Claude Code's notification hooks to distinguish a reported
permission request from its existing timing-based guess. This integration is
off until explicitly enabled. It neither answers requests nor changes approval
policy.

```sh
hive hook status
hive hook enable
hive hook status --json
hive hook disable
```

Use an installed `hive` executable. Enable adds a separate hook entry to Claude's
user settings, preserving other hooks and unrelated settings. The executable
and Hivemind data directory are recorded as quoted arguments. Disable removes
only unchanged entries owned by this integration. Edited or partially removed
entries require inspection rather than being overwritten. Existing settings
keep their permissions and links, and changes retain private backups.

After changing hooks, start a new Claude session or review them in Claude's
`/hooks` interface. Restarting Hivemind alone may reattach an existing Claude
process and does not establish that its hook configuration has reloaded.
An administrator's hook restrictions remain authoritative.

Claude's `Notification` event distinguishes `permission_prompt` and `idle_prompt`.
Notifications may be delayed or suppressed by the provider; they are not a
universal stream of every approval. See the [official hook reference](https://code.claude.com/docs/en/hooks#notification).

The recorder accepts those two types. Progress events (`PostToolUse`,
`PostToolUseFailure`, `UserPromptSubmit`, `Stop`, `SessionEnd`) clear the saved
notification so a previous request does not remain exact after work continues.
Each record contains only session ID, notification/clear type and observation
time. Message text, command arguments, transcript paths and working directories
are discarded. Hook execution emits no permission decision or assistant text.

Records live in `claude-notifications` within Hivemind's data directory, with
private permissions. There is one record per session, at most 512 sessions;
records older than seven days are pruned on subsequent writes. Input is bounded
to 1 MiB. A process lock and atomic replacement keep simultaneous hooks from
leaving partial records. Recorder failures are silent to Claude and leave
Hivemind's existing transcript-based detection available.

The inbox uses a notification only for the matching running Claude session,
when it is newer than that process and the parsed activity. Future timestamps,
notifications older than 24 hours, later transcript progress and newly started
child processes prevent it from becoming an exact current request. Missing or
unreadable records fall back to inference from the transcript. The UI continues to
distinguish a reported request from a guess. Disabling configuration does not
retroactively unload hooks in a running Claude process or erase its history.

Verification uses temporary settings, fake session records and an isolated CLI
home. Tests cover preservation of unrelated hooks, idempotence, edited-hook
refusal, interrupted configuration writes, bounded private records and the
inbox's timestamp/process checks. These tests do not establish provider delivery
for every installed Claude version. No hook is installed in the user's live
configuration by automated tests.
