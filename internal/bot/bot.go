// Package bot は、command.Command を disgo のスラッシュコマンドとして動かす。
package bot

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"

	"github.com/kusshi94/chatops/internal/command"
)

// discordMaxContent は 1 通の本文の長さ（rune 数）。Discord の上限は 2000 文字だが、
// 絵文字などで Discord の数え方と rune 数がずれても超えないように余裕を持たせる。
const discordMaxContent = 1900

// commandTimeout は 1 回のコマンドの処理にかける時間の上限。deferred の返事は 15 分まで編集できる。
const commandTimeout = 2 * time.Minute

type Config struct {
	Token             string
	GuildID           string
	AllowedChannelIDs []string
	AllowedUserIDs    []string
}

type Bot struct {
	client  *bot.Client
	guildID snowflake.ID
	defs    []discord.ApplicationCommandCreate
	logger  *slog.Logger
}

func New(cfg Config, commands []command.Command, logger *slog.Logger) (*Bot, error) {
	guildID, err := snowflake.Parse(cfg.GuildID)
	if err != nil {
		return nil, fmt.Errorf("guild id: %w", err)
	}

	r := handler.New()
	var defs []discord.ApplicationCommandCreate
	for _, c := range commands {
		opts, err := options(c.Options)
		if err != nil {
			return nil, fmt.Errorf("/%s: %w", c.Name, err)
		}
		defs = append(defs, discord.SlashCommandCreate{
			Name:        c.Name,
			Description: c.Description,
			Options:     opts,
		})
		r.Command("/"+c.Name, handle(c, logger))
	}
	r.NotFound(func(e *handler.InteractionEvent) error {
		return e.CreateMessage(discord.MessageCreate{Content: "知らないコマンドです。", Flags: discord.MessageFlagEphemeral})
	})

	a := allowlist{guildID: cfg.GuildID, channelIDs: cfg.AllowedChannelIDs, userIDs: cfg.AllowedUserIDs}
	// 先に許可リストで弾いてから、各コマンドを別の goroutine で動かす
	r.Use(a.middleware(logger))
	r.Use(goroutine)

	client, err := disgo.New(cfg.Token,
		bot.WithLogger(logger),
		// スラッシュコマンドだけを受けるので、intent は要らない
		bot.WithDefaultGateway(),
		bot.WithEventListeners(r),
	)
	if err != nil {
		return nil, err
	}
	return &Bot{client: client, guildID: guildID, defs: defs, logger: logger}, nil
}

// Run はコマンドをギルドに登録して Gateway につなぎ、ctx が終わるまで動く。
func (b *Bot) Run(ctx context.Context) error {
	// ギルド単位で登録すると、すぐに反映される。一覧に無いコマンドは消える
	if err := handler.SyncCommands(b.client, b.defs, []snowflake.ID{b.guildID}); err != nil {
		return fmt.Errorf("sync commands: %w", err)
	}
	if err := b.client.OpenGateway(ctx); err != nil {
		return fmt.Errorf("open gateway: %w", err)
	}
	b.logger.Info("connected to the gateway", slog.Int("commands", len(b.defs)))

	<-ctx.Done()
	closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b.client.Close(closeCtx)
	return nil
}

func handle(c command.Command, logger *slog.Logger) handler.CommandHandler {
	return func(e *handler.CommandEvent) error {
		// Discord は 3 秒以内の応答を求めるので、先に受け付けてから処理する
		if err := e.DeferCreateMessage(c.Ephemeral); err != nil {
			return fmt.Errorf("defer: %w", err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()
		inv := invocation(e)
		inv.Strings, inv.Ints = values(c.Options, e.SlashCommandInteractionData())
		log := logger.With(slog.String("command", c.Name), slog.String("user_id", inv.UserID), slog.String("channel_id", inv.ChannelID))
		log.InfoContext(ctx, "command received")

		reply, err := c.Run(ctx, inv)
		if err != nil {
			log.ErrorContext(ctx, "command failed", slog.Any("err", err))
			reply = command.Reply{Content: "エラーが起きました。ログを確認してください。"}
		}
		// 1 通に収まらない分は、続きのメッセージ（followup）で送る
		noMentions := &discord.AllowedMentions{}
		chunks := split(reply.Content, discordMaxContent)
		if _, err := e.UpdateInteractionResponse(discord.MessageUpdate{Content: &chunks[0], AllowedMentions: noMentions}); err != nil {
			return fmt.Errorf("update response: %w", err)
		}
		var flags discord.MessageFlags
		if c.Ephemeral {
			flags = discord.MessageFlagEphemeral
		}
		for _, chunk := range chunks[1:] {
			if _, err := e.CreateFollowupMessage(discord.MessageCreate{Content: chunk, AllowedMentions: noMentions, Flags: flags}); err != nil {
				return fmt.Errorf("create followup: %w", err)
			}
		}
		return nil
	}
}

func invocation(e interface {
	User() discord.User
	GuildID() *snowflake.ID
	Channel() discord.InteractionChannel
}) command.Invocation {
	inv := command.Invocation{UserID: e.User().ID.String()}
	if g := e.GuildID(); g != nil {
		inv.GuildID = g.String()
	}
	if ch := e.Channel(); ch.MessageChannel != nil {
		inv.ChannelID = ch.ID().String()
	}
	return inv
}

// maxChoices は、1 つの引数に付けられる選択肢の数の上限（Discord の決まり）。
const maxChoices = 25

// options は command.Option を Discord の引数の定義にする。
func options(opts []command.Option) ([]discord.ApplicationCommandOption, error) {
	var out []discord.ApplicationCommandOption
	for _, o := range opts {
		switch o.Type {
		case command.OptionString:
			if len(o.Choices) > maxChoices {
				return nil, fmt.Errorf("option %s has %d choices, more than %d", o.Name, len(o.Choices), maxChoices)
			}
			var choices []discord.ApplicationCommandOptionChoiceString
			for _, ch := range o.Choices {
				choices = append(choices, discord.ApplicationCommandOptionChoiceString{Name: ch, Value: ch})
			}
			out = append(out, discord.ApplicationCommandOptionString{
				Name: o.Name, Description: o.Description, Required: o.Required, Choices: choices,
			})
		case command.OptionInt:
			opt := discord.ApplicationCommandOptionInt{Name: o.Name, Description: o.Description, Required: o.Required}
			if o.MinValue != 0 {
				opt.MinValue = &o.MinValue
			}
			if o.MaxValue != 0 {
				opt.MaxValue = &o.MaxValue
			}
			out = append(out, opt)
		default:
			return nil, fmt.Errorf("option %s has an unknown type %d", o.Name, o.Type)
		}
	}
	return out, nil
}

// values は、定義した引数のうち指定されたものの値を取り出す。
func values(opts []command.Option, data interface {
	OptString(name string) (string, bool)
	OptInt(name string) (int, bool)
}) (map[string]string, map[string]int) {
	strs := map[string]string{}
	ints := map[string]int{}
	for _, o := range opts {
		switch o.Type {
		case command.OptionString:
			if v, ok := data.OptString(o.Name); ok {
				strs[o.Name] = v
			}
		case command.OptionInt:
			if v, ok := data.OptInt(o.Name); ok {
				ints[o.Name] = v
			}
		}
	}
	return strs, ints
}

// split は s を max 文字以下に分ける。なるべく行の切れ目で分け、1 行が max を超えるときだけ行の途中で切る。
func split(s string, max int) []string {
	var chunks []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			chunks = append(chunks, string(cur))
			cur = nil
		}
	}
	for _, line := range strings.Split(s, "\n") {
		r := []rune(line)
		for len(r) > max {
			flush()
			chunks = append(chunks, string(r[:max]))
			r = r[max:]
		}
		switch {
		case len(cur) == 0:
			cur = r
		case len(cur)+1+len(r) <= max:
			cur = append(append(cur, '\n'), r...)
		default:
			flush()
			cur = r
		}
	}
	flush()
	if len(chunks) == 0 {
		chunks = []string{"（空）"}
	}
	return chunks
}

// goroutine は、処理の遅いコマンドが Gateway のイベントの処理を止めないように、各イベントを別の goroutine で動かす。
// middleware.Go と同じだが、エラーをログに出す。
func goroutine(next handler.Handler) handler.Handler {
	return func(e *handler.InteractionEvent) error {
		go func() {
			if err := next(e); err != nil {
				e.Client().Logger.Error("interaction handler failed", slog.Any("err", err))
			}
		}()
		return nil
	}
}

type allowlist struct {
	guildID    string
	channelIDs []string
	userIDs    []string
}

// allowed は、Discord 側の設定に頼らず、bot の中でもギルド・チャンネル・ユーザーを確かめる。
func (a allowlist) allowed(inv command.Invocation) bool {
	return inv.GuildID == a.guildID &&
		slices.Contains(a.channelIDs, inv.ChannelID) &&
		slices.Contains(a.userIDs, inv.UserID)
}

func (a allowlist) middleware(logger *slog.Logger) handler.Middleware {
	return func(next handler.Handler) handler.Handler {
		return func(e *handler.InteractionEvent) error {
			inv := invocation(e)
			if a.allowed(inv) {
				return next(e)
			}
			logger.Warn("rejected an interaction",
				slog.String("user_id", inv.UserID), slog.String("channel_id", inv.ChannelID), slog.String("guild_id", inv.GuildID))
			return e.CreateMessage(discord.MessageCreate{
				Content: "ここでは使えません。",
				Flags:   discord.MessageFlagEphemeral,
			})
		}
	}
}
