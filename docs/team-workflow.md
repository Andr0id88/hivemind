# Development teams

Open **Start a team** from Overview or the empty Terminal view, or press **Ctrl Space**, then **R** (roles) anywhere. Fill in the project and shared task, choose agents/models, and press **Ctrl Enter**. The launch receipt opens the team's tmux window and remains available if you reopen the launcher.

Each team occupies one new window in Hivemind's tmux server. The implementation lead has the large left pane; specialists are tiled on the right. Role labels remain in the pane borders even when a CLI changes its title. Your normal tmux prefix, pane navigation and zoom work as usual. Existing windows are preserved.

The default roles are implementation, correctness/security, and UX/keyboard workflows. Add or remove specialists to use one to seven alongside the lead. Additional roles cover testing/reliability, performance/efficiency, architecture/integration, documentation/onboarding, and delivery/operations. Use different vendors or the same installed CLI across roles. An empty model field uses the CLI's own default.

The lead is assigned project changes. Specialists are assigned inspection and their own reports, not project edits. **This is a prompting contract, not a filesystem sandbox.** All roles are interactive sessions with their usual CLI permissions and subscription usage. Starting a team does not grant approval to commit, push, deploy, install dependencies or launch extra agents.

## How they work together

Every agent receives the same task and role roster. The team saves these files under the Hivemind data directory, in `teams/team-…/`:

- `brief.md`: task, roles and working agreement.
- `lead-prompt.md` and specialist prompt files: the exact starting instructions.
- `team.json`: project, agents, models, pane IDs and tmux server identity.
- `plan.md`: the lead is instructed to write its plan here.
- `quality.md`, `experience.md`, or the selected specialist role names: specialists are instructed to publish their findings here.
- `outcome.md`: the lead is instructed to record the result and remaining checks here.

The lead must read available reports before its final answer, address findings, and name any missing review. Specialists review the current state and task; their initial report is not automatic approval of later edits. Ask for a follow-up review in the specialist pane after implementation. **Ctrl Space → A → H** hands that specialist's last answer to the lead's prompt, without pressing Enter. This uses the existing Agent menu and its persisted handback links.

Reports are ordinary local files written by agents. Hivemind does not claim that a review happened merely because a pane launched, continuously poll agents, automatically type into a busy prompt, or silently restart failed agents. If an agent cannot write its report, its final answer can still be handed back manually.

## CLI

```sh
hive team --dir ~/repo/app "Build a keyboard-first project picker"
hive team --lead codex --review codex --experience codex --role2 testing "Fix reconnect failures"
hive team --specialist architecture=codex --specialist testing=claude "Review a larger change"
hive team --help
```

The CLI uses the same launcher and reports how to attach with tmux. `--json` returns the team manifest. The CLI defaults to Claude for the lead/UX roles and Codex for correctness; choose installed agents explicitly when these differ. The desktop initially prefers the configured default agent and another detected CLI for review.

## Recovery and limits

All agents, models and directories are checked before starting an agent. Pane setup and handoff bookkeeping complete before any launch. Setup failures remove only the new team's placeholders. After launches begin, a partial failure preserves that window and returns a warning; inspect its panes rather than creating a duplicate team. CLI authentication or process failures remain visible in their panes. The receipt means the panes were created, not that every CLI authenticated or completed its task.

Teams share the chosen working directory. Separate simultaneous implementation tasks should use separate worktrees. Teams have two to eight roles, no automatic review rounds or completion gate, and no unattended multi-writer coordination. Use **Work → Teams** to return to saved teams after restarting the app. Existing manifests are loaded automatically. Closed panes stay visible; a pane ID from an older tmux server cannot open an unrelated replacement pane. Team history and handoff reports are retained; automatic cleanup and unattended restart are not provided.

Validation uses real isolated tmux servers with fake agents, including missing CLI checks, launch validation, same-vendor handback identity, persistence, prelaunch rollback and partial launch preservation. Browser checks cover keyboard launch, role/model controls, duplicate-submit protection, failure recovery and narrow layouts. Real subscription usage, authentication and agent adherence to the workflow require a user trial.

## Dashboard, review queue and presets

**Work → Teams** lists saved teams, role assignments, available panes and reports. Search by goal, project or specialist, or use the unread-report filter. Select a roster card to see separate specialist and report sections. Pane status uses the existing attention data when available and says “status unknown” otherwise. **Open pane** returns to that role; it does not launch a replacement agent.

**Work → Review** brings together unread specialist reports, lead outcomes and task changes awaiting inspection. Pending reports remain visible in Teams. Select a report to open the popup Markdown viewer directly. **F** toggles fullscreen and **J/K** scrolls; **Q** or **Esc** closes the preview and returns to the team. **Mark this version read** records the hash of the report you read. A changed report reappears; a stale acknowledgment is refused. This is a reading queue, not a claim that code is approved or tests independently passed. Task diffs and recorded reviews still use the existing merge/discard checks.

The team launcher can save named **presets** of roles, agents and models. Applying a preset leaves the task and project directory unchanged. Saving a new name, updating the selected preset and removing it are separate actions. Presets live in `team-presets.json` in the Hivemind data directory and survive restarts. Presets are currently managed through the desktop launcher; CLI role flags continue to work as before.

The command palette includes **Show team dashboard** and **Open review queue**. Inside Work, **[ / ]** switches sections; J/K and Enter navigate the lists. L enters the team inspector; Escape closes it and restores the selected team.
