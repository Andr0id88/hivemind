package hive

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRestartGuardIncludesEphemeralRuns(t *testing.T) {
	r := &Runner{cancels: map[string]context.CancelFunc{"ephemeral": func() {}}}
	if _, err := r.PrepareRestart(); err == nil {
		t.Fatal("would interrupt background work")
	}
	delete(r.cancels, "ephemeral")
	resume, err := r.PrepareRestart()
	if err != nil {
		t.Fatal(err)
	}
	r.Bin = map[string]string{"codex": "/bin/true"}
	if _, err := r.Start(Spec{Agent: "codex", Dir: t.TempDir(), Prompt: "test"}); err == nil || !strings.Contains(err.Error(), "restarting") {
		t.Fatalf("new run accepted: %v", err)
	}
	resume()
	if r.restarting {
		t.Fatal("guard not rolled back")
	}
}

func TestCancelledEphemeralRunFinishesBeforeWaitReturns(t *testing.T) {
	r, _ := fakes(t)
	run, err := r.Start(Spec{Agent: "copilot", Dir: t.TempDir(), Prompt: "cancel", Ephemeral: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Cancel(run.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ended, err := r.Wait(ctx, run.ID)
	if err != nil || ended.Status != Cancelled || ended.Ended.IsZero() {
		t.Fatalf("returned before process completed: %+v, %v", ended, err)
	}
	if _, err = r.PrepareRestart(); err != nil {
		t.Fatal(err)
	}
}
