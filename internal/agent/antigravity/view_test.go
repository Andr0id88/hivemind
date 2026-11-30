package antigravity

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// A view (timeline, export, takeover, digest) that collides with agy's
// writing says so in words, and stays a retry: it is never shown as an
// empty conversation.
func TestReadForViewSaysAgyIsWriting(t *testing.T) {
	home := buildHome(t, greeting("conv-hi"))
	db := filepath.Join(home, "conversations", "conv-hi.db")
	agyWritesDuringEveryCopy(t, "conv-hi.db")
	c, err := ReadForView(db)
	if !errors.Is(err, agent.ErrRetry) || !errors.Is(err, ErrBeingWritten) {
		t.Fatalf("err = %v, want ErrBeingWritten wrapping agent.ErrRetry", err)
	}
	if !strings.Contains(err.Error(), "try again") || len(c.Turns) != 0 {
		t.Errorf("err = %q turns = %v", err, c.Turns)
	}
}

func TestReadForViewReadsTheConversationAndItsLastStep(t *testing.T) {
	c := greeting("conv-hi")
	c.steps = append(c.steps, fixStep{132, toolResultStep("conv-hi", t0)}, fixStep{999, concat(pbUint(1, 999), meta("conv-hi", t0))})
	home := buildHome(t, c)
	got, err := ReadForView(filepath.Join(home, "conversations", "conv-hi.db"))
	if err != nil || len(got.Turns) != 2 || got.Next != 4 || got.Model != "gemini-test-model" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// A database missing is named as such, not as a busy one.
func TestReadForViewMissingDatabase(t *testing.T) {
	_, err := ReadForView(filepath.Join(t.TempDir(), "gone.db"))
	if err == nil || errors.Is(err, agent.ErrRetry) {
		t.Fatalf("err = %v", err)
	}
}

// Only errors that are all about single steps leave the rest of a
// conversation usable; a failure of the read itself does not.
func TestOnlyStepErrors(t *testing.T) {
	c := greeting("conv-hi")
	c.steps = append(c.steps, fixStep{15, []byte{0xff, 0xff}})
	home := buildHome(t, c)
	got, err := ReadForView(filepath.Join(home, "conversations", "conv-hi.db"))
	if err == nil || !OnlyStepErrors(err) || got.Undecodable != 1 {
		t.Fatalf("an undecodable step: %v (only step errors %v)", err, OnlyStepErrors(err))
	}
	if OnlyStepErrors(nil) {
		t.Error("nil is no step error")
	}
	for _, e := range []error{errors.New("database disk image is malformed"), errors.Join(err, errors.New("I/O error")), ErrBeingWritten} {
		if OnlyStepErrors(e) {
			t.Errorf("%v counted as step errors only", e)
		}
	}
}
