// Package command は、bot のコマンドを Discord のライブラリから切り離して書くための型を持つ。
// コマンドはこの型だけを使い、disgo の型は internal/bot の中に閉じ込める。
package command

import "context"

// Command は 1 つのスラッシュコマンドの定義と処理の組。
type Command struct {
	// Name はスラッシュコマンドの名前（先頭の / は付けない）。
	Name        string
	Description string
	// Ephemeral が true なら、返事は実行した人にだけ見える。
	Ephemeral bool
	Run       func(ctx context.Context, inv Invocation) (Reply, error)
}

// Invocation は、コマンドを誰がどこで実行したか。
type Invocation struct {
	UserID    string
	ChannelID string
	GuildID   string
}

// Reply はコマンドの返事。Content は Discord の markdown で書く。
type Reply struct {
	Content string
}
