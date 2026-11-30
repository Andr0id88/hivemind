package knowledge

import (
	"errors"
	"github.com/Andr0id88/hivemind/internal/instructions"
	"github.com/Andr0id88/hivemind/internal/onesource"
)

type EditTarget struct {
	Path    string                  `json:"path"`
	State   string                  `json:"state"`
	Managed bool                    `json:"managed"`
	Diff    instructions.DiffResult `json:"diff"`
}
type EditReview struct {
	Diff    instructions.DiffResult `json:"diff"`
	Targets []EditTarget            `json:"targets"`
}

func (l *Library) ReviewSave(scope string, d onesource.Document, text string) (EditReview, error) {
	current, err := l.Open(scope, d.Path)
	if err != nil {
		return EditReview{}, err
	}
	if current.Revision != d.Revision || current.Resolved != d.Resolved {
		return EditReview{}, errors.New("the file changed; reload or reconcile your draft before reviewing")
	}
	if len(text) > onesource.MaxDocument {
		return EditReview{}, errors.New("the editor supports files up to 1 MiB")
	}
	out := EditReview{Diff: instructions.Diff(current.Text, text), Targets: []EditTarget{}}
	sc, err := l.Scope(scope)
	if err != nil {
		return out, err
	}
	if d.Path != sc.Source {
		return out, nil
	}
	status := l.Engine.Status(sc)
	if status.Error != "" {
		return out, errors.New(status.Error)
	}
	for _, target := range status.Targets {
		before, err := onesource.ReadDocument(target.Path)
		if err != nil {
			return out, err
		}
		out.Targets = append(out.Targets, EditTarget{Path: target.Path, State: string(target.State), Managed: target.Managed, Diff: instructions.Diff(before.Text, onesource.Render(sc.Source, text))})
	}
	return out, nil
}
