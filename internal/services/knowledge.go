package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/knowledge"
	"github.com/Andr0id88/hivemind/internal/onesource"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/userconfig"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type KnowledgeService struct {
	bundleMu  sync.Mutex
	bundles   map[string]bundleSnapshot
	library   *knowledge.Library
	proposals *knowledge.Proposals
	// settings holds brain.vault; nil reads config.toml only.
	settings *settings.Store
}

// SetupMemory creates the configured vault, or the default ~/claude-memory,
// only when the user asks. Existing notes and indexes are preserved.
func (s *KnowledgeService) SetupMemory() (string, error) {
	p, err := s.vault()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(p, 0o700); err != nil {
		return "", err
	}
	d, err := onesource.ReadDocument(filepath.Join(p, "MEMORY.md"))
	if err != nil {
		return "", err
	}
	if d.Revision == "" {
		_, err = s.library.Engine.SaveDocument(d, "# Shared memory\n\nKeep notes specific to their project. Follow the relevant links below.\n")
	}
	return p, err
}

// vault is the configured memory vault folder, existing or not.
func (s *KnowledgeService) vault() (string, error) { return vaultFolder(s.settings) }

func (s *KnowledgeService) Create(scope, kind, name, text string) (onesource.Document, error) {
	return s.library.Create(scope, kind, name, text)
}

func NewKnowledgeService(hub *overview.Hub, runner *hive.Runner) *KnowledgeService {
	s := &KnowledgeService{}
	s.library = &knowledge.Library{
		Homes: agent.ConfigHomes(), Sources: filepath.Join(filepath.Dir(userconfig.DefaultPath()), "instructions"),
		Data: hub.Paths.Data, Vault: func() (string, error) { return existingVault(s.settings) },
		Engine: &onesource.Engine{State: filepath.Join(hub.Paths.Data, "instructions-state.json")},
	}
	s.proposals = &knowledge.Proposals{Library: s.library, Runner: runner}
	return s
}

func (s *KnowledgeService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go s.library.Watch(ctx, "app")
	return nil
}
func (s *KnowledgeService) List(scope string) (knowledge.Inventory, error) {
	return s.library.List(scope)
}
func (s *KnowledgeService) Open(scope, path string) (onesource.Document, error) {
	return s.library.Open(scope, path)
}
func (s *KnowledgeService) Save(scope string, d onesource.Document, text string) (onesource.Document, error) {
	saved, err := s.library.Save(scope, d, text)
	if err != nil {
		return saved, err
	}
	if err = s.recovery().Saved(scope, d.Path, text); err != nil {
		return saved, fmt.Errorf("file saved, but its recovery entry could not be removed: %w", err)
	}
	return saved, nil
}
func (s *KnowledgeService) ShareSkill(scope, path string) ([]string, error) {
	return s.library.ShareSkill(scope, path)
}
func (s *KnowledgeService) SetSync(scope string, enabled bool) error {
	return s.library.SetSync(scope, enabled)
}
func (s *KnowledgeService) SyncStatus() (knowledge.SyncState, error) { return s.library.SyncStatus() }
func (s *KnowledgeService) SyncNow() knowledge.SyncState             { return s.library.Tick("app") }

func (s *KnowledgeService) StartProposal(r knowledge.ProposalRequest) (knowledge.Proposal, error) {
	return s.proposals.Start(r)
}
func (s *KnowledgeService) Proposal(id string) (knowledge.Proposal, error) {
	return s.proposals.Get(id)
}
func (s *KnowledgeService) CancelProposal(id string) error { return s.proposals.Cancel(id) }
func (s *KnowledgeService) ForgetProposal(id string) error { return s.proposals.Forget(id) }
func (s *KnowledgeService) ReviewProposal(id, text string) (knowledge.ProposalReview, error) {
	return s.proposals.Review(id, text)
}
func (s *KnowledgeService) ApplyProposal(id, token string) (onesource.Document, error) {
	return s.proposals.Apply(id, token)
}

func (s *KnowledgeService) ServiceShutdown() error { s.proposals.Close(); return nil }

func (s *KnowledgeService) History(scope, path string) (onesource.History, error) {
	return s.library.History(scope, path)
}
func (s *KnowledgeService) HistoryVersion(scope, path, id string) (onesource.Document, error) {
	return s.library.HistoryVersion(scope, path, id)
}

func (s *KnowledgeService) ReviewSave(scope string, d onesource.Document, text string) (knowledge.EditReview, error) {
	return s.library.ReviewSave(scope, d, text)
}

// InstructionVersions probes only the two CLIs whose discovery is audited.
// Called on demand; it does not start conversations or touch their sessions.
func (s *KnowledgeService) InstructionVersions() map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out := map[string]string{}
	for _, name := range []string{"claude", "codex"} {
		_, version := agent.FindBinary(ctx, name)
		out[name] = version
	}
	return out
}
