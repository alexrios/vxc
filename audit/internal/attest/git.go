package attest

import (
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

func stripCredentials(raw string) string {
	if !strings.Contains(raw, "://") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	return u.String()
}

func gitSubject(dir string) (subject, error) {
	commit, err := git(dir, "rev-parse", "HEAD")
	if err != nil {
		return subject{}, err
	}
	status, err := git(dir, "status", "--porcelain")
	if err != nil {
		return subject{}, err
	}
	origin, _ := git(dir, "remote", "get-url", "origin")
	return subject{Repo: stripCredentials(origin), Commit: commit, Dirty: status != ""}, nil
}
