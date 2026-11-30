package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Andr0id88/hivemind/internal/issues"
)

func setupIssueDraft(fs *flag.FlagSet) func(*call) error {
	repo := fs.String("repo", ".", "repository directory (a GitHub origin is required)")
	title := fs.String("title", "", "issue title")
	body := fs.String("body-file", "", "Markdown description file; - reads stdin")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if len(c.args) > 0 || *title == "" || *body == "" {
			return usagef("use hive issue draft --title <title> --body-file <file or -> [--repo <directory>]")
		}
		r, err := (issues.Client{}).Resolve(*repo)
		if err != nil {
			return err
		}
		in := os.Stdin
		if *body != "-" {
			in, err = os.Open(*body)
			if err != nil {
				return err
			}
			defer in.Close()
		}
		b, err := io.ReadAll(io.LimitReader(in, 64001))
		if err != nil {
			return err
		}
		d, err := issues.OpenDrafts(c.paths.Data).Save(issues.Draft{Repository: r, Title: *title, Body: string(b)})
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, d)
		}
		fmt.Fprintf(c.out, "Issue draft saved: %s\nReview and publish in Workspace → Issues (refresh with R). Nothing was published to GitHub.\n", d.ID)
		return nil
	}
}
