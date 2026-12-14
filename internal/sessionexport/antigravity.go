package sessionexport

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
)

// readAgy reads an Antigravity conversation; a test stands in for agy.
var readAgy = antigravity.ReadForView

// readAntigravity exports an Antigravity conversation's prompts and replies
// in full, read through the adapter from a private copy of its database
// (the copy is the snapshot boundary). Its tool calls and their output have
// no published schema and are not decoded: the export says how many steps
// it leaves out instead of leaving them out silently. A step that should
// hold text but cannot be read aborts the export, as an invalid record does
// for the other agents.
func readAntigravity(id, path string) (Session, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return Session{}, fmt.Errorf("read full transcript: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return Session{}, errors.New("transcript is not a regular file")
	}
	// The Gemini adapter uses the conversation database name as its ID.
	if filepath.Base(path) != id+".db" {
		return Session{}, errors.New("transcript belongs to a different session")
	}
	if fi.Size() > maxTranscriptBytes {
		return Session{}, errors.New("transcript exceeds 128 MiB export read limit; no partial export was produced")
	}
	c, err := readAgy(path)
	if errors.Is(err, agent.ErrRetry) {
		return Session{}, err
	}
	if err != nil {
		return Session{}, fmt.Errorf("read full transcript: %w; no partial export was produced", err)
	}
	if c.Undecodable+c.Unexpected > 0 {
		return Session{}, fmt.Errorf("%d conversation steps could not be read; no partial export was produced", c.Undecodable+c.Unexpected)
	}
	result := Session{Agent: "gemini", ID: id, Project: c.Workspace}
	total := 0
	for _, t := range c.Turns {
		if t.At.IsZero() {
			return Session{}, fmt.Errorf("conversation step %d has no supported timestamp", t.Index)
		}
		kind := "answer"
		if t.User {
			kind = "prompt"
		}
		total += len(t.Text)
		if total > maxExportText {
			return Session{}, errExportTooLarge
		}
		result.Entries = append(result.Entries, Entry{At: t.At, Kind: kind, Text: t.Text})
	}
	if len(result.Entries) == 0 {
		return Session{}, errors.New("transcript contains no supported conversation text; no partial export was produced")
	}
	if other := c.Steps - len(c.Turns); other > 0 {
		result.Notes = append(result.Notes, fmt.Sprintf("Only prompts and replies are exported from Gemini conversations. %d other steps (tool calls, their output, and steps of a kind Hivemind does not read) are not in this export.", other))
	}
	return result, nil
}
