package bot

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestSlashReactionRoles(t *testing.T) {
	e := newTestEnv(t)

	// A regular member cannot create a role menu.
	id := e.slash("reactionrole", 200, map[string]any{"name": "roles", "channel": 10, "title": "Pick roles"}, subExtra("create", "reactionrole", "create"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "permission") {
		t.Fatalf("expected permission error, got %q", resp.Content)
	}

	// Create the menu with a description and exclusive mode.
	id = e.slash("reactionrole", 100, map[string]any{
		"name": "roles", "channel": 10, "title": "Pick roles", "description": "Choose a role", "exclusive": true,
	}, subExtra("create", "reactionrole", "create"))
	resp := interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Created role menu `roles` in <#10>") {
		t.Fatalf("unexpected create reply: %q", resp.Content)
	}
	posts := e.f.callsMatching("POST", "/channels/10/messages")
	if len(posts) != 1 {
		t.Fatalf("role menu posts = %d, want 1", len(posts))
	}
	sent := decodeSend(t, posts[0])
	if len(sent.Embeds) != 1 || sent.Embeds[0].Title != "Pick roles" || !strings.Contains(sent.Embeds[0].Description, "Choose a role") || !strings.Contains(sent.Embeds[0].Description, "No roles") {
		t.Fatalf("role menu embed = %+v", sent.Embeds)
	}
	if sent.AllowedMentions == nil || len(sent.AllowedMentions.Parse) != 0 {
		t.Fatalf("role menu allowed_mentions = %+v, want parse []", sent.AllowedMentions)
	}
	group, err := e.db.GetReactionRoleGroupByName(1, "roles")
	if err != nil {
		t.Fatalf("group not saved: %v", err)
	}
	msgID := group.MessageID
	if msgID == 0 || group.ChannelID != 10 || !group.Exclusive || group.Title != "Pick roles" || group.Description != "Choose a role" {
		t.Fatalf("stored group = %+v", group)
	}

	// Duplicate name is refused.
	id = e.slash("reactionrole", 100, map[string]any{"name": "ROLES", "channel": 10, "title": "Again"}, subExtra("create", "reactionrole", "create"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "already exists") {
		t.Fatalf("duplicate create reply = %q", resp.Content)
	}

	// Add the first option: reacts and edits the message.
	e.f.resetCalls()
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles", "emoji": "👍", "role": 7}, subExtra("add", "reactionrole", "add"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Added 👍") {
		t.Fatalf("unexpected add reply: %q", resp.Content)
	}
	if puts := e.f.callsMatching("PUT", fmt.Sprintf("/channels/10/messages/%d/reactions/", msgID)); len(puts) != 1 {
		t.Fatalf("add reaction calls = %d, want 1", len(puts))
	}
	edits := e.f.callsMatching("PATCH", fmt.Sprintf("/channels/10/messages/%d", msgID))
	if len(edits) != 1 {
		t.Fatalf("role menu edits = %d, want 1", len(edits))
	}
	edited := decodeSend(t, edits[0])
	if len(edited.Embeds) != 1 || !strings.Contains(edited.Embeds[0].Description, "👍 → <@&7> (Member)") {
		t.Fatalf("edited menu embed = %+v", edited.Embeds)
	}
	opts, _ := e.db.ListReactionRoleOptions(group.ID)
	if len(opts) != 1 || opts[0].Emoji != "👍" || opts[0].RoleID != 7 {
		t.Fatalf("options = %+v", opts)
	}

	// The same emoji (with a variation selector) is refused.
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles", "emoji": "👍\ufe0f", "role": 8}, subExtra("add", "reactionrole", "add"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "already uses") {
		t.Fatalf("duplicate emoji reply = %q", resp.Content)
	}
	// The same role with another emoji is refused.
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles", "emoji": "🔥", "role": 7}, subExtra("add", "reactionrole", "add"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "already in this menu") {
		t.Fatalf("duplicate role reply = %q", resp.Content)
	}
	// @everyone is refused.
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles", "emoji": "🔥", "role": 1}, subExtra("add", "reactionrole", "add"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "everyone") {
		t.Fatalf("@everyone reply = %q", resp.Content)
	}
	// Emoji with a space is refused.
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles", "emoji": "a b", "role": 8}, subExtra("add", "reactionrole", "add"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "spaces") {
		t.Fatalf("emoji with space reply = %q", resp.Content)
	}

	// Add a second option.
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles", "emoji": "✅", "role": 8}, subExtra("add", "reactionrole", "add"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Added ✅") {
		t.Fatalf("second add reply = %q", resp.Content)
	}

	// Show and list.
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles"}, subExtra("show", "reactionrole", "show"))
	resp = interactionResponse(t, e.f, id)
	for _, want := range []string{"👍", "<@&7>", "Member", "✅", "<@&8>", "Staff", "exclusive"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("show output missing %q:\n%s", want, resp.Content)
		}
	}
	id = e.slash("reactionrole", 100, nil, subExtra("list", "reactionrole", "list"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "`roles` in <#10> — 2 role(s), exclusive") {
		t.Errorf("unexpected list reply: %q", resp.Content)
	}

	// Remove the second option: removes the bot reaction and edits the message.
	e.f.resetCalls()
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles", "emoji": "✅"}, subExtra("remove", "reactionrole", "remove"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Removed ✅ from role menu `roles`") {
		t.Fatalf("unexpected remove reply: %q", resp.Content)
	}
	if dels := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d/reactions/", msgID)); len(dels) != 1 {
		t.Fatalf("remove own reaction calls = %d, want 1", len(dels))
	}
	if opts, _ := e.db.ListReactionRoleOptions(group.ID); len(opts) != 1 || opts[0].Emoji != "👍" {
		t.Fatalf("options after remove = %+v", opts)
	}
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles", "emoji": "✅"}, subExtra("remove", "reactionrole", "remove"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "is not an emoji") {
		t.Fatalf("removing a missing emoji reply = %q", resp.Content)
	}

	// Delete the menu and its message.
	e.f.resetCalls()
	id = e.slash("reactionrole", 100, map[string]any{"name": "roles"}, subExtra("delete", "reactionrole", "delete"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Deleted role menu `roles`") {
		t.Fatalf("unexpected delete reply: %q", resp.Content)
	}
	if dels := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", msgID)); len(dels) != 1 {
		t.Fatalf("delete menu message calls = %d, want 1", len(dels))
	}
	if _, err := e.db.GetReactionRoleGroupByName(1, "roles"); err == nil {
		t.Fatal("role menu was not deleted")
	}

	// Help.
	id = e.slash("reactionrole", 100, nil, subExtra("help", "reactionrole", "help"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Reaction roles") || !strings.Contains(resp.Content, "/reactionrole create") {
		t.Errorf("unexpected help reply: %q", resp.Content)
	}
}

func TestReactionRoleEvents(t *testing.T) {
	e := newTestEnv(t)

	createMenu := func(name, emoji1, emoji2 string, role1, role2 int64, exclusive bool) int64 {
		t.Helper()
		opts := map[string]any{"name": name, "channel": 10, "title": "Pick roles"}
		if exclusive {
			opts["exclusive"] = true
		}
		id := e.slash("reactionrole", 100, opts, subExtra("create", "reactionrole", "create"))
		if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Created role menu") {
			t.Fatalf("create %s: %q", name, resp.Content)
		}
		for _, pair := range []struct {
			emoji string
			role  int64
		}{{emoji1, role1}, {emoji2, role2}} {
			id = e.slash("reactionrole", 100, map[string]any{"name": name, "emoji": pair.emoji, "role": pair.role}, subExtra("add", "reactionrole", "add"))
			if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Added") {
				t.Fatalf("add %s %s: %q", name, pair.emoji, resp.Content)
			}
		}
		g, err := e.db.GetReactionRoleGroupByName(1, name)
		if err != nil {
			t.Fatalf("group %s not saved: %v", name, err)
		}
		return g.MessageID
	}
	reaction := func(kind string, msgID, channelID, userID int64, emoji string, bot bool) {
		t.Helper()
		e.event(kind, map[string]any{
			"messageId": msgID, "channelId": channelID, "communityId": 1, "userId": userID, "emoji": emoji,
			"messageAuthorId": 999,
			"user":            map[string]any{"id": userID, "username": fmt.Sprintf("user%d", userID), "bot": bot},
		})
	}

	msgID := createMenu("roles", "👍", "✅", 7, 8, false)

	// The bot's own reaction is ignored.
	e.f.resetCalls()
	reaction("MESSAGE_REACTION_ADD", msgID, 10, 999, "👍", true)
	reaction("MESSAGE_REACTION_ADD", msgID, 10, 100, "👍", true)
	// Unknown message and unknown emoji are ignored.
	reaction("MESSAGE_REACTION_ADD", msgID+100, 10, 2, "👍", false)
	reaction("MESSAGE_REACTION_ADD", msgID, 10, 2, "🔥", false)
	if calls := e.f.callsMatching("PUT", "/roles/"); len(calls) != 0 {
		t.Fatalf("ignored reactions changed roles: %+v", calls)
	}

	// Adding a reaction gives the role.
	reaction("MESSAGE_REACTION_ADD", msgID, 10, 2, "👍", false)
	if puts := e.f.callsMatching("PUT", "/communities/1/members/2/roles/7"); len(puts) != 1 {
		t.Fatalf("role add calls = %d, want 1", len(puts))
	}
	// A variation selector in the event still matches the stored emoji.
	reaction("MESSAGE_REACTION_ADD", msgID, 10, 2, "✅\ufe0f", false)
	if puts := e.f.callsMatching("PUT", "/communities/1/members/2/roles/8"); len(puts) != 1 {
		t.Fatalf("second role add calls = %d, want 1", len(puts))
	}
	// A non-exclusive menu never removes the first role.
	if dels := e.f.callsMatching("DELETE", "/communities/1/members/2/roles/"); len(dels) != 0 {
		t.Fatalf("non-exclusive menu removed roles: %+v", dels)
	}

	// Removing the reaction takes the role away.
	reaction("MESSAGE_REACTION_REMOVE", msgID, 10, 2, "👍", false)
	if dels := e.f.callsMatching("DELETE", "/communities/1/members/2/roles/7"); len(dels) != 1 {
		t.Fatalf("role remove calls = %d, want 1", len(dels))
	}

	// Exclusive menu: giving the new role removes the old role and old reaction.
	exclusiveMsg := createMenu("exclusive", "👍", "✅", 7, 8, true)
	e.f.override("GET", "/api/v1/communities/1/members/2", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"id": 2, "username": "sam", "displayName": "Sam", "bot": 0,
			"roleIds": []int64{7}, "permissions": []string{},
		})
	})
	e.f.resetCalls()
	reaction("MESSAGE_REACTION_ADD", exclusiveMsg, 10, 2, "✅", false)
	if dels := e.f.callsMatching("DELETE", "/communities/1/members/2/roles/7"); len(dels) != 1 {
		t.Fatalf("exclusive old role remove calls = %d, want 1", len(dels))
	}
	if puts := e.f.callsMatching("PUT", "/communities/1/members/2/roles/8"); len(puts) != 1 {
		t.Fatalf("exclusive new role add calls = %d, want 1", len(puts))
	}
	reacts := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d/reactions/", exclusiveMsg))
	if len(reacts) != 1 || !strings.HasSuffix(reacts[0].Path, "/2") {
		t.Fatalf("exclusive old reaction removal = %+v", reacts)
	}
}

func TestGUIReactionRolesFlow(t *testing.T) {
	e := newTestEnv(t)

	// The home panel shows Reaction roles in the summary and as a button.
	id := e.component(100, "gui:home")
	resp := interactionResponse(t, e.f, id)
	if findComponent(resp, "gui:reactionroles") == nil {
		t.Fatal("home panel is missing the Reaction roles button")
	}
	for _, f := range resp.Embeds[0].Fields {
		if f.Name == "Reaction roles" && f.Value != "none" {
			t.Fatalf("Reaction roles summary = %q, want none", f.Value)
		}
	}

	// Empty list offers Add menu and Back.
	id = e.component(100, "gui:reactionroles")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if len(resp.Embeds) != 1 || resp.Embeds[0].Title != "Reaction roles" {
		t.Fatalf("role menu list = %+v", resp.Embeds)
	}
	if findComponent(resp, "gui:rrcreate") == nil || findComponent(resp, "gui:rrpick") != nil {
		t.Fatalf("empty role menu list controls = %+v", resp.Components)
	}

	// Add menu opens a modal form.
	id = e.component(100, "gui:rrcreate")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:rrcreatemodal" || resp.Title != "Add role menu" {
		t.Fatalf("add menu button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	for field, wantType := range map[string]int{"name": 4, "channel": 8, "title": 4, "description": 4, "exclusive": 21} {
		if in := findComponent(resp, field); in == nil || in.Type != wantType {
			t.Fatalf("modal field %q = %+v, want type %d", field, in, wantType)
		}
	}
	if len(resp.Components) != 5 {
		t.Fatalf("create modal has %d parts, want 5", len(resp.Components))
	}
	if ch := findComponent(resp, "channel"); len(ch.ChannelTypes) != 1 || ch.ChannelTypes[0] != "text" {
		t.Fatalf("channel field = %+v, want text channels only", ch)
	}
	if ex := findComponent(resp, "exclusive"); len(ex.Options) != 2 || defaultOptionValue(ex.Options) != "off" {
		t.Fatalf("exclusive field = %+v, want two options with off selected", ex)
	}

	// A bad channel is refused and saves nothing.
	id = e.modalFields(100, "gui:rrcreatemodal", map[string]any{"name": "roles", "channel": []int{999}, "title": "Pick roles"})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "❌") {
		t.Fatalf("bad channel submit gave: %+v", resp)
	}
	if groups, _ := e.db.ListReactionRoleGroups(1); len(groups) != 0 {
		t.Fatalf("groups after bad submit = %+v", groups)
	}

	// A valid submit posts the menu and saves it.
	id = e.modalFields(100, "gui:rrcreatemodal", map[string]any{
		"name": "roles", "channel": []int{10}, "title": "Pick roles", "description": "Choose", "exclusive": "on",
	})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Created role menu `roles`") {
		t.Fatalf("after create = %q", resp.Embeds[0].Description)
	}
	if pick := findComponent(resp, "gui:rrpick"); pick == nil || len(pick.Options) != 1 || pick.Options[0].Value != "1" {
		t.Fatalf("role menu picker = %+v", pick)
	}
	group, err := e.db.GetReactionRoleGroupByName(1, "roles")
	if err != nil || !group.Exclusive || group.ChannelID != 10 || group.MessageID == 0 {
		t.Fatalf("stored group = %+v, %v", group, err)
	}

	// Pick the menu: group view offers Add option and Delete menu.
	id = e.component(100, "gui:rrpick", "1")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Title, "roles") || !strings.Contains(resp.Embeds[0].Description, "exclusive") {
		t.Fatalf("role menu view = %+v", resp.Embeds)
	}
	if findComponent(resp, "gui:rradd:1") == nil || findComponent(resp, "gui:rrdel:1") == nil || findComponent(resp, "gui:rrrmopt:1") != nil {
		t.Fatalf("role menu view controls = %+v", resp.Components)
	}

	// Add option opens a modal.
	id = e.component(100, "gui:rradd:1")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:rraddmodal:1" || resp.Title != "Add role option" {
		t.Fatalf("add option button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if emoji := findComponent(resp, "emoji"); emoji == nil || emoji.Type != 4 {
		t.Fatalf("emoji field = %+v, want a text input", emoji)
	}
	if role := findComponent(resp, "role"); role == nil || role.Type != 6 || len(role.Options) != 0 {
		t.Fatalf("role field = %+v, want a role dropdown (type 6)", role)
	}

	// @everyone is refused.
	id = e.modalFields(100, "gui:rraddmodal:1", map[string]any{"emoji": "👍", "role": []int{1}})
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "everyone") {
		t.Fatalf("@everyone option submit = %q", resp.Embeds[0].Description)
	}
	if opts, _ := e.db.ListReactionRoleOptions(group.ID); len(opts) != 0 {
		t.Fatalf("options after @everyone = %+v", opts)
	}

	// A valid option saves, reacts and updates the menu view.
	id = e.modalFields(100, "gui:rraddmodal:1", map[string]any{"emoji": "👍", "role": []int{7}})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Added 👍") || !strings.Contains(resp.Embeds[0].Description, "<@&7>") {
		t.Fatalf("after add option = %q", resp.Embeds[0].Description)
	}
	if pick := findComponent(resp, "gui:rrrmopt:1"); pick == nil || len(pick.Options) != 1 {
		t.Fatalf("remove option picker = %+v", pick)
	}
	opts, _ := e.db.ListReactionRoleOptions(group.ID)
	if len(opts) != 1 || opts[0].Emoji != "👍" || opts[0].RoleID != 7 {
		t.Fatalf("stored options = %+v", opts)
	}
	optID := int64String(opts[0].ID)

	// Remove the option through the select menu.
	id = e.component(100, "gui:rrrmopt:1", optID)
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Removed 👍") {
		t.Fatalf("after remove option = %q", resp.Embeds[0].Description)
	}
	if opts, _ := e.db.ListReactionRoleOptions(group.ID); len(opts) != 0 {
		t.Fatalf("options after remove = %+v", opts)
	}
	if findComponent(resp, "gui:rrrmopt:1") != nil {
		t.Error("remove option picker is still shown with no options")
	}

	// Add it again, then delete the menu.
	id = e.modalFields(100, "gui:rraddmodal:1", map[string]any{"emoji": "👍", "role": []int{7}})
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Embeds[0].Description, "Added 👍") {
		t.Fatalf("second add option = %q", resp.Embeds[0].Description)
	}
	id = e.component(100, "gui:rrdel:1")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Deleted role menu `roles`") {
		t.Fatalf("after delete menu = %q", resp.Embeds[0].Description)
	}
	if groups, _ := e.db.ListReactionRoleGroups(1); len(groups) != 0 {
		t.Fatalf("groups after delete = %+v", groups)
	}
	if findComponent(resp, "gui:rrpick") != nil {
		t.Error("role menu picker is still shown after deleting the only menu")
	}

	// Missing menu shows a notice.
	id = e.component(100, "gui:rrpick", "99")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("missing menu pick = %q", resp.Embeds[0].Description)
	}

	// A regular member cannot use the reaction role views or forms.
	for _, action := range []string{"gui:reactionroles", "gui:rrcreate", "gui:rradd:1", "gui:rrdel:1"} {
		id = e.component(200, action)
		resp = interactionResponse(t, e.f, id)
		if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
			t.Fatalf("regular member on %s got: %+v", action, resp)
		}
	}
	id = e.modal(200, "gui:rrcreatemodal", map[string]string{"name": "x", "channel": "10", "title": "x"})
	if resp := interactionResponse(t, e.f, id); resp.Type != "reply" || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on create modal got: %+v", resp)
	}
}
