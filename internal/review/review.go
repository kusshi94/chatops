// Package review は、レビュー待ちのラベルが付いた open な PR を一覧する /review コマンド。
package review

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"

	"github.com/kusshi94/chatops/internal/command"
)

// maxContent は返事の本文の上限。Discord の上限 2000 文字に、末尾の「ほか N 件」の分の余裕を持たせる。
const maxContent = 1900

type PR struct {
	Repo      string
	Number    int
	Title     string
	Author    string
	URL       string
	Draft     bool
	CreatedAt time.Time
}

// List は、repos（owner/repo）のそれぞれで label が付いた open な PR を集める。
// 取れなかったリポジトリはエラーとして返し、取れた分の PR は返す。
// ラベルで絞れる Issues API は Issues の権限が要るので、Pull requests の権限だけで呼べる Pulls API で open な PR を全部取り、ラベルはここで絞る。
func List(ctx context.Context, gh *github.Client, repos []string, label string) ([]PR, []error) {
	var prs []PR
	var errs []error
	for _, full := range repos {
		owner, repo, _ := strings.Cut(full, "/")
		opts := &github.PullRequestListOptions{
			State:       "open",
			ListOptions: github.ListOptions{PerPage: 100},
		}
		for {
			pulls, resp, err := gh.PullRequests.List(ctx, owner, repo, opts)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", full, err))
				break
			}
			for _, p := range pulls {
				if !hasLabel(p.Labels, label) {
					continue
				}
				prs = append(prs, PR{
					Repo:      full,
					Number:    p.GetNumber(),
					Title:     p.GetTitle(),
					Author:    p.GetUser().GetLogin(),
					URL:       p.GetHTMLURL(),
					Draft:     p.GetDraft(),
					CreatedAt: p.GetCreatedAt().Time,
				})
			}
			if resp.NextPage == 0 {
				break
			}
			opts.ListOptions.Page = resp.NextPage
		}
	}
	return prs, errs
}

// hasLabel は、GitHub と同じく大文字と小文字を区別せずにラベルを探す。
func hasLabel(labels []*github.Label, name string) bool {
	for _, l := range labels {
		if strings.EqualFold(l.GetName(), name) {
			return true
		}
	}
	return false
}

// Format は PR の一覧を返事の本文にする。古い PR から並べ、長すぎるときは「ほか N 件」で切る。
func Format(prs []PR, errs []error, label string, now time.Time) string {
	sort.SliceStable(prs, func(i, j int) bool { return prs[i].CreatedAt.Before(prs[j].CreatedAt) })

	var b strings.Builder
	if len(prs) == 0 {
		fmt.Fprintf(&b, "「%s」の付いた open な PR はありません。", escape(label))
	} else {
		fmt.Fprintf(&b, "「%s」の付いた open な PR（%d 件）\n", escape(label), len(prs))
	}

	var tail strings.Builder
	for _, err := range errs {
		fmt.Fprintf(&tail, "\n⚠️ 取得できませんでした：%s", escape(err.Error()))
	}

	for i, pr := range prs {
		line := formatLine(pr, now)
		if b.Len()+len(line)+tail.Len() > maxContent {
			fmt.Fprintf(&b, "ほか %d 件", len(prs)-i)
			break
		}
		b.WriteString(line)
	}
	return strings.TrimRight(b.String(), "\n") + tail.String()
}

func formatLine(pr PR, now time.Time) string {
	var meta []string
	meta = append(meta, escape(pr.Author))
	meta = append(meta, age(pr.CreatedAt, now))
	if pr.Draft {
		meta = append(meta, "draft")
	}
	// <URL> にすると、Discord がリンクのプレビューを出さない
	return fmt.Sprintf("- %s#%d [%s](<%s>)（%s）\n",
		pr.Repo, pr.Number, escape(pr.Title), pr.URL, strings.Join(meta, "・"))
}

func age(created, now time.Time) string {
	days := int(now.Sub(created).Hours() / 24)
	if days <= 0 {
		return "今日"
	}
	return fmt.Sprintf("%d 日前", days)
}

var mdEscaper = strings.NewReplacer(
	`\`, `\\`, `*`, `\*`, `_`, `\_`, `~`, `\~`, "`", "\\`",
	`|`, `\|`, `[`, `\[`, `]`, `\]`, `<`, `\<`, `>`, `\>`, `@`, "@\u200b",
)

// escape は、GitHub から来た文字列が Discord の markdown やメンションとして解釈されないようにする。
func escape(s string) string { return mdEscaper.Replace(s) }

// New は /review コマンドを作る。
func New(gh *github.Client, repos []string, label string, logger *slog.Logger) command.Command {
	return command.Command{
		Name:        "review",
		Description: fmt.Sprintf("「%s」の付いた open な PR を一覧する", label),
		Run: func(ctx context.Context, _ command.Invocation) (command.Reply, error) {
			prs, errs := List(ctx, gh, repos, label)
			for _, err := range errs {
				logger.WarnContext(ctx, "failed to list pull requests", slog.Any("err", err))
			}
			return command.Reply{Content: Format(prs, errs, label, time.Now())}, nil
		},
	}
}
