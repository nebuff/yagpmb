package bot

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

func (b *Bot) registerVoiceRoles() {
	b.addCommand(&Command{
		Name: "voicerole", Category: "Voice roles",
		Description: "Gives roles while a member is in a voice channel. Add, remove or list voice role rules.",
		Permissions: []string{"manageRoles", "manageCommunity"},
		Run:         (*Bot).cmdVoiceRole,
	})
}

func (b *Bot) cmdVoiceRole(c *CmdCtx) error {
	sub := "list"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "list", "ls":
		rules, err := b.db.ListVoiceRoles(c.CommunityID)
		if err != nil {
			return err
		}
		if len(rules) == 0 {
			b.reply(c, "No voice role rules yet. Add one with `/voicerole add channel:<#voice> role:<@role>`.")
			return nil
		}
		names := b.roleNamesMap(c.CommunityID)
		var sb strings.Builder
		fmt.Fprintf(&sb, "**Voice roles** (%d)\n", len(rules))
		for _, r := range rules {
			roleLabel := mentionRole(r.RoleID)
			if n := names[r.RoleID]; n != "" {
				roleLabel += " (" + n + ")"
			}
			fmt.Fprintf(&sb, "• %s → %s\n", mentionChannel(r.ChannelID), roleLabel)
		}
		b.reply(c, truncate(sb.String(), 4000))
		return nil
	case "add", "set":
		if len(c.Args) < 3 {
			b.reply(c, "Usage: `"+slashSubUsage("voicerole", "add")+"`")
			return nil
		}
		ch, err := b.findVoiceChannel(c.CommunityID, c.Args[1])
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		role, err := b.resolveRole(c.CommunityID, []string{c.Args[2]})
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		if err := b.checkAssignableRole(c.CommunityID, role); err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		added, err := b.db.AddVoiceRole(&store.VoiceRole{CommunityID: c.CommunityID, ChannelID: ch.ID, RoleID: role.ID, CreatedAt: nowUnix()})
		if err != nil {
			return err
		}
		if !added {
			b.reply(c, "That voice role rule already exists.")
			return nil
		}
		b.reply(c, fmt.Sprintf("✅ Members in %s now get %s.", mentionChannel(ch.ID), mentionRole(role.ID)))
		return nil
	case "remove", "del", "delete", "rm":
		if len(c.Args) < 3 {
			b.reply(c, "Usage: `"+slashSubUsage("voicerole", "remove")+"`")
			return nil
		}
		ch, err := b.findVoiceChannel(c.CommunityID, c.Args[1])
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		role, err := b.resolveRole(c.CommunityID, []string{c.Args[2]})
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		removed, err := b.db.RemoveVoiceRole(c.CommunityID, ch.ID, role.ID)
		if err != nil {
			return err
		}
		if !removed {
			b.reply(c, "That voice role rule was not found.")
			return nil
		}
		b.reply(c, fmt.Sprintf("✅ Removed voice role %s for %s.", mentionRole(role.ID), mentionChannel(ch.ID)))
		return nil
	case "clear", "reset":
		rules, err := b.db.ListVoiceRoles(c.CommunityID)
		if err != nil {
			return err
		}
		for _, r := range rules {
			if _, err := b.db.RemoveVoiceRole(c.CommunityID, r.ChannelID, r.RoleID); err != nil {
				return err
			}
		}
		b.reply(c, fmt.Sprintf("✅ Removed %d voice role rule(s).", len(rules)))
		return nil
	case "help":
		b.reply(c, "**Voice roles**\n`/voicerole add channel:<#voice> role:<@role>` — give a role while in that voice channel\n`/voicerole remove channel:<#voice> role:<@role>`\n`/voicerole list`\n`/voicerole clear`")
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand. Use `add`, `remove`, `list`, `clear` or `help`.")
		return nil
	}
}

func (b *Bot) findVoiceChannel(communityID int64, arg string) (*mooted.Channel, error) {
	ch, err := b.findChannel(communityID, arg)
	if err != nil {
		return nil, err
	}
	if ch.Kind != "" && ch.Kind != "voice" {
		return nil, fmt.Errorf("channel %s is not a voice channel", mentionChannel(ch.ID))
	}
	return ch, nil
}

// handleVoiceStateUpdate logs voice joins and leaves and applies voice roles.
func (b *Bot) handleVoiceStateUpdate(ev mooted.Event) {
	var data mooted.VoiceStateUpdateEvent
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		b.log.Debug("could not decode VOICE_STATE_UPDATE", "err", err)
		return
	}
	if data.CommunityID == 0 || data.UserID == 0 {
		return
	}
	if b.me != nil && data.UserID == b.me.ID {
		return
	}
	var prev, cur int64
	if data.PreviousChannelID != nil {
		prev = *data.PreviousChannelID
	}
	if data.ChannelID != nil {
		cur = *data.ChannelID
	}
	if prev == cur {
		return
	}

	// Voice logs.
	if prev != 0 {
		b.logEvent(data.CommunityID, "voice", mooted.Embed{
			Title:       "Left voice",
			Description: fmt.Sprintf("🔇 %s left %s.", mentionUser(data.UserID), mentionChannel(prev)),
			Color:       mooted.Ptr(0x99aab5),
			Footer:      &mooted.EmbedFooter{Text: "User ID: " + int64String(data.UserID)},
		})
	}
	if cur != 0 {
		b.logEvent(data.CommunityID, "voice", mooted.Embed{
			Title:       "Joined voice",
			Description: fmt.Sprintf("🔊 %s joined %s.", mentionUser(data.UserID), mentionChannel(cur)),
			Color:       mooted.Ptr(0x62c65f),
			Footer:      &mooted.EmbedFooter{Text: "User ID: " + int64String(data.UserID)},
		})
	}

	// Voice roles.
	if !b.moduleActive(data.CommunityID, "voiceroles") {
		return
	}
	prevRoles, err := b.db.VoiceRolesForChannel(data.CommunityID, prev)
	if prev == 0 || err != nil {
		prevRoles = nil
	}
	curRoles, err := b.db.VoiceRolesForChannel(data.CommunityID, cur)
	if cur == 0 || err != nil {
		curRoles = nil
	}
	if len(prevRoles) == 0 && len(curRoles) == 0 {
		return
	}
	wantCur := make(map[int64]bool, len(curRoles))
	for _, id := range curRoles {
		wantCur[id] = true
	}
	for _, id := range prevRoles {
		if wantCur[id] {
			continue
		}
		if err := b.api.RemoveMemberRole(b.ctx(), data.CommunityID, data.UserID, id); err != nil && !isNotFound(err) {
			b.log.Warn("could not remove voice role", "community_id", data.CommunityID, "user_id", data.UserID, "role_id", id, "err", err)
		}
	}
	for _, id := range curRoles {
		if err := b.api.AddMemberRole(b.ctx(), data.CommunityID, data.UserID, id); err != nil {
			b.log.Warn("could not add voice role", "community_id", data.CommunityID, "user_id", data.UserID, "role_id", id, "err", err)
		}
	}
	b.cache.InvalidateMember(data.CommunityID, data.UserID)
}
