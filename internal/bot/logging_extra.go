package bot

import (
	"encoding/json"
	"fmt"

	"github.com/nebuff/mooted-go"
)

// Extra logging: channel, role and ban events. Voice logging lives with voice
// roles. Each handler posts an embed when the matching log channel is set.

func (b *Bot) handleChannelEvent(kind string, data *mooted.ChannelEvent) {
	if data == nil || data.CommunityID == 0 || data.ID == 0 {
		return
	}
	if kind == "CHANNEL_DELETE" {
		if t, err := b.db.GetTicketByChannel(data.CommunityID, data.ID); err == nil && t != nil {
			_, _ = b.db.CloseTicket(data.CommunityID, t.ID, 0, nowUnix())
		}
	}
	title := "Channel Created"
	color := 0x62c65f
	verb := "created"
	switch kind {
	case "CHANNEL_UPDATE":
		title, color, verb = "Channel Updated", 0xfaa61a, "updated"
	case "CHANNEL_DELETE":
		title, color, verb = "Channel Deleted", 0xed4245, "deleted"
	}
	name := data.Name
	if name == "" {
		name = "channel"
	}
	label := mentionChannel(data.ID) + " (**" + truncate(name, 80) + "**)"
	embed := mooted.Embed{
		Title:       title,
		Description: fmt.Sprintf("Channel %s %s.", label, verb),
		Color:       mooted.Ptr(color),
		Fields: []mooted.EmbedField{
			{Name: "ID", Value: int64String(data.ID), Inline: true},
		},
		Footer: &mooted.EmbedFooter{Text: "Channel ID: " + int64String(data.ID)},
	}
	if data.Kind != "" {
		embed.Fields = append(embed.Fields, mooted.EmbedField{Name: "Kind", Value: data.Kind, Inline: true})
	}
	if kind == "CHANNEL_UPDATE" && data.Previous != nil {
		if data.Previous.Name != "" && data.Previous.Name != data.Name {
			embed.Fields = append(embed.Fields,
				mooted.EmbedField{Name: "Name before", Value: truncate(data.Previous.Name, 256), Inline: true},
				mooted.EmbedField{Name: "Name after", Value: truncate(data.Name, 256), Inline: true})
		}
		if data.Previous.Topic != data.Topic {
			embed.Fields = append(embed.Fields,
				mooted.EmbedField{Name: "Topic before", Value: truncate(emptyDash(data.Previous.Topic), 1024)},
				mooted.EmbedField{Name: "Topic after", Value: truncate(emptyDash(data.Topic), 1024)})
		}
		if data.Previous.Slowmode != data.Slowmode {
			embed.Fields = append(embed.Fields,
				mooted.EmbedField{Name: "Slowmode before", Value: fmt.Sprintf("%ds", data.Previous.Slowmode), Inline: true},
				mooted.EmbedField{Name: "Slowmode after", Value: fmt.Sprintf("%ds", data.Slowmode), Inline: true})
		}
	}
	b.logEvent(data.CommunityID, "channels", embed)
}

func emptyDash(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

func (b *Bot) handleRoleEvent(kind string, data *mooted.RoleEvent) {
	if data == nil || data.CommunityID == 0 || data.ID == 0 {
		return
	}
	title := "Role Created"
	color := 0x62c65f
	verb := "created"
	switch kind {
	case "ROLE_UPDATE":
		title, color, verb = "Role Updated", 0xfaa61a, "updated"
	case "ROLE_DELETE":
		title, color, verb = "Role Deleted", 0xed4245, "deleted"
	}
	embed := mooted.Embed{
		Title:       title,
		Description: fmt.Sprintf("Role %s (**%s**) %s.", mentionRole(data.ID), truncate(data.Name, 80), verb),
		Color:       mooted.Ptr(color),
		Fields: []mooted.EmbedField{
			{Name: "ID", Value: int64String(data.ID), Inline: true},
		},
		Footer: &mooted.EmbedFooter{Text: "Role ID: " + int64String(data.ID)},
	}
	if data.Color != "" {
		embed.Fields = append(embed.Fields, mooted.EmbedField{Name: "Colour", Value: data.Color, Inline: true})
	}
	if kind == "ROLE_UPDATE" && data.Previous != nil {
		if data.Previous.Name != "" && data.Previous.Name != data.Name {
			embed.Fields = append(embed.Fields,
				mooted.EmbedField{Name: "Name before", Value: truncate(data.Previous.Name, 256), Inline: true},
				mooted.EmbedField{Name: "Name after", Value: truncate(data.Name, 256), Inline: true})
		}
		if data.Previous.Color != "" && data.Previous.Color != data.Color {
			embed.Fields = append(embed.Fields,
				mooted.EmbedField{Name: "Colour before", Value: data.Previous.Color, Inline: true},
				mooted.EmbedField{Name: "Colour after", Value: emptyDash(data.Color), Inline: true})
		}
	}
	b.logEvent(data.CommunityID, "roles", embed)
}

func (b *Bot) handleBanEvent(add bool, ev mooted.Event) {
	var data mooted.MemberBanEvent
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		return
	}
	if data.CommunityID == 0 || data.UserID == 0 {
		return
	}
	title := "Member Unbanned"
	color := 0x62c65f
	text := "was unbanned from the community"
	if add {
		title = "Member Banned"
		color = 0xd64848
		text = "was banned from the community"
	}
	embed := mooted.Embed{
		Title:       title,
		Description: fmt.Sprintf("🔨 %s %s.", mentionUser(data.UserID), text),
		Color:       mooted.Ptr(color),
		Footer:      &mooted.EmbedFooter{Text: "User ID: " + int64String(data.UserID)},
	}
	b.logEvent(data.CommunityID, "bans", embed)
}
