package settings

import "github.com/Andr0id88/hivemind/internal/agent"

// ViewIDs are the sidebar's views in their built-in order. Settings is not
// one of them: it can never be hidden.
var ViewIDs = []string{"overview", "hive", "terminals", "sessions", "brain"}

var viewChoices = []Choice{
	{"overview", "Overview"}, {"hive", "Work"}, {"terminals", "Terminals"},
	{"sessions", "Sessions"}, {"brain", "Knowledge"},
}

// legacyViewChoices are start views from before the hubs merged: a saved
// one still opens where it did, but the list no longer offers them.
var legacyViewChoices = []Choice{
	{"tasks", "Work: Queue"}, {"board", "Work: Queue"},
	{"analytics", "Overview: Usage & history"}, {"commands", "Sessions: All activity"},
	{"config", "Knowledge: Instructions"},
}

// CanonicalView keeps saved navigation preferences compatible with merged hubs.
func CanonicalView(id string) string {
	switch id {
	case "tasks", "board":
		return "hive"
	case "analytics":
		return "overview"
	case "commands":
		return "sessions"
	case "config":
		return "brain"
	default:
		return id
	}
}

var agentChoices = []Choice{{"claude", "Claude Code"}, {"codex", "Codex"}, {"copilot", "Copilot"}, {"gemini", "Gemini"}, {"opencode", "opencode"}}

// voiceLanguages are the languages offered for dictation; any other
// two- or three-letter whisper.cpp language code is accepted too.
var voiceLanguages = []Choice{
	{"auto", "Detect automatically"}, {"en", "English"},
	{"ar", "Arabic"}, {"zh", "Chinese"}, {"da", "Danish"}, {"nl", "Dutch"}, {"fi", "Finnish"},
	{"fr", "French"}, {"de", "German"}, {"hi", "Hindi"}, {"it", "Italian"}, {"ja", "Japanese"},
	{"ko", "Korean"}, {"no", "Norwegian"}, {"pl", "Polish"}, {"pt", "Portuguese"},
	{"es", "Spanish"}, {"sv", "Swedish"}, {"uk", "Ukrainian"},
}

// VoiceLanguage is the form of voice.language: "auto" or a language code.
const VoiceLanguage = `^(auto|[a-z]{2,3})$`

// councilChoices are the agents with a read-only headless run: the council
// asks only those (agent.Unsupported says which cannot). manual picks the
// agents never chosen automatically (council.include) or every other one
// (council.leave_out).
func councilChoices(manual bool) []Choice {
	var out []Choice
	for _, c := range agentChoices {
		a, _ := agent.Lookup(c.Value)
		if agent.Why(c.Value, agent.CapHeadless) == "" && a.Manual == manual {
			out = append(out, c)
		}
	}
	return out
}

const hhmm = `^$|^([01][0-9]|2[0-3]):[0-5][0-9]$`

// defs is every setting. Groups are the Settings view's categories, by the
// names it shows; within a group, rows keep this order.
var defs = []Def{
	// Appearance
	// ui.theme is kept only so old prefs.json and config.toml values load
	// without a problem: the app and its title bar are always dark.
	{Key: "ui.theme", Group: "Appearance", Label: "Theme", Kind: String, NoRow: true, Default: "obsidian"},
	{Key: "ui.scale", Group: "Appearance", Label: "UI scale", Kind: Float, Default: 1.0, Min: 0.8, Max: 1.6, Step: 0.1,
		Help: "Text and controls. Ctrl + and Ctrl − outside a terminal change it too."},
	{Key: "ui.density", Group: "Appearance", Label: "Density", Kind: Enum, Default: "comfortable",
		Choices: []Choice{{"compact", "Compact"}, {"comfortable", "Comfortable"}, {"roomy", "Roomy"}}, Help: "Spacing, apart from text size."},
	{Key: "ui.font_family", Group: "Appearance", Label: "UI font", Kind: String, Default: "", Placeholder: "Built-in",
		Suggest: []string{"system-ui", "Cantarell", "Noto Sans", "Inter", "Hack Nerd Font"}, Help: "Empty for the built-in font. The terminals have their own."},
	{Key: "ui.reduce_motion", Group: "Appearance", Label: "Reduce motion", Kind: Enum, Default: "follow-os",
		Choices: []Choice{{"follow-os", "Follow the desktop"}, {"on", "On"}, {"off", "Off"}}, Help: "Stops sliding, fading and animated artwork."},

	{Key: "ui.workspace_background", Group: "Appearance", Label: "Workspace atmosphere", Kind: Enum, Default: "live",
		Choices: []Choice{{"live", "Live artwork"}, {"still", "Still artwork"}, {"off", "Off"}},
		Help:    "Sidebar and view artwork. Live animates it, Still keeps it visible without motion, and Off hides it. Reduce motion keeps artwork still."},

	// Sidebar
	{Key: "sidebar.theme", Group: "Sidebar", Label: "Sidebar theme", Kind: Enum, Default: "leaves",
		Choices: []Choice{
			{"leaves", "Glass Leaves"}, {"orion", "Orion Dark"}, {"industrial", "Industrial Stealth"},
			{"aurora", "Aurora Flow"}, {"circuit", "Circuit Nexus"}, {"wall", "Hive Wall"},
			{"living", "Living Spine"}, {"iris", "Obsidian Iris"}, {"vault", "Hive Vault"},
			{"tidal", "Tidal Glass"}, {"scale", "Night Scale"},
		},
		Help: "Choose the sidebar's frame, selection style and artwork. Applies immediately; terminal appearance is separate."},
	{Key: "sidebar.accent", Group: "Sidebar", Label: "Accent colour", Kind: Enum, Default: "theme",
		Choices: []Choice{{"theme", "Theme default"}, {"ice", "Ice"}, {"cyan", "Cyan"}, {"gold", "Gold"}, {"violet", "Violet"}, {"green", "Green"}},
		Help:    "Tint the sidebar's lights and selection independently of its theme. Provider logos and attention colours keep their meaning."},
	{Key: "sidebar.glow", Group: "Sidebar", Label: "Glow strength", Kind: Enum, Default: "balanced",
		Choices: []Choice{{"subtle", "Subtle"}, {"balanced", "Balanced"}, {"vivid", "Vivid"}},
		Help:    "Control decorative light intensity. Workspace atmosphere and Reduce motion still control animation."},
	{Key: "sidebar.mode", Group: "Sidebar", Label: "Sidebar", Kind: Enum, Default: "pinned",
		Choices: []Choice{{"pinned", "Pinned"}, {"rail", "Icon rail"}, {"autohide", "Auto-hide"}},
		Help:    "Ctrl Shift B hides and shows it. Auto-hide opens from the left edge."},
	{Key: "sidebar.hidden", Group: "Sidebar", Kind: Bool, Default: false, NoRow: true, TOML: "-"},
	{Key: "sidebar.width", Group: "Sidebar", Label: "Width", Kind: Int, Default: 230, Min: 180, Max: 400, Step: 10,
		Help: "In px at 100 %. Or drag the sidebar's edge; double-click it to reset."},
	{Key: "sidebar.selection_effect", Group: "Sidebar", Label: "Menu selection effect", Kind: Enum, Default: "wire",
		Choices: []Choice{{"wire", "Selection light"}, {"matrix", "Selection light and Matrix"}},
		Help:    "A light follows the selected item. Matrix adds a short trail of drifting characters. Still artwork and Reduce motion turn both off."},

	// Terminals
	{Key: "terminal.preview_mode", Group: "Terminals", Label: "Default terminal preview", Kind: Enum, Default: "whole",
		Choices: []Choice{{"readable", "Readable output"}, {"whole", "Whole pane"}},
		Help:    "Whole pane shows the complete terminal, fitted to its available space. Readable output uses unscaled text with scrolling."},
	{Key: "terminal.font_family", Group: "Terminals", Label: "Font", Kind: String,
		Default: `"Hack Nerd Font", "Hack Nerd Font Mono", "Hack", "JetBrains Mono", "DejaVu Sans Mono", monospace`,
		Help:    "A CSS font list; the first one installed is used. A Nerd Font shows the agents' icons."},
	{Key: "terminal.font_size", Group: "Terminals", Label: "Font size", Kind: Float, Default: 12.0, Min: 6, Max: 48, Step: 1,
		Help: "Ctrl + and Ctrl − in a terminal zoom it alone, until Ctrl 0."},
	{Key: "terminal.scrollback", Group: "Terminals", Label: "Scrollback", Kind: Int, Default: 10000, Min: 0, Max: 1_000_000, Step: 1000,
		Help: "Lines each open terminal keeps for scrolling back in this window."},
	{Key: "terminal.copy_on_select", Group: "Terminals", Label: "Copy on select", Kind: Bool, Default: true},
	{Key: "terminal.cursor_blink", Group: "Terminals", Label: "Blink cursor", Kind: Bool, Default: true,
		Help: "Turn off for a steady cursor and fewer idle redraws. Reduce motion also keeps the cursor steady."},
	{Key: "terminal.background", Group: "Terminals", Label: "Background", Kind: Enum, Default: "live",
		Choices: []Choice{{"live", "Live hive"}, {"picture", "Still hive picture"}, {"image", "Your image"}, {"none", "None"}},
		Help:    "Live hive keeps open agent terminals visible between prompts. Light travels through the cables while an agent works."},
	// terminal.wallpaper is legacy: read only to choose Background until it is set.
	{Key: "terminal.wallpaper", Group: "Terminals", Label: "Background illustration", Kind: Bool, Default: true, NoRow: true,
		Help: "Before Background was a choice: false shows none, until Background is set."},
	{Key: "terminal.wallpaper_image", Group: "Terminals", Label: "Your image", Kind: String, Default: "", TOML: "-",
		When: "terminal.background=image",
		Help: "A PNG, JPEG, GIF or WebP up to 20 MiB. Hivemind keeps its own copy."},
	{Key: "terminal.wallpaper_opacity", Group: "Terminals", Label: "Background opacity", Kind: Float, Default: 0.35, Min: 0, Max: 0.8, Step: 0.05,
		When: "terminal.background=live|picture|image",
		Help: "0 hides the background; higher values make it more visible."},
	{Key: "terminal.background_focus", Group: "Terminals", Label: "Dim the background", Kind: Bool, Default: false,
		When: "terminal.background=live|picture|image",
		Help: "Shows the artwork at about half your chosen opacity, for long lines and split panes. The palette's Toggle Focus background switches it."},
	{Key: "terminal.line_background_fit", Group: "Terminals", Label: "Coloured lines stop at the text", Kind: Bool, Default: true,
		Help: "A diff or prompt bar ends just past its longest line instead of running to the window's edge."},
	{Key: "terminal.blend_neutral_backgrounds", Group: "Terminals", Label: "Blend dark prompt backgrounds", Kind: Bool, Default: true,
		When: "terminal.background=live|picture|image",
		Help: "Let the backdrop show through dark grey prompt panels. Coloured highlights, selections and full-screen terminal apps keep their backgrounds."},
	{Key: "terminal.line_background_opacity", Group: "Terminals", Label: "Coloured line opacity", Kind: Float, Default: 0.45, Min: 0.1, Max: 1, Step: 0.05,
		When: "terminal.background=live|picture|image",
		Help: "Backgrounds the agents paint behind whole lines, like diffs and the prompt. 1 is solid; lower lets the background through."},
	{Key: "terminal.motion", Group: "Terminals", Label: "Background animation", Kind: Enum, Default: "calm",
		Choices: []Choice{{"off", "Off"}, {"calm", "Calm"}, {"normal", "Normal"}, {"lively", "Lively"}},
		When:    "terminal.background=live",
		Help:    "How much the live hive moves. Off keeps the nodes but nothing moves; Reduce motion does the same."},
	{Key: "terminal.hive_names", Group: "Terminals", Label: "Project names on nodes", Kind: Bool, Default: true,
		When: "terminal.background=live",
		Help: "Shows each agent's folder name on its node."},
	{Key: "terminal.hive_logo", Group: "Terminals", Label: "Hivemind logo", Kind: Bool, Default: true,
		When: "terminal.background=live",
		Help: "The Hivemind mark and wordmark at the centre of the hive."},
	{Key: "terminal.hive_wordmark", Group: "Terminals", Label: "Hivemind wordmark", Kind: Enum, Default: "pulse",
		Choices: []Choice{{"pulse", "Pulse"}, {"matrix", "Matrix reveal"}, {"current", "Classic (below the hub)"}},
		When:    "terminal.background=live",
		Help:    "Pulse and Matrix reveal light the name beneath the hub's threads; Classic places it below the hub. Hivemind logo shows or hides it; animation Off and Reduce motion keep it still."},
	{Key: "terminal.hive_heartbeat", Group: "Terminals", Label: "Idle heartbeat", Kind: Bool, Default: true,
		When: "terminal.background=live",
		Help: "Keep a slow blue pulse in the hub when agents are idle. The cables stay dark until a session is active."},
	{Key: "terminal.confirm_close", Group: "Terminals", Label: "Ask before closing", Kind: Enum, Default: "running",
		Choices: []Choice{{"never", "Never"}, {"running", "When something runs"}, {"always", "Always"}},
		Help:    "A workspace tab only detaches, so it is never asked about."},

	// Agents
	// An empty defaults.agent is the first installed agent, in the order of
	// agentChoices; until something resolves it, readers treat it as claude.
	{Key: "defaults.agent", Group: "Agents", Label: "Default agent", Kind: Enum, Default: "",
		Choices: append([]Choice{{"", "First installed"}}, agentChoices...),
		Help:    "Picked first for new terminals, tasks and Continue with. First installed tries Claude Code, Codex, Copilot, then Gemini."},
	{Key: "defaults.codex_permissions", Group: "Agents", Label: "Codex session permissions", Kind: Enum, Default: "configured",
		Choices: []Choice{{"configured", "Use configured defaults"}, {"automatic", "Automatic review"}, {"ask", "Ask me"}},
		Help:    "Starting or resuming a Codex terminal uses this choice unless overridden for that session. Configured defaults inherit Codex configuration; they may enable automatic review. Administrator restrictions still apply."},
	{Key: "projects.root", Group: "Agents", Label: "Projects folder", Kind: String, Default: "", Placeholder: "~/repo, else home",
		Help: "Where the folder picker looks for projects. Empty for ~/repo when it exists, otherwise your home folder."},
	{Key: "prompts.dir", Group: "Agents", Label: "Saved prompts folder", Kind: String, Default: "", Placeholder: "~/.config/hivemind/prompts",
		Help: "Where saved prompts are kept, one Markdown file each; empty for ~/.config/hivemind/prompts. Any folder works, for example one you keep in version control."},
	{Key: "bug_hunt.model", Group: "Agents", Label: "Bug hunt model", Kind: String, Default: "",
		Pattern: `^([A-Za-z0-9][A-Za-z0-9._:/\[\]-]*)?$`,
		Help:    "Preferred OpenCode model for Leader B. Only models with a local endpoint are offered. A local service can forward requests upstream."},
	{Key: "pair.opens", Group: "Agents", Label: "Partner opens", Kind: Enum, Default: "right",
		Choices: []Choice{{"right", "To the right"}, {"down", "Below"}, {"window", "In a new window"}},
		Help:    "Where the Agent menu opens a second opinion, review, pair or council, beside a workspace pane. A terminal tab always gets a window."},
	{Key: "council.leave_out", Group: "Agents", Label: "Council members", Kind: List, Default: []string{}, Choices: councilChoices(false),
		Help: "Who the council asks; untick to leave an agent out. The synthesis is written by one of those asked."},
	{Key: "council.include", Group: "Agents", Label: "Also on the council", Kind: List, Default: []string{}, Choices: councilChoices(true),
		Help: "Agents never chosen automatically join the council only when ticked here. They answer but are never picked to write the synthesis."},
	// Startup
	{Key: "views.order", Group: "Views", Label: "Views", Kind: List, Default: []string{}, Choices: viewChoices,
		Help: "Their order in the sidebar; untick to hide one. Its g key and the palette still reach it."},
	{Key: "views.hidden", Group: "Views", Kind: List, Default: []string{}, Choices: viewChoices, NoRow: true},
	{Key: "startup.view", Group: "Startup", Label: "Open at start", Kind: Enum, Default: "overview",
		Choices: append([]Choice{{"last", "The last one used"}}, viewChoices...), Legacy: legacyViewChoices},
	{Key: "startup.last", Group: "Startup", Kind: String, Default: "", NoRow: true, TOML: "-"},
	// startup.restore is legacy: read only to choose Workspace recovery until it is set.
	{Key: "startup.restore", Group: "Startup", Label: "Automatically resume workspace", Kind: Bool, Default: false, NoRow: true},
	{Key: "startup.recovery", Group: "Startup", Label: "Workspace recovery at startup", Kind: Enum, Default: "ask",
		Choices: []Choice{{"ask", "Ask at startup"}, {"automatic", "Resume automatically"}, {"fresh", "Start fresh"}},
		Help:    "Ask which sessions to resume, resume available sessions automatically, or start without a prompt. Start fresh keeps saved sessions available for later recovery and leaves running tmux sessions untouched."},

	// Notifications
	{Key: "notify.waiting", Group: "Notifications", Label: "An agent waits for me", Kind: Bool, Default: true,
		Help: "A desktop notification when an agent needs your answer or approval."},
	{Key: "notify.task_done", Group: "Notifications", Label: "A headless run ended", Kind: Bool, Default: false},
	{Key: "notify.quota", Group: "Notifications", Label: "Quota runs out before it resets", Kind: Bool, Default: false,
		Help: "Needs quota data; for Claude, enable the statusline tap (see the README)."},
	{Key: "notify.quota_min_pct", Group: "Notifications", Label: "Quota warning from", Kind: Int, Default: 0, Min: 0, Max: 95, Step: 5,
		When: "notify.quota=true",
		Help: "% used. 0 warns whenever the pace runs out before the reset."},
	{Key: "notify.quiet_start", Group: "Notifications", Label: "Quiet from", Kind: String, Default: "", Pattern: hhmm, Help: "HH:MM; empty for never."},
	{Key: "notify.quiet_end", Group: "Notifications", Label: "Quiet until", Kind: String, Default: "", Pattern: hhmm,
		Help: "HH:MM. Both must be set; a range may cross midnight."},
	{Key: "notify.when_focused", Group: "Notifications", Label: "Also while Hivemind has focus", Kind: Bool, Default: true},

	// Keyboard
	{Key: "keyboard.leader", Group: "Keyboard", Label: "Leader key", Kind: Enum, Default: "ctrl+space",
		Choices: []Choice{{"ctrl+space", "Ctrl Space"}, {"alt+space", "Alt Space"}, {"ctrl+;", "Ctrl ;"}, {"ctrl+`", "Ctrl `"}},
		Help:    "Opens the leader menu from anywhere, a terminal included. Space on a list does too. If Ctrl Space switches your input method, pick another key. \"keys.hints\" under [keys] in config.toml wins over this."},

	// Voice: native Linux capture and local speech recognition, edited on
	// the Voice page rather than as rows.
	{Key: "voice.language", Group: "Voice", Label: "Spoken language", NoRow: true, Kind: String, Default: "en",
		Pattern: VoiceLanguage, Choices: voiceLanguages,
		Help: "The language local speech recognition listens for: a listed one, any other whisper.cpp language code, or auto to detect it."},
	{Key: "voice.input_device", Group: "Voice", Label: "Microphone", Kind: String, Default: "", NoRow: true, TOML: "-", Help: "Linux input device used for testing and dictation on this machine."},

	// Knowledge
	{Key: "brain.vault", Group: "Knowledge", Label: "Memory vault", Kind: String, Default: "~/claude-memory", Placeholder: "~/claude-memory",
		Help: "The folder of Markdown notes the agents share, ideally a git repository; ~ is your home folder, and empty means ~/claude-memory. Knowledge shows it and the sweep writes to it."},
	{Key: "brain.sweep", Group: "Knowledge", Label: "Sweep finished sessions", Kind: Bool, Default: false,
		Help: "Runs Claude Code in the background on each finished session; this uses your Claude quota or API credit. It adds what is worth keeping to the vault on its own, one git commit per note. Uncommitted changes in a file it writes (an agent's MEMORY.md, say) are committed first, in a commit of their own. Knowledge → Memories → Learning lists what was added, with undo."},
	{Key: "brain.sweep_model", Group: "Knowledge", Label: "Sweep model", Kind: String, Default: "", Placeholder: "Claude Code's default", When: "brain.sweep=true",
		Help: "Empty uses Claude Code's own default model. Or a model name or alias, such as sonnet."},
	{Key: "brain.sweep_idle_hours", Group: "Knowledge", Label: "Finished after", Kind: Int, Default: 3, Min: 1, Max: 48, Step: 1,
		Help: "Hours without activity before a session is read.", When: "brain.sweep=true"},
	{Key: "brain.sweep_per_hour", Group: "Knowledge", Label: "Sessions per hour, at most", Kind: Int, Default: 6, Min: 1, Max: 60, Step: 1, When: "brain.sweep=true",
		Help: "Caps cost when many sessions finish at once."},
	{Key: "brain.sweep_catchall_folders", Group: "Knowledge", Label: "Catch-all folders", Kind: String, Default: ".", When: "brain.sweep=true",
		Help: "Vault folders, by commas (\".\" for the root), where sessions started outside a project land, for example from your home directory. The sweep puts a fact from such a session in the project folder it is about."},
	{Key: "brain.sweep_budget_usd", Group: "Knowledge", Label: "Budget per session", Kind: Float, Default: 0.5, Min: 0.05, Max: 5, Step: 0.05,
		Help: "US dollars; a session that would cost more is stopped and marked failed.", When: "brain.sweep=true"},

	// About: shown under the version and update controls.
	{Key: "updates.check", Group: "About", Label: "Check for updates daily", Kind: Bool, Default: true,
		Help: "Once a day, asks GitHub Releases (api.github.com) whether a newer version exists. No GitHub token is sent unless GitHub rate-limits the check. Off, use Check for updates here when you want."},
}
