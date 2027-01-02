package bot

import (
	"net/http"
	"strings"
	"testing"
)

func TestSlashUtilityCommands(t *testing.T) {
	e := newTestEnv(t)

	// /ping
	id := e.slash("ping", 200, nil, nil)
	resp := interactionResponse(t, e.f, id)
	if !resp.Ephemeral || !strings.Contains(resp.Content, "Pong") || !strings.Contains(resp.Content, "Uptime") {
		t.Fatalf("unexpected ping reply: %+v", resp)
	}

	// /userinfo with no user uses the caller.
	id = e.slash("userinfo", 200, nil, nil)
	resp = interactionResponse(t, e.f, id)
	for _, want := range []string{"Username", "user200", "ID:** 200"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("userinfo missing %q:\n%s", want, resp.Content)
		}
	}

	// /userinfo with a user shows member details.
	e.f.override("GET", "/api/v1/communities/1/members/2", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"id": 2, "username": "sam", "displayName": "Sam", "nickname": "Sammy",
			"joinedAt": "2026-01-02 03:04:05", "roleIds": []int64{7}, "permissions": []string{},
		})
	})
	id = e.slash("userinfo", 200, map[string]any{"user": 2}, nil)
	resp = interactionResponse(t, e.f, id)
	for _, want := range []string{"sam", "Sammy", "2026-01-02 03:04 UTC", "<@&7>", "Member"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("userinfo other missing %q:\n%s", want, resp.Content)
		}
	}

	// /serverinfo
	id = e.slash("serverinfo", 200, nil, nil)
	resp = interactionResponse(t, e.f, id)
	for _, want := range []string{"Test Community", "ID:** 1", "Members:** 12", "Channels:** 3", "Roles:** 3"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("serverinfo missing %q:\n%s", want, resp.Content)
		}
	}

	// /avatar with no avatar set.
	id = e.slash("avatar", 200, nil, nil)
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "has no avatar") {
		t.Fatalf("avatar without image reply = %q", resp.Content)
	}

	// /avatar with an avatar returns an embed with the image.
	e.f.override("GET", "/api/v1/communities/1/members/2", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"id": 2, "username": "sam", "displayName": "Sam", "avatarUrl": "https://example.com/sam.png",
			"roleIds": []int64{}, "permissions": []string{},
		})
	})
	id = e.slash("avatar", 200, map[string]any{"user": 2}, nil)
	resp = interactionResponse(t, e.f, id)
	if len(resp.Embeds) != 1 || resp.Embeds[0].Image == nil || resp.Embeds[0].Image.URL != "https://example.com/sam.png" || !strings.Contains(resp.Embeds[0].Title, "Sam") {
		t.Fatalf("avatar embed reply = %+v", resp.Embeds)
	}

	// /role add, list, remove.
	e.f.resetCalls()
	id = e.slash("role", 100, map[string]any{"user": 2, "role": 7}, subExtra("add", "role", "add"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Gave") || !strings.Contains(resp.Content, "<@&7>") {
		t.Fatalf("role add reply = %q", resp.Content)
	}
	if puts := e.f.callsMatching("PUT", "/communities/1/members/2/roles/7"); len(puts) != 1 {
		t.Fatalf("role add calls = %d, want 1", len(puts))
	}

	// @everyone cannot be assigned.
	e.f.resetCalls()
	id = e.slash("role", 100, map[string]any{"user": 2, "role": 1}, subExtra("add", "role", "add"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "everyone") {
		t.Fatalf("@everyone role reply = %q", resp.Content)
	}
	if puts := e.f.callsMatching("PUT", "/communities/1/members/2/roles/"); len(puts) != 0 {
		t.Fatalf("@everyone role gave a role: %+v", puts)
	}

	// /role list shows role names.
	e.f.override("GET", "/api/v1/communities/1/members/2", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"id": 2, "username": "sam", "displayName": "Sam",
			"roleIds": []int64{7, 8}, "permissions": []string{},
		})
	})
	id = e.slash("role", 100, map[string]any{"user": 2}, subExtra("list", "role", "list"))
	resp = interactionResponse(t, e.f, id)
	for _, want := range []string{"<@&7>", "Member", "<@&8>", "Staff"} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("role list missing %q: %s", want, resp.Content)
		}
	}

	// /role remove.
	e.f.resetCalls()
	id = e.slash("role", 100, map[string]any{"user": 2, "role": 7}, subExtra("remove", "role", "remove"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "Took") {
		t.Fatalf("role remove reply = %q", resp.Content)
	}
	if dels := e.f.callsMatching("DELETE", "/communities/1/members/2/roles/7"); len(dels) != 1 {
		t.Fatalf("role remove calls = %d, want 1", len(dels))
	}

	// A member without Manage roles cannot use /role.
	id = e.slash("role", 200, map[string]any{"user": 2, "role": 7}, subExtra("add", "role", "add"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on /role got: %q", resp.Content)
	}
}

func TestSlashHelpListsNewCommands(t *testing.T) {
	e := newTestEnv(t)
	id := e.slash("help", 200, nil, nil)
	resp := interactionResponse(t, e.f, id)
	for _, want := range []string{
		"/ping", "/userinfo [user]", "/serverinfo", "/avatar [user]", "/role <list|add|remove>",
		"/rep <give|take|leaderboard|log>",
	} {
		if !strings.Contains(resp.Content, want) {
			t.Errorf("/help output missing %q:\n%s", want, resp.Content)
		}
	}
	for _, gone := range []string{"/automod", "/reactionrole", "/cc ", "/logs", "/autorole", "/voicerole", "/feed"} {
		if strings.Contains(resp.Content, gone) {
			t.Errorf("/help still lists removed command %q:\n%s", gone, resp.Content)
		}
	}
}
