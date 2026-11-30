package ingest

import (
	"context"
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/claude"
	"github.com/Andr0id88/hivemind/internal/agent/codex"
	"github.com/Andr0id88/hivemind/internal/agent/copilot"
	"github.com/Andr0id88/hivemind/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParserRevisionReparsesUnchangedFileOnceAndRetainsBaseline(t *testing.T) {
	st, scanner, path := setup(t, false)
	write(t, path, `{"k":"kept","n":12}`+"\n", false)
	scanner.Scan(context.Background())
	old, _, _ := st.File(path)
	old.ParserRevision = 0
	old.Diagnostics.Unknown = 7
	if err := st.Apply(path, old, nil); err != nil {
		t.Fatal(err)
	}
	report := scanner.Scan(context.Background())
	if report.Agents[0].Read != 1 {
		t.Fatal("unchanged stale parser skipped", report)
	}
	current, _, _ := st.File(path)
	if current.ParserRevision != agent.ParserRevision || current.Diagnostics.Unknown != 0 || !current.Diagnostics.HadActivity {
		t.Fatal(current)
	}
	usage, _ := st.Since("fake", time.Time{})
	if usage.Input != 12 {
		t.Fatal("reindex duplicated usage", usage)
	}
	if report = scanner.Scan(context.Background()); report.Agents[0].Read != 0 {
		t.Fatal("current revision reparsed again", report)
	}
	// Revision replacement retains the old activity baseline even if new parsing yields no events.
	current.ParserRevision = 0
	if err := st.Apply(path, current, nil); err != nil {
		t.Fatal(err)
	}
	src := agent.Source{Path: path, NewParser: func() agent.Parser { return &ignoredFormatParser{} }}
	if _, _, err := scanner.fileAgent(src, "fake"); err != nil {
		t.Fatal(err)
	}
	current, _, _ = st.File(path)
	if !current.Diagnostics.ZeroAfterPrior || current.ParserRevision != agent.ParserRevision {
		t.Fatal("reindex lost previous activity", current)
	}
}

func TestSupplementaryAccountingNeverDoublesCanonicalUsageAndDetectsOnlyNewFormat(t *testing.T) {
	for _, provider := range []string{"codex", "claude", "copilot"} {
		t.Run(provider, func(t *testing.T) {
			home := t.TempDir()
			var adapter agent.Adapter
			var path, metadata, usage, supplement string
			switch provider {
			case "codex":
				adapter = &codex.Adapter{Home: home}
				path = filepath.Join(home, "sessions", "rollout-fixture.jsonl")
				metadata = codexMeta
				usage = codexUsage
				supplement = `{"type":"token_usage_record","payload":{"usage":{"input_tokens":100,"output_tokens":10,"total_tokens":110},"turn_token_usage":{"input_tokens":400,"output_tokens":40,"total_tokens":440},"thread_token_usage":{"input_tokens":900,"output_tokens":90,"total_tokens":990}}}` + "\n"
			case "claude":
				adapter = &claude.Adapter{Home: home}
				path = filepath.Join(home, "projects", "fixture", "session.jsonl")
				usage = `{"type":"assistant","sessionId":"fixture","requestId":"request","timestamp":"2026-10-01T10:00:01Z","message":{"id":"message","model":"fixture","usage":{"input_tokens":100,"output_tokens":10}}}` + "\n"
				supplement = `{"type":"cost-state","totalCostUSD":1,"modelUsage":{"fixture":{"inputTokens":900,"outputTokens":90}}}` + "\n"
			case "copilot":
				adapter = &copilot.Adapter{Home: home}
				path = filepath.Join(home, "session-state", "fixture", "events.jsonl")
				metadata = `{"type":"session.start","data":{"sessionId":"fixture"}}` + "\n"
				usage = `{"type":"model.model_call_success","timestamp":"2026-10-01T10:00:01Z","data":{"callId":"call","modelCall":{"model":"fixture"},"responseUsage":{"prompt_tokens":100,"completion_tokens":10}}}` + "\n"
				supplement = `{"type":"session.usage_checkpoint","data":{"totalNanoAiu":100,"totalPremiumRequests":2}}` + "\n"
			}
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			st, err := store.Open(filepath.Join(home, "cache.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			scanner := New(st, adapter)
			scanner.batch = 10
			scan := func() agent.FormatStats {
				t.Helper()
				r := scanner.Scan(context.Background())
				if r.Agents[0].Err != "" {
					t.Fatal(r)
				}
				d, e := st.FormatStats()
				if e != nil {
					t.Fatal(e)
				}
				return d[provider]
			}
			write(t, path, metadata+supplement, false)
			d := scan()
			if d.Unknown != 0 || !d.MissingAccounting || !strings.Contains(d.Warning(), "supplementary accounting without a supported usage record") {
				t.Fatal("new-only accounting hidden", d)
			}
			write(t, path, "\n", true)
			if !scan().MissingAccounting {
				t.Fatal("blank append cleared missing coverage")
			}
			write(t, path, usage, true)
			d = scan()
			if d.Warns() || d.UsageRecords != 1 || d.SupplementaryRecords != 1 {
				t.Fatal("canonical append did not repair coverage", d)
			}
			write(t, path, supplement, true)
			d = scan()
			totals, _ := st.Since(provider, time.Time{})
			if d.Warns() || totals.Input != 100 || totals.Output != 10 {
				t.Fatal("supplement counted as usage", d, totals)
			}
			// A malformed supplementary accounting object remains a real warning.
			bad := strings.Replace(supplement, "100", `"unknown"`, 1)
			if provider == "claude" {
				bad = strings.Replace(supplement, "900", `"unknown"`, 1)
			}
			write(t, path, bad, true)
			if !scan().Warns() {
				t.Fatal("changed supplementary accounting shape hidden")
			}
		})
	}
}
