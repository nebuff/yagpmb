package bot

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

// Extra moderation commands: clearwarnings, editwarn, topwarnings, reason,
// report, whois, usernames, nicknames, timeout/removetimeout aliases and
// undelete.

func (b *Bot) registerModerationExtra() {
	b.addCommand(&Command{
		Name: "clearwarnings", Category: "Moderation",
		Description: "Clears all warnings of a member.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdClearWarnings,
	})
	b.addCommand(&Command{
		Name: "editwarn", Category: "Moderation",
		Description: "Changes the reason of a saved warning.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdEditWarn,
	})
	b.addCommand(&Command{
		Name: "topwarnings", Category: "Moderation",
		Description: "Shows members with the most warnings.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdTopWarnings,
	})
	b.addCommand(&Command{
		Name: "reason", Category: "Moderation",
		Description: "Sets the reason of a mod log case.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdReason,
	})
	b.addCommand(&Command{
		Name: "report", Category: "Moderation",
		Description: "Reports a message to the moderators.",
		Run:         (*Bot).cmdReport,
	})
	b.addCommand(&Command{
		Name: "whois", Category: "Moderation",
		Description: "Shows a member's names, roles, warnings, notes and recent mod actions.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdWhois,
	})
	b.addCommand(&Command{
		Name: "usernames", Category: "Moderation",
		Description: "Shows saved usernames of a member.",
		Permissions: []string{"manageMessages"},
		Run:         func(b *Bot, c *CmdCtx) error { return b.cmdNameHistory(c, "username") },
	})
	b.addCommand(&Command{
		Name: "nicknames", Category: "Moderation",
		Description: "Shows saved nicknames of a member.",
		Permissions: []string{"manageMessages"},
		Run:         func(b *Bot, c *CmdCtx) error { return b.cmdNameHistory(c, "nickname") },
	})
	b.addCommand(&Command{
		Name: "timeout", Category: "Moderation",
		Description: "Times a member out (alias of /mute).",
		Permissions: []string{"moderateMembers"},
		Run:         (*Bot).cmdMute,
	})
	b.addCommand(&Command{
		Name: "removetimeout", Category: "Moderation",
		Description: "Removes a member's timeout (alias of /unmute).",
		Permissions: []string{"moderateMembers"},
		Run:         (*Bot).cmdUnmute,
	})
	b.addCommand(&Command{
		Name: "undelete", Category: "Moderation",
		Description: "Shows or reposts recently deleted messages saved by the bot.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdUndelete,
	})
}

func (b *Bot) cmdClearWarnings(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("clearwarnings")+"`")
		return nil
	}
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	n, err := b.db.ClearWarnings(c.CommunityID, m.ID)
	if err != nil {
		return err
	}
	if n == 0 {
		b.reply(c, fmt.Sprintf("%s has no warnings.", mentionUser(m.ID)))
		return nil
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if reason == "" {
		reason = fmt.Sprintf("Cleared %d warnings", n)
	}
	b.logModAction(c.CommunityID, "clearwarns", m.ID, memberDisplayName(m), c.Author.ID, authorName(c.Author), reason, 0)
	b.reply(c, fmt.Sprintf("👌 Cleared %d warning(s) from %s.", n, mentionUser(m.ID)))
	return nil
}

func (b *Bot) cmdEditWarn(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashUsageFor("editwarn")+"`")
		return nil
	}
	id, err := strconv.ParseInt(c.Args[0], 10, 64)
	if err != nil || id < 1 {
		b.reply(c, "❌ Warning ID must be a number.")
		return nil
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if reason == "" {
		b.reply(c, "❌ Give the new warning reason.")
		return nil
	}
	updated, err := b.db.UpdateWarning(c.CommunityID, id, reason)
	if err != nil {
		return err
	}
	if !updated {
		b.reply(c, fmt.Sprintf("Could not find warning with ID `%d`.", id))
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Warning `#%d` reason changed to: %s", id, truncate(reason, 500)))
	return nil
}

func (b *Bot) cmdTopWarnings(c *CmdCtx) error {
	limit := 10
	if len(c.Args) > 0 {
		if n, err := strconv.Atoi(c.Args[0]); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 25 {
		limit = 25
	}
	rows, err := b.db.ListTopWarnings(c.CommunityID, limit)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		b.reply(c, "No warnings have been saved yet.")
		return nil
	}
	var sb strings.Builder
	sb.WriteString("⚠ **Members with the most warnings**\n")
	for i, row := range rows {
		fmt.Fprintf(&sb, "`#%d` %s — %d warning(s)\n", i+1, mentionUser(row.UserID), row.Count)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdReason(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashUsageFor("reason")+"`")
		return nil
	}
	id, err := strconv.ParseInt(c.Args[0], 10, 64)
	if err != nil || id < 1 {
		b.reply(c, "❌ Case ID must be a number.")
		return nil
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if reason == "" {
		b.reply(c, "❌ Give the new reason.")
		return nil
	}
	entry, err := b.db.UpdateModLogReason(c.CommunityID, id, reason)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			b.reply(c, fmt.Sprintf("Could not find mod log case `#%d`.", id))
			return nil
		}
		return err
	}
	b.reply(c, fmt.Sprintf("✅ Case `#%d` (%s %s) reason changed to: %s", entry.ID, entry.Action, mentionUser(entry.UserID), truncate(reason, 500)))
	return nil
}

func (b *Bot) cmdReport(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("report")+"`")
		return nil
	}
	msgID, err := strconv.ParseInt(c.Args[0], 10, 64)
	if err != nil || msgID < 1 {
		b.reply(c, "❌ Message ID must be a number.")
		return nil
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if reason == "" {
		reason = "No reason given"
	}
	msg, err := b.api.GetMessage(b.ctx(), c.ChannelID, msgID)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	author := msg.Author
	if author.ID == 0 && msg.UserID != 0 {
		author.ID = msg.UserID
	}
	targetName := author.Name()
	if targetName == "" {
		targetName = "Unknown"
	}
	reportReason := fmt.Sprintf("Reported by %s: %s | Message: %s", authorName(c.Author), truncate(reason, 300), truncate(msg.Content, 500))
	b.logModAction(c.CommunityID, "report", author.ID, targetName, c.Author.ID, authorName(c.Author), reportReason, 0)
	b.reply(c, fmt.Sprintf("✅ Reported message `%d` to the moderators.", msgID))
	return nil
}

func (b *Bot) cmdWhois(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("whois")+"`")
		return nil
	}
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	warns, _ := b.db.ListWarnings(c.CommunityID, m.ID)
	notes, _ := b.db.ListNotes(c.CommunityID, m.ID)
	modlog, _ := b.db.ListModLog(c.CommunityID, m.ID, 5)
	names, _ := b.db.GetMemberName(c.CommunityID, m.ID)
	roleNames := b.roleNamesMap(c.CommunityID)
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Whois: %s**\n", memberDisplayName(m))
	fmt.Fprintf(&sb, "**ID:** %d", m.ID)
	if m.PublicID != "" {
		fmt.Fprintf(&sb, " · **Public ID:** %s", m.PublicID)
	}
	sb.WriteString("\n")
	if m.Username != "" {
		fmt.Fprintf(&sb, "**Username:** %s\n", m.Username)
	}
	if m.DisplayName != "" {
		fmt.Fprintf(&sb, "**Display name:** %s\n", m.DisplayName)
	}
	if m.Nickname != "" {
		fmt.Fprintf(&sb, "**Nickname:** %s\n", m.Nickname)
	} else if names != nil && names.HasNickname && names.Nickname != "" {
		fmt.Fprintf(&sb, "**Nickname:** %s\n", names.Nickname)
	}
	if names != nil {
		if names.Username != "" {
			fmt.Fprintf(&sb, "**Saved username:** %s\n", names.Username)
		}
		if names.DisplayName != "" {
			fmt.Fprintf(&sb, "**Saved display name:** %s\n", names.DisplayName)
		}
	}
	if joined := strings.TrimSpace(m.JoinedAt); joined != "" {
		fmt.Fprintf(&sb, "**Joined:** %s\n", joined)
	}
	if len(m.RoleIDs) > 0 {
		parts := make([]string, 0, len(m.RoleIDs))
		for _, id := range m.RoleIDs {
			if n := roleNames[id]; n != "" {
				parts = append(parts, n)
			} else {
				parts = append(parts, int64String(id))
			}
		}
		fmt.Fprintf(&sb, "**Roles:** %s\n", strings.Join(parts, ", "))
	}
	fmt.Fprintf(&sb, "**Warnings:** %d · **Notes:** %d\n", len(warns), len(notes))
	if len(modlog) > 0 {
		sb.WriteString("\n**Recent mod actions**\n")
		for _, e := range modlog {
			sb.WriteString(formatModLogLine(e) + "\n")
		}
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdNameHistory(c *CmdCtx, kind string) error {
	if len(c.Args) < 1 {
		name := "usernames"
		if kind == "nickname" {
			name = "nicknames"
		}
		b.reply(c, "Usage: `"+slashUsageFor(name)+"`")
		return nil
	}
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	entries, err := b.db.ListMemberHistory(c.CommunityID, m.ID, kind, 20)
	if err != nil {
		return err
	}
	cur, _ := b.db.GetMemberName(c.CommunityID, m.ID)
	var sb strings.Builder
	label := "Usernames"
	if kind == "nickname" {
		label = "Nicknames"
	}
	fmt.Fprintf(&sb, "**%s for %s**\n", label, mentionUser(m.ID))
	lines := 0
	seen := map[string]bool{}
	add := func(value, when string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		if when != "" {
			fmt.Fprintf(&sb, "• `%s` — %s\n", truncate(value, 200), when)
		} else {
			fmt.Fprintf(&sb, "• `%s`\n", truncate(value, 200))
		}
		lines++
	}
	if cur != nil {
		if kind == "username" {
			add(cur.Username, "current")
			add(cur.DisplayName, "current display name")
		} else if cur.HasNickname {
			add(cur.Nickname, "current")
		}
	}
	if kind == "username" {
		if displayEntries, err := b.db.ListMemberHistory(c.CommunityID, m.ID, "display", 20); err == nil {
			for _, e := range displayEntries {
				add(e.Value, formatUnixTime(e.ChangedAt))
			}
		}
	}
	for _, e := range entries {
		add(e.Value, formatUnixTime(e.ChangedAt))
	}
	if lines == 0 {
		b.reply(c, fmt.Sprintf("No saved %s for %s.", strings.ToLower(label), mentionUser(m.ID)))
		return nil
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdUndelete(c *CmdCtx) error {
	count := 5
	channelArg := "-"
	repost := false
	if len(c.Args) > 0 && c.Args[0] != "" {
		if n, err := strconv.Atoi(c.Args[0]); err == nil && n > 0 {
			count = n
		}
	}
	if count > 10 {
		count = 10
	}
	if len(c.Args) > 1 && c.Args[1] != "" {
		channelArg = c.Args[1]
	}
	if len(c.Args) > 2 && strings.EqualFold(c.Args[2], "true") {
		repost = true
	}
	var channelID int64
	if channelArg != "" && channelArg != "-" {
		ch, err := b.findTextChannel(c.CommunityID, channelArg)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		channelID = ch.ID
	}
	msgs, err := b.db.ListDeletedMessages(c.CommunityID, channelID, count)
	if err != nil {
		return err
	}
	if len(msgs) == 0 {
		b.reply(c, "No deleted messages are saved for that channel.")
		return nil
	}
	if repost {
		reposted := 0
		for i := len(msgs) - 1; i >= 0; i-- {
			m := msgs[i]
			content := m.Content
			if strings.TrimSpace(content) == "" {
				content = "(content unavailable)"
			}
			embed := mooted.Embed{
				Title:       "Undeleted message",
				Description: truncate(content, 4000),
				Color:       mooted.Ptr(guiEmbedColor),
				Fields: []mooted.EmbedField{
					{Name: "Author", Value: truncate(fmt.Sprintf("%s (<@%d>)", m.AuthorName, m.AuthorID), 1024), Inline: true},
					{Name: "Original channel", Value: mentionChannel(m.ChannelID), Inline: true},
				},
				Footer: &mooted.EmbedFooter{Text: fmt.Sprintf("Original message ID: %d · %s", m.MessageID, formatUnixTime(m.DeletedAt))},
			}
			if err := b.sendEmbed(c.ChannelID, embed); err != nil {
				b.replyAPIError(c, err)
				return nil
			}
			_ = b.db.DeleteDeletedMessage(c.CommunityID, m.ID)
			reposted++
		}
		b.reply(c, fmt.Sprintf("✅ Reposted %d deleted message(s).", reposted))
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Deleted messages** (%d)\n", len(msgs))
	for _, m := range msgs {
		who := m.AuthorName
		if who == "" {
			who = "user " + int64String(m.AuthorID)
		}
		fmt.Fprintf(&sb, "• %s in %s · %s: %s\n", formatUnixTime(m.DeletedAt), mentionChannel(m.ChannelID), truncate(who, 60), truncate(strings.ReplaceAll(m.Content, "\n", " "), 200))
	}
	sb.WriteString("\nUse `/undelete count:<n> repost:true` to repost the newest deleted message(s) here.")
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}
