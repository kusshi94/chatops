// Package listing は、リポジトリの PR と issue を最近更新された順に一覧する /pr と /issue コマンド。
// gh pr list と gh issue list の ChatOps 版。数件だけ返し、続きは GitHub の画面へのリンクで見てもらう。
package listing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"

	"github.com/kusshi94/chatops/internal/command"
	"github.com/kusshi94/chatops/internal/format"
)

// Kind は一覧するものの種類。
type Kind int

const (
	KindPR Kind = iota
	KindIssue
)

func (k Kind) String() string {
	if k == KindIssue {
		return "issue"
	}
	return "PR"
}

const (
	// DefaultLimit と MaxLimit は、返す件数の既定値と上限。
	DefaultLimit = 10
	MaxLimit     = 25
	// issueMaxPages は、issue を探して読むページ数の上限。Issues API は PR も返すので、PR の多いリポジトリでは何ページか読む。
	issueMaxPages = 3
)

// States は state の引数で選べる値。先頭が既定値。
var States = []string{"open", "closed", "all"}

// Query は一覧の条件。
type Query struct {
	Repos []string
	State string
	Limit int
}

// Item は一覧の 1 行。
type Item struct {
	Repo   string
	Number int
	Title  string
	Author string
	URL    string
	// State は open、closed、merged（PR だけ）のどれか。
	State     string
	Draft     bool
	UpdatedAt time.Time
}

// ListPRs は、q.Repos のそれぞれで最近更新された PR を q.Limit 件まで取り、まとめて新しい順に q.Limit 件にする。
// 取れなかったリポジトリはエラーとして返し、取れた分は返す。Pull requests: read の権限で呼べる。
func ListPRs(ctx context.Context, gh *github.Client, q Query) ([]Item, []error) {
	var items []Item
	var errs []error
	for _, full := range q.Repos {
		owner, repo, _ := strings.Cut(full, "/")
		pulls, _, err := gh.PullRequests.List(ctx, owner, repo, &github.PullRequestListOptions{
			State:       q.State,
			Sort:        "updated",
			Direction:   "desc",
			ListOptions: github.ListOptions{PerPage: q.Limit},
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", full, err))
			continue
		}
		for _, p := range pulls {
			state := p.GetState()
			if !p.GetMergedAt().IsZero() {
				state = "merged"
			}
			items = append(items, Item{
				Repo:      full,
				Number:    p.GetNumber(),
				Title:     p.GetTitle(),
				Author:    p.GetUser().GetLogin(),
				URL:       p.GetHTMLURL(),
				State:     state,
				Draft:     p.GetDraft(),
				UpdatedAt: p.GetUpdatedAt().Time,
			})
		}
	}
	return newest(items, q.Limit), errs
}

// ListIssues は ListPRs の issue 版。Issues API は PR も返すので、PR を除く。
// GitHub App に Issues: read の権限が要る。
func ListIssues(ctx context.Context, gh *github.Client, q Query) ([]Item, []error) {
	var items []Item
	var errs []error
	for _, full := range q.Repos {
		owner, repo, _ := strings.Cut(full, "/")
		opts := &github.IssueListByRepoOptions{
			State:       q.State,
			Sort:        "updated",
			Direction:   "desc",
			ListOptions: github.ListOptions{PerPage: 100},
		}
		n := 0
		for page := 0; page < issueMaxPages && n < q.Limit; page++ {
			issues, resp, err := gh.Issues.ListByRepo(ctx, owner, repo, opts)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", full, explain(err)))
				break
			}
			for _, i := range issues {
				if i.IsPullRequest() || n >= q.Limit {
					continue
				}
				n++
				items = append(items, Item{
					Repo:      full,
					Number:    i.GetNumber(),
					Title:     i.GetTitle(),
					Author:    i.GetUser().GetLogin(),
					URL:       i.GetHTMLURL(),
					State:     i.GetState(),
					UpdatedAt: i.GetUpdatedAt().Time,
				})
			}
			if resp.NextPage == 0 {
				break
			}
			opts.ListOptions.Page = resp.NextPage
		}
	}
	return newest(items, q.Limit), errs
}

// errNoIssuesPermission は、GitHub App に Issues の権限が無いときの説明。
var errNoIssuesPermission = errors.New("GitHub App に Issues: read の権限が要ります")

// explain は、権限が足りないときのエラーに、何が足りないかを書き足す。
func explain(err error) error {
	var er *github.ErrorResponse
	if errors.As(err, &er) && er.Response != nil && er.Response.StatusCode == 403 &&
		strings.Contains(er.Message, "Resource not accessible by integration") {
		return fmt.Errorf("%w（%w）", err, errNoIssuesPermission)
	}
	return err
}

// newest は items を更新の新しい順に並べ、limit 件にする。
func newest(items []Item, limit int) []Item {
	sort.SliceStable(items, func(i, j int) bool { return items[i].UpdatedAt.After(items[j].UpdatedAt) })
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

// MoreURL は、同じ条件の一覧を GitHub で開く URL。
// リポジトリが 1 つならそのリポジトリの一覧の画面、複数なら検索の画面にする。
func MoreURL(kind Kind, repos []string, state string) string {
	terms := []string{"is:pr"}
	if kind == KindIssue {
		terms = []string{"is:issue"}
	}
	if state != "all" {
		terms = append(terms, "is:"+state)
	}

	if len(repos) == 1 {
		path := "pulls"
		if kind == KindIssue {
			path = "issues"
		}
		terms = append(terms, "sort:updated-desc")
		return fmt.Sprintf("https://github.com/%s/%s?%s", repos[0], path, url.Values{"q": {strings.Join(terms, " ")}}.Encode())
	}

	for _, r := range repos {
		terms = append(terms, "repo:"+r)
	}
	typ := "pullrequests"
	if kind == KindIssue {
		typ = "issues"
	}
	return "https://github.com/search?" + url.Values{
		"q":    {strings.Join(terms, " ")},
		"type": {typ},
		"s":    {"updated"},
		"o":    {"desc"},
	}.Encode()
}

// Format は一覧を返事の本文にする。items は新しい順に並んでいる前提。
// scope は、リポジトリを 1 つに絞ったときのリポジトリ名。絞っていなければ空。
func Format(kind Kind, items []Item, errs []error, scope, state, moreURL string, now time.Time) string {
	subject := subject(kind, scope, state)

	var b strings.Builder
	if len(items) == 0 {
		fmt.Fprintf(&b, "%s はありません。\n", subject)
	} else {
		fmt.Fprintf(&b, "%s（更新が新しい順に %d 件）\n", subject, len(items))
	}
	for _, it := range items {
		b.WriteString(formatLine(it, now))
	}
	for _, err := range errs {
		fmt.Fprintf(&b, "⚠️ 取得できませんでした：%s\n", format.Escape(err.Error()))
	}
	fmt.Fprintf(&b, "[GitHub でもっと見る](<%s>)", moreURL)
	return b.String()
}

// subject は「octo/alpha の open な PR」のような見出し。
func subject(kind Kind, scope, state string) string {
	var s string
	if scope != "" {
		s = format.Escape(scope) + " の"
	}
	if state == "all" {
		s += "すべての "
	} else {
		s += " " + state + " な "
	}
	return strings.TrimLeft(s, " ") + kind.String()
}

func formatLine(it Item, now time.Time) string {
	meta := []string{format.Escape(it.Author), format.Age(it.UpdatedAt, now) + "に更新"}
	if it.State != "open" {
		meta = append(meta, it.State)
	}
	if it.Draft {
		meta = append(meta, "draft")
	}
	// /review と同じく、リンクは記号を含まない repo#number に付け、タイトルはリンクの外に出す
	return fmt.Sprintf("- [%s#%d](<%s>) %s（%s）\n",
		it.Repo, it.Number, it.URL, format.Escape(it.Title), strings.Join(meta, "・"))
}

// NewPR は /pr コマンドを作る。repos は引数の repo で選べるリポジトリ。
func NewPR(gh *github.Client, repos []string, logger *slog.Logger) command.Command {
	return newCommand("pr", KindPR, ListPRs, gh, repos, logger)
}

// NewIssue は /issue コマンドを作る。
func NewIssue(gh *github.Client, repos []string, logger *slog.Logger) command.Command {
	return newCommand("issue", KindIssue, ListIssues, gh, repos, logger)
}

type listFunc func(context.Context, *github.Client, Query) ([]Item, []error)

func newCommand(name string, kind Kind, list listFunc, gh *github.Client, repos []string, logger *slog.Logger) command.Command {
	return command.Command{
		Name:        name,
		Description: fmt.Sprintf("最近更新された %s を一覧する", kind),
		Options: []command.Option{
			{Name: "repo", Description: "リポジトリ（省略するとすべて）", Type: command.OptionString, Choices: repos},
			{Name: "state", Description: "状態（既定は open）", Type: command.OptionString, Choices: States},
			{Name: "limit", Description: fmt.Sprintf("件数（既定は %d）", DefaultLimit), Type: command.OptionInt, MinValue: 1, MaxValue: MaxLimit},
		},
		Run: func(ctx context.Context, inv command.Invocation) (command.Reply, error) {
			q, scope, err := query(inv, repos)
			if err != nil {
				return command.Reply{Content: err.Error()}, nil
			}
			items, errs := list(ctx, gh, q)
			for _, err := range errs {
				logger.WarnContext(ctx, "failed to list", slog.String("kind", kind.String()), slog.Any("err", err))
			}
			return command.Reply{Content: Format(kind, items, errs, scope, q.State, MoreURL(kind, q.Repos, q.State), time.Now())}, nil
		},
	}
}

// query は引数から一覧の条件を作る。Discord が選択肢と範囲で絞っているが、ここでも確かめる。
func query(inv command.Invocation, repos []string) (q Query, scope string, err error) {
	q = Query{Repos: repos, State: inv.String("state", States[0]), Limit: inv.Int("limit", DefaultLimit)}
	if r := inv.String("repo", ""); r != "" {
		if !slices.Contains(repos, r) {
			return q, "", fmt.Errorf("%s は対象のリポジトリではありません。", format.Escape(r))
		}
		q.Repos, scope = []string{r}, r
	}
	if !slices.Contains(States, q.State) {
		return q, "", fmt.Errorf("state は %s のどれかにしてください。", strings.Join(States, "・"))
	}
	if q.Limit < 1 || q.Limit > MaxLimit {
		return q, "", fmt.Errorf("limit は 1 から %d にしてください。", MaxLimit)
	}
	return q, scope, nil
}
