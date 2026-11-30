// Package termthumb reads a bounded visible terminal screen without attaching,
// selecting, resizing or sending input. Snapshots are never persisted.
package termthumb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const MaxBytes = 128 << 10
const format = "#{pid}:#{start_time}\t#{pane_tty}\t#{pane_width}\t#{pane_height}"

var paneID = regexp.MustCompile(`^%[0-9]+$`)
var ErrIdentity = errors.New("terminal identity changed; refresh live sessions")
var ErrTooLarge = errors.New("terminal screen exceeds the preview size limit")

type Screen struct {
	Text    string `json:"text"`
	Columns int    `json:"columns"`
	Rows    int    `json:"rows"`
}
type Runner func(context.Context, ...string) (string, error)

// Capture checks both the tmux server/pane and owning process before and after
// capture. The caller supplies an already resolved pane and process check.
func Capture(ctx context.Context, id string, run Runner, processMatches func(string) bool) (Screen, error) {
	if !paneID.MatchString(id) {
		return Screen{}, ErrIdentity
	}
	before, err := run(ctx, "display-message", "-p", "-t", id, format)
	if err != nil {
		return Screen{}, err
	}
	fields := strings.Split(strings.TrimSpace(before), "\t")
	if len(fields) != 4 || !strings.HasPrefix(fields[1], "/dev/") {
		return Screen{}, ErrIdentity
	}
	cols, e1 := strconv.Atoi(fields[2])
	rows, e2 := strconv.Atoi(fields[3])
	if e1 != nil || e2 != nil || cols < 1 || rows < 1 || cols > 2000 || rows > 500 {
		return Screen{}, ErrTooLarge
	}
	if !processMatches(fields[1]) {
		return Screen{}, ErrIdentity
	}
	text, err := run(ctx, "capture-pane", "-p", "-e", "-t", id, "-S", "0", "-E", strconv.Itoa(rows-1))
	if err != nil {
		return Screen{}, err
	}
	if len(text) > MaxBytes {
		return Screen{}, ErrTooLarge
	}
	after, err := run(ctx, "display-message", "-p", "-t", id, format)
	if err != nil {
		return Screen{}, err
	}
	if before != after || !processMatches(fields[1]) {
		return Screen{}, ErrIdentity
	}
	return Screen{Text: text, Columns: cols, Rows: rows}, nil
}

type bounded struct{ buffer bytes.Buffer }

func (w *bounded) Write(p []byte) (int, error) {
	if len(p) > MaxBytes-w.buffer.Len() {
		return 0, ErrTooLarge
	}
	return w.buffer.Write(p)
}

// Run never includes terminal output or stderr in an error message.
func Run(ctx context.Context, binary string, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.WaitDelay = 100 * time.Millisecond
	var out, stderr bounded
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("terminal preview timed out: %w", ctx.Err())
		}
		if errors.Is(err, ErrTooLarge) {
			return "", ErrTooLarge
		}
		return "", errors.New("terminal preview could not be read")
	}
	return out.buffer.String(), nil
}
