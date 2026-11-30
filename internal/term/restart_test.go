package term

import "testing"

func TestRestartGuardKeepsTmuxAndRejectsNewPTYs(t *testing.T) {
	m := NewManager(func(Chunk) {})
	m.open["attach"] = &running{Session: Session{ID: "attach", Title: "Workspace"}}
	m.open["agent"] = &running{Session: Session{ID: "agent", Title: "Codex"}}
	if _, err := m.PrepareRestart("attach"); err == nil {
		t.Fatal("would terminate separate agent")
	}
	delete(m.open, "agent")
	resume, err := m.PrepareRestart("attach")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Open(Spec{Argv: []string{"/bin/true"}}); err == nil {
		t.Fatal("allowed new terminal during restart")
	}
	resume()
	if m.restarting {
		t.Fatal("guard not rolled back")
	}
}
