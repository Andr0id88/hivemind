// Package hive runs a prompt on an agent headlessly: the roadmap's `run`
// capability, and the ground the routing and pipelines stand on.
//
// Every run is read-only, in each CLI's own read-only mode, with flags taken
// from each binary's --help on 2026-09-30 (Copilot's from its bundle, since
// running copilot writes a session):
//
//	claude -p --permission-mode plan --restricted --strict-mcp-config --output-format json -- <prompt>
//	codex exec --sandbox read-only -c mcp_servers={} --skip-git-repo-check -C <dir> -o <file> -- <prompt>
//	copilot --prompt=<prompt> --silent --no-ask-user --disable-builtin-mcps --disable-mcp-server <each>
//
// OpenCode 2 uses a standalone run with a private configuration, no project
// config, MCP or plugins, and only read, grep, glob and list permitted.
// See opencodeEnv and the realagents tests for the isolation checks.
//
// Read-only has to cover more than the file tools. Claude's --restricted
// drops the tools that run code and ignores user, project and local
// settings, so no hook from a cloned repo runs; --strict-mcp-config keeps its
// .mcp.json from starting servers. Codex runs no hook it has not been told to
// trust, and its MCP servers are emptied for the run. Copilot gets no
// --allow-tool, so a tool needing permission is denied; it loads repo hooks
// only in trusted folders, and the opt-in variable is removed; its MCP
// servers are disabled by name. The prompt goes after "--" (or as the
// value of --prompt=), so one that starts with "-" is not read as a flag.
//
// The agent binary is resolved to an absolute path and executed directly,
// never through a shell: a login shell would source the user's profile, and
// the prompt is an argument, not a command line.
package hive

import (
	"bytes"
	"context"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	agentpkg "github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
)

// Status of a run.
type Status string

const (
	Running   Status = "running"
	Done      Status = "done"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
)

// Spec is what to run.
type Spec struct {
	Agent  string `json:"agent"`
	Dir    string `json:"dir"`
	Prompt string `json:"prompt"`
	// Model selects the model for all supported agents. Extra and Stdin are
	// Claude-only: flags after the read-only ones, and the prompt on stdin
	// instead of argv
	// (one argument is capped at 128 KiB).
	Model string   `json:"model,omitempty"`
	Extra []string `json:"extra,omitempty"`
	Stdin bool     `json:"stdin,omitempty"`
	// Ephemeral is a run the app makes for itself (the brain sweep's): it
	// is never written to the store and never in List, so neither the Hive
	// view nor the notifier sees it; its prompt is dropped once the agent
	// has it, and Wait forgets the run once it has ended. The window cannot
	// set it.
	Ephemeral bool `json:"-"`
	// Set only by StartLocalOpencode. Never persisted in a run or returned to the window.
	opencodeConfig []byte
}

// Run is one headless run.
type Run struct {
	ID       string    `json:"id"`
	Agent    string    `json:"agent"`
	Dir      string    `json:"dir"`
	Prompt   string    `json:"prompt"`
	Argv     []string  `json:"argv"`
	Status   Status    `json:"status"`
	Started  time.Time `json:"started"`
	Ended    time.Time `json:"ended,omitzero"`
	ExitCode int       `json:"exitCode"`
	Output   string    `json:"output"`
	Error    string    `json:"error,omitempty"`
	Session  string    `json:"session,omitempty"`
	// CostUSD and Structured are Claude's total_cost_usd and structured_output.
	CostUSD    float64         `json:"costUsd,omitempty"`
	Structured json.RawMessage `json:"structured,omitempty"`
	// stdin: the prompt goes to the agent's stdin. Kept in memory only.
	stdin bool
	// ephemeral: see Spec.Ephemeral.
	ephemeral bool
	// Why says what started it: "manual", or a routing or pipeline note.
	Why string `json:"why,omitempty"`
}

// Timeout bounds a run.
const Timeout = 20 * time.Minute

// maxOutput bounds what a run keeps of its output.
const maxOutput = 1 << 20

// Runner starts and remembers runs.
type Runner struct {
	Store string            // directory of run records
	Bin   map[string]string // agent → absolute binary path; resolved on first use when empty
	// CopilotServers names Copilot's configured MCP servers, to disable them
	// for a run. Nil means none.
	CopilotServers func() []string
	OpencodeConfig string // override for the user's opencode config directory

	binMu  sync.Mutex
	misses map[string]time.Time // agents not found, and when: looked up again after missTTL
	lookup func(string) (string, error)

	mu         sync.Mutex
	runs       map[string]*Run
	cancels    map[string]context.CancelFunc
	loaded     bool
	seq        int
	restarting bool
}

func (r *Runner) init() {
	if r.runs == nil {
		r.runs, r.cancels = map[string]*Run{}, map[string]context.CancelFunc{}
	}
	if !r.loaded {
		r.loaded = true
		files, _ := filepath.Glob(filepath.Join(r.Store, "*.json"))
		for _, f := range files {
			var run Run
			if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &run) == nil {
				if run.Status == Running {
					run.Status, run.Error = Failed, "the app stopped while this ran"
				}
				r.runs[run.ID] = &run
			}
		}
	}
}

// resolve uses the same executable lookup as the adapter, with a login
// shell as a last resort for commands only available in that environment.
// missTTL is how long "not installed" is believed: finding a missing agent
// can mean a login shell, and the view asks every few seconds.
const missTTL = time.Minute

func (r *Runner) resolve(agent string) (string, error) {
	r.binMu.Lock()
	p := r.Bin[agent]
	missed, isMiss := r.misses[agent]
	r.binMu.Unlock()
	if p != "" {
		return p, nil
	}
	if isMiss && time.Since(missed) < missTTL {
		return "", fmt.Errorf("%s is not installed (not on PATH)", agent)
	}
	p, err := r.find(agent)
	if err != nil {
		r.binMu.Lock()
		if r.misses == nil {
			r.misses = map[string]time.Time{}
		}
		r.misses[agent] = time.Now()
		r.binMu.Unlock()
		return "", err
	}
	r.binMu.Lock()
	if r.Bin == nil {
		r.Bin = map[string]string{}
	}
	r.Bin[agent] = p
	delete(r.misses, agent)
	r.binMu.Unlock()
	return p, nil
}

func (r *Runner) find(id string) (string, error) {
	// The registry's command, which is not always the id; none for an
	// agent it does not know, so nothing unknown reaches the shell.
	agent := agentpkg.Binary(id)
	if agent == "" {
		return "", fmt.Errorf("%s is not installed (not on PATH)", id)
	}
	if r.lookup != nil {
		return r.lookup(agent)
	}
	p, err := agentpkg.LookPath(agent)
	if err != nil {
		// A profile may print a banner before the path; the path is the
		// last line.
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "/bin/sh"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err2 := exec.CommandContext(ctx, shell, "-lc", "command -v "+agent).Output()
		lines := strings.Fields(string(out))
		p = ""
		if len(lines) > 0 {
			p = lines[len(lines)-1]
		}
		if err2 != nil || !filepath.IsAbs(p) {
			return "", fmt.Errorf("%s is not installed (not on PATH)", agent)
		}
	}
	return p, nil
}

func argv(agent, bin, dir, prompt, outFile string, copilotServers []string, s Spec) []string {
	switch agent {
	case "claude":
		a := []string{bin, "-p", "--permission-mode", "plan", "--restricted", "--strict-mcp-config", "--output-format", "json"}
		if s.Model != "" {
			a = append(a, "--model", s.Model)
		}
		a = append(a, s.Extra...)
		if s.Stdin {
			return a
		}
		return append(a, "--", prompt)
	case "codex":
		a := []string{bin, "exec", "--sandbox", "read-only", "-c", "mcp_servers={}", "--skip-git-repo-check", "-C", dir, "-o", outFile}
		if s.Model != "" {
			a = append(a, "--model", s.Model)
		}
		return append(a, "--", prompt)
	case "opencode":
		a := []string{bin, "run", "--standalone", "--agent", "hivemind-readonly", "--format", "json", "--archived", "--title", opencode.HivemindRunTitle}
		if s.Model != "" {
			a = append(a, "--model", s.Model)
		}
		return append(a, "--", prompt)
	case "copilot":
		a := []string{bin, "--prompt=" + prompt, "--silent", "--no-ask-user", "--disable-builtin-mcps"}
		if s.Model != "" {
			a = append(a, "--model", s.Model)
		}
		for _, s := range copilotServers {
			a = append(a, "--disable-mcp-server", s)
		}
		return a
	}
	return nil
}

// Supports reports whether an agent has a read-only headless run here: an
// agent in the registry without one is refused like an unknown agent.
func Supports(agent string) bool {
	return argv(agent, "bin", "/", "prompt", "out", nil, Spec{}) != nil
}

// Available reports whether an agent's CLI can be found.
func (r *Runner) Available(agent string) bool {
	_, err := r.resolve(agent)
	return err == nil
}

// Runnable reports whether a headless run can start on an agent here: it
// has a read-only run and its CLI can be found. Routing asks this, not
// Available, so it never picks an agent whose run Start refuses.
func (r *Runner) Runnable(agent string) bool {
	return Supports(agent) && r.Available(agent)
}

// Start begins a run and returns at once.
func (r *Runner) Start(s Spec) (Run, error) {
	return r.start(s, "manual")
}

// StartWhy is Start with a note on why this agent was picked.
func (r *Runner) StartWhy(s Spec, why string) (Run, error) { return r.start(s, why) }

func (r *Runner) start(s Spec, why string) (Run, error) {
	if !Supports(s.Agent) {
		return Run{}, fmt.Errorf("unknown agent %q", s.Agent)
	}
	if strings.TrimSpace(s.Prompt) == "" {
		return Run{}, errors.New("the prompt is empty")
	}
	if st, err := os.Stat(s.Dir); err != nil || !st.IsDir() || !filepath.IsAbs(s.Dir) {
		return Run{}, fmt.Errorf("%s is not a directory", s.Dir)
	}
	// Resolving may start a login shell; not while holding the runs lock.
	bin, err := r.resolve(s.Agent)
	if err != nil {
		return Run{}, err
	}
	var servers []string
	if s.Agent == "copilot" && r.CopilotServers != nil {
		servers = r.CopilotServers()
	}
	r.mu.Lock()
	if r.restarting {
		r.mu.Unlock()
		return Run{}, errors.New("cannot start a run while Hivemind is restarting")
	}
	r.init()
	r.seq++
	// The app and the hive CLI each have a runner over one store: a random
	// part keeps their ids, and the files named by them, apart.
	var rnd [4]byte
	crand.Read(rnd[:])
	id := fmt.Sprintf("%s-%d-%x", time.Now().Format("20060102-150405"), r.seq, rnd)
	if err := os.MkdirAll(r.Store, 0o700); err != nil {
		r.mu.Unlock()
		return Run{}, err
	}
	outFile := filepath.Join(r.Store, id+".last")
	run := &Run{ID: id, Agent: s.Agent, Dir: s.Dir, Prompt: s.Prompt, Argv: argv(s.Agent, bin, s.Dir, s.Prompt, outFile, servers, s),
		Status: Running, Started: time.Now(), Why: why, stdin: s.Stdin && s.Agent == "claude", ephemeral: s.Ephemeral}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	r.runs[id], r.cancels[id] = run, cancel
	snapshot := *run
	r.mu.Unlock()
	if !run.ephemeral {
		r.save(snapshot)
	}
	go r.exec(ctx, id, outFile, s.Model, s.opencodeConfig)
	return snapshot, nil
}

func (r *Runner) exec(ctx context.Context, id, outFile, model string, config []byte) {
	r.mu.Lock()
	run := *r.runs[id]
	if run.ephemeral {
		r.runs[id].Prompt = "" // only this copy, for stdin, keeps it now
	}
	r.mu.Unlock()
	cmd := exec.CommandContext(ctx, run.Argv[0], run.Argv[1:]...)
	cmd.Dir = run.Dir
	cmd.Env = environ("GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// SIGTERM to the whole group, then SIGKILL to the whole group: the agent
	// may have started MCP servers or tools that ignore TERM.
	cmd.Cancel = func() error {
		pid := cmd.Process.Pid
		syscall.Kill(-pid, syscall.SIGTERM)
		time.AfterFunc(5*time.Second, func() { syscall.Kill(-pid, syscall.SIGKILL) })
		return nil
	}
	cmd.WaitDelay = 6 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &limited{b: &stdout, keepTail: run.Agent == "opencode"}, &limited{b: &stderr}
	if run.stdin {
		cmd.Stdin = strings.NewReader(run.Prompt)
	}
	var err error
	var private string
	if run.Agent == "opencode" {
		private, err = os.MkdirTemp("", "hivemind-opencode-")
		if err == nil {
			cmd.Env, err = opencodeEnv(r.OpencodeConfig, private, model, config)
		}
	}
	if err == nil {
		err = cmd.Run()
	}
	if cmd.Process != nil {
		// Whatever the agent left behind in its group ends with the run.
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}

	if private != "" {
		if !run.ephemeral && cmd.Process != nil {
			if e := opencode.RecordRunUsage(filepath.Join(private, "data", "opencode"), r.Store); e != nil {
				slog.Warn("Could not save opencode token usage", "error", e)
			}
		}
		if e := os.RemoveAll(private); e != nil {
			slog.Warn("Could not remove private opencode data", "error", e)
		}
	}

	r.mu.Lock()
	cur := r.runs[id]
	cur.Ended = time.Now()
	var reportedError string
	var failed bool
	switch cur.Agent {
	case "claude":
		co := parseClaude(stdout.Bytes())
		failed, reportedError = co.isError, co.errText
		cur.Output, cur.Session, cur.CostUSD, cur.Structured = co.out, co.session, co.cost, co.structured
		if cur.Output == "" {
			cur.Output = strings.TrimSpace(stdout.String())
		}
	case "opencode":
		if err == nil || stdout.Len() > 0 {
			var answer string
			answer, failed = parseOpencode(stdout.Bytes())
			if failed {
				reportedError = answer
			} else {
				cur.Output = answer
			}
		}
	default:
		cur.Output, cur.Session = result(cur.Agent, stdout.Bytes(), outFile)
	}
	var exit *exec.ExitError
	switch {
	case cur.Status == Cancelled:
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		cur.Status, cur.Error = Failed, fmt.Sprintf("stopped after %v", Timeout)
	case failed:
		// The CLI's own account of the failure, whatever the exit code.
		cur.Status, cur.Error = Failed, reportedError
		if errors.As(err, &exit) {
			cur.ExitCode = exit.ExitCode()
		}
	case err == nil:
		cur.Status = Done
	case errors.As(err, &exit):
		cur.Status, cur.ExitCode = Failed, exit.ExitCode()
		cur.Error = strings.TrimSpace(tail(stderr.String(), 2000))
		if cur.Error == "" {
			cur.Error = fmt.Sprintf("exited with status %d", exit.ExitCode())
		}
	default:
		cur.Status, cur.Error = Failed, err.Error()
	}
	if c := r.cancels[id]; c != nil {
		c() // release the timeout's timer
	}
	delete(r.cancels, id)
	// The record on disk is final before the run reads as finished, so a
	// reader never sees "done" in memory and "running" on disk.
	if !cur.ephemeral {
		r.save(*cur)
	}
	os.Remove(outFile)
	r.mu.Unlock()
}

type claudeOut struct {
	out, session string
	cost         float64
	structured   json.RawMessage
	isError      bool
	errText      string // "<subtype>: <errors joined>"
}

// parseClaude reads what `claude -p --output-format json` printed.
func parseClaude(stdout []byte) claudeOut {
	var j struct {
		Result     string          `json:"result"`
		Session    string          `json:"session_id"`
		Cost       float64         `json:"total_cost_usd"`
		Structured json.RawMessage `json:"structured_output"`
		IsError    bool            `json:"is_error"`
		Subtype    string          `json:"subtype"`
		Errors     []string        `json:"errors"`
	}
	if json.Unmarshal(bytes.TrimSpace(stdout), &j) != nil {
		return claudeOut{out: strings.TrimSpace(string(stdout))}
	}
	o := claudeOut{out: j.Result, session: j.Session, cost: j.Cost, structured: j.Structured, isError: j.IsError}
	if j.IsError {
		o.errText = strings.TrimSpace(j.Subtype + ": " + strings.Join(j.Errors, "; "))
	}
	return o
}

// Wait is a run once it has ended, or ctx's error.
func (r *Runner) Wait(ctx context.Context, id string) (Run, error) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		run, ok := r.Get(id)
		if !ok {
			return Run{}, fmt.Errorf("no run %s", id)
		}
		// Cancel marks the intent immediately. Wait for exec to reap the
		// process and persist its final record before deleting an ephemeral run.
		if run.Status != Running && (run.Status != Cancelled || !run.Ended.IsZero()) {
			if run.ephemeral {
				r.mu.Lock()
				delete(r.runs, id)
				r.mu.Unlock()
			}
			return run, nil
		}
		select {
		case <-ctx.Done():
			return run, ctx.Err()
		case <-t.C:
		}
	}
}

// result is a run's answer for the agents that are not Claude: Codex's last
// message from its -o file, or the stdout.
func result(agent string, stdout []byte, outFile string) (out, session string) {
	switch agent {
	case "codex":
		if b, err := os.ReadFile(outFile); err == nil && len(bytes.TrimSpace(b)) > 0 {
			return strings.TrimSpace(string(b)), ""
		}
	}
	return strings.TrimSpace(string(stdout)), ""
}

// Cancel stops a running run.
func (r *Runner) Cancel(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[id]
	if !ok || run.Status != Running {
		return errors.New("that run is not running")
	}
	run.Status = Cancelled
	if c := r.cancels[id]; c != nil {
		c()
	}
	return nil
}

// Get is one run.
func (r *Runner) Get(id string) (Run, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.init()
	run, ok := r.runs[id]
	if !ok {
		// Another process (the CLI) may have started it since this runner
		// read its store.
		if !runID.MatchString(id) {
			return Run{}, false
		}
		b, err := os.ReadFile(filepath.Join(r.Store, id+".json"))
		var disk Run
		if err != nil || json.Unmarshal(b, &disk) != nil {
			return Run{}, false
		}
		return disk, true
	}
	return *run, true
}

var runID = regexp.MustCompile(`^[0-9a-f-]{1,64}$`)

// List is the most recent runs, newest first.
func (r *Runner) List(n int) []Run {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.init()
	out := make([]Run, 0, len(r.runs))
	for _, run := range r.runs {
		if !run.ephemeral {
			out = append(out, *run)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func (r *Runner) save(run Run) {
	b, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return
	}
	tmp := filepath.Join(r.Store, "."+run.ID+".tmp")
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, filepath.Join(r.Store, run.ID+".json"))
	}
}

func environ(drop ...string) []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !contains(drop, k) {
			out = append(out, kv)
		}
	}
	return out
}

type limited struct {
	b *bytes.Buffer
	// OpenCode streams large tool results before the final JSON answer.
	keepTail bool
}

func (l *limited) Write(p []byte) (int, error) {
	if l.keepTail {
		n := len(p)
		if n > maxOutput {
			p = p[n-maxOutput:]
		}
		if excess := l.b.Len() + len(p) - maxOutput; excess > 0 {
			l.b.Next(excess)
		}
		l.b.Write(p)
		return n, nil
	}
	if room := maxOutput - l.b.Len(); room > 0 {
		if len(p) > room {
			l.b.Write(p[:room])
		} else {
			l.b.Write(p)
		}
	}
	return len(p), nil
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
