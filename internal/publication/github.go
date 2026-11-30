package publication

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/issues"
)

// GitHub uses Hivemind's existing gh authentication and injectable transport.
// Browsing/history is local; Observe performs explicit read-only remote checks.
type GitHub struct{ Client issues.Client }

func (g GitHub) observeIdentity(r Record) (issues.Repository, string, error) {
	repo := issues.Repository{Dir: r.Repo, Name: r.Repository}
	raw, err := g.Client.Command(r.Repo, "", "git", "config", "--local", "--get-all", "remote.origin.url")
	if err != nil {
		return repo, "", errors.New("repository origin could not be read")
	}
	urls := strings.Fields(string(raw))
	if len(urls) != 1 {
		return repo, "", errors.New("publication requires exactly one origin URL")
	}
	name, err := publicationRemote(urls[0])
	if err != nil || !strings.EqualFold(name, r.Repository) {
		return repo, "", errors.New("origin does not match the reviewed GitHub repository")
	}
	raw, err = g.Client.Command(r.Repo, "", "git", "config", "--local", "--get-all", "remote.origin.pushurl")
	if err == nil {
		urls = strings.Fields(string(raw))
		if len(urls) != 1 {
			return repo, "", errors.New("publication requires exactly one origin push URL")
		}
		name, err = publicationRemote(urls[0])
		if err != nil || !strings.EqualFold(name, r.Repository) {
			return repo, "", errors.New("origin push destination is unsupported or does not match the task")
		}
	} else {
		// A missing key is exit 1; distinguish unreadable configuration from absence.
		raw, checkErr := g.Client.Command(r.Repo, "", "git", "config", "--local", "--list")
		if checkErr != nil || strings.Contains(string(raw), "remote.origin.pushurl=") {
			return repo, "", errors.New("origin push destination could not be read")
		}
	}

	for _, branch := range []string{r.Branch, r.Base} {
		if _, err = g.Client.Command(r.Repo, "", "git", "check-ref-format", "refs/heads/"+branch); err != nil {
			return repo, "", errors.New("task has an invalid branch or base reference")
		}
	}
	return repo, "https://github.com/" + r.Repository + ".git", nil
}
func (g GitHub) remoteHeads(r Record, _ string) (string, string, error) {
	heads := make([]string, 2)
	for i, branch := range []string{r.Branch, r.Base} {
		raw, err := g.Client.Command(r.Repo, "", "gh", "api", "--hostname", "github.com", "--method", "GET", "repos/"+r.Repository+"/git/ref/heads/"+url.PathEscape(branch))
		if err != nil {
			if strings.Contains(err.Error(), "HTTP 404") {
				continue
			}
			return "", "", err
		}
		var ref struct {
			Ref    string `json:"ref"`
			Object struct {
				SHA  string `json:"sha"`
				Type string `json:"type"`
			} `json:"object"`
		}
		if json.Unmarshal(raw, &ref) != nil || ref.Ref != "refs/heads/"+branch || ref.Object.Type != "commit" || !shaPattern.MatchString(ref.Object.SHA) {
			return "", "", errors.New("remote reference response could not be verified")
		}
		heads[i] = ref.Object.SHA
	}
	return heads[0], heads[1], nil
}
func (g GitHub) contains(r Record, commit, head string) (bool, error) {
	if !shaPattern.MatchString(commit) || !shaPattern.MatchString(head) {
		return false, nil
	}
	if commit == head {
		return true, nil
	}
	raw, err := g.Client.Command(r.Repo, "", "gh", "api", "--hostname", "github.com", "--method", "GET", "repos/"+r.Repository+"/compare/"+url.PathEscape(commit)+"..."+url.PathEscape(head))
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			return false, nil
		}
		return false, err
	}
	var comparison struct {
		Status    string `json:"status"`
		MergeBase struct {
			SHA string `json:"sha"`
		} `json:"merge_base_commit"`
	}
	if err = json.Unmarshal(raw, &comparison); err != nil {
		return false, errors.New("remote ancestry response could not be read")
	}
	switch comparison.Status {
	case "ahead", "identical":
		if comparison.MergeBase.SHA != commit {
			return false, errors.New("remote ancestry proof does not match the task commit")
		}
		return true, nil
	case "behind", "diverged":
		return false, nil
	default:
		return false, errors.New("remote returned an unknown ancestry status")
	}
}
func (g GitHub) Observe(r Record, action Action, marker string) (Observation, error) {
	repo, pushURL, err := g.observeIdentity(r)
	if err != nil {
		return Observation{}, err
	}
	o := Observation{Repository: repo.Name, PushURL: pushURL}
	issue, err := g.Client.Get(repo, r.Issue)
	if err != nil {
		return o, err
	}
	o.IssueState = issue.State
	o.IssueUpdated = issue.UpdatedAt.UTC().Format(time.RFC3339Nano)
	o.HeadSHA, o.BaseSHA, err = g.remoteHeads(r, pushURL)
	if err != nil {
		return o, err
	}
	if action == Push {
		o.Published, err = g.contains(r, r.Head, o.HeadSHA)
		if err != nil {
			return o, err
		}
	}
	if action == CloseIssue {
		taskPresent, e := g.contains(r, r.FinalTaskSHA, o.BaseSHA)
		if e != nil {
			return o, e
		}
		integrationPresent, e := g.contains(r, r.IntegrationSHA, o.BaseSHA)
		if e != nil {
			return o, e
		}
		o.Integrated = taskPresent && integrationPresent
	}
	if action == DraftPR || action == UpdatePR {
		raw, e := g.Client.Command(r.Repo, "", "gh", "api", "--hostname", "github.com", "--method", "GET", "repos/"+r.Repository+"/pulls", "-f", "state=open", "-f", "head="+strings.Split(r.Repository, "/")[0]+":"+r.Branch, "-f", "base="+r.Base, "-f", "per_page=100")
		if e != nil {
			return o, e
		}
		var prs []struct {
			Number  int    `json:"number"`
			Title   string `json:"title"`
			Body    string `json:"body"`
			Updated string `json:"updated_at"`
			Draft   bool   `json:"draft"`
			Head    struct {
				SHA  string `json:"sha"`
				Ref  string `json:"ref"`
				Repo struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
			Base struct {
				Ref string `json:"ref"`
			} `json:"base"`
		}
		if e = json.Unmarshal(raw, &prs); e != nil {
			return o, errors.New("pull request lookup response could not be read")
		}
		if len(prs) > 1 {
			return o, errors.New("multiple pull requests match this task branch; inspect GitHub")
		}
		if len(prs) == 1 {
			pr := prs[0]
			if pr.Number < 1 || pr.Head.Ref != r.Branch || pr.Base.Ref != r.Base || !strings.EqualFold(pr.Head.Repo.FullName, r.Repository) {
				return o, errors.New("pull request identity does not match the reviewed task")
			}
			o.PRURL = fmt.Sprintf("https://github.com/%s/pull/%d", r.Repository, pr.Number)
			o.PRNumber, o.PRTitle, o.PRBody, o.PRUpdated = pr.Number, pr.Title, pr.Body, pr.Updated
			o.PRDraft = pr.Draft
			o.PRHeadSHA = pr.Head.SHA
		}
	}
	if action == Comment {
		raw, e := g.Client.Command(r.Repo, "", "gh", "api", "--hostname", "github.com", "--method", "GET", "--paginate", "--slurp", fmt.Sprintf("repos/%s/issues/%d/comments?per_page=100", r.Repository, r.Issue))
		if e != nil {
			return o, e
		}
		var pages [][]struct {
			ID   int64  `json:"id"`
			Body string `json:"body"`
		}
		if e = json.Unmarshal(raw, &pages); e != nil {
			return o, errors.New("comment status response could not be read")
		}
		for _, page := range pages {
			for _, comment := range page {
				if marker != "" && strings.HasSuffix(strings.TrimSpace(comment.Body), marker) {
					if comment.ID < 1 {
						return o, errors.New("invalid matching comment receipt")
					}
					if o.CommentURL != "" {
						return o, errors.New("multiple comments carry this publication marker; inspect GitHub")
					}
					o.CommentBodyHash = bodyHash(comment.Body)
					o.CommentURL = fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", r.Repository, r.Issue, comment.ID)
				}
			}
		}
	}
	return o, nil
}
func (g GitHub) Execute(p Plan) (Receipt, error) {
	r := p.Record
	switch p.Action {
	case Push:
		// Explicit immutable SHA, never a mutable local branch ref; no force,
		// deletion, implicit upstream configuration or unrelated base push.
		_, err := g.push(p)
		if err != nil {
			return Receipt{}, err
		}
		return Receipt{SHA: r.Head, URL: "https://github.com/" + r.Repository + "/tree/" + url.PathEscape(r.Branch), Detail: "Push acknowledged for the reviewed task commit"}, err
	case DraftPR:
		body, _ := json.Marshal(map[string]any{"title": p.Title, "body": p.Body, "head": r.Branch, "base": r.Base, "draft": true})
		raw, err := g.Client.Command(r.Repo, string(body), "gh", "api", "--hostname", "github.com", "--method", "POST", "repos/"+r.Repository+"/pulls", "--input", "-")
		if err != nil {
			return Receipt{}, err
		}
		var response struct {
			Number int  `json:"number"`
			Draft  bool `json:"draft"`
			Head   struct {
				SHA string `json:"sha"`
				Ref string `json:"ref"`
			} `json:"head"`
			Base struct {
				Ref string `json:"ref"`
			} `json:"base"`
		}
		if err = json.Unmarshal(raw, &response); err != nil || response.Number < 1 || !response.Draft || response.Head.SHA != r.Head || response.Head.Ref != r.Branch || response.Base.Ref != r.Base {
			return Receipt{}, errors.New("draft pull-request receipt could not be confirmed")
		}
		return Receipt{URL: fmt.Sprintf("https://github.com/%s/pull/%d", r.Repository, response.Number), SHA: r.Head, Detail: "Draft pull request created for the reviewed task commit"}, nil
	case UpdatePR:
		// Re-read immediately before PATCH. GitHub does not document a conditional
		// title/body update; this detects observed edits but cannot prevent a write
		// racing between this read and the request. The review discloses that limit.
		current, err := g.Observe(r, UpdatePR, "")
		if err != nil {
			return Receipt{}, err
		}
		if current != p.Remote {
			return Receipt{}, errors.New("pull request changed before text update; inspect GitHub and review again")
		}
		if err = validateAction(UpdatePR, r, current, p.Title, p.Body); err != nil {
			return Receipt{}, err
		}
		body, _ := json.Marshal(map[string]string{"title": p.Title, "body": p.Body})
		raw, err := g.Client.Command(r.Repo, string(body), "gh", "api", "--hostname", "github.com", "--method", "PATCH", fmt.Sprintf("repos/%s/pulls/%d", r.Repository, p.Remote.PRNumber), "--input", "-")
		if err != nil {
			return Receipt{}, err
		}
		var response struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
			Body   string `json:"body"`
			State  string `json:"state"`
			Head   struct {
				SHA  string `json:"sha"`
				Ref  string `json:"ref"`
				Repo struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
			Base struct {
				Ref string `json:"ref"`
			} `json:"base"`
		}
		if json.Unmarshal(raw, &response) != nil || response.Number != p.Remote.PRNumber || response.State != "open" || response.Title != p.Title || response.Body != p.Body || response.Head.SHA != r.Head || response.Head.Ref != r.Branch || !strings.EqualFold(response.Head.Repo.FullName, r.Repository) || response.Base.Ref != r.Base {
			return Receipt{}, errors.New("pull-request text update receipt could not be confirmed")
		}
		return Receipt{URL: p.Remote.PRURL, SHA: r.Head, Detail: "Reviewed pull request title and description updated"}, nil
	case Comment:
		body, _ := json.Marshal(map[string]string{"body": p.Body})
		raw, err := g.Client.Command(r.Repo, string(body), "gh", "api", "--hostname", "github.com", "--method", "POST", fmt.Sprintf("repos/%s/issues/%d/comments", r.Repository, r.Issue), "--input", "-")
		if err != nil {
			return Receipt{}, err
		}
		var response struct {
			ID   int64  `json:"id"`
			Body string `json:"body"`
		}
		if err = json.Unmarshal(raw, &response); err != nil || response.ID < 1 || response.Body != p.Body {
			return Receipt{}, errors.New("comment receipt could not be confirmed")
		}
		return Receipt{URL: fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", r.Repository, r.Issue, response.ID), Detail: "Reviewed comment posted"}, nil
	case CloseIssue:
		body := `{"state":"closed","state_reason":"completed"}`
		raw, err := g.Client.Command(r.Repo, body, "gh", "api", "--hostname", "github.com", "--method", "PATCH", "repos/"+r.Repository+"/issues/"+strconv.Itoa(r.Issue), "--input", "-")
		if err != nil {
			return Receipt{}, err
		}
		var response struct {
			Number int    `json:"number"`
			State  string `json:"state"`
		}
		if err = json.Unmarshal(raw, &response); err != nil || response.Number != r.Issue || response.State != "closed" {
			return Receipt{}, errors.New("issue-close receipt could not be confirmed")
		}
		return Receipt{URL: fmt.Sprintf("https://github.com/%s/issues/%d", r.Repository, r.Issue), SHA: r.IntegrationSHA, Detail: "Issue closed after confirmed remote integration"}, nil
	}
	return Receipt{}, errors.New("unknown publication action")
}
