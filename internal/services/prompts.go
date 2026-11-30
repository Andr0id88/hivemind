package services

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/prompts"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/worklist"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// PromptsEvent says the prompts folder changed; the window lists it again.
// No content: see main_server.go.
const PromptsEvent = "prompts:changed"

func init() { application.RegisterEvent[struct{}](PromptsEvent) }

// PromptService is the saved prompts: the files in prompts.dir, and what
// this machine remembers of their use (prefs), which never goes in a file.
type PromptService struct {
	prefs *prefs.Prefs         // v0.7.0 kept last values here; still read
	marks *worklist.Marks      // favourites and each prompt's last values
	ws    *workspace.Workspace // where Open in your editor puts its window
	dir   func() string
	emit  func() // tells the window; nil for the app's event
	mu    sync.Mutex
	stop  context.CancelFunc
}

func NewPromptService(p *prefs.Prefs, marks *worklist.Marks, st *settings.Store, ws *workspace.Workspace) *PromptService {
	return &PromptService{prefs: p, marks: marks, ws: ws, dir: func() string { return prompts.ResolveDir(st.String("prompts.dir")) }}
}

type SavedPromptView struct {
	prompts.Prompt
	Last map[string]string `json:"last"`
	Used string            `json:"used"`
	Fav  bool              `json:"fav"`
}

type SavedPromptList struct {
	Dir     string            `json:"dir"`
	Exists  bool              `json:"exists"`
	Prompts []SavedPromptView `json:"prompts"`
}

func (s *PromptService) folder() prompts.Folder { return prompts.Folder{Dir: s.dir()} }

func (s *PromptService) List() (SavedPromptList, error) {
	f := s.folder()
	l := SavedPromptList{Dir: f.Dir, Prompts: []SavedPromptView{}}
	all, err := f.List()
	if errors.Is(err, prompts.ErrNoFolder) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	l.Exists = true
	kept := s.prefs.All()
	favs := s.marks.Favs(worklist.PromptFavs)
	for _, p := range all {
		v := SavedPromptView{Prompt: p, Last: map[string]string{}, Fav: slices.Contains(favs, p.ID)}
		if values, at := s.marks.Used(p.ID); at != "" {
			v.Used = at
			maps.Copy(v.Last, values)
		} else { // as v0.7.0 kept it
			v.Used = kept["prompt."+p.ID+".used"]
			json.Unmarshal([]byte(kept["prompt."+p.ID+".values"]), &v.Last)
		}
		l.Prompts = append(l.Prompts, v)
	}
	return l, nil
}

func (s *PromptService) Save(p prompts.Prompt, seen prompts.Stamp) (prompts.Prompt, error) {
	return s.folder().Save(p, seen)
}

func (s *PromptService) Delete(id string, seen prompts.Stamp) error {
	return s.folder().Delete(id, seen)
}

func (s *PromptService) CreateFolder() error { return s.folder().Create() }

// OpenFolder shows the folder in the desktop's file manager.
func (s *PromptService) OpenFolder() error {
	return exec.Command("xdg-open", s.dir()).Start()
}

// editor is the user's editor command: $VISUAL, else $EDITOR (either may
// carry arguments), else nvim.
func editor(env func(string) string) string {
	for _, k := range []string{"VISUAL", "EDITOR"} {
		if ed := strings.TrimSpace(env(k)); ed != "" {
			return ed
		}
	}
	return "nvim"
}

// editorCommand is the shell command that edits path.
func editorCommand(env func(string) string, path string) string {
	return editor(env) + " " + shell.QuoteAll(path)
}

// editorName is the editor's program name, for the window's button.
func editorName(env func(string) string) string {
	return filepath.Base(strings.Fields(editor(env))[0])
}

// Editor is the name of the editor Open in your editor runs.
func (s *PromptService) Editor() string { return editorName(os.Getenv) }

// OpenInEditor opens a prompt's file in the user's editor, in a new window
// of the workspace (which the window opens first), and returns its pane.
// The window names the prompt; the path is worked out here, in the folder.
func (s *PromptService) OpenInEditor(id string) (string, error) {
	f := s.folder()
	if _, err := f.Get(id); err != nil {
		return "", err
	}
	if s.ws == nil {
		return "", errors.New("no workspace to open an editor in")
	}
	path := filepath.Join(f.Dir, id+".md")
	return s.ws.RunID(workspace.Place{Where: workspace.Window, Dir: f.Dir, Name: "prompt " + id, Command: editorCommand(os.Getenv, path)})
}

// Used remembers a launch: the values typed, for next time, and when.
func (s *PromptService) Used(id string, values map[string]string) error {
	return s.marks.SetUsed(id, values, time.Now().UTC().Format(time.RFC3339))
}

// Favourite keeps a saved prompt at the top of the picker, or stops.
func (s *PromptService) Favourite(id string, on bool) error {
	if _, err := s.folder().Get(id); err != nil && on {
		return err
	}
	return s.marks.SetFav(worklist.PromptFavs, id, on)
}

// ServiceStartup watches the folder (and follows prompts.dir when it
// changes), telling the window after a burst of writes settles.
func (s *PromptService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.stop = cancel
	s.mu.Unlock()
	go s.watch(ctx)
	return nil
}

func (s *PromptService) ServiceShutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		s.stop()
	}
	return nil
}

func (s *PromptService) announce() {
	if s.emit != nil {
		s.emit()
	} else if app := application.Get(); app != nil {
		app.Event.Emit(PromptsEvent, struct{}{})
	}
}

func (s *PromptService) watch(ctx context.Context) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return
	}
	defer w.Close()
	watched := ""
	recheck := time.NewTicker(3 * time.Second) // the setting or the folder's existence changed
	defer recheck.Stop()
	var settle <-chan time.Time
	arm := func() {
		d := s.dir()
		if d == watched {
			return
		}
		if watched != "" {
			w.Remove(watched)
		}
		if w.Add(d) == nil {
			watched = d
			settle = time.After(0) // a new folder: list it
		} else {
			watched = ""
		}
	}
	arm()
	for {
		select {
		case <-ctx.Done():
			return
		case <-recheck.C:
			arm()
		case _, ok := <-w.Events:
			if !ok {
				return
			}
			settle = time.After(200 * time.Millisecond)
		case <-w.Errors:
		case <-settle:
			settle = nil
			s.announce()
		}
	}
}
