package services

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/instructions"
	"github.com/Andr0id88/hivemind/internal/onesource"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

// SourceService keeps one source of instructions per scope, rendered into
// every agent's file. It writes only what a preview showed, when asked.
type SourceService struct {
	engine *onesource.Engine
	dir    string // where the sources are
	homes  func() agent.Homes
}

func NewSourceService(hub *overview.Hub) *SourceService {
	return &SourceService{
		engine: &onesource.Engine{State: filepath.Join(hub.Paths.Data, "instructions-state.json")},
		dir:    filepath.Join(filepath.Dir(userconfig.DefaultPath()), "instructions"),
		homes:  agent.ConfigHomes,
	}
}

// scope is "global" or an existing project directory whose file is not
// one of the global ones.
func (s *SourceService) scope(name string) (onesource.Scope, error) {
	global := onesource.Global(s.dir, s.homes())
	if name == "global" {
		return global, nil
	}
	if st, err := os.Stat(name); err != nil || !st.IsDir() || !filepath.IsAbs(name) {
		return onesource.Scope{}, errors.New("not a project directory")
	}
	repo := onesource.Repo(s.dir, filepath.Clean(name))
	return repo, s.engine.Check(repo, global)
}

// own is whether from is one of the scope's own instructions files: an
// import never starts from another project's.
func (s *SourceService) own(scope, from string) bool {
	h := s.homes()
	m := instructions.Global(h)
	if scope != "global" {
		m = instructions.Project(filepath.Clean(scope))
	}
	for _, f := range m.Files {
		if f.Exists && f.Path == filepath.Clean(from) {
			return true
		}
	}
	return false
}

// Status is the scope's source and where each agent's file stands.
func (s *SourceService) Status(scope string) (onesource.Status, error) {
	sc, err := s.scope(scope)
	if err != nil {
		return onesource.Status{}, err
	}
	return s.engine.Status(sc), nil
}

// PreviewImport is the source an import from one of the scope's own
// instructions files (CLAUDE.md, to start with) would make.
func (s *SourceService) PreviewImport(scope, from string) (onesource.Plan, error) {
	sc, err := s.scope(scope)
	if err != nil {
		return onesource.Plan{}, err
	}
	if !s.own(scope, from) {
		return onesource.Plan{}, errors.New("not one of this scope's instructions files")
	}
	return s.engine.PreviewImport(sc, from)
}

// Import makes the source as previewed, once.
func (s *SourceService) Import(scope string, p onesource.Plan) error {
	sc, err := s.scope(scope)
	if err != nil {
		return err
	}
	if !s.own(scope, p.Target) {
		return errors.New("not one of this scope's instructions files")
	}
	return s.engine.Import(sc, p)
}

func (s *SourceService) Preview(scope, target string) (onesource.Plan, error) {
	sc, err := s.scope(scope)
	if err != nil {
		return onesource.Plan{}, err
	}
	return s.engine.Preview(sc, target)
}

func (s *SourceService) Write(scope string, p onesource.Plan) error {
	sc, err := s.scope(scope)
	if err != nil {
		return err
	}
	return s.engine.Write(sc, p)
}

func (s *SourceService) PreviewPull(scope, target string) (onesource.Plan, error) {
	sc, err := s.scope(scope)
	if err != nil {
		return onesource.Plan{}, err
	}
	return s.engine.PreviewPull(sc, target)
}

func (s *SourceService) Pull(scope string, p onesource.Plan) error {
	sc, err := s.scope(scope)
	if err != nil {
		return err
	}
	return s.engine.Pull(sc, p)
}
