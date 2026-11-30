package sweep

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/brain"
)

type Context struct {
	RootIndex, ProjectIndex string
	Folder                  string
	// Choices are the project folders a session in a catch-all folder may
	// put a fact in, besides its own and the root.
	Choices   []Choice
	Related   []*brain.Note
	Open      []string
	Dismissed []string
}

// Choice is a project folder offered to the extractor, with its project's
// directory and the first line of its MEMORY.md that names a note as a
// hint of what it is about.
type Choice struct {
	Folder  string
	Project string // the directory it is the memory of, ~ for the home directory
	Hint    string
}

type Answer struct {
	JSON    []byte
	CostUSD float64
}

// Runner runs the extraction: in the app a read-only claude -p, in tests
// a fake.
type Runner interface {
	Run(ctx context.Context, prompt string) (Answer, error)
}

type Proposal struct {
	Action      string `json:"action"`
	Slug        string `json:"slug"`
	Target      string `json:"target"`
	Type        string `json:"type"`
	Topic       string `json:"topic"`
	Folder      string `json:"folder"`
	Description string `json:"description"`
	Body        string `json:"body"`
	Why         string `json:"why"`
	How         string `json:"how"`
	Confidence  string `json:"confidence"`
	Evidence    string `json:"evidence"`
	AlsoFor     string `json:"alsoFor"`
	AlsoLine    string `json:"alsoLine"`
}

// slugPattern is what a slug must match: the schema asks for it, Check
// enforces it. A topic is not held to it in the schema (a miss would fail
// the run); Check makes one fit.
const slugPattern = "^[a-z0-9][a-z0-9-]{0,80}$"

var slugRe = regexp.MustCompile(slugPattern)

// Schema is the answer's shape, given to claude with --json-schema.
const Schema = `{"type":"object","additionalProperties":false,"required":["candidates"],"properties":{"candidates":{"type":"array","items":{"type":"object","additionalProperties":false,
"required":["action","slug","type","topic","folder","description","body","why","how","confidence","evidence"],
"properties":{"action":{"enum":["new","update"]},"slug":{"type":"string","pattern":"` + slugPattern + `"},"target":{"type":"string"},
"type":{"enum":["user","feedback","project","reference"]},"topic":{"type":"string"},"folder":{"type":"string"},
"description":{"type":"string"},"body":{"type":"string"},"why":{"type":"string"},"how":{"type":"string"},
"confidence":{"enum":["high","medium","low"]},"evidence":{"type":"string"},
"alsoFor":{"enum":["","claudemd","k8sgotcha"]},"alsoLine":{"type":"string"}}}}}}`

const instructions = `You keep a shared memory vault for coding agents. Below is a digest of one finished agent session. Propose notes worth keeping for future sessions, or none.

Keep only durable facts:
- the user's preferences and corrections, with why they matter;
- project state and decisions that the repository does not record;
- hard-won gotchas and root causes;
- references: systems, URLs, where things live.

Do not propose:
- anything session-specific;
- anything already obvious from the code or git history;
- anything the vault already says. If an existing note covers it, propose action "update" with target set to that note's path and body set to only the new fact or facts to add to that note, not the note's full text.

Rules:
- Turn relative dates into absolute dates using the session date.
- A session that found a root cause, made a decision, or changed how something is done usually deserves one note per distinct fact; propose each one. Do not propose session chatter or what the repository already records.
- Every candidate needs "evidence": a short quote copied exactly from the digest that shows the fact. A candidate without an exact quote is discarded.
- Folder is "" for the vault root, or the project folder named below (or one of the project folders listed below, when there are any) when the fact is about that project only.
- Topic is one to three lowercase words joined by hyphens naming the subject area, e.g. "kubernetes", "hivemind", "postgres".
- Set alsoFor "claudemd" only for a rule that applies to every session everywhere; set "k8sgotcha" only for a Kubernetes or cluster gotcha. Give the one line to add in alsoLine.
- Match the calibration below: the user dismissed the listed proposals as not worth keeping.

Answer with the JSON object only.`

// Prompt is everything the extractor reads.
func Prompt(d Digest, c Context) string {
	var b strings.Builder
	b.WriteString(instructions)
	fmt.Fprintf(&b, "\n\n## Session date\n%s\n", d.Day.Format("2006-01-02"))
	fmt.Fprintf(&b, "\n## Project folder in the vault\n%q\n", c.Folder)
	fmt.Fprintf(&b, "\n## Vault index (root MEMORY.md)\n%s\n", c.RootIndex)
	if len(c.Choices) > 0 {
		b.WriteString("\n## Project folders to choose from\nThis session ran outside any one project. A fact about one of these projects goes in its folder:\n")
		for _, x := range c.Choices {
			fmt.Fprintf(&b, "- %q (%s): %s\n", x.Folder, x.Project, x.Hint)
		}
	}
	if c.ProjectIndex != "" {
		fmt.Fprintf(&b, "\n## Project index (%s/MEMORY.md)\n%s\n", c.Folder, c.ProjectIndex)
	}
	b.WriteString("\n## Existing notes most related to this session\n")
	for _, n := range c.Related {
		fmt.Fprintf(&b, "\n### %s\ndescription: %s\n%s\n", n.Path, n.Description, n.Text())
	}
	b.WriteString("\n## Already proposed, waiting for review (do not propose again)\n")
	for _, o := range c.Open {
		b.WriteString("- " + o + "\n")
	}
	b.WriteString("\n## Calibration: the user dismissed these\n")
	for _, x := range c.Dismissed {
		b.WriteString("- " + x + "\n")
	}
	b.WriteString("\n## Session digest\n")
	b.WriteString(d.Text)
	return b.String()
}

var fence = regexp.MustCompile("(?s)\\A\\s*```(?:json)?\\s*(.*?)\\s*```\\s*\\z")

// Parse reads the extractor's answer. Anything but the schema's object is
// an error: a run that said something else failed, it did not find
// nothing.
func Parse(b []byte) ([]Proposal, error) {
	if m := fence.FindSubmatch(b); m != nil {
		b = m[1]
	}
	var a struct {
		Candidates *[]Proposal `json:"candidates"`
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(b)))
	if err := dec.Decode(&a); err != nil {
		return nil, fmt.Errorf("the answer is not JSON: %v", err)
	}
	if a.Candidates == nil {
		return nil, errors.New("the answer has no candidates list")
	}
	for _, p := range *a.Candidates {
		if p.Action != "new" && p.Action != "update" {
			return nil, fmt.Errorf("unknown action %q", p.Action)
		}
	}
	return *a.Candidates, nil
}

var spaces = regexp.MustCompile(`\s+`)

func norm(s string) string {
	return strings.ToLower(strings.TrimSpace(spaces.ReplaceAllString(s, " ")))
}

// Check keeps the proposals that hold up: evidence found in the digest,
// an update only of a note the extractor was shown, a known folder. A new
// note that nearly repeats one becomes an update of it. why counts the
// rest by the check that threw each out.
func Check(ps []Proposal, d Digest, c Context, v *brain.Vault, agent, session string, now time.Time) (keep []*Candidate, why map[string]int) {
	why = map[string]int{}
	text := norm(d.Text)
	shown := map[string]*brain.Note{}
	for _, n := range c.Related {
		shown[n.Path] = n
	}
	for _, p := range ps {
		converted := false
		p.Topic = topicSlug(p.Topic)
		if !slugRe.MatchString(p.Slug) {
			why["slug"]++
			continue
		}
		if r := invalidField(p); r != "" {
			why[r]++
			continue
		}
		if p.AlsoFor == "" || strings.TrimSpace(p.AlsoLine) == "" {
			p.AlsoFor, p.AlsoLine = "", ""
		}
		if strings.TrimSpace(p.Evidence) == "" || !strings.Contains(text, norm(p.Evidence)) {
			why["evidence"]++
			continue
		}
		if p.Folder != "" && p.Folder != c.Folder && !slices.ContainsFunc(c.Choices, func(x Choice) bool { return x.Folder == p.Folder }) {
			p.Folder = ""
		}
		if p.Action == "new" {
			if n, s := v.Nearest(p.Description); n != nil && s >= 0.75 {
				// Its body is the new fact alone: it is added to the note,
				// not put in place of it (see AppendBody).
				p.Action, p.Target, converted = "update", n.Path, true
				shown[n.Path] = n
			}
		}
		cand := &Candidate{Agent: agent, Session: session, Created: now, Action: p.Action, Slug: p.Slug, Target: p.Target,
			Type: p.Type, Topic: p.Topic, Folder: p.Folder, Description: p.Description, Body: p.Body, Why: p.Why, How: p.How,
			Confidence: p.Confidence, Evidence: p.Evidence, AlsoFor: p.AlsoFor, AlsoLine: p.AlsoLine, State: "pending", Converted: converted}
		if p.Action == "update" {
			n := shown[path.Clean(p.Target)]
			if n == nil {
				why["update-target"]++
				continue
			}
			cand.Target = n.Path
			cand.BaseHash = brain.Hash(n.Text())
		}
		cand.ID = CandidateID(session, cand.Slug, cand.Body)
		keep = append(keep, cand)
	}
	return keep, why
}

// total is how many a drop-reason count holds.
func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// invalidField is why a proposal's enums or text do not hold, as a drop
// reason, or "".
func invalidField(p Proposal) string {
	switch p.Type {
	case "user", "feedback", "project", "reference":
	default:
		return "type"
	}
	switch p.Confidence {
	case "high", "medium", "low":
	default:
		return "confidence"
	}
	switch p.AlsoFor {
	case "", "claudemd", "k8sgotcha":
	default:
		return "also-for"
	}
	if strings.TrimSpace(p.Description) == "" || strings.TrimSpace(p.Body) == "" {
		return "empty"
	}
	return ""
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// topicSlug makes a topic a slug: the model writes phrases ("Redis 7.2
// container gotchas"). Lowercase, each run of anything else one '-', at
// most 40 characters cut at a '-' where there is one; "" when nothing is
// left. It becomes a YAML value and a tag.
func topicSlug(s string) string {
	s = strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 40 {
		cut := s[:40]
		if s[40] != '-' {
			if i := strings.LastIndexByte(cut, '-'); i > 0 {
				cut = cut[:i]
			}
		}
		s = strings.Trim(cut, "-")
	}
	if !slugRe.MatchString(s) {
		return ""
	}
	return s
}
