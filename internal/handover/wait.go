package handover

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/handoff"
)

type Status string

const (
	Done    Status = "done"
	Closed  Status = "closed"
	Timeout Status = "timeout"
)

type Result struct {
	ID      string          `json:"id"`
	Dir     string          `json:"dir"`
	Agent   string          `json:"agent"`
	Pane    string          `json:"pane"`
	Status  Status          `json:"status"`
	Warning string          `json:"warning,omitempty"`
	Result  handoff.Handoff `json:"result"`
	Files   []string        `json:"files"`
	// Set after the wait: the partner's conversation, how to resume it, and
	// whether its pane was closed (and why not, when it was left open).
	Conversation string `json:"conversation,omitempty"`
	Resume       string `json:"resume,omitempty"`
	PaneClosed   bool   `json:"paneClosed,omitempty"`
	PaneNote     string `json:"paneNote,omitempty"`
}

// Alive says whether the partner's pane is there; an error is unknown, and
// never taken for a closed pane.
type Alive func() (bool, error)

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// Wait returns when done appears, when two reads in a row find the pane
// gone, or when ctx ends. done is looked for first, so it wins over a pane
// that closed in the same interval.
func Wait(ctx context.Context, h Handover, alive Alive, every time.Duration) Result {
	absent := 0
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if exists(filepath.Join(h.Dir, "done")) {
			return Collect(h)
		}
		if ok, err := alive(); err == nil {
			if ok {
				absent = 0
			} else if absent++; absent >= 2 {
				// done wins over a closed pane
				if exists(filepath.Join(h.Dir, "done")) {
					return Collect(h)
				}
				r := Collect(h)
				r.Status, r.Warning = Closed, "the partner's pane closed before it finished"
				return r
			}
		}
		select {
		case <-ctx.Done():
			// done wins over timeout
			if exists(filepath.Join(h.Dir, "done")) {
				return Collect(h)
			}
			r := Collect(h)
			r.Status = Timeout
			if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				r.Warning = "stopped waiting; the partner goes on"
			}
			return r
		case <-t.C:
		}
	}
}

// Collect is what the handover holds now: result.md parsed, and out/.
func Collect(h Handover) Result {
	r := Result{ID: h.ID, Dir: h.Dir, Status: Done, Files: []string{}}
	b, err := os.ReadFile(filepath.Join(h.Dir, "result.md"))
	if err != nil {
		r.Warning = "the partner wrote no result.md"
	} else {
		text := string(b)
		parsed, ok := handoff.Parse(text)
		r.Result = parsed
		// If Parse leaves Body empty for text with no handoff headings,
		// set Body to the whole text when ok is false.
		if !ok && r.Result.Body == "" {
			r.Result.Body = strings.TrimSpace(text)
		}
	}
	ents, _ := os.ReadDir(h.Out)
	for _, e := range ents {
		if e.Type().IsRegular() {
			r.Files = append(r.Files, filepath.Join(h.Out, e.Name()))
		}
	}
	sort.Strings(r.Files)
	return r
}
