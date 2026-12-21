// Package config は、環境変数から設定を読む。
// シークレットは ExternalSecret から、それ以外は ConfigMap から環境変数で渡す想定。
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DiscordToken string
	// GuildID は、コマンドを登録して受け付けるギルド。
	GuildID string
	// AllowedChannelIDs と AllowedUserIDs は、コマンドを受け付けるチャンネルとユーザー。
	AllowedChannelIDs []string
	AllowedUserIDs    []string

	GitHubAppID          int64
	GitHubInstallationID int64
	// GitHubPrivateKeyFile は、GitHub App の秘密鍵（PEM）のファイルのパス。
	GitHubPrivateKeyFile string

	// ReviewRepos は、/review、/pr、/issue で見るリポジトリ（owner/repo）。
	ReviewRepos []string
	ReviewLabel string
}

func Load() (*Config, error) {
	var errs []error
	required := func(key string) string {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
		return v
	}
	list := func(key string) []string {
		var out []string
		for _, s := range strings.Split(required(key), ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	int64Of := func(key string) int64 {
		v := required(key)
		if v == "" {
			return 0
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", key, err))
		}
		return n
	}

	c := &Config{
		DiscordToken:         required("DISCORD_TOKEN"),
		GuildID:              required("DISCORD_GUILD_ID"),
		AllowedChannelIDs:    list("DISCORD_ALLOWED_CHANNEL_IDS"),
		AllowedUserIDs:       list("DISCORD_ALLOWED_USER_IDS"),
		GitHubAppID:          int64Of("GITHUB_APP_ID"),
		GitHubInstallationID: int64Of("GITHUB_INSTALLATION_ID"),
		GitHubPrivateKeyFile: required("GITHUB_PRIVATE_KEY_FILE"),
		ReviewRepos:          list("REVIEW_REPOS"),
		ReviewLabel:          os.Getenv("REVIEW_LABEL"),
	}
	if c.ReviewLabel == "" {
		c.ReviewLabel = "Review plz"
	}
	for _, r := range c.ReviewRepos {
		if owner, repo, ok := strings.Cut(r, "/"); !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
			errs = append(errs, fmt.Errorf("REVIEW_REPOS: %q is not owner/repo", r))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return c, nil
}
