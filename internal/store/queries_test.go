package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func TestRecentUsesLastMatchingTurnAndAllMatchingTokens(t *testing.T) {
	s := openTest(t)
	err := s.Apply("f", FileState{}, []agent.Event{
		agent.Usage{Agent: "codex", Session: "s", Key: "a", Project: "/p/z", Model: "z", At: t0, Input: 10},
		agent.Usage{Agent: "codex", Session: "s", Key: "b", Project: "/p", Model: "a", At: t0.Add(time.Minute), Output: 3},
		agent.Usage{Agent: "codex", Session: "s", Key: "c", Project: "/p-sibling", Model: "outside", At: t0.Add(time.Hour), Output: 7},
		agent.Usage{Agent: "claude", Session: "s", Key: "d", Project: "/p", Model: "other", At: t0.Add(time.Second), Input: 100},
		agent.Usage{Agent: "codex", Session: "", Key: "e", Project: "/p", Model: "none", At: t0.Add(2 * time.Hour), Input: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		scope, project, model string
		calls                 int
		tokens                int64
	}{
		{"", "/p-sibling", "outside", 3, 20},
		{"/p", "/p", "a", 2, 13},
		{"/p/", "/p", "a", 2, 13},
	} {
		rows, err := s.RecentInProject(1, tc.scope)
		if err != nil || len(rows) != 1 || rows[0].Agent != "codex" || rows[0].Project != tc.project || rows[0].Model != tc.model || rows[0].Calls != tc.calls || rows[0].Tokens != tc.tokens {
			t.Errorf("recent in %q = %+v, %v", tc.scope, rows, err)
		}
	}
}

func TestSessionAnswersNeverExpandsEmptyKeysToOtherSessions(t *testing.T) {
	s := openTest(t)
	err := s.Apply("f", FileState{}, []agent.Event{
		agent.Answer{Agent: "claude", Session: "s", Key: "x", Text: "other", At: t0},
		agent.Answer{Agent: "codex", Session: "s", Key: "x", Text: "wanted", At: t0},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range [][2]string{{"codex", ""}, {"", "s"}, {"", ""}} {
		if rows, err := s.SessionAnswers(key[0], key[1]); err != nil || len(rows) != 0 {
			t.Errorf("session %q returned %+v, %v", key, rows, err)
		}
	}
	if rows, err := s.SessionAnswers("codex", "s"); err != nil || len(rows) != 1 || rows[0].Text != "wanted" {
		t.Fatalf("%+v %v", rows, err)
	}
	if rows, err := s.AllAnswers(); err != nil || len(rows) != 2 {
		t.Fatalf("%+v %v", rows, err)
	}
}

func TestPromptStampChangesForRevisedTextAtSameTime(t *testing.T) {
	s := openTest(t)
	stamp := func(body string) string {
		t.Helper()
		if err := s.Apply("f", FileState{}, []agent.Event{agent.Prompt{Agent: "codex", Session: "s", Key: "p", At: t0, Text: body}}); err != nil {
			t.Fatal(err)
		}
		stamp, err := s.PromptStamp()
		if err != nil {
			t.Fatal(err)
		}
		return stamp
	}
	if stamp("first") == stamp("other") {
		t.Fatal("cache still points at the previous prompt")
	}
}

// 60,000 turns across 1,000 sessions, two providers and ten projects.
// Keep the setup outside the measurements, including building the indexes.
func BenchmarkHistory(b *testing.B) {
	s, err := Open(filepath.Join(b.TempDir(), "history.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	_, err = s.db.Exec(`
        WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM n WHERE i<59999)
        INSERT INTO usage(agent,key,file,session,project,model,at,input,output,cache_read,cache_write)
        SELECT CASE WHEN i/60%2=0 THEN 'claude' ELSE 'codex' END, i, 'history', 's'||(i/60),
               '/repo/'||(i/60%10), 'model', 1700000000000+i*60000, 150, 100, 120, 30 FROM n;
        INSERT INTO prompts(agent,key,file,session,project,at,text)
        SELECT agent,key,file,session,project,at,'prompt' FROM usage WHERE key%10=0;
        INSERT INTO answers(agent,key,file,session,project,at,text)
        SELECT agent,key,file,session,project,at,printf('%0512d',key) FROM usage WHERE key%5=0;
        INSERT INTO file_writes(agent,key,file,session,path,at)
        SELECT agent,key,file,session,project||'/main.go',at FROM usage WHERE key%2=0;`)
	if err != nil {
		b.Fatal(err)
	}
	for _, project := range []string{"", "/repo/9"} {
		b.Run("recent"+project, func(b *testing.B) {
			for b.Loop() {
				if rows, err := s.RecentInProject(8, project); err != nil || len(rows) != 8 {
					b.Fatal(rows, err)
				}
			}
		})
	}
	b.Run("today", func(b *testing.B) {
		for b.Loop() {
			if total, err := s.Since("codex", time.UnixMilli(1703513600000)); err != nil || total.Sessions != 12 {
				b.Fatal(total, err)
			}
		}
	})
	b.Run("answers", func(b *testing.B) {
		for b.Loop() {
			if rows, err := s.SessionAnswers("codex", "s999"); err != nil || len(rows) != 12 {
				b.Fatal(len(rows), err)
			}
		}
	})
	b.Run("writes", func(b *testing.B) {
		for b.Loop() {
			if rows, err := s.SessionWrites("codex", "s999"); err != nil || len(rows) != 30 {
				b.Fatal(len(rows), err)
			}
		}
	})
}

func TestRecentTieAndLimit(t *testing.T) {
	s := openTest(t)
	err := s.Apply("f", FileState{}, []agent.Event{
		agent.Usage{Agent: "codex", Session: "a", Key: "a", Project: "/p", At: t0, Input: 7},
		agent.Usage{Agent: "codex", Session: "b", Key: "b", Project: "/p", At: t0, Input: 3},
		agent.Usage{Agent: "codex", Session: "a", Key: "c", Project: "/p", At: t0, Input: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.Recent(2)
	if err != nil || len(rows) != 2 || rows[0].ID != "a" || rows[0].Tokens != 12 || rows[1].ID != "b" {
		t.Fatalf("duplicate or lost session on timestamp tie: %+v %v", rows, err)
	}
}
