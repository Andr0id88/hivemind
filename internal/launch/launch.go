// Package launch is how each agent CLI is started: resumed, started with a
// first prompt, or plain, in a terminal through the user's login shell.
package launch

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/models"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/term"
)

// Request says what to start: an agent (an id in agent.IDs) or "shell", in a
// directory, optionally resuming a session.
type Request struct {
	// Private reviewed Claude checkpoint launch options, never accepted from RPC.
	ClaudeCheckpointSettings string `json:"-"`
	ClaudeSessionID          string `json:"-"`
	ClaudeExecutable         string `json:"-"`
	CodexReasoning           string `json:"codexReasoning,omitempty"`
	Kind                     string `json:"kind"`
	Dir                      string `json:"dir"`
	Name                     string `json:"name,omitempty"` // optional display name for a new tmux window
	Resume                   string `json:"resume"`
	// Prompt starts a new interactive session with this first prompt, in the
	// agent's default mode, where it asks before each action.
	Prompt string `json:"prompt"`
	// Model is passed as --model to a new agent session. Empty leaves the
	// agent's own choice, the one last picked inside it.
	Model string `json:"model"`
	// CodexReview opts this launch into Codex's workspace-sandboxed automatic
	// approval reviewer. It does not change the agent's global configuration.
	CodexReview bool `json:"codexReview"`
	// CodexPermission explicitly overrides the legacy bool when set. Empty is resolved
	// by the launcher from Hivemind defaults; configured leaves native config intact.
	CodexPermission string `json:"codexPermission,omitempty"`
	// An issue launch retains the configuration reviewed in its original checkout.
	PermissionRevision  string `json:"permissionRevision,omitempty"`
	PermissionReviewDir string `json:"permissionReviewDir,omitempty"`
	// PromptFile holds a prompt too long for a command line (see Spill).
	// Never from JSON: the window must not name a file to read.
	PromptFile string `json:"-"`
	// AddDirs are directories the agent may also write, beside Dir: a
	// handover's own directory. Never from JSON.
	AddDirs []string `json:"-"`
	// Continue starts the agent on the latest conversation in Dir, by the
	// agent's own choice (see Continue). Workspace recovery sets it only
	// after the user picked that action. Never from JSON.
	Continue bool `json:"-"`
	// OpencodeSessionID names a new opencode session before it starts
	// (opencode --session), so live detection reads it from the command
	// line. Picked by PickSession, never accepted from RPC.
	OpencodeSessionID string `json:"-"`
}

// SpillAt is the longest prompt put on a command line as it is. tmux takes
// one command of 16 KiB at most, and the prompt is quoted twice on its way.
const SpillAt = 4 << 10

// Spill moves a long prompt into a file of its own in dir (0600), which the
// login shell reads into the agent's argument: the command stays short.
// Files there older than a day are removed. Every launch path spills, so a
// new opencode session's id is picked here too (PickSession).
func Spill(r Request, dir string) (Request, error) {
	r = PickSession(r)
	if len(r.Prompt) <= SpillAt {
		return r, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return r, err
	}
	if es, err := os.ReadDir(dir); err == nil {
		for _, e := range es {
			if fi, err := e.Info(); err == nil && strings.HasPrefix(e.Name(), "prompt-") && time.Since(fi.ModTime()) > 24*time.Hour {
				os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	f, err := os.CreateTemp(dir, "prompt-*.txt") // 0600
	if err != nil {
		return r, err
	}
	_, werr := f.WriteString(r.Prompt)
	if err := f.Close(); werr != nil || err != nil {
		os.Remove(f.Name())
		return r, errors.Join(werr, err)
	}
	r.PromptFile, r.Prompt = f.Name(), ""
	return r, nil
}

// ErrNoAddDirs refuses a launch that needs another writable folder for an
// agent with no flag for one.
var ErrNoAddDirs = errors.New("opencode cannot be given extra folders")

// CheckAddDirs is ErrNoAddDirs for an agent that cannot be given another
// writable folder, nil for one that can. Handover and team need one, so they
// refuse such an agent before anything starts.
func CheckAddDirs(kind string) error {
	if kind == "opencode" {
		return ErrNoAddDirs
	}
	return nil
}

// opencodeSessionID is the shape of a pre-chosen opencode session id: opencode
// requires the "ses" prefix (verified against opencode 2.5.0).
var opencodeSessionID = regexp.MustCompile(`^ses_[A-Za-z0-9]{8,64}$`)

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// NewOpencodeSessionID is a fresh opencode session id: "ses_" and 26
// random base62 characters.
func NewOpencodeSessionID() string {
	b := make([]byte, 26)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(base62))))
		if err != nil {
			panic(err) // crypto/rand does not fail on supported platforms
		}
		b[i] = base62[n.Int64()]
	}
	return "ses_" + string(b)
}

// PickSession gives a new opencode session its id up front; a resume, a
// continue, another agent or an id already chosen is left as it is.
func PickSession(r Request) Request {
	if r.Kind == "opencode" && r.Resume == "" && !r.Continue && r.OpencodeSessionID == "" {
		r.OpencodeSessionID = NewOpencodeSessionID()
	}
	return r
}

// Conversation is the session a request starts or resumes, when known
// before it runs.
func Conversation(r Request) string {
	if r.Resume != "" {
		return r.Resume
	}
	return r.OpencodeSessionID
}

// Command is a program to run in a directory.
type Command struct {
	Dir  string   `json:"dir"`
	Argv []string `json:"argv"`
}

// Shell renders the command for a terminal: cd, then the program.
func (c Command) Shell() string {
	if c.Dir == "" {
		return shell.Join(c.Argv)
	}
	return "cd " + shell.Quote(c.Dir) + " && " + shell.Join(c.Argv)
}

// Resume is how each CLI resumes a session, as aifzf runs it.
func Resume(agentID, id, dir string) Command {
	// Shell quoting keeps an ID in one argument, but the CLI can still
	// parse a leading dash as an option. Keep provider IDs opaque otherwise.
	if id == "" || strings.HasPrefix(id, "-") || strings.ContainsAny(id, "\x00\r\n") {
		return Command{}
	}
	switch agentID {
	case "claude":
		return Command{Dir: dir, Argv: []string{"claude", "-r", id}}
	case "codex":
		return Command{Dir: dir, Argv: append(InteractiveArgv(agentID), "resume", id)}
	case "copilot":
		return Command{Dir: dir, Argv: []string{"copilot", "--resume=" + id}}
	case "gemini":
		return Command{Dir: dir, Argv: []string{"agy", "--conversation", id}}
	case "opencode":
		return Command{Dir: dir, Argv: append(InteractiveArgv(agentID), "--session", id)}
	}
	return Command{Dir: dir}
}

// Continue is how a CLI continues the latest conversation in dir, for an
// agent whose conversation id Hivemind cannot always know: agy has no flag
// to choose one at launch. The agent picks the conversation, so this is
// only ever run as the user's explicit choice, never in place of Resume.
// Empty for an agent without one.
func Continue(agentID, dir string) Command {
	switch agentID {
	case "gemini":
		return Command{Dir: dir, Argv: []string{"agy", "-c"}}
	case "opencode":
		return Command{Dir: dir, Argv: append(InteractiveArgv(agentID), "--continue")}
	}
	return Command{Dir: dir}
}

// FirstPrompt is how each CLI takes a first prompt and stays interactive,
// per its --help: a positional after "--" for claude and codex,
// --interactive= for copilot (its -p would run headless), -i for agy,
// --prompt for opencode (its positional is the project directory).
func FirstPrompt(kind, prompt string) []string {
	switch kind {
	case "copilot":
		return []string{"--interactive=" + prompt}
	case "gemini":
		return []string{"-i", prompt}
	case "opencode":
		return []string{"--prompt", prompt}
	}
	return []string{"--", prompt}
}

// InteractiveArgv is the command that starts an agent: its binary, and for
// Codex the flag that keeps its output in terminal scrollback, including
// when it runs inside the tmux workspace.
func InteractiveArgv(kind string) []string {
	if kind == "codex" {
		return []string{kind, "--no-alt-screen"}
	}
	if b := agent.Binary(kind); b != "" {
		// Use the OpenCode binary the app detected, including an installation
		// outside PATH. Otherwise let the login shell try its own PATH.
		if kind == "opencode" {
			if path, err := agent.LookPath(b); err == nil {
				return []string{path}
			}
		}
		return []string{b}
	}
	return []string{kind}
}

// Supports reports whether an agent can be started in a terminal here. An
// agent in the registry without a launch is refused with its name, never
// started as a guessed command.
func Supports(kind string) bool {
	switch kind {
	case "claude", "codex", "copilot", "gemini", "opencode":
		return true
	}
	return false
}

func known(kind string) (string, error) {
	if kind == "shell" {
		return "Shell", nil
	}
	if !slices.Contains(agent.IDs, kind) {
		return "", fmt.Errorf("unknown terminal kind %q", kind)
	}
	if !Supports(kind) {
		return "", fmt.Errorf("%s cannot be started from Hivemind yet", agent.DisplayName(kind))
	}
	return agent.DisplayName(kind), nil
}

// setTerm runs after the login profile: a profile that exports its own TERM
// (for the terminal it is usually read in) must not decide what a program
// here believes it draws on. Two exports, one name each, so fish (whose
// export takes one) reads it too.
func termExport(name string) string {
	if name == "" {
		return ""
	}
	return "export TERM=" + shell.Quote(name) + "; export COLORTERM=truecolor; "
}

// setTerm is the export for a tab, whose terminal is xterm.js.
var setTerm = termExport("xterm-256color")

// posix reports whether a login shell reads "export X=y; exec …": the
// Bourne family and fish. csh and nushell do not, and keep the plain launch.
func posix(loginShell string) bool {
	switch filepath.Base(loginShell) {
	case "sh", "bash", "zsh", "dash", "ksh", "mksh", "ash", "yash", "fish":
		return true
	}
	return false
}

// Terminal turns a request into what a tab runs: its terminal is xterm.js.
func Terminal(r Request, loginShell, home string) (term.Spec, error) {
	return WithTerm(r, loginShell, home, "xterm-256color")
}

// WithTerm is Terminal for a terminal of another type: inside tmux, the pane's
// own default-terminal. termName "" leaves TERM to the profile. Agents start
// through the user's login shell so they find the PATH a desktop launcher
// does not pass on.
func WithTerm(r Request, loginShell, home, termName string) (term.Spec, error) {
	name, err := known(r.Kind)
	if err != nil {
		return term.Spec{}, err
	}
	if loginShell == "" {
		loginShell = "/bin/sh"
	}
	dir, err := ResolveDir(r.Dir, home)
	if err != nil {
		return term.Spec{}, err
	}
	fix := ""
	if posix(loginShell) {
		fix = termExport(termName)
	}
	if r.Model != "" && (r.Kind == "shell" || !ValidModel(r.Model)) {
		return term.Spec{}, fmt.Errorf("model %q is not a model name", r.Model)
	}
	if (r.CodexReview || r.CodexPermission != "") && r.Kind != "codex" {
		return term.Spec{}, errors.New("automatic approval review is a Codex launch option")
	}
	if r.CodexReasoning != "" {
		if r.Kind != "codex" {
			return term.Spec{}, errors.New("reasoning selection is only available for Codex")
		}
		if err := models.ValidateCodexReasoning(agent.ConfigHomes(), r.Model, r.CodexReasoning); err != nil {
			return term.Spec{}, err
		}
		if r.Resume != "" {
			return term.Spec{}, errors.New("explicit reasoning for provider conversation resume is not supported; start the reviewed task prompt instead")
		}
	}
	if r.OpencodeSessionID != "" && (r.Kind != "opencode" || r.Resume != "" || r.Continue || !opencodeSessionID.MatchString(r.OpencodeSessionID)) {
		return term.Spec{}, errors.New("a chosen session id is only for a new opencode session, in opencode's own shape")
	}
	title := name + " · " + filepath.Base(dir)
	if r.Continue {
		argv := Continue(r.Kind, "").Argv
		if len(argv) == 0 {
			return term.Spec{}, fmt.Errorf("%s cannot continue the latest conversation in a folder", name)
		}
		if r.Resume != "" || r.Prompt != "" || r.PromptFile != "" || r.Model != "" || len(r.AddDirs) > 0 {
			return term.Spec{}, errors.New("continuing the latest conversation takes no conversation id, prompt, model or additional directories")
		}
		title = name + " · continue latest"
		return term.Spec{Title: title, Dir: dir, Argv: []string{loginShell, "-lc", fix + "exec " + shell.Join(argv)}}, nil
	}
	if r.Kind == "shell" {
		if fix == "" {
			return term.Spec{Title: title, Dir: dir, Argv: []string{loginShell, "-l"}}, nil
		}
		// The profile runs once (-l), TERM is put right, and an interactive
		// shell takes over. The shell by its path, not "$0": fish has no $0.
		return term.Spec{Title: title, Dir: dir, Argv: []string{loginShell, "-lc", fix + "exec " + shell.Quote(loginShell)}}, nil
	}
	permissionFlags, err := CodexPermissionArgs(r)
	if err != nil {
		return term.Spec{}, err
	}
	argv := append(InteractiveArgv(r.Kind), permissionFlags...)
	if r.ClaudeCheckpointSettings != "" || r.ClaudeSessionID != "" || r.ClaudeExecutable != "" {
		if r.Kind != "claude" || r.Resume != "" || !filepath.IsAbs(r.ClaudeCheckpointSettings) || !filepath.IsAbs(r.ClaudeExecutable) || !checkpointSessionID.MatchString(r.ClaudeSessionID) {
			return term.Spec{}, errors.New("automatic checkpoints require a reviewed fresh Claude session with absolute settings and executable paths")
		}
		argv[0] = r.ClaudeExecutable
		argv = append(argv, "--settings", r.ClaudeCheckpointSettings, "--session-id", r.ClaudeSessionID)
	}
	if r.OpencodeSessionID != "" {
		argv = append(argv, "--session", r.OpencodeSessionID)
	}
	if r.CodexReasoning != "" {
		argv = append(argv, "-c", "model_reasoning_effort="+strconv.Quote(r.CodexReasoning))
	}
	if r.Model != "" && r.Kind == "opencode" && r.Resume == "" && !r.Continue {
		// Only "opencode run" accepts --model in v2.5. The interactive
		// server must start in this environment to see a per-launch default.
		content := `OPENCODE_CONFIG_CONTENT={"model":` + strconv.Quote(r.Model) + `}`
		argv = append([]string{"env", content}, argv...)
		argv = append(argv, "--standalone")
	} else if r.Model != "" {
		argv = append(argv, "--model", r.Model)
	}
	if len(r.AddDirs) > 0 {
		if err := CheckAddDirs(r.Kind); err != nil {
			return term.Spec{}, err
		}
	}
	for _, d := range r.AddDirs {
		if !filepath.IsAbs(d) {
			return term.Spec{}, fmt.Errorf("--add-dir %q is not an absolute path", d)
		}
		argv = append(argv, "--add-dir", d)
	}
	switch {
	case r.Resume != "":
		argv = Resume(r.Kind, r.Resume, "").Argv
		if len(argv) == 0 {
			return term.Spec{}, errors.New("invalid conversation ID for resume")
		}
		if r.Kind == "codex" {
			argv = append(append(InteractiveArgv(r.Kind), permissionFlags...), "resume", r.Resume)
		}
		title = name + " · resume " + Short(r.Resume)
	case r.PromptFile != "" && posix(loginShell):
		// The shell reads the file into the one argument; the command line
		// holds only its name.
		read := `"$(cat ` + shell.Quote(r.PromptFile) + `)"`
		cmd := shell.Join(argv) + " -- " + read
		switch r.Kind {
		case "copilot":
			cmd = shell.Join(argv) + " --interactive=" + read
		case "gemini":
			cmd = shell.Join(argv) + " -i " + read
		case "opencode":
			cmd = shell.Join(argv) + " --prompt " + read
		}
		return term.Spec{Title: title, Dir: dir, Argv: []string{loginShell, "-lc", fix + "exec " + cmd}}, nil
	case r.PromptFile != "":
		// A shell that cannot read it so: the prompt inline, as before.
		b, err := os.ReadFile(r.PromptFile)
		if err != nil {
			return term.Spec{}, err
		}
		r.Prompt = string(b)
		fallthrough
	case r.Prompt != "":
		argv = append(argv, FirstPrompt(r.Kind, r.Prompt)...)
	}
	return term.Spec{Title: title, Dir: dir, Argv: []string{loginShell, "-lc", fix + "exec " + shell.Join(argv)}}, nil
}

// modelName is what a model is called, "opus", "gpt-5.5-codex" or
// "claude-opus-5-5[1m]": never a flag, never anything a shell reads.
var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/\[\]-]*$`)

var checkpointSessionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// ResolveDir expands ~ and resolves a relative path against home, not
// against wherever the app happened to start, and requires a directory.
func ResolveDir(in, home string) (string, error) {
	dir := strings.TrimSpace(in)
	switch {
	case dir == "" || dir == "~":
		dir = home
	case strings.HasPrefix(dir, "~/"):
		dir = filepath.Join(home, dir[2:])
	case !filepath.IsAbs(dir):
		dir = filepath.Join(home, dir)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	return dir, nil
}

// Short is a session id cut to its first 8 characters, for titles.
func Short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// CodexPermissionArgs never disables sandboxing or approval prompts.
func CodexPermissionArgs(r Request) ([]string, error) {
	mode := r.CodexPermission
	if mode == "" && r.CodexReview {
		mode = "automatic"
	}
	switch mode {
	case "", "configured":
		return nil, nil
	case "automatic":
		return []string{"--approve-for-me"}, nil
	case "ask":
		return []string{"--sandbox", "workspace-write", "--ask-for-approval", "on-request", "-c", `approvals_reviewer="user"`}, nil
	default:
		return nil, fmt.Errorf("unsupported Codex permission choice %q", mode)
	}
}

// ValidModel is shared by launch planners before any task is created.
func ValidModel(name string) bool { return name == "" || modelName.MatchString(name) }
