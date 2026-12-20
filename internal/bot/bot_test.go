package bot

import (
	"testing"

	"github.com/kusshi94/chatops/internal/command"
)

func TestAllowlist(t *testing.T) {
	a := allowlist{guildID: "1", channelIDs: []string{"10", "11"}, userIDs: []string{"100"}}
	tests := []struct {
		name string
		inv  command.Invocation
		want bool
	}{
		{"allowed", command.Invocation{GuildID: "1", ChannelID: "11", UserID: "100"}, true},
		{"other guild", command.Invocation{GuildID: "2", ChannelID: "11", UserID: "100"}, false},
		{"other channel", command.Invocation{GuildID: "1", ChannelID: "12", UserID: "100"}, false},
		{"other user", command.Invocation{GuildID: "1", ChannelID: "10", UserID: "101"}, false},
		{"DM", command.Invocation{UserID: "100"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := a.allowed(tt.inv); got != tt.want {
				t.Errorf("allowed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("あいうえお", 5); got != "あいうえお" {
		t.Errorf("got %q", got)
	}
	if got := truncate("あいうえお", 3); got != "あい…" {
		t.Errorf("got %q", got)
	}
}
