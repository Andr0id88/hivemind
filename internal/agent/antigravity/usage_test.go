package antigravity

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
)

// twoCalls is a conversation of two exchanges and the two model calls that
// answered them. The first row has no model name, as agy's first row often
// has not.
func twoCalls(id string) fixConv {
	c := fixConv{id: id, title: "Two calls", workspace: "/work/repo", lastUser: t0.Add(time.Minute), lastModified: t0.Add(time.Minute + 5*time.Second)}
	for _, s := range agytest.Exchange(id, "/work/repo", t0, [2]string{"first", "one"}, [2]string{"second", "two"}) {
		c.steps = append(c.steps, fixStep{s.Type, s.Payload})
	}
	c.gen = [][]byte{
		agytest.Call{Steps: []byte{1}, Input: 9000, Output: 600, Thinking: 200, Context: 13000, Window: 256000}.Bytes(),
		agytest.Call{Model: "gemini-test-model", Steps: []byte{3}, Input: 2800, CacheRead: 7500, Output: 160, Thinking: 40, Context: 14600, Window: 256000}.Bytes(),
	}
	return c
}

func TestModelCallsAreReadFromGenMetadata(t *testing.T) {
	conv, err := ReadConversation(filepath.Join(buildHome(t, twoCalls("conv-2")), "conversations", "conv-2.db"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Call{
		{Index: 0, Model: "gemini-test-model", At: t0.Add(5 * time.Second), Input: 9000, Output: 600, Reasoning: 200, Context: 13000, Window: 256000},
		{Index: 1, Model: "gemini-test-model", At: t0.Add(time.Minute + 5*time.Second), Input: 2800, CacheRead: 7500, Output: 160, Reasoning: 40, Context: 14600, Window: 256000},
	}
	if !slices.Equal(conv.Calls, want) {
		t.Errorf("calls = %+v\nwant %+v", conv.Calls, want)
	}
	if conv.GenRows != 2 || conv.GenUndecodable != 0 || conv.GenUnexpected != 0 {
		t.Errorf("gen rows = %d, undecodable %d, unexpected %d", conv.GenRows, conv.GenUndecodable, conv.GenUnexpected)
	}
}

func TestModelCallsBecomeUsageWithTheirModel(t *testing.T) {
	a := &Adapter{Home: buildHome(t, twoCalls("conv-2"))}
	st, rep := scanInto(t, a)
	if rep.Agents[0].Err != "" {
		t.Fatalf("scan: %+v", rep.Agents[0])
	}
	tot, err := st.Since("gemini", t0.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if tot.Input != 11800 || tot.Output != 760 || tot.CacheRead != 7500 || tot.Sessions != 1 {
		t.Errorf("totals = %+v", tot)
	}
	if m, _ := st.Models("gemini", 5); !slices.Equal(m, []string{"gemini-test-model"}) {
		t.Errorf("models = %v", m)
	}
	recent, _ := st.Recent(5)
	if len(recent) != 1 || recent[0].Model != "gemini-test-model" || recent[0].Calls != 2 || recent[0].Project != "/work/repo" {
		t.Errorf("recent = %+v", recent)
	}
	if f := st.SessionFile("gemini", "conv-2"); f != filepath.Join(a.Home, "conversations", "conv-2.db") {
		t.Errorf("session file = %q", f)
	}
	stats, _ := st.FormatStats()
	if stats["gemini"].Warns() {
		t.Errorf("well-formed calls warn: %s", stats["gemini"].Warning())
	}
}

// A row that is no protocol buffer, or one without its usage record, is
// counted for format diagnostics; the conversation is still read.
func TestUnreadableModelCallsAreCountedNotDropped(t *testing.T) {
	c := twoCalls("conv-2")
	c.gen = append(c.gen, []byte{0xff, 0xff, 0xff}, agytest.Call{Model: "gemini-test-model", Steps: []byte{3}, NoUsage: true}.Bytes())
	a := &Adapter{Home: buildHome(t, c)}
	st, rep := scanInto(t, a)
	if rep.Agents[0].Err != "" {
		t.Fatalf("scan: %+v", rep.Agents[0])
	}
	if p := promptTexts(t, st, "conv-2"); !slices.Equal(p, []string{"first", "second"}) {
		t.Errorf("prompts = %v", p)
	}
	stats, _ := st.FormatStats()
	s := stats["gemini"]
	if s.Malformed != 1 || s.UnreadableShape != 1 || !strings.Contains(s.Warning(), "1 malformed record") {
		t.Errorf("stats = %+v %q", s, s.Warning())
	}
	tot, _ := st.Since("gemini", t0.Add(-time.Hour))
	if tot.Input != 11800 {
		t.Errorf("the readable calls are lost: %+v", tot)
	}
}

func TestUsageEventsCarryTheConversation(t *testing.T) {
	a := &Adapter{Home: buildHome(t, twoCalls("conv-2"))}
	srcs, err := a.Sources()
	if err != nil || len(srcs) != 1 {
		t.Fatalf("sources = %d, %v", len(srcs), err)
	}
	events, stats, err := srcs[0].Read()
	if err != nil {
		t.Fatal(err)
	}
	var usage []agent.Usage
	for _, e := range events {
		if u, ok := e.(agent.Usage); ok {
			usage = append(usage, u)
		}
	}
	want := agent.Usage{Agent: "gemini", Key: "conv-2/gen/1", Session: "conv-2", Project: "/work/repo", Model: "gemini-test-model",
		At: t0.Add(time.Minute + 5*time.Second), Input: 2800, Output: 160, CacheRead: 7500, Reasoning: 40}
	if len(usage) != 2 || usage[1] != want {
		t.Errorf("usage = %+v", usage)
	}
	if stats.UsageRecords != 2 || stats.Lines != 6 {
		t.Errorf("stats = %+v", stats)
	}
}
