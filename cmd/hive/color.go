package main

import (
	"io"
	"os"
)

// painter colours text only for a person at a terminal: never into a pipe or
// a file, never with NO_COLOR set (no-color.org), --no-color or TERM=dumb.
type painter struct{ on bool }

func newPainter(w io.Writer, off bool) painter {
	if off || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return painter{}
	}
	f, ok := w.(*os.File)
	if !ok {
		return painter{}
	}
	st, err := f.Stat()
	return painter{on: err == nil && st.Mode()&os.ModeCharDevice != 0}
}

func (p painter) wrap(code, s string) string {
	if !p.on || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p painter) bold(s string) string { return p.wrap("1", s) }
func (p painter) dim(s string) string  { return p.wrap("2", s) }
func (p painter) warn(s string) string { return p.wrap("33", s) }
func (p painter) ok(s string) string   { return p.wrap("32", s) }
