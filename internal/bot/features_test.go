package bot

import (
	"net/http"
	"strings"
	"testing"
)

func TestGUIFeaturePanelsAndForms(t *testing.T) {
	e := newTestEnv(t)
	panels := map[string]string{
		"rep":        "Reputation",
		"tickets":    "Tickets",
		"verify":     "Verification",
		"voiceroles": "Voice roles",
		"stats":      "Server stats",
		"feeds":      "Feeds",
		"trivia":     "Trivia",
		"reminders":  "Reminders",
		"modpanel":   "Moderation overview",
		"bulkroles":  "Bulk roles",
	}
	for action, title := range panels {
		id := e.component(100, "gui:"+action)
		resp := interactionResponse(t, e.f, id)
		if resp.Type != "update" || len(resp.Embeds) != 1 || resp.Embeds[0].Title != title {
			t.Errorf("gui:%s gave %+v, want update with title %q", action, resp, title)
			continue
		}
		validateComponents(t, resp.Components)
	}

	forms := map[string]string{
		"repedit":    guiRepModalID,
		"ticketedit": guiTicketModalID,
		"verifyedit": guiVerifyModalID,
		"vradd":      guiVRModalID,
		"statsadd":   guiStatsModalID,
		"feedadd":    guiFeedModalID,
		"bulkform":   guiBulkModalID,
	}
	for action, modalID := range forms {
		id := e.component(100, "gui:"+action)
		resp := interactionResponse(t, e.f, id)
		if resp.Type != "modal" || resp.CustomID != modalID {
			t.Errorf("gui:%s gave %+v, want modal %q", action, resp, modalID)
			continue
		}
		validateComponents(t, resp.Components)
	}
}

func TestGUIFeatureHomeNetwork(t *testing.T) {
	e := newTestEnv(t)
	id := e.component(100, "gui:home")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	found := false
	for _, row := range resp.Components {
		for _, btn := range row.Components {
			if btn.CustomID == "gui:tickets" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("home panel has no Tickets button: %+v", resp.Components)
	}
}

func TestGUIReputationModalSave(t *testing.T) {
	e := newTestEnv(t)
	id := e.modal(100, guiRepModalID, map[string]string{
		"points_name": "karma",
		"cooldown":    "1h",
		"max_points":  "10",
	})
	resp := interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 {
		t.Fatalf("rep save response = %+v", resp)
	}
	if !strings.Contains(resp.Embeds[0].Description, "saved") {
		t.Errorf("rep save notice = %q", resp.Embeds[0].Description)
	}
	cfg, err := e.db.GetRepConfig(1)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PointsName != "karma" || cfg.CooldownSecs != 3600 || cfg.MaxPoints != 10 {
		t.Errorf("saved rep config = %+v", cfg)
	}
}

func TestGUITicketSettingsSaveAndPanel(t *testing.T) {
	e := newTestEnv(t)
	id := e.modal(100, guiTicketModalID, map[string]string{
		"title":       "Help desk",
		"description": "Open a ticket for staff help.",
		"category":    "123",
	})
	resp := interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "saved") {
		t.Fatalf("ticket save response = %+v", resp)
	}
	cfg, err := e.db.GetTicketConfig(1)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Title != "Help desk" || cfg.CategoryID != 123 || cfg.Description == "" {
		t.Errorf("saved ticket config = %+v", cfg)
	}

	// Post the panel from the panel button into the current channel.
	id = e.component(100, "gui:ticketpanel")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 {
		t.Fatalf("ticket panel response = %+v", resp)
	}
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) == 0 {
		t.Error("ticket panel was not posted to the channel")
	}
	cfg, _ = e.db.GetTicketConfig(1)
	if cfg.PanelChannelID != 10 || cfg.PanelMessageID == 0 {
		t.Errorf("ticket panel config = %+v", cfg)
	}
}

func TestVerifySetupAndButton(t *testing.T) {
	e := newTestEnv(t)

	// The setup command was removed; verification is set up in /gui.
	id := e.slash("verify", 100, map[string]any{"role": 7}, map[string]any{"subcommand": "setup", "commandPath": []string{"verify", "setup"}})
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Unknown verify subcommand") {
		t.Fatalf("removed /verify setup reply = %q", resp.Content)
	}

	// Save verification in the GUI form; it posts the Verify panel.
	id = e.modalFields(100, guiVerifyModalID, map[string]any{
		"role": []int{7}, "channel": []int{10}, "title": "Verification", "description": "Click the button to verify.",
	})
	resp := interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "Verification set up") {
		t.Fatalf("verify save response = %+v", resp)
	}
	cfg, err := e.db.GetVerificationConfig(1)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RoleID != 7 || cfg.ChannelID != 10 || cfg.MessageID == 0 {
		t.Fatalf("verification config = %+v", cfg)
	}

	// A member presses the Verify button and gets the role.
	e.f.resetCalls()
	id = e.component(200, "verify:grant")
	_ = interactionResponse(t, e.f, id)
	puts := e.f.callsMatching("PUT", "/communities/1/members/200/roles/7")
	if len(puts) != 1 {
		t.Fatalf("verify button role puts = %+v, want 1", puts)
	}
}

func TestBulkRoleCommand(t *testing.T) {
	e := newTestEnv(t)
	e.f.override("GET", "/api/v1/communities/1/members", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"members": []any{
			map[string]any{"id": 2, "username": "sam", "displayName": "Sam", "bot": false, "roleIds": []int64{}},
			map[string]any{"id": 100, "username": "mod", "displayName": "Mod", "bot": false, "roleIds": []int64{}},
			map[string]any{"id": 300, "username": "hasrole", "displayName": "Has Role", "bot": false, "roleIds": []int64{7}},
			map[string]any{"id": 400, "username": "robot", "displayName": "Robot", "bot": true, "roleIds": []int64{}},
		}})
	})

	id := e.slash("bulkrole", 100, map[string]any{"role": 7, "filter": "humans"}, subExtra("assign", "bulkrole", "assign"))
	resp := interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "changed 2") {
		t.Fatalf("bulkrole assign reply = %q", resp.Content)
	}
	puts := e.f.callsMatching("PUT", "/communities/1/members/")
	if len(puts) != 2 {
		t.Fatalf("bulkrole assign puts = %+v, want 2", puts)
	}
	if len(e.f.callsMatching("PUT", "/communities/1/members/300/roles/7")) != 0 || len(e.f.callsMatching("PUT", "/communities/1/members/400/roles/7")) != 0 {
		t.Errorf("bulkrole assign touched filtered-out members: %+v", puts)
	}

	e.f.resetCalls()
	id = e.slash("bulkrole", 100, map[string]any{"role": 7, "filter": "bots"}, subExtra("remove", "bulkrole", "remove"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "changed 0") {
		t.Errorf("bulkrole remove reply = %q", resp.Content)
	}
}

func TestReminderCommands(t *testing.T) {
	e := newTestEnv(t)
	id := e.slash("remindme", 200, map[string]any{"duration": "1h", "text": "Check the oven"}, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Reminder") {
		t.Errorf("remindme reply = %q", resp.Content)
	}
	list, err := e.db.ListRemindersByUser(1, 200, 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("saved reminders = %+v, err %v", list, err)
	}
	if list[0].Message != "Check the oven" {
		t.Errorf("reminder message = %q", list[0].Message)
	}

	id = e.slash("reminders", 200, nil, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Check the oven") {
		t.Errorf("reminders list reply = %q", resp.Content)
	}

	id = e.slash("reminders", 200, map[string]any{"id": list[0].ID},
		map[string]any{"subcommand": "delete", "commandPath": []string{"reminders", "delete"}})
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Deleted") {
		t.Errorf("reminders delete reply = %q", resp.Content)
	}
	if left, _ := e.db.ListRemindersByUser(1, 200, 10); len(left) != 0 {
		t.Errorf("reminders left after delete = %+v", left)
	}
}

func TestRepCommands(t *testing.T) {
	e := newTestEnv(t)
	id := e.slash("rep", 200, map[string]any{"user": 2, "points": 5, "reason": "helpful"},
		map[string]any{"subcommand": "give", "commandPath": []string{"rep", "give"}})
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "gave") {
		t.Errorf("rep give reply = %q", resp.Content)
	}
	points, err := e.db.GetRepPoints(1, 2)
	if err != nil || points != 5 {
		t.Fatalf("rep points = %d, err %v, want 5", points, err)
	}

	id = e.slash("rep", 200, nil, map[string]any{"subcommand": "leaderboard", "commandPath": []string{"rep", "leaderboard"}})
	resp := interactionResponse(t, e.f, id)
	text := resp.Content
	for _, emb := range resp.Embeds {
		text += emb.Description
		for _, f := range emb.Fields {
			text += f.Value
		}
	}
	if !strings.Contains(text, "<@2>") {
		t.Errorf("rep leaderboard does not mention Sam: %q", text)
	}
}
