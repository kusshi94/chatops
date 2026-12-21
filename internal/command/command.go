// Package command は、bot のコマンドを Discord のライブラリから切り離して書くための型を持つ。
// コマンドはこの型だけを使い、disgo の型は internal/bot の中に閉じ込める。
package command

import "context"

// Command は 1 つのスラッシュコマンドの定義と処理の組。
type Command struct {
	// Name はスラッシュコマンドの名前（先頭の / は付けない）。
	Name        string
	Description string
	// Options はコマンドの引数。Discord の決まりで、Required のものを先に並べる。
	Options []Option
	// Ephemeral が true なら、返事は実行した人にだけ見える。
	Ephemeral bool
	Run       func(ctx context.Context, inv Invocation) (Reply, error)
}

type OptionType int

const (
	OptionString OptionType = iota
	OptionInt
)

// Option はスラッシュコマンドの引数 1 つ。
type Option struct {
	// Name は引数の名前。Discord の決まりで、英小文字・数字・-・_ だけにする。
	Name        string
	Description string
	Type        OptionType
	Required    bool
	// Choices は OptionString のときの選択肢（25 個まで）。空なら自由に入力できる。
	Choices []string
	// MinValue と MaxValue は OptionInt のときの範囲。0 なら決めない。
	MinValue int
	MaxValue int
}

// Invocation は、コマンドを誰がどこで実行したか。
type Invocation struct {
	UserID    string
	ChannelID string
	GuildID   string
	// Strings と Ints は、指定された引数の値。指定されなかった引数は入らない。
	Strings map[string]string
	Ints    map[string]int
}

// String は文字列の引数を返す。指定されていなければ def を返す。
func (inv Invocation) String(name, def string) string {
	if v, ok := inv.Strings[name]; ok {
		return v
	}
	return def
}

// Int は整数の引数を返す。指定されていなければ def を返す。
func (inv Invocation) Int(name string, def int) int {
	if v, ok := inv.Ints[name]; ok {
		return v
	}
	return def
}

// Reply はコマンドの返事。Content は Discord の markdown で書く。
type Reply struct {
	Content string
}
