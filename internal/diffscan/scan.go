// Package diffscan checks added task lines before local integration. Findings
// contain locations and rule names, never the matched credential or source line.
package diffscan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/sys/unix"
)

const maxDiff = 8 << 20
const maxFiles = 1024
const maxFindings = 200

type rule struct {
	name      string
	pattern   *regexp.Regexp
	privateIP bool
}
type Config struct{ rules []rule }
type Finding struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Rule string `json:"rule"`
}
type Result struct {
	Findings []Finding `json:"findings"`
	Files    int       `json:"files"`
	Lines    int       `json:"lines"`
}

func (r Result) Message() string {
	if len(r.Findings) == 0 {
		return fmt.Sprintf("Scanned %d changed text files and %d added lines; no configured pattern matched.", r.Files, r.Lines)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Merge scan found %d sensitive-data matches. Remove or replace the added values, then run checks again.", len(r.Findings))
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "\n%q:%d (%s)", f.Path, f.Line, f.Rule)
	}
	return b.String()
}

var defaults = map[string]string{
	"private-key":     `-----BEGIN (?:[A-Z0-9]+ )?PRIVATE KEY-----`,
	"github-token":    `\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{30,})\b`,
	"api-key":         `\bsk-(?:proj-|ant-api[0-9]*-)?[A-Za-z0-9_-]{20,}\b`,
	"aws-access-key":  `\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`,
	"internal-host":   `(?i)\b[a-z0-9][a-z0-9.-]*\.(?:internal|local)\b`,
	"assigned-secret": `(?i)\b(?:password|api[_-]?key|access[_-]?token|client[_-]?secret)\s*[:=]\s*["'][^"'\r\n]{12,}["']`,
}
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func Load(path string) (Config, error) {
	cfg := Config{}
	names := make([]string, 0, len(defaults))
	for name := range defaults {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		cfg.rules = append(cfg.rules, rule{name: name, pattern: regexp.MustCompile(defaults[name])})
	}
	cfg.rules = append(cfg.rules, rule{name: "private-ip", pattern: regexp.MustCompile(`\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b|(?i)\bf[cd][0-9a-f]{2}:[0-9a-f:]+`), privateIP: true})
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read merge scan configuration: %w", err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Config{}, err
	}
	if !st.Mode().IsRegular() {
		return Config{}, errors.New("merge scan configuration must be a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return Config{}, err
	}
	if len(b) > 1<<20 {
		return Config{}, errors.New("merge scan configuration exceeds 1 MiB")
	}
	var raw struct {
		Scan struct {
			Patterns map[string]string `toml:"patterns"`
		} `toml:"merge_scan"`
	}
	if err = toml.Unmarshal(b, &raw); err != nil {
		return Config{}, errors.New("merge scan configuration is malformed TOML")
	}
	var tables map[string]any
	if err = toml.Unmarshal(b, &tables); err != nil {
		return Config{}, errors.New("merge scan configuration is malformed TOML")
	}
	if section, ok := tables["merge_scan"].(map[string]any); ok {
		for key := range section {
			if key != "patterns" {
				return Config{}, errors.New("unknown merge_scan setting; supported key: patterns")
			}
		}
	}
	if len(raw.Scan.Patterns) > 32 {
		return Config{}, errors.New("at most 32 additional merge scan patterns are supported")
	}
	names = nil
	for name := range raw.Scan.Patterns {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		pattern := raw.Scan.Patterns[name]
		if !namePattern.MatchString(name) || len(pattern) == 0 || len(pattern) > 2048 {
			return Config{}, errors.New("merge scan patterns require a short rule name and a nonempty pattern up to 2048 bytes")
		}
		if _, exists := defaults[name]; exists || name == "private-ip" {
			return Config{}, fmt.Errorf("merge scan rule %s is built in; choose another name", name)
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return Config{}, fmt.Errorf("invalid merge scan expression for rule %s", name)
		}
		cfg.rules = append(cfg.rules, rule{name: name, pattern: re})
	}
	return cfg, nil
}

var commitID = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
var hunk = regexp.MustCompile(`^@@ -[0-9]+(?:,[0-9]+)? \+([0-9]+)(?:,[0-9]+)? @@`)

type bounded struct {
	buf   bytes.Buffer
	limit int
}

func (b *bounded) Len() int      { return b.buf.Len() }
func (b *bounded) Bytes() []byte { return b.buf.Bytes() }

func (b *bounded) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errors.New("diff read exceeds its limit")
	}
	return b.buf.Write(p)
}
func git(ctx context.Context, dir string, limit int, args ...string) ([]byte, error) {
	base := []string{"--literal-pathspecs", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.attributesFile=/dev/null", "-C", dir}
	cmd := exec.CommandContext(ctx, "git", append(base, args...)...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	out := &bounded{limit: limit}
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("merge scan could not read Git %s (%v); no successful scan was recorded", args[0], err)
	}
	return out.Bytes(), nil
}
func Scan(repo, base, head string, cfg Config) (Result, error) {
	result := Result{Findings: []Finding{}}
	if len(cfg.rules) == 0 {
		return result, errors.New("merge scan rules are unavailable")
	}
	if !commitID.MatchString(base) || !commitID.MatchString(head) {
		return result, errors.New("merge scan requires exact full commit IDs")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for _, id := range []string{base, head} {
		b, err := git(ctx, repo, 256, "rev-parse", "--verify", "--end-of-options", id+"^{commit}")
		if err != nil {
			return result, err
		}
		if strings.TrimSpace(string(b)) != id {
			return result, errors.New("merge scan revision did not resolve to the expected commit")
		}
	}
	names, err := git(ctx, repo, 1<<20, "diff", "--no-ext-diff", "--no-textconv", "--name-only", "-z", "--no-renames", "--diff-filter=ACMTUXB", base, head, "--")
	if err != nil {
		return result, err
	}
	paths := bytes.Split(bytes.TrimSuffix(names, []byte{0}), []byte{0})
	if len(paths) > maxFiles {
		return result, errors.New("merge scan exceeds 1024 changed files; split the task before integrating")
	}
	total := 0
	for _, rawPath := range paths {
		if len(rawPath) == 0 {
			continue
		}
		path := string(rawPath)
		mode, err := git(ctx, repo, 1<<20, "ls-tree", head, "--", path)
		if err != nil {
			return result, err
		}
		if !bytes.HasPrefix(mode, []byte("100644 ")) && !bytes.HasPrefix(mode, []byte("100755 ")) {
			return result, fmt.Errorf("merge scan cannot verify the special file %q; review it separately", path)
		}
		patch, err := git(ctx, repo, maxDiff-total, "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--unified=0", "--no-color", base, head, "--", path)
		if err != nil {
			return result, err
		}
		total += len(patch)
		if bytes.Contains(patch, []byte("\nBinary files ")) || bytes.Contains(patch, []byte("\nGIT binary patch")) {
			return result, fmt.Errorf("merge scan cannot verify binary changes in %q; review them separately", path)
		}
		result.Files++
		line := 0
		inHunk := false
		for _, text := range strings.Split(string(patch), "\n") {
			if m := hunk.FindStringSubmatch(text); m != nil {
				line, _ = strconv.Atoi(m[1])
				inHunk = true
				continue
			}
			if !inHunk || text == "" {
				continue
			}
			if text[0] == '+' {
				result.Lines++
				for _, rule := range cfg.rules {
					matched := false
					if rule.privateIP {
						for _, s := range rule.pattern.FindAllString(text[1:], -1) {
							if ip := net.ParseIP(s); ip != nil && ip.IsPrivate() {
								matched = true
								break
							}
						}
					} else {
						matched = rule.pattern.MatchString(text[1:])
					}
					if matched {
						if len(result.Findings) >= maxFindings {
							return result, errors.New("merge scan exceeds 200 findings; address the reported patterns and scan again")
						}
						result.Findings = append(result.Findings, Finding{Path: path, Line: line, Rule: rule.name})
					}
				}
				line++
			} else if text[0] == ' ' {
				line++
			}
		}
	}
	return result, nil
}
