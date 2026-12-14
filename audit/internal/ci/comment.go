package ci

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// CommentMarker opens the body of the one pull request comment vxaudit keeps up to date.
const CommentMarker = "<!-- vxaudit-ci -->"

// Commenter posts or updates the vxaudit comment on a pull request through the GitHub REST API.
type Commenter struct {
	Client *http.Client
	API    string
	Token  string
	Repo   string
}

type issueComment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
}

// Upsert replaces the body of the comment that starts with CommentMarker, or creates it, and returns its id.
func (c Commenter) Upsert(ctx context.Context, pr int, report string) (int64, error) {
	body := CommentMarker + "\n" + strings.TrimSpace(report) + "\n"
	id, err := c.find(ctx, pr)
	if err != nil {
		return 0, err
	}
	payload, _ := json.Marshal(map[string]string{"body": body})
	method, url := http.MethodPost, fmt.Sprintf("%s/repos/%s/issues/%d/comments", c.API, c.Repo, pr)
	if id != 0 {
		method, url = http.MethodPatch, fmt.Sprintf("%s/repos/%s/issues/comments/%d", c.API, c.Repo, id)
	}
	var out issueComment
	if err := c.do(ctx, method, url, payload, &out); err != nil {
		return 0, err
	}
	return out.ID, nil
}

func (c Commenter) find(ctx context.Context, pr int) (int64, error) {
	for page := 1; ; page++ {
		var comments []issueComment
		url := fmt.Sprintf("%s/repos/%s/issues/%d/comments?per_page=100&page=%d", c.API, c.Repo, pr, page)
		if err := c.do(ctx, http.MethodGet, url, nil, &comments); err != nil {
			return 0, err
		}
		for _, cm := range comments {
			if strings.HasPrefix(cm.Body, CommentMarker) {
				return cm.ID, nil
			}
		}
		if len(comments) < 100 {
			return 0, nil
		}
	}
}

func (c Commenter) do(ctx context.Context, method, url string, payload []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("github %s %s: %s", method, resp.Status, strings.TrimSpace(string(data)))
	}
	return json.Unmarshal(data, out)
}
