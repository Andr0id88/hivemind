package sweep

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Andr0id88/hivemind/internal/brain"
	"github.com/Andr0id88/hivemind/internal/brain/commit"
)

// outcome is what applying one candidate came to.
type outcome struct {
	state, reason, commit, path string
	appended                    bool
}

// apply writes the pending candidates to the vault, oldest first, each as
// its own commit (Amendments 14-17, 19). A new note is created; anything for
// an existing note only goes below it. It says whether a candidate changed.
func (s *Sweeper) apply() (bool, error) {
	st, err := s.State.Read()
	if err != nil {
		return false, err
	}
	var pend []*Candidate
	for _, c := range st.Candidates {
		if c.State == "pending" {
			pend = append(pend, c)
		}
	}
	sort.SliceStable(pend, func(i, j int) bool { return pend[i].Created.Before(pend[j].Created) })
	changed := false
	for _, c := range pend {
		ch, err := s.applyLocked(c.ID)
		changed = changed || ch
		if err != nil {
			return changed, err
		}
	}
	return changed, nil
}

// applyLocked applies one candidate under the lock a manual accept or undo
// holds, taken for it alone so they need not wait for a whole batch. The
// candidate and the vault are read again under it: either may have changed
// since.
func (s *Sweeper) applyLocked(id string) (bool, error) {
	if s.Lock != nil {
		s.Lock.Lock()
		defer s.Lock.Unlock()
	}
	st, err := s.State.Read()
	if err != nil {
		return false, err
	}
	var c *Candidate
	for _, x := range st.Candidates {
		if x.ID == id && x.State == "pending" {
			c = x
		}
	}
	if c == nil {
		return false, nil
	}
	v, err := s.Vault()
	if err != nil {
		return false, err
	}
	o := s.applyOne(v, c)
	return o.state != c.State || o.reason != c.Reason, s.record(c, o)
}

// record writes an outcome to the candidate, if it is still pending.
func (s *Sweeper) record(c *Candidate, o outcome) error {
	now := s.Now()
	return s.State.Update(func(st *State) error {
		for _, x := range st.Candidates {
			if x.ID != c.ID || x.State != "pending" {
				continue
			}
			x.State, x.Reason = o.state, o.reason
			if o.state == "applied" {
				x.Commit, x.Path, x.Appended, x.AppliedAt = o.commit, o.path, o.appended, now
			}
			if o.state == "dropped" {
				if ss := st.Sessions[Key(x.Agent, x.Session)]; ss != nil {
					ss.drop(o.reason)
					if ss.Found > 0 {
						ss.Found--
					}
					settle(ss)
				}
			}
		}
		return nil
	})
}

// settle is a swept session's status from what it found and dropped.
func settle(ss *Session) {
	switch {
	case ss.Status != "done" && ss.Status != "dropped" && ss.Status != "nothing":
	case ss.Found > 0:
		ss.Status = "done"
	case ss.Dropped > 0:
		ss.Status = "dropped"
	default:
		ss.Status = "nothing"
	}
}

func failed(err error) outcome { return outcome{state: "failed", reason: err.Error()} }

// raced is the outcome of a write refused because file changed between the
// sweep's read and its write (an agent's save, say): not the candidate's
// fault, so it stays pending and the next look writes it (Amendment 19).
func raced(file string) outcome {
	return outcome{state: "pending", reason: "waiting: " + file + " changed while the sweep wrote; tried again on the next look"}
}

// held is the outcome that keeps a candidate from being written now: no
// git (proposed for a manual accept instead), or the changes nobody
// committed in a file the write touches that could not be saved first.
// Such changes (an agent's memory save keeps MEMORY.md dirty for good) are
// committed first, those files alone, as they are on disk, in a snapshot
// commit of their own (Amendment 19): the sweep's own commit then holds
// only its lines, and its undo leaves them.
func held(root string, files []string) (outcome, bool) {
	dirty, err := commit.Dirty(root, files)
	switch {
	case errors.Is(err, commit.ErrNoGit):
		return outcome{state: "open"}, true
	case err != nil:
		return outcome{state: "pending", reason: "waiting: could not tell whether there are changes to save first (" + err.Error() + ")"}, true
	case len(dirty) > 0:
		if _, err := snapshot(root, dirty); err != nil {
			return outcome{state: "pending", reason: "waiting: could not save the changes in " + strings.Join(dirty, ", ") + " before writing (" + err.Error() + ")"}, true
		}
	}
	return outcome{}, false
}

// snapshot is commit.Snapshot; a test stands in for it.
var snapshot = commit.Snapshot

// commitFiles is commit.Commit; a test stands in for it.
var commitFiles = commit.Commit

// committed is a written note's outcome once its files are committed. A
// failed commit takes the write back (rollback), so nothing of the sweep's
// is left uncommitted for a later candidate's snapshot to take: the
// candidate failed. Only if every file is still what the sweep wrote: one changed
// since holds someone's edit, and is left, all files with it.
func committed(root string, files []string, msg string, o outcome, rollback func() error) outcome {
	wrote := map[string][]byte{}
	for _, f := range files {
		wrote[f], _ = os.ReadFile(onDisk(root, f))
	}
	sha, err := commitFiles(root, files, msg)
	if err != nil {
		o.state, o.reason = "failed", "not written: the commit failed: "+err.Error()
		var changed []string
		for _, f := range files {
			if now, rerr := os.ReadFile(onDisk(root, f)); rerr != nil || !bytes.Equal(now, wrote[f]) {
				changed = append(changed, f)
			}
		}
		if len(changed) > 0 {
			o.reason = fmt.Sprintf("the commit failed and %s changed since; check it by hand (%v)", strings.Join(changed, ", "), err)
			return o
		}
		if rerr := rollback(); rerr != nil {
			o.reason += "; and it could not be taken back (" + rerr.Error() + "): look at " + strings.Join(files, ", ")
		}
		return o
	}
	o.state, o.commit = "applied", sha
	return o
}

// onDisk is a vault-relative path as a path on disk.
func onDisk(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func (s *Sweeper) applyOne(v *brain.Vault, c *Candidate) outcome {
	if c.Confidence == "low" {
		return outcome{state: "dropped", reason: "low-confidence"}
	}
	target := c.Target
	if c.Action == "new" {
		p := NotePath(c)
		if _, err := os.Lstat(filepath.Join(v.Root, filepath.FromSlash(p))); errors.Is(err, os.ErrNotExist) {
			return s.create(v, c, p)
		}
		target = p // there already: the fact goes below it
	}
	return s.appendTo(v, c, target)
}

func (s *Sweeper) create(v *brain.Vault, c *Candidate, rel string) outcome {
	var related []string
	for _, n := range v.RelatedNotes(c.Description+" "+c.Body, 2) {
		related = append(related, n.Name)
	}
	plan, err := v.Preview(rel, NoteText(c, c.Created, related))
	if err != nil {
		return failed(err)
	}
	// A MEMORY.md is loaded only so far: one with no room for the line
	// under its budget is left as it is, and the note goes in unlisted.
	full := ""
	if plan.Index != "" {
		b, err := os.ReadFile(onDisk(v.Root, plan.Index))
		if err != nil {
			return failed(err)
		}
		if !brain.IndexHasRoom(string(b), plan.IndexLine) {
			l, n := brain.IndexSize(string(b))
			full = fmt.Sprintf("index full: %s is at %d lines / %.1f KB", plan.Index, l, float64(n)/1000)
			plan.Index, plan.IndexLine, plan.IndexBefore, plan.NoIndex = "", "", "", true
		}
	}
	files := []string{plan.Path}
	if plan.Index != "" {
		files = append(files, plan.Index)
	}
	if o, ok := held(v.Root, files); ok {
		return o
	}
	var index []byte
	if plan.Index != "" {
		if index, err = os.ReadFile(onDisk(v.Root, plan.Index)); err != nil {
			return failed(err)
		}
	}
	if err := v.Write(plan); err != nil {
		if errors.Is(err, brain.ErrChanged) {
			if plan.Index != "" {
				return raced(plan.Index)
			}
			return raced(plan.Path)
		}
		return failed(err)
	}
	return committed(v.Root, files, fmt.Sprintf("brain: add %s (session %s)", c.Slug, short(c.Session)), outcome{path: plan.Path, reason: full}, func() error {
		err := os.Remove(onDisk(v.Root, plan.Path))
		if plan.Index != "" {
			err = errors.Join(err, os.WriteFile(onDisk(v.Root, plan.Index), index, 0o644))
		}
		return err
	})
}

// appendTo adds what of the candidate the note does not already say below
// its body, and changes nothing else in it. A model's update may still
// repeat the note (a list with one bullet more), so of it only the new
// lines go; a new fact (converted, or a new note whose path is taken) goes
// by paragraphs.
func (s *Sweeper) appendTo(v *brain.Vault, c *Candidate, target string) outcome {
	n := v.Note(target)
	if n == nil {
		return failed(fmt.Errorf("%s is not there to add to", target))
	}
	cur := n.Text()
	add := newParagraphs(cur, UpdateBody(c))
	if c.Action == "update" && !c.Converted {
		add = newLines(cur, UpdateBody(c))
	}
	if len(add) == 0 {
		return outcome{state: "applied", reason: "already in " + n.Path, path: n.Path, appended: true}
	}
	body := strings.Join(add, "\n\n") + "\n"
	if old := strings.TrimRight(cur, "\n"); strings.TrimSpace(old) != "" {
		body = old + "\n\n" + body
	}
	up, err := v.PreviewUpdate(n.Path, body, brain.Hash(cur))
	if err != nil {
		return failed(err)
	}
	if up.Stale {
		return raced(n.Path)
	}
	if o, ok := held(v.Root, []string{up.Path}); ok {
		return o
	}
	before, err := os.ReadFile(onDisk(v.Root, up.Path))
	if err != nil {
		return failed(err)
	}
	if brain.Hash(string(before)) != up.Before {
		return raced(up.Path) // changed since its preview: the plan is of an older note
	}
	if !keepsEveryLine(string(before), up.Text) {
		return failed(fmt.Errorf("adding to %s would change a line of it", up.Path))
	}
	if err := v.WriteUpdate(up); err != nil {
		if errors.Is(err, brain.ErrChanged) {
			return raced(up.Path)
		}
		return failed(err)
	}
	return committed(v.Root, []string{up.Path}, fmt.Sprintf("brain: append %s (session %s)", c.Slug, short(c.Session)), outcome{path: up.Path, appended: true}, func() error {
		return os.WriteFile(onDisk(v.Root, up.Path), before, 0o644)
	})
}

// newLines is what of a model's update of a note is new, by paragraphs
// (compared as newParagraphs compares). A paragraph the note wholly holds
// is left out. One that starts with a whole paragraph of the note (a list
// with an item more) loses only those leading lines. Anything else, a code
// block above all, goes whole: a line is never taken out of the middle, so
// fences, labels and repeated lines keep their places.
func newLines(body, text string) []string {
	have := norm(body)
	var notes [][]string
	for _, p := range paragraphs(body) {
		notes = append(notes, normLines(p))
	}
	var out []string
	for _, p := range paragraphs(text) {
		if strings.Contains(have, norm(p)) {
			continue
		}
		ls, nl := strings.Split(p, "\n"), normLines(p)
		cut := 0
		for _, q := range notes {
			if len(q) > cut && len(q) < len(nl) && slices.Equal(q, nl[:len(q)]) && !slices.ContainsFunc(ls[:len(q)], isFence) {
				cut = len(q)
			}
		}
		p = strings.Join(ls[cut:], "\n")
		out = append(out, p)
		have += " " + norm(p) // said once, even if text repeats it
	}
	return out
}

func normLines(p string) []string {
	var out []string
	for _, l := range strings.Split(p, "\n") {
		out = append(out, norm(l))
	}
	return out
}

// isFence is whether a line opens or closes a code block.
func isFence(l string) bool {
	t := strings.TrimSpace(l)
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

// newParagraphs are the paragraphs of text (split on blank lines) that
// body does not already hold, compared without case and with whitespace
// made single spaces.
func newParagraphs(body, text string) []string {
	have := norm(body)
	var out []string
	for _, p := range paragraphs(text) {
		if !strings.Contains(have, norm(p)) {
			out = append(out, p)
			have += " " + norm(p) // said once, even if text repeats it
		}
	}
	return out
}

// paragraphs is text split on blank lines, a code block (blank lines and
// all) one paragraph however it is spaced.
func paragraphs(text string) []string {
	var out []string
	var cur []string
	flush := func() {
		if p := strings.TrimRight(strings.Join(cur, "\n"), " \t\n"); strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
		cur = nil
	}
	fence := ""
	for _, l := range strings.Split(text, "\n") {
		t := strings.TrimSpace(l)
		if fence == "" && t == "" {
			flush()
			continue
		}
		if isFence(l) {
			switch {
			case fence == "":
				fence = t[:3]
			case strings.HasPrefix(t, fence):
				fence = ""
			}
		}
		cur = append(cur, l)
	}
	flush()
	return out
}

// keepsEveryLine is whether every non-blank line of before is in after,
// unchanged and in the same order: an automatic write only adds.
func keepsEveryLine(before, after string) bool {
	al := strings.Split(after, "\n")
	j := 0
	for _, l := range strings.Split(before, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		for j < len(al) && al[j] != l {
			j++
		}
		if j == len(al) {
			return false
		}
		j++
	}
	return true
}
