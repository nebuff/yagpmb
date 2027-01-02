package bot

import (
	"strings"
	"testing"

	"yagpmb/internal/store"
)

func TestMatchCustomTrigger(t *testing.T) {
	tests := []struct {
		name     string
		cc       store.CustomCommand
		content  string
		matched  bool
		stripped string
	}{
		{"startswith", store.CustomCommand{TriggerType: "startswith", TriggerText: "hello"}, "Hello there friend", true, "there friend"},
		{"startswith no match", store.CustomCommand{TriggerType: "startswith", TriggerText: "hello"}, "say hello", false, ""},
		{"startswith case sensitive", store.CustomCommand{TriggerType: "startswith", TriggerText: "Hello", CaseSensitive: true}, "hello there", false, ""},
		{"contains", store.CustomCommand{TriggerType: "contains", TriggerText: "pizza"}, "I love PIZZA a lot", true, "a lot"},
		{"exact", store.CustomCommand{TriggerType: "exact", TriggerText: "ping"}, "PING", true, ""},
		{"exact extra text no match", store.CustomCommand{TriggerType: "exact", TriggerText: "ping"}, "ping pong", false, ""},
		{"regex", store.CustomCommand{TriggerType: "regex", TriggerText: `!roll \d+`}, "please !roll 42 now", true, "now"},
		{"regex case sensitive", store.CustomCommand{TriggerType: "regex", TriggerText: `ABC`, CaseSensitive: true}, "abc", false, ""},
		{"command", store.CustomCommand{TriggerType: "command", TriggerText: "hello"}, "-hello there", true, "there"},
		{"command exact", store.CustomCommand{TriggerType: "command", TriggerText: "hello"}, "-hello", true, ""},
		{"command no dash", store.CustomCommand{TriggerType: "command", TriggerText: "hello"}, "hello there", false, ""},
		{"command needs boundary", store.CustomCommand{TriggerType: "command", TriggerText: "hello"}, "-hellothere", false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			matched, stripped, _ := matchCustomTrigger(&tc.cc, tc.content)
			if matched != tc.matched {
				t.Fatalf("matched = %v, want %v", matched, tc.matched)
			}
			if matched && stripped != tc.stripped {
				t.Errorf("stripped = %q, want %q", stripped, tc.stripped)
			}
		})
	}
}

func TestRenderTemplate(t *testing.T) {
	data := map[string]any{
		"User":        tmplUser{ID: 5, Username: "sam", DisplayName: "Sam", Mention: "<@5>"},
		"Channel":     tmplChannel{ID: 10, Name: "general", Mention: "<#10>"},
		"Server":      tmplServer{ID: 1, Name: "Test Community"},
		"Guild":       tmplServer{ID: 1, Name: "Test Community"},
		"Message":     tmplMessage{ID: 77, ChannelID: 10, Content: "!say hello world"},
		"Args":        []string{"!say", "hello", "world"},
		"CmdArgs":     []string{"hello", "world"},
		"StrippedMsg": "hello world",
	}

	out, err := renderTemplate("Hi {{.User.Mention}} in {{.Channel.Name}} on {{.Server.Name}}! {{upper (index .CmdArgs 0)}} {{join \"-\" .CmdArgs}} ({{.Message.ID}})", data)
	if err != nil {
		t.Fatalf("renderTemplate error: %v", err)
	}
	want := "Hi <@5> in general on Test Community! HELLO hello-world (77)"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}

	if _, err := parseTemplate("{{.User.Username"); err == nil {
		t.Error("broken template should fail to parse")
	}
	if got, err := renderTemplate("{{.User.Username}}", data); err != nil || got != "sam" {
		t.Errorf("render simple template = %q, %v", got, err)
	}
	if !strings.Contains(mustRender(t, "{{title .Channel.Name}}", data), "General") {
		t.Error("title function failed")
	}
}

func mustRender(t *testing.T, text string, data map[string]any) string {
	t.Helper()
	out, err := renderTemplate(text, data)
	if err != nil {
		t.Fatalf("renderTemplate(%q): %v", text, err)
	}
	return out
}
