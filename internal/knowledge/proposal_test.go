package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/onesource"
)

type proposalRunner struct {
	mu         sync.Mutex
	spec       hive.Spec
	done       chan hive.Run
	cancelled  bool
	startError error
}

func (r *proposalRunner) StartWhy(s hive.Spec, _ string) (hive.Run, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.spec = s
	return hive.Run{ID: "fixture", Status: hive.Running}, r.startError
}
func (r *proposalRunner) Wait(context.Context, string) (hive.Run, error) { return <-r.done, nil }
func (r *proposalRunner) Cancel(string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancelled = true
	return nil
}
func proposalFixture(t *testing.T) (*Proposals, *proposalRunner, ProposalRequest) {
	t.Helper()
	r := &proposalRunner{done: make(chan hive.Run, 1)}
	return &Proposals{Library: fixture(t), Runner: r}, r, ProposalRequest{Scope: "global", Kind: "instructions", Agent: "codex", Model: "fixture-model", Brief: "Improve clarity and consolidate rules"}
}
func complete(t *testing.T, p *Proposals, r *proposalRunner, j Proposal, text string) Proposal {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"scope": j.Scope, "text": text, "notes": []string{"Consolidated repeated rules into the shared source."}})
	r.done <- hive.Run{Status: hive.Done, Output: string(raw)}
	return ended(t, p, j.ID)
}
func ended(t *testing.T, p *Proposals, id string) Proposal {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		j, err := p.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if j.Status != "running" {
			return j
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("proposal never finished")
	return Proposal{}
}
func TestProposalReviewApplyAndBackup(t *testing.T) {
	p, r, req := proposalFixture(t)
	sc, _ := p.Library.Scope("global")
	write(t, sc.Source, "# Shared\n\nUse clear language.\n")
	target := sc.Targets[0].Path
	write(t, target, "agent-specific copy\n")
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	if r.spec.Dir == p.Library.Homes.Home || !r.spec.Ephemeral || r.spec.Model != req.Model {
		t.Fatalf("unsafe run: %+v", r.spec)
	}
	if _, err = p.Apply(j.ID, "guessed"); err == nil {
		t.Fatal("applied without a review")
	}
	j = complete(t, p, r, j, "# Shared\n\nUse clear language.\nExplain the result first.\n")
	if j.Status != "ready" || read(t, sc.Source) != j.Base.Text {
		t.Fatalf("generation wrote files: %+v", j)
	}
	edited := j.Text + "\nCheck assumptions.\n"
	v, err := p.Review(j.ID, edited)
	if err != nil || len(v.Errors) > 0 || v.Token == "" || v.Diff.Added == 0 {
		t.Fatalf("review %+v %v", v, err)
	}
	v2, err := p.Review(j.ID, edited+"Avoid repetition.\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Apply(j.ID, v.Token); err == nil {
		t.Fatal("accepted superseded review token")
	}
	d, err := p.Apply(j.ID, v2.Token)
	if err != nil {
		t.Fatal(err)
	}
	if d.Text != v2.Text || read(t, target) != "agent-specific copy\n" {
		t.Fatal("did not apply exact text to source only")
	}
	files, _ := filepath.Glob(filepath.Join(p.Library.Data, "instructions-backups", "*"))
	if len(files) != 1 || read(t, files[0]) != j.Base.Text {
		t.Fatal("missing backup")
	}
	if _, err = p.Apply(j.ID, v2.Token); err == nil {
		t.Fatal("applied twice")
	}
}
func TestProposalStaleEditsAndContext(t *testing.T) {
	for _, change := range []string{"source", "context", "link"} {
		t.Run(change, func(t *testing.T) {
			p, r, req := proposalFixture(t)
			sc, _ := p.Library.Scope("global")
			write(t, sc.Source, "original")
			target := sc.Targets[0].Path
			write(t, target, "keep existing instructions")
			j, err := p.Start(req)
			if err != nil {
				t.Fatal(err)
			}
			j = complete(t, p, r, j, "revised")
			v, err := p.Review(j.ID, j.Text)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "source":
				write(t, sc.Source, "external edit")
			case "context":
				write(t, target, "external rule")
			case "link":
				os.Remove(sc.Source)
				other := filepath.Join(p.Library.Homes.Home, "other")
				write(t, other, "original")
				os.Symlink(other, sc.Source)
			}
			if _, err = p.Apply(j.ID, v.Token); err == nil {
				t.Fatal("stale proposal applied")
			}
			if _, err = p.Review(j.ID, j.Text); err == nil {
				t.Fatal("stale proposal review refreshed away conflict")
			}
			if got, _ := p.Get(j.ID); got.Text != j.Text {
				t.Fatal("lost draft on stale apply")
			}
		})
	}
}
func TestProposalFailureAndCancellationPreserveDraft(t *testing.T) {
	for _, kind := range []string{"malformed", "failure", "cancel", "start"} {
		t.Run(kind, func(t *testing.T) {
			p, r, req := proposalFixture(t)
			sc, _ := p.Library.Scope("global")
			write(t, sc.Source, "disk text")
			draft := "unsaved user draft"
			req.Draft = &draft
			if kind == "start" {
				r.startError = errors.New("not signed in")
			}
			j, err := p.Start(req)
			if kind == "start" {
				if err == nil {
					t.Fatal("expected start failure")
				}
				if _, e := os.Stat(r.spec.Dir); !errors.Is(e, os.ErrNotExist) {
					t.Fatal("leaked working directory")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "malformed":
				r.done <- hive.Run{Status: hive.Done, Output: "```invalid output"}
			case "failure":
				r.done <- hive.Run{Status: hive.Failed, Error: "CLI authentication failed"}
			case "cancel":
				if err = p.Cancel(j.ID); err != nil {
					t.Fatal(err)
				}
				// A late success must never replace the user's cancelled draft.
				complete(t, p, r, j, "late result")
			}
			got := ended(t, p, j.ID)
			if got.Text != draft || read(t, sc.Source) != "disk text" || got.Status == "ready" {
				t.Fatalf("lost draft/files: %+v", got)
			}
		})
	}
}
func TestProposalScopeSeparationAndSharedDestination(t *testing.T) {
	p, r, req := proposalFixture(t)
	repo := t.TempDir()
	write(t, filepath.Join(repo, "README.md"), "PRIVATE_REPO_FACTS")
	sc, _ := p.Library.Scope("global")
	write(t, sc.Source, "PERSONAL_PREFERENCES")
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.spec.Prompt, "PRIVATE_REPO_FACTS") || r.spec.Dir == repo {
		t.Fatal("project leaked into global generation")
	}
	complete(t, p, r, j, "Use clear language.")
	v, _ := p.Review(j.ID, "This project uses Svelte. Run npm run build in /home/alex/app.")
	if len(v.Errors) == 0 {
		t.Fatal("project facts allowed in global scope")
	}
	req.Scope = repo
	j, err = p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.spec.Prompt, "PRIVATE_REPO_FACTS") || !strings.Contains(r.spec.Prompt, "PERSONAL_PREFERENCES") {
		t.Fatal("missing appropriate repository context")
	}
	complete(t, p, r, j, "This project uses Svelte. Run npm run build.")
	v, _ = p.Review(j.ID, "This project uses Svelte. Run npm run build.")
	if len(v.Errors) > 0 {
		t.Fatal(v.Errors)
	}
	req.Path = filepath.Join(repo, "AGENTS.md")
	if _, err = p.Start(req); err == nil {
		t.Fatal("proposal targeted another competing file")
	}
}
func TestProposalSkillCreationValidationAndDuplicates(t *testing.T) {
	p, r, req := proposalFixture(t)
	req.Kind = "skill"
	req.Name = "review-code"
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(j.Agents, []string{"codex", "copilot"}) {
		t.Fatalf("new skill readers: %v", j.Agents)
	}
	valid := "---\nname: review-code\ndescription: Review code when asked to check changes.\n---\n\nInspect the changes and report findings.\n"
	j = complete(t, p, r, j, valid)
	for _, invalid := range []string{
		"missing front matter", strings.Replace(valid, "name: review-code", "name: different", 1),
		strings.Replace(valid, "description:", "hooks: value\ndescription:", 1),
		strings.Replace(valid, "description:", "name: duplicate\ndescription:", 1),
		valid + "[missing](references/guide.md)", valid + "[outside](../secret.md)", valid + "Run `scripts/missing.py`.", valid + "Use functions.exec.",
	} {
		v, err := p.Review(j.ID, invalid)
		if err != nil || len(v.Errors) == 0 || v.Token != "" {
			t.Fatalf("invalid accepted: %s %+v %v", invalid, v, err)
		}
	}
	v, err := p.Review(j.ID, valid)
	if err != nil || len(v.Errors) > 0 {
		t.Fatalf("%+v %v", v, err)
	}
	d, err := p.Apply(j.ID, v.Token)
	if err != nil || d.Text != valid {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err = p.Start(req); err == nil || !strings.Contains(err.Error(), "consolidate") {
		t.Fatal("duplicate skill was allowed", err)
	}
	// Improve the selected existing skill; references are checked without creating them.
	req.Path = d.Path
	req.Base = &d
	req.Name = ""
	write(t, filepath.Join(filepath.Dir(d.Path), "references", "guide.md"), "existing resource")
	j, err = p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	j = complete(t, p, r, j, valid+"[Guide](references/guide.md)")
	v, err = p.Review(j.ID, j.Text)
	if err != nil || len(v.Errors) > 0 {
		t.Fatalf("existing reference refused %+v %v", v, err)
	}
}
func TestProposalDetectsConflictingAndDuplicateRules(t *testing.T) {
	p, r, req := proposalFixture(t)
	sc, _ := p.Library.Scope("global")
	write(t, sc.Targets[0].Path, "Never run tests before saving.\nUse plain language everywhere.")
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	j = complete(t, p, r, j, "Always run tests before saving.\nUse plain language everywhere.\nUse plain language everywhere.")
	v, err := p.Review(j.ID, j.Text)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(v.Warnings, "\n")
	for _, want := range []string{"Potentially conflicting", "Duplicated rule", "Consolidate instructions in the shared source"} {
		if !strings.Contains(all, want) {
			t.Fatalf("missing %s in %s", want, all)
		}
	}
}
func TestParseProposalMalformedOutput(t *testing.T) {
	for _, raw := range []string{`null`, `{}`, `{"scope":"global","text":"first","text":"second"}`, `{"scope":"global","text":""}`, `{"scope":"repo","text":"x"}`, `{"scope":"global","text":"x","path":"evil"}`, `{"scope":"global","text":"x"} {}`, strings.Repeat("x", 100000), `{"scope":"global","text":[]}`} {
		if _, _, err := parseProposal(raw, "global"); err == nil {
			t.Errorf("accepted malformed %q", raw[:min(len(raw), 90)])
		}
	}
}
func TestProposalRejectsStaleEditorBeforeQuota(t *testing.T) {
	p, r, req := proposalFixture(t)
	sc, _ := p.Library.Scope("global")
	write(t, sc.Source, "one")
	d, _ := onesource.ReadDocument(sc.Source)
	req.Base = &d
	write(t, sc.Source, "two")
	if _, err := p.Start(req); err == nil || r.spec.Prompt != "" {
		t.Fatal("started agent for stale editor")
	}
}

func TestProposalNestedSymlinkEscapeAndRetarget(t *testing.T) {
	p, r, req := proposalFixture(t)
	repo := t.TempDir()
	outside := t.TempDir()
	req.Scope = repo
	req.Kind = "skill"
	req.Name = "review-code"
	if err := os.Symlink(outside, filepath.Join(repo, ".agents")); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Start(req); err == nil {
		t.Fatal("followed nested nonexistent destination outside project")
	}
	os.Remove(filepath.Join(repo, ".agents"))
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	valid := "---\nname: review-code\ndescription: Review code changes.\n---\nRead the diff.\n"
	j = complete(t, p, r, j, valid)
	v, err := p.Review(j.ID, j.Text)
	if err != nil || len(v.Errors) > 0 {
		t.Fatalf("%+v %v", v, err)
	}
	os.Symlink(outside, filepath.Join(repo, ".agents"))
	if _, err = p.Apply(j.ID, v.Token); err == nil {
		t.Fatal("followed retargeted destination")
	}
	if _, err = os.Stat(filepath.Join(outside, "skills")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created external files")
	}
}

func TestProposalNewSkillAppearsAfterReview(t *testing.T) {
	p, r, req := proposalFixture(t)
	req.Kind = "skill"
	req.Name = "review-code"
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	j = complete(t, p, r, j, "---\nname: review-code\ndescription: Review changes.\n---\nRead the diff.\n")
	// The share note names the button the Library shows and every agent.
	var note string
	for _, n := range j.Notes {
		if strings.Contains(n, "Share with") {
			note = n
		}
	}
	if !strings.Contains(note, "Share with every agent") || strings.Contains(note, "all three") {
		t.Fatalf("share note = %q", note)
	}
	v, err := p.Review(j.ID, j.Text)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(p.Library.Homes.Claude, "skills", "review-code", "SKILL.md")
	write(t, other, "external new skill")
	if _, err = p.Apply(j.ID, v.Token); err == nil {
		t.Fatal("shadowed new same-named skill")
	}
	if read(t, other) != "external new skill" {
		t.Fatal("overwrote competing file")
	}
}

func TestProposalLocalCLIIntegration(t *testing.T) {
	l := fixture(t)
	output, _ := json.Marshal(map[string]any{"scope": "global", "text": "Use plain language.", "notes": []string{"Keep this reusable preference in the shared source."}})
	envelope, _ := json.Marshal(map[string]string{"result": string(output)})
	binary := filepath.Join(t.TempDir(), "fake-claude")
	// JSON contains no shell apostrophes; the fixture is intentionally not a real CLI.
	write(t, binary, "#!/bin/sh\nprintf '%s' '"+string(envelope)+"'\n")
	os.Chmod(binary, 0o755)
	runner := &hive.Runner{Store: filepath.Join(t.TempDir(), "runs"), Bin: map[string]string{"claude": binary}}
	p := &Proposals{Library: l, Runner: runner}
	j, err := p.Start(ProposalRequest{Scope: "global", Kind: "instructions", Agent: "claude", Model: "fixture-model", Brief: "Improve reusable rules"})
	if err != nil {
		t.Fatal(err)
	}
	j = ended(t, p, j.ID)
	if j.Status != "ready" || j.Text != "Use plain language." {
		t.Fatalf("CLI result %+v", j)
	}
	records, _ := filepath.Glob(filepath.Join(runner.Store, "*.json"))
	if len(records) > 0 || len(runner.List(10)) > 0 {
		t.Fatal("private proposal leaked to run history")
	}
}

func TestProposalCloseCancelsAndRejectsNewRuns(t *testing.T) {
	p, r, req := proposalFixture(t)
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	if !r.cancelled {
		t.Fatal("shutdown left agent running")
	}
	if _, err = p.Start(req); err == nil {
		t.Fatal("started while shutting down")
	}
	complete(t, p, r, j, "late output")
	got, _ := p.Get(j.ID)
	if got.Status != "cancelled" {
		t.Fatal(got.Status)
	}
}

func TestPortableMetadataAndGlobalSkillCommands(t *testing.T) {
	p, _, req := proposalFixture(t)
	req.Kind = "skill"
	req.Name = "review-code"
	j, err := p.prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	valid := "---\nname: review-code\ndescription: Review Go code changes.\n---\nRun go test for the packages affected by the changes.\n"
	if v := validateProposal(j, valid); len(v.Errors) > 0 {
		t.Fatal("generic command in reusable skill refused", v.Errors)
	}
	for _, val := range []string{"true", "123", "null", "|", "[a, b]", "bad: value"} {
		body := strings.Replace(valid, "Review Go code changes.", val, 1)
		if v := validateProposal(j, body); len(v.Errors) == 0 {
			t.Fatal("invalid YAML scalar accepted", val)
		}
	}
}

func TestProposalMissingSourceAncestorRetarget(t *testing.T) {
	p, r, req := proposalFixture(t)
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	j = complete(t, p, r, j, "Use plain language.")
	v, err := p.Review(j.ID, j.Text)
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	os.Symlink(outside, filepath.Dir(p.Library.Sources))
	if _, err = p.Apply(j.ID, v.Token); err == nil {
		t.Fatal("followed new source ancestor link")
	}
	if _, err = os.Stat(filepath.Join(outside, "instructions")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrote through source ancestor")
	}
}

func TestProposalContextSkipsExternalProjectLinks(t *testing.T) {
	p, r, req := proposalFixture(t)
	req.Scope = t.TempDir()
	outside := filepath.Join(t.TempDir(), "private.md")
	write(t, outside, "OUTSIDE_PRIVATE_CONTENT")
	os.Symlink(outside, filepath.Join(req.Scope, "CLAUDE.md"))
	os.Symlink(outside, filepath.Join(req.Scope, "README.md"))
	j, err := p.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.spec.Prompt, "OUTSIDE_PRIVATE_CONTENT") {
		t.Fatal("external symlink content sent to agent")
	}
	complete(t, p, r, j, "Use clear language.")
}

func TestProposalRefusesAntigravityBeforeQuota(t *testing.T) {
	p, r, req := proposalFixture(t)
	req.Agent = "gemini"
	if _, err := p.Start(req); err == nil || r.spec.Prompt != "" {
		t.Fatal("started antigravity for a proposal")
	}
}

// An instruction proposal's Agents are the agents its shared source's
// targets are read by, Gemini and opencode included, not a fixed list of
// three; the prompt and the portability checks name every agent too.
func TestInstructionProposalNamesEveryAgentThatReadsIt(t *testing.T) {
	p, _, req := proposalFixture(t)
	p.Library.Homes.Antigravity = filepath.Join(p.Library.Homes.Home, ".gemini", "antigravity-cli")
	p.Library.Homes.OpencodeConfig = filepath.Join(p.Library.Homes.Home, ".config", "opencode")
	j, err := p.prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(j.Agents, agent.IDs) {
		t.Errorf("global agents = %v, want %v", j.Agents, agent.IDs)
	}
	req.Scope = t.TempDir()
	if j, err = p.prepare(req); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(j.Agents, agent.IDs) {
		t.Errorf("project agents = %v, want %v", j.Agents, agent.IDs)
	}
	// Without a Gemini home, its file is no target: the others read it.
	p.Library.Homes.Antigravity = ""
	req.Scope = "global"
	if j, err = p.prepare(req); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(j.Agents, []string{"claude", "codex", "copilot", "opencode"}) {
		t.Errorf("global agents without Gemini = %v", j.Agents)
	}
	const every = "Claude, Codex, Copilot, Gemini and opencode"
	if prompt := proposalPrompt(j); !strings.Contains(prompt, "portable across "+every) {
		t.Errorf("prompt does not name every agent:\n%s", prompt)
	}
	req.Kind, req.Name = "skill", "review-code"
	sk, err := p.prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	v := validateProposal(sk, "---\nname: review-code\ndescription: Review code.\n---\nRun Bash(go test ./...).\n")
	if !slices.ContainsFunc(v.Warnings, func(w string) bool { return strings.Contains(w, "checked for "+every) }) {
		t.Errorf("warnings = %v", v.Warnings)
	}
	if !slices.ContainsFunc(v.Errors, func(e string) bool { return strings.Contains(e, "portable across "+every) }) {
		t.Errorf("errors = %v", v.Errors)
	}
}

func TestProposalLateCompletionCannotReopenAppliedDraft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, r, req := proposalFixture(t)
		j, err := p.Start(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Cancel(j.ID); err != nil {
			t.Fatal(err)
		}
		review, err := p.Review(j.ID, "Use plain language.")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Apply(j.ID, review.Token); err != nil {
			t.Fatal(err)
		}
		complete(t, p, r, j, "Late provider result.")
		synctest.Wait()
		if got, err := p.Get(j.ID); err != nil || got.Status != "applied" {
			t.Fatalf("late result reopened an applied draft: %+v, %v", got, err)
		}
	})
}
