package hive

import (
	"context"
	"os"
)

// DraftRunner runs ephemeral wording and Knowledge proposals.
type DraftRunner interface {
	StartWhy(Spec, string) (Run, error)
	Wait(context.Context, string) (Run, error)
	Cancel(string) error
}

// StartDraft uses an empty working directory to avoid loading a project's
// instructions implicitly. On success it delivers one final result in the
// background. The caller holds its jobs lock until the new draft is registered.
func StartDraft(r DraftRunner, spec Spec, why string, finish func(Run)) (string, error) {
	dir, err := os.MkdirTemp("", "hivemind-draft-*")
	if err != nil {
		return "", err
	}
	spec.Dir, spec.Ephemeral = dir, true
	run, err := r.StartWhy(spec, why)
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	id := run.ID // Only the ID needs to outlive StartDraft.
	go func() {
		result, err := r.Wait(context.Background(), id)
		os.RemoveAll(dir)
		if err != nil {
			result = Run{Status: Failed, Error: err.Error()}
		}
		finish(result)
	}()
	return id, nil
}
