package bot

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

func giveawayEmbedFieldMap(embed mooted.Embed) map[string]string {
	out := make(map[string]string, len(embed.Fields))
	for _, f := range embed.Fields {
		out[f.Name] = f.Value
	}
	return out
}

func containsInt64(ids []int64, want int64) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func TestGiveawaySlashBuilder(t *testing.T) {
	def := slashDef("giveaway")
	if def == nil {
		t.Fatal("slashDef(giveaway) is nil")
	}
	if def.Permission != "manageMessages" {
		t.Errorf("giveaway permission = %q, want manageMessages", def.Permission)
	}
	wantSubs := map[string]bool{"list": true, "show": true, "create": true, "end": true, "reroll": true, "delete": true, "help": true}
	gotSubs := map[string]bool{}
	for _, o := range def.Options {
		if o.Type == "subcommand" {
			gotSubs[o.Name] = true
		}
	}
	for name := range wantSubs {
		if !gotSubs[name] {
			t.Errorf("giveaway definition is missing subcommand %q", name)
		}
	}

	build := slashBuilders["giveaway"]
	tests := []struct {
		name     string
		sub      string
		opts     map[string]any
		wantArgs []string
		wantErr  bool
	}{
		{name: "default", wantArgs: []string{"list"}},
		{name: "list", sub: "list", wantArgs: []string{"list"}},
		{name: "help", sub: "help", wantArgs: []string{"help"}},
		{name: "create minimal", sub: "create", opts: map[string]any{"prize": "Nitro", "duration": "1h"},
			wantArgs: []string{"create", "Nitro", "1h", "1", "<#10>", "", ""}},
		{name: "create full", sub: "create", opts: map[string]any{
			"prize": "Nitro", "duration": "2h", "winners": 2, "channel": 12, "role": 7, "description": "Great prize",
		}, wantArgs: []string{"create", "Nitro", "2h", "2", "<#12>", "<@&7>", "Great prize"}},
		{name: "create missing duration", sub: "create", opts: map[string]any{"prize": "Nitro"}, wantErr: true},
		{name: "create winners too high", sub: "create", opts: map[string]any{"prize": "Nitro", "duration": "1h", "winners": 21}, wantErr: true},
		{name: "show", sub: "show", opts: map[string]any{"id": 4}, wantArgs: []string{"show", "4"}},
		{name: "end", sub: "end", opts: map[string]any{"id": 4}, wantArgs: []string{"end", "4"}},
		{name: "delete", sub: "delete", opts: map[string]any{"id": 4}, wantArgs: []string{"delete", "4"}},
		{name: "reroll default", sub: "reroll", opts: map[string]any{"id": 3}, wantArgs: []string{"reroll", "3", "1"}},
		{name: "reroll count", sub: "reroll", opts: map[string]any{"id": 3, "winners": 2}, wantArgs: []string{"reroll", "3", "2"}},
		{name: "reroll missing id", sub: "reroll", wantErr: true},
		{name: "show missing id", sub: "show", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := &mooted.Interaction{Name: "giveaway", Subcommand: tc.sub, ChannelID: 10, Options: rawOptions(t, tc.opts)}
			args, _, errMsg := build(in)
			if tc.wantErr {
				if errMsg == "" {
					t.Fatalf("expected an error message, got args %v", args)
				}
				return
			}
			if errMsg != "" {
				t.Fatalf("unexpected error: %s", errMsg)
			}
			if fmt.Sprint(args) != fmt.Sprint(tc.wantArgs) {
				t.Errorf("args = %v, want %v", args, tc.wantArgs)
			}
		})
	}
}

func TestGiveawaySlashAndEntries(t *testing.T) {
	e := newTestEnv(t)

	// A regular member cannot start a giveaway.
	id := e.slash("giveaway", 200, map[string]any{"prize": "Nitro", "duration": "1h"}, subExtra("create", "giveaway", "create"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "permission") {
		t.Fatalf("expected permission error, got %q", resp.Content)
	}

	// Start a giveaway with two winners, a required role and a description.
	id = e.slash("giveaway", 100, map[string]any{
		"prize": "Nitro Classic", "duration": "1h", "winners": 2, "channel": 10, "role": 7, "description": "Good luck!",
	}, subExtra("create", "giveaway", "create"))
	resp := interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Started giveaway `#1`") || !strings.Contains(resp.Content, "<#10>") {
		t.Fatalf("unexpected create reply: %q", resp.Content)
	}
	posts := e.f.callsMatching("POST", "/channels/10/messages")
	if len(posts) != 1 {
		t.Fatalf("giveaway posts = %d, want 1", len(posts))
	}
	sent := decodeSend(t, posts[0])
	validateComponents(t, sent.Components)
	if len(sent.Components) != 1 || len(sent.Components[0].Components) != 1 {
		t.Fatalf("giveaway components = %+v", sent.Components)
	}
	btn := sent.Components[0].Components[0]
	if btn.CustomID != "giveaway:enter:1" || btn.Style != 3 || btn.Label != "Enter giveaway" || btn.Disabled {
		t.Fatalf("enter button = %+v", btn)
	}
	if len(sent.Embeds) != 1 {
		t.Fatalf("giveaway embeds = %+v", sent.Embeds)
	}
	embed := sent.Embeds[0]
	fields := giveawayEmbedFieldMap(embed)
	if embed.Title != "🎉 Nitro Classic" || !strings.Contains(embed.Description, "Good luck!") || !strings.Contains(embed.Description, "Enter giveaway") {
		t.Fatalf("giveaway embed = %+v", embed)
	}
	if fields["Status"] != "Active" || fields["Entries"] != "0" || fields["Winners"] != "2" || !strings.Contains(fields["Required role"], "<@&7>") || !strings.Contains(fields["Required role"], "Member") {
		t.Fatalf("giveaway embed fields = %+v", fields)
	}

	g, err := e.db.GetGiveaway(1, 1)
	if err != nil {
		t.Fatalf("giveaway not saved: %v", err)
	}
	if g.ChannelID != 10 || g.MessageID == 0 || g.Prize != "Nitro Classic" || g.Description != "Good luck!" || g.WinnerCount != 2 || g.RequiredRoleID != 7 || g.HostID != 100 || g.HostName != "moderator" || g.EndsAt <= time.Now().Unix() || g.EndedAt != 0 {
		t.Fatalf("stored giveaway = %+v", g)
	}
	msgID := g.MessageID

	// Bad duration is refused.
	e.f.resetCalls()
	id = e.slash("giveaway", 100, map[string]any{"prize": "X", "duration": "nope"}, subExtra("create", "giveaway", "create"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "valid duration") {
		t.Fatalf("bad duration reply = %q", resp.Content)
	}
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Fatalf("bad duration posted a giveaway: %+v", posts)
	}
	// Winners over 20 are refused by the slash builder.
	id = e.slash("giveaway", 100, map[string]any{"prize": "X", "duration": "1h", "winners": 21}, subExtra("create", "giveaway", "create"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Winners must be") {
		t.Fatalf("bad winners reply = %q", resp.Content)
	}
	// @everyone cannot be a required role.
	id = e.slash("giveaway", 100, map[string]any{"prize": "X", "duration": "1h", "role": 1}, subExtra("create", "giveaway", "create"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "@everyone") {
		t.Fatalf("required @everyone reply = %q", resp.Content)
	}
	if gs, _ := e.db.ListGiveaways(1); len(gs) != 1 {
		t.Fatalf("invalid creates saved giveaways: %+v", gs)
	}

	// A member without the required role cannot enter.
	e.f.resetCalls()
	id = e.component(200, "giveaway:enter:1")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "need the role") || !strings.Contains(resp.Content, "<@&7>") {
		t.Fatalf("entry without role gave: %+v", resp)
	}
	if n, _ := e.db.CountGiveawayEntries(g.ID); n != 0 {
		t.Fatalf("entries after denied click = %d, want 0", n)
	}
	// Entering an unknown giveaway is refused.
	id = e.component(200, "giveaway:enter:99")
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "no longer exists") {
		t.Fatalf("unknown giveaway entry gave: %q", resp.Content)
	}

	// Give test members the required role (the failed check cached member 200, so clear it).
	roleMember := func(uid int64, username, display string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, 200, map[string]any{
				"id": uid, "username": username, "displayName": display, "bot": 0,
				"roleIds": []int64{7}, "permissions": []string{},
			})
		}
	}
	e.f.override("GET", "/api/v1/communities/1/members/200", roleMember(200, "reg", "Reg"))
	e.b.cache.InvalidateMember(1, 200)
	e.f.override("GET", "/api/v1/communities/1/members/2", roleMember(2, "sam", "Sam"))

	// A valid entry saves, confirms and edits the message with the new count.
	e.f.resetCalls()
	id = e.component(200, "giveaway:enter:1")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "entered giveaway `#1`") {
		t.Fatalf("valid entry gave: %+v", resp)
	}
	if n, _ := e.db.CountGiveawayEntries(g.ID); n != 1 {
		t.Fatalf("entries after first click = %d, want 1", n)
	}
	edits := e.f.callsMatching("PATCH", fmt.Sprintf("/channels/10/messages/%d", msgID))
	if len(edits) != 1 {
		t.Fatalf("message edits after entry = %d, want 1", len(edits))
	}
	edited := decodeSend(t, edits[0])
	validateComponents(t, edited.Components)
	if fields := giveawayEmbedFieldMap(edited.Embeds[0]); fields["Entries"] != "1" {
		t.Fatalf("embed entries after first click = %q, want 1", fields["Entries"])
	}
	if edited.Components[0].Components[0].Disabled {
		t.Error("enter button is disabled after an entry while the giveaway is active")
	}

	// The same member cannot enter twice.
	e.f.resetCalls()
	id = e.component(200, "giveaway:enter:1")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "already entered") {
		t.Fatalf("duplicate entry gave: %q", resp.Content)
	}
	if n, _ := e.db.CountGiveawayEntries(g.ID); n != 1 {
		t.Fatalf("entries after duplicate click = %d, want 1", n)
	}
	if edits := e.f.callsMatching("PATCH", fmt.Sprintf("/channels/10/messages/%d", msgID)); len(edits) != 0 {
		t.Fatalf("duplicate entry edited the message: %+v", edits)
	}

	// A second member enters.
	id = e.component(2, "giveaway:enter:1")
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "entered giveaway `#1`") {
		t.Fatalf("second member entry gave: %q", resp.Content)
	}
	if n, _ := e.db.CountGiveawayEntries(g.ID); n != 2 {
		t.Fatalf("entries after second member = %d, want 2", n)
	}

	// List and show.
	id = e.slash("giveaway", 100, nil, subExtra("list", "giveaway", "list"))
	resp = interactionResponse(t, e.f, id)
	for _, want := range []string{"`#1`", "Nitro Classic", "active", "2 entries", "ends"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("list output missing %q:\n%s", want, resp.Content)
		}
	}
	id = e.slash("giveaway", 100, map[string]any{"id": 1}, subExtra("show", "giveaway", "show"))
	resp = interactionResponse(t, e.f, id)
	for _, want := range []string{"Giveaway `#1`", "Nitro Classic", "Entries:** 2", "<@&7>", "Host:** <@100>", "Good luck!"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("show output missing %q:\n%s", want, resp.Content)
		}
	}

	// Reroll before the end is refused.
	id = e.slash("giveaway", 100, map[string]any{"id": 1}, subExtra("reroll", "giveaway", "reroll"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "has not ended yet") {
		t.Fatalf("reroll before end gave: %q", resp.Content)
	}

	// End now: both entrants win because winners = 2.
	e.f.resetCalls()
	id = e.slash("giveaway", 100, map[string]any{"id": 1}, subExtra("end", "giveaway", "end"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Ended giveaway `#1`") || !strings.Contains(resp.Content, "<@2>") || !strings.Contains(resp.Content, "<@200>") {
		t.Fatalf("end reply = %q", resp.Content)
	}
	ended, err := e.db.GetGiveaway(1, 1)
	if err != nil || ended.EndedAt == 0 || len(ended.Winners) != 2 || !containsInt64(ended.Winners, 2) || !containsInt64(ended.Winners, 200) {
		t.Fatalf("ended giveaway = %+v, %v", ended, err)
	}
	edits = e.f.callsMatching("PATCH", fmt.Sprintf("/channels/10/messages/%d", msgID))
	if len(edits) != 1 {
		t.Fatalf("message edits after end = %d, want 1", len(edits))
	}
	edited = decodeSend(t, edits[0])
	validateComponents(t, edited.Components)
	fields = giveawayEmbedFieldMap(edited.Embeds[0])
	if fields["Status"] != "Ended" || !strings.Contains(fields["Winning entries"], "<@2>") || !strings.Contains(fields["Winning entries"], "<@200>") {
		t.Fatalf("ended embed fields = %+v", fields)
	}
	endBtn := edited.Components[0].Components[0]
	if !endBtn.Disabled || endBtn.Label != "Giveaway ended" {
		t.Fatalf("ended button = %+v", endBtn)
	}
	announcements := e.f.callsMatching("POST", "/channels/10/messages")
	if len(announcements) != 1 {
		t.Fatalf("winner announcements = %d, want 1", len(announcements))
	}
	announcement := decodeSend(t, announcements[0])
	if !strings.Contains(announcement.Content, "Congratulations") || !strings.Contains(announcement.Content, "<@2>") || !strings.Contains(announcement.Content, "<@200>") || !strings.Contains(announcement.Content, "Nitro Classic") {
		t.Fatalf("announcement = %+v", announcement)
	}
	if announcement.AllowedMentions == nil || len(announcement.AllowedMentions.Parse) != 0 || len(announcement.AllowedMentions.Users) != 2 {
		t.Fatalf("announcement allowed mentions = %+v", announcement.AllowedMentions)
	}

	// The button no longer accepts entries, and the giveaway cannot end twice.
	e.f.resetCalls()
	id = e.component(2, "giveaway:enter:1")
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "has ended") {
		t.Fatalf("entry after end gave: %q", resp.Content)
	}
	if n, _ := e.db.CountGiveawayEntries(g.ID); n != 2 {
		t.Fatalf("entries after ended click = %d, want 2", n)
	}
	id = e.slash("giveaway", 100, map[string]any{"id": 1}, subExtra("end", "giveaway", "end"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "already ended") {
		t.Fatalf("second end gave: %q", resp.Content)
	}

	// Reroll needs an entrant who has not won yet.
	e.f.resetCalls()
	id = e.slash("giveaway", 100, map[string]any{"id": 1}, subExtra("reroll", "giveaway", "reroll"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Not enough entrants") {
		t.Fatalf("reroll with no extra entrants gave: %q", resp.Content)
	}
	if _, err := e.db.AddGiveawayEntry(g.ID, 300, "extra", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	e.f.resetCalls()
	id = e.slash("giveaway", 100, map[string]any{"id": 1}, subExtra("reroll", "giveaway", "reroll"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Rerolled giveaway `#1`") || !strings.Contains(resp.Content, "<@300>") {
		t.Fatalf("reroll reply = %q", resp.Content)
	}
	rerolled, _ := e.db.GetGiveaway(1, 1)
	if len(rerolled.Winners) != 2 || !containsInt64(rerolled.Winners, 300) {
		t.Fatalf("winners after reroll = %v, want two winners including 300", rerolled.Winners)
	}
	oldKept := 0
	for _, uid := range []int64{2, 200} {
		if containsInt64(rerolled.Winners, uid) {
			oldKept++
		}
	}
	if oldKept != 1 {
		t.Fatalf("winners after reroll = %v, want one old winner and 300", rerolled.Winners)
	}
	edits = e.f.callsMatching("PATCH", fmt.Sprintf("/channels/10/messages/%d", msgID))
	if len(edits) != 1 {
		t.Fatalf("message edits after reroll = %d, want 1", len(edits))
	}
	if fields := giveawayEmbedFieldMap(decodeSend(t, edits[0]).Embeds[0]); !strings.Contains(fields["Winning entries"], "<@300>") {
		t.Fatalf("rerolled embed fields = %+v", fields)
	}
	announcements = e.f.callsMatching("POST", "/channels/10/messages")
	if len(announcements) != 1 {
		t.Fatalf("reroll announcements = %d, want 1", len(announcements))
	}
	rerollAnnouncement := decodeSend(t, announcements[0])
	if !strings.Contains(rerollAnnouncement.Content, "New winner(s)") || !strings.Contains(rerollAnnouncement.Content, "<@300>") {
		t.Fatalf("reroll announcement = %+v", rerollAnnouncement)
	}
	if rerollAnnouncement.AllowedMentions == nil || len(rerollAnnouncement.AllowedMentions.Users) != 1 || rerollAnnouncement.AllowedMentions.Users[0] != 300 {
		t.Fatalf("reroll allowed mentions = %+v", rerollAnnouncement.AllowedMentions)
	}

	// Delete removes the row and the message.
	e.f.resetCalls()
	id = e.slash("giveaway", 100, map[string]any{"id": 1}, subExtra("delete", "giveaway", "delete"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Deleted giveaway `#1`") {
		t.Fatalf("delete reply = %q", resp.Content)
	}
	if _, err := e.db.GetGiveaway(1, 1); err == nil {
		t.Fatal("giveaway was not deleted")
	}
	if dels := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", msgID)); len(dels) != 1 {
		t.Fatalf("delete message calls = %d, want 1", len(dels))
	}
	id = e.slash("giveaway", 100, map[string]any{"id": 1}, subExtra("delete", "giveaway", "delete"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "no longer exists") {
		t.Fatalf("second delete reply = %q", resp.Content)
	}

	// Help.
	id = e.slash("giveaway", 100, nil, subExtra("help", "giveaway", "help"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Giveaways") || !strings.Contains(resp.Content, "/giveaway create") {
		t.Fatalf("help reply = %q", resp.Content)
	}
}

func TestGiveawayAutoEndAndEmpty(t *testing.T) {
	e := newTestEnv(t)

	id := e.slash("giveaway", 100, map[string]any{"prize": "Auto Prize", "duration": "1s"}, subExtra("create", "giveaway", "create"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Started giveaway `#1`") {
		t.Fatalf("create reply = %q", resp.Content)
	}
	g, err := e.db.GetGiveaway(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	msgID := g.MessageID
	id = e.component(2, "giveaway:enter:1")
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "entered giveaway `#1`") {
		t.Fatalf("entry reply = %q", resp.Content)
	}

	time.Sleep(1100 * time.Millisecond)
	e.f.resetCalls()
	e.b.processDueGiveaways()

	ended, err := e.db.GetGiveaway(1, 1)
	if err != nil || ended.EndedAt == 0 || len(ended.Winners) != 1 || ended.Winners[0] != 2 {
		t.Fatalf("auto-ended giveaway = %+v, %v", ended, err)
	}
	edits := e.f.callsMatching("PATCH", fmt.Sprintf("/channels/10/messages/%d", msgID))
	if len(edits) != 1 {
		t.Fatalf("auto-end message edits = %d, want 1", len(edits))
	}
	edited := decodeSend(t, edits[0])
	if fields := giveawayEmbedFieldMap(edited.Embeds[0]); fields["Status"] != "Ended" || !strings.Contains(fields["Winning entries"], "<@2>") {
		t.Fatalf("auto-end embed fields = %+v", fields)
	}
	if !edited.Components[0].Components[0].Disabled {
		t.Error("auto-end did not disable the enter button")
	}
	posts := e.f.callsMatching("POST", "/channels/10/messages")
	if len(posts) != 1 {
		t.Fatalf("auto-end announcements = %d, want 1", len(posts))
	}
	if body := decodeSend(t, posts[0]); !strings.Contains(body.Content, "Congratulations") || !strings.Contains(body.Content, "<@2>") {
		t.Fatalf("auto-end announcement = %+v", body)
	}

	// Running the scheduler again does not announce the same giveaway twice.
	e.f.resetCalls()
	e.b.processDueGiveaways()
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Fatalf("scheduler announced an ended giveaway again: %+v", posts)
	}
	if edits := e.f.callsMatching("PATCH", "/channels/10/messages/"); len(edits) != 0 {
		t.Fatalf("scheduler edited an ended giveaway again: %+v", edits)
	}

	// End a giveaway with no entries: no winner is picked.
	id = e.slash("giveaway", 100, map[string]any{"prize": "Empty Prize", "duration": "1h"}, subExtra("create", "giveaway", "create"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Started giveaway `#2`") {
		t.Fatalf("second create reply = %q", resp.Content)
	}
	e.f.resetCalls()
	id = e.slash("giveaway", 100, map[string]any{"id": 2}, subExtra("end", "giveaway", "end"))
	resp := interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "no entries") || !strings.Contains(resp.Content, "no winner") {
		t.Fatalf("empty end reply = %q", resp.Content)
	}
	empty, _ := e.db.GetGiveaway(1, 2)
	if empty.EndedAt == 0 || len(empty.Winners) != 0 {
		t.Fatalf("empty ended giveaway = %+v", empty)
	}
	posts = e.f.callsMatching("POST", "/channels/10/messages")
	if len(posts) != 1 || !strings.Contains(decodeSend(t, posts[0]).Content, "no winner was picked") {
		t.Fatalf("empty end announcements = %+v", posts)
	}
}

func TestGUIGiveawayModalWithoutRole(t *testing.T) {
	e := newTestEnv(t)

	// An optional role dropdown that is left empty arrives as []. It must not
	// turn into the role name "[]" or block the giveaway.
	id := e.modalFields(100, "gui:gwcreatemodal", map[string]any{
		"prize": "Plus", "duration": "1h", "winners": "1", "channel": []int{10}, "role": []int{},
	})
	resp := interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "Started giveaway `#1`") {
		t.Fatalf("submit with empty role gave: %+v", resp)
	}
	g, err := e.db.GetGiveaway(1, 1)
	if err != nil || g.RequiredRoleID != 0 {
		t.Fatalf("giveaway with empty role = %+v, %v (RequiredRoleID want 0)", g, err)
	}
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 1 {
		t.Fatalf("giveaway posts = %d, want 1", len(posts))
	}
}

func TestGUIGiveawaysFlow(t *testing.T) {
	e := newTestEnv(t)

	// Home shows the Giveaways section.
	resp := interactionResponse(t, e.f, e.component(100, "gui:home"))
	if findComponent(resp, "gui:giveaways") == nil {
		t.Fatal("home panel is missing the Giveaways button")
	}
	if fields := giveawayEmbedFieldMap(resp.Embeds[0]); fields["Giveaways"] != "none" {
		t.Fatalf("Giveaways summary = %q, want none", fields["Giveaways"])
	}

	// Empty list offers Start giveaway and Back.
	resp = interactionResponse(t, e.f, e.component(100, "gui:giveaways"))
	validateComponents(t, resp.Components)
	if len(resp.Embeds) != 1 || resp.Embeds[0].Title != "Giveaways" {
		t.Fatalf("giveaway list = %+v", resp.Embeds)
	}
	if findComponent(resp, "gui:gwcreate") == nil || findComponent(resp, "gui:gwpick") != nil {
		t.Fatalf("empty giveaway list controls = %+v", resp.Components)
	}

	// Start giveaway opens a five-part modal with a channel and optional role dropdown.
	resp = interactionResponse(t, e.f, e.component(100, "gui:gwcreate"))
	if resp.Type != "modal" || resp.CustomID != "gui:gwcreatemodal" || resp.Title != "Start giveaway" {
		t.Fatalf("start giveaway button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if len(resp.Components) != 5 {
		t.Fatalf("giveaway modal has %d parts, want 5", len(resp.Components))
	}
	for field, wantType := range map[string]int{"prize": 4, "duration": 4, "winners": 4, "channel": 8, "role": 6} {
		if in := findComponent(resp, field); in == nil || in.Type != wantType {
			t.Fatalf("modal field %q = %+v, want type %d", field, in, wantType)
		}
	}
	if prize := findComponent(resp, "prize"); prize == nil || prize.Placeholder != "Plus" {
		t.Fatalf("prize placeholder = %+v, want Plus", prize)
	}
	if ch := findComponent(resp, "channel"); len(ch.ChannelTypes) != 1 || ch.ChannelTypes[0] != "text" {
		t.Fatalf("channel field = %+v, want text channels only", ch)
	}
	roleField := findComponent(resp, "role")
	if roleField.Required == nil || *roleField.Required {
		t.Fatalf("role field required = %v, want false", roleField.Required)
	}
	if roleField.MinValues == nil || *roleField.MinValues != 0 {
		t.Fatalf("optional role min_values = %v, want 0", roleField.MinValues)
	}

	// A bad duration shows an error and saves nothing.
	id := e.modalFields(100, "gui:gwcreatemodal", map[string]any{
		"prize": "Nitro", "duration": "nope", "winners": "1", "channel": []int{10},
	})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "valid duration") {
		t.Fatalf("bad giveaway submit gave: %+v", resp)
	}
	if gs, _ := e.db.ListGiveaways(1); len(gs) != 0 {
		t.Fatalf("giveaways after bad submit = %+v", gs)
	}
	// A bad winner count is refused too.
	id = e.modalFields(100, "gui:gwcreatemodal", map[string]any{
		"prize": "Nitro", "duration": "1h", "winners": "0", "channel": []int{10},
	})
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "Winners must be") {
		t.Fatalf("bad winners submit = %q", resp.Embeds[0].Description)
	}

	// A valid submit starts the giveaway and shows it in the picker.
	id = e.modalFields(100, "gui:gwcreatemodal", map[string]any{
		"prize": "Nitro", "duration": "1h", "winners": "2", "channel": []int{10}, "role": []int{7},
	})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Started giveaway `#1`") {
		t.Fatalf("after start giveaway = %q", resp.Embeds[0].Description)
	}
	pick := findComponent(resp, "gui:gwpick")
	if pick == nil || len(pick.Options) != 1 || pick.Options[0].Value != "1" {
		t.Fatalf("giveaway picker = %+v", pick)
	}
	g, err := e.db.GetGiveaway(1, 1)
	if err != nil || g.WinnerCount != 2 || g.ChannelID != 10 || g.RequiredRoleID != 7 || g.HostID != 100 || g.MessageID == 0 {
		t.Fatalf("stored giveaway = %+v, %v", g, err)
	}

	// Home summary counts the active giveaway.
	resp = interactionResponse(t, e.f, e.component(100, "gui:home"))
	if fields := giveawayEmbedFieldMap(resp.Embeds[0]); fields["Giveaways"] != "1 active" {
		t.Fatalf("Giveaways summary = %q, want 1 active", fields["Giveaways"])
	}

	// Open the giveaway: active giveaways offer End now, Delete and Back.
	resp = interactionResponse(t, e.f, e.component(100, "gui:gwpick", "1"))
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Title, "Giveaway #1") || !strings.Contains(resp.Embeds[0].Description, "Required role:** <@&7>") {
		t.Fatalf("giveaway view = %+v", resp.Embeds)
	}
	if findComponent(resp, "gui:gwend:1") == nil || findComponent(resp, "gui:gwreroll:1") != nil || findComponent(resp, "gui:gwdel:1") == nil {
		t.Fatalf("active giveaway controls = %+v", resp.Components)
	}

	// A member with the role enters via the message button.
	e.f.override("GET", "/api/v1/communities/1/members/200", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"id": 200, "username": "reg", "displayName": "Reg", "bot": 0,
			"roleIds": []int64{7}, "permissions": []string{},
		})
	})
	id = e.component(200, "giveaway:enter:1")
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "entered giveaway `#1`") {
		t.Fatalf("entry via button gave: %+v", resp)
	}
	if _, err := e.db.AddGiveawayEntry(g.ID, 2, "Sam", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	// End now through the panel.
	e.f.resetCalls()
	resp = interactionResponse(t, e.f, e.component(100, "gui:gwend:1"))
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Ended giveaway `#1`") || !strings.Contains(resp.Embeds[0].Description, "<@200>") || !strings.Contains(resp.Embeds[0].Description, "<@2>") {
		t.Fatalf("after end via panel = %q", resp.Embeds[0].Description)
	}
	if findComponent(resp, "gui:gwend:1") != nil || findComponent(resp, "gui:gwreroll:1") == nil || findComponent(resp, "gui:gwdel:1") == nil {
		t.Fatalf("ended giveaway controls = %+v", resp.Components)
	}
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 1 {
		t.Fatalf("panel end announcements = %d, want 1", len(posts))
	}

	// Reroll with no extra entrants fails.
	resp = interactionResponse(t, e.f, e.component(100, "gui:gwreroll:1"))
	if !strings.Contains(resp.Embeds[0].Description, "Not enough entrants") {
		t.Fatalf("reroll with no extra entrants = %q", resp.Embeds[0].Description)
	}
	// Add a third entrant and reroll one winner.
	if _, err := e.db.AddGiveawayEntry(g.ID, 300, "Extra", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	e.f.resetCalls()
	resp = interactionResponse(t, e.f, e.component(100, "gui:gwreroll:1"))
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Rerolled giveaway `#1`") || !strings.Contains(resp.Embeds[0].Description, "<@300>") {
		t.Fatalf("after reroll via panel = %q", resp.Embeds[0].Description)
	}
	rerolled, _ := e.db.GetGiveaway(1, 1)
	if len(rerolled.Winners) != 2 || !containsInt64(rerolled.Winners, 300) {
		t.Fatalf("winners after panel reroll = %v", rerolled.Winners)
	}
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 1 {
		t.Fatalf("panel reroll announcements = %d, want 1", len(posts))
	}

	// Delete the giveaway from the panel.
	e.f.resetCalls()
	resp = interactionResponse(t, e.f, e.component(100, "gui:gwdel:1"))
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Deleted giveaway `#1`") {
		t.Fatalf("after delete via panel = %q", resp.Embeds[0].Description)
	}
	if findComponent(resp, "gui:gwpick") != nil {
		t.Error("giveaway picker is still shown after deleting the only giveaway")
	}
	if _, err := e.db.GetGiveaway(1, 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("giveaway still exists after panel delete: %v", err)
	}
	if dels := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", g.MessageID)); len(dels) != 1 {
		t.Fatalf("panel delete message calls = %d, want 1", len(dels))
	}

	// Picking a missing giveaway shows a notice.
	resp = interactionResponse(t, e.f, e.component(100, "gui:gwpick", "99"))
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("missing giveaway pick = %q", resp.Embeds[0].Description)
	}

	// A regular member cannot use the giveaway views or forms.
	for _, action := range []string{"gui:giveaways", "gui:gwcreate", "gui:gwend:1", "gui:gwreroll:1", "gui:gwdel:1"} {
		resp = interactionResponse(t, e.f, e.component(200, action))
		if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
			t.Fatalf("regular member on %s got: %+v", action, resp)
		}
	}
	id = e.modalFields(200, "gui:gwcreatemodal", map[string]any{
		"prize": "X", "duration": "1h", "winners": "1", "channel": []int{10},
	})
	if resp := interactionResponse(t, e.f, id); resp.Type != "reply" || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on giveaway modal got: %+v", resp)
	}
}
