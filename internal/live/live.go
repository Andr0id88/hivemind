// Package live finds the agent sessions that are running right now, and the
// tmux pane each one is in, so a session that is already open is jumped to
// rather than resumed a second time.
//
// It is aifzf's live_panes, read from /proc instead of ps and lsof. Claude
// Code and Copilot CLI export their session id to their environment; Codex
// exports none, so a running codex is matched to the one session in its
// directory that was touched after it started -- and to none if there are
// two, because a wrong pane is worse than no pane. Antigravity's agy is
// named only by the presence lock it holds (antigravity.go), and never
// matched by its directory.
package live

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// sessionEnv is the variable each CLI exports its session id in.
var sessionEnv = map[string]string{
	"claude":  "CLAUDE_CODE_SESSION_ID",
	"copilot": "COPILOT_AGENT_SESSION_ID",
}

// Proc is one running agent CLI.
type Proc struct {
	PID     int
	Agent   string
	Cwd     string
	TTY     string // /dev/pts/N, empty if none
	Start   time.Time
	Session string // from the environment, empty for codex; agy's from the lock it holds
}

// Pane is a tmux pane.
type Pane struct {
	Session string `json:"session"`
	Window  string `json:"window"`
	ID      string `json:"id"`
	// Socket is the tmux server the pane belongs to: empty for the user's
	// own, "hivemind" for the app's workspace.
	Socket string `json:"socket,omitempty"`
}

// Live is a running session.
type Live struct {
	PID          int       `json:"pid"`
	Pane         *Pane     `json:"pane,omitempty"`
	Start        time.Time `json:"-"`                   // when the process started
	Cwd          string    `json:"-"`                   // where it runs: a new session's project before it has a transcript
	Discovery    string    `json:"discovery,omitempty"` // codex-daemon has no verified terminal mapping
	Stale        bool      `json:"stale,omitempty"`     // last known metadata after a failed discovery read
	RuntimeState string    `json:"-"`                   // explicit daemon status, never inferred from shared child processes
}

// Candidate is a session that might be the one a codex process is running.
type Candidate struct {
	Agent, ID, Project string
	Last               time.Time
}

// Supports reports whether Classify recognises an agent's processes. Keep it
// beside Classify: an agent added there is added here.
func Supports(agentID string) bool {
	switch agentID {
	case "claude", "codex", "copilot", "gemini", "opencode":
		return true
	}
	return false
}

// Classify names the agent a process is, from its comm and command line.
// Copilot runs as a node script, so comm alone does not find it.
func Classify(comm, args string) string {
	switch {
	case strings.Contains(args, "@github/copilot"):
		return "copilot"
	case comm == "claude" || hasBin(args, "claude"):
		return "claude"
	case comm == "codex" || hasBin(args, "codex"):
		if codexServer(args) {
			return ""
		}
		return "codex"
	case comm == "agy":
		// Not by its path: agy runs shell commands through a copy of
		// itself started as /proc/self/exe (comm "exe"), whose command
		// line is the bare agy path.
		return "gemini"
	case comm == "opencode" || hasBin(args, "opencode"):
		// Background services and one-shot commands have no terminal to resume.
		if opencodeNonInteractive(args) {
			return ""
		}
		return "opencode"
	}
	return ""
}

// matchedByFolder reports whether an agent's process without a session of
// its own may be matched to the one session in its directory. Not agy's:
// its conversation is taken only from the process itself.
func matchedByFolder(agentID string) bool { return agentID != "gemini" }

func opencodeNonInteractive(args string) bool {
	w := strings.Fields(args)
	// Only global flags can precede a command. Stop at any TUI
	// argument, especially a prompt containing a subcommand name.
	for i := 1; i < len(w); i++ {
		switch w[i] {
		case "--print-logs", "--wizard":
			continue
		case "--log-level":
			i++
		case "serve", "service", "run", "web", "acp", "api", "debug", "models", "session", "auth", "mcp", "plugin", "stats", "reload", "machine", "pair", "upgrade", "update", "uninstall", "--version", "-v", "--help", "-h", "--completions":
			return true
		default:
			if !strings.HasPrefix(w[i], "--log-level=") {
				return false
			}
		}
	}
	return false
}

func codexServer(args string) bool {
	w := strings.Fields(args)
	return len(w) > 1 && w[1] == "app-server"
}

// hasBin reports whether the first word of args is a path ending in /name.
func hasBin(args, name string) bool {
	first, _, _ := strings.Cut(args, " ")
	return strings.HasSuffix(first, "/"+name)
}

// ParsePanes reads `tmux list-panes -a -F "#{pane_tty} #{session_name}
// #{window_id} #{pane_id}"`.
func ParsePanes(out string) map[string]Pane {
	panes := map[string]Pane{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 4 {
			panes[f[0]] = Pane{Session: f[1], Window: f[2], ID: f[3]}
		}
	}
	return panes
}

// Match ties processes to sessions, keyed "agent/session".
func Match(procs []Proc, panes map[string]Pane, candidates []Candidate) map[string]Live {
	out := map[string]Live{}
	pane := func(p Proc) *Pane {
		if pn, ok := panes[p.TTY]; ok {
			return &pn
		}
		return nil
	}
	var orphans []Proc
	for _, p := range procs {
		if p.Session != "" {
			out[p.Agent+"/"+p.Session] = Live{PID: p.PID, Pane: pane(p), Start: p.Start, Cwd: p.Cwd}
		} else if matchedByFolder(p.Agent) {
			orphans = append(orphans, p)
		}
	}
	// The single unclaimed session in the same directory touched since the
	// process started. Two processes claiming the same session claim none.
	claims := map[string][]Proc{}
	for _, p := range orphans {
		var found []Candidate
		for _, c := range candidates {
			if c.Agent == p.Agent && c.Project == p.Cwd && !c.Last.Before(p.Start) {
				if _, taken := out[c.Agent+"/"+c.ID]; !taken {
					found = append(found, c)
				}
			}
		}
		if len(found) == 1 {
			k := found[0].Agent + "/" + found[0].ID
			claims[k] = append(claims[k], p)
		}
	}
	for k, ps := range claims {
		if len(ps) == 1 {
			out[k] = Live{PID: ps[0].PID, Pane: pane(ps[0]), Start: ps[0].Start, Cwd: ps[0].Cwd}
		}
	}
	return out
}

// Scan finds the running agent CLIs of this user.
func Scan() []Proc {
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	boot := bootTime()
	children := map[int][]int{}
	type raw struct {
		pid   int
		agent string
		start uint64
		args  string
	}
	var found []raw
	for _, d := range dirs {
		pid, err := strconv.Atoi(filepath.Base(d))
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(d + "/stat")
		if err != nil {
			continue
		}
		ppid, start, ok := parseStat(stat)
		if !ok {
			continue
		}
		children[ppid] = append(children[ppid], pid)
		comm, _ := os.ReadFile(d + "/comm")
		cmdline, _ := os.ReadFile(d + "/cmdline")
		args := string(bytes.ReplaceAll(bytes.TrimRight(cmdline, "\x00"), []byte{0}, []byte(" ")))
		if a := Classify(strings.TrimSpace(string(comm)), args); a != "" {
			found = append(found, raw{pid, a, start, args})
		}
	}
	var out []Proc
	agyRoot := ""
	for _, r := range found {
		d := "/proc/" + strconv.Itoa(r.pid)
		cwd, _ := os.Readlink(d + "/cwd")
		tty, _ := os.Readlink(d + "/fd/0")
		if !strings.HasPrefix(tty, "/dev/pts/") && !strings.HasPrefix(tty, "/dev/tty") {
			tty = ""
		}
		p := Proc{PID: r.pid, Agent: r.agent, Cwd: cwd, TTY: tty, Start: boot.Add(time.Duration(r.start) * time.Second / clockTicks)}
		env := ""
		if v := sessionEnv[r.agent]; v != "" {
			// Usually in the CLI's own environment; otherwise in what it
			// exported to the shells and servers it spawned.
			for _, pid := range append([]int{r.pid}, children[r.pid]...) {
				if id := envVar(pid, v); id != "" {
					env = id
					break
				}
			}
		}
		file := ""
		if r.agent == "claude" {
			file = claudeSessionFile(claudeSessionsDir(), r.pid, r.start)
		}
		p.Session = pickSession(r.agent, env, sessionFromArgs(r.agent, r.args), file)
		if r.agent == "gemini" {
			if agyRoot == "" {
				agyRoot = antigravityRoot(agent.ConfigHomes().Antigravity)
			}
			p.Session = antigravityConversation(d+"/fd", agyRoot)
		}
		out = append(out, p)
	}
	return out
}

var sessionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// opencodeSessionID is an opencode session id, "ses_" first: one it made,
// or one Hivemind picked for a new session (launch.NewOpencodeSessionID).
var opencodeSessionID = regexp.MustCompile(`^ses_[A-Za-z0-9]{8,64}$`)

// sessionFromArgs is the session a command line resumes: claude -r <id>,
// --resume <id> or --resume=<id>, codex resume <id>, opencode -s/--session
// <id> (also a new session Hivemind named up front). Only an id counts:
// claude -r alone opens a picker, and -r with a word searches.
func sessionFromArgs(agent, args string) string {
	w := strings.Fields(args)
	id := func(i int) string {
		if i < len(w) && sessionID.MatchString(w[i]) {
			return w[i]
		}
		return ""
	}
	switch agent {
	case "claude":
		for i, a := range w {
			if a == "-r" || a == "--resume" {
				return id(i + 1)
			}
			if v, ok := strings.CutPrefix(a, "--resume="); ok && sessionID.MatchString(v) {
				return v
			}
		}
	case "codex":
		for i := 1; i < len(w); i++ {
			if strings.HasPrefix(w[i], "-") {
				continue
			}
			if w[i] == "resume" {
				return id(i + 1)
			}
			return "" // another subcommand, or a prompt
		}
	case "opencode":
		for i, a := range w {
			if a == "--prompt" || a == "-p" || strings.HasPrefix(a, "--prompt=") || strings.HasPrefix(a, "-p=") || a == "--" {
				return "" // the rest is the prompt's words, not flags
			}
			if a == "-s" || a == "--session" {
				if i+1 < len(w) && opencodeSessionID.MatchString(w[i+1]) {
					return w[i+1]
				}
				return ""
			}
			for _, f := range []string{"-s=", "--session="} {
				if v, ok := strings.CutPrefix(a, f); ok && opencodeSessionID.MatchString(v) {
					return v
				}
			}
		}
	}
	return ""
}

// Panes lists tmux panes by tty, or none if tmux is not running.
func Panes() map[string]Pane {
	out, err := exec.Command("tmux", "list-panes", "-a", "-F", "#{pane_tty} #{session_name} #{window_id} #{pane_id}").Output()
	if err != nil {
		return map[string]Pane{}
	}
	return ParsePanes(string(out))
}

// JumpCommand switches the most recent tmux client of the pane's server to
// the pane.
func JumpCommand(p Pane) [][]string {
	t := []string{"tmux"}
	if p.Socket != "" {
		t = append(t, "-L", p.Socket)
	}
	cmd := func(a ...string) []string { return append(append([]string{}, t...), a...) }
	return [][]string{
		cmd("switch-client", "-t", p.Session),
		cmd("select-window", "-t", p.Window),
		cmd("select-pane", "-t", p.ID),
	}
}

// clockTicks is USER_HZ, which Linux fixes at 100 for /proc.
const clockTicks = 100

func parseStat(b []byte) (ppid int, start uint64, ok bool) {
	// comm is in parentheses and may contain spaces; fields follow the last ')'.
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return 0, 0, false
	}
	f := strings.Fields(string(b[i+1:]))
	// f[0] is state (field 3), so ppid is field 4 and starttime field 22.
	if len(f) < 20 {
		return 0, 0, false
	}
	pp, err1 := strconv.Atoi(f[1])
	st, err2 := strconv.ParseUint(f[19], 10, 64)
	return pp, st, err1 == nil && err2 == nil
}

func bootTime() time.Time {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return time.Time{}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "btime "); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				return time.Unix(n, 0)
			}
		}
	}
	return time.Time{}
}

func envVar(pid int, name string) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	if err != nil {
		return "" // gone, or another user's
	}
	for _, kv := range bytes.Split(b, []byte{0}) {
		if v, ok := bytes.CutPrefix(kv, []byte(name+"=")); ok {
			return string(v)
		}
	}
	return ""
}

// Tree is the process table at one moment: who started whom, and when.
type Tree struct {
	Children map[int][]int
	Started  map[int]time.Time
}

// ReadTree reads /proc once; a caller asking about several processes in
// one pass reads it once for all of them.
func ReadTree() Tree {
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	boot := bootTime()
	t := Tree{Children: map[int][]int{}, Started: map[int]time.Time{}}
	for _, d := range dirs {
		p, err := strconv.Atoi(filepath.Base(d))
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(d + "/stat")
		if err != nil {
			continue
		}
		ppid, start, ok := parseStat(stat)
		if !ok {
			continue
		}
		t.Children[ppid] = append(t.Children[ppid], p)
		t.Started[p] = boot.Add(time.Duration(start) * time.Second / clockTicks)
	}
	return t
}

// SpawnedAfter reports whether pid started a process after at: the shell a
// tool call runs. Only chains of processes all started after at count, so the
// MCP servers an agent keeps all session, and the jobs a background shell
// started earlier keeps spawning, do not make a stuck call look like work.
func (t Tree) SpawnedAfter(pid int, at time.Time) bool {
	queue := append([]int{}, t.Children[pid]...)
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if t.Started[c].After(at) {
			return true
		}
	}
	return false
}

// SpawnedAfter is Tree.SpawnedAfter on a fresh read of /proc.
func SpawnedAfter(pid int, at time.Time) bool { return ReadTree().SpawnedAfter(pid, at) }

// claudeSessionsDir is where Claude Code keeps a file per running process,
// <pid>.json, naming the session it runs from the moment it starts.
func claudeSessionsDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "sessions")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".claude", "sessions")
}

// claudeSessionFile is the session in dir/<pid>.json, when that file is this
// process's: the same pid and the same kernel start time (procStart is
// /proc/<pid>/stat's), so a file left by an earlier process that had the
// pid does not count. "" otherwise.
func claudeSessionFile(dir string, pid int, start uint64) string {
	b, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(pid)+".json"))
	if err != nil {
		return ""
	}
	var f struct {
		PID       int             `json:"pid"`
		SessionID string          `json:"sessionId"`
		ProcStart json.RawMessage `json:"procStart"` // a string as Claude Code 2.1 writes it; a number is taken too
	}
	if json.Unmarshal(b, &f) != nil || f.PID != pid || !sessionID.MatchString(f.SessionID) {
		return ""
	}
	if ps, err := strconv.ParseUint(strings.Trim(string(f.ProcStart), `"`), 10, 64); err != nil || ps != start {
		return ""
	}
	return f.SessionID
}

// pickSession is the session a process runs, from what names it: for
// Claude, Claude Code's own file for the process first, since the
// environment can be inherited (a claude started inside another Claude's
// shell carries that one's id); then the environment, which a CLI exports
// to what it starts; then a resumed session on the command line (codex
// never names it elsewhere).
func pickSession(agentID, env, args, file string) string {
	if agentID == "claude" && file != "" {
		return file
	}
	if env != "" {
		return env
	}
	return args
}
