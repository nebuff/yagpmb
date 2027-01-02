package bot

import (
	"strings"
	"testing"
	"time"

	"yagpmb/internal/store"
)

func TestModulesDisabledByDefaultAndToggle(t *testing.T) {
	e := newTestEnvFresh(t)

	// Default state: every module is off.
	for _, m := range moduleDefs {
		enabled, err := e.db.ModuleEnabled(1, m.Key)
		if err != nil || enabled {
			t.Fatalf("module %s default = %v, err %v; want disabled", m.Key, enabled, err)
		}
	}

	// A disabled module command is refused with a hidden hint.
	id := e.slash("stats", 100, nil, subExtra("show", "stats", "show"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Server stats") || !strings.Contains(resp.Content, "disabled") {
		t.Fatalf("disabled /stats reply = %+v", resp)
	}
	id = e.slash("level", 100, nil, nil)
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Leveling") || !strings.Contains(resp.Content, "disabled") {
		t.Fatalf("disabled /level reply = %+v", resp)
	}

	// Custom command messages do nothing while the module is off.
	if err := e.db.AddCustomCommand(&store.CustomCommand{CommunityID: 1, TriggerType: "startswith", TriggerText: "hello", Response: "hi there", Enabled: true, CreatedAt: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	e.f.resetCalls()
	e.sendMessage(10, 200, "sam", "hello world")
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Fatalf("disabled custom commands posted: %+v", posts)
	}

	// Leveling does not give XP while disabled.
	e.sendMessage(10, 200, "sam", "another message")
	if row, _ := e.db.GetLevel(1, 200); row.XP != 0 {
		t.Fatalf("disabled leveling gave XP: %+v", row)
	}

	// Home panel is red and shows every module as disabled.
	id = e.component(100, "gui:home")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	fields := map[string]string{}
	for _, f := range resp.Embeds[0].Fields {
		fields[f.Name] = f.Value
	}
	if strings.Contains(resp.Embeds[0].Description, "All modules are off by default") {
		t.Errorf("home description still has the default-off text: %q", resp.Embeds[0].Description)
	}
	for _, m := range moduleDefs {
		if fields[m.Label] != "Disabled" {
			t.Errorf("home field %s = %q, want Disabled", m.Label, fields[m.Label])
		}
		btn := findComponent(resp, "gui:"+m.Action)
		if btn == nil || btn.Style != 4 || btn.Label != m.Label {
			t.Errorf("home button %s = %+v, want red disabled button with plain label", m.Action, btn)
		}
	}

	// Server stats panel is red and offers Enable module.
	id = e.component(100, "gui:stats")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if resp.Embeds[0].Color == nil || *resp.Embeds[0].Color != guiModuleDisabledColor || strings.Contains(resp.Embeds[0].Description, "module is disabled") {
		t.Fatalf("disabled server stats panel = %+v", resp.Embeds[0])
	}
	toggle := findComponent(resp, "gui:modtoggle:serverstats")
	if toggle == nil || toggle.Label != "Enable module" || toggle.Style != 3 {
		t.Fatalf("disabled server stats toggle = %+v, want green Enable module", toggle)
	}

	// The toggle turns the module on, shows green and the command works.
	id = e.component(100, "gui:modtoggle:serverstats")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if resp.Embeds[0].Color == nil || *resp.Embeds[0].Color != guiModuleEnabledColor || strings.Contains(resp.Embeds[0].Description, "module is enabled") {
		t.Fatalf("enabled server stats panel = %+v", resp.Embeds[0])
	}
	toggle = findComponent(resp, "gui:modtoggle:serverstats")
	if toggle == nil || toggle.Label != "Disable module" || toggle.Style != 4 {
		t.Fatalf("enabled server stats toggle = %+v, want red Disable module", toggle)
	}
	if enabled, _ := e.db.ModuleEnabled(1, "serverstats"); !enabled {
		t.Fatal("server stats module was not saved as enabled")
	}
	id = e.slash("stats", 100, nil, subExtra("show", "stats", "show"))
	if resp := interactionResponse(t, e.f, id); strings.Contains(resp.Content, "disabled") {
		t.Fatalf("/stats still disabled after toggle: %+v", resp)
	}

	// Home now shows Server stats green.
	id = e.component(100, "gui:home")
	resp = interactionResponse(t, e.f, id)
	btn := findComponent(resp, "gui:stats")
	if btn == nil || btn.Style != 3 || btn.Label != "Server stats" {
		t.Fatalf("enabled home button = %+v, want green with plain label", btn)
	}

	// Enabling custom commands makes the custom command reply.
	id = e.component(100, "gui:modtoggle:customcommands")
	_ = interactionResponse(t, e.f, id)
	e.f.resetCalls()
	e.sendMessage(10, 200, "sam", "hello again")
	posts := e.f.callsMatching("POST", "/channels/10/messages")
	if len(posts) == 0 || !strings.Contains(sendText(t, posts[len(posts)-1]), "hi there") {
		t.Fatalf("enabled custom command posts = %+v", posts)
	}
}

func TestEachModulePanelHasColorAndToggle(t *testing.T) {
	e := newTestEnv(t)
	for _, m := range moduleDefs {
		id := e.component(100, "gui:"+m.Action)
		resp := interactionResponse(t, e.f, id)
		if resp.Type != "update" || len(resp.Embeds) != 1 {
			t.Errorf("panel for %s gave %+v", m.Key, resp)
			continue
		}
		validateComponents(t, resp.Components)
		toggle := findComponent(resp, "gui:modtoggle:"+m.Key)
		if toggle == nil {
			t.Errorf("panel for %s has no toggle button", m.Key)
		}
		wantColor := guiModuleEnabledColor
		if m.Key == "leveling" {
			wantColor = guiModuleDisabledColor
		}
		if resp.Embeds[0].Color == nil || *resp.Embeds[0].Color != wantColor {
			t.Errorf("panel for %s color = %v, want %#x", m.Key, resp.Embeds[0].Color, wantColor)
		}
	}
}

func TestLevelingFlow(t *testing.T) {
	e := newTestEnv(t)
	if err := e.db.SetModuleEnabled(1, "leveling", true, 0); err != nil {
		t.Fatal(err)
	}
	cfg := &store.LevelConfig{CommunityID: 1, Announce: true, CooldownSecs: 0, MinXP: 100, MaxXP: 100}
	if err := e.db.SetLevelConfig(cfg, nowUnix()); err != nil {
		t.Fatal(err)
	}
	e.f.resetCalls()

	// One message gives 100 XP and reaches level 1; a level-up embed is posted.
	e.sendMessage(10, 200, "sam", "hello leveling")
	row, err := e.db.GetLevel(1, 200)
	if err != nil {
		t.Fatal(err)
	}
	if row.XP != 100 || row.Messages != 1 || levelForXP(row.XP) != 1 {
		t.Fatalf("level row = %+v, level %d", row, levelForXP(row.XP))
	}
	posts := e.f.callsMatching("POST", "/channels/10/messages")
	foundLevelUp := false
	for _, p := range posts {
		if strings.Contains(embedText(p), "Level up!") && strings.Contains(embedText(p), "level 1") {
			foundLevelUp = true
		}
	}
	if !foundLevelUp {
		t.Fatalf("no level-up embed in posts: %+v", posts)
	}

	// /level rank, /level leaderboard.
	id := e.slash("level", 200, nil, subExtra("rank", "level", "rank"))
	resp := interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "**Level:** 1") || !strings.Contains(resp.Content, "**XP:** 100") {
		t.Fatalf("/level rank reply = %q", resp.Content)
	}
	id = e.slash("level", 200, nil, subExtra("leaderboard", "level", "leaderboard"))
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "<@200>") || !strings.Contains(resp.Content, "100 XP") {
		t.Fatalf("/level leaderboard reply = %q", resp.Content)
	}

	// /level reset was removed; clearing levels now uses the GUI panel.
	id = e.slash("level", 100, nil, subExtra("reset", "level", "reset"))
	if resp := interactionResponse(t, e.f, id); !strings.Contains(resp.Content, "Unknown level subcommand") {
		t.Fatalf("removed /level reset reply = %q", resp.Content)
	}

	// Cooldown stops quick double XP.
	if err := e.db.SetLevelConfig(&store.LevelConfig{CommunityID: 1, Announce: true, CooldownSecs: 60, MinXP: 100, MaxXP: 100}, nowUnix()); err != nil {
		t.Fatal(err)
	}
	e.sendMessage(10, 200, "sam", "first")
	e.sendMessage(10, 200, "sam", "second")
	if row, _ := e.db.GetLevel(1, 200); row.XP != 100 {
		t.Fatalf("cooldown gave extra XP: %+v", row)
	}

	// GUI leveling panel, settings modal and reset button.
	id = e.component(100, "gui:leveling")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if len(resp.Embeds) != 1 || resp.Embeds[0].Title != "Leveling" || !strings.Contains(resp.Embeds[0].Description, "<@200>") {
		t.Fatalf("leveling panel = %+v", resp.Embeds)
	}
	id = e.component(100, "gui:leveledit")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != guiLevelModalID {
		t.Fatalf("leveling form = %+v", resp)
	}
	validateComponents(t, resp.Components)
	id = e.modal(100, guiLevelModalID, map[string]string{
		"announce": "off",
		"cooldown": "30s",
		"min_xp":   "20",
		"max_xp":   "30",
	})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "saved") {
		t.Fatalf("leveling modal save = %+v", resp)
	}
	saved, _ := e.db.GetLevelConfig(1)
	if saved.Announce || saved.CooldownSecs != 30 || saved.MinXP != 20 || saved.MaxXP != 30 || saved.AnnounceChannel != 0 {
		t.Fatalf("saved level config = %+v", saved)
	}
	id = e.component(100, "gui:levelreset")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "reset") {
		t.Fatalf("level reset panel = %q", resp.Embeds[0].Description)
	}
	if row, _ := e.db.GetLevel(1, 200); row.XP != 0 {
		t.Fatalf("GUI reset left XP: %+v", row)
	}
}

func TestWelcomeDMOnFirstInvite(t *testing.T) {
	e := newTestEnvFresh(t)
	e.f.resetCalls()
	e.event("COMMUNITY_CREATE", map[string]any{"communityId": 1, "name": "Test Community", "ownerId": 100})
	calls := e.f.callsMatching("POST", "/users/100/messages")
	if len(calls) != 1 {
		t.Fatalf("welcome DM posts = %d, want 1", len(calls))
	}
	content := decodeMap(t, calls[0])["content"]
	text, _ := content.(string)
	for _, want := range []string{"YAGPMB", "/gui", "off by default", "Enable module"} {
		if !strings.Contains(text, want) {
			t.Errorf("welcome DM missing %q: %s", want, text)
		}
	}
	for _, emoji := range []string{"👋", "🔴", "🟢"} {
		if strings.Contains(text, emoji) {
			t.Errorf("welcome DM still has emoji %q: %s", emoji, text)
		}
	}
	if v, ok, _ := e.db.GetMeta(welcomeKey(1)); !ok || v == "" {
		t.Fatal("welcome marker not saved")
	}

	// A later COMMUNITY_CREATE event (permission change) sends no second DM.
	e.event("COMMUNITY_CREATE", map[string]any{"communityId": 1, "name": "Test Community", "ownerId": 100})
	if calls := e.f.callsMatching("POST", "/users/100/messages"); len(calls) != 1 {
		t.Fatalf("welcome DM sent again: %d calls", len(calls))
	}

	// Startup lookup also sends it once for an existing community without a marker.
	e2 := newTestEnvFresh(t)
	e2.b.maybeSendWelcomeDMForCommunity(1)
	e2.b.maybeSendWelcomeDMForCommunity(1)
	if calls := e2.f.callsMatching("POST", "/users/100/messages"); len(calls) != 1 {
		t.Fatalf("startup welcome DM posts = %d, want 1", len(calls))
	}
}
