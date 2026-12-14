package approvals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Evaluation covers one selected source snapshot, never effective session policy.
type Evaluation struct {
	Output      string `json:"output"`
	Source      string `json:"source"`
	Preview     bool   `json:"preview"`
	Limitations string `json:"limitations"`
}

func (e *Editor) CheckCommand(scope, path, seen, reviewID string, args []string) (Evaluation, error) {
	v, err := e.Open(scope, "codex", path)
	if err != nil {
		return Evaluation{}, err
	}
	if !v.Editable {
		return Evaluation{}, errors.New(v.Reason)
	}
	if v.Source.Revision != seen {
		return Evaluation{}, errors.New("policy changed; reopen before checking a command")
	}
	text := v.Source.Text
	if reviewID != "" {
		e.mu.Lock()
		p, ok := e.plans[reviewID]
		e.mu.Unlock()
		if !ok || time.Since(p.Created) > 15*time.Minute || p.Agent != "codex" || p.Scope != scope || p.Path != v.Source.Path || p.View.Source.Revision != seen {
			return Evaluation{}, errors.New("review expired or belongs to another source")
		}
		text = p.After
	}
	result, err := evaluateCodex(text, args, "")
	result.Source = v.Source.Path
	result.Preview = reviewID != ""
	return result, err
}

type boundedOutput struct {
	bytes.Buffer
	overflow bool
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	n := len(p)
	left := (64 << 10) - b.Len()
	if len(p) > left {
		p = p[:left]
		b.overflow = true
	}
	_, _ = b.Buffer.Write(p)
	return n, nil
}

// binary is injectable for fake CLI tests. In production only the installed
// Codex executable on PATH is used, never a selected repository's program.
func evaluateCodex(text string, args []string, binary string) (Evaluation, error) {
	result := Evaluation{Limitations: "Only this source snapshot was evaluated. Other rules, managed policy, sandbox, trust and session settings are not included. The sample arguments were not executed. Codex prefix rules permit additional arguments; this result is not an effective session permission."}
	if len(args) == 0 || len(args) > 128 {
		return result, errors.New("provide a JSON argument list with 1 to 128 entries")
	}
	total := 0
	for _, a := range args {
		total += len(a)
		if strings.ContainsRune(a, 0) {
			return result, errors.New("command arguments cannot contain NUL")
		}
	}
	if args[0] == "" || total > 16384 {
		return result, errors.New("provide a nonempty command with arguments totaling at most 16 KiB")
	}
	if binary == "" {
		var err error
		binary, err = exec.LookPath("codex")
		if err != nil {
			return result, errors.New("installed Codex evaluator unavailable; no command was run")
		}
	}
	if !filepath.IsAbs(binary) {
		return result, errors.New("the Codex evaluator must resolve to an absolute installed path")
	}
	dir, err := os.MkdirTemp("", "hivemind-policy-check-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(dir)
	rules := filepath.Join(dir, "selected.rules")
	if err = os.WriteFile(rules, []byte(text), 0600); err != nil {
		return result, err
	}
	if err = os.Mkdir(filepath.Join(dir, "codex"), 0700); err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	argv := append([]string{"execpolicy", "check", "--pretty", "--rules", rules, "--"}, args...)
	cmd := exec.CommandContext(ctx, binary, argv...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "CODEX_HOME=" + filepath.Join(dir, "codex"), "XDG_CONFIG_HOME=" + dir, "XDG_DATA_HOME=" + dir, "XDG_CACHE_HOME=" + dir, "PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8"}
	cmd.WaitDelay = 500 * time.Millisecond
	var stdout, stderr boundedOutput
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return result, errors.New("the Codex evaluator timed out without a result")
		}
		return result, fmt.Errorf("the Codex evaluator could not check this snapshot: %s (%w)", strings.TrimSpace(stderr.String()), err)
	}
	if stdout.overflow || stderr.overflow {
		return result, errors.New("the Codex evaluator output exceeded 64 KiB. No result is available")
	}
	var decoded map[string]json.RawMessage
	if err = json.Unmarshal(stdout.Bytes(), &decoded); err != nil || decoded == nil {
		return result, errors.New("the Codex evaluator returned an unsupported response")
	}
	result.Output = stdout.String()
	return result, nil
}
