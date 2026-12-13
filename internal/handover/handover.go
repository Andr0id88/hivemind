// Package handover is one agent handing a self-contained task to another
// in a pane beside it: a private directory with the brief, out/ for what
// the partner makes, result.md in the handoff form, and done, written last.
package handover

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/handoff"
	"github.com/Andr0id88/hivemind/internal/launch"
)

// Keep is how long a handover directory stays after it was made.
const Keep = 14 * 24 * time.Hour

type Request struct {
	From  string   // the agent handing over ("" when unknown)
	To    string   // the partner
	Model string   // --model for the partner, "" for its own choice
	Dir   string   // where the partner works: the caller's directory
	Task  string   // verbatim
	Files []string // paths the partner should look at
}

type Handover struct {
	ID  string `json:"id"`
	Dir string `json:"dir"`
	Out string `json:"out"`
}

var idRE = regexp.MustCompile(`^h-[0-9]{8}-[0-9]{6}-[0-9a-f]{8}$`)

func Start(root string, r Request, now time.Time) (Handover, error) {
	if strings.TrimSpace(r.Task) == "" {
		return Handover{}, errors.New("hand over what? the task is empty")
	}
	// The partner writes into the handover directory.
	if err := launch.CheckAddDirs(r.To); err != nil {
		return Handover{}, fmt.Errorf("%s cannot take a handover: %w", agent.DisplayName(r.To), err)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return Handover{}, err
	}
	Prune(root, now)
	var b [4]byte
	rand.Read(b[:])
	id := "h-" + now.Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
	h := Handover{ID: id, Dir: filepath.Join(root, id)}
	h.Out = filepath.Join(h.Dir, "out")
	if err := os.Mkdir(h.Dir, 0o700); err != nil {
		return Handover{}, err
	}
	if err := os.Mkdir(h.Out, 0o700); err != nil {
		return Handover{}, err
	}
	if err := os.WriteFile(filepath.Join(h.Dir, "brief.md"), []byte(Brief(r, h)), 0o600); err != nil {
		return Handover{}, err
	}
	return h, nil
}

// Started is when the handover began, read from its ID (local time, to the
// second). A partner process older than this is not the partner: tmux reuses
// pane numbers after a restart.
func Started(h Handover) (time.Time, error) {
	if !idRE.MatchString(h.ID) {
		return time.Time{}, fmt.Errorf("not a handover id: %q", h.ID)
	}
	return time.ParseInLocation("20060102-150405", h.ID[2:17], time.Local)
}

func Load(root, id string) (Handover, error) {
	if !idRE.MatchString(id) {
		return Handover{}, fmt.Errorf("%q is not a handover id", id)
	}
	h := Handover{ID: id, Dir: filepath.Join(root, id)}
	h.Out = filepath.Join(h.Dir, "out")
	if st, err := os.Stat(h.Dir); err != nil || !st.IsDir() {
		return Handover{}, fmt.Errorf("no handover %s", id)
	}
	return h, nil
}

func Brief(r Request, h Handover) string {
	from := "another agent"
	if r.From != "" {
		from = agent.DisplayName(r.From)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "You were handed this task by %s, working in %s. You have none of its conversation: everything you need is here.\n\n", from, r.Dir)
	fmt.Fprintf(&b, "## Task\n\n%s\n\n", r.Task)
	if len(r.Files) > 0 {
		b.WriteString("Files to look at:\n")
		for _, f := range r.Files {
			fmt.Fprintf(&b, "- %s\n", f)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "## Rules\n\n- Put everything you make into %s/ (an absolute path). When a tool saves a file somewhere of its own, copy it into %s and say in your result where it was saved.\n", h.Out, h.Out)
	b.WriteString("- Do not change the repository unless the task above says to: another agent works in it.\n")
	b.WriteString("- If something is unclear, ask here: the person can see this pane.\n\n")
	fmt.Fprintf(&b, "## When you are finished, in this order\n\n1. Write %s. %s\n2. Only after that file is written, run: touch %s\n",
		filepath.Join(h.Dir, "result.md"), handoff.Ask, filepath.Join(h.Dir, "done"))
	return b.String()
}

// Prune removes handover directories older than Keep, directly in root.
func Prune(root string, now time.Time) int {
	ents, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) <= Keep {
			continue
		}
		if os.RemoveAll(filepath.Join(root, e.Name())) == nil {
			n++
		}
	}
	return n
}
