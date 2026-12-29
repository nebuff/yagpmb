package mooted

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestModalComponentJSON(t *testing.T) {
	one := 1
	resp := InteractionResponse{
		Type:     "modal",
		CustomID: "gui:test",
		Title:    "Test",
		Components: []Component{
			{
				Type:        18,
				Label:       "Role",
				Description: "Pick a role.",
				Field: &ComponentChild{
					Type: 6, CustomID: "role", Placeholder: "Choose a role",
					MinValues: &one, MaxValues: &one,
				},
			},
			{
				Type:  18,
				Label: "Channel",
				Field: &ComponentChild{Type: 8, CustomID: "channel", ChannelTypes: []string{"text"}},
			},
			{
				Type:  18,
				Label: "Exclusive",
				Field: &ComponentChild{Type: 21, CustomID: "exclusive", Options: []SelectOption{
					{Label: "Off", Value: "off", Default: true},
					{Label: "On", Value: "on"},
				}},
			},
		},
	}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Components []map[string]json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Components) != 3 {
		t.Fatalf("modal JSON = %s, want 3 parts", data)
	}
	for i, part := range decoded.Components {
		if _, ok := part["components"]; ok {
			t.Errorf("part %d has a components array; modal parts must put the field in component", i)
		}
		if _, ok := part["component"]; !ok {
			t.Errorf("part %d has no component field: %s", i, data)
		}
		if _, ok := part["label"]; !ok {
			t.Errorf("part %d has no label: %s", i, data)
		}
	}
	for _, want := range []string{`"type":6`, `"type":8`, `"channel_types":["text"]`, `"type":21`, `"default":true`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("modal JSON is missing %s: %s", want, data)
		}
	}
}

func TestSendMessageComponentsJSON(t *testing.T) {
	msg := SendMessage{
		Content: "Giveaway",
		Embeds:  []Embed{{Title: "Prize"}},
		Components: []Component{{
			Type: 1,
			Components: []ComponentChild{{
				Type: 2, Style: 3, Label: "Enter giveaway", CustomID: "giveaway:enter:1",
			}},
		}},
	}
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Components []Component `json:"components"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Components) != 1 || len(decoded.Components[0].Components) != 1 {
		t.Fatalf("message JSON = %s, want one row with one button", data)
	}
	btn := decoded.Components[0].Components[0]
	if btn.CustomID != "giveaway:enter:1" || btn.Label != "Enter giveaway" || btn.Style != 3 {
		t.Fatalf("decoded button = %+v", btn)
	}
	for _, want := range []string{`"components":[{"type":1`, `"custom_id":"giveaway:enter:1"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("message JSON is missing %s: %s", want, data)
		}
	}
}

func TestInteractionFormFields(t *testing.T) {
	raw := `{
		"id": "int_1", "type": "MODAL_SUBMIT", "customId": "gui:test",
		"values": [12, "13"],
		"fields": {
			"name": "roles",
			"channel": [10],
			"role": [7],
			"empty_role": [],
			"exclusive": "on",
			"case_sensitive": true,
			"count": 3
		}
	}`
	var in Interaction
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	if got := in.FieldString("name"); got != "roles" {
		t.Errorf("FieldString(name) = %q, want roles", got)
	}
	if got := in.FieldString("channel"); got != "10" {
		t.Errorf("FieldString(channel) = %q, want 10", got)
	}
	if got := in.FieldString("exclusive"); got != "on" {
		t.Errorf("FieldString(exclusive) = %q, want on", got)
	}
	if got := in.FieldString("count"); got != "3" {
		t.Errorf("FieldString(count) = %q, want 3", got)
	}
	if id, ok := in.FieldID("role"); !ok || id != 7 {
		t.Errorf("FieldID(role) = %d, %v, want 7, true", id, ok)
	}
	if got := in.FieldString("empty_role"); got != "" {
		t.Errorf("FieldString(empty_role) = %q, want empty", got)
	}
	if id, ok := in.FieldID("empty_role"); ok || id != 0 {
		t.Errorf("FieldID(empty_role) = %d, %v, want 0, false", id, ok)
	}
	if v, ok := in.FieldBool("case_sensitive"); !ok || !v {
		t.Errorf("FieldBool(case_sensitive) = %v, %v, want true, true", v, ok)
	}
	if len(in.Values) != 2 || in.Values[0] != "12" || in.Values[1] != "13" {
		t.Errorf("Values = %v, want [12 13]", in.Values)
	}
}
