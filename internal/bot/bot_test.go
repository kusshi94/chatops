package bot

import (
	"slices"
	"testing"
	"unicode/utf8"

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

func TestSplit(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want []string
	}{
		{"fits", "あい\nう", 5, []string{"あい\nう"}},
		{"split at lines", "あいう\nえお\nかきくけ", 6, []string{"あいう\nえお", "かきくけ"}},
		{"long line", "あいうえおか\nき", 4, []string{"あいうえ", "おか\nき"}},
		{"empty", "", 4, []string{"（空）"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := split(tt.in, tt.max)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			for _, c := range got {
				if n := utf8.RuneCountInString(c); n > tt.max {
					t.Errorf("chunk %q has %d runes", c, n)
				}
			}
		})
	}
}
