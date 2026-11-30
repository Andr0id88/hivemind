package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/shell"
)

// execAgent replaces hive with the agent, in its session's directory, so
// the terminal is the agent's from then on. Tests swap it.
var execAgent = execInDir

func execInDir(dir string, argv []string) error {
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return fmt.Errorf("%s is not installed (or not on PATH)", argv[0])
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return syscall.Exec(bin, argv, withPWD(os.Environ(), dir))
}

// withPWD is env with PWD set to dir, as a shell's cd would leave it: a
// program that reads $PWD before getcwd sees where it is.
func withPWD(env []string, dir string) []string {
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		if !strings.HasPrefix(e, "PWD=") {
			out = append(out, e)
		}
	}
	return append(out, "PWD="+dir)
}

// pickable is a session that can be offered: its agent and id are plain
// words (they ride in tab-separated fields and become arguments), and the
// id cannot be read as a flag.
func pickable(agentID, id string) bool {
	if id == "" || strings.HasPrefix(id, "-") {
		return false
	}
	for _, r := range agentID + id {
		if r < 0x21 || r == 0x7f {
			return false
		}
	}
	return true
}

// under is whether project is dir or inside it.
func under(project, dir string) bool {
	if dir == string(filepath.Separator) {
		return strings.HasPrefix(project, dir)
	}
	return project == dir || strings.HasPrefix(project, dir+string(filepath.Separator))
}

// setupPick lists every session through fzf and resumes the one picked.
func setupPick(fs *flag.FlagSet) func(*call) error {
	who := agentFlag(fs)
	repo := fs.String("repo", "", "only sessions in this directory or under it")
	printOnly := fs.Bool("print", false, "print the command that resumes it instead of running it")
	return func(c *call) error {
		if err := checkAgent(*who); err != nil {
			return err
		}
		fzf, err := exec.LookPath("fzf")
		if err != nil {
			return errors.New("hive pick needs fzf, and it is not on PATH (install fzf, or use hive sessions list)")
		}
		dir := ""
		if *repo != "" {
			if dir, err = filepath.Abs(*repo); err != nil {
				return err
			}
			// Agents record the directory as it really is: a link is followed.
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real
			}
		}
		h, err := openScanned(c)
		if err != nil {
			return err
		}
		defer h.Close()
		limit := 1000
		if dir != "" {
			limit = 100000 // filtered below: the newest 1000 may all be elsewhere
		}
		all, err := h.Store.Sessions(*who, limit)
		if err != nil {
			return err
		}
		// index \t agent \t id \t what fzf shows. The pick is read back by its
		// index only, so a row can only ever resume the session it shows;
		// everything shown is printable text on one line.
		type row struct{ agent, id, project string }
		var rows []row
		var in bytes.Buffer
		for _, r := range all {
			if !pickable(r.Agent, r.ID) || dir != "" && !under(r.Project, dir) {
				continue
			}
			if len(rows) == 1000 {
				break
			}
			title := r.Title
			if title == "" {
				title = "(untitled)"
			}
			fmt.Fprintf(&in, "%d\t%s\t%s\t%-7s  %-9s  %-28s  %s\n", len(rows), r.Agent, r.ID, r.Agent, when(r.Last),
				printable(shortDir(r.Project, 28)), printable(oneLine(title, 100)))
			rows = append(rows, row{r.Agent, r.ID, r.Project})
		}
		if len(rows) == 0 {
			return errors.New("no session to pick (hive sessions list)")
		}
		self, err := os.Executable()
		if err != nil {
			self = "hive"
		}
		args := []string{"--delimiter=\t", "--with-nth=4..", "--no-sort", "--layout=reverse", "--height=60%", "--prompt=resume> ",
			// Whatever FZF_DEFAULT_OPTS says, one line comes back, and it is the pick.
			"--no-multi", "--no-print-query", "--no-expect", "--no-read0", "--no-print0",
			"--preview=" + shell.Quote(self) + " sessions show --no-scan -- {2} {3}", "--preview-window=down,50%,wrap"}
		if q := strings.Join(c.args, " "); q != "" {
			args = append(args, "--query="+q)
		}
		cmd := exec.Command(fzf, args...)
		cmd.Stdin, cmd.Stderr = &in, os.Stderr // fzf draws on the terminal itself
		out, err := cmd.Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) && (exit.ExitCode() == 1 || exit.ExitCode() == 130) {
			return nil // nothing matched, or Esc: nothing to do
		}
		if err != nil {
			return fmt.Errorf("fzf: %w", err)
		}
		if strings.TrimSpace(string(out)) == "" {
			return nil
		}
		first, _, _ := strings.Cut(string(out), "\t")
		i, err := strconv.Atoi(first)
		if err != nil || i < 0 || i >= len(rows) {
			return fmt.Errorf("fzf returned a line hive did not give it: %q", out)
		}
		agentID, id, dir := rows[i].agent, rows[i].id, rows[i].project
		r := launch.Resume(agentID, id, dir)
		if len(r.Argv) == 0 {
			return fmt.Errorf("no way to resume a %s session", agentID)
		}
		if *printOnly {
			fmt.Fprintln(c.out, r.Shell())
			return nil
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return fmt.Errorf("the session's directory is gone: %s (hive pick --print shows the command)", dir)
		}
		return execAgent(dir, r.Argv)
	}
}
