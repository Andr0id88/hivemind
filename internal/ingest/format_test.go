package ingest

import (
	"context"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/codex"
	"github.com/Andr0id88/hivemind/internal/store"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const codexMeta = `{"timestamp":"2026-10-01T10:00:00Z","type":"session_meta","payload":{"id":"fixture","cwd":"/fixture"}}` + "\n"
const codexUsage = `{"timestamp":"2026-10-01T10:00:01Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"output_tokens":10,"total_tokens":110}}}}` + "\n"

func TestFormatWarningsSurviveUnchangedScanRestartBlankAppendAndRepair(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sessions", "rollout-fixture.jsonl")
	os.MkdirAll(filepath.Dir(file), 0700)
	os.WriteFile(file, []byte(codexMeta+codexUsage), 0600)
	path := filepath.Join(dir, "cache.db")
	st, e := store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	adapter := &codex.Adapter{Home: dir}
	scanner := New(st, adapter)
	scanner.Scan(context.Background())
	get := func() agent.FormatStats {
		t.Helper()
		stats, e := st.FormatStats()
		if e != nil {
			t.Fatal(e)
		}
		return stats["codex"]
	}
	if d := get(); d.Warns() || d.Parsed == 0 {
		t.Fatal("normal accounting not recognized", d)
	}
	os.WriteFile(file, []byte(codexMeta+`{"type":"event_msg","payload":{"type":"future.private-event","sensitive":"must never be retained"}}`+"\n{broken}\n"), 0600)
	scanner.Scan(context.Background())
	want := get()
	if want.Unknown != 1 || want.Malformed != 1 || !want.ZeroAfterPrior {
		t.Fatal("lost previous activity or changed format", want)
	}
	scanner.Scan(context.Background())
	if got := get(); got != want {
		t.Fatal("unchanged scan cleared warning", got)
	}
	st.Close()
	st, e = store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	scanner = New(st, adapter)
	scanner.Scan(context.Background())
	if got := get(); got != want {
		t.Fatal("restart cleared warning", got)
	}
	f, _ := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("\n")
	f.Close()
	scanner.Scan(context.Background())
	if got := get(); got.Unknown != want.Unknown || !got.ZeroAfterPrior {
		t.Fatal("blank append cleared warning", got)
	}
	replacement := file + ".next"
	os.WriteFile(replacement, []byte(codexMeta+codexUsage), 0600)
	os.Rename(replacement, file)
	scanner.Scan(context.Background())
	if got := get(); got.Warns() || got.Parsed == 0 {
		t.Fatal("valid reread did not repair warning", got)
	}
	os.Remove(file)
	scanner.Scan(context.Background())
	if got := get(); got.Lines != 0 {
		t.Fatal("deleted file diagnostics remain", got)
	}
}
func TestFormatMetadataAndInProgressFilesDoNotInventPreviousActivity(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sessions", "rollout-fixture.jsonl")
	os.MkdirAll(filepath.Dir(file), 0700)
	os.WriteFile(file, []byte(codexMeta+`{"type":"event_msg","payload":{"type":"agent_reasoning"}}`+"\n"+`{"type":"event_msg"`), 0600)
	st, e := store.Open(filepath.Join(dir, "cache.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	scanner := New(st, &codex.Adapter{Home: dir})
	scanner.Scan(context.Background())
	stats, _ := st.FormatStats()
	if d := stats["codex"]; d.Warns() || d.HadActivity || d.Parsed != 0 {
		t.Fatal("metadata/in-progress false warning", d)
	}
}
func TestFormatBatchesAggregateWithoutStoringUnknownNames(t *testing.T) {
	_, scanner, _ := setup(t, false)
	scanner.batch = 30
	input := strings.Repeat(`{"type":"progress"}`+"\n", 100) + strings.Repeat(`{"type":"private-name","secret":"private payload"}`+"\n", 7) + "{broken}\n"
	_, _, skipped, d, err := scanner.parseFormat(strings.NewReader(input), 0, false, func() agent.Parser { return &ignoredFormatParser{} })
	if err != nil {
		t.Fatal(err)
	}
	if skipped != 1 || d.Malformed != 1 || d.Unknown != 7 || d.Lines != 108 {
		t.Fatal(skipped, d)
	}
	if strings.Contains(fmt.Sprintf("%+v", d), "private") {
		t.Fatal("private event identifiers retained")
	}
}

type ignoredFormatParser struct{}

func (*ignoredFormatParser) FormatKind() string                 { return "claude-transcript" }
func (*ignoredFormatParser) Line([]byte) ([]agent.Event, error) { return nil, nil }

func BenchmarkFormatMixedTranscript(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "sessions", "rollout-fixture.jsonl")
	os.MkdirAll(filepath.Dir(path), 0700)
	os.WriteFile(path, []byte(codexMeta), 0600)
	sources, e := (&codex.Adapter{Home: dir}).Sources()
	if e != nil || len(sources) == 0 {
		b.Fatal(e)
	}
	constructor := sources[0].NewParser
	input := codexMeta + codexUsage
	for range 64 {
		input += `{"type":"response_item","payload":{"type":"function_call_output","call_id":"fixture","output":"` + strings.Repeat("tool output ", 4096) + `"}}` + "\n"
	}
	for _, diagnostics := range []bool{false, true} {
		name := "baseline"
		if diagnostics {
			name = "diagnostics"
		}
		b.Run(name, func(b *testing.B) {
			scanner := New(nil)
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				_, _, _, _, err := scanner.parseFormat(strings.NewReader(input), 0, true, func() agent.Parser {
					p := constructor()
					if !diagnostics {
						return formatless{p}
					}
					return p
				})
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

type formatless struct{ agent.Parser }

func TestFormatSameSizeReplacementAndRepairAreReparsed(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sessions", "rollout-fixture.jsonl")
	os.MkdirAll(filepath.Dir(file), 0700)
	valid := codexMeta + codexUsage
	broken := codexMeta + `{"type":"vendor_future"}` + "\n"
	broken += strings.Repeat(" ", len(valid)-len(broken)-1) + "\n"
	if len(valid) != len(broken) {
		t.Fatal("fixture not equal length")
	}
	path := filepath.Join(dir, "cache.db")
	st, e := store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	scanner := New(st, &codex.Adapter{Home: dir})
	for i, content := range []string{valid, broken, valid} {
		os.WriteFile(file, []byte(content), 0600)
		stamp := time.Unix(1000+int64(i), 0)
		os.Chtimes(file, stamp, stamp)
		scanner.Scan(context.Background())
		d, _ := st.FormatStats()
		if i == 1 {
			if d["codex"].Unknown != 1 || !d["codex"].ZeroAfterPrior {
				t.Fatal("same-size format change ignored", d)
			}
		} else if d["codex"].Warns() || d["codex"].Parsed == 0 {
			t.Fatal("same-size valid repair ignored", d)
		}
	}
}

type failedReader struct{}

func (failedReader) Read([]byte) (int, error) { return 0, errors.New("fixture read failure") }
func TestFormatReadFailureRetainsPreviousCacheEvidence(t *testing.T) {
	st, scanner, _ := setup(t, false)
	input := io.MultiReader(strings.NewReader(`{"type":"progress"}`+"\n"), failedReader{})
	_, _, _, _, e := scanner.parseFormat(input, 0, false, func() agent.Parser { return &ignoredFormatParser{} })
	if e == nil || !strings.Contains(e.Error(), "fixture read failure") {
		t.Fatal("non-EOF read failure swallowed", e)
	}
	// Reading a directory fails after Open/Stat, exercising the real file path's
	// error handling without a custom filesystem or access to a user transcript.
	path := t.TempDir()
	before := store.FileState{Inode: 123, Size: 40, Offset: 40, Diagnostics: agent.FormatStats{Agent: "fake", Unknown: 3, HadActivity: true}}
	if e = st.Apply(path, before, []agent.Event{agent.Usage{Agent: "fake", Key: "kept", At: time.Now(), Input: 40}}); e != nil {
		t.Fatal(e)
	}
	_, _, e = scanner.fileAgent(agent.Source{Path: path, Stateful: true, NewParser: func() agent.Parser { return &ignoredFormatParser{} }}, "fake")
	if e == nil {
		t.Fatal("directory read failed silently")
	}
	after, known, e := st.File(path)
	if e != nil || !known || after != before {
		t.Fatal("failed read applied empty offsets/diagnostics", after, e)
	}
}

func TestFormatPreviouslyActiveFileNowOnlyKnownRecordsWarns(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions", "rollout-fixture.jsonl")
	os.MkdirAll(filepath.Dir(path), 0700)
	os.WriteFile(path, []byte(codexMeta+codexUsage), 0600)
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	scanner := New(st, &codex.Adapter{Home: dir})
	scanner.Scan(context.Background())
	os.WriteFile(path, []byte(codexMeta), 0600)
	scanner.Scan(context.Background())
	stats, _ := st.FormatStats()
	d := stats["codex"]
	if !d.ZeroAfterPrior || d.Unknown != 0 || d.Malformed != 0 {
		t.Fatal("zero parsed events lost established baseline", d)
	}
	os.WriteFile(path, []byte(codexMeta+codexUsage), 0600)
	scanner.Scan(context.Background())
	stats, _ = st.FormatStats()
	if stats["codex"].Warns() {
		t.Fatal("new readable events did not clear zero-output warning")
	}
}
