package tasks

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"os"
	"strings"
)

// PublicationSnapshot reuses check provenance while comparing raw working files
// with committed blobs. It never runs repository clean filters or status hooks.
func (s *Store) PublicationSnapshot(id string) (CheckSnapshot, bool, error) {
	t, err := s.Get(id)
	if err != nil {
		return CheckSnapshot{}, false, err
	}
	if t.State != Active {
		return CheckSnapshot{}, false, errors.New("task is not active")
	}
	before, err := checkSnapshot(t)
	if err != nil {
		return before, false, err
	}
	raw, err := checkGit(t.Worktree, "diff-index", "--cached", "--raw", "--no-ext-diff", before.Head, "--")
	if err != nil {
		return before, false, err
	}
	if len(raw) > 0 {
		return before, true, nil
	}
	raw, err = checkGit(t.Worktree, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return before, false, err
	}
	if len(raw) > 0 {
		return before, true, nil
	}
	raw, err = checkGit(t.Worktree, "ls-tree", "-r", "-z", before.Head)
	if err != nil {
		return before, false, err
	}
	root, err := os.OpenRoot(t.Worktree)
	if err != nil {
		return before, false, err
	}
	defer root.Close()
	var total int64
	for _, entry := range strings.Split(string(raw), "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		parts := strings.Fields(meta)
		if !ok || len(parts) != 3 || parts[1] != "blob" {
			return before, false, errors.New("publication cannot verify this tree entry")
		}
		st, e := root.Lstat(name)
		if os.IsNotExist(e) {
			return before, true, nil
		}
		if e != nil {
			return before, false, e
		}
		var h hash.Hash = sha1.New()
		if len(before.Head) == 64 {
			h = sha256.New()
		}
		if parts[0] == "120000" {
			if st.Mode()&os.ModeSymlink == 0 {
				return before, true, nil
			}
			target, e := root.Readlink(name)
			if e != nil {
				return before, false, e
			}
			fmt.Fprintf(h, "blob %d\x00%s", len(target), target)
		} else {
			if !st.Mode().IsRegular() {
				return before, true, nil
			}
			if (parts[0] == "100755") != (st.Mode()&0111 != 0) {
				return before, true, nil
			}
			fmt.Fprintf(h, "blob %d\x00", st.Size())
			n, e := hashCheckFile(root, name, st, h, (256<<20)-total)
			if e != nil {
				return before, false, e
			}
			total += n
		}
		if hex.EncodeToString(h.Sum(nil)) != parts[2] {
			return before, true, nil
		}
	}
	after, err := checkSnapshot(t)
	if err != nil {
		return before, false, err
	}
	if before != after {
		return before, false, errors.New("task changed while preparing publication; review again")
	}
	return before, false, nil
}
