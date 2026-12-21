// Package format は、GitHub から取ったものを Discord の返事にするときに、コマンドの間で共通に使う。
package format

import (
	"fmt"
	"strings"
	"time"
)

var mdEscaper = strings.NewReplacer(
	`\`, `\\`, `*`, `\*`, `_`, `\_`, `~`, `\~`, "`", "\\`",
	`|`, `\|`, `[`, `\[`, `]`, `\]`, `<`, `\<`, `>`, `\>`, `@`, "@\u200b",
)

// Escape は、GitHub から来た文字列が Discord の markdown やメンションとして解釈されないようにする。
func Escape(s string) string { return mdEscaper.Replace(s) }

// Age は t が now の何日前かを「今日」「3 日前」の形で返す。
func Age(t, now time.Time) string {
	days := int(now.Sub(t).Hours() / 24)
	if days <= 0 {
		return "今日"
	}
	return fmt.Sprintf("%d 日前", days)
}
