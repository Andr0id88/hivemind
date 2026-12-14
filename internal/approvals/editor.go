package approvals

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Andr0id88/hivemind/internal/instructions"
	"golang.org/x/sys/unix"
)

type EditView struct {
	Source      Source `json:"source"`
	Location    string `json:"location"`
	Rules       []Rule `json:"rules"`
	Editable    bool   `json:"editable"`
	Reason      string `json:"reason"`
	Global      bool   `json:"global"`
	StopCopilot bool   `json:"stopCopilot"`
}
type EditReview struct {
	ID         string                  `json:"id"`
	View       EditView                `json:"view"`
	Before     string                  `json:"before"`
	After      string                  `json:"after"`
	RemoveFile bool                    `json:"removeFile"`
	Diff       instructions.DiffResult `json:"diff"`
	Created    time.Time               `json:"created"`
}
type editPlan struct {
	EditReview
	Scope, Agent, Path string
}
type EditBackup struct {
	ID      string    `json:"id"`
	Path    string    `json:"path"`
	Scope   string    `json:"scope"`
	Agent   string    `json:"agent"`
	Before  string    `json:"before"`
	Existed bool      `json:"existed"`
	Created time.Time `json:"created"`
}
type Editor struct {
	Inspector Inspector
	Data      string
	// A best-effort observation, not a lock on external CLI writers.
	CopilotRunning func() bool
	mu             sync.Mutex
	plans          map[string]editPlan
}

func revision(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }
func randomID() string {
	var b [16]byte
	_, err := rand.Read(b[:])
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func (e *Editor) target(scope, who, path string) (Source, string, error) {
	if scope != "global" {
		if !filepath.IsAbs(scope) {
			return Source{}, "", errors.New("choose an absolute project directory")
		}
		st, err := os.Stat(scope)
		if err != nil || !st.IsDir() {
			return Source{}, "", errors.New("project directory is unavailable")
		}
		scope = filepath.Clean(scope)
	}
	root, format, layer, location := "", who, "project", ""
	switch who {
	case "claude":
		if scope == "global" {
			root = e.Inspector.Homes.Claude
			layer = "global"
		} else {
			root = filepath.Join(scope, ".claude")
		}
		if path == "" {
			name := "settings.local.json"
			if scope == "global" {
				name = "settings.json"
			}
			path = filepath.Join(root, name)
		}
		if filepath.Dir(path) != root || (filepath.Base(path) != "settings.json" && filepath.Base(path) != "settings.local.json") || (scope == "global" && filepath.Base(path) != "settings.json") {
			return Source{}, "", errors.New("not a supported Claude settings source")
		}
	case "codex":
		if scope == "global" {
			root = filepath.Join(e.Inspector.Homes.Codex, "rules")
			layer = "global"
		} else {
			root = filepath.Join(scope, ".codex", "rules")
		}
		if path == "" {
			path = filepath.Join(root, "hivemind.rules")
		}
		if filepath.Dir(path) != root || !strings.HasSuffix(path, ".rules") {
			return Source{}, "", errors.New("only direct .rules files in the selected rule directory are editable")
		}
	case "copilot":
		if scope == "global" {
			return Source{}, "", errors.New("choose a project; Copilot saved commands have no global or saved Ask/Deny rule list")
		}
		root = e.Inspector.Homes.Copilot
		layer = "project locations"
		location = permissionRoot(scope)
		if path == "" {
			path = filepath.Join(root, "permissions-config.json")
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				legacy := filepath.Join(root, "permissions-config")
				if _, err = os.Lstat(legacy); err == nil {
					path = legacy
				}
			}
		}
		if filepath.Dir(path) != root || (filepath.Base(path) != "permissions-config.json" && filepath.Base(path) != "permissions-config") {
			return Source{}, "", errors.New("not a supported saved Copilot approvals file")
		}
	case "gemini":
		return Source{}, "", errors.New("change Gemini permissions in agy with /permissions. Hivemind can only display them")
	case "opencode":
		return Source{}, "", errors.New("opencode's permissions are changed in its opencode.json; Hivemind only shows them")
	default:
		return Source{}, "", errors.New("choose Claude, Codex or Copilot")
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return Source{}, "", errors.New("policy path must be canonical and absolute")
	}
	for _, managed := range e.Inspector.Managed {
		if filepath.Clean(managed.Path) == path {
			return Source{}, "", errors.New("managed policy is read-only")
		}
	}
	if err := noLinks(path); err != nil {
		return Source{}, "", err
	}
	return base(Source{Agent: who, Scope: layer, Path: path, Format: format}), location, nil
}
func noLinks(path string) error {
	for p := path; ; p = filepath.Dir(p) {
		st, err := os.Lstat(p)
		if err == nil && st.Mode()&os.ModeSymlink != 0 {
			return errors.New("linked policy paths remain read-only; edit the canonical source outside this editor")
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return nil
}
func policyRead(path string) (string, string, os.FileMode, error) {
	if err := noLinks(path); err != nil {
		return "", "", 0, err
	}
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if os.IsNotExist(err) {
		return "", "", 0600, nil
	}
	if err != nil {
		return "", "", 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", "", 0, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxBytes {
		return "", "", 0, errors.New("policy must be a regular UTF-8 file up to 256 KiB")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return "", "", 0, err
	}
	if len(b) > maxBytes || !utf8.Valid(b) {
		return "", "", 0, errors.New("policy must be UTF-8 and at most 256 KiB")
	}
	return string(b), revision(string(b)), st.Mode().Perm(), nil
}
func (e *Editor) Open(scope, who, path string) (EditView, error) {
	source, location, err := e.target(scope, who, path)
	if err != nil {
		return EditView{}, err
	}
	text, rev, _, err := policyRead(source.Path)
	if err != nil {
		return EditView{}, err
	}
	source.Text, source.Revision = text, rev
	source.Status = "readable"
	if rev == "" {
		source.Status = "missing"
	}
	v := EditView{Source: source, Location: location, Rules: []Rule{}, Editable: true, Global: scope == "global", StopCopilot: who == "copilot"}
	parse := source
	if strings.TrimSpace(parse.Text) == "" && who != "codex" {
		parse.Text = "{}"
		if who == "copilot" {
			parse.Text = `{"locations":{}}`
		}
	}
	if who != "codex" {
		_, err = jsonTree(parse.Text)
	}
	if err == nil {
		switch who {
		case "claude":
			err = parsePermissions(&parse)
		case "codex":
			err = parseCodex(&parse)
		case "copilot":
			err = parseCopilot(&parse, location)
			if parse.Status == "unsupported" {
				err = errors.New(parse.Message)
			}
		}
	}
	if err != nil {
		v.Editable = false
		v.Reason = err.Error()
		return v, nil
	}
	for _, rule := range parse.Rules {
		if who != "claude" || rule.Pattern == "Bash" || strings.HasPrefix(rule.Pattern, "Bash(") {
			v.Rules = append(v.Rules, rule)
		}
	}
	if who == "codex" {
		spans, _ := codexSpans(text)
		for i, span := range spans {
			p := span.fields["pattern"]
			v.Rules[i].Pattern = text[p[0]:p[1]]
		}
	}
	v.Source.Message = parse.Message
	return v, nil
}
func (e *Editor) Review(scope, who, path, seen string, op EditOperation) (EditReview, error) {
	v, err := e.Open(scope, who, path)
	if err != nil {
		return EditReview{}, err
	}
	if !v.Editable {
		return EditReview{}, errors.New(v.Reason)
	}
	if v.Source.Revision != seen {
		return EditReview{}, errors.New("policy changed since editing; reopen and compare your changes")
	}
	after, err := editText(who, v.Source.Text, v.Location, op)
	if err != nil {
		return EditReview{}, err
	}
	return e.plan(scope, who, v, after, false)
}
func (e *Editor) plan(scope, who string, v EditView, after string, remove bool) (EditReview, error) {
	if after == v.Source.Text && !remove {
		return EditReview{}, errors.New("there are no changes to apply")
	}
	p := editPlan{EditReview: EditReview{ID: randomID(), View: v, Before: v.Source.Text, After: after, RemoveFile: remove, Diff: instructions.Diff(v.Source.Text, after), Created: time.Now()}, Scope: scope, Agent: who, Path: v.Source.Path}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.plans == nil {
		e.plans = map[string]editPlan{}
	}
	for id, old := range e.plans {
		if time.Since(old.Created) > 15*time.Minute {
			delete(e.plans, id)
		}
	}
	if len(e.plans) >= 100 {
		return EditReview{}, errors.New("too many open approval previews; close old previews or restart Hivemind")
	}
	e.plans[p.ID] = p
	return p.EditReview, nil
}
func (e *Editor) lock() (func(), error) {
	dir := filepath.Join(e.Data, "approval-backups")
	if !filepath.IsAbs(e.Data) {
		return nil, errors.New("approval backup directory is unavailable")
	}
	if err := noLinks(dir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := noLinks(dir); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "operation.lock"), os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another policy edit is in progress")
	}
	return func() { f.Close() }, nil
}
func (e *Editor) Apply(id string, globalAck, stoppedAck bool) (EditView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.plans[id]
	if !ok {
		return EditView{}, errors.New("review expired or was already applied; review again")
	}
	if time.Since(p.Created) > 15*time.Minute {
		delete(e.plans, id)
		return EditView{}, errors.New("review expired; review again")
	}
	if p.View.Global && !globalAck {
		return EditView{}, errors.New("acknowledge that this changes personal policy across projects")
	}
	if p.View.StopCopilot && !stoppedAck {
		return EditView{}, errors.New("stop Copilot sessions using this configuration and acknowledge before applying")
	}
	if p.View.StopCopilot && e.CopilotRunning != nil && e.CopilotRunning() {
		return EditView{}, errors.New("a Copilot process is still running; stop it before applying saved approvals")
	}
	unlock, err := e.lock()
	if err != nil {
		return EditView{}, err
	}
	defer unlock()
	if _, _, err = e.target(p.Scope, p.Agent, p.Path); err != nil {
		return EditView{}, err
	}
	before, rev, mode, err := policyRead(p.Path)
	if err != nil {
		return EditView{}, err
	}
	if rev != "" && mode&0200 == 0 {
		return EditView{}, errors.New("policy file is read-only; no changes were applied")
	}
	if rev != p.View.Source.Revision || before != p.Before {
		return EditView{}, errors.New("policy changed after review; no changes were applied")
	}
	backup := EditBackup{ID: time.Now().UTC().Format("20060102T150405.000000000") + "-" + randomID(), Path: p.Path, Scope: p.Scope, Agent: p.Agent, Before: before, Existed: rev != "", Created: time.Now().UTC()}
	bytes, _ := json.Marshal(backup)
	if err = privateFile(filepath.Join(e.Data, "approval-backups", backup.ID+".json"), bytes); err != nil {
		return EditView{}, fmt.Errorf("backup failed; policy unchanged: %w", err)
	}
	if err = replacePolicy(p.Path, rev, p.After, p.RemoveFile, mode); err != nil {
		return EditView{}, fmt.Errorf("policy write failed; recovery copy %s is available: %w", backup.ID, err)
	}
	delete(e.plans, id)
	// Retain a bounded history; a cleanup failure never hides a successful edit.
	e.trimBackups()
	return e.Open(p.Scope, p.Agent, p.Path)
}
func privateFile(path string, data []byte) error {
	temporary := filepath.Join(filepath.Dir(path), ".pending-"+randomID())
	defer os.Remove(temporary)
	f, err := os.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(temporary, path); err != nil {
		return err
	}
	if err = os.Remove(temporary); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
func replacePolicy(path, seen, text string, remove bool, mode os.FileMode) error {
	if err := noLinks(path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if err := noLinks(path); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(path)
	temporary := ".hivemind-policy-" + randomID()
	defer root.Remove(temporary)
	if !remove {
		f, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode&0777)
		if err != nil {
			return err
		}
		if _, err = f.WriteString(text); err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	_, current, _, err := policyRead(path)
	if err != nil {
		return err
	}
	if current != seen {
		return errors.New("policy changed during backup; reopen and review again")
	}
	if remove {
		if seen == "" {
			return nil
		}
		err = root.Remove(name)
	} else if seen == "" { // No-replace creation: a concurrent newly created file must survive.
		err = root.Link(temporary, name)
	} else {
		err = root.Rename(temporary, name)
	}
	if err != nil {
		return err
	}
	parent, err := root.Open(".")
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}
func (e *Editor) History(scope, who, path string) ([]EditBackup, error) {
	target, _, err := e.target(scope, who, path)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(e.Data, "approval-backups")
	if err := noLinks(dir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []EditBackup{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []EditBackup
	if len(entries) > 1001 {
		return nil, errors.New("approval backup limit exceeded; inspect local backup directory")
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		b, err := readBackup(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		if b.Path == target.Path && b.Agent == who && b.Scope == scope {
			b.Before = ""
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	if out == nil {
		out = []EditBackup{}
	}
	return out, nil
}
func readBackup(path string) (EditBackup, error) {
	var b EditBackup
	if err := noLinks(path); err != nil {
		return b, err
	}
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return b, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return b, err
	}
	if !st.Mode().IsRegular() || st.Size() > 2<<20 {
		return b, errors.New("invalid policy backup")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 2<<20))
	if err != nil {
		return b, err
	}
	err = json.Unmarshal(raw, &b)
	return b, err
}
func (e *Editor) ReviewRestore(scope, who, path, seen, id string) (EditReview, error) {
	if filepath.Base(id) != id || strings.ContainsAny(id, "/\\") || len(id) > 100 {
		return EditReview{}, errors.New("invalid backup ID")
	}
	v, err := e.Open(scope, who, path)
	if err != nil {
		return EditReview{}, err
	}
	if v.Source.Revision != seen {
		return EditReview{}, errors.New("policy changed; reopen before restoring")
	}
	b, err := readBackup(filepath.Join(e.Data, "approval-backups", id+".json"))
	if err != nil {
		return EditReview{}, err
	}
	if b.Path != v.Source.Path || b.Agent != who || b.Scope != scope || b.ID != id {
		return EditReview{}, errors.New("backup belongs to another policy")
	}
	if who == "copilot" {
		after, err := restoreCopilotLocation(v.Source.Text, b.Before, v.Location)
		if err != nil {
			return EditReview{}, err
		}
		return e.plan(scope, who, v, after, false)
	}
	return e.plan(scope, who, v, b.Before, !b.Existed)
}
func (e *Editor) trimBackups() {
	dir := filepath.Join(e.Data, "approval-backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, f := range entries {
		if f.Type().IsRegular() && strings.HasSuffix(f.Name(), ".json") {
			names = append(names, f.Name())
		}
	}
	sort.Strings(names)
	for len(names) > 30 {
		os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}
