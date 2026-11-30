// Package checkpointhook prepares private, session-scoped Claude hooks. It never
// edits provider settings or treats terminal input as a prompt boundary.
package checkpointhook

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

const Protocol = "hivemind-checkpoint-v1"
const maxInput = 1 << 20

type Payload struct {
	Event     string `json:"hook_event_name"`
	SessionID string `json:"session_id"`
	PromptID  string `json:"prompt_id"`
	Cwd       string `json:"cwd"`
	AgentID   string `json:"agent_id"`
}

// Unknown provider fields are allowed for compatibility. Prompt text is never
// retained. Ambiguous/missing identity refuses capture instead of inventing IDs.
func Parse(in io.Reader) (Payload, error) {
	var p Payload
	b, err := io.ReadAll(io.LimitReader(in, maxInput+1))
	if err != nil {
		return p, err
	}
	if len(b) > maxInput {
		return p, errors.New("checkpoint hook input exceeds 1 MiB")
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return p, errors.New("invalid checkpoint hook input")
	}
	if p.Event != "UserPromptSubmit" || p.SessionID == "" || p.PromptID == "" || len(p.SessionID) > 128 || len(p.PromptID) > 128 || !filepath.IsAbs(p.Cwd) || p.AgentID != "" {
		return p, errors.New("checkpoint hook requires a main-session UserPromptSubmit with session, prompt and absolute worktree identity")
	}
	return p, nil
}

// limitedOutput keeps arbitrary version/helper output out of memory and errors.
type limitedOutput struct{ b []byte }

func (w *limitedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if len(w.b)+n > 4096 {
		return 0, errors.New("command output exceeds limit")
	}
	w.b = append(w.b, p...)
	return n, nil
}
func probe(path string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, path, args...)
	c.WaitDelay = 200 * time.Millisecond
	var out limitedOutput
	c.Stdout = &out
	c.Stderr = io.Discard
	if err := c.Run(); err != nil {
		return "", err
	}
	return string(out.b), nil
}
func executable(path string) (string, error) {
	p, err := exec.LookPath(path)
	if err != nil {
		return "", err
	}
	p, err = filepath.Abs(p)
	if err != nil {
		return "", err
	}
	// Retain an installed symlink path so later updates replace the helper normally.
	st, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
		return "", errors.New("not an executable regular file")
	}
	return p, nil
}
func Probe(path string) error {
	p, err := executable(path)
	if err != nil {
		return fmt.Errorf("checkpoint helper unavailable: %w", err)
	}
	out, err := probe(p, "checkpoint", "protocol")
	if err != nil || out != Protocol+"\n" {
		return errors.New("installed hive does not support automatic checkpoints; update the CLI together with Hivemind")
	}
	return nil
}
func ResolveExecutable() (string, error) {
	if self, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(self), "hive")
		if _, err = os.Stat(p); err == nil {
			if err = Probe(p); err != nil {
				return "", err
			}
			return p, nil
		}
	}
	p, err := executable("hive")
	if err != nil {
		return "", err
	}
	return p, Probe(p)
}

var claudeVersion = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+) \(Claude Code\)\s*$`)

func supportedClaude(s string) bool {
	m := claudeVersion.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	var v [3]int
	for i := range v {
		n, e := strconv.Atoi(m[i+1])
		if e != nil {
			return false
		}
		v[i] = n
	}
	return v[0] > 2 || v[0] == 2 && (v[1] > 1 || v[1] == 1 && v[2] >= 318)
}
func ResolveClaude() (string, string, error) {
	p, err := executable("claude")
	if err != nil {
		return "", "", err
	}
	out, err := probe(p, "--version")
	if err != nil || !supportedClaude(out) {
		return "", "", errors.New("automatic checkpoints require Claude Code 2.1.318 or newer with prompt IDs and blocking hook failures")
	}
	return p, strings.TrimSpace(out), nil
}

type Launch struct{ SettingsPath, SessionID string }

func Prepare(data, taskID, hive string) (result Launch, err error) {
	if !filepath.IsAbs(data) || !filepath.IsAbs(hive) {
		return result, errors.New("checkpoint data and helper paths must be absolute")
	}
	if err = Probe(hive); err != nil {
		return result, err
	}
	var uuid [16]byte
	if _, err = rand.Read(uuid[:]); err != nil {
		return result, err
	}
	uuid[6] = (uuid[6] & 15) | 64
	uuid[8] = (uuid[8] & 63) | 128
	session := fmt.Sprintf("%x-%x-%x-%x-%x", uuid[:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:])
	store := tasks.Open(data)
	task, err := store.Get(taskID)
	if err != nil {
		return result, err
	}
	if _, err = ConfigurationRevision(task.Worktree, task.Repo); err != nil {
		return result, err
	}
	grant, err := store.PrepareAutomaticCheckpoint(taskID, session)
	if err != nil {
		return result, err
	}
	defer func() {
		if err != nil {
			_ = store.RevokeAutomaticCheckpoint(taskID)
		}
	}()
	dir := filepath.Join(data, "automatic-checkpoint-launches", taskID)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return result, err
	}
	if err = pruneLaunches(dir, ""); err != nil {
		return result, err
	}
	path := filepath.Join(dir, session+".json")
	command := shell.Join([]string{hive, "checkpoint", "hook", "--data", data, "--task", taskID, "--token", grant.Token})
	settings := map[string]any{"hooks": map[string]any{"UserPromptSubmit": []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command, "timeout": 30, "onFailure": "block"}}}}}}
	b, err := json.Marshal(settings)
	if err != nil {
		return result, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return result, err
	}
	d, e := os.Open(dir)
	if e != nil {
		err = e
		return result, err
	}
	err = d.Sync()
	_ = d.Close()
	if err != nil {
		return result, err
	}
	return Launch{SettingsPath: path, SessionID: session}, nil
}

var launchFile = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\.json$`)

// Called only after replacing the prior grant in a stopped task. Old tokens
// are already revoked; keep the current settings for this new session only.
func pruneLaunches(dir, keep string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	entries, err := f.ReadDir(129)
	if err != nil && err != io.EOF {
		return err
	}
	if len(entries) > 128 {
		return errors.New("too many checkpoint launch artifacts; review this task's private launch directory")
	}
	for _, e := range entries {
		if e.Name() == keep || !launchFile.MatchString(e.Name()) {
			continue
		}
		st, err := root.Lstat(e.Name())
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
			return errors.New("unexpected checkpoint launch artifact; review the private launch directory")
		}
		if err = root.Remove(e.Name()); err != nil {
			return err
		}
	}
	return f.Sync()
}

func Capture(data, taskID, token string, in io.Reader) error {
	if !filepath.IsAbs(data) || taskID == "" || token == "" {
		return errors.New("checkpoint hook requires absolute data path, task and token")
	}
	p, err := Parse(in)
	if err != nil {
		return err
	}
	_, err = tasks.Open(data).CaptureAutomaticCheckpoint(taskID, token, p.SessionID, p.PromptID, p.Cwd)
	return err
}
