package bot

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

// component sends a MESSAGE_COMPONENT interaction. With values it acts as a
// select menu choose; without values it acts as a button press.
func (e *testEnv) component(userID int64, customID string, values ...string) string {
	e.t.Helper()
	data := map[string]any{"customId": customID, "componentType": 2}
	if len(values) > 0 {
		data["componentType"] = 3
		data["values"] = values
	}
	return e.guiInteraction("MESSAGE_COMPONENT", userID, data)
}

// modal sends a MODAL_SUBMIT interaction with text form fields.
func (e *testEnv) modal(userID int64, customID string, fields map[string]string) string {
	e.t.Helper()
	anyFields := make(map[string]any, len(fields))
	for k, v := range fields {
		anyFields[k] = v
	}
	return e.modalFields(userID, customID, anyFields)
}

// modalFields sends a MODAL_SUBMIT interaction with typed fields, such as a
// role dropdown ([7]) or a checkbox (true).
func (e *testEnv) modalFields(userID int64, customID string, fields map[string]any) string {
	e.t.Helper()
	return e.guiInteraction("MODAL_SUBMIT", userID, map[string]any{"customId": customID, "fields": fields})
}

func (e *testEnv) guiInteraction(kind string, userID int64, fields map[string]any) string {
	e.t.Helper()
	e.nextInt++
	id := fmt.Sprintf("int_%d", e.nextInt)
	username := fmt.Sprintf("user%d", userID)
	display := fmt.Sprintf("User %d", userID)
	if userID == 100 {
		username, display = "moderator", "moderator"
	}
	data := map[string]any{
		"id": id, "type": kind, "communityId": 1, "channelId": 10, "userId": userID,
		"user":   map[string]any{"id": userID, "username": username, "displayName": display, "bot": 0},
		"member": map[string]any{"permissions": []string{}},
	}
	for k, v := range fields {
		data[k] = v
	}
	e.event("INTERACTION_CREATE", data)
	return id
}

// findComponent returns the button, select or modal field with this custom_id.
func findComponent(resp mooted.InteractionResponse, customID string) *mooted.Component {
	for i := range resp.Components {
		c := &resp.Components[i]
		if c.Type == 18 && c.Component != nil && c.Component.CustomID == customID {
			return c.Component
		}
		for j := range c.Components {
			if c.Components[j].CustomID == customID {
				return &c.Components[j]
			}
		}
	}
	return nil
}

// findModalPart returns the labelled modal part that holds this field.
func findModalPart(resp mooted.InteractionResponse, customID string) *mooted.Component {
	for i := range resp.Components {
		c := &resp.Components[i]
		if c.Type == 18 && c.Component != nil && c.Component.CustomID == customID {
			return c
		}
	}
	return nil
}

// defaultOptionValue returns the value of the option marked as default.
func defaultOptionValue(options []mooted.SelectOption) string {
	for _, o := range options {
		if o.Default {
			return o.Value
		}
	}
	return ""
}

// validateComponents checks the Mooted limits for message action rows and modal parts.
func validateComponents(t *testing.T, comps []mooted.Component) {
	t.Helper()
	if len(comps) > 5 {
		t.Errorf("%d components, max is 5", len(comps))
	}
	seen := map[string]bool{}
	for i := range comps {
		c := &comps[i]
		switch c.Type {
		case 1:
			validateActionRow(t, i, c, seen)
		case 10:
			if c.Content == "" || len([]rune(c.Content)) > 2000 {
				t.Errorf("modal text part %d: bad content", i)
			}
		case 18:
			if c.Label == "" || len([]rune(c.Label)) > 45 {
				t.Errorf("modal part %d: bad label %q", i, c.Label)
			}
			if len([]rune(c.Description)) > 100 {
				t.Errorf("modal part %d: description is over 100 characters", i)
			}
			if c.Component == nil {
				t.Errorf("modal part %d: missing field", i)
				continue
			}
			validateModalField(t, i, c.Component, seen)
		default:
			t.Errorf("component %d: unexpected type %d", i, c.Type)
		}
	}
}

func validateActionRow(t *testing.T, i int, row *mooted.Component, seen map[string]bool) {
	if len(row.Components) == 0 || len(row.Components) > 5 {
		t.Errorf("row %d: %d children, want 1..5", i, len(row.Components))
		return
	}
	hasSelect := false
	for j := range row.Components {
		c := &row.Components[j]
		switch c.Type {
		case 2:
			if c.Label == "" || len([]rune(c.Label)) > 80 {
				t.Errorf("button %q: bad label %q", c.CustomID, c.Label)
			}
			if c.Style < 1 || c.Style > 4 {
				t.Errorf("button %q: style %d, want 1..4", c.CustomID, c.Style)
			}
			if c.URL != "" {
				t.Errorf("button %q: unexpected url %q", c.CustomID, c.URL)
			}
		case 3:
			hasSelect = true
			if len(row.Components) != 1 {
				t.Errorf("row %d: select menu must be alone in its row", i)
			}
			validateMenuCommon(t, c)
			validateSelectOptions(t, c, 1, 25)
		case 5, 6, 8:
			hasSelect = true
			if len(row.Components) != 1 {
				t.Errorf("row %d: select menu must be alone in its row", i)
			}
			validateMenuCommon(t, c)
			validateMenuChoice(t, c)
		case 4:
			t.Errorf("row %d: text input type 4 belongs in a modal part, not a message row", i)
		default:
			t.Errorf("row %d child %d: unexpected type %d", i, j, c.Type)
		}
		checkCustomID(t, c.CustomID, seen, "message")
	}
	if hasSelect && len(row.Components) != 1 {
		t.Errorf("row %d mixes a select menu with other controls", i)
	}
}

func validateModalField(t *testing.T, i int, c *mooted.Component, seen map[string]bool) {
	if c.CustomID == "" {
		t.Errorf("modal part %d: field has no custom_id", i)
	} else {
		checkCustomID(t, c.CustomID, seen, "modal")
	}
	if len([]rune(c.Placeholder)) > 150 {
		t.Errorf("modal field %q: placeholder too long", c.CustomID)
	}
	if c.MinValues != nil && *c.MinValues < 0 {
		t.Errorf("modal field %q: min_values %d", c.CustomID, *c.MinValues)
	}
	if c.MaxValues != nil && *c.MaxValues < 1 {
		t.Errorf("modal field %q: max_values %d", c.CustomID, *c.MaxValues)
	}
	switch c.Type {
	case 4:
		if c.Style != 1 && c.Style != 2 {
			t.Errorf("input %q: style %d, want 1 or 2", c.CustomID, c.Style)
		}
		if c.MaxLength != nil && (*c.MaxLength < 1 || *c.MaxLength > 4000) {
			t.Errorf("input %q: max_length %d, want 1..4000", c.CustomID, *c.MaxLength)
		}
	case 3:
		validateSelectOptions(t, c, 1, 25)
	case 5, 6, 8:
		validateMenuChoice(t, c)
	case 21:
		validateSelectOptions(t, c, 2, 10)
		defaults := 0
		for _, o := range c.Options {
			if o.Default {
				defaults++
			}
		}
		if defaults > 1 {
			t.Errorf("radio %q: %d default options, want at most 1", c.CustomID, defaults)
		}
	case 22:
		validateSelectOptions(t, c, 1, 10)
	case 23:
		// A single checkbox is always allowed.
	default:
		t.Errorf("modal field %q: unexpected type %d", c.CustomID, c.Type)
	}
}

func checkCustomID(t *testing.T, customID string, seen map[string]bool, where string) {
	if customID == "" {
		return
	}
	if len([]rune(customID)) > 100 {
		t.Errorf("%s custom_id %q is over 100 characters", where, customID)
	}
	if seen[customID] {
		t.Errorf("duplicate custom_id %q in one %s", customID, where)
	}
	seen[customID] = true
}

func validateMenuCommon(t *testing.T, c *mooted.Component) {
	if len([]rune(c.Placeholder)) > 150 {
		t.Errorf("select %q: placeholder too long", c.CustomID)
	}
	if c.MinValues != nil && *c.MinValues < 0 {
		t.Errorf("select %q: min_values %d", c.CustomID, *c.MinValues)
	}
	if c.MaxValues != nil && *c.MaxValues < 1 {
		t.Errorf("select %q: max_values %d", c.CustomID, *c.MaxValues)
	}
}

func validateMenuChoice(t *testing.T, c *mooted.Component) {
	if len(c.Options) != 0 {
		t.Errorf("menu %q: type %d must not have options", c.CustomID, c.Type)
	}
	if c.Type != 8 && len(c.ChannelTypes) != 0 {
		t.Errorf("menu %q: channel_types only belong to channel menus", c.CustomID)
	}
	for _, ct := range c.ChannelTypes {
		if ct != "text" && ct != "voice" && ct != "forum" {
			t.Errorf("menu %q: bad channel type %q", c.CustomID, ct)
		}
	}
}

func validateSelectOptions(t *testing.T, c *mooted.Component, minOpts, maxOpts int) {
	if len(c.Options) < minOpts || len(c.Options) > maxOpts {
		t.Errorf("select %q: %d options, want %d..%d", c.CustomID, len(c.Options), minOpts, maxOpts)
	}
	optSeen := map[string]bool{}
	for _, o := range c.Options {
		if o.Label == "" || len([]rune(o.Label)) > 100 {
			t.Errorf("select %q: bad option label %q", c.CustomID, o.Label)
		}
		if o.Value == "" || len([]rune(o.Value)) > 100 {
			t.Errorf("select %q: bad option value %q", c.CustomID, o.Value)
		}
		if len([]rune(o.Description)) > 100 {
			t.Errorf("select %q option %q: description too long", c.CustomID, o.Value)
		}
		if optSeen[o.Value] {
			t.Errorf("select %q: duplicate option value %q", c.CustomID, o.Value)
		}
		optSeen[o.Value] = true
	}
}

func TestGUICommand(t *testing.T) {
	e := newTestEnv(t)
	id := e.slash("gui", 100, nil, nil)
	resp := interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral {
		t.Fatalf("type=%q ephemeral=%v, want reply and ephemeral", resp.Type, resp.Ephemeral)
	}
	if len(resp.Embeds) != 1 || resp.Embeds[0].Title != "YAGPMB Control Panel" {
		t.Fatalf("unexpected embeds: %+v", resp.Embeds)
	}
	validateComponents(t, resp.Components)
	for _, cid := range []string{"gui:logs", "gui:autoroles", "gui:automod", "gui:cc", "gui:leveling", "gui:home"} {
		if findComponent(resp, cid) == nil {
			t.Errorf("home panel is missing control %q", cid)
		}
	}
	fields := map[string]string{}
	for _, f := range resp.Embeds[0].Fields {
		fields[f.Name] = f.Value
	}
	if fields["Logging"] != "Enabled" || fields["Leveling"] != "Disabled" || fields["Moderation"] != "Enabled" {
		t.Fatalf("unexpected home fields: %+v", fields)
	}

	// Refresh redraws the home view in place.
	id = e.component(100, "gui:home")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || resp.Embeds[0].Title != "YAGPMB Control Panel" {
		t.Fatalf("refresh gave: %+v", resp)
	}
	if resp.Ephemeral {
		t.Error("update response must not set ephemeral")
	}

	// An unknown control gets a hidden hint.
	id = e.component(100, "gui:bogus")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "/gui") {
		t.Fatalf("unknown control gave: %+v", resp)
	}

	// Members without a manager permission get a hidden error.
	id = e.slash("gui", 200, nil, nil)
	resp = interactionResponse(t, e.f, id)
	if !resp.Ephemeral || len(resp.Embeds) != 0 || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member got: %+v", resp)
	}

	// /help lists gui and explains it.
	id = e.slash("help", 100, nil, nil)
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "/gui") {
		t.Fatalf("/help does not list /gui: %s", resp.Content)
	}
	id = e.slash("help", 100, map[string]any{"command": "gui"}, nil)
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Content, "**Usage:** `/gui`") {
		t.Fatalf("/help gui gave: %s", resp.Content)
	}
}

func TestGUILoggingFlow(t *testing.T) {
	e := newTestEnv(t)
	// A manager who may only manage messages.
	e.f.permissions[300] = []string{"viewChannel", "sendMessages", "manageMessages"}

	id := e.component(100, "gui:logs")
	resp := interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || resp.Embeds[0].Title != "Logging channels" {
		t.Fatalf("logs view gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if pick := findComponent(resp, "gui:logpick"); pick == nil || pick.Type != 3 || len(pick.Options) != 9 {
		t.Fatalf("log picker = %+v", pick)
	}

	// Choose the message log type, then pick a channel.
	id = e.component(100, "gui:logpick", "messages")
	resp = interactionResponse(t, e.f, id)
	if len(resp.Embeds) != 1 || resp.Embeds[0].Title != "Message logs" {
		t.Fatalf("message log view gave: %+v", resp.Embeds)
	}
	validateComponents(t, resp.Components)
	if ch := findComponent(resp, "gui:logch:messages"); ch == nil || ch.Type != 8 || len(ch.ChannelTypes) != 1 || ch.ChannelTypes[0] != "text" {
		t.Fatalf("channel picker = %+v, want a text channel menu", ch)
	}
	id = e.component(100, "gui:logch:messages", "12")
	resp = interactionResponse(t, e.f, id)
	if len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "Current channel: <#12>") {
		t.Fatalf("after channel pick: %+v", resp.Embeds)
	}
	settings, err := e.b.db.GetSettings(1)
	if err != nil || settings.LogMessagesChannel != 12 {
		t.Fatalf("LogMessagesChannel = %d, err %v", settings.LogMessagesChannel, err)
	}
	if off := findComponent(resp, "gui:logoff:messages"); off == nil || off.Disabled {
		t.Fatalf("turn off button = %+v, want enabled", off)
	}

	// Turn it off again.
	id = e.component(100, "gui:logoff:messages")
	resp = interactionResponse(t, e.f, id)
	settings, _ = e.b.db.GetSettings(1)
	if settings.LogMessagesChannel != 0 {
		t.Fatalf("LogMessagesChannel = %d, want 0", settings.LogMessagesChannel)
	}
	if !strings.Contains(resp.Embeds[0].Description, "Message logs turned off") || !strings.Contains(resp.Embeds[0].Description, "Currently off.") {
		t.Fatalf("after turn off: %q", resp.Embeds[0].Description)
	}
	if off := findComponent(resp, "gui:logoff:messages"); off == nil || !off.Disabled {
		t.Fatalf("turn off button = %+v, want disabled", off)
	}

	// A forged channel ID is refused and saves nothing.
	id = e.component(100, "gui:logch:join", "999")
	resp = interactionResponse(t, e.f, id)
	settings, _ = e.b.db.GetSettings(1)
	if settings.LogJoinChannel != 0 || !strings.Contains(resp.Embeds[0].Description, "not found") {
		t.Fatalf("forged channel: settings %+v, embed %q", settings, resp.Embeds[0].Description)
	}

	// manageMessages alone may change the mod log.
	id = e.component(300, "gui:logpick", "mod")
	resp = interactionResponse(t, e.f, id)
	if len(resp.Embeds) != 1 || resp.Embeds[0].Title != "Mod log" {
		t.Fatalf("mod log view for manageMessages user: %+v", resp)
	}
	id = e.component(300, "gui:logch:mod", "11")
	resp = interactionResponse(t, e.f, id)
	settings, _ = e.b.db.GetSettings(1)
	if settings.ModLogChannel != 11 {
		t.Fatalf("ModLogChannel = %d, want 11", settings.ModLogChannel)
	}

	// But not the other logs.
	id = e.component(300, "gui:logpick", "join")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("manageMessages user on join logs got: %+v", resp)
	}
	if settings, _ := e.b.db.GetSettings(1); settings.LogJoinChannel != 0 {
		t.Fatalf("LogJoinChannel = %d, want 0", settings.LogJoinChannel)
	}

	// A plain member cannot open the logging view.
	id = e.component(200, "gui:logs")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on gui:logs got: %+v", resp)
	}
}

func TestGUIAutorolesFlow(t *testing.T) {
	e := newTestEnv(t)
	id := e.component(100, "gui:autoroles")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	add := findComponent(resp, "gui:aradd")
	if add == nil || add.Type != 6 || len(add.Options) != 0 {
		t.Fatalf("autorole add menu = %+v, want a role dropdown (type 6)", add)
	}

	// Add role 7.
	id = e.component(100, "gui:aradd", "7")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	ids, err := e.b.db.ListAutoroles(1)
	if err != nil || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("autoroles = %v, err %v", ids, err)
	}
	if !strings.Contains(resp.Embeds[0].Description, "<@&7>") {
		t.Fatalf("after add: %q", resp.Embeds[0].Description)
	}
	rem := findComponent(resp, "gui:arremove")
	if rem == nil || len(rem.Options) != 1 || rem.Options[0].Value != "7" {
		t.Fatalf("autorole remove menu = %+v", rem)
	}

	// Forged @everyone selection is refused.
	id = e.component(100, "gui:aradd", "1")
	resp = interactionResponse(t, e.f, id)
	if ids, _ := e.b.db.ListAutoroles(1); len(ids) != 1 {
		t.Fatalf("autoroles after @everyone pick = %v", ids)
	}
	if !strings.Contains(resp.Embeds[0].Description, "everyone") {
		t.Fatalf("after @everyone pick: %q", resp.Embeds[0].Description)
	}

	// Remove role 7.
	id = e.component(100, "gui:arremove", "7")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if ids, _ := e.b.db.ListAutoroles(1); len(ids) != 0 {
		t.Fatalf("autoroles after remove = %v", ids)
	}
	if findComponent(resp, "gui:arremove") != nil {
		t.Error("remove menu is still shown with no autoroles")
	}
	if !strings.Contains(resp.Embeds[0].Description, "Removed") {
		t.Fatalf("after remove: %q", resp.Embeds[0].Description)
	}

	// A plain member has no access.
	id = e.component(200, "gui:autoroles")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on autoroles got: %+v", resp)
	}
}

func TestGUIAutomodFlow(t *testing.T) {
	e := newTestEnv(t)
	rule := &store.AutomodRule{
		CommunityID: 1, Name: "badwords", Enabled: true, TriggerType: "words",
		Config: `{"words":["bad"]}`, Threshold: 1, WindowSeconds: 600,
		Action: "mute", DurationSeconds: 600, DeleteMessage: true, CreatedAt: time.Now().Unix(),
	}
	if err := e.b.db.CreateAutomodRule(rule); err != nil {
		t.Fatal(err)
	}

	id := e.component(100, "gui:automod")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if len(resp.Embeds) != 1 || resp.Embeds[0].Title != "Automod rules" || !strings.Contains(resp.Embeds[0].Description, "badwords") {
		t.Fatalf("automod list = %+v", resp.Embeds)
	}
	sel := findComponent(resp, "gui:amrule")
	if sel == nil || sel.Type != 3 || len(sel.Options) != 1 || sel.Options[0].Value != "1" {
		t.Fatalf("rule picker = %+v", sel)
	}

	// Open the rule.
	id = e.component(100, "gui:amrule", "1")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Title, "badwords") || !strings.Contains(resp.Embeds[0].Description, "Rule status:** On") {
		t.Fatalf("rule view = %+v", resp.Embeds)
	}
	if findComponent(resp, "gui:amtoggle:1") == nil || findComponent(resp, "gui:amdelete:1") == nil || findComponent(resp, "gui:amcontent:1") == nil {
		t.Fatalf("rule view controls = %+v", resp.Components)
	}

	// Disable the rule.
	id = e.component(100, "gui:amtoggle:1")
	resp = interactionResponse(t, e.f, id)
	got, err := e.b.db.GetAutomodRuleByName(1, "badwords")
	if err != nil || got.Enabled {
		t.Fatalf("rule after toggle: %+v, err %v", got, err)
	}
	if !strings.Contains(resp.Embeds[0].Description, "Rule status:** Off") {
		t.Fatalf("rule view after toggle = %+v", resp.Embeds)
	}
	if btn := findComponent(resp, "gui:amtoggle:1"); btn == nil || btn.Label != "Enable rule" || btn.Style != 3 {
		t.Fatalf("toggle button after disable = %+v, want Enable rule (style 3)", btn)
	}

	// Enable it again.
	id = e.component(100, "gui:amtoggle:1")
	resp = interactionResponse(t, e.f, id)
	if got, _ := e.b.db.GetAutomodRuleByName(1, "badwords"); !got.Enabled {
		t.Fatal("rule was not enabled again")
	}
	if btn := findComponent(resp, "gui:amtoggle:1"); btn == nil || btn.Label != "Disable rule" || btn.Style != 4 {
		t.Fatalf("toggle button after enable = %+v, want Disable rule (style 4)", btn)
	}

	// Delete the rule.
	id = e.component(100, "gui:amdelete:1")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if _, err := e.b.db.GetAutomodRuleByName(1, "badwords"); err == nil {
		t.Fatal("rule was not deleted")
	}
	if !strings.Contains(resp.Embeds[0].Description, "Deleted rule `badwords`") {
		t.Fatalf("after delete = %q", resp.Embeds[0].Description)
	}
	if findComponent(resp, "gui:amrule") != nil {
		t.Error("rule picker is still shown after deleting the only rule")
	}

	// Deleting again shows a notice.
	id = e.component(100, "gui:amdelete:1")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("after second delete = %q", resp.Embeds[0].Description)
	}

	// A plain member has no access.
	id = e.component(200, "gui:automod")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on automod got: %+v", resp)
	}
}

func TestGUICustomCommandsFlow(t *testing.T) {
	e := newTestEnv(t)

	// Empty list offers Add command and Back.
	id := e.component(100, "gui:cc")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if findComponent(resp, "gui:ccpick") != nil {
		t.Error("picker is shown with no custom commands")
	}
	if findComponent(resp, "gui:ccadd") == nil || findComponent(resp, "gui:home") == nil {
		t.Fatalf("empty list controls = %+v", resp.Components)
	}

	// Add command opens a modal form.
	id = e.component(100, "gui:ccadd")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:ccmodal" || resp.Title != "Add custom command" {
		t.Fatalf("add button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	for field, wantType := range map[string]int{"type": 21, "trigger": 4, "response": 4, "case_sensitive": 23} {
		if in := findComponent(resp, field); in == nil || in.Type != wantType {
			t.Fatalf("modal field %q = %+v, want type %d", field, in, wantType)
		}
	}
	if part := findModalPart(resp, "type"); part == nil || part.Label != "Trigger type" {
		t.Fatalf("trigger type modal part = %+v", part)
	}
	if in := findComponent(resp, "type"); len(in.Options) != 5 {
		t.Fatalf("trigger type options = %+v, want 4", in.Options)
	}

	// A bad type shows an error and saves nothing.
	id = e.modal(100, "gui:ccmodal", map[string]string{"type": "bogus", "trigger": "hi", "response": "hello"})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "Trigger type must be") {
		t.Fatalf("bad modal submit gave: %+v", resp)
	}
	if cmds, _ := e.b.db.ListCustomCommands(1); len(cmds) != 0 {
		t.Fatalf("custom commands after bad submit = %+v", cmds)
	}

	// A valid submit saves the command.
	id = e.modalFields(100, "gui:ccmodal", map[string]any{"type": "exact", "case_sensitive": true, "trigger": "Ping", "response": "pong {{.User.Username}}"})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Added custom command `#1`") {
		t.Fatalf("after add = %q", resp.Embeds[0].Description)
	}
	cmds, err := e.b.db.ListCustomCommands(1)
	if err != nil || len(cmds) != 1 || cmds[0].TriggerType != "exact" || !cmds[0].CaseSensitive || cmds[0].TriggerText != "Ping" {
		t.Fatalf("custom commands = %+v, err %v", cmds, err)
	}
	pick := findComponent(resp, "gui:ccpick")
	if pick == nil || pick.Type != 3 || len(pick.Options) != 1 || pick.Options[0].Value != "1" {
		t.Fatalf("command picker = %+v", pick)
	}

	// View the command.
	id = e.component(100, "gui:ccpick", "1")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Title, "#1") {
		t.Fatalf("command view = %+v", resp.Embeds)
	}

	// Delete it.
	id = e.component(100, "gui:ccdel:1")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "Deleted custom command `#1`") {
		t.Fatalf("after delete = %q", resp.Embeds[0].Description)
	}
	if cmds, _ := e.b.db.ListCustomCommands(1); len(cmds) != 0 {
		t.Fatalf("custom commands after delete = %+v", cmds)
	}
	if findComponent(resp, "gui:ccpick") != nil {
		t.Error("picker is still shown after deleting the only command")
	}

	// A forged pick of a missing command shows a notice.
	id = e.component(100, "gui:ccpick", "99")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("missing command pick = %q", resp.Embeds[0].Description)
	}

	// A plain member has no access.
	id = e.component(200, "gui:ccadd")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on custom commands got: %+v", resp)
	}

	// A component that does not belong to the GUI is ignored.
	other := newTestEnv(t)
	_ = other.component(100, "other:thing")
	if calls := other.f.callsMatching("POST", "/interactions/"); len(calls) != 0 {
		t.Fatalf("non-GUI component got %d responses, want 0", len(calls))
	}
}

func TestGUIAutorolesClear(t *testing.T) {
	e := newTestEnv(t)
	if _, err := e.db.AddAutorole(1, 7, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.AddAutorole(1, 8, 1); err != nil {
		t.Fatal(err)
	}
	id := e.component(100, "gui:autoroles")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if findComponent(resp, "gui:arclear") == nil {
		t.Fatal("autoroles view is missing the Clear all button")
	}

	id = e.component(100, "gui:arclear")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if ids, _ := e.b.db.ListAutoroles(1); len(ids) != 0 {
		t.Fatalf("autoroles after clear = %v, want none", ids)
	}
	if !strings.Contains(resp.Embeds[0].Description, "Removed 2 autorole") {
		t.Fatalf("after clear = %q", resp.Embeds[0].Description)
	}
	if findComponent(resp, "gui:arclear") != nil {
		t.Error("Clear all button is still shown with no autoroles")
	}

	// A plain member cannot clear autoroles.
	id = e.component(200, "gui:arclear")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on clear got: %+v", resp)
	}
}

func TestGUIAutomodAddAndEdit(t *testing.T) {
	e := newTestEnv(t)

	// Empty list offers Create rule and Back.
	id := e.component(100, "gui:automod")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if findComponent(resp, "gui:amadd") == nil || findComponent(resp, "gui:home") == nil {
		t.Fatal("automod view is missing Create rule or Back")
	}
	if !strings.Contains(resp.Embeds[0].Description, "No AutoMod rules yet") {
		t.Fatalf("empty list description = %q", resp.Embeds[0].Description)
	}

	// Create rule opens a modal with only the rule name field.
	id = e.component(100, "gui:amadd")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:amcreatemodal" || resp.Title != "Create AutoMod rule" {
		t.Fatalf("create rule button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if len(resp.Components) != 1 {
		t.Fatalf("create modal has %d parts, want only the name field", len(resp.Components))
	}
	if in := findComponent(resp, "name"); in == nil || in.Type != 4 {
		t.Fatalf("modal name field = %+v, want type 4", in)
	}
	for _, field := range []string{"words", "allowed_words", "mention_limit", "custom_message"} {
		if findComponent(resp, field) != nil {
			t.Fatalf("create modal still has field %q", field)
		}
	}

	// A missing name shows an error and saves nothing.
	id = e.modal(100, "gui:amcreatemodal", map[string]string{"name": " "})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "Rule name must be") {
		t.Fatalf("bad automod modal gave: %+v", resp)
	}
	if rules, _ := e.b.db.ListAutomodRules(1); len(rules) != 0 {
		t.Fatalf("rules after bad submit = %+v", rules)
	}

	// A valid submit creates a disabled rule with default settings and opens it.
	id = e.modal(100, "gui:amcreatemodal", map[string]string{"name": "badwords"})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Created rule `badwords`") || !strings.Contains(resp.Embeds[0].Description, "Rule status:** Off") {
		t.Fatalf("after create rule = %q", resp.Embeds[0].Description)
	}
	if !strings.Contains(resp.Embeds[0].Title, "badwords") {
		t.Fatalf("create did not open the rule panel: %+v", resp.Embeds[0])
	}
	rule, err := e.b.db.GetAutomodRuleByName(1, "badwords")
	if err != nil {
		t.Fatalf("rule not saved: %v", err)
	}
	cfg := parseAutomodConfig(rule.Config)
	if rule.TriggerType != "multi" || rule.Enabled || !rule.DeleteMessage || rule.Action != "none" || rule.DurationSeconds != 0 || rule.CustomMessage != "" {
		t.Fatalf("stored rule = %+v", rule)
	}
	if len(cfg.Words) != 0 || len(cfg.AllowedWords) != 0 || cfg.MentionLimit != 5 {
		t.Fatalf("stored rule config = %+v", cfg)
	}
	if rule.ExemptRoles != "[]" || rule.ExemptChannels != "[]" {
		t.Fatalf("stored exemptions = %q %q", rule.ExemptRoles, rule.ExemptChannels)
	}
	ruleID := int64String(rule.ID)
	if btn := findComponent(resp, "gui:amtoggle:"+ruleID); btn == nil || btn.Label != "Enable rule" || btn.Style != 3 {
		t.Fatalf("new rule toggle = %+v, want green Enable rule", btn)
	}
	// Its last row is Delete rule, Back, then the module toggle.
	lastRow := resp.Components[len(resp.Components)-1]
	if len(lastRow.Components) != 3 || lastRow.Components[0].CustomID != "gui:amdelete:"+ruleID || lastRow.Components[1].CustomID != "gui:automod" || lastRow.Components[2].CustomID != "gui:modtoggle:automod" {
		t.Fatalf("rule panel last row = %+v, want Delete rule, Back, Enable module", lastRow.Components)
	}

	// A duplicate name is refused.
	id = e.modal(100, "gui:amcreatemodal", map[string]string{"name": "badwords"})
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "already exists") {
		t.Fatalf("duplicate create rule = %q", resp.Embeds[0].Description)
	}

	// Turn the rule on, then open it.
	id = e.component(100, "gui:amtoggle:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "Rule status:** On") {
		t.Fatalf("rule after enable = %q", resp.Embeds[0].Description)
	}
	id = e.component(100, "gui:amrule", ruleID)
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	for _, want := range []string{"Rule status:** On", "Mention limit: 5", "Block message: On", "Custom blocked message: none"} {
		if !strings.Contains(resp.Embeds[0].Description, want) {
			t.Errorf("rule view missing %q: %s", want, resp.Embeds[0].Description)
		}
	}
	for _, btnID := range []string{"gui:amcontent:" + ruleID, "gui:amresponse:" + ruleID, "gui:amexempt:" + ruleID, "gui:amdelete:" + ruleID} {
		if findComponent(resp, btnID) == nil {
			t.Errorf("rule view is missing %s", btnID)
		}
	}

	// Content panel: categories toggle on and off and stay saved.
	id = e.component(100, "gui:amcontent:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Categories on:** none") {
		t.Fatalf("content view before toggles = %q", resp.Embeds[0].Description)
	}
	if btn := findComponent(resp, "gui:amcat:"+ruleID+":profanity"); btn == nil || btn.Style != 4 {
		t.Fatalf("profanity button = %+v, want red off", btn)
	}
	id = e.component(100, "gui:amcat:"+ruleID+":profanity")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Categories on:** Profanity") {
		t.Fatalf("content view after profanity on = %q", resp.Embeds[0].Description)
	}
	if btn := findComponent(resp, "gui:amcat:"+ruleID+":profanity"); btn == nil || btn.Style != 3 {
		t.Fatalf("profanity button after on = %+v, want green on", btn)
	}
	id = e.component(100, "gui:amcat:"+ruleID+":insults")
	_ = interactionResponse(t, e.f, id)
	id = e.component(100, "gui:amcat:"+ruleID+":mentions")
	_ = interactionResponse(t, e.f, id)
	id = e.component(100, "gui:amcat:"+ruleID+":profanity")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "Categories on:** Insults, Mention spam") {
		t.Fatalf("content view after toggles = %q", resp.Embeds[0].Description)
	}

	// Content form renames the rule and saves words, allowed words and the limit.
	id = e.component(100, "gui:amcontentedit:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:amcontentmodal:"+ruleID || resp.Title != "Rule content" {
		t.Fatalf("content edit button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if in := findComponent(resp, "name"); in == nil || in.Value != "badwords" {
		t.Fatalf("content name field = %+v", in)
	}
	if in := findComponent(resp, "mention_limit"); in == nil || in.Value != "5" {
		t.Fatalf("content limit field = %+v", in)
	}
	id = e.modal(100, "gui:amcontentmodal:"+ruleID, map[string]string{
		"name": "badwords2", "words": "foo\nbar*", "allowed_words": "okay", "mention_limit": "7",
	})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Content settings saved.") {
		t.Fatalf("content save notice = %q", resp.Embeds[0].Description)
	}
	rule, err = e.b.db.GetAutomodRuleByID(1, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg = parseAutomodConfig(rule.Config)
	if rule.Name != "badwords2" || len(cfg.Words) != 2 || cfg.Words[0] != "foo" || cfg.Words[1] != "bar*" || len(cfg.AllowedWords) != 1 || cfg.AllowedWords[0] != "okay" || cfg.MentionLimit != 7 || !automodHasCategory(cfg.Categories, "insults") || !automodHasCategory(cfg.Categories, "mentions") || automodHasCategory(cfg.Categories, "profanity") {
		t.Fatalf("rule after content save = %+v, cfg %+v", rule, cfg)
	}

	// Response panel: block toggle, alert channel, time out and custom message.
	id = e.component(100, "gui:amresponse:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if findComponent(resp, "gui:amalert:"+ruleID) == nil || findComponent(resp, "gui:amtimeout:"+ruleID) == nil {
		t.Fatalf("response controls = %+v", resp.Components)
	}
	if btn := findComponent(resp, "gui:amblock:"+ruleID); btn == nil || btn.Label != "Block message: On" || btn.Style != 3 {
		t.Fatalf("block toggle = %+v", btn)
	}
	id = e.component(100, "gui:amblock:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Block message:** Off") {
		t.Fatalf("response after block off = %q", resp.Embeds[0].Description)
	}
	if rule, _ = e.b.db.GetAutomodRuleByID(1, rule.ID); rule.DeleteMessage {
		t.Fatal("block message was not turned off")
	}
	id = e.component(100, "gui:amblock:"+ruleID)
	_ = interactionResponse(t, e.f, id)
	if rule, _ = e.b.db.GetAutomodRuleByID(1, rule.ID); !rule.DeleteMessage {
		t.Fatal("block message was not turned back on")
	}
	id = e.component(100, "gui:amalert:"+ruleID, "11")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Alert:** <#11>") {
		t.Fatalf("response after alert = %q", resp.Embeds[0].Description)
	}
	id = e.component(100, "gui:amtimeout:"+ruleID, "300")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Time out member:** 5m") {
		t.Fatalf("response after timeout = %q", resp.Embeds[0].Description)
	}
	rule, _ = e.b.db.GetAutomodRuleByID(1, rule.ID)
	if rule.AlertChannelID != 11 || rule.Action != "mute" || rule.DurationSeconds != 300 {
		t.Fatalf("response saved rule = %+v", rule)
	}

	// The alert can be sent to the member as a direct message.
	id = e.component(100, "gui:amalert:"+ruleID, "dm")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Alert:** Direct message to member") {
		t.Fatalf("response after DM alert = %q", resp.Embeds[0].Description)
	}
	if rule, _ = e.b.db.GetAutomodRuleByID(1, rule.ID); rule.AlertChannelID != 0 || !parseAutomodConfig(rule.Config).AlertDM {
		t.Fatalf("DM alert saved rule = %+v", rule)
	}
	id = e.component(100, "gui:ammessage:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:ammsgmodal:"+ruleID || resp.Title != "Blocked message" {
		t.Fatalf("message button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if in := findComponent(resp, "message"); in == nil || in.Value != "" {
		t.Fatalf("message field = %+v, want empty", in)
	}
	id = e.modal(100, "gui:ammsgmodal:"+ruleID, map[string]string{"message": "No spam here."})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Custom blocked message:** No spam here.") {
		t.Fatalf("response after message = %q", resp.Embeds[0].Description)
	}
	if rule, _ = e.b.db.GetAutomodRuleByID(1, rule.ID); rule.CustomMessage != "No spam here." {
		t.Fatalf("custom message = %q", rule.CustomMessage)
	}

	// Exemptions panel and form.
	id = e.component(100, "gui:amexempt:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Admins and members with Manage Server are always exempt.") {
		t.Fatalf("exempt view = %q", resp.Embeds[0].Description)
	}
	id = e.component(100, "gui:amexemptedit:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:amexemptmodal:"+ruleID || resp.Title != "Exemptions" {
		t.Fatalf("exempt edit button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if in := findComponent(resp, "exempt_roles"); in == nil || in.Type != 6 {
		t.Fatalf("exempt roles field = %+v", in)
	}
	if in := findComponent(resp, "exempt_channels"); in == nil || in.Type != 8 {
		t.Fatalf("exempt channels field = %+v", in)
	}
	id = e.modalFields(100, "gui:amexemptmodal:"+ruleID, map[string]any{
		"exempt_roles": []int{7, 8}, "exempt_channels": []int{10},
	})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Exemptions saved.") {
		t.Fatalf("exempt save notice = %q", resp.Embeds[0].Description)
	}
	rule, _ = e.b.db.GetAutomodRuleByID(1, rule.ID)
	if len(automodParseIDList(rule.ExemptRoles)) != 2 || len(automodParseIDList(rule.ExemptChannels)) != 1 {
		t.Fatalf("saved exemptions = %q %q", rule.ExemptRoles, rule.ExemptChannels)
	}

	// Missing rules show a notice instead of crashing.
	id = e.component(100, "gui:amopen:999")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("missing rule view = %q", resp.Embeds[0].Description)
	}

	// A plain member cannot create or open rules.
	id = e.component(200, "gui:amadd")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on add rule got: %+v", resp)
	}
	id = e.modal(200, "gui:amcreatemodal", map[string]string{"name": "nope"})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on add rule modal got: %+v", resp)
	}
}

func TestGUIAutomodCategoryEditing(t *testing.T) {
	e := newTestEnv(t)
	rule := &store.AutomodRule{
		CommunityID: 1, Name: "cats", Enabled: true, TriggerType: "multi",
		Config:    `{"categories":["insults"],"mention_limit":5}`,
		Threshold: 1, WindowSeconds: 600, Action: "none", DeleteMessage: true,
		ExemptRoles: "[]", ExemptChannels: "[]", CreatedAt: nowUnix(),
	}
	if err := e.b.db.CreateAutomodRule(rule); err != nil {
		t.Fatal(err)
	}
	ruleID := int64String(rule.ID)

	// Content view lists all categories in a select menu and opens the detail view.
	id := e.component(100, "gui:amcontent:"+ruleID)
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	sel := findComponent(resp, "gui:amcatview")
	if sel == nil || sel.Type != 3 || len(sel.Options) != 5 {
		t.Fatalf("category picker = %+v, want 5 preset categories", sel)
	}
	if btn := findComponent(resp, "gui:amcat:"+ruleID+":insults"); btn == nil || btn.Style != 3 {
		t.Fatalf("insults toggle = %+v, want green on", btn)
	}
	if findComponent(resp, "gui:amcatadd:"+ruleID) == nil {
		t.Fatal("content view is missing Add category")
	}
	id = e.component(100, "gui:amcatview", ruleID+":insults")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if resp.Embeds[0].Title != "Category: Insults" || !strings.Contains(resp.Embeds[0].Description, `\bidiot\b`) {
		t.Fatalf("insults category view = %+v", resp.Embeds[0])
	}
	if findComponent(resp, "gui:amcatedit:"+ruleID+":insults") == nil || findComponent(resp, "gui:amcatreset:"+ruleID+":insults") == nil {
		t.Fatalf("built-in category controls = %+v", resp.Components)
	}
	if findComponent(resp, "gui:amcatdel:"+ruleID+":insults") != nil {
		t.Fatal("built-in category has a delete button")
	}

	// Edit patterns opens a prefilled modal. A bad regex saves nothing.
	id = e.component(100, "gui:amcatedit:"+ruleID+":insults")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:amcatmodal:"+ruleID+":insults" || resp.Title != "Edit category" {
		t.Fatalf("edit patterns button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if in := findComponent(resp, "patterns"); in == nil || !strings.Contains(in.Value, `\bidiot\b`) {
		t.Fatalf("prefilled patterns = %+v", in)
	}
	id = e.modal(100, "gui:amcatmodal:"+ruleID+":insults", map[string]string{"patterns": "("})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || !strings.Contains(resp.Embeds[0].Description, "Invalid regex") {
		t.Fatalf("bad regex reply = %+v", resp)
	}
	if got, _ := e.b.db.GetAutomodRuleByID(1, rule.ID); parseAutomodConfig(got.Config).CategoryPatterns["insults"] != nil {
		t.Fatal("bad regex changed the category patterns")
	}

	// A valid edit saves the new regex patterns.
	id = e.modal(100, "gui:amcatmodal:"+ruleID+":insults", map[string]string{"patterns": `\bfoo\b` + "\n" + `\bbar\b`})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Category saved.") {
		t.Fatalf("category save notice = %q", resp.Embeds[0].Description)
	}
	got, err := e.b.db.GetAutomodRuleByID(1, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg := parseAutomodConfig(got.Config)
	if len(cfg.CategoryPatterns["insults"]) != 2 || cfg.CategoryPatterns["insults"][0] != `\bfoo\b` {
		t.Fatalf("saved insults patterns = %+v", cfg.CategoryPatterns)
	}

	// The edited category blocks only its new patterns, so "idiot" is clean now.
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "you are an idiot")
	if del := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(del) != 0 {
		t.Fatalf("old insult pattern still triggered: %+v", del)
	}
	e.f.resetCalls()
	m := e.sendMessage(10, 2, "sam", "foo bar")
	if del := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", m)); len(del) != 1 {
		t.Fatalf("edited insult pattern delete calls = %d, want 1", len(del))
	}

	// Add a custom category. A bad regex is refused.
	id = e.component(100, "gui:amcatadd:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:amcataddmodal:"+ruleID || resp.Title != "Add category" {
		t.Fatalf("add category button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if findComponent(resp, "name") == nil || findComponent(resp, "patterns") == nil {
		t.Fatalf("add category fields = %+v", resp.Components)
	}
	id = e.modal(100, "gui:amcataddmodal:"+ruleID, map[string]string{"name": "Money spam", "patterns": "["})
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "Invalid regex") {
		t.Fatalf("bad custom regex = %q", resp.Embeds[0].Description)
	}
	if got, _ := e.b.db.GetAutomodRuleByID(1, rule.ID); len(parseAutomodConfig(got.Config).CustomCategories) != 0 {
		t.Fatal("bad custom category was saved")
	}
	id = e.modal(100, "gui:amcataddmodal:"+ruleID, map[string]string{"name": "Money spam", "patterns": `\bfree\s+money\b`})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if resp.Embeds[0].Title != "Category: Money spam" || !strings.Contains(resp.Embeds[0].Description, "created and turned on") {
		t.Fatalf("after add category = %+v", resp.Embeds[0])
	}
	got, _ = e.b.db.GetAutomodRuleByID(1, rule.ID)
	cfg = parseAutomodConfig(got.Config)
	if len(cfg.CustomCategories) != 1 || cfg.CustomCategories[0].Key != "custom1" || !automodHasCategory(cfg.Categories, "custom1") {
		t.Fatalf("custom category config = %+v", cfg)
	}
	if findComponent(resp, "gui:amcatdel:"+ruleID+":custom1") == nil {
		t.Fatal("custom category view is missing Delete category")
	}

	// The custom category blocks a matching message.
	e.f.resetCalls()
	m = e.sendMessage(10, 2, "sam", "get free money now")
	if del := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", m)); len(del) != 1 {
		t.Fatalf("custom category delete calls = %d, want 1", len(del))
	}

	// Content view now lists 6 categories.
	id = e.component(100, "gui:amcontent:"+ruleID)
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if sel := findComponent(resp, "gui:amcatview"); sel == nil || len(sel.Options) != 6 {
		t.Fatalf("category picker after add = %+v", sel)
	}

	// Edit the custom category name and patterns.
	id = e.component(100, "gui:amcatedit:"+ruleID+":custom1")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if in := findComponent(resp, "name"); in == nil || in.Value != "Money spam" {
		t.Fatalf("custom category name field = %+v", in)
	}
	id = e.modal(100, "gui:amcatmodal:"+ruleID+":custom1", map[string]string{"name": "Cash spam", "patterns": `\bcash\b`})
	resp = interactionResponse(t, e.f, id)
	if resp.Embeds[0].Title != "Category: Cash spam" || !strings.Contains(resp.Embeds[0].Description, "Category saved.") {
		t.Fatalf("after edit custom category = %+v", resp.Embeds[0])
	}
	got, _ = e.b.db.GetAutomodRuleByID(1, rule.ID)
	cfg = parseAutomodConfig(got.Config)
	if cfg.CustomCategories[0].Label != "Cash spam" || len(cfg.CustomCategories[0].Patterns) != 1 || cfg.CustomCategories[0].Patterns[0] != `\bcash\b` {
		t.Fatalf("edited custom category = %+v", cfg.CustomCategories)
	}

	// Reset a built-in category back to its defaults.
	id = e.component(100, "gui:amcatreset:"+ruleID+":insults")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "reset to defaults") {
		t.Fatalf("reset category reply = %q", resp.Embeds[0].Description)
	}
	got, _ = e.b.db.GetAutomodRuleByID(1, rule.ID)
	if _, ok := parseAutomodConfig(got.Config).CategoryPatterns["insults"]; ok {
		t.Fatal("reset did not remove the custom insults patterns")
	}

	// Built-in categories cannot be deleted.
	id = e.component(100, "gui:amcatdel:"+ruleID+":insults")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "Built-in categories can be turned off") {
		t.Fatalf("built-in delete reply = %q", resp.Embeds[0].Description)
	}

	// Delete the custom category.
	id = e.component(100, "gui:amcatdel:"+ruleID+":custom1")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Deleted category `Cash spam`") {
		t.Fatalf("delete custom category reply = %q", resp.Embeds[0].Description)
	}
	got, _ = e.b.db.GetAutomodRuleByID(1, rule.ID)
	cfg = parseAutomodConfig(got.Config)
	if len(cfg.CustomCategories) != 0 || automodHasCategory(cfg.Categories, "custom1") {
		t.Fatalf("config after delete custom category = %+v", cfg)
	}

	// A plain member cannot use the category controls.
	for _, action := range []string{"gui:amcatview", "gui:amcatadd:" + ruleID, "gui:amcatedit:" + ruleID + ":insults", "gui:amcatdel:" + ruleID + ":insults", "gui:amcatreset:" + ruleID + ":insults"} {
		id = e.component(200, action, ruleID+":insults")
		resp = interactionResponse(t, e.f, id)
		if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
			t.Fatalf("regular member on %s got: %+v", action, resp)
		}
	}
}

func TestGUIMenuLastRow(t *testing.T) {
	e := newTestEnv(t)

	// Home ends with a Refresh row and has no module toggle.
	id := e.component(100, "gui:home")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	last := resp.Components[len(resp.Components)-1]
	if len(last.Components) != 1 || last.Components[0].CustomID != "gui:home" || last.Components[0].Label != "Refresh" {
		t.Fatalf("home last row = %+v, want only Refresh", last.Components)
	}

	// Every module panel ends with optional action, Back, then the module toggle.
	for _, m := range moduleDefs {
		id = e.component(100, "gui:"+m.Action)
		resp = interactionResponse(t, e.f, id)
		validateComponents(t, resp.Components)
		if len(resp.Components) == 0 {
			t.Errorf("panel %s has no rows", m.Key)
			continue
		}
		last = resp.Components[len(resp.Components)-1]
		n := len(last.Components)
		if n < 2 || n > 3 {
			t.Errorf("panel %s last row has %d buttons: %+v", m.Key, n, last.Components)
			continue
		}
		if last.Components[n-1].CustomID != "gui:modtoggle:"+m.Key || last.Components[n-2].CustomID != "gui:home" || last.Components[n-2].Label != "Back" {
			t.Errorf("panel %s last row = %+v, want action (optional), Back, module toggle", m.Key, last.Components)
		}
		for i := 0; i < len(resp.Components)-1; i++ {
			for _, c := range resp.Components[i].Components {
				if strings.HasPrefix(c.CustomID, "gui:modtoggle:") {
					t.Errorf("panel %s has a module toggle above the last row", m.Key)
				}
			}
		}
	}
}

func TestGUICustomCommandEditAndToggle(t *testing.T) {
	e := newTestEnv(t)
	if err := e.db.AddCustomCommand(&store.CustomCommand{
		CommunityID: 1, TriggerType: "startswith", TriggerText: "hello",
		Response: "Hi {{.User.Mention}}", Enabled: true, CreatedAt: time.Now().Unix(),
	}); err != nil {
		t.Fatal(err)
	}

	// The command view offers edit and disable.
	id := e.component(100, "gui:ccpick", "1")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if btn := findComponent(resp, "gui:cctoggle:1"); btn == nil || btn.Label != "Disable" || btn.Style != 4 {
		t.Fatalf("toggle button = %+v, want Disable (style 4)", btn)
	}
	if findComponent(resp, "gui:ccedit:1") == nil {
		t.Fatal("command view is missing the Edit command button")
	}

	// Disable, then check the list, then enable again.
	id = e.component(100, "gui:cctoggle:1")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	cc, err := e.db.GetCustomCommand(1, 1)
	if err != nil || cc.Enabled {
		t.Fatalf("command after toggle = %+v, err %v", cc, err)
	}
	if !strings.Contains(resp.Embeds[0].Description, "disabled") {
		t.Fatalf("after disable = %q", resp.Embeds[0].Description)
	}
	if btn := findComponent(resp, "gui:cctoggle:1"); btn == nil || btn.Label != "Enable" || btn.Style != 3 {
		t.Fatalf("toggle button after disable = %+v, want Enable (style 3)", btn)
	}
	id = e.component(100, "gui:cc")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "disabled") {
		t.Fatalf("list does not show disabled state: %q", resp.Embeds[0].Description)
	}
	id = e.component(100, "gui:cctoggle:1")
	resp = interactionResponse(t, e.f, id)
	if got, _ := e.db.GetCustomCommand(1, 1); !got.Enabled {
		t.Fatal("command was not enabled again")
	}

	// Edit opens a prefilled modal.
	id = e.component(100, "gui:ccedit:1")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:cceditmodal:1" || resp.Title != "Edit custom command" {
		t.Fatalf("edit button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if in := findComponent(resp, "type"); in == nil || in.Type != 21 || defaultOptionValue(in.Options) != "startswith" {
		t.Fatalf("edit type field = %+v, want radio with startswith selected", in)
	}
	if in := findComponent(resp, "case_sensitive"); in == nil || in.Type != 23 || (in.Default != nil && *in.Default) {
		t.Fatalf("edit case sensitive field = %+v, want an unchecked checkbox", in)
	}
	if in := findComponent(resp, "trigger"); in == nil || in.Value != "hello" {
		t.Fatalf("edit trigger field = %+v", in)
	}
	if in := findComponent(resp, "response"); in == nil || in.Value != "Hi {{.User.Mention}}" {
		t.Fatalf("edit response field = %+v", in)
	}

	// A bad type keeps the old values.
	id = e.modal(100, "gui:cceditmodal:1", map[string]string{"type": "bogus", "trigger": "x", "response": "y"})
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "Trigger type must be") {
		t.Fatalf("bad edit gave: %q", resp.Embeds[0].Description)
	}
	if got, _ := e.db.GetCustomCommand(1, 1); got.TriggerText != "hello" || got.TriggerType != "startswith" {
		t.Fatalf("command changed after bad edit: %+v", got)
	}

	// A valid edit saves the new fields.
	id = e.modalFields(100, "gui:cceditmodal:1", map[string]any{"type": "exact", "case_sensitive": true, "trigger": "Ping", "response": "pong {{.User.Username}}"})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Saved custom command `#1`") {
		t.Fatalf("after edit = %q", resp.Embeds[0].Description)
	}
	cc, err = e.db.GetCustomCommand(1, 1)
	if err != nil || cc.TriggerType != "exact" || !cc.CaseSensitive || cc.TriggerText != "Ping" || cc.Response != "pong {{.User.Username}}" {
		t.Fatalf("edited command = %+v, err %v", cc, err)
	}

	// Editing a missing command shows a notice.
	id = e.component(100, "gui:ccedit:99")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("edit missing command = %q", resp.Embeds[0].Description)
	}
	id = e.modal(100, "gui:cceditmodal:99", map[string]string{"type": "exact", "trigger": "x", "response": "y"})
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("edit missing command modal = %q", resp.Embeds[0].Description)
	}

	// A plain member cannot toggle or edit.
	id = e.component(200, "gui:cctoggle:1")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on toggle got: %+v", resp)
	}
	id = e.component(200, "gui:ccedit:1")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on edit got: %+v", resp)
	}
	id = e.modal(200, "gui:cceditmodal:1", map[string]string{"type": "exact", "trigger": "x", "response": "y"})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on edit modal got: %+v", resp)
	}
}
