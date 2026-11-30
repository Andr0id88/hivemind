// Package editor prepares explicit file-opening requests without interpreting
// file names as shell or editor commands.
package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Andr0id88/hivemind/internal/shell"
)

type Plan struct {
	Path, Dir string
	Line      int
	Argv      []string
	Nvim      bool
}

func Prepare(path string, line int, dir, command string) (Plan, error) {
	if path == "" || strings.ContainsAny(path, "\x00\r\n") {
		return Plan{}, errors.New("choose a local file path")
	}
	if line < 0 || line > 100000000 {
		return Plan{}, errors.New("line number is outside the supported range")
	}
	if line == 0 {
		line = 1
	}
	if !filepath.IsAbs(path) {
		if !filepath.IsAbs(dir) {
			return Plan{}, errors.New("the file's project folder is not known")
		}
		path = filepath.Join(dir, path)
	}
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		return Plan{}, fmt.Errorf("cannot open file: %w", err)
	}
	if !st.Mode().IsRegular() {
		return Plan{}, errors.New("the selected path is not a regular file")
	}
	// Walk metadata instead of running repository-controlled Git configuration.
	root := filepath.Dir(path)
	for d := root; ; d = filepath.Dir(d) {
		if git, e := os.Stat(filepath.Join(d, ".git")); e == nil && (git.IsDir() || git.Mode().IsRegular()) {
			root = d
			break
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	p := Plan{Path: path, Dir: root, Line: line}
	command = strings.TrimSpace(command)
	if command == "" || command == "nvim" {
		p.Nvim = true
		p.Argv = []string{"nvim", "+" + strconv.Itoa(line), "--", path}
	} else {
		// The command is personal configuration. Only the path/line are data.
		if strings.Contains(command, "{file}") {
			command = strings.NewReplacer("{file}", shell.QuoteAll(path), "{line}", strconv.Itoa(line)).Replace(command)
		} else {
			command += " " + shell.QuoteAll("+"+strconv.Itoa(line)) + " " + shell.QuoteAll(path)
		}
		p.Argv = []string{"/bin/sh", "-c", "exec " + command}
	}
	return p, nil
}

func (p Plan) RemoteArgs(server string) []string {
	// Nvim does not support --remote +cmd. One expression opens and positions
	// atomically, with fnameescape and Vim single-quote escaping for path data.
	expr := fmt.Sprintf("execute('edit +%d ' . fnameescape('%s'))", p.Line, strings.ReplaceAll(p.Path, "'", "''"))
	return []string{"--server", server, "--remote-expr", expr}
}
