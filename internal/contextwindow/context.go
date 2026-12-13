// Package contextwindow reads bounded, provider-reported context observations.
// It never derives context from cumulative billing usage, runs an agent, or
// guesses a model's capacity. A timestamp describes the observation, not a poll.
package contextwindow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
)

const TailBytes = 1 << 20
const StaleAfter = 10 * time.Minute
const maxTokens = 1_000_000_000

type Snapshot struct {
	Tokens *int64    `json:"tokens,omitempty"`
	Limit  *int64    `json:"limit,omitempty"`
	Model  string    `json:"model,omitempty"`
	At     time.Time `json:"at"`
	Source string    `json:"source,omitempty"`
	Stale  bool      `json:"stale"`
	Reason string    `json:"reason,omitempty"`
	Error  string    `json:"error,omitempty"`
}

func Unknown(reason string) Snapshot { return Snapshot{Reason: reason} }
func valid(v *int64) bool            { return v != nil && *v >= 0 && *v <= maxTokens }
func limit(v *int64) *int64 {
	if valid(v) && *v > 0 {
		return v
	}
	return nil
}
func ptr(v int64) *int64 { return &v }

// AtTime marks old/resumed observations without presenting them as new readings.
func (s Snapshot) AtTime(started, now time.Time) Snapshot {
	if s.At.After(now.Add(time.Minute)) {
		return Unknown("Context observation has no reliable timestamp")
	}
	if s.At.IsZero() && s.Tokens == nil {
		return s
	}
	if s.At.IsZero() {
		return Unknown("Context observation has no reliable timestamp")
	}
	s.Stale = now.Sub(s.At) > StaleAfter || (!started.IsZero() && s.At.Before(started))
	if s.Stale {
		s.Reason = "Last observed context; no fresh reading from this process"
	}
	return s
}

// Supports reports whether Read knows a provider's transcript. Keep it beside
// Read's switch: a provider added there is added here.
func Supports(provider string) bool {
	switch provider {
	case "claude", "codex", "copilot", "gemini", "opencode":
		return true
	}
	return false
}

// Read reads only the complete lines at the end of one matched live transcript.
func Read(provider, path, session string, started, now time.Time) Snapshot {
	if path == "" {
		return Unknown("No transcript is available for this running session")
	}
	switch provider {
	case "gemini":
		return readGemini(path).AtTime(started, now)
	case "opencode":
		return readOpencode(path).AtTime(started, now)
	}
	b, err := readTail(path, TailBytes)
	if err != nil {
		return Snapshot{Reason: "Context unavailable", Error: fmt.Sprintf("Could not read context: %v", err)}
	}
	out := Unknown("No current context reading was found in recent transcript data")
	model := ""
	for _, raw := range bytes.Split(b, []byte("\n")) {
		if len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		var line struct {
			Type, Subtype string
			Timestamp     time.Time
			SessionID     string `json:"sessionId"`
			Sidechain     bool   `json:"isSidechain"`
			Message       struct {
				Model string
				Usage *struct {
					Input *int64 `json:"input_tokens"`
					Read  *int64 `json:"cache_read_input_tokens"`
					Write *int64 `json:"cache_creation_input_tokens"`
				}
			}
			Payload struct {
				Type, Model, ID string
				Info            *struct {
					Last *struct {
						Total *int64 `json:"total_tokens"`
					} `json:"last_token_usage"`
					Window *int64 `json:"model_context_window"`
				}
			}
			Data struct {
				Tokens    *int64 `json:"currentTokens"`
				Limit     *int64 `json:"tokenLimit"`
				SessionID string `json:"sessionId"`
				Model     string
			}
		}
		if json.Unmarshal(raw, &line) != nil {
			continue
		}
		switch provider {
		case "claude":
			if line.Sidechain || line.Message.Model == "<synthetic>" || (line.SessionID != "" && line.SessionID != session) {
				continue
			}
			if line.Type == "system" && line.Subtype == "compact_boundary" {
				out = Unknown("Waiting for a context reading after compaction")
				out.At = line.Timestamp
				continue
			}
			if line.Type != "assistant" || line.Message.Usage == nil {
				continue
			}
			u := line.Message.Usage
			if !valid(u.Input) || (u.Read != nil && !valid(u.Read)) || (u.Write != nil && !valid(u.Write)) {
				out = Unknown("Latest request has no usable context token count")
				continue
			}
			used := *u.Input
			if u.Read != nil {
				used += *u.Read
			}
			if u.Write != nil {
				used += *u.Write
			}
			if used > maxTokens {
				out = Unknown("Latest context token count is outside supported bounds")
				continue
			}
			out = Snapshot{Tokens: ptr(used), Model: line.Message.Model, At: line.Timestamp, Source: "Latest request input, including cache", Reason: "Window size was not reported; response output is not included"}
		case "codex":
			if line.Type == "session_meta" && line.Payload.ID != "" && line.Payload.ID != session {
				return Unknown("Transcript belongs to a different session")
			}
			if line.Type == "turn_context" && line.Payload.Model != "" {
				if out.Tokens != nil && out.Model != line.Payload.Model {
					out = Unknown("Waiting for context usage from the selected model")
					out.At = line.Timestamp
				}
				model = line.Payload.Model
			}
			if line.Type == "compacted" || (line.Type == "event_msg" && line.Payload.Type == "context_compacted") {
				out = Unknown("Waiting for a context reading after compaction")
				out.At = line.Timestamp
				continue
			}
			if line.Type != "event_msg" || line.Payload.Type != "token_count" || line.Payload.Info == nil {
				continue
			}
			info := line.Payload.Info
			if info.Last == nil || !valid(info.Last.Total) {
				out = Unknown("Latest token event does not report current context usage")
				continue
			}
			out = Snapshot{Tokens: info.Last.Total, Limit: limit(info.Window), Model: model, At: line.Timestamp, Source: "Reported active context"}
		case "copilot":
			if line.Type == "session.start" && line.Data.SessionID != "" && line.Data.SessionID != session {
				return Unknown("Transcript belongs to a different session")
			}
			if line.Type == "session.compaction_complete" {
				out = Unknown("Waiting for a context reading after compaction")
				out.At = line.Timestamp
				continue
			}
			if line.Type != "session.usage_info" {
				continue
			}
			if !valid(line.Data.Tokens) {
				out = Unknown("Latest context event has no usable token count")
				continue
			}
			out = Snapshot{Tokens: line.Data.Tokens, Limit: limit(line.Data.Limit), Model: line.Data.Model, At: line.Timestamp, Source: "Reported active context"}
		default:
			return Unknown("This provider does not report context usage")
		}
	}
	if out.Tokens != nil && out.Limit == nil && out.Reason == "" {
		out.Reason = "Window size was not reported"
	}
	return out.AtTime(started, now)
}

// readGemini is the context agy counted for the conversation's latest model
// call and the model's window, both from its gen_metadata. Its usage
// counts are not context: a latest call without agy's own count is no
// reading. The database is copied to be read, so a reading is kept until
// the database or its log changes.
func readGemini(path string) Snapshot {
	key := geminiStamp(path)
	geminiCache.Lock()
	cached, hit := geminiCache.m[path]
	geminiCache.Unlock()
	if hit && key != "" && cached.key == key {
		return cached.snap
	}
	call, ok, err := antigravity.LatestCall(path)
	var out Snapshot
	switch {
	case errors.Is(err, agent.ErrRetry):
		return Unknown("Gemini was writing this conversation; the next reading follows shortly")
	case err != nil:
		return Snapshot{Reason: "Context unavailable", Error: fmt.Sprintf("Could not read context: %v", err)}
	case !ok:
		out = Unknown("No current context reading was found in recent transcript data")
	case call.Context <= 0 || call.Context > maxTokens:
		out = Unknown("Latest model call has no usable context token count")
	default:
		out = Snapshot{Tokens: ptr(call.Context), Limit: limit(ptr(call.Window)), Model: call.Model, At: call.At, Source: "Reported active context"}
	}
	if key != "" {
		geminiCache.Lock()
		if len(geminiCache.m) >= 64 {
			clear(geminiCache.m)
		}
		geminiCache.m[path] = geminiReading{key, out}
		geminiCache.Unlock()
	}
	return out
}

type geminiReading struct {
	key  string
	snap Snapshot
}

var geminiCache = struct {
	sync.Mutex
	m map[string]geminiReading
}{m: map[string]geminiReading{}}

// geminiStamp is the size and modification time of a database and its log,
// "" when the database cannot be looked at.
func geminiStamp(path string) string {
	db, err := os.Stat(path)
	if err != nil {
		return ""
	}
	key := fmt.Sprintf("%d/%d", db.Size(), db.ModTime().UnixNano())
	if wal, err := os.Stat(path + "-wal"); err == nil {
		key += fmt.Sprintf("/%d/%d", wal.Size(), wal.ModTime().UnixNano())
	}
	return key
}

func readTail(path string, bound int64) ([]byte, error) {
	// O_NONBLOCK prevents a replaced transcript FIFO from blocking the poll.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	off := max(int64(0), st.Size()-bound)
	b, err := io.ReadAll(io.NewSectionReader(f, off, st.Size()-off))
	if err != nil {
		return nil, err
	}
	if off > 0 {
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		} else {
			return nil, nil
		}
	}
	return b, nil
}

// Combine uses the newest valid observation. A newer statusline reset must
// invalidate older transcript usage immediately after compaction.
func Combine(transcript, statusline Snapshot, started, now time.Time) Snapshot {
	if !statusline.At.IsZero() && (transcript.At.IsZero() || !statusline.At.Before(transcript.At)) {
		return statusline.AtTime(started, now)
	}
	if transcript.Tokens != nil && transcript.Limit == nil && statusline.Limit != nil && !statusline.Stale && statusline.Model == transcript.Model && !strings.Contains(transcript.Reason, "compaction") {
		transcript.Limit = statusline.Limit
		transcript.Reason = "Latest request input; window size from this session's statusline"
	}
	return transcript.AtTime(started, now)
}
