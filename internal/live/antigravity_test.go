package live

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fdDir builds a stand-in for /proc/<pid>/fd: one symlink per open file,
// named like a file descriptor, pointing where the process's file is.
func fdDir(t *testing.T, targets ...string) string {
	t.Helper()
	dir := t.TempDir()
	for i, target := range targets {
		if err := os.Symlink(target, filepath.Join(dir, string(rune('3'+i)))); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAntigravityConversationIsThePresenceLockTheProcessHolds(t *testing.T) {
	root := "/home/u/.gemini/antigravity-cli"
	const a = "1d2c3b4a-0000-4000-8000-00000000000a"
	const b = "1d2c3b4a-0000-4000-8000-00000000000b"
	lock := func(id string) string { return root + "/presence/" + id + ".lock" }
	db := func(id string) string { return root + "/conversations/" + id + ".db" }
	cases := []struct {
		name  string
		files []string
		want  string
	}{
		// As agy 1.5.9 was seen: the lock, the conversation database and
		// its WAL files, the summaries and a terminal.
		{"one lock", []string{"/dev/pts/3", db(a), db(a) + "-wal", db(a) + "-shm", root + "/conversation_summaries.db", lock(a)}, a},
		// After /clear agy keeps the old database open but holds the lock
		// of the new conversation only: the lock decides, not the database.
		{"cleared", []string{db(a), db(a) + "-wal", db(b), db(b) + "-wal", lock(b)}, b},
		{"two locks", []string{lock(a), lock(b)}, ""},
		{"the same lock twice", []string{lock(a), lock(a)}, a},
		{"a database without a lock", []string{db(a), db(a) + "-wal"}, ""},
		{"nothing open", nil, ""},
		{"a lock of another root", []string{"/home/other/.gemini/antigravity-cli/presence/" + a + ".lock"}, ""},
		{"not a conversation id", []string{root + "/presence/notes.lock"}, ""},
		{"a lock below presence", []string{root + "/presence/x/" + a + ".lock"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := antigravityConversation(fdDir(t, c.files...), root); got != c.want {
				t.Errorf("conversation = %q, want %q", got, c.want)
			}
		})
	}
	if got := antigravityConversation(filepath.Join(t.TempDir(), "gone"), root); got != "" {
		t.Errorf("a process that exited: %q", got)
	}
	if got := antigravityConversation(fdDir(t, lock(a)), root+"/"); got != a {
		t.Errorf("a root with a trailing slash: %q", got)
	}
}

func TestMatchNeverGuessesAnAntigravityConversationByFolder(t *testing.T) {
	t0 := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	procs := []Proc{
		{PID: 10, Agent: "gemini", Cwd: "/p", Start: t0},
		{PID: 20, Agent: "gemini", Cwd: "/q", Start: t0, Session: "held"},
	}
	cands := []Candidate{
		{Agent: "gemini", ID: "latest", Project: "/p", Last: t0.Add(time.Minute)},
	}
	got := Match(procs, nil, cands)
	if _, ok := got["gemini/latest"]; ok {
		t.Error("an agy process without its own lock was given the folder's latest conversation")
	}
	if l, ok := got["gemini/held"]; !ok || l.PID != 20 {
		t.Errorf("the conversation the process holds: %+v", got)
	}
	if len(got) != 1 {
		t.Errorf("matches = %+v", got)
	}
}

// /proc/<pid>/fd links name resolved paths, so a home or ~/.gemini reached
// through a symlink (/home -> /var/home, a dotfiles link) must be resolved
// before it is compared, or every Gemini conversation id is lost.
func TestAntigravityConversationThroughASymlinkedRoot(t *testing.T) {
	const a = "1d2c3b4a-0000-4000-8000-00000000000a"
	base := t.TempDir()
	real := filepath.Join(base, "var", "home", "u", ".gemini", "antigravity-cli")
	if err := os.MkdirAll(filepath.Join(real, "presence"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "home")
	if err := os.Symlink(filepath.Join(base, "var", "home"), link); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(link, "u", ".gemini", "antigravity-cli")
	fd := fdDir(t, filepath.Join(real, "presence", a+".lock"))
	if got := antigravityConversation(fd, antigravityRoot(root)); got != a {
		t.Errorf("through a symlinked home: %q, want %q", got, a)
	}
	// A root that does not exist (yet) is used as written, cleaned.
	missing := filepath.Join(base, "nowhere") + "/"
	if got := antigravityRoot(missing); got != filepath.Join(base, "nowhere") {
		t.Errorf("a missing root: %q", got)
	}
}
