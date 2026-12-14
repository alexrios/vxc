package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/ci"
)

func runCIComment(args []string, _, stderr io.Writer) int {
	fs := flag.NewFlagSet("ci-comment", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "owner/name of the repository")
	pr := fs.Int("pr", 0, "pull request number")
	file := fs.String("file", "", "markdown report to post")
	api := fs.String("api", "https://api.github.com", "GitHub API base URL")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		token = os.Getenv("GH_TOKEN")
	}
	if *repo == "" || *pr <= 0 || *file == "" || token == "" {
		fmt.Fprintln(stderr, "vxaudit ci-comment: need -repo, -pr, -file and GITHUB_TOKEN")
		return 2
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		return fail(stderr, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := ci.Commenter{Client: http.DefaultClient, API: *api, Token: token, Repo: *repo}
	if _, err := c.Upsert(ctx, *pr, string(data)); err != nil {
		return fail(stderr, err)
	}
	return 0
}
