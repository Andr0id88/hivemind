// Package atomicfile replaces a file with a completed sibling in one rename.
package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
)

// WriteConfig keeps an agent config's permissions and any link to a dotfiles
// checkout. Refuse to replace a broken link with a new file.
func WriteConfig(path string, data []byte) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Write(path, data, 0o600)
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		info, err = os.Stat(path)
		if err != nil {
			return err
		}
	}
	return Write(path, data, info.Mode().Perm())
}

// Write replaces path itself, with mode set before the file becomes visible.
// The caller owns creation of the parent directory.
func Write(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hivemind-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Chmod(mode)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
