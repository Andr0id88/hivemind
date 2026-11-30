package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Andr0id88/hivemind/internal/onesource"
)

type SyncConfig struct {
	Scopes []string `json:"scopes"`
}
type SyncState struct {
	Scopes  []string  `json:"scopes"`
	Checked time.Time `json:"checked"`
	Worker  string    `json:"worker"`
	Updated int       `json:"updated"`
	Errors  []string  `json:"errors"`
}

func (l *Library) configPath() string {
	return filepath.Join(filepath.Dir(l.Sources), "knowledge-sync.json")
}

func (l *Library) syncConfig() (SyncConfig, onesource.Document, error) {
	d, err := onesource.ReadDocument(l.configPath())
	c := SyncConfig{Scopes: []string{}}
	if err == nil && d.Revision != "" {
		err = json.Unmarshal([]byte(d.Text), &c)
	}
	return c, d, err
}

func (l *Library) SetSync(scope string, enabled bool) error {
	sc, err := l.Scope(scope)
	if err != nil {
		return err
	}
	if enabled {
		st := l.Engine.Status(sc)
		if st.Error != "" {
			return errors.New(st.Error)
		}
		if !st.SourceExists {
			return errors.New("save or import shared instructions first")
		}
	}
	c, d, err := l.syncConfig()
	if err != nil {
		return err
	}
	c.Scopes = slices.DeleteFunc(c.Scopes, func(s string) bool { return s == scope })
	if enabled {
		c.Scopes = append(c.Scopes, scope)
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	_, err = l.Engine.SaveDocument(d, string(b)+"\n")
	return err
}

func (l *Library) SyncStatus() (SyncState, error) {
	c, _, err := l.syncConfig()
	if err != nil {
		return SyncState{}, err
	}
	s := SyncState{Scopes: c.Scopes, Errors: []string{}}
	b, err := os.ReadFile(filepath.Join(l.Data, "knowledge-sync-status.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(b, &s); err != nil {
		return s, err
	}
	s.Scopes = c.Scopes
	return s, nil
}

// Tick does no work unless a scope was explicitly enabled. Managed targets
// get updates, while drift remains visible in each scope's Source status.
func (l *Library) Tick(worker string) SyncState {
	s := SyncState{Checked: time.Now().UTC(), Worker: worker, Errors: []string{}}
	c, _, err := l.syncConfig()
	if err != nil {
		s.Errors = append(s.Errors, err.Error())
	} else {
		s.Scopes = c.Scopes
		for _, scope := range c.Scopes {
			sc, err := l.Scope(scope)
			if err == nil {
				var n int
				n, err = l.Engine.SyncManaged(sc)
				s.Updated += n
			}
			if err != nil {
				s.Errors = append(s.Errors, scope+": "+err.Error())
			}
		}
	}
	if err := os.MkdirAll(l.Data, 0o700); err != nil {
		s.Errors = append(s.Errors, err.Error())
		return s
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	f, err := os.CreateTemp(l.Data, ".knowledge-sync-*")
	if err != nil {
		s.Errors = append(s.Errors, err.Error())
		return s
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(l.Data, "knowledge-sync-status.json"))
	}
	if err != nil {
		s.Errors = append(s.Errors, err.Error())
	}
	return s
}

func (l *Library) Watch(ctx context.Context, worker string) {
	l.Tick(worker)
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			l.Tick(worker)
		}
	}
}
