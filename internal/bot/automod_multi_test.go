package bot

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"yagpmb/internal/store"
)

func TestAutomodAlertByDM(t *testing.T) {
	e := newTestEnv(t)
	rule := &store.AutomodRule{
		CommunityID: 1, Name: "dm alert", Enabled: true, TriggerType: "multi",
		Config:    `{"categories":["insults"],"alert_dm":true}`,
		Threshold: 1, WindowSeconds: 600, Action: "none", DeleteMessage: true, CreatedAt: nowUnix(),
	}
	if err := e.db.CreateAutomodRule(rule); err != nil {
		t.Fatalf("rule not saved: %v", err)
	}
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "you are an idiot")
	if posts := e.f.callsMatching("POST", "/channels/"); len(posts) != 0 {
		t.Fatalf("DM alert also posted in a channel: %+v", posts)
	}
	dms := e.f.callsMatching("POST", "/users/2/messages")
	if len(dms) != 1 {
		t.Fatalf("alert DM calls = %d, want 1", len(dms))
	}
	text := embedText(dms[0])
	for _, want := range []string{"AutoMod alert", "dm alert", "insult: idiot", "<#10>"} {
		if !strings.Contains(text, want) {
			t.Errorf("alert DM missing %q:\n%s", want, text)
		}
	}
	if summary := automodMultiEffectSummary(rule); !strings.Contains(summary, "alert by direct message") {
		t.Fatalf("effect summary = %q", summary)
	}
}

func TestAutomodMultiRuleEngine(t *testing.T) {
	e := newTestEnv(t)
	rule := &store.AutomodRule{
		CommunityID: 1, Name: "strict", Enabled: true, TriggerType: "multi",
		Config:    `{"categories":["insults","mentions"],"words":["bad*"],"allowed_words":["badge"],"mention_limit":3,"spam_count":3,"spam_seconds":30}`,
		Threshold: 1, WindowSeconds: 600, Action: "mute", DurationSeconds: 300,
		DeleteMessage: true, AlertChannelID: 11, CustomMessage: "Read the rules.",
		ExemptRoles: "[7]", ExemptChannels: "[12]", CreatedAt: nowUnix(),
	}
	if err := e.db.CreateAutomodRule(rule); err != nil {
		t.Fatalf("rule not saved: %v", err)
	}

	// Insult category: message is blocked, alert is posted, member is timed out
	// and the custom blocked message is sent by DM.
	e.f.resetCalls()
	m1 := e.sendMessage(10, 2, "sam", "you are an idiot")
	if del := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", m1)); len(del) != 1 {
		t.Fatalf("insult delete calls = %d, want 1", len(del))
	}
	if patches := e.f.callsMatching("PATCH", "/communities/1/members/2"); len(patches) != 1 {
		t.Fatalf("insult timeout calls = %d, want 1", len(patches))
	}
	alerts := e.f.callsMatching("POST", "/channels/11/messages")
	if len(alerts) != 1 {
		t.Fatalf("alert posts = %d, want 1", len(alerts))
	}
	alertText := embedText(alerts[0])
	for _, want := range []string{"AutoMod alert", "strict", "insult: idiot", "<#10>"} {
		if !strings.Contains(alertText, want) {
			t.Errorf("alert embed missing %q:\n%s", want, alertText)
		}
	}
	dms := e.f.callsMatching("POST", "/users/2/messages")
	if len(dms) != 1 || !strings.Contains(dms[0].Body, "Read the rules.") {
		t.Fatalf("custom blocked DM calls = %+v, want 1 with message", dms)
	}

	// Clean message does nothing.
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "hello friend")
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(del) != 0 {
		t.Fatalf("clean message was deleted: %+v", del)
	}
	if alerts := e.f.callsMatching("POST", "/channels/11/messages"); len(alerts) != 0 {
		t.Fatalf("clean message sent an alert: %+v", alerts)
	}

	// Allowed word is removed before custom word matching, so "badge" is clean.
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "nice badge")
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(del) != 0 {
		t.Fatalf("allowed word still triggered: %+v", del)
	}

	// Custom word with a trailing * matches partial words.
	e.f.resetCalls()
	m2 := e.sendMessage(10, 2, "sam", "this is badness")
	if del := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", m2)); len(del) != 1 {
		t.Fatalf("wildcard word delete calls = %d, want 1", len(del))
	}

	// Mention limit blocks a message with 3 mentions.
	e.f.resetCalls()
	e.nextMsg++
	m3 := e.nextMsg
	e.event("MESSAGE_CREATE", map[string]any{
		"id": m3, "channelId": 10, "communityId": 1, "content": "hey look", "userId": 2,
		"author": map[string]any{"id": 2, "username": "sam", "displayName": "sam", "bot": 0},
		"mentions": []any{
			map[string]any{"id": 3}, map[string]any{"id": 4}, map[string]any{"id": 5},
		},
		"mentionRoleIds": []any{},
	})
	if del := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", m3)); len(del) != 1 {
		t.Fatalf("mention spam delete calls = %d, want 1", len(del))
	}

	// Exempt channel skips the rule.
	e.f.resetCalls()
	e.sendMessage(12, 2, "sam", "you are an idiot")
	if del := e.f.callsMatching("DELETE", "/channels/12/messages/"); len(del) != 0 {
		t.Fatalf("exempt channel message was deleted: %+v", del)
	}

	// Exempt role skips the rule.
	e.f.override("GET", "/api/v1/communities/1/members/3", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"id": 3, "username": "roleuser", "displayName": "Role User", "bot": 0,
			"roleIds": []int64{7}, "permissions": []string{},
		})
	})
	e.f.resetCalls()
	e.sendMessage(10, 3, "roleuser", "you are an idiot")
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(del) != 0 {
		t.Fatalf("exempt role message was deleted: %+v", del)
	}

	// Admin/moderator permission always skips multi rules.
	e.f.resetCalls()
	e.sendMessage(10, 100, "moderator", "you are an idiot")
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(del) != 0 {
		t.Fatalf("admin message was deleted: %+v", del)
	}

	// A disabled rule does nothing.
	if _, err := e.db.SetAutomodRuleEnabled(1, "strict", false); err != nil {
		t.Fatal(err)
	}
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "you are an idiot")
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(del) != 0 {
		t.Fatalf("disabled multi rule deleted a message: %+v", del)
	}
}

func TestAutomodCustomCategoryPatterns(t *testing.T) {
	e := newTestEnv(t)
	rule := &store.AutomodRule{
		CommunityID: 1, Name: "customcats", Enabled: true, TriggerType: "multi",
		Config:    `{"categories":["insults","custom1"],"category_patterns":{"insults":[]},"custom_categories":[{"key":"custom1","label":"Money spam","patterns":["\\bfree\\s+money\\b"]}]}`,
		Threshold: 1, WindowSeconds: 600, Action: "none", DeleteMessage: true,
		ExemptRoles: "[]", ExemptChannels: "[]", CreatedAt: nowUnix(),
	}
	if err := e.db.CreateAutomodRule(rule); err != nil {
		t.Fatalf("rule not saved: %v", err)
	}

	// An edited built-in category with no patterns blocks nothing.
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "you are an idiot")
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(del) != 0 {
		t.Fatalf("empty category patterns still blocked: %+v", del)
	}

	// A custom category pattern blocks a matching message.
	e.f.resetCalls()
	m := e.sendMessage(10, 2, "sam", "get free money now")
	if del := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", m)); len(del) != 1 {
		t.Fatalf("custom category delete calls = %d, want 1", len(del))
	}
}

func TestAutomodConvertLegacyRuleToMulti(t *testing.T) {
	rule := &store.AutomodRule{
		CommunityID: 1, Name: "badwords", Enabled: true, TriggerType: "words",
		Config: `{"words":["bad","ugly"]}`,
		Action: "mute", DurationSeconds: 300, DeleteMessage: true,
	}
	automodConvertRuleToMulti(rule)
	if rule.TriggerType != "multi" || rule.Threshold != 1 || rule.Action != "mute" || rule.DurationSeconds != 300 || !rule.DeleteMessage {
		t.Fatalf("converted rule = %+v", rule)
	}
	cfg := parseAutomodConfig(rule.Config)
	if len(cfg.Words) != 2 || cfg.Words[0] != "bad" || cfg.Words[1] != "ugly" {
		t.Fatalf("converted config = %+v", cfg)
	}

	spamRule := &store.AutomodRule{TriggerType: "spam", Config: `{"count":3,"seconds":60}`}
	automodConvertRuleToMulti(spamRule)
	spamCfg := parseAutomodConfig(spamRule.Config)
	if !automodHasCategory(spamCfg.Categories, "spam") || spamCfg.SpamCount != 3 || spamCfg.SpamSeconds != 60 {
		t.Fatalf("converted spam config = %+v", spamCfg)
	}

	mentionRule := &store.AutomodRule{TriggerType: "mentions", Config: `{"count":4}`}
	automodConvertRuleToMulti(mentionRule)
	mentionCfg := parseAutomodConfig(mentionRule.Config)
	if !automodHasCategory(mentionCfg.Categories, "mentions") || mentionCfg.MentionLimit != 4 {
		t.Fatalf("converted mention config = %+v", mentionCfg)
	}
}
