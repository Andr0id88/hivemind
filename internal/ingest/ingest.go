// Package ingest reads the adapters' files into the store, incrementally.
//
// Each file is remembered by inode, size and the offset read up to. A file
// that grew is read from that offset; one that shrank or was replaced has its
// rows dropped and is read again from the start. Reading stops at the last
// newline, so a line the agent is still writing waits for the next scan.
package ingest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

// maxLine bounds one JSONL line. Transcripts embed whole tool results, so
// lines of several megabytes are ordinary; a longer one is skipped.
const maxLine = 64 << 20

// Scanner runs the adapters against the store.
type Scanner struct {
	store    *store.Store
	adapters []agent.Adapter
	maxLine  int
	batch    int           // bytes of lines parsed together in a large file
	slots    chan struct{} // batches being parsed, across every file at once
	mu       sync.Mutex    // one scan at a time

	progress sync.Mutex
	started  time.Time
	done     atomic.Int64
	total    int
}

// Progress is how far the running scan is: files examined of those listed.
// A scan that reads little ends before anyone looks; a first scan of a
// large history is what this is for.
type Progress struct {
	Running bool      `json:"running"`
	Started time.Time `json:"started"`
	Done    int       `json:"done"`
	Total   int       `json:"total"`
}

func (s *Scanner) Progress() Progress {
	s.progress.Lock()
	defer s.progress.Unlock()
	return Progress{Running: !s.started.IsZero(), Started: s.started, Done: int(s.done.Load()), Total: s.total}
}

// batchBytes is how much of a large file one worker parses at a time.
const batchBytes = 4 << 20

func New(st *store.Store, adapters ...agent.Adapter) *Scanner {
	return &Scanner{store: st, adapters: adapters, maxLine: maxLine, batch: batchBytes,
		slots: make(chan struct{}, runtime.GOMAXPROCS(0))}
}

// Adapters returns the adapters in the order they were given.
func (s *Scanner) Adapters() []agent.Adapter { return s.adapters }

// AgentReport is one agent's part of a scan.
type AgentReport struct {
	ID      string
	Files   int // files examined
	Read    int // files that had anything new
	Skipped int // malformed lines
	Err     string
}

// Report is one scan. Removed counts files gone since the last scan whose
// rows were dropped: a deleted transcript changes what the Overview shows
// though nothing was read.
type Report struct {
	Agents  []AgentReport
	Removed int
}

// Scan reads whatever is new. One agent's failure does not stop the others.
func (s *Scanner) Scan(ctx context.Context) Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	var r Report
	listed := map[string]bool{}
	// Every adapter's files are listed first, so progress has its total.
	type listing struct {
		srcs []agent.Source
		err  error
	}
	lists := make([]listing, len(s.adapters))
	total := 0
	listedDatabases := make(map[string]bool)
	for i, a := range s.adapters {
		srcs, err := a.Sources()
		lists[i] = listing{srcs, err}
		if db, ok := a.(agent.SessionDatabase); ok && err == nil {
			listedDatabases[db.SessionDatabase()] = true
		}
		total += len(srcs)
		for _, src := range srcs {
			listed[src.Path] = true
		}
	}
	s.progress.Lock()
	s.started, s.total = time.Now(), total
	s.done.Store(0)
	s.progress.Unlock()
	defer func() {
		s.progress.Lock()
		s.started = time.Time{}
		s.progress.Unlock()
	}()
	for i, a := range s.adapters {
		ar := AgentReport{ID: a.ID()}
		srcs, err := lists[i].srcs, lists[i].err
		// A listing that collided with the agent's own write is retried
		// next scan and, like such a read, not reported.
		if err != nil && !errors.Is(err, agent.ErrRetry) {
			ar.Err = err.Error()
		}
		// Files are read and parsed in parallel: parsing is the cost, and
		// each file has its own parser. The store has one connection, so
		// its calls still run one at a time. Results keep the list order,
		// so the report reads as a serial scan's would.
		type result struct {
			done    bool
			read    bool
			skipped int
			err     error
		}
		results := make([]result, len(srcs))
		jobs := make(chan int)
		var wg sync.WaitGroup
		for range min(runtime.GOMAXPROCS(0), max(len(srcs), 1)) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					read, skipped, err := s.fileAgent(srcs[i], a.ID())
					results[i] = result{true, read, skipped, err}
					s.done.Add(1)
				}
			}()
		}
	feed:
		for i := range srcs {
			if ctx.Err() != nil { // a select may still pick the send
				break
			}
			select {
			case jobs <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(jobs)
		wg.Wait()
		for i, res := range results {
			if !res.done {
				continue
			}
			ar.Files++
			if res.err != nil && ar.Err == "" {
				ar.Err = srcs[i].Path + ": " + res.err.Error()
			}
			if res.read {
				ar.Read++
			}
			ar.Skipped += res.skipped
		}
		r.Agents = append(r.Agents, ar)
	}
	// Files no adapter lists any more and that are gone: a deleted
	// transcript, which the adapters' directory walks simply stop finding.
	// A session inside a shared database never stats on its own: it is
	// gone when its database is, or when its own successful listing no
	// longer names it. A listing that failed (the database was busy)
	// says nothing, so its sessions keep their rows while the file exists.
	if known, err := s.store.Files(); err == nil {
		for _, path := range known {
			if listed[path] {
				continue
			}
			_, statErr := agent.StatFile(path)
			gone := errors.Is(statErr, os.ErrNotExist)
			if db, session := agent.SplitSessionPath(path); session != "" && statErr == nil && listedDatabases[db] {
				gone = true
			}
			if gone && s.store.ResetFile(path) == nil {
				r.Removed++
			}
		}
	}
	return r
}

// Sample the first and last 4 KiB of complete lines without hashing a whole
// large transcript every time the agent appends a line.
const sampleBytes = 4096

type resumeSample struct {
	head, tail []byte
	complete   []byte // snapshot at the last newline, before any partial record
}

func (r *resumeSample) digest() string {
	return fmt.Sprintf("%x", sha256.Sum256(r.complete))
}

// Read only the previously indexed bytes needed to verify a resume.
func readResumeSample(f *os.File, offset int64) (resumeSample, error) {
	head := min(offset, sampleBytes)
	tail := min(offset-head, sampleBytes)
	buf := make([]byte, head+tail)
	if _, err := f.ReadAt(buf[:head], 0); err != nil {
		return resumeSample{}, err
	}
	if tail > 0 {
		if _, err := f.ReadAt(buf[head:], offset-tail); err != nil {
			return resumeSample{}, err
		}
	}
	return resumeSample{head: buf[:head:head], tail: buf[head:], complete: bytes.Clone(buf)}, nil
}

// Tee the exact bytes passed to the parser. Reading the file again afterwards
// could pair the old events with a new prefix after a truncate and regrow.
func (r *resumeSample) Write(p []byte) (int, error) {
	end := bytes.LastIndexByte(p, '\n') + 1
	if end > 0 {
		r.add(p[:end])
		r.complete = append(r.complete[:0], r.head...)
		r.complete = append(r.complete, r.tail...)
	}
	r.add(p[end:])
	return len(p), nil
}

func (r *resumeSample) add(p []byte) {
	n := min(sampleBytes-len(r.head), len(p))
	r.head = append(r.head, p[:n]...)
	p = p[n:]
	if len(p) >= sampleBytes {
		r.tail = append(r.tail[:0], p[len(p)-sampleBytes:]...)
		return
	}
	if drop := len(r.tail) + len(p) - sampleBytes; drop > 0 {
		r.tail = append(r.tail[:0], r.tail[drop:]...)
	}
	r.tail = append(r.tail, p...)
}

// changeToken distinguishes an in-place rewrite even when a sync tool
// restores the original modification time. Keep the previous stamp for
// normal writes where both timestamps agree, avoiding a full cache rebuild.
func changeToken(info os.FileInfo) int64 {
	modified := info.ModTime().UnixNano()
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		changed := st.Ctim.Nano()
		if changed != modified {
			h := fnv.New64a()
			fmt.Fprintf(h, "%d/%d", modified, changed)
			return int64(h.Sum64())
		}
	}
	return modified
}

func (s *Scanner) fileAgent(src agent.Source, agentID string) (read bool, skipped int, err error) {
	if src.Read != nil {
		return s.whole(src, agentID)
	}
	f, err := os.Open(src.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// Listed but gone: forget it, and count it as a change if it
			// was known.
			_, known, _ := s.store.File(src.Path)
			if err := s.store.ResetFile(src.Path); err != nil {
				return false, 0, err
			}
			return known, 0, nil
		}
		return false, 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, 0, err
	}
	var inode uint64
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		inode = st.Ino
	}
	prev, known, err := s.store.File(src.Path)
	if err != nil {
		return false, 0, err
	}
	size := info.Size()
	modified := changeToken(info)
	reindex := known && prev.ParserRevision != agent.ParserRevision
	if known && !reindex && prev.Inode == inode && prev.Size == size && prev.Modified == modified {
		return false, 0, nil
	}
	var sample resumeSample
	offset := int64(0)
	replace := known && (reindex || prev.Inode != inode || size <= prev.Size || size < prev.Offset || src.Stateful)
	if known && !replace && prev.Offset > 0 {
		previous, err := readResumeSample(f, prev.Offset)
		if err != nil {
			return false, 0, err
		}
		matches, err := s.store.CanResume(src.Path, prev.Offset, previous.digest())
		if err != nil {
			return false, 0, err
		}
		if matches {
			sample = previous
			offset = prev.Offset
		} else {
			replace = true
		}
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return false, 0, err
	}

	reader := io.LimitReader(f, size-offset)
	if !src.Stateful {
		reader = io.TeeReader(reader, &sample)
	}
	events, pos, skipped, diagnostics, parseErr := s.parseFormat(reader, offset, src.Stateful, src.NewParser)
	if parseErr != nil {
		return false, skipped, parseErr
	}
	diagnostics.Agent = agentID
	if known && !replace {
		diagnostics.Add(prev.Diagnostics)
	}
	diagnostics.HadActivity = prev.Diagnostics.HadActivity || prev.Diagnostics.Parsed > 0 || diagnostics.Parsed > 0
	diagnostics.MissingAccounting = diagnostics.SupplementaryRecords > 0 && diagnostics.UsageRecords == 0
	diagnostics.ZeroAfterPrior = diagnostics.HadActivity && diagnostics.Parsed == 0 && diagnostics.Lines > 0

	var digest string
	if !src.Stateful && pos > 0 {
		digest = sample.digest()
	}
	if err := s.store.Apply(src.Path, store.FileState{Inode: inode, Size: size, Offset: pos, ResumeHash: digest, Modified: modified, ParserRevision: agent.ParserRevision, Diagnostics: diagnostics, Replace: replace}, events); err != nil {
		return false, skipped, err
	}
	return true, skipped, nil
}

// whole reads a source and its companions. Modified holds a change token
// for each file's identity, size and timestamps. An aggregate size and the newest
// mtime alone can miss a replaced log, including for single-session databases.
func (s *Scanner) whole(src agent.Source, agentID string) (read bool, skipped int, err error) {
	var inode uint64
	var size int64
	exists := false
	// A session inside a shared database is its database: the inode is
	// the real file's, which Also usually names too and is counted once.
	file, _ := agent.SplitSessionPath(src.Path)
	revision := fnv.New64a()
	files := []string{file}
	for _, p := range src.Also {
		if p != file {
			files = append(files, p)
		}
	}
	for i, p := range files {
		info, err := os.Stat(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return false, 0, err
		}
		exists = true
		var dev, ino uint64
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			dev, ino = st.Dev, st.Ino
		}
		if i == 0 {
			inode = ino
		}
		fmt.Fprintf(revision, "%d/%d/%d/%d/%d;", i, dev, ino, info.Size(), changeToken(info))
		size += info.Size()
	}
	modified := int64(revision.Sum64())
	prev, known, err := s.store.File(src.Path)
	if err != nil {
		return false, 0, err
	}
	if !exists {
		if err := s.store.ResetFile(src.Path); err != nil {
			return false, 0, err
		}
		return known, 0, nil
	}
	if known && prev.ParserRevision == agent.ParserRevision && prev.Inode == inode && prev.Size == size && prev.Modified == modified {
		return false, 0, nil
	}
	events, diagnostics, readErr := src.Read()
	if errors.Is(readErr, agent.ErrRetry) {
		// Nothing is applied, so the stored state still differs from the
		// files and the next scan reads again.
		return false, 0, nil
	}
	if readErr != nil && known {
		// Never replace cached history with a partial or empty snapshot.
		// Keep the original stamp so the next scan retries the failed read.
		return false, int(diagnostics.Malformed), readErr
	}
	diagnostics.Agent = agentID
	diagnostics.HadActivity = prev.Diagnostics.HadActivity || prev.Diagnostics.Parsed > 0 || diagnostics.Parsed > 0
	diagnostics.MissingAccounting = diagnostics.SupplementaryRecords > 0 && diagnostics.UsageRecords == 0
	diagnostics.ZeroAfterPrior = diagnostics.HadActivity && diagnostics.Parsed == 0 && diagnostics.Lines > 0
	skipped = int(diagnostics.Malformed)
	if readErr != nil {
		// On first discovery keep any readable summary and retry next scan.
		modified = 0
	}
	if err := s.store.Apply(src.Path, store.FileState{Inode: inode, Size: size, Offset: size, Modified: modified, ParserRevision: agent.ParserRevision, Diagnostics: diagnostics, Replace: known}, events); err != nil {
		return false, skipped, err
	}
	return true, skipped, readErr
}

// parse reads lines from offset to the last newline and parses them: the
// events in line order, the offset after the last complete line, and the
// lines skipped. A stateful parser reads every line in turn. Any other
// parser may start at any line, so a large file is cut into batches that
// workers parse at once, each with its own parser, and the events are put
// back in line order: which line's row a key keeps is the same as when
// read in turn.
func (s *Scanner) parse(r io.Reader, offset int64, stateful bool, newParser func() agent.Parser) ([]agent.Event, int64, int) {
	events, pos, skipped, _, _ := s.parseFormat(r, offset, stateful, newParser)
	return events, pos, skipped
}
func (s *Scanner) parseFormat(r io.Reader, offset int64, stateful bool, newParser func() agent.Parser) ([]agent.Event, int64, int, agent.FormatStats, error) {
	br := bufio.NewReaderSize(r, min(1<<20, s.maxLine))
	pos, skipped := offset, 0
	diagnostics := agent.FormatStats{}
	var readErr error
	type batch struct {
		lines       [][]byte
		events      []agent.Event
		skipped     int
		diagnostics agent.FormatStats
	}
	run := func(b *batch, p agent.Parser) {
		for _, l := range b.lines {
			evs, err := p.Line(l)
			d := agent.InspectFormat(p, l, evs, err)
			b.diagnostics.Add(d)
			if d.Malformed > 0 {
				b.skipped++
			}
			if err != nil {
				continue
			}

			b.events = append(b.events, evs...)
		}
		b.lines = nil
	}
	var (
		stream  = newParser() // a stateful file, read line by line
		batches []*batch
		cur     = &batch{}
		size    int
		wg      sync.WaitGroup
	)
	// The parsing limit is the scanner's, not the file's: however many files
	// are read at once, one batch per core is parsed at a time. Each file
	// also holds the batch it is filling and its events until they are
	// written, so memory is a few batches per core, not one.
	flush := func() {
		b := cur
		batches = append(batches, b)
		cur, size = &batch{}, 0
		s.slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-s.slots; wg.Done() }()
			run(b, newParser())
		}()
	}
	for {
		line, n, oversized, err := readLine(br, s.maxLine)
		if err != nil {
			// io.EOF with a partial line: leave it for the next scan.
			if !errors.Is(err, io.EOF) {
				readErr = err
			}
			break
		}
		pos += n
		if oversized {
			diagnostics.Lines++
			diagnostics.Oversized++
			skipped++
			continue
		}
		body := bytes.TrimSpace(line)
		if len(body) == 0 {
			continue
		}
		if stateful {
			evs, err := stream.Line(body)
			d := agent.InspectFormat(stream, body, evs, err)
			cur.diagnostics.Add(d)
			if d.Malformed > 0 {
				skipped++
			}
			if err != nil {
				continue
			}

			cur.events = append(cur.events, evs...)
			continue
		}
		// The reader reuses its buffer: a line kept for later is copied.
		cur.lines = append(cur.lines, bytes.Clone(body))
		if size += len(body); size >= s.batch {
			flush()
		}
	}
	switch {
	case stateful:
		batches = append(batches, cur)
	case len(batches) == 0: // a small file: parsed here, in turn
		run(cur, stream)
		batches = append(batches, cur)
	case len(cur.lines) > 0:
		flush()
	}
	wg.Wait()
	var events []agent.Event
	for _, b := range batches {
		events = append(events, b.events...)
		skipped += b.skipped
		diagnostics.Add(b.diagnostics)
	}
	return events, pos, skipped, diagnostics, readErr
}

// readLine returns the next complete line and its length in bytes. A line
// longer than limit is consumed and reported as oversized rather than
// returned, so the offset still moves past it. An error means no complete
// line was left.
func readLine(br *bufio.Reader, limit int) (line []byte, n int64, oversized bool, err error) {
	chunk, err := br.ReadSlice('\n')
	if err == nil {
		return chunk, int64(len(chunk)), false, nil
	}
	if !errors.Is(err, bufio.ErrBufferFull) {
		return nil, 0, false, err
	}
	buf := append([]byte(nil), chunk...)
	n = int64(len(chunk))
	for errors.Is(err, bufio.ErrBufferFull) {
		chunk, err = br.ReadSlice('\n')
		n += int64(len(chunk))
		if !oversized {
			buf = append(buf, chunk...)
			if len(buf) > limit {
				oversized, buf = true, nil
			}
		}
	}
	if err != nil {
		return nil, 0, false, err
	}
	return buf, n, oversized, nil
}
