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
	for _, cid := range []string{"gui:logs", "gui:autoroles", "gui:automod", "gui:cc", "gui:home"} {
		if findComponent(resp, cid) == nil {
			t.Errorf("home panel is missing control %q", cid)
		}
	}
	fields := map[string]string{}
	for _, f := range resp.Embeds[0].Fields {
		fields[f.Name] = f.Value
	}
	if fields["Mod log"] != "off" || fields["Join logs"] != "off" || fields["Autoroles"] != "none" || fields["Automod"] != "none" || fields["Custom commands"] != "0" {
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
	if pick := findComponent(resp, "gui:logpick"); pick == nil || pick.Type != 3 || len(pick.Options) != 5 {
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
	if settings.LogJoinChannel != 0 || !strings.Contains(resp.Embeds[0].Description, "❌") {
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
	if sel == nil || sel.Type != 3 || len(sel.Options) != 1 || sel.Options[0].Value != "badwords" {
		t.Fatalf("rule picker = %+v", sel)
	}

	// Open the rule.
	id = e.component(100, "gui:amrule", "badwords")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Title, "badwords") || !strings.Contains(resp.Embeds[0].Description, "State:** on") {
		t.Fatalf("rule view = %+v", resp.Embeds)
	}
	if findComponent(resp, "gui:amtoggle:badwords") == nil || findComponent(resp, "gui:amdel:badwords") == nil {
		t.Fatalf("rule view controls = %+v", resp.Components)
	}

	// Disable the rule.
	id = e.component(100, "gui:amtoggle:badwords")
	resp = interactionResponse(t, e.f, id)
	got, err := e.b.db.GetAutomodRuleByName(1, "badwords")
	if err != nil || got.Enabled {
		t.Fatalf("rule after toggle: %+v, err %v", got, err)
	}
	if !strings.Contains(resp.Embeds[0].Description, "State:** off") {
		t.Fatalf("rule view after toggle = %+v", resp.Embeds)
	}
	if btn := findComponent(resp, "gui:amtoggle:badwords"); btn == nil || btn.Label != "Enable" || btn.Style != 3 {
		t.Fatalf("toggle button after disable = %+v, want Enable (style 3)", btn)
	}

	// Enable it again.
	id = e.component(100, "gui:amtoggle:badwords")
	resp = interactionResponse(t, e.f, id)
	if got, _ := e.b.db.GetAutomodRuleByName(1, "badwords"); !got.Enabled {
		t.Fatal("rule was not enabled again")
	}
	if btn := findComponent(resp, "gui:amtoggle:badwords"); btn == nil || btn.Label != "Disable" || btn.Style != 4 {
		t.Fatalf("toggle button after enable = %+v, want Disable (style 4)", btn)
	}

	// Delete the rule.
	id = e.component(100, "gui:amdel:badwords")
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
	id = e.component(100, "gui:amdel:badwords")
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
	if in := findComponent(resp, "type"); len(in.Options) != 4 {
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

	// The rule list offers Add rule.
	id := e.component(100, "gui:automod")
	resp := interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if findComponent(resp, "gui:amadd") == nil {
		t.Fatal("automod view is missing the Add rule button")
	}

	// Add rule opens a modal form.
	id = e.component(100, "gui:amadd")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:ammodal" || resp.Title != "Add automod rule" {
		t.Fatalf("add rule button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	for field, wantType := range map[string]int{"name": 4, "type": 21, "settings": 4} {
		if in := findComponent(resp, field); in == nil || in.Type != wantType {
			t.Fatalf("modal field %q = %+v, want type %d", field, in, wantType)
		}
	}
	if in := findComponent(resp, "type"); len(in.Options) != 6 {
		t.Fatalf("trigger type options = %+v, want 6", in.Options)
	}

	// A bad submit shows an error and saves nothing.
	id = e.modal(100, "gui:ammodal", map[string]string{"name": "badwords", "type": "words", "settings": ""})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "update" || len(resp.Embeds) != 1 || !strings.Contains(resp.Embeds[0].Description, "needs a list") {
		t.Fatalf("bad automod modal gave: %+v", resp)
	}
	if rules, _ := e.b.db.ListAutomodRules(1); len(rules) != 0 {
		t.Fatalf("rules after bad submit = %+v", rules)
	}

	// A valid submit saves the rule.
	id = e.modal(100, "gui:ammodal", map[string]string{
		"name": "badwords", "type": "words",
		"settings": "words=bad,ugly threshold=2 window=1h action=mute duration=5m",
	})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Added rule `badwords`") {
		t.Fatalf("after add rule = %q", resp.Embeds[0].Description)
	}
	rule, err := e.b.db.GetAutomodRuleByName(1, "badwords")
	if err != nil {
		t.Fatalf("rule not saved: %v", err)
	}
	if rule.TriggerType != "words" || rule.Threshold != 2 || rule.WindowSeconds != 3600 || rule.Action != "mute" || rule.DurationSeconds != 300 || !rule.Enabled {
		t.Fatalf("stored rule = %+v", rule)
	}

	// A duplicate name is refused.
	id = e.modal(100, "gui:ammodal", map[string]string{"name": "badwords", "type": "words", "settings": "words=x"})
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "already exists") {
		t.Fatalf("duplicate add rule = %q", resp.Embeds[0].Description)
	}

	// The rule view offers Edit rule, and the edit form is prefilled.
	id = e.component(100, "gui:amrule", "badwords")
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if findComponent(resp, "gui:amedit:badwords") == nil {
		t.Fatal("rule view is missing the Edit rule button")
	}
	id = e.component(100, "gui:amedit:badwords")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "modal" || resp.CustomID != "gui:amemodal:badwords" || resp.Title != "Edit automod rule" {
		t.Fatalf("edit rule button gave: %+v", resp)
	}
	validateComponents(t, resp.Components)
	if in := findComponent(resp, "type"); in == nil || in.Type != 21 || defaultOptionValue(in.Options) != "words" {
		t.Fatalf("edit type field = %+v, want radio with words selected", in)
	}
	if in := findComponent(resp, "settings"); in == nil || !strings.Contains(in.Value, "words=bad,ugly") || !strings.Contains(in.Value, "threshold=2") {
		t.Fatalf("edit settings field = %+v", in)
	}

	// Disable the rule, then edit it: the rule stays disabled.
	id = e.component(100, "gui:amtoggle:badwords")
	resp = interactionResponse(t, e.f, id)
	if got, _ := e.b.db.GetAutomodRuleByName(1, "badwords"); got.Enabled {
		t.Fatal("rule was not disabled")
	}
	id = e.modal(100, "gui:amemodal:badwords", map[string]string{
		"type": "words", "settings": "words=foo threshold=3 window=2h action=kick delete=off",
	})
	resp = interactionResponse(t, e.f, id)
	validateComponents(t, resp.Components)
	if !strings.Contains(resp.Embeds[0].Description, "Saved rule `badwords`") {
		t.Fatalf("after edit rule = %q", resp.Embeds[0].Description)
	}
	rule, err = e.b.db.GetAutomodRuleByName(1, "badwords")
	if err != nil {
		t.Fatalf("rule not found after edit: %v", err)
	}
	if rule.Enabled {
		t.Error("edit turned a disabled rule back on")
	}
	if rule.Threshold != 3 || rule.WindowSeconds != 7200 || rule.Action != "kick" || rule.DeleteMessage || rule.DurationSeconds != 0 {
		t.Fatalf("edited rule = %+v", rule)
	}
	if !strings.Contains(rule.Config, `"foo"`) || strings.Contains(rule.Config, `"bad"`) {
		t.Fatalf("edited rule config = %s", rule.Config)
	}

	// Editing a missing rule shows a notice.
	id = e.component(100, "gui:amedit:missing")
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("edit missing rule = %q", resp.Embeds[0].Description)
	}
	id = e.modal(100, "gui:amemodal:missing", map[string]string{"type": "words", "settings": "words=x"})
	resp = interactionResponse(t, e.f, id)
	if !strings.Contains(resp.Embeds[0].Description, "no longer exists") {
		t.Fatalf("edit missing rule modal = %q", resp.Embeds[0].Description)
	}

	// A plain member cannot open the add form or submit it.
	id = e.component(200, "gui:amadd")
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on add rule got: %+v", resp)
	}
	id = e.modal(200, "gui:ammodal", map[string]string{"name": "nope", "type": "caps"})
	resp = interactionResponse(t, e.f, id)
	if resp.Type != "reply" || !resp.Ephemeral || !strings.Contains(resp.Content, "permission") {
		t.Fatalf("regular member on add rule modal got: %+v", resp)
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
