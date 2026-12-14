package sessionexport

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"encoding/json"
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/claude"
	"github.com/Andr0id88/hivemind/internal/agent/codex"
	"github.com/Andr0id88/hivemind/internal/agent/copilot"
)

const maxTranscriptBytes = 128 << 20
const maxExportText = 32 << 20

var errExportTooLarge = fmt.Errorf("transcript text exceeds %d MiB export limit; no partial export was produced", maxExportText>>20)

// Parser is who's export parser for session id, nil for an agent whose
// transcripts cannot be exported.
func Parser(who, id string) agent.Parser {
	switch who {
	case "claude":
		return claude.NewExportParser(id)
	case "codex":
		return codex.NewExportParser(id)
	case "copilot":
		return copilot.NewExportParser(id)
	}
	return nil
}

// Supports is whether who's sessions can be exported: through its export
// parser, or (Antigravity and opencode, whose sessions are databases)
// their adapter's package.
func Supports(who string) bool { return who == "gemini" || who == "opencode" || Parser(who, "") != nil }

// Read uses the same agent parsers as ingestion, with full text and tool-output
// events enabled only for this request. Nothing is written to the search cache.
// Invalid/unsupported records abort the preview instead of producing an archive
// that silently omits content. The file size fixes the snapshot boundary.
func Read(who, id, path string) (Session, error) {
	if path == "" && Supports(who) {
		return Session{}, errors.New("full transcript unavailable; cached excerpts cannot produce a complete export")
	}
	switch who {
	case "gemini":
		return readAntigravity(id, path)
	case "opencode":
		return readOpencode(id, path)
	}
	parser := Parser(who, id)
	if parser == nil {
		return Session{}, fmt.Errorf("unsupported transcript agent %q", who)
	}

	f, err := os.Open(path)
	if err != nil {
		return Session{}, fmt.Errorf("read full transcript: %w", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return Session{}, err
	}
	if !fi.Mode().IsRegular() {
		return Session{}, errors.New("transcript is not a regular file")
	}
	if fi.Size() > maxTranscriptBytes {
		return Session{}, errors.New("transcript exceeds 128 MiB export read limit; no partial export was produced")
	}
	result := Session{Agent: who, ID: id}
	indices := map[string]int{}
	results := map[string]agent.CommandResult{}
	commandIndices := map[string]int{}
	total := 0
	put := func(key string, e Entry) error {
		if old, ok := indices[key]; ok {
			total -= len(result.Entries[old].Text)
			result.Entries[old] = e
		} else {
			indices[key] = len(result.Entries)
			result.Entries = append(result.Entries, e)
		}
		total += len(e.Text)
		if total > maxExportText {
			return errExportTooLarge
		}
		return nil
	}
	sc := bufio.NewScanner(io.LimitReader(f, fi.Size()))
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	line := 0
	for sc.Scan() {
		line++
		raw := bytes.TrimSpace(sc.Bytes())
		if len(raw) == 0 {
			continue
		}
		var compact bytes.Buffer
		if err = json.Compact(&compact, raw); err != nil {
			return Session{}, fmt.Errorf("transcript record %d is malformed or incomplete; retry after writing finishes", line)
		}
		evs, err := parser.Line(compact.Bytes())
		if err != nil {
			return Session{}, fmt.Errorf("transcript record %d: %w", line, err)
		}
		for _, ev := range evs {
			var key string
			var entry Entry
			switch e := ev.(type) {
			case agent.Prompt:
				if e.Session != id {
					return Session{}, errors.New("transcript prompt belongs to a different session")
				}
				key = "p/" + e.Key
				entry = Entry{At: e.At, Kind: "prompt", Text: e.Text}
				if e.Project != "" {
					result.Project = e.Project
				}
			case agent.Answer:
				if e.Session != id {
					return Session{}, errors.New("transcript answer belongs to a different session")
				}
				key = "a/" + e.Key
				entry = Entry{At: e.At, Kind: "answer", Text: e.Text}
				if result.Project == "" {
					result.Project = e.Project
				}
			case agent.Command:
				if e.Session != id {
					return Session{}, errors.New("transcript command belongs to a different session")
				}
				key = "c/" + e.Key
				entry = Entry{At: e.At, Kind: "command", Text: e.Text, Tool: e.Tool}
				if result.Project == "" {
					result.Project = e.Dir
				}
			case agent.CommandResult:
				results[e.Key] = e
				continue
			case agent.ToolOutput:
				if e.Session != id {
					return Session{}, errors.New("transcript tool output belongs to a different session")
				}
				key = "o/" + e.Key
				entry = Entry{At: e.At, Kind: "tool", Text: e.Text, Tool: e.Tool, Failed: e.Failed}
			default:
				continue
			}
			if entry.At.IsZero() {
				return Session{}, fmt.Errorf("transcript record %d has no supported timestamp", line)
			}
			if err = put(key, entry); err != nil {
				return Session{}, err
			}
			if strings.HasPrefix(key, "c/") {
				commandIndices[strings.TrimPrefix(key, "c/")] = indices[key]
			}
		}
	}
	if err = sc.Err(); err != nil {
		return Session{}, fmt.Errorf("read complete transcript: %w", err)
	}
	after, err := f.Stat()
	if err != nil {
		return Session{}, err
	}
	if after.Size() < fi.Size() || after.Size() == fi.Size() && !after.ModTime().Equal(fi.ModTime()) {
		return Session{}, errors.New("transcript changed during export; preview again")
	}
	for key, index := range commandIndices {
		if r, ok := results[key]; ok {
			e := &result.Entries[index]
			if r.Exit >= 0 {
				exit := r.Exit
				e.Exit = &exit
			}
			e.Failed = r.Failed
			e.Blocked = r.Blocked
		}
	}
	kept := make([]Entry, 0, len(result.Entries))
	conversations := 0
	for _, entry := range result.Entries {
		if entry.Kind == "answer" && entry.Text == "" {
			continue
		}
		kept = append(kept, entry)
		if entry.Kind == "prompt" || entry.Kind == "answer" {
			conversations++
		}
	}
	if conversations == 0 {
		return Session{}, errors.New("transcript contains no supported conversation text; no partial export was produced")
	}

	result.Entries = kept
	return result, nil
}
