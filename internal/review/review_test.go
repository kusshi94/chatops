package review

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
)

func TestList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/kusshi94/ops/issues", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("labels"); got != "Review plz" {
			t.Errorf("labels = %q", got)
		}
		if got := r.URL.Query().Get("state"); got != "open" {
			t.Errorf("state = %q", got)
		}
		fmt.Fprint(w, `[
			{"number": 1, "title": "an issue", "html_url": "https://github.com/kusshi94/ops/issues/1", "user": {"login": "a"}},
			{"number": 2, "title": "a PR", "html_url": "https://github.com/kusshi94/ops/pull/2", "user": {"login": "b"},
			 "draft": true, "created_at": "2026-12-01T00:00:00Z", "pull_request": {"url": "x"}}
		]`)
	})
	mux.HandleFunc("GET /repos/kusshi94/nix/issues", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message": "Not Found"}`, http.StatusNotFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	base := srv.URL + "/"
	gh, err := github.NewClient(github.WithURLs(&base, &base))
	if err != nil {
		t.Fatal(err)
	}

	prs, errs := List(context.Background(), gh, []string{"kusshi94/ops", "kusshi94/nix"}, "Review plz")
	if len(prs) != 1 {
		t.Fatalf("prs = %+v", prs)
	}
	want := PR{Repo: "kusshi94/ops", Number: 2, Title: "a PR", Author: "b", URL: "https://github.com/kusshi94/ops/pull/2",
		Draft: true, CreatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	if prs[0] != want {
		t.Errorf("pr = %+v, want %+v", prs[0], want)
	}
	if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), "kusshi94/nix: ") {
		t.Errorf("errs = %v", errs)
	}
}

func TestFormat(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	t.Run("empty", func(t *testing.T) {
		got := Format(nil, nil, "Review plz", now)
		if got != "「Review plz」の付いた open な PR はありません。" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("sorted and escaped", func(t *testing.T) {
		prs := []PR{
			{Repo: "kusshi94/ops", Number: 9, Title: "new", Author: "a", URL: "https://example.com/9", CreatedAt: now},
			{Repo: "kusshi94/nix", Number: 3, Title: "fix *bold* @everyone", Author: "b_c", URL: "https://example.com/3",
				Draft: true, CreatedAt: now.Add(-50 * time.Hour)},
		}
		got := Format(prs, []error{errors.New("kusshi94/x: boom")}, "Review plz", now)
		want := "「Review plz」の付いた open な PR（2 件）\n" +
			"- kusshi94/nix#3 [fix \\*bold\\* @\u200beveryone](<https://example.com/3>)（b\\_c・2 日前・draft）\n" +
			"- kusshi94/ops#9 [new](<https://example.com/9>)（a・今日）\n" +
			"⚠️ 取得できませんでした：kusshi94/x: boom"
		if got != want {
			t.Errorf("got\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("truncated", func(t *testing.T) {
		var prs []PR
		for i := range 100 {
			prs = append(prs, PR{Repo: "kusshi94/ops", Number: i, Title: strings.Repeat("x", 50), Author: "a",
				URL: "https://example.com", CreatedAt: now.Add(time.Duration(-i) * time.Hour)})
		}
		got := Format(prs, nil, "Review plz", now)
		if len(got) > 2000 {
			t.Errorf("len = %d", len(got))
		}
		if !strings.Contains(got, "ほか ") || !strings.HasSuffix(got, " 件") {
			t.Errorf("no remainder line: %q", got[len(got)-40:])
		}
	})
}
