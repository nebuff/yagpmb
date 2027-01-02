package bot

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

const ticketPrefix = "ticket:"

func (b *Bot) registerTickets() {
	b.addCommand(&Command{
		Name: "ticket", Category: "Tickets",
		Description: "Opens support ticket channels, closes and manages them, and posts the ticket panel.",
		Run:         (*Bot).cmdTicket,
	})
}

func (b *Bot) cmdTicket(c *CmdCtx) error {
	sub := "open"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "open", "new":
		subject := ""
		if len(c.Args) > 1 {
			subject = strings.TrimSpace(strings.Join(c.Args[1:], " "))
		}
		t, ch, errMsg, err := b.openTicket(c.CommunityID, c.ChannelID, c.Author.ID, authorName(c.Author), subject)
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		b.reply(c, fmt.Sprintf("✅ Opened ticket `#%d` in %s.", t.ID, mentionChannel(ch.ID)))
		return nil
	case "close":
		t, err := b.db.GetTicketByChannel(c.CommunityID, c.ChannelID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				b.reply(c, "❌ This channel is not a ticket.")
				return nil
			}
			return err
		}
		if t.UserID != c.Author.ID && !b.isTicketStaff(c.CommunityID, c.Author.ID) {
			b.reply(c, "❌ Only the ticket owner or staff can close this ticket.")
			return nil
		}
		warning, err := b.closeTicket(c.CommunityID, c.ChannelID, c.Author.ID, authorName(c.Author))
		if err != nil {
			return err
		}
		out := fmt.Sprintf("🔒 Closed ticket `#%d` and deleted its channel.", t.ID)
		if warning != "" {
			out += "\n" + warning
		}
		b.reply(c, out)
		return nil
	case "add", "adduser", "remove", "removeuser":
		if !b.isTicketStaff(c.CommunityID, c.Author.ID) {
			b.reply(c, "❌ You don't have permission to manage tickets.")
			return nil
		}
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("ticket", sub)+"`")
			return nil
		}
		m, ok := b.requireMember(c, c.Args[1])
		if !ok {
			return nil
		}
		if _, err := b.db.GetTicketByChannel(c.CommunityID, c.ChannelID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				b.reply(c, "❌ This channel is not a ticket.")
				return nil
			}
			return err
		}
		if strings.HasPrefix(sub, "add") {
			err := b.api.SetChannelPermission(b.ctx(), c.ChannelID, "member", m.ID, []string{"viewChannel", "sendMessages", "readHistory"}, nil)
			if err != nil {
				b.replyAPIError(c, err)
				return nil
			}
			b.reply(c, fmt.Sprintf("✅ Added %s to this ticket.", mentionUser(m.ID)))
		} else {
			err := b.api.DeleteChannelPermission(b.ctx(), c.ChannelID, "member", m.ID)
			if err != nil && !isNotFound(err) {
				b.replyAPIError(c, err)
				return nil
			}
			b.reply(c, fmt.Sprintf("✅ Removed %s from this ticket.", mentionUser(m.ID)))
		}
		return nil
	case "rename":
		if !b.isTicketStaff(c.CommunityID, c.Author.ID) {
			b.reply(c, "❌ You don't have permission to rename tickets.")
			return nil
		}
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("ticket", "rename")+"`")
			return nil
		}
		if _, err := b.db.GetTicketByChannel(c.CommunityID, c.ChannelID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				b.reply(c, "❌ This channel is not a ticket.")
				return nil
			}
			return err
		}
		name := sanitizeChannelName(strings.Join(c.Args[1:], " "))
		if name == "" {
			b.reply(c, "❌ Give a valid channel name.")
			return nil
		}
		if _, err := b.api.EditChannel(b.ctx(), c.ChannelID, mooted.EditChannelOptions{Name: mooted.Some(name)}); err != nil {
			b.replyAPIError(c, err)
			return nil
		}
		b.cache.InvalidateChannels(c.CommunityID)
		b.reply(c, fmt.Sprintf("✅ Renamed this ticket channel to `%s`.", name))
		return nil
	case "list", "ls":
		if !b.isTicketStaff(c.CommunityID, c.Author.ID) {
			b.reply(c, "❌ You don't have permission to list tickets.")
			return nil
		}
		tickets, err := b.db.ListTickets(c.CommunityID, true, 25)
		if err != nil {
			return err
		}
		if len(tickets) == 0 {
			b.reply(c, "There are no open tickets.")
			return nil
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "**Open tickets** (%d)\n", len(tickets))
		for _, t := range tickets {
			subj := ""
			if strings.TrimSpace(t.Subject) != "" {
				subj = " — " + truncate(t.Subject, 80)
			}
			fmt.Fprintf(&sb, "`#%d` %s · opened by %s%s\n", t.ID, mentionChannel(t.ChannelID), mentionUser(t.UserID), subj)
		}
		b.reply(c, truncate(sb.String(), 4000))
		return nil
	case "setup", "config":
		if !b.isTicketStaff(c.CommunityID, c.Author.ID) {
			b.reply(c, "❌ You don't have permission to change ticket settings.")
			return nil
		}
		return b.ticketSetup(c)
	case "panel", "panelcreate", "menucreate":
		if !b.isTicketStaff(c.CommunityID, c.Author.ID) {
			b.reply(c, "❌ You don't have permission to post the ticket panel.")
			return nil
		}
		return b.ticketPanelCmd(c)
	case "adminsonly":
		if !b.isTicketStaff(c.CommunityID, c.Author.ID) {
			b.reply(c, "❌ You don't have permission to change ticket settings.")
			return nil
		}
		b.reply(c, "Ticket commands already require staff permissions (manage messages or community) or the ticket staff role.")
		return nil
	case "help":
		b.reply(c, ticketHelp())
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand.\n\n"+ticketHelp())
		return nil
	}
}

func ticketHelp() string {
	return "**Tickets**\n" +
		"Set up tickets and post the ticket panel in `/gui` under Tickets.\n" +
		"`/ticket open [subject:<text>]` — opens a private channel for you\n" +
		"`/ticket close` — closes the ticket channel you are in\n" +
		"`/ticket add user:<@user>` / `/ticket remove user:<@user>` — lets a member into the ticket\n" +
		"`/ticket rename name:<name>` — renames the ticket channel\n" +
		"`/ticket list` — lists open tickets"
}

func (b *Bot) isTicketStaff(communityID, userID int64) bool {
	cfg, err := b.db.GetTicketConfig(communityID)
	if err == nil && cfg.StaffRoleID != 0 {
		if m, merr := b.cache.Member(b.ctx(), communityID, userID); merr == nil && m != nil {
			for _, id := range m.RoleIDs {
				if id == cfg.StaffRoleID {
					return true
				}
			}
		}
	}
	ok, err := b.hasPermission(communityID, userID, "manageMessages", "manageCommunity")
	return err == nil && ok
}

func sanitizeChannelName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var sb strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			sb.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_':
			if !lastDash && sb.Len() > 0 {
				sb.WriteRune(r)
				lastDash = true
			}
		case unicode.IsSpace(r):
			if !lastDash && sb.Len() > 0 {
				sb.WriteRune('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(sb.String(), "-_")
	if len([]rune(out)) > 80 {
		out = string([]rune(out)[:80])
	}
	return out
}

func (b *Bot) openTicket(communityID, originChannelID, userID int64, username, subject string) (*store.Ticket, *mooted.Channel, string, error) {
	cfg, err := b.db.GetTicketConfig(communityID)
	if err != nil {
		return nil, nil, "", err
	}
	if cfg.StaffRoleID == 0 && cfg.CategoryID == 0 && cfg.PanelMessageID == 0 {
		// Still allow tickets before setup, with sensible defaults.
	}
	active, err := b.db.ListTickets(communityID, true, 100)
	if err != nil {
		return nil, nil, "", err
	}
	for i := range active {
		if active[i].UserID == userID {
			return nil, nil, fmt.Sprintf("❌ You already have an open ticket: %s.", mentionChannel(active[i].ChannelID)), nil
		}
	}
	base := sanitizeChannelName("ticket-" + username)
	if base == "" || base == "ticket-" {
		base = "ticket-" + int64String(userID)
	}
	opts := mooted.CreateChannelOptions{
		Name:         base,
		Kind:         mooted.ChannelKindText,
		Topic:        truncate("Ticket opened by "+username+" ("+int64String(userID)+")", 1000),
		Private:      true,
		AllowedUsers: []int64{userID},
	}
	if cfg.StaffRoleID != 0 {
		opts.AllowedRoles = []int64{cfg.StaffRoleID}
	}
	if cfg.CategoryID != 0 {
		cid := cfg.CategoryID
		opts.CategoryID = &cid
	}
	if strings.TrimSpace(subject) != "" {
		opts.Topic = truncate("Ticket: "+subject, 1000)
	}
	ch, err := b.api.CreateChannel(b.ctx(), communityID, opts)
	if err != nil {
		return nil, nil, "❌ Could not create the ticket channel: " + truncate(apiErrorText(err), 300), nil
	}
	b.cache.InvalidateChannels(communityID)
	now := nowUnix()
	t := &store.Ticket{
		CommunityID: communityID,
		ChannelID:   ch.ID,
		UserID:      userID,
		Username:    username,
		Subject:     subject,
		CreatedAt:   now,
	}
	if err := b.db.CreateTicket(t); err != nil {
		_ = b.api.DeleteChannel(b.ctx(), ch.ID)
		return nil, nil, "", err
	}
	title := cfg.Title
	if title == "" {
		title = "Support ticket"
	}
	desc := fmt.Sprintf("Welcome %s! A staff member will help you soon.", mentionUser(userID))
	if strings.TrimSpace(subject) != "" {
		desc += "\n\n**Subject:** " + truncate(subject, 500)
	}
	embed := mooted.Embed{
		Title:       "🎫 " + truncate(title, 250),
		Description: desc,
		Color:       mooted.Ptr(guiEmbedColor),
		Fields: []mooted.EmbedField{
			{Name: "Opened by", Value: fmt.Sprintf("%s (%s)", truncate(username, 60), mentionUser(userID)), Inline: true},
		},
		Footer: &mooted.EmbedFooter{Text: fmt.Sprintf("Ticket #%d", t.ID)},
	}
	closeBtn := mooted.Component{
		Type:     2,
		Style:    4,
		Label:    "Close ticket",
		CustomID: ticketPrefix + "close",
	}
	_, _ = b.send(ch.ID, mooted.MessageOptions{
		Embeds:     []mooted.Embed{embed},
		Components: []mooted.Component{{Type: 1, Components: []mooted.Component{closeBtn}}},
	})
	if cfg.LogChannelID != 0 {
		logEmbed := mooted.Embed{
			Title:       "Ticket opened",
			Description: fmt.Sprintf("Ticket `#%d` opened by %s in %s.", t.ID, mentionUser(userID), mentionChannel(ch.ID)),
			Color:       mooted.Ptr(0x62c65f),
			Footer:      &mooted.EmbedFooter{Text: fmt.Sprintf("Ticket #%d", t.ID)},
		}
		_ = b.sendEmbed(cfg.LogChannelID, logEmbed)
	}
	_ = originChannelID
	return t, ch, "", nil
}

func (b *Bot) closeTicket(communityID, channelID, closedBy int64, closerName string) (string, error) {
	t, err := b.db.GetTicketByChannel(communityID, channelID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", nil
		}
		return "", err
	}
	updated, err := b.db.CloseTicket(communityID, t.ID, closedBy, nowUnix())
	if err != nil {
		return "", err
	}
	if !updated {
		return "", nil
	}
	cfg, _ := b.db.GetTicketConfig(communityID)
	if cfg != nil && cfg.LogChannelID != 0 {
		embed := mooted.Embed{
			Title:       "Ticket closed",
			Description: fmt.Sprintf("Ticket `#%d` was closed by %s.", t.ID, truncate(closerName, 80)),
			Color:       mooted.Ptr(0xed4245),
			Fields: []mooted.EmbedField{
				{Name: "Opened by", Value: mentionUser(t.UserID), Inline: true},
				{Name: "Channel", Value: mentionChannel(channelID), Inline: true},
			},
			Footer: &mooted.EmbedFooter{Text: fmt.Sprintf("Ticket #%d", t.ID)},
		}
		_ = b.sendEmbed(cfg.LogChannelID, embed)
	}
	warning := ""
	if err := b.api.DeleteChannel(b.ctx(), channelID); err != nil && !isNotFound(err) {
		b.log.Warn("could not delete ticket channel", "channel_id", channelID, "err", err)
		warning = "⚠ Could not delete the channel: " + truncate(apiErrorText(err), 200)
	}
	b.cache.InvalidateChannels(communityID)
	return warning, nil
}

func (b *Bot) ticketSetup(c *CmdCtx) error {
	cfg, err := b.db.GetTicketConfig(c.CommunityID)
	if err != nil {
		return err
	}
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	changed := false
	if v := get(1); v != "" && v != "-" && v != "off" {
		role, err := b.resolveRole(c.CommunityID, []string{v})
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		if err := b.checkAssignableRole(c.CommunityID, role); err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		cfg.StaffRoleID = role.ID
		changed = true
	} else if v == "off" {
		cfg.StaffRoleID = 0
		changed = true
	}
	if v := get(2); v != "" && v != "-" && v != "off" {
		catID, errMsg, err := b.resolveCategory(c.CommunityID, v)
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		cfg.CategoryID = catID
		changed = true
	} else if v == "off" {
		cfg.CategoryID = 0
		changed = true
	}
	if v := get(3); v != "" && v != "-" && v != "off" {
		ch, err := b.findTextChannel(c.CommunityID, v)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		cfg.LogChannelID = ch.ID
		changed = true
	} else if v == "off" {
		cfg.LogChannelID = 0
		changed = true
	}
	if changed {
		if err := b.db.SetTicketConfig(cfg, nowUnix()); err != nil {
			return err
		}
	}
	b.reply(c, fmt.Sprintf("**Ticket settings**\n**Staff role:** %s\n**Category:** %s\n**Log channel:** %s\n\nUse `/ticket setup role:<@role> category:<id or name> log_channel:<#channel>`. Write `off` to clear one.", guiRoleOrOff(cfg.StaffRoleID), guiTextOrOff(cfg.CategoryID), guiChannelOrOff(cfg.LogChannelID)))
	return nil
}

func guiRoleOrOff(id int64) string {
	if id == 0 {
		return "off"
	}
	return mentionRole(id)
}

func guiTextOrOff(id int64) string {
	if id == 0 {
		return "off"
	}
	return fmt.Sprintf("category `%d`", id)
}

func (b *Bot) resolveCategory(communityID int64, arg string) (int64, string, error) {
	arg = strings.TrimSpace(arg)
	if id, err := strconv.ParseInt(strings.TrimPrefix(arg, "#"), 10, 64); err == nil && id > 0 {
		return id, "", nil
	}
	cats, err := b.api.ListCategories(b.ctx(), communityID)
	if err != nil {
		return 0, "", err
	}
	for _, cat := range cats {
		if strings.EqualFold(cat.Name, strings.TrimPrefix(arg, "#")) {
			return cat.ID, "", nil
		}
	}
	sort.Slice(cats, func(i, j int) bool { return cats[i].Name < cats[j].Name })
	return 0, fmt.Sprintf("❌ Category `%s` not found. Give a category ID or one of the category names.", arg), nil
}

func (b *Bot) ticketPanelCmd(c *CmdCtx) error {
	cfg, err := b.db.GetTicketConfig(c.CommunityID)
	if err != nil {
		return err
	}
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	channelID := c.ChannelID
	if v := get(1); v != "" && v != "-" {
		ch, err := b.findTextChannel(c.CommunityID, v)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		channelID = ch.ID
	}
	if v := get(2); v != "" && v != "-" {
		cfg.Title = truncate(v, 256)
	}
	if v := get(3); v != "" && v != "-" {
		cfg.Description = truncate(v, 2000)
	}
	if cfg.Title == "" {
		cfg.Title = "Support tickets"
	}
	desc := cfg.Description
	if desc == "" {
		desc = "Click **Open ticket** to open a private channel with the staff team."
	}
	embed := mooted.Embed{
		Title:       cfg.Title,
		Description: desc,
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Tickets"},
	}
	btn := mooted.Component{Type: 2, Style: 1, Label: "Open ticket", CustomID: ticketPrefix + "open"}
	msg, err := b.send(channelID, mooted.MessageOptions{
		Embeds:     []mooted.Embed{embed},
		Components: []mooted.Component{{Type: 1, Components: []mooted.Component{btn}}},
	})
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	cfg.PanelChannelID = channelID
	if msg != nil {
		cfg.PanelMessageID = msg.ID
	}
	if err := b.db.SetTicketConfig(cfg, nowUnix()); err != nil {
		return err
	}
	b.reply(c, fmt.Sprintf("✅ Posted the ticket panel in %s.", mentionChannel(channelID)))
	return nil
}

// handleTicketComponent handles the Open ticket and Close ticket buttons.
func (b *Bot) handleTicketComponent(in *mooted.Interaction) {
	action := strings.TrimPrefix(in.CustomID, ticketPrefix)
	communityID := interactionCommunityID(in)
	uid := in.UserID
	if in.User.ID != 0 {
		uid = in.User.ID
	}
	switch action {
	case "open":
		if !b.moduleActive(communityID, "tickets") {
			b.respondInteraction(in, "The Tickets module is disabled. Ask a manager to turn it on in `/gui`.")
			return
		}
		_, ch, errMsg, err := b.openTicket(communityID, in.ChannelID, uid, authorName(in.User), "")
		if err != nil {
			b.log.Warn("ticket open failed", "err", err)
			b.respondInteraction(in, "❌ Could not open a ticket.")
			return
		}
		if errMsg != "" {
			b.respondInteraction(in, errMsg)
			return
		}
		b.respondInteraction(in, fmt.Sprintf("✅ Opened your ticket in %s.", mentionChannel(ch.ID)))
	case "close":
		t, err := b.db.GetTicketByChannel(communityID, in.ChannelID)
		if err != nil {
			b.respondInteraction(in, "❌ This channel is not a ticket.")
			return
		}
		if t.UserID != uid && !b.isTicketStaff(communityID, uid) {
			b.respondInteraction(in, "❌ Only the ticket owner or staff can close this ticket.")
			return
		}
		warning, err := b.closeTicket(communityID, in.ChannelID, uid, authorName(in.User))
		if err != nil {
			b.log.Warn("ticket close failed", "err", err)
			b.respondInteraction(in, "❌ Could not close the ticket.")
			return
		}
		msg := fmt.Sprintf("🔒 Closed ticket `#%d`.", t.ID)
		if warning != "" {
			msg += "\n" + warning
		}
		b.respondInteraction(in, msg)
	default:
		b.respondInteraction(in, "❌ Unknown ticket action. Run `/ticket panel` again.")
	}
}
