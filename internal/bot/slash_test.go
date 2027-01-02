package bot

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nebuff/mooted-go"
)

// ---------------------------------------------------------------------------
// Helpers

func rawOptions(t *testing.T, opts map[string]any) map[string]any {
	t.Helper()
	if opts == nil {
		return nil
	}
	out := make(map[string]any, len(opts))
	for k, v := range opts {
		out[k] = v
	}
	return out
}

// slash fires an APPLICATION_COMMAND interaction and returns its ID.
// extra can hold subcommand, commandPath and similar interaction fields.
func (e *testEnv) slash(command string, userID int64, options map[string]any, extra map[string]any) string {
	e.t.Helper()
	e.nextInt++
	id := fmt.Sprintf("int_%d", e.nextInt)
	username := fmt.Sprintf("user%d", userID)
	display := fmt.Sprintf("User %d", userID)
	switch userID {
	case 2:
		username, display = "sam", "Sam"
	case 100:
		username, display = "moderator", "moderator"
	}
	data := map[string]any{
		"id": id, "type": "APPLICATION_COMMAND", "communityId": 1, "channelId": 10, "userId": userID,
		"user":   map[string]any{"id": userID, "username": username, "displayName": display, "bot": 0},
		"member": map[string]any{"permissions": []string{}},
		"name":   command,
	}
	if options != nil {
		data["options"] = options
	}
	for k, v := range extra {
		data[k] = v
	}
	e.event("INTERACTION_CREATE", data)
	return id
}

func interactionResponse(t *testing.T, f *fakeMooted, id string) mooted.InteractionResponse {
	t.Helper()
	calls := f.callsMatching("POST", "/interactions/"+id+"/response")
	if len(calls) == 0 {
		t.Fatalf("no interaction response was sent for %s", id)
	}
	var resp mooted.InteractionResponse
	if err := json.Unmarshal([]byte(calls[len(calls)-1].Body), &resp); err != nil {
		t.Fatalf("decode interaction response: %v (body %s)", err, calls[len(calls)-1].Body)
	}
	return resp
}

func subExtra(sub string, path ...string) map[string]any {
	if len(path) == 0 {
		path = []string{"", sub}
	}
	return map[string]any{"subcommand": sub, "commandPath": path}
}

// ---------------------------------------------------------------------------
// Definitions

func TestSlashCommandDefinitions(t *testing.T) {
	e := newTestEnv(t)
	defs := slashCommands()
	if len(defs) == 0 || len(defs) > 100 {
		t.Fatalf("slash command count = %d, want 1..100", len(defs))
	}
	nameRe := regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	seen := map[string]bool{}
	for _, d := range defs {
		if !nameRe.MatchString(d.Name) {
			t.Errorf("slash command name %q is invalid", d.Name)
		}
		if seen[d.Name] {
			t.Errorf("duplicate slash command %q", d.Name)
		}
		seen[d.Name] = true
		if l := len([]rune(d.Description)); l < 1 || l > 100 {
			t.Errorf("%s: description length %d, want 1..100", d.Name, l)
		}
		cmd := e.b.lookupCommand(d.Name)
		if cmd == nil {
			t.Errorf("slash command %q has no text command", d.Name)
			continue
		}
		if _, ok := slashBuilders[d.Name]; !ok {
			t.Errorf("slash command %q has no argument builder", d.Name)
		}
		if d.Permission != "" {
			found := false
			for _, p := range cmd.Permissions {
				if p == d.Permission {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: Mooted permission %q is not one of the command permissions %v", d.Name, d.Permission, cmd.Permissions)
			}
		}
		validateSlashOptions(t, d.Name, d.Options, true)
		if usage := slashUsage(&d); !strings.HasPrefix(usage, "/"+d.Name) {
			t.Errorf("%s: bad slash usage %q", d.Name, usage)
		}
	}
	for name := range slashBuilders {
		if !seen[name] {
			t.Errorf("slash builder %q has no slash command definition", name)
		}
	}
	if names := slashHelpNames(); len(names) != len(defs) {
		t.Errorf("slashHelpNames returned %d names, want %d", len(names), len(defs))
	}
}

func validateSlashOptions(t *testing.T, path string, opts []mooted.CommandOption, top bool) {
	t.Helper()
	if len(opts) > 10 {
		t.Errorf("%s: %d options, max is 10", path, len(opts))
	}
	allowed := map[string]bool{
		"string": true, "integer": true, "number": true, "boolean": true,
		"user": true, "role": true, "channel": true, "mentionable": true,
		"subcommand": true, "subcommand_group": true,
	}
	nameRe := regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	hasSub, hasField, sawOptional := false, false, false
	for _, o := range opts {
		if !allowed[o.Type] {
			t.Errorf("%s.%s: invalid option type %q", path, o.Name, o.Type)
		}
		if !nameRe.MatchString(o.Name) {
			t.Errorf("%s: invalid option name %q", path, o.Name)
		}
		if l := len([]rune(o.Description)); l < 1 || l > 100 {
			t.Errorf("%s.%s: description length %d, want 1..100", path, o.Name, l)
		}
		if o.Type == "subcommand" || o.Type == "subcommand_group" {
			hasSub = true
		} else {
			hasField = true
		}
		if o.Required {
			if sawOptional {
				t.Errorf("%s.%s: required option after an optional option", path, o.Name)
			}
		} else {
			sawOptional = true
		}
		if o.MinValue != nil && o.MaxValue != nil && *o.MinValue > *o.MaxValue {
			t.Errorf("%s.%s: minValue %v > maxValue %v", path, o.Name, *o.MinValue, *o.MaxValue)
		}
		if len(o.Choices) > 25 {
			t.Errorf("%s.%s: %d choices, max is 25", path, o.Name, len(o.Choices))
		}
		for _, c := range o.Choices {
			if c.Name == "" || c.Value == nil {
				t.Errorf("%s.%s: incomplete choice %+v", path, o.Name, c)
			}
		}
		if len(o.Options) > 0 {
			validateSlashOptions(t, path+"."+o.Name, o.Options, false)
		}
	}
	if hasSub && hasField {
		t.Errorf("%s mixes subcommands with ordinary options", path)
	}
	if hasSub && !top {
		t.Errorf("%s: subcommands cannot be nested in a subcommand", path)
	}
}

// ---------------------------------------------------------------------------
// Option translation

func TestSlashArgumentBuilders(t *testing.T) {
	tests := []struct {
		name     string
		command  string
		sub      string
		path     []string
		opts     map[string]any
		wantArgs []string
		wantRest string
		wantErr  bool
	}{
		{name: "help all", command: "help"},
		{name: "help one", command: "help", opts: map[string]any{"command": "/ban"}, wantArgs: []string{"ban"}},
		{name: "ban full", command: "ban", opts: map[string]any{"user": 2, "duration": "1h", "reason": "spam links", "delete_days": 1},
			wantArgs: []string{"<@2>", "1h", "-ddays", "1", "spam links"}},
		{name: "ban minimal string id", command: "ban", opts: map[string]any{"user": "2"}, wantArgs: []string{"<@2>"}},
		{name: "ban public id passthrough", command: "ban", opts: map[string]any{"user": "104857600002"}, wantArgs: []string{"<@104857600002>"}},
		{name: "ban missing user", command: "ban", wantErr: true},
		{name: "ban delete days too big", command: "ban", opts: map[string]any{"user": 2, "delete_days": 9}, wantErr: true},
		{name: "unban", command: "unban", opts: map[string]any{"user": 2, "reason": "sorry"}, wantArgs: []string{"<@2>", "sorry"}},
		{name: "kick", command: "kick", opts: map[string]any{"user": 2, "reason": "bye"}, wantArgs: []string{"<@2>", "bye"}},
		{name: "mute", command: "mute", opts: map[string]any{"user": 2, "duration": "15m", "reason": "spamming"}, wantArgs: []string{"<@2>", "15m", "spamming"}},
		{name: "unmute", command: "unmute", opts: map[string]any{"user": 2, "reason": "calm"}, wantArgs: []string{"<@2>", "calm"}},
		{name: "warn", command: "warn", opts: map[string]any{"user": 2, "reason": "being rude"}, wantArgs: []string{"<@2>", "being rude"}},
		{name: "warn missing reason", command: "warn", opts: map[string]any{"user": 2}, wantErr: true},
		{name: "warnings", command: "warnings", opts: map[string]any{"user": 2}, wantArgs: []string{"<@2>"}},
		{name: "delwarn", command: "delwarn", opts: map[string]any{"id": 4, "reason": "old"}, wantArgs: []string{"4", "old"}},
		{name: "delwarn bad id", command: "delwarn", opts: map[string]any{"id": 0}, wantErr: true},
		{name: "note", command: "note", opts: map[string]any{"user": 2, "text": "likes spam"}, wantArgs: []string{"<@2>", "likes spam"}},
		{name: "notes", command: "notes", opts: map[string]any{"user": 2}, wantArgs: []string{"<@2>"}},
		{name: "delnote", command: "delnote", opts: map[string]any{"id": 7}, wantArgs: []string{"7"}},
		{name: "clean minimal", command: "clean", opts: map[string]any{"count": 5}, wantArgs: []string{"5"}},
		{name: "clean all filters", command: "clean", opts: map[string]any{
			"count": 2, "user": 2, "regex": "spam", "ignore_case": true, "invert": true,
			"max_age": "1h", "min_age": "10m", "keep_pinned": true, "only_bots": true, "only_attachments": true,
		}, wantArgs: []string{"2", "<@2>", "-r", "spam", "-i", "-im", "-ma", "1h", "-minage", "10m", "-nopin", "-bots", "-a"}},
		{name: "clean count out of range", command: "clean", opts: map[string]any{"count": 101}, wantErr: true},
		{name: "modlog none", command: "modlog"},
		{name: "modlog user", command: "modlog", opts: map[string]any{"user": 2}, wantArgs: []string{"<@2>"}},
		{name: "ping", command: "ping"},
		{name: "userinfo none", command: "userinfo"},
		{name: "userinfo user", command: "userinfo", opts: map[string]any{"user": 2}, wantArgs: []string{"<@2>"}},
		{name: "serverinfo", command: "serverinfo"},
		{name: "avatar none", command: "avatar"},
		{name: "avatar user", command: "avatar", opts: map[string]any{"user": 2}, wantArgs: []string{"<@2>"}},
		{name: "role list default", command: "role", wantArgs: []string{"list"}},
		{name: "role list user", command: "role", sub: "list", opts: map[string]any{"user": 2}, wantArgs: []string{"list", "<@2>"}},
		{name: "role add", command: "role", sub: "add", opts: map[string]any{"user": 2, "role": 7}, wantArgs: []string{"add", "<@2>", "<@&7>"}},
		{name: "role remove", command: "role", sub: "remove", opts: map[string]any{"user": 2, "role": 7}, wantArgs: []string{"remove", "<@2>", "<@&7>"}},
		{name: "role add missing role", command: "role", sub: "add", opts: map[string]any{"user": 2}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			build, ok := slashBuilders[tc.command]
			if !ok {
				t.Fatalf("no builder for %q", tc.command)
			}
			in := &mooted.Interaction{Name: tc.command, Subcommand: tc.sub, CommandPath: tc.path, Options: rawOptions(t, tc.opts)}
			args, rest, errMsg := build(in)
			if tc.wantErr {
				if errMsg == "" {
					t.Fatalf("expected an error message, got args %v rest %q", args, rest)
				}
				return
			}
			if errMsg != "" {
				t.Fatalf("unexpected error: %s", errMsg)
			}
			if tc.wantRest != "" {
				if rest != tc.wantRest {
					t.Errorf("rest = %q, want %q", rest, tc.wantRest)
				}
				if len(args) == 0 || args[0] != "add" {
					t.Errorf("args = %v, want first arg \"add\"", args)
				}
				return
			}
			if fmt.Sprint(args) != fmt.Sprint(tc.wantArgs) {
				t.Errorf("args = %v, want %v", args, tc.wantArgs)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// End-to-end interaction flows

func TestSlashHelp(t *testing.T) {
	e := newTestEnv(t)

	id := e.slash("help", 200, nil, nil)
	resp := interactionResponse(t, e.f, id)
	if resp.Type != "reply" {
		t.Errorf("response type = %q, want reply", resp.Type)
	}
	if !resp.Ephemeral {
		t.Errorf("slash replies must be hidden (ephemeral), got ephemeral=%v", resp.Ephemeral)
	}
	if resp.AllowedMentions == nil || len(resp.AllowedMentions.Parse) != 0 {
		t.Errorf("help reply allowed_mentions = %+v, want parse []", resp.AllowedMentions)
	}
	for _, want := range []string{
		"YAGPMB slash commands", "/ban <user> [duration] [delete_days] [reason]",
		"/clean <count>", "/ping", "/serverinfo", "/rep <give|take|leaderboard|log>", "/help [command]",
	} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("/help output missing %q:\n%s", want, resp.Content)
		}
	}
	for _, unwanted := range []string{"prefix `-`", "still work"} {
		if strings.Contains(resp.Content, unwanted) {
			t.Errorf("/help still mentions text prefix commands (%q):\n%s", unwanted, resp.Content)
		}
	}
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Errorf("slash help posted channel messages: %+v", posts)
	}

	id = e.slash("help", 200, map[string]any{"command": "ban"}, nil)
	resp = interactionResponse(t, e.f, id)
	for _, want := range []string{"/ban <user> [duration] [delete_days] [reason]", "**Needs permission:** banMembers", "delete_days"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("/help ban missing %q:\n%s", want, resp.Content)
		}
	}

	// Removed configuration commands have no help page.
	for _, removed := range []string{"automod", "logs", "autorole", "cc", "reactionrole", "voicerole", "feed"} {
		id = e.slash("help", 200, map[string]any{"command": removed}, nil)
		if resp = interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Unknown command") {
			t.Errorf("/help %s = %q, want Unknown command", removed, resp.Content)
		}
	}

	id = e.slash("help", 200, map[string]any{"command": "nope"}, nil)
	if resp = interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Unknown command") {
		t.Errorf("unexpected /help nope reply: %q", resp.Content)
	}
}

func TestNoTextPrefixCommands(t *testing.T) {
	e := newTestEnv(t)
	e.sendMessage(10, 100, "moderator", "-help")
	e.sendMessage(10, 100, "moderator", "-warn <@2> nope")
	e.sendMessage(10, 100, "moderator", "-modlog #mod-log")
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Errorf("text prefix commands still reply: %+v", posts)
	}
	if posts := e.f.callsMatching("POST", "/interactions/"); len(posts) != 0 {
		t.Errorf("text prefix commands were answered as interactions: %+v", posts)
	}
	if warns, _ := e.db.ListWarnings(1, 2); len(warns) != 0 {
		t.Fatalf("text prefix warn still saved a warning: %+v", warns)
	}
	if settings, _ := e.db.GetSettings(1); settings.ModLogChannel != 0 {
		t.Fatalf("text prefix modlog still set a channel: %+v", settings)
	}
}

func TestSlashBanAndPermissions(t *testing.T) {
	e := newTestEnv(t)

	// Regular member: denied, nothing happens.
	id := e.slash("ban", 200, map[string]any{"user": 2, "reason": "nope"}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "permission") {
		t.Errorf("expected permission error, got %q", resp.Content)
	}
	if puts := e.f.callsMatching("PUT", "/communities/1/bans/"); len(puts) != 0 {
		t.Fatalf("unauthorised slash ban called PUT: %+v", puts)
	}

	// Missing required field never reaches the API: the builder answers instead.
	e.f.resetCalls()
	id = e.slash("ban", 100, nil, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Give a member to ban") {
		t.Errorf("unexpected missing-user reply: %q", resp.Content)
	}
	if puts := e.f.callsMatching("PUT", "/communities/1/bans/"); len(puts) != 0 {
		t.Fatalf("ban without user called PUT: %+v", puts)
	}

	// Moderator: timed ban with message cleanup and a reason.
	e.f.resetCalls()
	id = e.slash("ban", 100, map[string]any{"user": 2, "duration": "2h", "reason": "spam raid", "delete_days": 1}, nil)
	puts := e.f.callsMatching("PUT", "/communities/1/bans/2")
	if len(puts) != 1 {
		t.Fatalf("slash ban PUT calls = %d, want 1", len(puts))
	}
	body := decodeMap(t, puts[0])
	if body["reason"] != "spam raid" {
		t.Errorf("ban reason = %v, want %q", body["reason"], "spam raid")
	}
	if body["deleteMessageSeconds"] != float64(86400) {
		t.Errorf("deleteMessageSeconds = %v, want 86400", body["deleteMessageSeconds"])
	}
	resp := interactionResponse(t, e.f, id)
	for _, want := range []string{"Banned", "<@2>", "for 2h", "spam raid"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("ban reply missing %q: %q", want, resp.Content)
		}
	}
	entries, _ := e.db.ListModLog(1, 2, 10)
	if len(entries) != 1 || entries[0].Action != "ban" || entries[0].DurationSeconds != 7200 || entries[0].ModeratorID != 100 {
		t.Fatalf("ban mod log = %+v", entries)
	}
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Errorf("slash ban posted to the channel instead of the interaction: %+v", posts)
	}

	// Unban through slash options.
	e.f.override("GET", "/api/v1/communities/1/bans/2", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"userId": 2, "user": map[string]any{"id": 2, "username": "sam", "displayName": "Sam"}})
	})
	id = e.slash("unban", 100, map[string]any{"user": 2, "reason": "appeal"}, nil)
	if del := e.f.callsMatching("DELETE", "/communities/1/bans/2"); len(del) != 1 {
		t.Fatalf("slash unban DELETE calls = %d, want 1", len(del))
	}
	if resp = interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Unbanned") || !strings.Contains(resp.Content, "appeal") {
		t.Errorf("unexpected unban reply: %q", resp.Content)
	}
}

func TestSlashModerationCommands(t *testing.T) {
	e := newTestEnv(t)

	// Warn, list, delete.
	id := e.slash("warn", 100, map[string]any{"user": 2, "reason": "being rude"}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Warning #1") || !strings.Contains(resp.Content, "being rude") {
		t.Fatalf("unexpected warn reply: %q", resp.Content)
	}
	if warns, _ := e.db.ListWarnings(1, 2); len(warns) != 1 || warns[0].Reason != "being rude" {
		t.Fatalf("warnings = %+v", warns)
	}
	id = e.slash("warnings", 100, map[string]any{"user": 2}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "being rude") || !strings.Contains(resp.Content, "1 total") {
		t.Errorf("unexpected warnings reply: %q", resp.Content)
	}
	id = e.slash("delwarn", 100, map[string]any{"id": 1, "reason": "forgiven"}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Removed warning #1") {
		t.Errorf("unexpected delwarn reply: %q", resp.Content)
	}
	if warns, _ := e.db.ListWarnings(1, 2); len(warns) != 0 {
		t.Fatalf("warnings after delwarn = %+v", warns)
	}

	// Note, list, delete.
	id = e.slash("note", 100, map[string]any{"user": 2, "text": "watch this one"}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Note #1") {
		t.Fatalf("unexpected note reply: %q", resp.Content)
	}
	id = e.slash("notes", 100, map[string]any{"user": 2}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "watch this one") {
		t.Errorf("unexpected notes reply: %q", resp.Content)
	}
	id = e.slash("delnote", 100, map[string]any{"id": 1}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Removed note #1") {
		t.Errorf("unexpected delnote reply: %q", resp.Content)
	}
	if notes, _ := e.db.ListNotes(1, 2); len(notes) != 0 {
		t.Fatalf("notes after delnote = %+v", notes)
	}

	// Mute, unmute, kick.
	before := time.Now()
	id = e.slash("mute", 100, map[string]any{"user": 2, "duration": "15m", "reason": "spamming"}, nil)
	patches := e.f.callsMatching("PATCH", "/communities/1/members/2")
	if len(patches) != 1 {
		t.Fatalf("slash mute PATCH calls = %d, want 1", len(patches))
	}
	body := decodeMap(t, patches[0])
	untilStr, _ := body["timeoutUntil"].(string)
	until, err := time.Parse(time.RFC3339Nano, untilStr)
	if err != nil {
		t.Fatalf("timeoutUntil %q: %v", untilStr, err)
	}
	if d := until.Sub(before); d < 14*time.Minute || d > 16*time.Minute {
		t.Errorf("timeout is %v from now, want about 15m", d)
	}
	if body["reason"] != "spamming" {
		t.Errorf("mute reason = %v", body["reason"])
	}
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Muted") || !strings.Contains(resp.Content, "15m") {
		t.Errorf("unexpected mute reply: %q", resp.Content)
	}
	id = e.slash("unmute", 100, map[string]any{"user": 2}, nil)
	patches = e.f.callsMatching("PATCH", "/communities/1/members/2")
	if len(patches) != 2 {
		t.Fatalf("unmute PATCH calls = %d, want 2 total", len(patches))
	}
	if v, ok := decodeMap(t, patches[1])["timeoutUntil"]; !ok || v != nil {
		t.Errorf("unmute timeoutUntil = %v (present %v), want null", v, ok)
	}
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Unmuted") {
		t.Errorf("unexpected unmute reply: %q", resp.Content)
	}
	id = e.slash("kick", 100, map[string]any{"user": 2, "reason": "bye"}, nil)
	if kicks := e.f.callsMatching("DELETE", "/communities/1/members/2"); len(kicks) != 1 {
		t.Fatalf("slash kick DELETE calls = %d, want 1", len(kicks))
	}
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Kicked") || !strings.Contains(resp.Content, "bye") {
		t.Errorf("unexpected kick reply: %q", resp.Content)
	}
}

func TestRemovedConfigSlashCommands(t *testing.T) {
	e := newTestEnv(t)

	// Whole configuration commands were removed and answer Unknown command.
	for _, name := range []string{"automod", "logs", "autorole", "cc", "reactionrole", "voicerole", "feed"} {
		id := e.slash(name, 100, nil, nil)
		resp := interactionResponse(t, e.f, id)
		if !strings.Contains(resp.Content, "Unknown command") {
			t.Errorf("/%s reply = %q, want Unknown command", name, resp.Content)
		}
	}

	// Removed configuration subcommands are refused by their old commands.
	cases := []struct {
		command string
		sub     string
	}{
		{"ticket", "setup"}, {"ticket", "panel"}, {"ticket", "adminsonly"},
		{"verify", "setup"}, {"verify", "panel"}, {"verify", "disable"},
		{"stats", "list"}, {"stats", "add"}, {"stats", "remove"}, {"stats", "refresh"},
		{"level", "reset"}, {"rep", "settings"},
	}
	for _, tc := range cases {
		id := e.slash(tc.command, 100, nil, subExtra(tc.sub, tc.command, tc.sub))
		resp := interactionResponse(t, e.f, id)
		if !strings.Contains(resp.Content, "Unknown") {
			t.Errorf("/%s %s reply = %q, want Unknown", tc.command, tc.sub, resp.Content)
		}
	}
}

func TestSlashCustomCommandsAndClean(t *testing.T) {
	e := newTestEnv(t)

	// Configuration commands were removed; they answer Unknown command.
	for _, name := range []string{"cc", "automod", "logs", "autorole", "reactionrole", "voicerole", "feed"} {
		id := e.slash(name, 100, nil, nil)
		if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Unknown command") {
			t.Errorf("/%s reply = %q, want Unknown command", name, resp.Content)
		}
	}
	if cmds, _ := e.db.ListCustomCommands(1); len(cmds) != 0 {
		t.Fatalf("removed /cc saved custom commands: %+v", cmds)
	}

	// /modlog only shows the log. The channel is set in /gui and the old
	// channel/off options are gone.
	id := e.slash("modlog", 100, map[string]any{"channel": 11}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "not set") || !strings.Contains(resp.Content, "/gui") {
		t.Fatalf("unexpected /modlog reply with removed channel option: %q", resp.Content)
	}
	if settings, _ := e.db.GetSettings(1); settings.ModLogChannel != 0 {
		t.Fatalf("removed /modlog channel option changed the channel to %d", settings.ModLogChannel)
	}
	id = e.slash("modlog", 100, map[string]any{"off": true}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "not set") {
		t.Errorf("unexpected /modlog off reply: %q", resp.Content)
	}
	if settings, _ := e.db.GetSettings(1); settings.ModLogChannel != 0 {
		t.Fatalf("removed /modlog off option changed the channel to %d", settings.ModLogChannel)
	}

	// /clean count:1 deletes the newest message and answers through the interaction.
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(d).Format("2006-01-02T15:04:05.000Z") }
	e.f.override("GET", "/api/v1/channels/10/messages", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"messages": []any{
			map[string]any{"id": 205, "channelId": 10, "content": "newest", "createdAt": ts(-1 * time.Minute), "author": map[string]any{"id": 2, "username": "sam", "bot": 0}},
			map[string]any{"id": 204, "channelId": 10, "content": "older", "createdAt": ts(-2 * time.Minute), "author": map[string]any{"id": 2, "username": "sam", "bot": 0}},
		}})
	})
	e.f.resetCalls()
	id = e.slash("clean", 100, map[string]any{"count": 1}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Deleted 1 message!") {
		t.Errorf("unexpected /clean reply: %q", resp.Content)
	}
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/205"); len(del) != 1 {
		t.Fatalf("clean single delete calls = %d, want 1", len(del))
	}
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/204"); len(del) != 0 {
		t.Errorf("clean deleted too many messages: %+v", del)
	}
}

func TestSlashIgnoresNonCommandInteractions(t *testing.T) {
	e := newTestEnv(t)

	e.event("INTERACTION_CREATE", map[string]any{
		"id": "int_component", "type": "MESSAGE_COMPONENT", "communityId": 1, "channelId": 10,
		"userId": 100, "customId": "x", "componentType": 2,
	})
	e.event("INTERACTION_CREATE", map[string]any{
		"id": "int_dm", "type": "APPLICATION_COMMAND", "communityId": 0, "channelId": 0,
		"userId": 100, "dm": true, "name": "help",
	})
	e.event("INTERACTION_CREATE", map[string]any{
		"id": "int_bot", "type": "APPLICATION_COMMAND", "communityId": 1, "channelId": 10, "userId": 999,
		"user": map[string]any{"id": 999, "username": "yagpmb", "bot": 1}, "name": "help",
	})
	if posts := e.f.callsMatching("POST", "/interactions/"); len(posts) != 0 {
		t.Fatalf("ignored interactions were answered: %+v", posts)
	}

	// An unknown slash command gets a short reply.
	e.event("INTERACTION_CREATE", map[string]any{
		"id": "int_unknown", "type": "APPLICATION_COMMAND", "communityId": 1, "channelId": 10, "userId": 100,
		"user": map[string]any{"id": 100, "username": "mod", "displayName": "mod", "bot": 0}, "name": "doesnotexist",
	})
	resp := interactionResponse(t, e.f, "int_unknown")
	if !strings.Contains(resp.Content, "Unknown command") {
		t.Errorf("unexpected unknown-command reply: %q", resp.Content)
	}

}
