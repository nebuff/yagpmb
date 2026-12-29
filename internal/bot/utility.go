package bot

import (
	"fmt"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
)

// Small utility commands that need no saved settings: ping, userinfo,
// serverinfo, avatar and simple role management.

func (b *Bot) registerUtility() {
	b.addCommand(&Command{
		Name: "ping", Category: "Utility",
		Description: "Shows the bot's API latency and uptime.",
		Run:         (*Bot).cmdPing,
	})
	b.addCommand(&Command{
		Name: "userinfo", Category: "Utility",
		Description: "Shows information about a member: names, ID, join date, roles and timeout.",
		Run:         (*Bot).cmdUserinfo,
	})
	b.addCommand(&Command{
		Name: "serverinfo", Category: "Utility",
		Description: "Shows information about this community.",
		Run:         (*Bot).cmdServerinfo,
	})
	b.addCommand(&Command{
		Name: "avatar", Category: "Utility",
		Description: "Shows a member's avatar.",
		Run:         (*Bot).cmdAvatar,
	})
	b.addCommand(&Command{
		Name: "role", Category: "Roles",
		Description: "Gives, takes or lists roles of a member.",
		Permissions: []string{"manageRoles", "manageCommunity"},
		Run:         (*Bot).cmdRole,
	})
}

func (b *Bot) cmdPing(c *CmdCtx) error {
	start := time.Now()
	if _, err := b.api.GetCurrentBot(b.ctx()); err != nil {
		b.reply(c, "🏓 Pong! Mooted API did not answer: "+truncate(apiErrorText(err), 200))
		return nil
	}
	latency := time.Since(start).Round(time.Millisecond)
	uptime := formatDuration(time.Since(b.started).Round(time.Second))
	b.reply(c, fmt.Sprintf("🏓 Pong! Mooted API: %s · Uptime: %s", latency, uptime))
	return nil
}

func (b *Bot) cmdUserinfo(c *CmdCtx) error {
	arg := mentionUser(c.Author.ID)
	if len(c.Args) > 0 {
		arg = c.Args[0]
	}
	m, ok := b.requireMember(c, arg)
	if !ok {
		return nil
	}
	names := b.roleNamesMap(c.CommunityID)
	var sb strings.Builder
	title := memberDisplayName(m)
	if title == "" {
		title = m.Username
	}
	fmt.Fprintf(&sb, "**User info: %s**\n", title)
	if m.Username != "" {
		fmt.Fprintf(&sb, "**Username:** %s\n", m.Username)
	}
	if m.DisplayName != "" {
		fmt.Fprintf(&sb, "**Display name:** %s\n", m.DisplayName)
	}
	if m.Nickname != "" {
		fmt.Fprintf(&sb, "**Nickname:** %s\n", m.Nickname)
	}
	fmt.Fprintf(&sb, "**ID:** %d\n", m.ID)
	if m.PublicID != "" {
		fmt.Fprintf(&sb, "**Public ID:** %s\n", m.PublicID)
	}
	if m.Owner {
		sb.WriteString("**Community owner:** yes\n")
	}
	if m.IsBot() {
		sb.WriteString("**Bot:** yes\n")
	}
	if joined := strings.TrimSpace(m.JoinedAt); joined != "" {
		if t, ok := parseMootedTime(joined); ok {
			fmt.Fprintf(&sb, "**Joined:** %s\n", formatUnixTime(t.Unix()))
		} else {
			fmt.Fprintf(&sb, "**Joined:** %s\n", joined)
		}
	}
	if until := strings.TrimSpace(m.TimeoutUntil); until != "" {
		if t, ok := parseMootedTime(until); !ok || t.After(time.Now()) {
			fmt.Fprintf(&sb, "**Timed out until:** %s\n", until)
		}
	}
	if len(m.RoleIDs) == 0 {
		sb.WriteString("**Roles:** none\n")
	} else {
		parts := make([]string, 0, len(m.RoleIDs))
		for _, id := range m.RoleIDs {
			if n := names[id]; n != "" {
				parts = append(parts, fmt.Sprintf("%s (%s)", mentionRole(id), n))
			} else {
				parts = append(parts, mentionRole(id))
			}
		}
		fmt.Fprintf(&sb, "**Roles:** %s\n", strings.Join(parts, ", "))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdServerinfo(c *CmdCtx) error {
	comm, err := b.cache.Community(b.ctx(), c.CommunityID)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**%s**\n**ID:** %d\n", comm.Name, comm.ID)
	if comm.OwnerID != 0 {
		fmt.Fprintf(&sb, "**Owner:** %s\n", mentionUser(comm.OwnerID))
	}
	if comm.MemberCount > 0 {
		fmt.Fprintf(&sb, "**Members:** %d\n", comm.MemberCount)
	}
	if created := strings.TrimSpace(comm.CreatedAt); created != "" {
		if t, ok := parseMootedTime(created); ok {
			fmt.Fprintf(&sb, "**Created:** %s\n", formatUnixTime(t.Unix()))
		} else {
			fmt.Fprintf(&sb, "**Created:** %s\n", created)
		}
	}
	if channels, err := b.cache.Channels(b.ctx(), c.CommunityID); err == nil {
		fmt.Fprintf(&sb, "**Channels:** %d\n", len(channels))
	}
	if roles, err := b.cache.Roles(b.ctx(), c.CommunityID); err == nil {
		fmt.Fprintf(&sb, "**Roles:** %d\n", len(roles))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdAvatar(c *CmdCtx) error {
	arg := mentionUser(c.Author.ID)
	if len(c.Args) > 0 {
		arg = c.Args[0]
	}
	m, ok := b.requireMember(c, arg)
	if !ok {
		return nil
	}
	avatarURL := strings.TrimSpace(m.AvatarURL)
	if avatarURL == "" {
		b.reply(c, fmt.Sprintf("%s has no avatar.", mentionUser(m.ID)))
		return nil
	}
	name := memberDisplayName(m)
	if name == "" {
		name = m.Username
	}
	b.replyEmbed(c, mooted.Embed{
		Title: truncate(name+"'s avatar", 256),
		Color: mooted.Ptr(guiEmbedColor),
		Image: &mooted.EmbedImage{URL: avatarURL},
	})
	return nil
}

func roleHelp() string {
	return "**Roles**\n" +
		"`/role list [user:<@user>]` — shows a member's roles\n" +
		"`/role add user:<@user> role:<@role>` — gives a role\n" +
		"`/role remove user:<@user> role:<@role>` — takes a role"
}

func (b *Bot) cmdRole(c *CmdCtx) error {
	sub := "list"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "help":
		b.reply(c, roleHelp())
		return nil
	case "list", "ls":
		arg := mentionUser(c.Author.ID)
		if len(c.Args) >= 2 {
			arg = c.Args[1]
		}
		m, ok := b.requireMember(c, arg)
		if !ok {
			return nil
		}
		if len(m.RoleIDs) == 0 {
			b.reply(c, fmt.Sprintf("%s has no roles.", mentionUser(m.ID)))
			return nil
		}
		names := b.roleNamesMap(c.CommunityID)
		parts := make([]string, 0, len(m.RoleIDs))
		for _, id := range m.RoleIDs {
			if n := names[id]; n != "" {
				parts = append(parts, fmt.Sprintf("%s (%s)", mentionRole(id), n))
			} else {
				parts = append(parts, mentionRole(id))
			}
		}
		b.reply(c, truncate(fmt.Sprintf("**Roles of %s:** %s", mentionUser(m.ID), strings.Join(parts, ", ")), 4000))
		return nil
	case "add", "give", "remove", "take":
		if len(c.Args) < 3 {
			b.reply(c, "Usage: `"+slashSubUsage("role", "add")+"` or `"+slashSubUsage("role", "remove")+"`")
			return nil
		}
		add := sub == "add" || sub == "give"
		m, ok := b.requireMember(c, c.Args[1])
		if !ok {
			return nil
		}
		role, err := b.resolveRole(c.CommunityID, c.Args[2:])
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		if err := b.checkAssignableRole(c.CommunityID, role); err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		if add {
			if err := b.api.AddMemberRole(b.ctx(), c.CommunityID, m.ID, role.ID); err != nil {
				b.replyAPIError(c, err)
				return nil
			}
			b.cache.InvalidateMember(c.CommunityID, m.ID)
			b.reply(c, fmt.Sprintf("✅ Gave %s (%s) to %s.", mentionRole(role.ID), role.Name, mentionUser(m.ID)))
			return nil
		}
		if err := b.api.RemoveMemberRole(b.ctx(), c.CommunityID, m.ID, role.ID); err != nil {
			b.replyAPIError(c, err)
			return nil
		}
		b.cache.InvalidateMember(c.CommunityID, m.ID)
		b.reply(c, fmt.Sprintf("✅ Took %s (%s) from %s.", mentionRole(role.ID), role.Name, mentionUser(m.ID)))
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand.\n\n"+roleHelp())
		return nil
	}
}
