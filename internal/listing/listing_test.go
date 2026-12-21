package listing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"

	"github.com/kusshi94/chatops/internal/command"
)

func newClient(t *testing.T, mux *http.ServeMux) *github.Client {
	t.Helper()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	gh, err := github.NewClient(github.WithURLs(&base, &base))
	if err != nil {
		t.Fatal(err)
	}
	return gh
}

func TestListPRs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/octo/alpha/pulls", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != "all" || q.Get("sort") != "updated" || q.Get("direction") != "desc" || q.Get("per_page") != "2" {
			t.Errorf("query = %v", q)
		}
		fmt.Fprint(w, `[
			{"number": 3, "title": "merged", "state": "closed", "merged_at": "2026-12-05T00:00:00Z",
			 "html_url": "https://github.com/octo/alpha/pull/3", "user": {"login": "a"}, "updated_at": "2026-12-05T00:00:00Z"},
			{"number": 2, "title": "old", "state": "open", "draft": true,
			 "html_url": "https://github.com/octo/alpha/pull/2", "user": {"login": "b"}, "updated_at": "2026-12-01T00:00:00Z"}
		]`)
	})
	mux.HandleFunc("GET /repos/octo/beta/pulls", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[
			{"number": 7, "title": "newest", "state": "closed",
			 "html_url": "https://github.com/octo/beta/pull/7", "user": {"login": "c"}, "updated_at": "2026-12-10T00:00:00Z"}
		]`)
	})
	mux.HandleFunc("GET /repos/octo/gamma/pulls", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message": "Not Found"}`, http.StatusNotFound)
	})
	gh := newClient(t, mux)

	items, errs := ListPRs(context.Background(), gh, Query{Repos: []string{"octo/alpha", "octo/beta", "octo/gamma"}, State: "all", Limit: 2})
	want := []Item{
		{Repo: "octo/beta", Number: 7, Title: "newest", Author: "c", URL: "https://github.com/octo/beta/pull/7",
			State: "closed", UpdatedAt: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)},
		{Repo: "octo/alpha", Number: 3, Title: "merged", Author: "a", URL: "https://github.com/octo/alpha/pull/3",
			State: "merged", UpdatedAt: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)},
	}
	if len(items) != len(want) {
		t.Fatalf("items = %+v", items)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Errorf("items[%d] = %+v, want %+v", i, items[i], want[i])
		}
	}
	if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), "octo/gamma: ") {
		t.Errorf("errs = %v", errs)
	}
}

func TestListIssues(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/octo/alpha/issues", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != "open" || q.Get("sort") != "updated" || q.Get("direction") != "desc" {
			t.Errorf("query = %v", q)
		}
		switch q.Get("page") {
		case "":
			// 1 ページ目は PR だけ。続きのページを読みに行く
			w.Header().Set("Link", `<`+"http://"+r.Host+`/repos/octo/alpha/issues?page=2>; rel="next"`)
			fmt.Fprint(w, `[{"number": 9, "title": "a PR", "pull_request": {"url": "x"}, "updated_at": "2026-12-09T00:00:00Z"}]`)
		case "2":
			fmt.Fprint(w, `[
				{"number": 8, "title": "issue 8", "state": "open", "html_url": "https://github.com/octo/alpha/issues/8",
				 "user": {"login": "a"}, "updated_at": "2026-12-08T00:00:00Z"},
				{"number": 5, "title": "issue 5", "state": "open", "html_url": "https://github.com/octo/alpha/issues/5",
				 "user": {"login": "a"}, "updated_at": "2026-12-04T00:00:00Z"}
			]`)
		default:
			t.Errorf("page = %q", q.Get("page"))
		}
	})
	mux.HandleFunc("GET /repos/octo/beta/issues", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message": "Resource not accessible by integration"}`)
	})
	gh := newClient(t, mux)

	items, errs := ListIssues(context.Background(), gh, Query{Repos: []string{"octo/alpha", "octo/beta"}, State: "open", Limit: 1})
	if len(items) != 1 || items[0].Number != 8 || items[0].State != "open" {
		t.Errorf("items = %+v", items)
	}
	if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), "octo/beta: ") || !errors.Is(errs[0], errNoIssuesPermission) {
		t.Errorf("errs = %v", errs)
	}
}

func TestMoreURL(t *testing.T) {
	tests := []struct {
		name  string
		kind  Kind
		repos []string
		state string
		want  string
	}{
		{"one repo", KindPR, []string{"octo/alpha"}, "open",
			"https://github.com/octo/alpha/pulls?q=is%3Apr+is%3Aopen+sort%3Aupdated-desc"},
		{"one repo, all issues", KindIssue, []string{"octo/alpha"}, "all",
			"https://github.com/octo/alpha/issues?q=is%3Aissue+sort%3Aupdated-desc"},
		{"repos", KindIssue, []string{"octo/alpha", "octo/beta"}, "closed",
			"https://github.com/search?o=desc&q=is%3Aissue+is%3Aclosed+repo%3Aocto%2Falpha+repo%3Aocto%2Fbeta&s=updated&type=issues"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MoreURL(tt.kind, tt.repos, tt.state); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestFormat(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	t.Run("empty", func(t *testing.T) {
		got := Format(KindIssue, nil, nil, "octo/alpha", "open", "https://example.com/more", now)
		want := "octo/alpha の open な issue はありません。\n[GitHub でもっと見る](<https://example.com/more>)"
		if got != want {
			t.Errorf("got %q", got)
		}
	})

	t.Run("items", func(t *testing.T) {
		items := []Item{
			{Repo: "octo/beta", Number: 3, Title: "fix *bold*", Author: "b_c", URL: "https://example.com/3",
				State: "open", Draft: true, UpdatedAt: now},
			{Repo: "octo/alpha", Number: 9, Title: "done", Author: "a", URL: "https://example.com/9",
				State: "merged", UpdatedAt: now.Add(-50 * time.Hour)},
		}
		got := Format(KindPR, items, []error{errors.New("octo/x: boom")}, "", "all", "https://example.com/more", now)
		want := "すべての PR（更新が新しい順に 2 件）\n" +
			"- [octo/beta#3](<https://example.com/3>) fix \\*bold\\*（b\\_c・今日に更新・draft）\n" +
			"- [octo/alpha#9](<https://example.com/9>) done（a・2 日前に更新・merged）\n" +
			"⚠️ 取得できませんでした：octo/x: boom\n" +
			"[GitHub でもっと見る](<https://example.com/more>)"
		if got != want {
			t.Errorf("got\n%s\nwant\n%s", got, want)
		}
	})
}

func TestQuery(t *testing.T) {
	repos := []string{"octo/alpha", "octo/beta"}

	q, scope, err := query(command.Invocation{}, repos)
	if err != nil || scope != "" || q.State != "open" || q.Limit != DefaultLimit || len(q.Repos) != 2 {
		t.Errorf("defaults: q = %+v, scope = %q, err = %v", q, scope, err)
	}

	q, scope, err = query(command.Invocation{
		Strings: map[string]string{"repo": "octo/beta", "state": "closed"},
		Ints:    map[string]int{"limit": 3},
	}, repos)
	if err != nil || scope != "octo/beta" || q.State != "closed" || q.Limit != 3 || len(q.Repos) != 1 || q.Repos[0] != "octo/beta" {
		t.Errorf("options: q = %+v, scope = %q, err = %v", q, scope, err)
	}

	for _, inv := range []command.Invocation{
		{Strings: map[string]string{"repo": "octo/gamma"}},
		{Strings: map[string]string{"state": "merged"}},
		{Ints: map[string]int{"limit": MaxLimit + 1}},
	} {
		if _, _, err := query(inv, repos); err == nil {
			t.Errorf("%+v: no error", inv)
		}
	}
}
