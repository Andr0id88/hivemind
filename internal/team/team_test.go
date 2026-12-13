package team

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/pairs"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

type failingWorkspace struct {
	Workspace
	starts    int
	discarded bool
}

func (w *failingWorkspace) StartTeamPane(pane, cmd string) error {
	w.starts++
	if w.starts == 2 {
		return errors.New("simulated launch failure")
	}
	return w.Workspace.StartTeamPane(pane, cmd)
}
func (w *failingWorkspace) DiscardTeam(pane string) error {
	w.discarded = true
	return w.Workspace.DiscardTeam(pane)
}

func TestPartialLaunchReturnsExistingTeamAndNeverKillsStartedAgents(t *testing.T) {
	l := fixture(t)
	w := &failingWorkspace{Workspace: l.WS}
	l.WS = w
	got, err := l.Start(request(l.Data))
	if err != nil {
		t.Fatalf("partial launch must return its receipt, not invite a retry: %v", err)
	}
	if got.ID == "" || !strings.Contains(got.Warning, "simulated launch failure") || w.starts != 3 || w.discarded {
		t.Fatalf("partial launch: %+v, %+v", got, w)
	}
	b, err := os.ReadFile(filepath.Join(got.Handoffs, "team.json"))
	if err != nil || !strings.Contains(string(b), "simulated launch failure") {
		t.Fatal("partial launch is not recoverable")
	}
}

func TestBookkeepingFailureRollsBackOnlyNewWindowBeforeLaunching(t *testing.T) {
	l := fixture(t)
	ws := l.WS.(*workspace.Workspace)
	if err := ws.Ensure(l.Data); err != nil {
		t.Fatal(err)
	}
	before, _ := ws.Panes()
	// Renaming the pairs file over a directory must fail after pane setup.
	if err := os.Mkdir(filepath.Join(l.Data, "pairs.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Start(request(l.Data)); err == nil {
		t.Fatal("ignored bookkeeping failure")
	}
	after, _ := ws.Panes()
	if len(after) != len(before) || after[0].ID != before[0].ID {
		t.Fatal("rollback touched an existing pane or leaked team panes")
	}
	if _, err := os.Stat(filepath.Join(l.Data, "launched")); !os.IsNotExist(err) {
		t.Fatal("launched before handoff bookkeeping completed")
	}
	entries, _ := os.ReadDir(filepath.Join(l.Data, "teams"))
	if len(entries) != 0 {
		t.Fatal("failed launch left a team manifest")
	}
}

func request(dir string) Request {
	return Request{Dir: dir, Goal: "Build a keyboard-first project picker", Members: []Member{
		{Role: "lead", Agent: "codex"}, {Role: "quality", Agent: "codex"}, {Role: "experience", Agent: "codex"},
	}}
}

func fixture(t *testing.T) Launcher {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	data := t.TempDir()
	ws := &workspace.Workspace{Socket: fmt.Sprintf("hive-team-test-%d-%d", os.Getpid(), time.Now().UnixNano()), Config: "/dev/null", Session: "hivemind"}
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", ws.Socket, "kill-server").Run() })
	// A test shell accepts binary checks, but never starts a real paid agent.
	// It records the command that would run, then keeps its pane alive.
	fake := filepath.Join(data, "sh")
	script := "#!/bin/sh\ncase \"$2\" in\n'command -v '*) exit 0 ;;\nesac\nprintf '%s\\n' \"$2\" >> " + "'" + filepath.Join(data, "launched") + "'" + "\nexec sleep 60\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return Launcher{WS: ws, Data: data, LoginShell: fake}
}

func TestOneWindowThreeRolesWithDurableBriefsAndHandbacks(t *testing.T) {
	l := fixture(t)
	if err := l.WS.Ensure(l.Data); err != nil {
		t.Fatal(err)
	}
	before, _ := l.WS.(*workspace.Workspace).Panes()
	r := request(l.Data)
	r.Goal += "\nPreserve $HOME and `literal backticks`."
	got, err := l.Start(r)
	if err != nil {
		t.Fatal(err)
	}
	if got.Warning != "" {
		t.Fatal(got.Warning)
	}
	after, err := l.WS.(*workspace.Workspace).Panes()
	if err != nil || len(after) != len(before)+3 {
		t.Fatalf("panes: %+v %v", after, err)
	}
	window := -1
	for _, m := range got.Members {
		found := false
		for _, p := range after {
			if p.ID == m.Pane {
				found = true
				if window >= 0 && p.Window != window {
					t.Fatal("roles opened in different windows")
				}
				if p.Window == before[0].Window {
					t.Fatal("changed an existing window")
				}
				window = p.Window
			}
		}
		if !found {
			t.Fatalf("missing %s", m.Pane)
		}
		prompt, err := os.ReadFile(filepath.Join(got.Handoffs, m.Role+"-prompt.md"))
		if err != nil || !strings.Contains(string(prompt), r.Goal) {
			t.Fatalf("missing shared goal: %v", err)
		}
		if m.Role == "lead" {
			continue
		}
		p, ok := pairs.Open(filepath.Join(l.Data, "pairs.json")).ByPartner(m.Pane)
		if !ok || p.Origin.ID != got.Members[0].Pane || p.Server != got.Server || p.Brief != pairs.BriefHead(string(prompt)) {
			t.Fatalf("wrong handback: %+v", p)
		}
	}
	data, err := os.ReadFile(filepath.Join(got.Handoffs, "team.json"))
	var saved Team
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.Members[2].Pane != got.Members[2].Pane {
		t.Fatal("team does not survive restart")
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		b, _ := os.ReadFile(filepath.Join(l.Data, "launched"))
		if strings.Count(string(b), "exec codex") == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected three launches: %s", b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Each same-agent session must have a distinct identifying first prompt.
	if pairs.BriefHead(got.prompt(got.Members[1])) == pairs.BriefHead(got.prompt(got.Members[2])) {
		t.Fatal("ambiguous specialist session")
	}
}

func TestValidationStartsNothing(t *testing.T) {
	l := fixture(t)
	for _, mutate := range []func(*Request){
		func(r *Request) { r.Goal = " " },
		func(r *Request) { r.Dir = "" },
		func(r *Request) { r.Members[2].Role = "quality" },
		func(r *Request) { r.Members[2].Agent = "sh; touch /tmp/unsafe" },
		func(r *Request) { r.Members[2].Model = "--bad-model" },
		func(r *Request) { r.Members = r.Members[:1] },
	} {
		r := request(l.Data)
		mutate(&r)
		if _, err := l.Start(r); err == nil {
			t.Fatalf("accepted invalid request: %+v", r)
		}
	}
	if l.WS.(*workspace.Workspace).Running() {
		t.Fatal("started tmux for invalid input")
	}
	if _, err := os.Stat(filepath.Join(l.Data, "launched")); !os.IsNotExist(err) {
		t.Fatal("invoked an agent for invalid input")
	}
}

// opencode cannot be given the team's handoff folder, so a team with it is
// refused in validation, before tmux or any agent starts.
func TestTeamRefusesOpencode(t *testing.T) {
	l := fixture(t)
	for _, i := range []int{0, 2} {
		r := request(l.Data)
		r.Members[i].Agent = "opencode"
		if err := l.Check(r); !errors.Is(err, launch.ErrNoAddDirs) {
			t.Fatalf("Check with opencode as member %d: %v; want launch.ErrNoAddDirs", i, err)
		}
		if _, err := l.Start(r); !errors.Is(err, launch.ErrNoAddDirs) {
			t.Fatalf("Start with opencode as member %d: %v; want launch.ErrNoAddDirs", i, err)
		}
	}
	if l.WS.(*workspace.Workspace).Running() {
		t.Fatal("started tmux for a team opencode cannot join")
	}
	if _, err := os.Stat(filepath.Join(l.Data, "launched")); !os.IsNotExist(err) {
		t.Fatal("invoked an agent for a team opencode cannot join")
	}
}

func TestMissingSpecialistDoesNotStartLead(t *testing.T) {
	l := fixture(t)
	if err := os.WriteFile(l.LoginShell, []byte("#!/bin/sh\ncase \"$2\" in\n'command -v codex') exit 0;;\n*) exit 1;;\nesac\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	r := request(l.Data)
	r.Members[2].Agent = "copilot"
	if _, err := l.Start(r); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("missing agent: %v", err)
	}
	if l.WS.(*workspace.Workspace).Running() {
		t.Fatal("started lead before checking every specialist")
	}
}

func TestReportPathsAndPermissionContract(t *testing.T) {
	tm := Team{ID: "team-test", Dir: "/project", Handoffs: "/handoffs/team-test", Goal: "Improve UX", Members: request("/project").Members}
	for _, m := range tm.Members {
		p := tm.prompt(m)
		if !strings.Contains(p, "normal permission settings") {
			t.Fatal("permission contract missing")
		}
		if m.Role != "lead" && !strings.Contains(p, "/handoffs/team-test/"+m.Role+".md") {
			t.Fatal("missing per-role report")
		}
		if m.Role == "lead" && (!strings.Contains(p, "quality.md") || !strings.Contains(p, "experience.md") || !strings.Contains(p, "do not claim team completion")) {
			t.Fatal("lead does not integrate and account for missing reviews")
		}
	}
}

func TestTwoAndEightMemberTeamsShareOneWindowAndLinkEverySpecialist(t *testing.T) {
	for _, count := range []int{2, 8} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			l := fixture(t)
			r := request(l.Data)
			r.Members = nil
			for _, role := range Roles[:count] {
				r.Members = append(r.Members, Member{Role: role.ID, Agent: "codex"})
			}
			got, err := l.Start(r)
			if err != nil || got.Warning != "" {
				t.Fatalf("launch %d: %v %s", count, err, got.Warning)
			}
			panes, err := l.WS.(*workspace.Workspace).Panes()
			if err != nil {
				t.Fatal(err)
			}
			window := -1
			book := pairs.Open(filepath.Join(l.Data, "pairs.json"))
			for i, m := range got.Members {
				found := false
				for _, p := range panes {
					if p.ID == m.Pane {
						found = true
						if window >= 0 && window != p.Window {
							t.Fatal("multiple team windows")
						}
						window = p.Window
					}
				}
				if !found {
					t.Fatalf("missing %s", m.Role)
				}
				if i == 0 {
					continue
				}
				link, ok := book.ByPartner(m.Pane)
				if !ok || link.Origin.ID != got.Members[0].Pane {
					t.Fatalf("missing handback for %s", m.Role)
				}
				if !strings.Contains(got.prompt(got.Members[0]), m.Role+".md") {
					t.Fatalf("lead missing %s report", m.Role)
				}
			}
		})
	}
}
