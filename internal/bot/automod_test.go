package bot

import "testing"

func TestEvaluateAutomodText(t *testing.T) {
	tests := []struct {
		name        string
		trigger     string
		cfg         automodConfig
		content     string
		mentions    int
		wantTrigger bool
	}{
		{"link triggers", "links", automodConfig{}, "check https://example.com/page", 0, true},
		{"www link triggers", "links", automodConfig{}, "www.example.com", 0, true},
		{"allowed domain is fine", "links", automodConfig{Domains: []string{"example.com"}}, "https://www.example.com/page", 0, false},
		{"subdomain of allowed domain is fine", "links", automodConfig{Domains: []string{"example.com"}}, "https://cdn.example.com/x", 0, false},
		{"lookalike domain is not allowed", "links", automodConfig{Domains: []string{"example.com"}}, "https://notexample.com/x", 0, true},
		{"plain text is fine", "links", automodConfig{}, "no links here", 0, false},
		{"mooted invite triggers", "invites", automodConfig{}, "join https://mooted.app/invite/AbC123 now", 0, true},
		{"discord invite triggers", "invites", automodConfig{}, "discord.gg/abcd", 0, true},
		{"non invite link does not trigger invite rule", "invites", automodConfig{}, "https://mooted.app/communities/1", 0, false},
		{"bad word triggers", "words", automodConfig{Words: []string{"badword"}}, "this is a BADWORD here", 0, true},
		{"bad word needs boundaries", "words", automodConfig{Words: []string{"cat"}}, "concatenate strings", 0, false},
		{"bad phrase triggers", "words", automodConfig{Words: []string{"buy now"}}, "please BUY   NOW today", 0, true},
		{"caps triggers", "caps", automodConfig{Percent: 70, MinLen: 10}, "THIS IS ALL SHOUTING", 0, true},
		{"caps under min length is fine", "caps", automodConfig{Percent: 70, MinLen: 10}, "HELLO", 0, false},
		{"normal sentence is fine", "caps", automodConfig{Percent: 70, MinLen: 10}, "Hello there, this is a normal sentence.", 0, false},
		{"mentions trigger", "mentions", automodConfig{Count: 3}, "hi", 3, true},
		{"few mentions fine", "mentions", automodConfig{Count: 3}, "hi", 2, false},
		{"regex matches", "regex", automodConfig{Pattern: `^[A-Z]{4}$`}, "ABCD", 0, true},
		{"regex no match", "regex", automodConfig{Pattern: `^[A-Z]{4}$`}, "abc", 0, false},
		{"regex case insensitive", "regex", automodConfig{Pattern: `hello`}, "HELLO", 0, true},
		{"regex case sensitive", "regex", automodConfig{Pattern: `hello`, CaseSensitive: true}, "HELLO", 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, detail := evaluateAutomodText(tc.trigger, tc.cfg, tc.content, tc.mentions)
			if got != tc.wantTrigger {
				t.Errorf("got %v (%q), want %v", got, detail, tc.wantTrigger)
			}
		})
	}
}
