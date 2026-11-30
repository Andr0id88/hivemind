package publication

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Andr0id88/hivemind/internal/issues"
)

// Publication never stores credentials from a remote URL. Only GitHub's
// conventional HTTPS/SSH identities are accepted; transport uses canonical HTTPS.
func publicationRemote(raw string) (string, error) {
	if !strings.HasPrefix(raw, "git@github.com:") {
		u, e := url.Parse(raw)
		if e != nil || u.Port() != "" || (u.Scheme == "https" && u.User != nil) || (u.Scheme == "ssh" && (u.User == nil || u.User.String() != "git")) {
			return "", errors.New("unsupported publication destination")
		}
	}
	return issues.Remote(raw)
}

// Push reads objects through a private bare repository. The task's Git config,
// includes, URL rewrites, hooks, SSH command and credential helpers cannot affect
// the explicit destination. Only gh's existing authentication is consulted.
func (g GitHub) push(p Plan) ([]byte, error) {
	r := p.Record
	if p.Remote.PushURL != "https://github.com/"+r.Repository+".git" {
		return nil, errors.New("invalid reviewed publication destination")
	}
	raw, err := g.Client.Command(r.Repo, "", "git", "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return nil, err
	}
	objects := strings.TrimSpace(string(raw))
	if !filepath.IsAbs(objects) || strings.ContainsAny(objects, "\r\n") {
		return nil, errors.New("invalid object database path")
	}
	st, err := os.Stat(objects)
	if err != nil || !st.IsDir() {
		return nil, errors.New("task object database is unavailable")
	}
	raw, err = g.Client.Command(r.Repo, "", "git", "rev-parse", "--show-object-format")
	if err != nil {
		return nil, err
	}
	format := strings.TrimSpace(string(raw))
	if format != "sha1" && format != "sha256" {
		return nil, errors.New("unsupported task object format")
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		return nil, errors.New("gh is unavailable for authenticated push")
	}
	gh, err = filepath.Abs(gh)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "hivemind-publication-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for _, part := range []string{"objects/info", "refs/heads", "hooks"} {
		if err = os.MkdirAll(filepath.Join(dir, part), 0700); err != nil {
			return nil, err
		}
	}
	config := "[core]\n bare = true\n repositoryformatversion = 0\n"
	if format == "sha256" {
		config = "[core]\n bare = true\n repositoryformatversion = 1\n[extensions]\n objectFormat = sha256\n"
	}
	for name, body := range map[string]string{"config": config, "HEAD": "ref: refs/heads/unused\n", "objects/info/alternates": objects + "\n"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			return nil, err
		}
	}
	// Shell quoting is required by Git's credential-helper protocol. The command
	// is an application-resolved executable, never content from the task/config.
	helper := "!'" + strings.ReplaceAll(gh, "'", "'\\''") + "' auth git-credential"
	return g.Client.Command(dir, "", "git", "--git-dir="+dir, "-c", "core.hooksPath="+filepath.Join(dir, "hooks"), "-c", "credential.helper=", "-c", "credential.helper="+helper, "-c", "http.followRedirects=false", "push", "--porcelain", p.Remote.PushURL, r.Head+":refs/heads/"+r.Branch)
}
