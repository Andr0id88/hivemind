package term

import (
	"strings"
	"testing"
)

func texts(b Batch) string {
	var out []string
	for _, e := range b.Entries {
		s := string(e.Data)
		if e.Done {
			s += "<done:" + e.Error + ">"
		}
		out = append(out, s)
	}
	return strings.Join(out, "|")
}

func TestOutboxReadsInOrderFromWhereTheReaderIs(t *testing.T) {
	o := NewOutbox(1 << 20)
	o.Add(Chunk{SessionID: "a", Data: []byte("one")})
	o.Add(Chunk{SessionID: "b", Data: []byte("other")})
	o.Add(Chunk{SessionID: "a", Data: []byte("two")})
	o.Add(Chunk{SessionID: "a", Done: true, Error: "exited with status 1"})
	all := o.Read("a", 0)
	if texts(all) != "one|two|<done:exited with status 1>" || all.Missed {
		t.Fatalf("read = %+v", all)
	}
	if got := o.Read("a", all.Entries[0].Seq); texts(got) != "two|<done:exited with status 1>" {
		t.Errorf("read after the first = %q", texts(got))
	}
	if got := o.Read("a", all.Entries[2].Seq); len(got.Entries) != 0 {
		t.Errorf("read past the end = %q", texts(got))
	}
	if got := o.Read("nope", 0); len(got.Entries) != 0 || got.Missed {
		t.Errorf("unknown session = %+v", got)
	}
}

// A reader that fell behind the kept output is told it missed some, rather
// than shown later bytes as if they followed on.
func TestOutboxKeepsABoundedTailAndSaysWhatWasMissed(t *testing.T) {
	o := NewOutbox(8)
	for _, s := range []string{"aaaa", "bbbb", "cccc"} {
		o.Add(Chunk{SessionID: "a", Data: []byte(s)})
	}
	b := o.Read("a", 0)
	if texts(b) != "bbbb|cccc" || !b.Missed {
		t.Errorf("read = %q missed=%v", texts(b), b.Missed)
	}
	if b := o.Read("a", b.Entries[0].Seq); b.Missed || texts(b) != "cccc" {
		t.Errorf("a reader that kept up missed nothing: %q %v", texts(b), b.Missed)
	}
	// The end is never dropped, however much came before it.
	o.Add(Chunk{SessionID: "a", Data: []byte("dddddddddddd")})
	o.Add(Chunk{SessionID: "a", Done: true})
	if b := o.Read("a", 0); !strings.HasSuffix(texts(b), "<done:>") {
		t.Errorf("end dropped: %q", texts(b))
	}
}

func TestOutboxForgets(t *testing.T) {
	o := NewOutbox(1 << 20)
	o.Add(Chunk{SessionID: "a", Data: []byte("x")})
	o.Forget("a")
	if b := o.Read("a", 0); len(b.Entries) != 0 {
		t.Errorf("forgotten session read %q", texts(b))
	}
}

func TestSecondWindowReplaysHistoryWithoutClaimingLiveQueriesTwice(t *testing.T) {
	o := NewOutbox(4096)
	first := o.Add(Chunk{SessionID: "a", Data: []byte("\x1b[c")})
	o.Add(Chunk{SessionID: "other", Data: []byte("other")})
	old := o.Read("a", 0)
	if len(old.Entries) != 1 || old.Entries[0].Replay {
		t.Fatalf("initial output marked as replay: %+v", old)
	}
	o.Add(Chunk{SessionID: "a", Data: []byte("\x1b[6n")})
	second := o.Read("a", 0)
	if len(second.Entries) != 2 || !second.Entries[0].Replay || second.Entries[1].Replay {
		t.Fatalf("new window should answer only the new query: %+v", second)
	}
	later := o.Read("a", first)
	if len(later.Entries) != 1 || !later.Entries[0].Replay || old.Entries[0].Replay {
		t.Fatalf("late read changed ownership: %+v, %+v", later, old)
	}
	if other := o.Read("other", 0); other.Entries[0].Replay {
		t.Fatal("reading one session affected another")
	}
}
