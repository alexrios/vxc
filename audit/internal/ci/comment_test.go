package ci

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeGitHub struct {
	comments []issueComment
	posts    int
	patches  int
	auth     string
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.auth = r.Header.Get("Authorization")
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(f.comments)
	case http.MethodPost:
		f.posts++
		body, _ := io.ReadAll(r.Body)
		var in map[string]string
		_ = json.Unmarshal(body, &in)
		f.comments = append(f.comments, issueComment{ID: 7, Body: in["body"]})
		_ = json.NewEncoder(w).Encode(f.comments[len(f.comments)-1])
	case http.MethodPatch:
		f.patches++
		body, _ := io.ReadAll(r.Body)
		var in map[string]string
		_ = json.Unmarshal(body, &in)
		for i := range f.comments {
			if strings.HasSuffix(r.URL.Path, "/7") && f.comments[i].ID == 7 {
				f.comments[i].Body = in["body"]
				_ = json.NewEncoder(w).Encode(f.comments[i])
			}
		}
	}
}

func TestUpsertCreatesThenUpdatesOneComment(t *testing.T) {
	gh := &fakeGitHub{comments: []issueComment{{ID: 3, Body: "unrelated"}}}
	srv := httptest.NewServer(gh)
	defer srv.Close()
	c := Commenter{Client: srv.Client(), API: srv.URL, Token: "tok", Repo: "o/r"}
	if id, err := c.Upsert(t.Context(), 12, "first report"); err != nil || id != 7 {
		t.Fatalf("first upsert id=%d err=%v, want a created comment 7", id, err)
	}
	if id, err := c.Upsert(t.Context(), 12, "second report"); err != nil || id != 7 {
		t.Fatalf("second upsert id=%d err=%v, want comment 7 updated", id, err)
	}
	if gh.posts != 1 || gh.patches != 1 || len(gh.comments) != 2 {
		t.Fatalf("posts=%d patches=%d comments=%d, want 1 post, 1 patch and 2 comments", gh.posts, gh.patches, len(gh.comments))
	}
	if want := CommentMarker + "\nsecond report\n"; gh.comments[1].Body != want {
		t.Fatalf("body = %q, want %q", gh.comments[1].Body, want)
	}
	if gh.auth != "Bearer tok" {
		t.Fatalf("authorization = %q", gh.auth)
	}
}

func TestUpsertReportsAPIErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "nope", http.StatusForbidden) }))
	defer srv.Close()
	c := Commenter{Client: srv.Client(), API: srv.URL, Token: "tok", Repo: "o/r"}
	if _, err := c.Upsert(t.Context(), 1, "x"); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v, want the 403 status", err)
	}
}
