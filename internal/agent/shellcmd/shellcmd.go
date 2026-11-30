// Package shellcmd reads the shell commands out of agents' tool calls, and
// how they ended, for the command index and the timeline. Only what a
// command was and its exit are read: never what it printed.
package shellcmd

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Text is a command as typed: an argv like ["bash", "-lc", "go test"] is
// the line it runs.
func Text(argv []string) string {
	if len(argv) == 3 && (argv[1] == "-lc" || argv[1] == "-c") && strings.HasSuffix(argv[0], "sh") {
		return argv[2]
	}
	return strings.Join(argv, " ")
}

var (
	exitedWith = regexp.MustCompile(`^(?:[^\n]*\n){0,4}?(?:Process exited with code|Exit code:)\s*(-?\d+)`)
	exitCode   = regexp.MustCompile(`"?exit_code"?\s*:\s*(-?\d+)`)
	running    = regexp.MustCompile(`(?:Process running with session ID|Script running with cell ID)\s+(\d+)`)
)

// CodexExit reads how a Codex tool's call ended from the start of its
// output. ok is false when it says nothing (or is still running):
//
//   - exec_command: its header, "Process exited with code 1", or
//     "exec_command failed: …";
//   - exec (code mode): "Script failed", and the exit_code of each command
//     its script ran, the first that is not 0.
//
// Only exec's output is searched for exit_code: a command's own output can
// print JSON with one in it.
func CodexExit(tool, out string) (exit int, failed, ok bool) {
	head := out[:min(len(out), 600)]
	if running.MatchString(head) && !exitedWith.MatchString(head) {
		return 0, false, false
	}
	if strings.HasPrefix(strings.TrimSpace(out), "exec_command failed") {
		return -1, true, true
	}
	if tool != "exec" && tool != "wait" {
		if m := exitedWith.FindStringSubmatch(head); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n, n != 0, true
		}
		return 0, false, false
	}
	scan := out[:min(len(out), 64<<10)]
	codes := ExitCodes(scan)
	scriptFailed := strings.Contains(head, "Script failed")
	if len(codes) == 0 && !scriptFailed {
		return 0, false, false
	}
	for _, n := range codes {
		if n != 0 {
			return n, true, true
		}
	}
	if scriptFailed {
		return -1, true, true
	}
	return 0, false, true
}

// ExitCodes are the exit_code values in a code-mode script's output, in
// the order its commands ran.
func ExitCodes(out string) []int {
	var codes []int
	for _, m := range exitCode.FindAllStringSubmatch(out, -1) {
		n, _ := strconv.Atoi(m[1])
		codes = append(codes, n)
	}
	return codes
}

// Running is the id of a call that is still going ("Process running with
// session ID 3", "Script running with cell ID 12"): its exit comes in the
// output of a later write_stdin or wait for that id.
func Running(out string) (string, bool) {
	if m := running.FindStringSubmatch(out[:min(len(out), 600)]); m != nil {
		return m[1], true
	}
	return "", false
}

// Inner is one shell command a code-mode script runs.
type Inner struct {
	Text, Workdir string
}

var (
	innerCall = regexp.MustCompile(`exec_command\s*\(\s*\{`)
	cmdField  = regexp.MustCompile("\\bcmd\\s*:\\s*(\"(?:[^\"\\\\]|\\\\.)*\"|'(?:[^'\\\\]|\\\\.)*'|`[^`]*`)")
	workdir   = regexp.MustCompile("\\bworkdir\\s*:\\s*(\"(?:[^\"\\\\]|\\\\.)*\"|'(?:[^'\\\\]|\\\\.)*'|`[^`]*`)")
)

// Script is the shell commands a Codex code-mode (exec) script runs: each
// exec_command({cmd: …, workdir: …}) in it. A script that runs none is no
// shell command at all.
func Script(src string) []Inner {
	var out []Inner
	for _, loc := range innerCall.FindAllStringIndex(src, -1) {
		obj := src[loc[1]:]
		end := strings.Index(obj, "})")
		if end < 0 {
			end = min(len(obj), 4096)
		}
		obj = obj[:end]
		m := cmdField.FindStringSubmatch(obj)
		if m == nil {
			continue
		}
		in := Inner{Text: literal(m[1])}
		if w := workdir.FindStringSubmatch(obj); w != nil {
			in.Workdir = literal(w[1])
		}
		if strings.TrimSpace(in.Text) != "" {
			out = append(out, in)
		}
	}
	return out
}

// literal is a JavaScript string literal's text.
func literal(q string) string {
	if strings.HasPrefix(q, "`") {
		return strings.Trim(q, "`")
	}
	if strings.HasPrefix(q, "'") {
		q = `"` + strings.ReplaceAll(strings.ReplaceAll(q[1:len(q)-1], `"`, `\"`), `\'`, `'`) + `"`
	}
	if s, err := strconv.Unquote(q); err == nil {
		return s
	}
	return strings.Trim(q, `"'`)
}

// PatchFiles are the files an apply_patch patch touches, from its header
// lines alone.
func PatchFiles(patch string) []string {
	var out []string
	for _, l := range strings.Split(patch, "\n") {
		for _, p := range []string{"*** Update File: ", "*** Add File: ", "*** Delete File: ", "*** Move to: "} {
			if f, ok := strings.CutPrefix(l, p); ok && strings.TrimSpace(f) != "" {
				out = append(out, strings.TrimSpace(f))
			}
		}
	}
	return out
}

// Abs is a path a tool named, against the directory it ran in, cleaned:
// "/repo/../vault/x.md" is "/vault/x.md".
func Abs(p, dir string) string {
	if p == "" {
		return p
	}
	if !strings.HasPrefix(p, "/") {
		if dir == "" {
			return p
		}
		p = strings.TrimSuffix(dir, "/") + "/" + p
	}
	return path.Clean(p)
}

// Patch is the apply_patch a shell command runs, and the directory it
// runs in: "cd sub && apply_patch <<'EOF' …" patches files under sub.
func Patch(text, dir string) (string, string, bool) {
	if !strings.Contains(text, "apply_patch") || !strings.Contains(text, "*** Begin Patch") {
		return "", "", false
	}
	t := strings.TrimSpace(text)
	if rest, ok := strings.CutPrefix(t, "cd "); ok {
		if to, _, ok := strings.Cut(rest, "&&"); ok {
			if to = strings.Trim(strings.TrimSpace(to), `"'`); to != "" {
				dir = Abs(to, dir)
			}
		}
	}
	return text, dir, true
}
