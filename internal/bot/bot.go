// Package bot は、command.Command を disgo のスラッシュコマンドとして動かす。
package bot

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"

	"github.com/kusshi94/chatops/internal/command"
)

// discordMaxContent は Discord のメッセージの本文の上限（文字数）。
const discordMaxContent = 2000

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
		defs = append(defs, discord.SlashCommandCreate{
			Name:        c.Name,
			Description: c.Description,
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
		log := logger.With(slog.String("command", c.Name), slog.String("user_id", inv.UserID), slog.String("channel_id", inv.ChannelID))
		log.InfoContext(ctx, "command received")

		reply, err := c.Run(ctx, inv)
		if err != nil {
			log.ErrorContext(ctx, "command failed", slog.Any("err", err))
			reply = command.Reply{Content: "エラーが起きました。ログを確認してください。"}
		}
		content := truncate(reply.Content, discordMaxContent)
		if _, err := e.UpdateInteractionResponse(discord.MessageUpdate{Content: &content}); err != nil {
			return fmt.Errorf("update response: %w", err)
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

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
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
