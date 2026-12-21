package bot

import (
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"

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

func TestOptions(t *testing.T) {
	opts, err := options([]command.Option{
		{Name: "repo", Description: "d", Type: command.OptionString, Choices: []string{"octo/alpha"}},
		{Name: "limit", Description: "d", Type: command.OptionInt, MinValue: 1, MaxValue: 25},
	})
	if err != nil {
		t.Fatal(err)
	}
	s, ok := opts[0].(discord.ApplicationCommandOptionString)
	if !ok || len(s.Choices) != 1 || s.Choices[0].Value != "octo/alpha" {
		t.Errorf("opts[0] = %+v", opts[0])
	}
	i, ok := opts[1].(discord.ApplicationCommandOptionInt)
	if !ok || i.MinValue == nil || *i.MinValue != 1 || i.MaxValue == nil || *i.MaxValue != 25 {
		t.Errorf("opts[1] = %+v", opts[1])
	}

	many := make([]string, maxChoices+1)
	if _, err := options([]command.Option{{Name: "repo", Type: command.OptionString, Choices: many}}); err == nil {
		t.Error("no error for too many choices")
	}
}

type fakeData struct {
	strs map[string]string
	ints map[string]int
}

func (d fakeData) OptString(name string) (string, bool) { v, ok := d.strs[name]; return v, ok }
func (d fakeData) OptInt(name string) (int, bool)       { v, ok := d.ints[name]; return v, ok }

func TestValues(t *testing.T) {
	opts := []command.Option{
		{Name: "repo", Type: command.OptionString},
		{Name: "state", Type: command.OptionString},
		{Name: "limit", Type: command.OptionInt},
	}
	strs, ints := values(opts, fakeData{
		strs: map[string]string{"repo": "octo/alpha", "unknown": "x"},
		ints: map[string]int{"limit": 3},
	})
	if len(strs) != 1 || strs["repo"] != "octo/alpha" {
		t.Errorf("strs = %v", strs)
	}
	if len(ints) != 1 || ints["limit"] != 3 {
		t.Errorf("ints = %v", ints)
	}
}
