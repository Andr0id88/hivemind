// Package corrections finds the corrections I keep repeating to agents
// ("no, don't run kubectl apply on prod", "I said read-only") and proposes
// a rule for my instructions from each pattern, with the evidence. It is
// deterministic: phrasing, repetition across sessions, and coming after the
// agent acted (not a session's first prompt). No agent runs, so it costs no
// quota.
package corrections

import (
	"crypto/sha1"
	"encoding/hex"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

const (
	maxPrompt    = 600 // a long prompt is a task, not a correction
	maxExcerpt   = 120
	maxSamples   = 8  // evidence kept per proposal
	minSession   = 2  // a pattern is the same correction in this many sessions
	maxProposals = 50 // the rest are the long tail
)

// Evidence is one prompt behind a proposal, as a short excerpt.
type Evidence struct {
	Agent   string    `json:"agent"`
	Session string    `json:"session"`
	Project string    `json:"project"`
	At      time.Time `json:"at"`
	Excerpt string    `json:"excerpt"`
}

// Proposal is a rule for my instructions, and why.
type Proposal struct {
	ID       string     `json:"id"`
	Key      string     `json:"key"` // what the corrections share: "kubectl apply"
	Rule     string     `json:"rule"`
	Sessions int        `json:"sessions"`
	Count    int        `json:"count"`
	Agents   []string   `json:"agents"`
	First    time.Time  `json:"first"`
	Last     time.Time  `json:"last"`
	Evidence []Evidence `json:"evidence"`
	hits     []string   // every prompt behind it, by HitKey
}

// Hits are the prompts behind a proposal, by HitKey: what dismissing it
// dismisses.
func (p Proposal) Hits() []string { return p.hits }

// HitKey names one prompt for good: its agent, session and time.
func HitKey(r store.PromptRow) string {
	return r.Agent + "/" + r.Session + "@" + strconv.FormatInt(r.At.UnixMilli(), 10)
}

var (
	// opens is how a correction starts, in English or Norwegian. "stop" and
	// "wait" count only as an interruption ("stop, …", "stop running …"):
	// "stop the server" and "wait for the pipeline" are tasks.
	opens = regexp.MustCompile(`^(?:no\b|nope\b|stop(?:\s*[,.!:;]|\s+\w+ing\b|\s*$)|wait\s*[,.!:;]|don'?t\b|do not\b|never\b|not like that|not that\b|wrong\b|that'?s (?:wrong|not)\b|i said\b|i told you\b|undo\b|revert\b|` +
		`nei\b|ikke\b|stopp\b|slutt\b|vent\s*[,.!:;]|feil\b|aldri\b|jeg (?:sa|har sagt)\b|hvorfor (?:gjorde|har|gjør) du\b|du skal ikke\b)`)
	// has is a correction said further into the line. A bare "don't" or
	// "never" is not: tasks carry their own ("so we don't crash").
	has = regexp.MustCompile(`\b(?:i said|i told you|you keep|why did you|why are you|you shouldn'?t|please don'?t|please stop|stop (?:running|doing|adding|using|making|writing)|jeg sa|du skal ikke|hvorfor gjorde du)\b`)
	// chat is what starts like a correction and is not one.
	chat = []string{"no worries", "no problem", "no thanks", "no need", "never mind", "nevermind", "wait for", "wait until", "wait till", "ikke noe problem", "ikke tenk på"}
)

// isCorrection is whether a prompt reads as one, by its first line: what
// follows is often a pasted log or code, which says "don't" and "never"
// without meaning me.
func isCorrection(s string) bool {
	if len(s) > maxPrompt {
		return false
	}
	t := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "’", "'")))
	if i := strings.IndexByte(t, '\n'); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	for _, c := range chat {
		if strings.HasPrefix(t, c) {
			return false
		}
	}
	return opens.MatchString(t) || has.MatchString(t)
}

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`the a an to on in at it is be of for and or but with from into onto against about as by
		i you me my your we our us this that these those there here it's its they them then than
		no nope not don't dont do does did done never stop stopped wait please again said told keep
		why what when where how just also only still ever anything something everything any all some
		run running use using make making add adding write writing get got put set go going
		should shouldn't would wouldn't can can't could will won't must now ok okay yes yeah
		wrong that's thats revert undo mind worries problem error sorry thanks think meant mean like want need instead right
		og jeg det som en et på er til ikke med av har de du den så at var meg min mitt mine deg dere han hun vi kan vil skal
		må bare nå også når hva hvorfor hvordan nei ja sa sagt slutt stopp vent aldri feil gjør gjorde kjør kjøre bruk bruke
		legg legge lag lage ingen noe alt her der dette disse mot fra eller men om etter`) {
		stop[w] = true
	}
}

// words are a prompt's significant words, in order: lowercase, hyphens
// kept (read-only, co-authored-by), short and common words gone.
func words(s string) []string {
	s = strings.ToLower(strings.ReplaceAll(s, "’", "'"))
	f := strings.FieldsFunc(s, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '\'' || r == '_' || r == '.' || r == '/')
	})
	var out []string
	for _, w := range f {
		w = strings.Trim(w, "-'._/")
		if len(w) < 3 || stop[w] {
			continue
		}
		out = append(out, w)
	}
	return out
}

// keys are what a correction could share with others: each word, and each
// two words next to each other.
func keys(ws []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for i, w := range ws {
		add(w)
		if i+1 < len(ws) {
			add(w + " " + ws[i+1])
		}
	}
	return out
}

func excerpt(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= maxExcerpt {
		return s
	}
	n := maxExcerpt
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

var (
	lead       = regexp.MustCompile(`(?i)^(?:(?:no|nope|wait|ok|okay|hmm|ugh|again|please|nei|vent|altså)[,.!:;]*\s+)+`)
	saidLead   = regexp.MustCompile(`(?i)^(?:i (?:said|told you)(?: to)?|like i said|jeg (?:sa|har sagt)(?: at)?)[,:]?\s+`)
	stopLead   = regexp.MustCompile(`(?i)^(?:please )?stop\s+(\w+ing)\b`)
	stopComma  = regexp.MustCompile(`(?i)^(?:please )?stop[,.!:;]+\s*`)
	sluttLead  = regexp.MustCompile(`(?i)^(?:slutt|stopp)(?: med)? å\s+(\S+)`)
	pleaseTail = regexp.MustCompile(`(?i)[,\s]*(?:please|takk)[.!]*$`)
	negative   = regexp.MustCompile(`(?i)^(?:don'?t|do not|never|ikke|aldri)\b`)
)

// stems are the verbs "stop …ing" comes with: "stop adding" is "Don't add".
var stems = map[string]string{"running": "run", "adding": "add", "using": "use", "doing": "do", "making": "make",
	"writing": "write", "creating": "create", "changing": "change", "putting": "put", "committing": "commit",
	"pushing": "push", "deleting": "delete", "removing": "remove", "touching": "touch", "editing": "edit", "calling": "call"}

// rule turns a correction into an instruction: "no, stop running X" is
// "Don't run X."; the user edits it anyway.
func rule(s string) string {
	t := strings.Join(strings.Fields(s), " ")
	t = lead.ReplaceAllString(t, "")
	t = saidLead.ReplaceAllString(t, "")
	if m := stopLead.FindStringSubmatchIndex(t); m != nil {
		verb := strings.ToLower(t[m[2]:m[3]])
		if s, ok := stems[verb]; ok {
			verb = s
		}
		t = "Don't " + verb + t[m[1]:]
	} else if m := sluttLead.FindStringSubmatchIndex(t); m != nil {
		// "slutt å legge til" is "Ikke legg til": the verb without its -e.
		verb := strings.ToLower(t[m[2]:m[3]])
		if len([]rune(verb)) > 3 && strings.HasSuffix(verb, "e") {
			verb = strings.TrimSuffix(verb, "e")
		}
		t = "Ikke " + verb + t[m[1]:]
	} else {
		t = stopComma.ReplaceAllString(t, "")
	}
	t = pleaseTail.ReplaceAllString(t, "")
	t = strings.TrimRight(t, " .!?,;:")
	if t == "" {
		return ""
	}
	r, n := utf8.DecodeRuneInString(t)
	return "- " + string(unicode.ToUpper(r)) + t[n:] + "."
}

type hit struct {
	row  store.PromptRow
	keys []string
}

// Find is the proposals in the prompts, most sessions first. dismissed
// holds the prompts (HitKey) behind proposals I dismissed or added: they
// never make a proposal again, under any word.
func Find(prompts []store.PromptRow, dismissed map[string]bool) []Proposal {
	// A session's first prompt is the task: a correction comes after the
	// agent has acted.
	bySession := map[string][]store.PromptRow{}
	for _, p := range prompts {
		k := p.Agent + "/" + p.Session
		bySession[k] = append(bySession[k], p)
	}
	var hits []hit
	for _, ps := range bySession {
		sort.SliceStable(ps, func(i, j int) bool {
			if !ps[i].At.Equal(ps[j].At) {
				return ps[i].At.Before(ps[j].At)
			}
			return ps[i].Text < ps[j].Text
		})
		for _, p := range ps[1:] {
			if dismissed[HitKey(p)] {
				continue
			}
			if isCorrection(p.Text) {
				if ks := keys(words(p.Text)); len(ks) > 0 {
					hits = append(hits, hit{p, ks})
				}
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if !hits[i].row.At.Equal(hits[j].row.At) {
			return hits[i].row.At.Before(hits[j].row.At)
		}
		return hits[i].row.Session+hits[i].row.Text < hits[j].row.Session+hits[j].row.Text
	})
	// Each key's sessions; the keys most sessions share are the patterns,
	// two words before one when they tie.
	sessions := map[string]map[string]bool{}
	index := map[string][]int{} // key → its hits, in order
	for i, h := range hits {
		for _, k := range h.keys {
			if sessions[k] == nil {
				sessions[k] = map[string]bool{}
			}
			sessions[k][h.row.Agent+"/"+h.row.Session] = true
			index[k] = append(index[k], i)
		}
	}
	var ranked []string
	for k, ss := range sessions {
		if len(ss) >= minSession {
			ranked = append(ranked, k)
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if len(sessions[a]) != len(sessions[b]) {
			return len(sessions[a]) > len(sessions[b])
		}
		if wa, wb := strings.Count(a, " "), strings.Count(b, " "); wa != wb {
			return wa > wb
		}
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		return a < b
	})
	used := make([]bool, len(hits))
	var out []Proposal
	for _, k := range ranked {
		var mine []int
		ss := map[string]bool{}
		for _, i := range index[k] {
			if !used[i] {
				mine = append(mine, i)
				ss[hits[i].row.Agent+"/"+hits[i].row.Session] = true
			}
		}
		if len(ss) < minSession {
			continue
		}
		for _, i := range mine {
			used[i] = true
		}
		sum := sha1.Sum([]byte(k))
		p := Proposal{ID: hex.EncodeToString(sum[:6]), Key: k, Sessions: len(ss), Count: len(mine)}
		if dismissed[p.ID] { // dismissed before dismissals named prompts
			continue
		}
		agents := map[string]bool{}
		best := ""
		for _, i := range mine {
			r := hits[i].row
			agents[r.Agent] = true
			if p.First.IsZero() || r.At.Before(p.First) {
				p.First = r.At
			}
			if r.At.After(p.Last) {
				p.Last = r.At
			}
			p.hits = append(p.hits, HitKey(r))
			if len(p.Evidence) < maxSamples {
				p.Evidence = append(p.Evidence, Evidence{Agent: r.Agent, Session: r.Session, Project: r.Project, At: r.At, Excerpt: excerpt(r.Text)})
			}
			best = better(best, r.Text)
		}
		for _, id := range agent.IDs {
			if agents[id] {
				p.Agents = append(p.Agents, id)
			}
		}
		p.Rule = rule(best)
		out = append(out, p)
	}
	// A pattern taken first can leave a later one fewer sessions than one
	// after it: most sessions first, as they are now.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Sessions > out[j].Sessions })
	if len(out) > maxProposals {
		out = out[:maxProposals]
	}
	return out
}

// better is the correction that makes the clearer rule: one that already
// says "don't" or "never", then the shorter.
func better(a, b string) string {
	if a == "" {
		return b
	}
	na, nb := negative.MatchString(lead.ReplaceAllString(a, "")), negative.MatchString(lead.ReplaceAllString(b, ""))
	if na != nb {
		if nb {
			return b
		}
		return a
	}
	if len(b) < len(a) || len(b) == len(a) && b < a {
		return b
	}
	return a
}

// Each is every correction in the prompts, one by one, oldest first: a
// prompt that reads as one and is not its session's first.
func Each(prompts []store.PromptRow) []store.PromptRow {
	bySession := map[string][]store.PromptRow{}
	for _, p := range prompts {
		k := p.Agent + "/" + p.Session
		bySession[k] = append(bySession[k], p)
	}
	var out []store.PromptRow
	for _, ps := range bySession {
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].At.Before(ps[j].At) })
		for _, p := range ps[1:] {
			if isCorrection(p.Text) {
				out = append(out, p)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// Rule is a correction as an instruction ("- Don't …."), for a note.
func Rule(text string) string { return rule(text) }
