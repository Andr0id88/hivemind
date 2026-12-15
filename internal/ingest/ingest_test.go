package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

// lineParser reads {"k":"key","n":tokens} lines into Usage events. stateful
// adds a running line count to the key, so a resumed read would show up as
// keys numbered from zero again.
type lineParser struct {
	seen     int
	stateful bool
}

func (p *lineParser) Line(b []byte) ([]agent.Event, error) {
	var l struct {
		K string `json:"k"`
		N int64  `json:"n"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	p.seen++
	key := l.K
	if p.stateful {
		key = key + "#" + string(rune('0'+p.seen))
	}
	return []agent.Event{agent.Usage{Agent: "fake", Key: key, Session: "s", At: time.Now(), Input: l.N}}, nil
}

type fake struct {
	path     string
	stateful bool
}

func (f fake) ID() string                        { return "fake" }
func (f fake) Name() string                      { return "Fake" }
func (f fake) Probe(context.Context) agent.Probe { return agent.Probe{Found: true} }
func (f fake) Sources() ([]agent.Source, error) {
	return []agent.Source{{Path: f.path, Stateful: f.stateful,
		NewParser: func() agent.Parser { return &lineParser{stateful: f.stateful} }}}, nil
}

func setup(t *testing.T, stateful bool) (*store.Store, *Scanner, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	path := filepath.Join(dir, "log.jsonl")
	return st, New(st, fake{path: path, stateful: stateful}), path
}

func write(t *testing.T, path, s string, appendMode bool) {
	t.Helper()
	flag := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendMode {
		flag = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(path, flag, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func total(t *testing.T, st *store.Store) int64 {
	t.Helper()
	tot, err := st.Since("fake", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return tot.Input
}

func scan(t *testing.T, sc *Scanner) Report {
	t.Helper()
	r := sc.Scan(context.Background())
	for _, a := range r.Agents {
		if a.Err != "" {
			t.Fatalf("scan error: %s", a.Err)
		}
	}
	return r
}

func TestAppendAndPartialLine(t *testing.T) {
	st, sc, path := setup(t, false)
	write(t, path, `{"k":"a","n":1}`+"\n"+`{"k":"b","n":2}`+"\n"+`{"k":"c","n":`, false)
	scan(t, sc)
	if got := total(t, st); got != 3 {
		t.Fatalf("after first scan: %d, want 3 (partial line waits)", got)
	}
	write(t, path, `4}`+"\n", true)
	scan(t, sc)
	if got := total(t, st); got != 7 {
		t.Fatalf("after completing the line: %d, want 7", got)
	}
	scan(t, sc)
	if got := total(t, st); got != 7 {
		t.Fatalf("unchanged file rescanned into %d, want 7", got)
	}
}

func TestTruncatedFileIsReread(t *testing.T) {
	st, sc, path := setup(t, false)
	write(t, path, `{"k":"a","n":10}`+"\n"+`{"k":"b","n":20}`+"\n", false)
	scan(t, sc)
	write(t, path, `{"k":"z","n":5}`+"\n", false)
	scan(t, sc)
	if got := total(t, st); got != 5 {
		t.Fatalf("after truncation: %d, want 5 (old rows dropped)", got)
	}
}

func TestStatefulFileIsRereadFromStart(t *testing.T) {
	st, sc, path := setup(t, true)
	write(t, path, `{"k":"a","n":1}`+"\n", false)
	scan(t, sc)
	write(t, path, `{"k":"a","n":2}`+"\n", true)
	scan(t, sc)
	// Reread from the start: keys a#1 and a#2. Resumed, the second line
	// would be a#1 again and replace the first.
	if got := total(t, st); got != 3 {
		t.Fatalf("stateful append: %d, want 3", got)
	}
}

func TestBadLinesAreCountedNotFatal(t *testing.T) {
	st, sc, path := setup(t, false)
	write(t, path, "garbage\n"+`{"k":"a","n":1}`+"\n", false)
	r := scan(t, sc)
	if r.Agents[0].Skipped != 1 {
		t.Errorf("skipped = %d, want 1", r.Agents[0].Skipped)
	}
	if got := total(t, st); got != 1 {
		t.Errorf("total %d, want 1", got)
	}
}

func TestOversizedLineIsSkippedNotStuck(t *testing.T) {
	st, sc, path := setup(t, false)
	sc.maxLine = 64 // bytes, so the test needs no 64 MB file
	long := `{"k":"big","n":1000,"pad":"` + strings.Repeat("x", 200) + `"}`
	write(t, path, long+"\n"+`{"k":"after","n":1}`+"\n", false)
	r := scan(t, sc)
	if got := total(t, st); got != 1 {
		t.Fatalf("total %d, want 1 (only the line after the oversized one)", got)
	}
	if r.Agents[0].Skipped != 1 {
		t.Errorf("skipped %d, want 1", r.Agents[0].Skipped)
	}
	write(t, path, `{"k":"later","n":2}`+"\n", true)
	scan(t, sc)
	if got := total(t, st); got != 3 {
		t.Fatalf("after append: %d, want 3 (offset moved past the oversized line)", got)
	}
}

func TestRemovedFileIsReported(t *testing.T) {
	st, sc, path := setup(t, false)
	write(t, path, `{"k":"a","n":1}`+"\n", false)
	scan(t, sc)
	os.Remove(path)
	// The fake still lists the file: the missing file is forgotten and the
	// scan counts as a change.
	if r := scan(t, sc); r.Agents[0].Read != 1 {
		t.Errorf("a listed file that vanished did not count as a change: %+v", r)
	}
	if got := total(t, st); got != 0 {
		t.Errorf("rows of a deleted file remain: %d", got)
	}
	if r := scan(t, sc); r.Agents[0].Read != 0 {
		t.Errorf("an already forgotten file counted again: %+v", r)
	}
}

func TestUnlistedDeletedFileIsForgotten(t *testing.T) {
	st, _, path := setup(t, false)
	write(t, path, `{"k":"a","n":5}`+"\n", false)
	New(st, fake{path: path}).Scan(context.Background())
	os.Remove(path)
	// An adapter whose walk no longer finds it lists nothing.
	r := New(st, fake{path: filepath.Join(filepath.Dir(path), "other.jsonl")}).Scan(context.Background())
	if r.Removed != 1 {
		t.Errorf("removed = %d, want 1", r.Removed)
	}
	if got := total(t, st); got != 0 {
		t.Errorf("rows of a deleted, unlisted file remain: %d", got)
	}
}

// many lists n files, every other one with a bad line, and one that is
// missing, so a parallel scan has errors and skips to keep in order.
type many struct {
	dir string
	n   int
}

func (m many) ID() string                        { return "many" }
func (m many) Name() string                      { return "Many" }
func (m many) Probe(context.Context) agent.Probe { return agent.Probe{Found: true} }
func (m many) Sources() ([]agent.Source, error) {
	var out []agent.Source
	for i := range m.n {
		out = append(out, agent.Source{Path: filepath.Join(m.dir, fmt.Sprintf("f%03d.jsonl", i)),
			NewParser: func() agent.Parser { return &lineParser{} }})
	}
	return out, nil
}

func TestParallelScanReadsEveryFileOnceInOrder(t *testing.T) {
	dir := t.TempDir()
	m := many{dir: dir, n: 64}
	for i := range m.n {
		body := fmt.Sprintf(`{"k":"a%d","n":1}`+"\n"+`{"k":"b%d","n":2}`+"\n", i, i)
		if i%2 == 1 {
			body += "garbage\n"
		}
		mode := os.FileMode(0o644)
		if i == 7 || i == 40 { // unreadable
			mode = 0
		}
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%03d.jsonl", i)), []byte(body), mode)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := New(st, m)
	r := sc.Scan(context.Background())
	a := r.Agents[0]
	if a.Files != 64 || a.Read != 62 || a.Skipped != 31 {
		t.Errorf("report %+v, want 64 files, 62 read, 31 skipped", a)
	}
	// The first failing file in list order, as a serial scan reports it.
	if !strings.Contains(a.Err, "f007.jsonl") {
		t.Errorf("err %q, want the first failing file", a.Err)
	}
	if got := total(t, st); got != 62*3 {
		t.Errorf("total %d, want %d", got, 62*3)
	}
	// Nothing new: nothing is read again.
	if r := sc.Scan(context.Background()); r.Agents[0].Read != 0 {
		t.Errorf("second scan read %d files", r.Agents[0].Read)
	}
}

// keyParser records the order lines arrive in: each line's key is its
// own "k", and the last line read for a key is the row kept. A batched,
// parallel read must hand the store the same events in the same order.
func TestBigFileParsedInBatchesKeepsLineOrder(t *testing.T) {
	st, sc, path := setup(t, false)
	sc.batch = 256 // bytes, so a small file is split into many batches
	var b strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&b, `{"k":"l%d","n":%d}`+"\n", i, i%7+1)
		if i%97 == 0 {
			b.WriteString("garbage\n")
		}
	}
	write(t, path, b.String(), false)
	r := scan(t, sc)
	want := int64(0)
	for i := range 2000 {
		want += int64(i%7 + 1)
	}
	if got := total(t, st); got != want || r.Agents[0].Skipped != 21 {
		t.Errorf("total %d skipped %d, want %d and 21", got, r.Agents[0].Skipped, want)
	}
	// It resumes at the end like a serial read: an appended line is read alone.
	write(t, path, `{"k":"tail","n":1000}`+"\n", true)
	scan(t, sc)
	if got := total(t, st); got != want+1000 {
		t.Errorf("after append %d, want %d", got, want+1000)
	}
}

func TestEventsOfABatchedReadComeInLineOrder(t *testing.T) {
	var b strings.Builder
	for i := range 500 {
		fmt.Fprintf(&b, `{"k":"l%d","n":1}`+"\n", i)
	}
	sc := &Scanner{maxLine: maxLine, batch: 100, slots: make(chan struct{}, 4)}
	evs, pos, skipped := sc.parse(strings.NewReader(b.String()), 0, false, func() agent.Parser { return &lineParser{} })
	if len(evs) != 500 || skipped != 0 || pos != int64(b.Len()) {
		t.Fatalf("%d events, pos %d, skipped %d", len(evs), pos, skipped)
	}
	for i, e := range evs {
		if k := e.(agent.Usage).Key; k != fmt.Sprintf("l%d", i) {
			t.Fatalf("event %d is %s", i, k)
		}
	}
}

// slowParser holds every line until release closes, so a scan can be
// watched while it runs.
type slowParser struct{ release chan struct{} }

func (p slowParser) Line([]byte) ([]agent.Event, error) { <-p.release; return nil, nil }

type slow struct {
	dir     string
	n       int
	release chan struct{}
}

func (m slow) ID() string                        { return "slow" }
func (m slow) Name() string                      { return "Slow" }
func (m slow) Probe(context.Context) agent.Probe { return agent.Probe{Found: true} }
func (m slow) Sources() ([]agent.Source, error) {
	var out []agent.Source
	for i := range m.n {
		p := filepath.Join(m.dir, fmt.Sprintf("s%02d.jsonl", i))
		out = append(out, agent.Source{Path: p, NewParser: func() agent.Parser { return slowParser{m.release} }})
	}
	return out, nil
}

func TestProgressCountsFilesWhileAScanRuns(t *testing.T) {
	dir := t.TempDir()
	m := slow{dir: dir, n: 12, release: make(chan struct{})}
	for i := range m.n {
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("s%02d.jsonl", i)), []byte(`{"k":"a","n":1}`+"\n"), 0o644)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := New(st, m, fake{path: filepath.Join(dir, "none")})
	if p := sc.Progress(); p.Running {
		t.Fatalf("running before a scan: %+v", p)
	}
	done := make(chan Report)
	go func() { done <- sc.Scan(context.Background()) }()
	deadline := time.Now().Add(5 * time.Second)
	for p := sc.Progress(); !p.Running || p.Total != 13; p = sc.Progress() {
		if time.Now().After(deadline) {
			t.Fatalf("progress never showed the scan: %+v", p)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if p := sc.Progress(); p.Done >= p.Total || p.Started.IsZero() {
		t.Errorf("mid-scan %+v", p)
	}
	close(m.release)
	<-done
	if p := sc.Progress(); p.Running || p.Done != 13 || p.Total != 13 {
		t.Errorf("after the scan %+v", p)
	}
}

func TestRewrittenTranscriptThatGrowsBetweenScans(t *testing.T) {
	for _, replacement := range []string{"longer", "b"} {
		t.Run(replacement, func(t *testing.T) {
			st, sc, path := setup(t, false)
			write(t, path, "{\"k\":\"a\",\"n\":1}\n", false)
			scan(t, sc)
			// Truncation and the next writes occur between polls on the same inode.
			write(t, path, fmt.Sprintf("{\"k\":%q,\"n\":4}\n{\"k\":\"c\",\"n\":8}\n", replacement), false)
			sc = New(st, fake{path: path})
			scan(t, sc)
			if got := total(t, st); got != 12 {
				t.Fatalf("total after rewrite = %d, want 12", got)
			}
			write(t, path, "{\"k\":\"d\",\"n\":2}\n", true)
			scan(t, sc)
			if got := total(t, st); got != 14 {
				t.Fatalf("total after next append = %d, want 14", got)
			}
		})
	}
}

// With one small batch Line runs after the read, before its events are applied.
type writingParser struct {
	lineParser
	change func()
}

func (p *writingParser) Line(line []byte) ([]agent.Event, error) {
	events, err := p.lineParser.Line(line)
	p.change()
	return events, err
}

func TestTranscriptChangedDuringParse(t *testing.T) {
	for _, tc := range []struct {
		name       string
		appendOnly bool
		want       int64
	}{
		{"truncate and regrow", false, 12},
		{"append", true, 13},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, sc, path := setup(t, false)
			write(t, path, "{\"k\":\"a\",\"n\":1}\n", false)
			src := agent.Source{Path: path, NewParser: func() agent.Parser {
				return &writingParser{change: func() {
					write(t, path, "{\"k\":\"b\",\"n\":4}\n{\"k\":\"c\",\"n\":8}\n", tc.appendOnly)
				}}
			}}
			if _, _, err := sc.fileAgent(src, "fake"); err != nil {
				t.Fatal(err)
			}
			if tc.appendOnly && total(t, st) != 1 {
				t.Fatal("a concurrent append prevented the scan from making progress")
			}
			scan(t, sc)
			if got := total(t, st); got != tc.want {
				t.Fatalf("total after second scan = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestResumeAcrossOversizedAndUnfinishedLines(t *testing.T) {
	st, sc, path := setup(t, false)
	sc.maxLine = 128 // exercise many reads before the last newline
	write(t, path, "{\"k\":\"a\",\"n\":1}\n", false)
	scan(t, sc)
	for i, step := range []struct {
		data    string
		skipped int
	}{
		{strings.Repeat("large", 2500) + "\n" + strings.Repeat("pending", 800), 1},
		{" more partial data", 0},
		{"\n{\"k\":\"b\",\"n\":4}\n", 1},
		{"{\"k\":\"c\",\"n\":8}\n", 0},
	} {
		write(t, path, step.data, true)
		if skipped := scan(t, sc).Agents[0].Skipped; skipped != step.skipped {
			t.Fatalf("append %d skipped %d lines, want %d (only newly completed oversized lines)", i, skipped, step.skipped)
		}
	}
	if got := total(t, st); got != 13 {
		t.Fatalf("total after appends = %d, want 13", got)
	}
}

// Some filesystems update ctime only once per clock tick. Give the two
// writes distinct change times while keeping the original mtime fixed.
func writeWithRestoredTime(t *testing.T, path, data string, stamp time.Time) {
	t.Helper()
	before, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	write(t, path, data, false)
	for deadline := time.Now().Add(2 * time.Second); ; {
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if before == nil || before.Sys().(*syscall.Stat_t).Ctim != after.Sys().(*syscall.Stat_t).Ctim {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("filesystem change time did not advance")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSameSizeTranscriptRewriteWithRestoredTimestamp(t *testing.T) {
	st, sc, path := setup(t, false)
	stamp := time.Now().Add(-time.Hour)
	for _, n := range []int64{1, 7} {
		writeWithRestoredTime(t, path, fmt.Sprintf("{\"k\":\"a\",\"n\":%d}\n", n), stamp)
		scan(t, sc)
		if got := total(t, st); got != n {
			t.Errorf("cached %d tokens after rewrite, want %d", got, n)
		}
		if scan(t, sc).Agents[0].Read != 0 {
			t.Error("unchanged transcript read again")
		}
	}
}

func TestAppendAfterMiddleRewrite(t *testing.T) {
	st, sc, path := setup(t, false)
	log := func(value int) string {
		padding := strings.Repeat("x", 8500)
		return fmt.Sprintf("{\"k\":\"a\",\"n\":1,\"pad\":%q}\n{\"k\":\"b\",\"n\":%d}\n{\"k\":\"c\",\"n\":2,\"pad\":%q}\n", padding, value, padding)
	}
	write(t, path, log(3), false)
	scan(t, sc)
	if got := total(t, st); got != 6 {
		t.Fatalf("initial total = %d", got)
	}
	// An editor changes one digit between two large records, then the agent appends.
	write(t, path, log(9)+"{\"k\":\"d\",\"n\":4}\n", false)
	sc = New(st, fake{path: path})
	scan(t, sc)
	if got := total(t, st); got != 16 {
		t.Fatalf("total after rewrite and append = %d, want 16", got)
	}
	if scan(t, sc).Agents[0].Read != 0 {
		t.Fatal("unchanged transcript reread")
	}
}

func TestTruncateDuringScanKeepsLastGoodData(t *testing.T) {
	st, sc, path := setup(t, false)
	write(t, path, "{\"k\":\"old\",\"n\":7}\n", false)
	scan(t, sc)
	write(t, path, "{\"k\":\"b\",\"n\":1}\n", false)
	src := agent.Source{Path: path, NewParser: func() agent.Parser {
		// The scanner has sized the file but has not started reading it.
		if err := os.Truncate(path, 0); err != nil {
			t.Fatal(err)
		}
		return &lineParser{}
	}}
	if read, _, err := sc.fileAgent(src, "fake"); err == nil || read {
		t.Errorf("short read reported read=%t, err=%v", read, err)
	}
	if got := total(t, st); got != 7 {
		t.Errorf("total after interrupted read = %d, want 7", got)
	}
	write(t, path, "{\"k\":\"new\",\"n\":5}\n", false)
	scan(t, sc)
	if got := total(t, st); got != 5 {
		t.Fatalf("total after retry = %d, want 5", got)
	}
}
