package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bradleyfalzon/ghinstallation/v2"
	"github.com/google/go-github/v93/github"

	"github.com/kusshi94/chatops/internal/bot"
	"github.com/kusshi94/chatops/internal/command"
	"github.com/kusshi94/chatops/internal/config"
	"github.com/kusshi94/chatops/internal/listing"
	"github.com/kusshi94/chatops/internal/review"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("exiting", slog.Any("err", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// GitHub App のインストールのトークン（1 時間で切れる）を、必要になるたびに取り直す
	tr, err := ghinstallation.NewKeyFromFile(http.DefaultTransport, cfg.GitHubAppID, cfg.GitHubInstallationID, cfg.GitHubPrivateKeyFile)
	if err != nil {
		return err
	}
	gh, err := github.NewClient(github.WithTransport(tr), github.WithTimeout(30*time.Second))
	if err != nil {
		return err
	}

	// コマンドを足すときは、ここに並べる
	commands := []command.Command{
		review.New(gh, cfg.ReviewRepos, cfg.ReviewLabel, logger),
		listing.NewPR(gh, cfg.ReviewRepos, logger),
		listing.NewIssue(gh, cfg.ReviewRepos, logger),
	}

	b, err := bot.New(bot.Config{
		Token:             cfg.DiscordToken,
		GuildID:           cfg.GuildID,
		AllowedChannelIDs: cfg.AllowedChannelIDs,
		AllowedUserIDs:    cfg.AllowedUserIDs,
	}, commands, logger)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return b.Run(ctx)
}
