package tasks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func safeCheckpointPath(name string) bool {
	if !utf8.ValidString(name) || name == "" || !filepath.IsLocal(name) || filepath.Clean(name) != name {
		return false
	}
	for _, p := range strings.Split(name, string(os.PathSeparator)) {
		if strings.EqualFold(p, ".git") {
			return false
		}
	}
	return true
}

var errCheckpointExcluded = errors.New("excluded checkpoint path")

func checkpointRegularPath(root *os.Root, name string) error {
	if !safeCheckpointPath(name) {
		return errors.New("unsafe checkpoint path")
	}
	parts := strings.Split(name, string(os.PathSeparator))
	for i := range parts {
		st, e := root.Lstat(filepath.Join(parts[:i+1]...))
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink %s", errCheckpointExcluded, name)
		}
		if i < len(parts)-1 && !st.IsDir() {
			return fmt.Errorf("%w: non-directory parent %s", errCheckpointExcluded, name)
		}
	}
	return nil
}

func checkpointGit(dir string, input []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=false", "--no-pager", "-C", dir}, args...)...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	if input != nil {
		c.Stdin = bytes.NewReader(input)
	}
	out, e := c.StdoutPipe()
	if e != nil {
		return nil, e
	}
	var stderr limitedCheckOutput
	c.Stderr = &stderr
	if e = c.Start(); e != nil {
		return nil, e
	}
	b, e := io.ReadAll(io.LimitReader(out, checkpointBytes+1))
	if len(b) > checkpointBytes {
		c.Process.Kill()
	}
	wait := c.Wait()
	if e != nil {
		return nil, e
	}
	if len(b) > checkpointBytes {
		return nil, errors.New("checkpoint Git data exceeds 32 MiB")
	}
	if wait != nil {
		return nil, fmt.Errorf("checkpoint Git: %s: %w", stderr.String(), wait)
	}
	return b, nil
}

// One batch avoids starting a Git process for every tracked file. The
// default batch protocol frames even empty and binary blobs by byte count.
// Missing objects are reported on stdout with a successful exit status.
func readIndexBlobs(dir string, ids []string, blobs map[string][]byte) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	data, err := checkpointGit(dir, []byte(strings.Join(ids, "\n")+"\n"), "cat-file", "--batch")
	if err != nil {
		return 0, err
	}
	total := 0
	for _, id := range ids {
		header, body, ok := bytes.Cut(data, []byte{'\n'})
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 3 || fields[0] != id || fields[1] != "blob" {
			return 0, fmt.Errorf("missing or invalid checkpoint blob %s", id)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 || size >= len(body) || body[size] != '\n' {
			return 0, fmt.Errorf("invalid checkpoint blob length for %s", id)
		}
		blobs[id] = body[:size:size]
		total += size
		data = body[size+1:]
	}
	if len(data) != 0 {
		return 0, errors.New("unexpected trailing data in checkpoint blobs")
	}
	return total, nil
}

func captureCheckpoint(t Task) (checkpointState, error) {
	for _, value := range []string{t.Repo, t.Worktree, t.Branch} {
		if !utf8.ValidString(value) {
			return checkpointState{}, errors.New("checkpoint paths must be valid UTF-8")
		}
	}
	v := checkpointState{Repo: t.Repo, Worktree: t.Worktree, Branch: t.Branch, Files: map[string]checkpointFile{}, Blobs: map[string][]byte{}, Excluded: []string{}}
	get := func(args ...string) (string, error) {
		b, e := checkGit(t.Worktree, args...)
		return strings.TrimSpace(string(b)), e
	}
	var e error
	if v.GitDir, e = get("rev-parse", "--absolute-git-dir"); e != nil {
		return v, e
	}
	if !utf8.ValidString(v.GitDir) {
		return v, errors.New("checkpoint Git directory must be valid UTF-8")
	}
	common, e := get("rev-parse", "--path-format=absolute", "--git-common-dir")
	if e != nil {
		return v, e
	}
	expected, e := checkGit(t.Repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if e != nil || common != strings.TrimSpace(string(expected)) {
		return v, errors.New("checkpoint repository identity changed")
	}
	branch, e := get("symbolic-ref", "-q", "HEAD")
	if e != nil || branch != "refs/heads/"+t.Branch {
		return v, errors.New("checkpoint task branch changed")
	}
	if v.Head, e = get("rev-parse", "HEAD"); e != nil {
		return v, e
	}
	for _, name := range []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "BISECT_LOG", "CHERRY_PICK_HEAD", "REVERT_HEAD", "index.lock"} {
		if _, e := os.Lstat(filepath.Join(v.GitDir, name)); e == nil {
			return v, fmt.Errorf("a Git operation is in progress: %s", name)
		} else if !os.IsNotExist(e) {
			return v, e
		}
	}
	split, e := get("rev-parse", "--shared-index-path")
	if e != nil {
		return v, e
	}
	if split != "" {
		return v, errors.New("split indexes are not supported by checkpoints")
	}
	v.Index, e = readCheckpointBytes(filepath.Join(v.GitDir, "index"))
	if e != nil {
		return v, e
	}
	stages, e := checkGit(t.Worktree, "ls-files", "--stage", "-z")
	if e != nil {
		return v, e
	}
	v.IndexEntries = strings.ReplaceAll(string(stages), "\x00", "\n")
	tracked := map[string]bool{}
	total := len(v.Index)
	if total > checkpointBytes {
		return v, errors.New("checkpoint index exceeds 32 MiB")
	}
	var ids []string
	for _, entry := range strings.Split(string(stages), "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[2] != "0" {
			return v, errors.New("conflicted or invalid index cannot be checkpointed")
		}
		if !safeCheckpointPath(name) {
			return v, errors.New("unsafe index path")
		}
		tracked[name] = true
		if fields[0] == "160000" {
			return v, errors.New("submodule indexes are not supported by checkpoints")
		}
		if _, seen := v.Blobs[fields[1]]; !seen {
			v.Blobs[fields[1]] = nil
			ids = append(ids, fields[1])
		}
	}
	blobBytes, e := readIndexBlobs(t.Worktree, ids, v.Blobs)
	if e != nil {
		return v, e
	}
	total += blobBytes
	if total > checkpointBytes {
		return v, errors.New("checkpoint exceeds 32 MiB")
	}
	names, e := checkGit(t.Worktree, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if e != nil {
		return v, e
	}
	ignored, e := checkGit(t.Worktree, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "--no-empty-directory", "-z")
	if e != nil {
		return v, e
	}
	for _, n := range strings.Split(string(ignored), "\x00") {
		if n != "" {
			if !utf8.ValidString(n) {
				return v, errors.New("excluded checkpoint paths must be valid UTF-8")
			}
			v.Excluded = append(v.Excluded, n+" (ignored)")
		}
	}
	if len(v.Excluded) > checkpointFiles {
		return v, errors.New("checkpoint exceeds 2000 excluded entries")
	}
	root, e := os.OpenRoot(t.Worktree)
	if e != nil {
		return v, e
	}
	defer root.Close()
	for _, n := range strings.Split(string(names), "\x00") {
		if n == "" {
			continue
		}
		if _, ok := v.Files[n]; ok {
			continue
		}
		if len(v.Files)+len(v.Excluded) >= checkpointFiles {
			return v, errors.New("checkpoint exceeds 2000 file entries")
		}
		if e := checkpointRegularPath(root, n); e != nil {
			if !errors.Is(e, errCheckpointExcluded) {
				return v, e
			}
			v.Excluded = append(v.Excluded, n+" (symlink or unsupported path)")
			continue
		}
		st, e := root.Lstat(n)
		if os.IsNotExist(e) {
			v.Files[n] = checkpointFile{Missing: true, Tracked: tracked[n]}
			continue
		}
		if e != nil {
			return v, e
		}
		if !st.Mode().IsRegular() {
			v.Excluded = append(v.Excluded, n+" (not an ordinary file)")
			continue
		}
		b, err := readCheckpointFile(root, n, st, int64(checkpointBytes-total))
		if err != nil {
			return v, err
		}
		total += len(b)
		v.Files[n] = checkpointFile{Data: b, Mode: uint32(st.Mode().Perm()), Tracked: tracked[n]}
	}
	sort.Strings(v.Excluded)
	return v, nil
}

// Reuse the checks' anchored, nonblocking read. Reject replacements or
// concurrent edits between the path check and the last byte read.
func readCheckpointFile(root *os.Root, name string, st os.FileInfo, remaining int64) ([]byte, error) {
	if st.Size() > remaining {
		return nil, errors.New("checkpoint exceeds 32 MiB")
	}
	b := bytes.NewBuffer(make([]byte, 0, st.Size()))
	if _, err := hashCheckFile(root, name, st, b, remaining); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
