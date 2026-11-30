package antigravity

import (
	"database/sql"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
)

// The fixtures build agy's on-disk layout from scratch with package agytest:
// the schema and the protocol buffer field numbers observed in agy 1.5.9,
// with synthetic ids, paths and text. No real conversation is copied.

var (
	pbUint         = agytest.Uint
	meta           = agytest.Meta
	concat         = agytest.Concat
	userStep       = agytest.UserStep
	replyStep      = agytest.ReplyStep
	toolCallStep   = agytest.ToolCallStep
	toolResultStep = agytest.ToolResultStep
	genMeta        = agytest.GenMeta
)

type fixStep struct {
	typ     int
	payload []byte
}

type fixConv struct {
	id, title, preview, workspace string
	lastUser, lastModified        time.Time
	steps                         []fixStep
	gen                           [][]byte
	noDB                          bool
}

func openFixture(t *testing.T, path string) *sql.DB { return agytest.Open(t, path) }

func exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	agytest.Exec(t, db, q, args...)
}

// buildHome writes an agy data root holding these conversations and returns
// it. The databases are left checkpointed and closed.
func buildHome(t *testing.T, convs ...fixConv) string {
	t.Helper()
	var out []agytest.Conv
	for _, c := range convs {
		x := agytest.Conv{ID: c.id, Title: c.title, Preview: c.preview, Workspace: c.workspace,
			LastUser: c.lastUser, LastModified: c.lastModified, Gen: c.gen, NoDB: c.noDB}
		for _, s := range c.steps {
			x.Steps = append(x.Steps, agytest.Step{Type: s.typ, Payload: s.payload})
		}
		out = append(out, x)
	}
	return agytest.BuildHome(t, out...)
}

var t0 = time.Date(2026, 11, 1, 9, 0, 0, 123456789, time.UTC)

// greeting is a two-step conversation like the first one agy makes.
func greeting(id string) fixConv {
	return fixConv{id: id, title: "General Greeting", preview: "General Greeting", workspace: "/work/repo",
		lastUser: t0, lastModified: t0.Add(6 * time.Second),
		steps: []fixStep{{14, userStep(id, "Hi", "/work/repo", t0)}, {15, replyStep(id, "Hi! How can I help you today?", t0.Add(6*time.Second))}},
		gen:   [][]byte{genMeta("gemini-test-model", 1)}}
}
