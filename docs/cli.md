# The `hive` CLI

`hive` gives the terminal and your scripts the same overview, sessions,
tasks and analytics as the app. It is installed next to the app (see the
[README](../README.md#install)).

Shell completion, session ids included:

```sh
source <(hive completion bash)   # or: source <(hive completion zsh)
```

## Claude Code's quota

Claude Code writes token usage to its transcripts, but its plan limits go only
to the statusline command, on stdin. `hive tap enable` chains a recorder in
front of your existing statusline command:

```sh
hive tap enable    # your statusline looks exactly the same afterwards
hive tap status
hive tap disable   # puts the original command back, exactly
```

The recorder keeps only the `rate_limits` part of what the statusline
receives in `~/.local/share/hivemind/claude-quota.jsonl`. If `hive` is missing
or broken, your statusline is unaffected.

For reported Claude permission requests instead of timing-based guesses, opt
in with `hive hook enable`. See [claude-notifications.md](claude-notifications.md).

## Commands

The rest of this page is generated from the command table with
`make cli-docs`; a test in `cmd/hive` fails when it drifts.

<!-- hive help --markdown: begin -->
Every command takes `--help`, and `--json` where it prints data. Colour only at a terminal (`NO_COLOR`, `--no-color`).
Exit codes: 0 done, 1 failed, 2 wrong usage, 3 no agent installed (hive route).

### `hive checkpoint protocol`

Print the supported checkpoint hook protocol.

```sh
hive checkpoint protocol
```

### `hive checkpoint hook`

Capture a reviewed session checkpoint; failure blocks its prompt.

- `--data string` Private Hivemind data directory
- `--task string` Task identity from the reviewed launch
- `--token string` Private session capability from the reviewed launch

```sh
hive checkpoint hook --help
```

### `hive sync`

Sync enabled shared instructions; optionally keep watching in the background.

- `--json` print JSON, for jq and scripts
- `--watch` keep enabled instruction scopes in sync every five seconds until stopped

```sh
hive sync
hive sync --watch
hive sync --json
```

### `hive team <task>`

Start a lead and two specialists in one tmux window (spends quota).

- `--dir string` project directory; default is the current directory
- `--experience string` second specialist agent (default claude)
- `--experience-model string` second specialist model
- `--json` print JSON, for jq and scripts
- `--lead string` implementation agent: claude, codex, copilot or gemini (default claude)
- `--lead-model string` lead model; empty for agent default
- `--review string` first specialist agent (default codex)
- `--review-model string` first specialist model
- `--role1 string` first specialist: quality, experience, testing or performance (default quality)
- `--role2 string` second specialist role (default experience)
- `--specialist value` add role=agent or role=agent:model (repeatable; architecture, docs, delivery, testing, performance)

```sh
hive team --dir ~/repo/app build a keyboard-first project picker
hive team --lead codex --review codex --experience codex --role2 testing fix intermittent reconnect failures
```

### `hive status`

Quota and today's usage for every agent. Aliases: `st`, `quota`.

- `--json` print JSON, for jq and scripts
- `--line` one short line for a status bar, from the cache as it is (never scans)
- `--no-probe` skip asking each binary for its version
- `--rebuild` delete the cache and rescan everything
- `--tmux` --line with tmux colours, for status-right

```sh
hive status
hive status --json | jq '.agents[] | {id, windows}'
hive status --rebuild
set -g status-right '#(hive status --tmux) %H:%M'  # in ~/.tmux.conf
```

### `hive pick [query]`

Pick any agent's session with fzf and resume it in its directory. Aliases: `p`.

- `--agent string` only this agent: claude, codex, copilot, gemini, opencode
- `--print` print the command that resumes it instead of running it
- `--repo string` only sessions in this directory or under it

```sh
hive pick
hive pick tap --agent codex
hive pick --repo . --print
```

### `hive sessions list`

Sessions, most recently active first. Aliases: `ls`.

- `--agent string` only this agent: claude, codex, copilot, gemini, opencode
- `--all` include short and automated sessions (two prompts or fewer, reviews, Codex's own runs)
- `--json` print JSON, for jq and scripts
- `--limit int` at most this many, 1-1000 (default 50)

```sh
hive sessions
hive sessions list --agent codex --limit 20
hive sessions list --json | jq -r '.[].project' | sort -u
```

### `hive sessions search <query>`

Fuzzy-search every prompt (fzf syntax: 'exact ^prefix !not). Aliases: `find`, `f`.

- `--agent string` only this agent: claude, codex, copilot, gemini, opencode
- `--json` print JSON, for jq and scripts
- `--limit int` at most this many, 1-500 (default 30)

```sh
hive sessions search kubectl delete
hive s f "'helm upgrade" --agent claude
hive s f tap --json | jq -r '.[] | "\(.agent) \(.session)"' | fzf
```

### `hive sessions show <agent> <session>`

One session's prompts and how to resume it. Aliases: `get`.

- `--json` print JSON, for jq and scripts
- `--no-scan` read the cache as it is, without looking for new sessions first

```sh
hive sessions show claude 5f1c…
hive sessions show codex 0199a… --json
```

### `hive sessions resume <agent> <session>`

Print the shell command that resumes a session.

```sh
hive sessions resume claude 5f1c…
eval "$(hive sessions resume codex 0199a…)"
hive sessions list | fzf | awk '{print $1, $2}' | xargs hive sessions resume
```

### `hive task list`

Open tasks. Aliases: `ls`.

- `--all` merged and discarded ones too
- `--json` print JSON, for jq and scripts

```sh
hive task
hive task list --all --json
```

### `hive task start <prompt>`

A new branch and worktree; prints the command that starts the agent there.

- `--agent string` the agent to run it (default claude)
- `--json` print JSON, for jq and scripts
- `--repo string` a directory in the repository (default: this one)

```sh
hive task start fix the flaky login test
eval "$(hive task start --agent codex --repo ~/repo/x add a --dry-run flag)"
```

### `hive task diff <id>`

What the task changed against where it started.

- `--json` print JSON, for jq and scripts

```sh
hive task diff 74a98c6478a2 | less
```

### `hive task check <id>`

Run the required repository check in its task worktree.

- `--json` print JSON, for jq and scripts

```sh
hive task check 74a98c6478a2
```

### `hive task checks <id>`

Read recorded check evidence without running commands.

- `--json` print JSON, for jq and scripts

```sh
hive task checks 74a98c6478a2 --json
```

### `hive task merge <id>`

Into its base branch: fast-forward or a merge commit, never a force.

```sh
hive task merge 74a98c6478a2
```

### `hive task discard <id>`

Delete its worktree and branch, after listing what that loses.

- `--yes string` the fingerprint the listing printed: delete exactly that

```sh
hive task discard 74a98c6478a2
hive task discard 74a98c6478a2 --yes 3f9a0c1d2e4b5a6f
```

### `hive issue draft`

Save an issue draft from an agent session; does not publish to GitHub.

- `--body-file string` Markdown description file; - reads stdin
- `--json` print JSON, for jq and scripts
- `--repo string` repository directory (a GitHub origin is required) (default .)
- `--title string` issue title

```sh
hive issue draft --repo . --title 'Fix keyboard focus' --body-file /tmp/issue.md
hive issue draft --title 'Improve project picker' --body-file - --json
```

### `hive board list`

The board and its state. Aliases: `ls`.

- `--json` print JSON, for jq and scripts

```sh
hive board
hive board list --json
```

### `hive board add <prompt>`

Queue work; the router picks the agent when it runs, unless pinned.

- `--agent string` pin an agent (default: the router chooses when it runs)
- `--repo string` a directory in the repository (default: this one)

```sh
hive board add fix the flaky login test
hive board add --agent codex --repo ~/repo/x add a --dry-run flag
```

### `hive board start`

Start dispatching (spends quota as tasks run).

```sh
hive board start
```

### `hive board pause`

Stop dispatching; running tasks go on.

```sh
hive board pause
```

### `hive board remove <id>`

Take a queued, failed or done item off.

```sh
hive board remove 3f9a0c1d2e4b
```

### `hive prompts list`

Each saved prompt, its target and blanks; broken files with the reason. Aliases: `ls`.

- `--json` print JSON, for jq and scripts

```sh
hive prompts
hive prompts list --json | jq -r '.[].id'
```

### `hive prompts fill <id>`

Print a prompt with its blanks filled; a blank with no value is an error.

- `--set value` a blank's value, name=value (repeatable)

```sh
hive prompts fill review-branch --set branch=fix/x
hive prompts fill debug --set symptom="login 500s" | wl-copy
```

### `hive review <task id | directory>`

Have a change reviewed by an agent other than the one that wrote it (spends quota).

- `--agent string` the reviewer (default: the one with most room that did not write it)
- `--author string` for a directory: the agent that wrote the change
- `--json` print JSON, for jq and scripts

```sh
hive review 74a98c6478a2
hive review . --author claude
hive review ~/repo/x --agent codex --json | jq -r .output
```

### `hive commands [query]`

Every shell command any agent ran: which one, where, when, how it ended (masked). Aliases: `cmds`.

- `--agent string` only this agent: claude, codex, copilot, gemini, opencode
- `--json` print JSON, for jq and scripts
- `--limit int` at most this many, 1-2000 (default 50)
- `--risky` only commands a risky pattern matches (rm -rf, kubectl writes, git push --force, sudo…)

```sh
hive commands kubectl delete
hive commands --risky
hive cmds "git push" --agent codex --json | jq -r '.[].dir'
hive commands -- rm -rf        # -- before a query that starts with -
```

### `hive council <question>`

Ask every installed agent, read-only and at once, then one compares the answers (spends quota).

- `--dir string` where the agents run, read-only (default .)
- `--json` print JSON, for jq and scripts
- `--synth string` who writes the synthesis (default: the one with most room)

```sh
hive council why does the login test flake
hive council --dir ~/repo/x "sqlite or bolt for the cache?" --json | jq -r .synthesis.output
```

### `hive handover start <task>`

Brief the partner beside this pane; --wait for its result (spends quota).

- `--file value` a file the partner should look at (repeatable)
- `--json` print JSON, for jq and scripts
- `--keep` leave the partner's pane open when it finishes
- `--model string` its model; empty for its own choice
- `--timeout duration` how long --wait waits (default 1h0m0s)
- `--to string` the agent to hand over to: claude, codex, copilot or gemini
- `--wait` wait for the result

```sh
hive handover --to codex "make three dark background images for the Settings view" --wait
hive handover --to claude --file internal/x.go "review x.go for races" --wait --json | jq .result
```

### `hive handover wait <id>`

Wait again for a handover that timed out.

- `--json` print JSON, for jq and scripts
- `--keep` leave the partner's pane open when it finishes
- `--timeout duration` how long to wait (default 1h0m0s)

```sh
hive handover wait h-20261003-182000-1a2b3c4d
```

### `hive inbox`

Running agents that need you: asking permission, or done with their turn.

- `--all` every running session, working ones too
- `--json` print JSON, for jq and scripts

```sh
hive inbox
hive inbox --all
hive inbox --json | jq -r '.[] | "\(.agent) \(.why)"'
```

### `hive digest`

Local daily or weekly standup Markdown, without prompt text.

- `--day string` local calendar day YYYY-MM-DD (default yesterday)
- `--week` seven calendar days ending on --day (default yesterday)

```sh
hive digest
hive digest --day 2026-10-01
hive digest --week > standup.md
```

### `hive report`

Where the tokens went, as markdown or JSON.

- `--days int` how many days back, 1-90 (default 7)
- `--json` print JSON, for jq and scripts
- `--out string` write to this file instead of stdout
- `--week` the last 7 days (the default)

```sh
hive report
hive report --days 30 --out ~/tokens.md
hive report --json | jq .total
```

### `hive route`

Which agent has the most room left, and why (what Workspace tools choose automatically).

- `--for string` the task it is for: the agents' track record for that kind of work counts too
- `--json` print JSON, for jq and scripts
- `--repo string` with --for: the repository, for its language (default .)

```sh
hive route
agent=$(hive route --json | jq -r .agent)
hive route --for "fix the flaky login test" --repo ~/repo/x
```

### `hive tap status`

Whether the tap is on, and what it is chained in front of.

- `--json` print JSON, for jq and scripts

```sh
hive tap
hive tap status --json
```

### `hive tap enable`

Chain the recorder in front of your statusline; it looks the same afterwards.

```sh
hive tap enable
```

### `hive tap disable`

Put the original statusline command back, exactly.

```sh
hive tap disable
```

### `hive hook status`

Inspect the notification integration without changing settings.

- `--json` print JSON, for jq and scripts

```sh
hive hook status --json
```

### `hive hook enable`

Add notification and progress hooks, with backups.

```sh
hive hook enable
```

### `hive hook disable`

Remove only unchanged Hivemind notification hooks.

```sh
hive hook disable
```

### `hive hook record`

Record a bounded session state from hook input, without message text.

- `--data string` Hivemind data directory recorded by hook enable

```sh
hive hook record < notification.json
```

### `hive paste`

Save the image on the clipboard for an agent and print its path.

- `--clear` delete every pasted image instead
- `--json` print JSON, for jq and scripts

```sh
hive paste
claude "what is wrong in $(hive paste)"
hive paste --clear
```

### `hive preview <file>...`

View local images, Markdown, text, logs, diffs and source files in Hivemind. Pick images with --pick --wait.

- `--json` print JSON, for jq and scripts
- `--pick` let me pick images; --wait prints the picked paths
- `--timeout duration` how long --wait waits (default 30m0s)
- `--title string` title shown in the viewer
- `--wait` with --pick: wait for Finish review

```sh
hive preview /tmp/screenshot.png
hive preview notes/design.md app.log main.go
hive preview --pick --wait out/*.png
```

### `hive update`

Update hive and hivemind to the newest release.

- `--check` only say whether a newer release exists
- `--force` install even when this version is the newest

```sh
hive update --check
hive update
```

### `hive completion bash|zsh`

Shell completion, session ids included.

```sh
source <(hive completion bash)        # in ~/.bashrc
source <(hive completion zsh)         # in ~/.zshrc
```

### `hive version`

The version of this hive.

- `--json` print JSON, for jq and scripts

```sh
hive version
hive version --json
```

### `hive help [command]`

This list, or one command's help.

- `--markdown` the command section of docs/cli.md

```sh
hive help
hive help sessions search
```
<!-- hive help --markdown: end -->
