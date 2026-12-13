// Package agent defines what Hivemind knows about an AI coding agent installed
// on this machine, and the normalised events every agent's files are reduced
// to.
//
// Each agent is an Adapter in a subpackage. An adapter never calls the
// vendor's API: it finds the binary, names the files the binary writes, and
// supplies a parser that turns one line of those files into Events. The
// on-disk formats are undocumented and change between releases, which is why
// each adapter's parsing rules are pinned by fixtures in its own testdata.
package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Probe is what an adapter found on this machine.
type Probe struct {
	Found   bool   // the binary is on PATH or its data directory exists
	Binary  string // absolute path, empty if not found
	Version string // as the binary reports it, empty if unknown
	DataDir string
}

// Source is one file an adapter wants scanned, with a constructor for the
// per-file parser. A parser is made fresh for each read from offset zero, so
// state that spans lines (Codex's running total) lives in the parser.
type Source struct {
	Path      string
	NewParser func() Parser
	// Stateful parsers need earlier lines to read later ones, so a changed
	// file is reread from the start rather than resumed at an offset.
	Stateful bool
	// Read, when set, reads the whole source at once instead of line by
	// line: a file that is not lines (a SQLite database). It may return
	// events together with an error: the events are kept and the error is
	// reported against Path, so a partly readable source is never an empty
	// one. NewParser is not used.
	Read func() ([]Event, FormatStats, error)
	// Also are files whose change means a Read source must be read again
	// (its database's write-ahead log). Missing ones are ignored.
	Also []string
}

// SessionPath addresses one session inside a file that holds many (opencode
// keeps every session in one SQLite database). Hivemind identifies a session
// by its file, so such a session's Source.Path is file#session, and its
// database goes in Also.
func SessionPath(file, session string) string { return file + "#" + session }

// SplitSessionPath undoes SessionPath: the real file and the session, or p
// and "" for a plain path. It splits at the last '#'; what follows must not
// contain a '/', so a '#' in a directory name stays part of a plain path.
func SplitSessionPath(p string) (file, session string) {
	i := strings.LastIndexByte(p, '#')
	if i <= 0 || i == len(p)-1 || strings.ContainsRune(p[i+1:], '/') {
		return p, ""
	}
	return p[:i], p[i+1:]
}

// StatFile stats the file p is in: p itself when it exists, else, for a
// session path, its database. Call it, not os.Stat, on any path that came
// from Source.Path or the store's SessionFile.
func StatFile(p string) (os.FileInfo, error) {
	info, err := os.Stat(p)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return info, err
	}
	if file, session := SplitSessionPath(p); session != "" {
		return os.Stat(file)
	}
	return info, err
}

// ErrRetry, wrapped in a Read source's error, means the read collided with
// the agent's own write and says nothing about the data: what is stored
// stays as it was, nothing is reported, and the source is read again on the
// next scan.
var ErrRetry = errors.New("the source changed while it was being read")

// Parser turns one complete line into zero or more events. An error means the
// line was malformed; the caller counts it and moves on.
type Parser interface {
	Line(b []byte) ([]Event, error)
}

// Adapter is one agent.
type Adapter interface {
	ID() string
	Name() string
	Probe(ctx context.Context) Probe
	// Sources lists every file to scan. It is called on every scan, so new
	// session files are picked up without a restart.
	Sources() ([]Source, error)
}

// SessionDatabase is implemented by adapters that list virtual session
// paths. A successful Sources call lists every session in this database,
// including when the database is empty.
type SessionDatabase interface {
	SessionDatabase() string
}

// Event is either a Usage or a Quota.
type Event interface{ isEvent() }

// Usage is the tokens one model call consumed.
//
// Key is the dedup identity within the agent: a later Usage with the same Key
// replaces the earlier one, keeping the larger output (Claude writes a
// streamed reply across several lines, the last having the final count).
type Usage struct {
	Agent      string
	Key        string
	Session    string
	Project    string // working directory, empty if the file does not say
	Model      string
	At         time.Time
	Input      int64 // uncached input
	Output     int64 // includes reasoning
	CacheRead  int64
	CacheWrite int64 // all cache writes, 5-minute and 1-hour
	// CacheWrite1h is the part of CacheWrite written with the 1-hour TTL,
	// which costs 2x input where the 5-minute one costs 1.25x.
	CacheWrite1h int64
	Reasoning    int64
	// File is the transcript the row was read from, filled by the store's
	// queries (a subagent has a file of its own and its parent's session).
	File string
}

// Quota is one observation of one limit window.
type Quota struct {
	Agent      string
	Window     string // "5h", "7d", "premium", ...
	ObservedAt time.Time
	UsedPct    float64
	ResetsAt   time.Time // zero if the agent did not say
	Plan       string
	Unlimited  bool
	Used       int64 // request counts, where the agent reports them
	Limit      int64
	// Label is what the window is shown as when its key is not readable:
	// Codex keys a per-model limit by its limit id and labels it with the
	// model's name. Empty means Window is the label.
	Label string
}

// Prompt is one message the user typed.
type Prompt struct {
	Agent   string
	Key     string
	Session string
	Project string // working directory the session ran in
	At      time.Time
	Text    string // capped at MaxPromptText
	// Automated is a session the agent ran on its own (a sub-agent, a
	// headless run), not the user's own work.
	Automated bool
}

// Answer is a final assistant message, never reasoning or tool output.
// Key is stable across transcript rescans and streamed revisions.
type Answer struct {
	Agent, Key, Session, Project, Text string
	At                                 time.Time
}

func (Answer) isEvent() {}

// MaxAnswerText bounds each indexed answer independently of pasted tool logs.
const MaxAnswerText = MaxPromptText

// MaxPromptText bounds a stored prompt: pasted logs can run to megabytes,
// and the search and the preview need the start of them, not all of it.
const MaxPromptText = 8 << 10

// Title names a session. A higher Rank wins: a name the user gave beats one
// an agent generated.
type Title struct {
	Agent   string
	Session string
	Title   string
	Rank    int
	At      time.Time
}

// Title ranks.
const (
	RankGenerated = 1 // ai-title
	RankAgent     = 2 // agent-name
	RankUser      = 3 // custom-title, codex thread_name
)

// Cap truncates prompt text to MaxPromptText at a UTF-8 boundary.
func Cap(s string) string {
	if len(s) <= MaxPromptText {
		return s
	}
	cut := MaxPromptText
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut]
}

// Command is one shell command an agent ran. Key is the call's identity
// within the agent (session and call id), so its result can find it.
type Command struct {
	Agent   string
	Key     string
	Session string
	Dir     string // where it ran: the session's directory, or its own
	At      time.Time
	Text    string // capped at MaxPromptText
	Tool    string // the agent's tool: Bash, exec_command, bash…
}

// CommandResult is how a Command ended, written when its result is read.
// Exit is -1 when only failure is known. Blocked is a command that never
// ran: refused by a permission, rejected by the user, stopped by a hook.
type CommandResult struct {
	Agent   string
	Key     string
	Exit    int
	Failed  bool
	Blocked bool
}

// FileWrite is one file an agent's tool wrote or changed: the path as the
// tool named it, made absolute against the session's directory.
type FileWrite struct {
	Agent   string
	Key     string // the call, and the file's place in it
	Session string
	Path    string
	At      time.Time
	Tool    string
}

func (FileWrite) isEvent() {}

func (Usage) isEvent()         {}
func (Quota) isEvent()         {}
func (Prompt) isEvent()        {}
func (Title) isEvent()         {}
func (Command) isEvent()       {}
func (CommandResult) isEvent() {}

// FamilySep separates a per-model limit's name from its window length
// ("gpt-reserve · 7d"). Windows without it belong to the agent's main limit.
const FamilySep = " · "

// Family is the limit a window belongs to: "" for the main one.
func Family(window string) string {
	if i := strings.LastIndex(window, FamilySep); i >= 0 {
		return window[:i]
	}
	return ""
}

// WindowName names a limit window by its length, so that a 300-minute window
// is "5h" whichever slot the agent reports it in.
func WindowName(minutes int) string {
	switch {
	case minutes <= 0:
		return "window"
	case minutes%1440 == 0:
		return itoa(minutes/1440) + "d"
	case minutes%60 == 0:
		return itoa(minutes/60) + "h"
	default:
		return itoa(minutes) + "m"
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// LookPath resolves a CLI without running it. Prefer PATH and also check
// OpenCode's official installer location when the desktop cannot see it.
func LookPath(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err == nil || name != "opencode" {
		return path, err
	}
	home, homeErr := os.UserHomeDir()
	if homeErr != nil || !filepath.IsAbs(home) {
		return "", err
	}
	candidate := filepath.Join(home, ".opencode", "bin", name)
	info, statErr := os.Stat(candidate)
	if errors.Is(statErr, os.ErrNotExist) {
		return "", err
	}
	if statErr != nil {
		return "", statErr
	}
	if !info.Mode().IsRegular() {
		return "", err
	}
	return exec.LookPath(candidate)
}

// FindBinary looks up name and asks it for its version. The version
// call is bounded, because a CLI that hangs on --version must not hang a scan.
func FindBinary(ctx context.Context, name string) (path, version string) {
	path, err := LookPath(name)
	if err != nil {
		return "", ""
	}
	return path, VersionOf(ctx, path)
}

// VersionOf asks the binary at path for its version, bounded like
// FindBinary; "" when it gives none.
func VersionOf(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	// Only a version number is a version: anything else a CLI prints for
	// --version (a banner, JSON) is not shown as one.
	return versionNumber.FindString(line)
}

// versionNumber finds "2.1.286" in "2.1.286 (Claude Code)" and "0.154.0" in
// "codex-cli 0.154.0".
var versionNumber = regexp.MustCompile(`\d+\.\d+(\.\d+)?([-+][0-9A-Za-z.]+)?`)
