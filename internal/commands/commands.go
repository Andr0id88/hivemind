// Package commands is what the command index needs besides the store:
// which commands are risky, by patterns I can change, and masking what
// looks like a secret before a command is shown anywhere.
package commands

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Andr0id88/hivemind/internal/store"
)

// DefaultRisky are the commands worth a second look, unless config.toml's
// [commands] risky names others. A verb counts where a command takes it
// (after kubectl and its flags, at the start of a command), not anywhere in
// the line: "kubectl get pods | grep delete" is no delete.
var DefaultRisky = []string{
	// rm with recursive and force, any spelling: -rf, -Rf, -fr, -r -f, --recursive --force
	`\brm\s+(?:-\S+\s+)*(?:-[a-zA-Z]*[rR][a-zA-Z]*f|-[a-zA-Z]*f[a-zA-Z]*[rR])`,
	`\brm\s+(?:-\S+\s+)*(?:-[rR]|--recursive)\s+(?:-\S+\s+)*(?:-f|--force)\b`,
	`\brm\s+(?:-\S+\s+)*(?:-f|--force)\s+(?:-\S+\s+)*(?:-[rR]|--recursive)\b`,
	// kubectl (and its k and oc short forms) with a changing verb
	`(?:^|[\s;&|("'` + "`" + `])(?:kubectl|k|oc)(?:\s+--?[\w-]+(?:=\S+)?(?:\s+[^\s-]\S*)?)*?\s+(?:apply|delete|edit|patch|replace|scale|drain|cordon|uncordon|taint|label|annotate|create|set|exec|debug|expose|rollout\s+(?:restart|undo))\b`,
	`\bgit\s+push\b[^;&|]*?(?:\s--force(?:-with-lease)?\b|\s-f\b|\s\+[\w./-]+)`,
	`\bgit\s+reset\s+--hard\b`,
	`\bgit\s+clean\s+-\S*f`,
	// sudo where a command starts, not as a word in one
	`(?:^|[;&|(]|&&|\|\|)\s*sudo\b|["'` + "`" + `]\s*sudo\s`,
	`(?:^|[\s;&|("'` + "`" + `])helm\s+(?:install|upgrade|uninstall|delete|rollback)\b`,
	`\btalosctl\b[^;&|]*?\s(?:reset|upgrade|upgrade-k8s|apply-config|reboot|shutdown|bootstrap)\b`,
	`\bdd\s+[^;&|]*\bof=`,
	`\bmkfs(?:\.\w+)?\b`,
	`\b(?:terraform|tofu)\s+(?:apply|destroy)\b`,
	`\bfind\b[^;&|]*\s-delete\b`,
	`\bch(?:mod|own)\s+(?:-\S+\s+)*-[a-zA-Z]*R`,
}

// dryRun is a command that only says what it would do.
var dryRun = regexp.MustCompile(`\s--dry-run(?:=(?:server|client|true))?(?:\s|$)`)

// Matcher knows the risky patterns.
type Matcher struct {
	res  []*regexp.Regexp
	pats []string

	// The answer for each text seen, by its hash: a command never changes,
	// and the patterns take seconds over a month of long commands.
	mu   sync.RWMutex
	memo map[uint64]int16 // index of the pattern, -1 for none
}

// NewMatcher compiles patterns; none means the defaults.
func NewMatcher(patterns []string) (*Matcher, error) {
	if len(patterns) == 0 {
		patterns = DefaultRisky
	}
	m := &Matcher{pats: patterns, memo: map[uint64]int16{}}
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("commands.risky: %q: %v", p, err)
		}
		m.res = append(m.res, re)
	}
	return m, nil
}

// separator ends one command of a line and starts the next.
var separator = regexp.MustCompile(`&&|\|\||[;|&\n]`)

// Match is the first pattern a command matches. A dry run is not risky,
// but it excuses only its own command: in "kubectl apply --dry-run=server
// -f x && rm -rf y" the rm still counts.
func (m *Matcher) Match(text string) (string, bool) {
	h := fnv.New64a()
	h.Write([]byte(text))
	sum := h.Sum64()
	m.mu.RLock()
	i, ok := m.memo[sum]
	m.mu.RUnlock()
	if !ok {
		i = int16(m.match(text))
		m.mu.Lock()
		m.memo[sum] = i
		m.mu.Unlock()
	}
	if i < 0 {
		return "", false
	}
	return m.pats[i], true
}

// Remembered is how many texts the matcher has an answer for.
func (m *Matcher) Remembered() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.memo)
}

// match is the index of the first pattern text matches, or -1.
func (m *Matcher) match(text string) int {
	// Where each command of the line starts and ends: found only for a
	// line a pattern matches, which most do not.
	var cuts [][2]int
	dry := func(at int) bool {
		if cuts == nil {
			start := 0
			for _, s := range separator.FindAllStringIndex(text, -1) {
				cuts = append(cuts, [2]int{start, s[0]})
				start = s[1]
			}
			cuts = append(cuts, [2]int{start, len(text)})
		}
		for _, c := range cuts {
			if at >= c[0] && at < c[1] {
				return dryRun.MatchString(text[c[0]:c[1]])
			}
		}
		return false
	}
	for i, re := range m.res {
		if !re.MatchString(text) {
			continue
		}
		for _, loc := range re.FindAllStringIndex(text, -1) {
			// A match may begin at the separator before its command; its
			// last character is in the command it names.
			if !dry(loc[1] - 1) {
				return i
			}
		}
	}
	return -1
}

const dots = "•••"

// Consume an escaped quote as part of the value. An incomplete value
// remains masked through the end of the input.
const doubleQuotedValue = `"(?:[^"\\]|\\(?s:.))*(?:"|\\?$)`

var (
	authHeader = regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic|token)\s+)[^\s"']+`)
	header     = regexp.MustCompile(`(?i)\b((?:x-api-key|x-auth-token|x-access-token|api-key|private-token|cookie|set-cookie):\s*)[^"'\n]+`)
	bearer     = regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{8,}`)
	// name=value, the value right after the "=" ("token= dir" is a grep),
	// stopping at "&"; camelCase and SCREAMING_CASE names both.
	assign   = regexp.MustCompile(`([A-Za-z0-9_]*(?i:password|passwd|pwd|pass|token|secret|api_?key|apikey|access_?key|private_?key|credentials?|auth)[A-Za-z0-9_]*=)(` + doubleQuotedValue + `|'[^']*'|[^\s"'&]+)`)
	flag     = regexp.MustCompile(`(?i)(--(?:password|passwd|pass|token|secret|api-key|access-key|private-key|client-secret)(?:=|\s+))(` + doubleQuotedValue + `|'[^']*'|\S+)`)
	userPass = regexp.MustCompile(`(\s(?:-u|--user)(?:\s+|=)['"]?[^\s:'"]+:)([^\s'"]+)`)
	mysqlP   = regexp.MustCompile(`(\b(?:mysql|mariadb|mysqldump|mysqladmin)\b[^|;&]*?\s-p)([^\s'"]+)`)
	loginP   = regexp.MustCompile(`(\b(?:sshpass|docker\s+login|podman\s+login|helm\s+registry\s+login|oras\s+login)\b[^|;&]*?\s(?:-p|--password)\s+)(\S+)`)
	query    = regexp.MustCompile(`(?i)([?&](?:key|sig|signature|token|access_token|api_key|apikey|password|secret|auth|code)=)[^&\s"'#]+`)
	userinfo = regexp.MustCompile(`(://)[^/\s:@]+:[^/\s@]+@`)
	known    = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{20,}|sk-[A-Za-z0-9_-]{20,}|xox[abprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|hv[sbr]\.[A-Za-z0-9_-]{20,}|s\.[A-Za-z0-9]{20,}|eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*)`)
	long     = regexp.MustCompile(`[A-Za-z0-9_+/=.-]{32,}`)
	hexOnly  = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	uuid     = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
)

// Mask hides what looks like a secret in a command: tokens, passwords,
// credentials in a URL or a flag, long random strings. Commit hashes and
// ranges, UUIDs, paths and words stay.
func Mask(s string) string {
	// Large transcript entries share these rules. Skip only patterns
	// whose required punctuation is absent.
	if strings.Contains(s, ":") {
		s = authHeader.ReplaceAllString(s, "${1}"+dots)
		s = header.ReplaceAllString(s, "${1}"+dots)
	}
	s = bearer.ReplaceAllString(s, "${1}"+dots)
	if strings.Contains(s, "-") {
		s = flag.ReplaceAllString(s, "${1}"+dots)
		s = userPass.ReplaceAllString(s, "${1}"+dots)
		s = mysqlP.ReplaceAllString(s, "${1}"+dots)
		s = loginP.ReplaceAllString(s, "${1}"+dots)
	}
	if strings.Contains(s, "=") {
		s = assign.ReplaceAllString(s, "${1}"+dots)
		s = query.ReplaceAllString(s, "${1}"+dots)
	}
	s = userinfo.ReplaceAllString(s, "${1}"+dots+"@")
	s = known.ReplaceAllString(s, dots)
	if len(s) < 32 || !mixed(s) {
		return s
	}
	return long.ReplaceAllStringFunc(s, func(w string) string {
		core := strings.Trim(w, "./-=")
		if hexOnly.MatchString(core) || strings.Count(w, "/") > 1 || strings.Contains(w, "..") || uuid.MatchString(w) || !mixed(core) {
			return w
		}
		return dots
	})
}

func mixed(s string) bool {
	var letter, digit bool
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letter = true
		case r >= '0' && r <= '9':
			digit = true
		}
		if digit && letter {
			return true
		}
	}
	return false
}

// Query is a search of the index.
type Query struct {
	Text    string               `json:"text"`    // words that must all be in the command; "quoted words" stay together
	Terms   []string             `json:"terms"`   // or the words themselves (the CLI's arguments, quoted by the shell)
	Agent   string               `json:"agent"`   // one agent, or "" for all
	Since   time.Time            `json:"since"`   // zero for all time
	Dir     string               `json:"dir"`     // a project: this directory and those below it
	Session string               `json:"session"` // one session
	Status  string               `json:"status"`  // "", "failed", "blocked", "risky", or "writes" for file writes only
	Writes  bool                 `json:"writes"`  // with Status "", the file writes too
	Risky   bool                 `json:"risky"`   // the same as Status "risky" (the CLI's --risky)
	Before  *store.CommandCursor `json:"before"`  // the next page: after this command
	Limit   int                  `json:"limit"`
}

// Counts are how many commands a query finds in each status.
type Counts struct {
	Total   int `json:"total"`
	Failed  int `json:"failed"`
	Blocked int `json:"blocked"`
	Risky   int `json:"risky"`
	Writes  int `json:"writes"` // files written, not commands
}

// View is a command (Kind "c") or a file write (Kind "w", its path in
// Text) as shown: masked, with the risky pattern a command matched.
type View struct {
	Kind    string    `json:"kind"`
	Agent   string    `json:"agent"`
	Key     string    `json:"key"` // with the agent, which command this is
	Session string    `json:"session"`
	Dir     string    `json:"dir"`
	At      time.Time `json:"at"`
	Text    string    `json:"text"` // masked
	Tool    string    `json:"tool"`
	Exit    *int      `json:"exit,omitempty"`
	Failed  *bool     `json:"failed,omitempty"`
	Blocked bool      `json:"blocked,omitempty"` // it never ran
	Risky   string    `json:"risky,omitempty"`   // the pattern it matched
}

// Terms splits a query into words, a "quoted part" as one.
func Terms(q string) []string {
	var out []string
	var b strings.Builder
	quoted := false
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range q {
		switch {
		case r == '"':
			flush()
			quoted = !quoted
		case unicode.IsSpace(r) && !quoted:
			flush()
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return out
}

const (
	defaultLimit = 200
	maxLimit     = 2000
)

// storeQuery is q for the store, its status left to the caller: risky is
// only known to the matcher.
func storeQuery(q Query) (store.ActivityQuery, string, error) {
	if q.Terms == nil {
		q.Terms = Terms(q.Text)
	}
	status := q.Status
	if q.Risky {
		status = "risky"
	}
	kind := "c"
	switch status {
	case "":
		if q.Writes {
			kind = ""
		}
	case "failed", "blocked", "risky":
	case "writes":
		kind = "w"
	default:
		return store.ActivityQuery{}, "", fmt.Errorf("unknown status %q: failed, blocked, risky or writes", status)
	}
	return store.ActivityQuery{Kind: kind, CommandQuery: store.CommandQuery{Terms: q.Terms, Agent: q.Agent, Since: q.Since, Dir: q.Dir, Session: q.Session,
		Failed: status == "failed", Blocked: status == "blocked", Before: q.Before}}, status, nil
}

// Search is the matching commands (and with Writes, file writes), newest
// first. The risky filter is applied before the limit, so a busy session's
// harmless commands do not crowd a risky one out.
func Search(st *store.Store, q Query, m *Matcher) ([]View, error) {
	sq, status, err := storeQuery(q)
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	limit = min(limit, maxLimit)
	out := []View{}
	err = st.EachActivity(sq, func(r store.ActivityRow) bool {
		var pat string
		var risky bool
		if r.Kind == "c" {
			pat, risky = m.Match(r.Text) // on the text as run, before masking
		}
		if status == "risky" && !risky {
			return true
		}
		out = append(out, View{Kind: r.Kind, Agent: r.Agent, Key: r.Key, Session: r.Session, Dir: r.Dir, At: r.At, Text: Mask(r.Text), Tool: r.Tool,
			Exit: r.Exit, Failed: r.Failed, Blocked: r.Blocked, Risky: pat})
		return len(out) < limit
	})
	return out, err
}

// Count is how many commands q finds in each status, and how many files
// were written, its own status and page left out. It reads every match, so
// a period keeps it quick.
func Count(st *store.Store, q Query, m *Matcher) (Counts, error) {
	q.Status, q.Risky, q.Writes = "", false, true
	sq, _, err := storeQuery(q)
	if err != nil {
		return Counts{}, err
	}
	sq.Before = nil
	var c Counts
	var texts []string
	// Read first, match after: the store has one connection, and the
	// patterns over a month of commands are slow until remembered.
	err = st.EachActivity(sq, func(r store.ActivityRow) bool {
		if r.Kind == "w" {
			c.Writes++
			return true
		}
		c.Total++
		switch {
		case r.Blocked:
			c.Blocked++
		case r.Failed != nil && *r.Failed:
			c.Failed++
		}
		texts = append(texts, r.Text)
		return true
	})
	for _, t := range texts {
		if _, risky := m.Match(t); risky {
			c.Risky++
		}
	}
	return c, err
}
