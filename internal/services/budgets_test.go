package services

import (
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/userconfig"
	"os"
	"path/filepath"
	"testing"
)

func TestBudgetsConfigReloadAndVisibleErrors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := userconfig.DefaultPath()
	os.MkdirAll(filepath.Dir(path), 0700)
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := NewAnalyticsService(&overview.Hub{Store: st, Paths: overview.Paths{Data: dir}})
	r, err := s.Budgets("")
	if err != nil || len(r.Repositories) != 0 {
		t.Fatal(r, err)
	}
	os.WriteFile(path, []byte("[budgets]\n\"/fixture/app\" = {tokens=100}\n"), 0600)
	r, err = s.Budgets("")
	if err != nil || len(r.Repositories) != 1 || r.Repositories[0].Limit != 100 {
		t.Fatal(r, err)
	}
	os.WriteFile(path, []byte("[budgets]\n\"/fixture/app\" = {tokens=-1}\n"), 0600)
	if _, err = s.Budgets(""); err == nil {
		t.Fatal("invalid limit hidden")
	}
	os.WriteFile(path, []byte("[budgets]\n\"/fixture/app\" = {tokens=100}\n"), 0600)
	os.WriteFile(filepath.Join(dir, "tasks.json"), []byte("broken"), 0600)
	if _, err = s.Budgets(""); err == nil {
		t.Fatal("task failure hidden")
	}
}
