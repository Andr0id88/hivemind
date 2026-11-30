package tasks

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

func stableCheckFile(before, after os.FileInfo) bool {
	return before != nil && after != nil && os.SameFile(before, after) && before.Mode() == after.Mode() && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

// root anchors ancestor resolution. O_NOFOLLOW closes the final symlink race;
// O_NONBLOCK keeps a replaced FIFO from hanging before we can inspect its type.
func hashCheckFile(root *os.Root, name string, before os.FileInfo, dst io.Writer, remaining int64) (int64, error) {
	if !before.Mode().IsRegular() {
		return 0, fmt.Errorf("cannot verify %s: submodules and special files need their own checks", name)
	}
	if before.Size() > remaining {
		return 0, fmt.Errorf("task files exceed the 256 MiB verification limit")
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !opened.Mode().IsRegular() || !stableCheckFile(before, opened) {
		return 0, fmt.Errorf("%s changed before fingerprinting", name)
	}
	n, err := io.Copy(dst, io.LimitReader(f, remaining+1))
	if err != nil {
		return 0, err
	}
	after, err := f.Stat()
	if err != nil {
		return 0, err
	}
	pathAfter, err := root.Lstat(name)
	if err != nil || n != before.Size() || n > remaining || !stableCheckFile(before, after) || !stableCheckFile(after, pathAfter) {
		return 0, fmt.Errorf("%s changed while fingerprinting", name)
	}
	return n, nil
}
