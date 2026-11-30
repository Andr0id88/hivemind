package workspace

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// WindowName validates display text, never a tmux target. Duplicate names are
// allowed: operations identify windows through their stable pane IDs.
func WindowName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return "", errors.New("use a window name between 1 and 80 characters")
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", errors.New("window names cannot contain control characters")
		}
	}
	return name, nil
}

func (w *Workspace) RenameWindow(paneID, name string) error {
	name, err := WindowName(name)
	if err != nil {
		return err
	}
	panes, err := w.Panes()
	if err != nil {
		return err
	}
	for _, pane := range panes {
		if pane.ID == paneID {
			return w.run("rename-window", "-t", paneID, Literal(name))
		}
	}
	return errors.New("the selected workspace pane is no longer available")
}
