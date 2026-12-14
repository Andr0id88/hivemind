package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/launch"
)

// DirectoryService supplies the new-terminal picker. Like fd, it searches
// directories recursively and prunes hidden folders. fzf does the matching.
type DirectoryService struct {
	mu   sync.Mutex
	root string
	dirs []string
	at   time.Time
	// projectsRoot is the projects.root setting: where to search when no
	// folder is given. Empty means ~/repo if it exists, otherwise home.
	projectsRoot func() string
}

type DirectoryResults struct {
	Root  string   `json:"root"`
	Dirs  []string `json:"dirs"`
	Total int      `json:"total"`
}

// Home is the user's home folder, so the window can show paths as ~/….
func (s *DirectoryService) Home() (string, error) {
	return os.UserHomeDir()
}

func (s *DirectoryService) Search(root, query string) (DirectoryResults, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return DirectoryResults{}, err
	}
	if strings.TrimSpace(root) == "" && s.projectsRoot != nil {
		root = strings.TrimSpace(s.projectsRoot())
	}
	if root == "" {
		root = filepath.Join(home, "repo")
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			root = home
		}
	}
	root, err = launch.ResolveDir(root, home)
	if err != nil {
		return DirectoryResults{}, err
	}
	root = filepath.Clean(root)
	// WalkDir does not follow a symlink supplied as its root (find does).
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return DirectoryResults{}, err
	}
	fzf, err := exec.LookPath("fzf")
	if err != nil {
		return DirectoryResults{}, errors.New("project search needs fzf on PATH. Install fzf or enter the repository path directly")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dirs, err := s.directories(ctx, root)
	if err != nil {
		return DirectoryResults{}, err
	}
	// No shell interpolation; NUL delimiters preserve spaces and newlines.
	cmd := exec.CommandContext(ctx, fzf, "--read0", "--print0", "--scheme=path", "--filter="+query)
	cmd.Stdin = strings.NewReader(strings.Join(dirs, "\x00") + "\x00")
	// Interactive user defaults (popup, bindings, previews) do not apply to
	// this noninteractive filter. Keep this picker deterministic.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "FZF_DEFAULT_OPTS=") && !strings.HasPrefix(v, "FZF_DEFAULT_OPTS_FILE=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	out, err := cmd.Output()
	var exit *exec.ExitError
	if ctx.Err() != nil {
		return DirectoryResults{}, ctx.Err()
	}
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return DirectoryResults{}, fmt.Errorf("fzf: %w", err)
	}
	result := DirectoryResults{Root: root, Dirs: []string{}}
	if len(out) != 0 {
		result.Dirs = strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	}
	result.Total = len(result.Dirs)
	if len(result.Dirs) > 200 {
		result.Dirs = result.Dirs[:200]
	}
	return result, nil
}

func (s *DirectoryService) directories(ctx context.Context, root string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == root && time.Since(s.at) < 30*time.Second {
		return s.dirs, nil
	}
	var dirs []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == root {
				return err
			}
			return nil
		} // fd also ignores unreadable descendants
		if !entry.IsDir() {
			return nil
		}
		if path != root && strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		dirs = append(dirs, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("could not search directories: %w", err)
	}
	s.root, s.dirs, s.at = root, dirs, time.Now()
	return dirs, nil
}
