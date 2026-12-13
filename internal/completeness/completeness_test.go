package completeness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
	"github.com/Andr0id88/hivemind/internal/approvals"
	"github.com/Andr0id88/hivemind/internal/brain/sweep"
	"github.com/Andr0id88/hivemind/internal/contextwindow"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/instructions"
	"github.com/Andr0id88/hivemind/internal/knowledgebundle"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/mcp"
	"github.com/Andr0id88/hivemind/internal/models"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/sessionexport"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/skills"
	"github.com/Andr0id88/hivemind/internal/takeover"
	"github.com/Andr0id88/hivemind/internal/timeline"
)

// PendingCapabilities is work planned but not built yet: agent id ->
// capability -> the task that builds it. A pending capability passes the
// completeness test; one that is implemented while still listed here fails
// it, so each task deletes its own rows. The final verification task asserts
// this table is empty.
var PendingCapabilities = map[string]map[agent.Capability]string{}

var agyProbeAt = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)

// probes ask each package's own table or switch whether it handles an agent.
// Every capability needs one.
func probes(t *testing.T) map[agent.Capability]func(id string) bool {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	homes := agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"), Copilot: filepath.Join(home, ".copilot"),
		Antigravity: filepath.Join(home, ".gemini", "antigravity-cli"), ClaudeJSON: filepath.Join(home, ".claude.json"),
		OpencodeData: filepath.Join(home, ".local", "share", "opencode"), OpencodeConfig: filepath.Join(home, ".config", "opencode")}
	project := filepath.Join(tmp, "project")
	os.MkdirAll(project, 0o700)
	empty := filepath.Join(tmp, "empty.jsonl")
	os.WriteFile(empty, nil, 0o600)
	// A session's own file: an empty transcript for the agents that write
	// JSON lines; Antigravity keeps a SQLite database per conversation, so
	// its readers get a synthetic one (an empty file is no database).
	agyHome := agytest.BuildHome(t, agytest.Conv{ID: "conv-probe", Workspace: "/work/repo", LastUser: agyProbeAt, LastModified: agyProbeAt,
		Steps: append(agytest.Exchange("conv-probe", "/work/repo", agyProbeAt, [2]string{"hi", "hello"}),
			agytest.Step{Type: 999, Payload: agytest.Concat(agytest.Uint(1, 999), agytest.Meta("conv-probe", agyProbeAt))},
			agytest.Step{Type: 998, Payload: []byte{0xff, 0xff, 0xff}})})
	// opencode keeps every session in one database: a session is
	// addressed inside it (agent.SessionPath). Its probe session has a
	// part of a known kind it does not read and one of a kind never seen.
	ocHome := filepath.Join(tmp, "opencode")
	ocDB := octest.BuildDB(t, ocHome, octest.Session{ID: "ses_probe", Slug: "probe", Directory: "/work/repo", Created: agyProbeAt, Updated: agyProbeAt,
		Messages: []octest.Message{
			{ID: "msg_1", Type: "user", Seq: 1, At: agyProbeAt, Text: "hi"},
			{ID: "msg_2", Type: "assistant", Seq: 2, At: agyProbeAt, Model: "probe-model", Tokens: octest.Tokens{Input: 3, Output: 1},
				Parts: []octest.Part{
					{Ordinal: 0, Type: "text", Data: json.RawMessage(`{"text":"hello"}`)},
					{Ordinal: 1, Type: "reasoning", Data: json.RawMessage(`{"text":"hmm"}`)},
					{Ordinal: 2, Type: "probe-unknown", Data: json.RawMessage(`{}`)},
				}},
		}})
	session := func(id string) string {
		switch id {
		case "gemini":
			return filepath.Join(agyHome, "conversations", "conv-probe.db")
		case "opencode":
			return agent.SessionPath(ocDB, "ses_probe")
		}
		return empty
	}
	return map[agent.Capability]func(string) bool{
		agent.CapLaunch: func(id string) bool {
			_, err := launch.Terminal(launch.Request{Kind: id, Dir: project}, "/bin/sh", home)
			return err == nil
		},
		agent.CapResume:   func(id string) bool { return len(launch.Resume(id, "x", "").Argv) > 0 },
		agent.CapHeadless: hive.Supports,
		agent.CapHistory: func(id string) bool {
			return slices.ContainsFunc(overview.Adapters(""), func(a agent.Adapter) bool { return a.ID() == id })
		},
		agent.CapLive:    live.Supports,
		agent.CapContext: contextwindow.Supports,
		// "not available" is a source the overview names for an agent that
		// keeps no limits; that agent declares why in agent.Unsupported.
		agent.CapQuota: func(id string) bool {
			from := overview.QuotaFrom(id)
			return from != "" && from != overview.QuotaNotAvailable
		},
		agent.CapModels: models.Supports,
		agent.CapInstructions: func(id string) bool {
			for _, f := range instructions.ProjectWithHomes(project, homes).Files {
				if slices.Contains(f.ReadBy, id) {
					return true
				}
			}
			return false
		},
		agent.CapSkills: func(id string) bool { return len(skills.RootsOf(homes)[id]) > 0 },
		agent.CapMCP: func(id string) bool {
			_, err := mcp.Plan(mcp.HomesOf(homes), mcp.Server{Agent: "not-an-agent", Name: "probe", Transport: "stdio", Command: "true"}, id)
			return err == nil
		},
		agent.CapApprovals: func(id string) bool {
			inv, err := approvals.Inspector{Homes: homes, Managed: []approvals.Source{}}.Inspect("global")
			return err == nil && slices.ContainsFunc(inv.Sources, func(s approvals.Source) bool { return s.Agent == id })
		},
		agent.CapTimeline: func(id string) bool { _, _, err := timeline.Read(id, session(id), project, nil); return err == nil },
		agent.CapTakeover: func(id string) bool { _, err := takeover.Read(id, session(id), project); return err == nil },
		agent.CapExport:   sessionexport.Supports,
		agent.CapDigest:   func(id string) bool { _, err := sweep.Build(id, session(id), 0, 1<<10); return err == nil },
		agent.CapBundle: func(id string) bool {
			b, err := knowledgebundle.Build("global", nil, nil, false)
			return err == nil && b.Manifest.Adapters[id] == 1
		},
		agent.CapSettings: func(id string) bool {
			for _, d := range (*settings.Store)(nil).Defs() {
				if d.Key == "defaults.agent" {
					return slices.ContainsFunc(d.Choices, func(c settings.Choice) bool { return c.Value == id })
				}
			}
			return false
		},
		agent.CapFormat: func(id string) bool {
			if id == "gemini" {
				// Its diagnostics come from its sources' reads, not from a
				// line parser's envelope: in the probe conversation the
				// well-formed step of another type is counted as unread, and
				// the one that is no protocol buffer as unknown, with a warning.
				srcs, err := (&antigravity.Adapter{Home: agyHome}).Sources()
				if err != nil || len(srcs) != 1 {
					return false
				}
				_, stats, err := srcs[0].Read()
				return err == nil && stats.Unread == 1 && stats.Unknown == 1 && stats.Warns()
			}
			if id == "opencode" {
				// Like Gemini's: counted from its sources' reads. The part
				// of a known kind is unread, the unseen one unknown, with a
				// warning.
				srcs, err := (&opencode.Adapter{Home: ocHome}).Sources()
				if err != nil || len(srcs) != 1 {
					return false
				}
				_, stats, err := srcs[0].Read()
				return err == nil && stats.Unread == 1 && stats.Unknown == 1 && stats.Warns()
			}
			return slices.ContainsFunc(overview.Adapters(""), func(a agent.Adapter) bool {
				_, ok := a.(agent.FormatParser)
				return ok && a.ID() == id
			})
		},
	}
}

func TestEveryAgentImplementsOrDeclaresEveryCapability(t *testing.T) {
	// Launch probes read the Codex home; keep them off the real one.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("COPILOT_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	ps := probes(t)
	for _, c := range agent.Capabilities {
		if ps[c] == nil {
			t.Errorf("capability %q has no probe", c)
		}
	}
	for _, id := range agent.IDs {
		for _, c := range agent.Capabilities {
			probe := ps[c]
			if probe == nil {
				continue
			}
			has := probe(id)
			why, declared := agent.Unsupported[id][c]
			note, pending := PendingCapabilities[id][c]
			switch {
			case has && declared:
				t.Errorf("%s %s: implemented, but agent.Unsupported still declares it (%q)", id, c, why)
			case has && pending:
				t.Errorf("%s %s: implemented; delete its PendingCapabilities row (%q)", id, c, note)
			case declared && pending:
				t.Errorf("%s %s: declared unsupported and pending at once", id, c)
			case !has && !declared && !pending:
				t.Errorf("%s %s: neither implemented nor declared in agent.Unsupported", id, c)
			}
		}
	}
}

// The three agents that came before the registry implement everything:
// nothing about them is pending or declared away.
func TestExistingAgentsHaveNothingPendingOrDeclared(t *testing.T) {
	for _, id := range []string{"claude", "codex", "copilot"} {
		if len(PendingCapabilities[id]) > 0 || len(agent.Unsupported[id]) > 0 {
			t.Errorf("%s: pending %v, unsupported %v", id, PendingCapabilities[id], agent.Unsupported[id])
		}
	}
}

func TestPendingCapabilitiesNameRegisteredAgents(t *testing.T) {
	for id, caps := range PendingCapabilities {
		if _, ok := agent.Lookup(id); !ok {
			t.Errorf("PendingCapabilities names %q, which is not in the registry", id)
		}
		for c, note := range caps {
			if !slices.Contains(agent.Capabilities, c) || note == "" {
				t.Errorf("PendingCapabilities[%s][%s] = %q", id, c, note)
			}
		}
	}
}

// Nothing is left pending at release: every capability of every agent is
// built or declared unsupported with its reason.
func TestNothingIsPending(t *testing.T) {
	for id, caps := range PendingCapabilities {
		for c, note := range caps {
			t.Errorf("%s %s is still pending (%q): build it or declare it unsupported", id, c, note)
		}
	}
}
