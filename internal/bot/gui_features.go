package bot

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

const (
	guiRepModalID    = "gui:repmodal"
	guiTicketModalID = "gui:ticketmodal"
	guiVerifyModalID = "gui:verifymodal"
	guiVRModalID     = "gui:vrmodal"
	guiStatsModalID  = "gui:statsmodal"
	guiFeedModalID   = "gui:feedmodal"
)

func guiVoiceChannelSelect(customID, placeholder string) mooted.Component {
	return guiMenuSelect(8, customID, placeholder, []string{"voice"})
}

func guiModalDefaults(c mooted.Component, ids ...int64) mooted.Component {
	for _, id := range ids {
		c.DefaultValues = append(c.DefaultValues, mooted.DefaultValue{ID: id})
	}
	return c
}

func (b *Bot) guiOpenModal(in *mooted.Interaction, customID, title string, parts ...mooted.Component) {
	req := mooted.InteractionResponse{
		Type:       "modal",
		CustomID:   customID,
		Title:      truncate(title, 45),
		Components: parts,
	}
	if _, err := b.api.RespondToInteraction(b.ctx(), in.ID, req); err != nil {
		b.log.Warn("could not open GUI form", "interaction_id", in.ID, "err", err)
	}
}

func (b *Bot) guiExtraSummaryFields(communityID int64) []mooted.EmbedField {
	fields := make([]mooted.EmbedField, 0, 6)
	rep, err := b.db.GetRepConfig(communityID)
	if err == nil && rep != nil {
		fields = append(fields, mooted.EmbedField{Name: "Reputation", Value: rep.PointsName, Inline: true})
	}
	verifyCfg, _ := b.db.GetVerificationConfig(communityID)
	if verifyCfg != nil && verifyCfg.RoleID != 0 {
		fields = append(fields, mooted.EmbedField{Name: "Verification", Value: mentionRole(verifyCfg.RoleID), Inline: true})
	} else {
		fields = append(fields, mooted.EmbedField{Name: "Verification", Value: "off", Inline: true})
	}
	if tickets, err := b.db.ListTickets(communityID, true, 100); err == nil {
		fields = append(fields, mooted.EmbedField{Name: "Open tickets", Value: strconv.Itoa(len(tickets)), Inline: true})
	}
	if feeds, err := b.db.ListFeeds(communityID); err == nil {
		fields = append(fields, mooted.EmbedField{Name: "Feeds", Value: strconv.Itoa(len(feeds)), Inline: true})
	}
	if rules, err := b.db.ListVoiceRoles(communityID); err == nil {
		fields = append(fields, mooted.EmbedField{Name: "Voice roles", Value: strconv.Itoa(len(rules)), Inline: true})
	}
	if counters, err := b.db.ListStatCounters(communityID); err == nil {
		fields = append(fields, mooted.EmbedField{Name: "Stat counters", Value: strconv.Itoa(len(counters)), Inline: true})
	}
	return fields
}

// ---------------------------------------------------------------------------
// Reputation panel

func (b *Bot) guiHandleRep(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiRepView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleRepEditForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetRepConfig(communityID)
	if err != nil {
		embed, comps := b.guiRepView(communityID, "❌ Could not load reputation settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	cooldown := "off"
	if cfg.CooldownSecs > 0 {
		cooldown = formatDuration(timeDurationSeconds(cfg.CooldownSecs))
	}
	roleSelect := guiModalSelectOptional(guiModalRoleSelect("admin_role", "Role with no limits (optional)"))
	if cfg.AdminRoleID != 0 {
		roleSelect = guiModalDefaults(roleSelect, cfg.AdminRoleID)
	}
	b.guiOpenModal(in, guiRepModalID, "Reputation settings",
		guiModalPart("Points name", "What the points are called, like karma or points.", guiModalInputPrefilled("points_name", "points", cfg.PointsName, 1, 40)),
		guiModalPart("Cooldown", "Between gives, like 30m or 1h. Write off for none.", guiModalInputPrefilled("cooldown", "30m", cooldown, 1, 30)),
		guiModalPart("Max points per give", "How many points a member can give at once (1-1000).", guiModalInputPrefilled("max_points", "5", strconv.Itoa(cfg.MaxPoints), 1, 4)),
		guiModalPart("Admin role", "Members with this role have no limits (optional).", roleSelect),
	)
}

func timeDurationSeconds(secs int) time.Duration {
	return time.Duration(secs) * time.Second
}

func (b *Bot) guiHandleRepModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetRepConfig(communityID)
	if err != nil {
		b.log.Warn("gui: load rep config", "err", err)
		embed, comps := b.guiRepView(communityID, "❌ Could not load reputation settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	notice := ""
	if v := strings.TrimSpace(interactionFieldString(in, "points_name")); v != "" {
		if msg := applyRepSetting(cfg, "points_name", v); msg != "" {
			notice = "❌ " + msg
		}
	}
	if v := strings.TrimSpace(interactionFieldString(in, "cooldown")); v != "" && notice == "" {
		if msg := applyRepSetting(cfg, "cooldown", v); msg != "" {
			notice = "❌ " + msg
		}
	}
	if v := strings.TrimSpace(interactionFieldString(in, "max_points")); v != "" && notice == "" {
		if msg := applyRepSetting(cfg, "max_points", v); msg != "" {
			notice = "❌ " + msg
		}
	}
	if id, ok := interactionFieldID(in, "admin_role"); ok && id > 0 {
		cfg.AdminRoleID = id
	} else if strings.EqualFold(strings.TrimSpace(interactionFieldString(in, "admin_role")), "off") {
		cfg.AdminRoleID = 0
	}
	if notice == "" {
		if err := b.db.SetRepConfig(cfg, nowUnix()); err != nil {
			b.log.Warn("gui: save rep config", "err", err)
			notice = "❌ Could not save reputation settings."
		} else {
			notice = "✅ Reputation settings saved."
		}
	}
	embed, comps := b.guiRepView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiRepView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	cfg, err := b.db.GetRepConfig(communityID)
	if err != nil {
		b.log.Warn("gui: load rep config", "err", err)
		cfg = &store.RepConfig{CommunityID: communityID, PointsName: "points"}
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	sb.WriteString("Reputation points let members reward each other with /rep give.\n\n")
	fmt.Fprintf(&sb, "**Points name:** %s\n**Max points per give:** %d\n", cfg.PointsName, cfg.MaxPoints)
	if cfg.CooldownSecs > 0 {
		fmt.Fprintf(&sb, "**Cooldown:** %s\n", formatDuration(timeDurationSeconds(cfg.CooldownSecs)))
	} else {
		sb.WriteString("**Cooldown:** off\n")
	}
	if cfg.AdminRoleID != 0 {
		fmt.Fprintf(&sb, "**Admin role:** %s\n", mentionRole(cfg.AdminRoleID))
	} else {
		sb.WriteString("**Admin role:** none\n")
	}
	embed := mooted.Embed{
		Title:       "Reputation",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(
			guiButton("Edit settings", 1, guiPrefix+"repedit"),
			guiButton("Refresh", 2, guiPrefix+"rep"),
		),
		guiRow(guiButton("Back", 2, guiPrefix+"home")),
	}
	return embed, comps
}

// ---------------------------------------------------------------------------
// Tickets panel

func (b *Bot) guiHandleTickets(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiTicketsView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleTicketEditForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetTicketConfig(communityID)
	if err != nil {
		embed, comps := b.guiTicketsView(communityID, "❌ Could not load ticket settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	title := cfg.Title
	if title == "" {
		title = "Support tickets"
	}
	desc := cfg.Description
	if desc == "" {
		desc = "Click Open ticket to open a private channel with the staff team."
	}
	roleSelect := guiModalSelectOptional(guiModalRoleSelect("role", "Staff role (optional)"))
	if cfg.StaffRoleID != 0 {
		roleSelect = guiModalDefaults(roleSelect, cfg.StaffRoleID)
	}
	logSelect := guiModalSelectOptional(guiModalChannelSelect("log_channel", "Ticket log channel (optional)"))
	if cfg.LogChannelID != 0 {
		logSelect = guiModalDefaults(logSelect, cfg.LogChannelID)
	}
	catValue := ""
	if cfg.CategoryID != 0 {
		catValue = int64String(cfg.CategoryID)
	}
	b.guiOpenModal(in, guiTicketModalID, "Ticket settings",
		guiModalPart("Panel title", "Title of the Open ticket embed.", guiModalInputPrefilled("title", "Support tickets", title, 1, 200)),
		guiModalPart("Panel text", "Text on the ticket panel.", guiModalInputPrefilled("description", "Click Open ticket...", desc, 2, 1000)),
		guiModalPart("Staff role", "Role that can see and manage tickets (optional).", roleSelect),
		guiModalPart("Category ID", "Optional category ID for ticket channels. Write off to clear.", guiModalInputOptional(guiModalInputPrefilled("category", "Category ID", catValue, 1, 30))),
		guiModalPart("Log channel", "Channel for ticket open and close logs (optional).", logSelect),
	)
}

func (b *Bot) guiHandleTicketModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetTicketConfig(communityID)
	if err != nil {
		b.log.Warn("gui: load ticket config", "err", err)
		embed, comps := b.guiTicketsView(communityID, "❌ Could not load ticket settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	if v := strings.TrimSpace(interactionFieldString(in, "title")); v != "" {
		cfg.Title = truncate(v, 256)
	}
	if v := strings.TrimSpace(interactionFieldString(in, "description")); v != "" {
		cfg.Description = truncate(v, 2000)
	}
	if id, ok := interactionFieldID(in, "role"); ok && id > 0 {
		cfg.StaffRoleID = id
	} else if strings.EqualFold(strings.TrimSpace(interactionFieldString(in, "role")), "off") {
		cfg.StaffRoleID = 0
	}
	if v := strings.TrimSpace(interactionFieldString(in, "category")); v != "" {
		if strings.EqualFold(v, "off") || v == "0" {
			cfg.CategoryID = 0
		} else if id, err := strconv.ParseInt(strings.TrimPrefix(v, "#"), 10, 64); err == nil && id > 0 {
			cfg.CategoryID = id
		} else {
			embed, comps := b.guiTicketsView(communityID, "❌ Category ID must be a number, or off to clear.")
			b.guiUpdate(in, embed, comps)
			return
		}
	}
	if id, ok := interactionFieldID(in, "log_channel"); ok && id > 0 {
		cfg.LogChannelID = id
	} else if strings.EqualFold(strings.TrimSpace(interactionFieldString(in, "log_channel")), "off") {
		cfg.LogChannelID = 0
	}
	notice := ""
	if err := b.db.SetTicketConfig(cfg, nowUnix()); err != nil {
		b.log.Warn("gui: save ticket config", "err", err)
		notice = "❌ Could not save ticket settings."
	} else {
		notice = "✅ Ticket settings saved."
	}
	embed, comps := b.guiTicketsView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleTicketPanelPost(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetTicketConfig(communityID)
	if err != nil {
		embed, comps := b.guiTicketsView(communityID, "❌ Could not load ticket settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	title := cfg.Title
	if title == "" {
		title = "Support tickets"
	}
	desc := cfg.Description
	if desc == "" {
		desc = "Click **Open ticket** to open a private channel with the staff team."
	}
	embed := mooted.Embed{
		Title:       title,
		Description: desc,
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Tickets"},
	}
	btn := mooted.Component{Type: 2, Style: 1, Label: "Open ticket", CustomID: ticketPrefix + "open"}
	msg, err := b.send(in.ChannelID, mooted.MessageOptions{
		Embeds:     []mooted.Embed{embed},
		Components: []mooted.Component{{Type: 1, Components: []mooted.Component{btn}}},
	})
	notice := ""
	if err != nil {
		b.log.Warn("gui: post ticket panel", "err", err)
		notice = "❌ Could not post the ticket panel: " + truncate(apiErrorText(err), 200)
	} else {
		cfg.PanelChannelID = in.ChannelID
		if msg != nil {
			cfg.PanelMessageID = msg.ID
		}
		if err := b.db.SetTicketConfig(cfg, nowUnix()); err != nil {
			b.log.Warn("gui: save ticket panel", "err", err)
		}
		notice = "✅ Posted the ticket panel in " + mentionChannel(in.ChannelID) + "."
	}
	viewEmbed, comps := b.guiTicketsView(communityID, notice)
	b.guiUpdate(in, viewEmbed, comps)
}

func (b *Bot) guiTicketsView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	cfg, err := b.db.GetTicketConfig(communityID)
	if err != nil {
		b.log.Warn("gui: load ticket config", "err", err)
		cfg = &store.TicketConfig{CommunityID: communityID, Title: "Support tickets"}
	}
	openTickets, _ := b.db.ListTickets(communityID, true, 25)
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	sb.WriteString("Tickets are private channels for members and staff. Members press **Open ticket** to open one.\n\n")
	fmt.Fprintf(&sb, "**Panel title:** %s\n", truncate(cfg.Title, 200))
	if cfg.Description != "" {
		fmt.Fprintf(&sb, "**Panel text:** %s\n", truncate(cfg.Description, 300))
	}
	if cfg.StaffRoleID != 0 {
		fmt.Fprintf(&sb, "**Staff role:** %s\n", mentionRole(cfg.StaffRoleID))
	} else {
		sb.WriteString("**Staff role:** none\n")
	}
	if cfg.CategoryID != 0 {
		fmt.Fprintf(&sb, "**Category ID:** %d\n", cfg.CategoryID)
	} else {
		sb.WriteString("**Category:** none\n")
	}
	if cfg.LogChannelID != 0 {
		fmt.Fprintf(&sb, "**Log channel:** %s\n", mentionChannel(cfg.LogChannelID))
	} else {
		sb.WriteString("**Log channel:** off\n")
	}
	if cfg.PanelChannelID != 0 {
		fmt.Fprintf(&sb, "**Panel:** %s (message %d)\n", mentionChannel(cfg.PanelChannelID), cfg.PanelMessageID)
	} else {
		sb.WriteString("**Panel:** not posted yet\n")
	}
	fmt.Fprintf(&sb, "\n**Open tickets:** %d\n", len(openTickets))
	for i := range openTickets {
		if i >= 10 {
			break
		}
		t := &openTickets[i]
		fmt.Fprintf(&sb, "• `#%d` %s — %s\n", t.ID, mentionChannel(t.ChannelID), mentionUser(t.UserID))
	}
	embed := mooted.Embed{
		Title:       "Tickets",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(
			guiButton("Edit settings", 1, guiPrefix+"ticketedit"),
			guiButton("Refresh", 2, guiPrefix+"tickets"),
		),
		guiRow(
			guiButton("Post panel here", 3, guiPrefix+"ticketpanel"),
			guiButton("Back", 2, guiPrefix+"home"),
		),
	}
	return embed, comps
}

// ---------------------------------------------------------------------------
// Verification panel

func (b *Bot) guiHandleVerification(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiVerificationView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleVerifyEditForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetVerificationConfig(communityID)
	if err != nil {
		embed, comps := b.guiVerificationView(communityID, "❌ Could not load verification settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	roleSelect := guiModalRoleSelect("role", "Role given to verified members")
	if cfg.RoleID != 0 {
		roleSelect = guiModalDefaults(roleSelect, cfg.RoleID)
	}
	channelSelect := guiModalSelectOptional(guiChannelSelect("channel", "Channel for the panel (optional)"))
	if cfg.ChannelID != 0 {
		channelSelect = guiModalDefaults(channelSelect, cfg.ChannelID)
	}
	title := cfg.Title
	if title == "" {
		title = "Verification"
	}
	desc := cfg.Description
	if desc == "" {
		desc = "Click the button below to verify and get access."
	}
	b.guiOpenModal(in, guiVerifyModalID, "Verification setup",
		guiModalPart("Verified role", "The role members get when they press Verify.", roleSelect),
		guiModalPart("Panel channel", "Where the Verify panel is posted (optional, default this channel).", channelSelect),
		guiModalPart("Panel title", "Title of the verification embed.", guiModalInputPrefilled("title", "Verification", title, 1, 200)),
		guiModalPart("Panel text", "Text on the verification panel.", guiModalInputPrefilled("description", "Click to verify...", desc, 2, 1000)),
	)
}

func (b *Bot) guiHandleVerifyModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetVerificationConfig(communityID)
	if err != nil {
		b.log.Warn("gui: load verification config", "err", err)
		embed, comps := b.guiVerificationView(communityID, "❌ Could not load verification settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	roleID, ok := interactionFieldID(in, "role")
	if !ok || roleID < 1 {
		embed, comps := b.guiVerificationView(communityID, "❌ Choose a verified role.")
		b.guiUpdate(in, embed, comps)
		return
	}
	roles, _ := b.cache.Roles(b.ctx(), communityID)
	var role *mooted.Role
	for i := range roles {
		if roles[i].ID == roleID {
			role = &roles[i]
			break
		}
	}
	if role == nil {
		embed, comps := b.guiVerificationView(communityID, "❌ That role was not found.")
		b.guiUpdate(in, embed, comps)
		return
	}
	if err := b.checkAssignableRole(communityID, role); err != nil {
		embed, comps := b.guiVerificationView(communityID, "❌ "+guiUpperFirst(err.Error())+".")
		b.guiUpdate(in, embed, comps)
		return
	}
	cfg.RoleID = roleID
	channelID := cfg.ChannelID
	if channelID == 0 {
		channelID = in.ChannelID
	}
	if id, ok := interactionFieldID(in, "channel"); ok && id > 0 {
		channelID = id
	}
	if v := strings.TrimSpace(interactionFieldString(in, "title")); v != "" {
		cfg.Title = truncate(v, 256)
	}
	if v := strings.TrimSpace(interactionFieldString(in, "description")); v != "" {
		cfg.Description = truncate(v, 2000)
	}
	oldChannel, oldMessage := cfg.ChannelID, cfg.MessageID
	msg, err := b.postVerificationPanel(channelID, cfg)
	notice := ""
	if err != nil {
		b.log.Warn("gui: post verification panel", "err", err)
		notice = "❌ Could not post the verification panel: " + truncate(apiErrorText(err), 200)
	} else {
		cfg.ChannelID = channelID
		cfg.MessageID = 0
		if msg != nil {
			cfg.MessageID = msg.ID
		}
		if err := b.db.SetVerificationConfig(cfg, nowUnix()); err != nil {
			b.log.Warn("gui: save verification config", "err", err)
			notice = "❌ Could not save verification settings."
		} else {
			notice = "✅ Verification set up: members get " + mentionRole(cfg.RoleID) + "."
			if oldMessage != 0 && oldChannel != 0 && (oldChannel != cfg.ChannelID || oldMessage != cfg.MessageID) {
				if derr := b.api.DeleteMessage(b.ctx(), oldChannel, oldMessage); derr != nil && !isNotFound(derr) {
					b.log.Debug("could not delete old verification panel", "err", derr)
				}
			}
		}
	}
	embed, comps := b.guiVerificationView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleVerifyDisable(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetVerificationConfig(communityID)
	if err != nil {
		embed, comps := b.guiVerificationView(communityID, "❌ Could not load verification settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	if cfg.MessageID != 0 && cfg.ChannelID != 0 {
		if derr := b.api.DeleteMessage(b.ctx(), cfg.ChannelID, cfg.MessageID); derr != nil && !isNotFound(derr) {
			b.log.Debug("could not delete verification panel", "err", derr)
		}
	}
	cfg.RoleID = 0
	cfg.MessageID = 0
	cfg.ChannelID = 0
	notice := "✅ Verification turned off."
	if err := b.db.SetVerificationConfig(cfg, nowUnix()); err != nil {
		b.log.Warn("gui: disable verification", "err", err)
		notice = "❌ Could not save verification settings."
	}
	embed, comps := b.guiVerificationView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleVerifyPostPanel(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetVerificationConfig(communityID)
	notice := ""
	if err != nil || cfg.RoleID == 0 {
		notice = "❌ Set up a verified role first."
	} else {
		channelID := cfg.ChannelID
		if channelID == 0 {
			channelID = in.ChannelID
		}
		msg, err := b.postVerificationPanel(channelID, cfg)
		if err != nil {
			b.log.Warn("gui: repost verification panel", "err", err)
			notice = "❌ Could not post the verification panel: " + truncate(apiErrorText(err), 200)
		} else {
			cfg.ChannelID = channelID
			if msg != nil {
				cfg.MessageID = msg.ID
			}
			if err := b.db.SetVerificationConfig(cfg, nowUnix()); err != nil {
				b.log.Warn("gui: save verification panel", "err", err)
			}
			notice = "✅ Verification panel posted in " + mentionChannel(channelID) + "."
		}
	}
	embed, comps := b.guiVerificationView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiVerificationView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	cfg, err := b.db.GetVerificationConfig(communityID)
	if err != nil {
		b.log.Warn("gui: load verification config", "err", err)
		cfg = &store.VerificationConfig{CommunityID: communityID}
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	if cfg.RoleID == 0 {
		sb.WriteString("Verification is **off**. Use **Edit setup** to pick a role and post the Verify button.\n")
	} else {
		sb.WriteString("Members who press **Verify** get the role below.\n\n")
		fmt.Fprintf(&sb, "**Verified role:** %s\n", mentionRole(cfg.RoleID))
		if cfg.ChannelID != 0 {
			fmt.Fprintf(&sb, "**Panel channel:** %s (message %d)\n", mentionChannel(cfg.ChannelID), cfg.MessageID)
		} else {
			sb.WriteString("**Panel:** not posted yet\n")
		}
		fmt.Fprintf(&sb, "**Title:** %s\n", truncate(cfg.Title, 200))
		if cfg.Description != "" {
			fmt.Fprintf(&sb, "**Text:** %s\n", truncate(cfg.Description, 300))
		}
	}
	embed := mooted.Embed{
		Title:       "Verification",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	editRow := []mooted.Component{
		guiButton("Edit setup", 1, guiPrefix+"verifyedit"),
	}
	if cfg.RoleID != 0 {
		editRow = append(editRow, guiButton("Turn off", 4, guiPrefix+"verifyoff"))
	}
	editRow = append(editRow, guiButton("Refresh", 2, guiPrefix+"verify"))
	comps := []mooted.Component{
		guiRow(editRow...),
		guiRow(
			guiButton("Post panel", 3, guiPrefix+"verifypanel"),
			guiButton("Back", 2, guiPrefix+"home"),
		),
	}
	return embed, comps
}

// ---------------------------------------------------------------------------
// Voice roles panel

func (b *Bot) guiHandleVoiceRoles(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiVoiceRolesView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleVRAddForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	b.guiOpenModal(in, guiVRModalID, "Add voice role",
		guiModalPart("Voice channel", "Members in this voice channel get the role.", guiVoiceChannelSelect("channel", "Choose a voice channel")),
		guiModalPart("Role", "The role to give while they are in voice.", guiModalRoleSelect("role", "Choose a role")),
	)
}

func (b *Bot) guiHandleVRModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	channelID, cok := interactionFieldID(in, "channel")
	roleID, rok := interactionFieldID(in, "role")
	notice := ""
	if !cok || !rok || channelID < 1 || roleID < 1 {
		notice = "❌ Choose a voice channel and a role."
	} else {
		roles, _ := b.cache.Roles(b.ctx(), communityID)
		var role *mooted.Role
		for i := range roles {
			if roles[i].ID == roleID {
				role = &roles[i]
				break
			}
		}
		if role == nil {
			notice = "❌ That role was not found."
		} else if err := b.checkAssignableRole(communityID, role); err != nil {
			notice = "❌ " + guiUpperFirst(err.Error()) + "."
		} else {
			added, err := b.db.AddVoiceRole(&store.VoiceRole{CommunityID: communityID, ChannelID: channelID, RoleID: roleID, CreatedAt: nowUnix()})
			switch {
			case err != nil:
				b.log.Warn("gui: add voice role", "err", err)
				notice = "❌ Could not save the voice role."
			case !added:
				notice = "That voice role rule already exists."
			default:
				notice = fmt.Sprintf("✅ Members in %s now get %s.", mentionChannel(channelID), mentionRole(roleID))
			}
		}
	}
	embed, comps := b.guiVoiceRolesView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleVRRemove(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	notice := ""
	if len(in.Values) == 0 {
		embed, comps := b.guiVoiceRolesView(communityID, "")
		b.guiUpdate(in, embed, comps)
		return
	}
	raw := interactionValue(in, 0)
	parts := strings.SplitN(raw, ":", 2)
	if len(parts) != 2 {
		notice = "❌ That voice role rule is not valid."
	} else {
		chID, _ := strconv.ParseInt(parts[0], 10, 64)
		roleID, _ := strconv.ParseInt(parts[1], 10, 64)
		removed, err := b.db.RemoveVoiceRole(communityID, chID, roleID)
		switch {
		case err != nil:
			b.log.Warn("gui: remove voice role", "err", err)
			notice = "❌ Could not remove the voice role."
		case !removed:
			notice = "❌ That rule no longer exists."
		default:
			notice = fmt.Sprintf("✅ Removed voice role %s for %s.", mentionRole(roleID), mentionChannel(chID))
		}
	}
	embed, comps := b.guiVoiceRolesView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiVoiceRolesView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	rules, err := b.db.ListVoiceRoles(communityID)
	if err != nil {
		b.log.Warn("gui: list voice roles", "err", err)
	}
	names := b.guiRoleNames(communityID)
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	sb.WriteString("Members get a role while they are in a voice channel. The role is removed when they leave.\n\n")
	if len(rules) == 0 {
		sb.WriteString("No voice role rules yet.")
	} else {
		for _, r := range rules {
			roleLabel := mentionRole(r.RoleID)
			if n := names[r.RoleID]; n != "" {
				roleLabel += " (" + n + ")"
			}
			fmt.Fprintf(&sb, "• %s → %s\n", mentionChannel(r.ChannelID), roleLabel)
		}
	}
	embed := mooted.Embed{
		Title:       "Voice roles",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(guiButton("Refresh", 2, guiPrefix+"voiceroles")),
		guiRow(
			guiButton("Add rule", 3, guiPrefix+"vradd"),
			guiButton("Back", 2, guiPrefix+"home"),
		),
	}
	if len(rules) > 0 {
		opts := make([]mooted.SelectOption, 0, 25)
		for _, r := range rules {
			label := mentionChannel(r.ChannelID) + " → " + mentionRole(r.RoleID)
			if n := names[r.RoleID]; n != "" {
				label = fmt.Sprintf("%s → %s", mentionChannel(r.ChannelID), n)
			}
			opts = append(opts, mooted.SelectOption{Label: truncate(label, 100), Value: fmt.Sprintf("%d:%d", r.ChannelID, r.RoleID)})
			if len(opts) == 25 {
				break
			}
		}
		comps = append([]mooted.Component{guiRow(guiSelect(guiPrefix+"vrremove", "Remove a voice role rule", opts))}, comps...)
	}
	return embed, comps
}

// ---------------------------------------------------------------------------
// Server stats panel

func (b *Bot) guiHandleStats(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiStatsView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleStatsAddForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	kindOpts := make([]mooted.SelectOption, 0, len(statKinds))
	for i, k := range statKinds {
		kindOpts = append(kindOpts, mooted.SelectOption{Label: k.Label, Value: k.Value, Default: i == 0})
	}
	b.guiOpenModal(in, guiStatsModalID, "Add stat counter",
		guiModalPart("Channel", "The channel renamed with the live number. Voice channels work best.", guiMenuSelect(8, "channel", "Choose a channel", []string{"text", "voice"})),
		guiModalPart("Stat kind", "What number to show.", guiModalRadio("kind", kindOpts)),
		guiModalPart("Template", "Optional channel name with {count}, like Members: {count}.", guiModalInputOptional(guiModalInput("template", "Members: {count}", 1, 100))),
	)
}

func (b *Bot) guiHandleStatsModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	channelID, ok := interactionFieldID(in, "channel")
	kind := strings.TrimSpace(interactionFieldString(in, "kind"))
	notice := ""
	if !ok || channelID < 1 {
		notice = "❌ Choose a channel."
	} else {
		valid := false
		for _, k := range statKinds {
			if k.Value == kind {
				valid = true
				break
			}
		}
		if !valid {
			notice = "❌ Choose a stat kind."
		} else {
			template := truncate(strings.TrimSpace(interactionFieldString(in, "template")), 200)
			counter := &store.StatCounter{CommunityID: communityID, ChannelID: channelID, Kind: kind, Template: template, UpdatedAt: nowUnix()}
			if err := b.db.AddStatCounter(counter); err != nil {
				b.log.Warn("gui: add stat counter", "err", err)
				notice = "❌ Could not save the stat counter."
			} else if err := b.updateStatCounter(counter); err != nil {
				b.log.Warn("gui: update stat counter", "err", err)
				notice = "✅ Saved the counter, but the first rename failed: " + truncate(apiErrorText(err), 200)
			} else {
				value, _ := b.statValue(communityID, kind)
				notice = fmt.Sprintf("✅ %s will show `%s`.", mentionChannel(channelID), renderStatName(template, kind, value))
			}
		}
	}
	embed, comps := b.guiStatsView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleStatsRemove(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	notice := ""
	if len(in.Values) == 0 {
		embed, comps := b.guiStatsView(communityID, "")
		b.guiUpdate(in, embed, comps)
		return
	}
	chID, err := strconv.ParseInt(interactionValue(in, 0), 10, 64)
	if err != nil || chID < 1 {
		notice = "❌ That counter is not valid."
	} else if removed, err := b.db.RemoveStatCounter(communityID, chID); err != nil {
		b.log.Warn("gui: remove stat counter", "err", err)
		notice = "❌ Could not remove the counter."
	} else if !removed {
		notice = "❌ That counter no longer exists."
	} else {
		notice = "✅ Removed the counter for " + mentionChannel(chID) + "."
	}
	embed, comps := b.guiStatsView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleStatsRefresh(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	notice := ""
	if count, err := b.refreshStatCounters(communityID); err != nil {
		notice = fmt.Sprintf("⚠ Refreshed %d counter(s), but some failed: %s", count, truncate(apiErrorText(err), 200))
	} else {
		notice = fmt.Sprintf("✅ Refreshed %d counter(s).", count)
	}
	embed, comps := b.guiStatsView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiStatsView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	counters, err := b.db.ListStatCounters(communityID)
	if err != nil {
		b.log.Warn("gui: list stat counters", "err", err)
	}
	comm, _ := b.cache.Community(b.ctx(), communityID)
	msgsToday, _ := b.db.GetMessageStat(communityID, nowDayUTC())
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	if comm != nil {
		fmt.Fprintf(&sb, "**Members:** %d · **Messages today:** %d\n\n", comm.MemberCount, msgsToday)
	}
	sb.WriteString("Counter channels are renamed with live statistics every 5 minutes.\n\n")
	if len(counters) == 0 {
		sb.WriteString("No counter channels yet. Use **Add counter**.")
	} else {
		for _, counter := range counters {
			value, verr := b.statValue(communityID, counter.Kind)
			valLabel := "?"
			if verr == nil {
				valLabel = value
			}
			fmt.Fprintf(&sb, "• %s — %s → %s\n", mentionChannel(counter.ChannelID), statKindLabel(counter.Kind), valLabel)
		}
	}
	embed := mooted.Embed{
		Title:       "Server stats",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(
			guiButton("Refresh now", 1, guiPrefix+"statsrefresh"),
			guiButton("Reload", 2, guiPrefix+"stats"),
		),
		guiRow(
			guiButton("Add counter", 3, guiPrefix+"statsadd"),
			guiButton("Back", 2, guiPrefix+"home"),
		),
	}
	if len(counters) > 0 {
		opts := make([]mooted.SelectOption, 0, 25)
		for _, counter := range counters {
			label := fmt.Sprintf("%s · %s", statKindLabel(counter.Kind), mentionChannel(counter.ChannelID))
			opts = append(opts, mooted.SelectOption{Label: truncate(label, 100), Value: int64String(counter.ChannelID)})
			if len(opts) == 25 {
				break
			}
		}
		comps = append([]mooted.Component{guiRow(guiSelect(guiPrefix+"statsdel", "Remove a counter", opts))}, comps...)
	}
	return embed, comps
}

// ---------------------------------------------------------------------------
// Feeds panel

func (b *Bot) guiHandleFeeds(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiFeedsView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleFeedAddForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	b.guiOpenModal(in, guiFeedModalID, "Add feed",
		guiModalPart("Feed URL", "RSS or Atom URL. For YouTube, use the channel ID (UC...).", guiModalInput("url", "https://example.com/feed.xml", 1, 500)),
		guiModalPart("Channel", "New items are announced here.", guiModalChannelSelect("channel", "Choose a text channel")),
		guiModalPart("Kind", "RSS/Atom or YouTube channel.", guiModalRadio("kind", []mooted.SelectOption{
			{Label: "RSS / Atom feed", Value: "rss", Default: true},
			{Label: "YouTube channel", Value: "youtube"},
		})),
		guiModalPart("Name", "Optional display name for the feed.", guiModalInputOptional(guiModalInput("name", "My feed", 1, 100))),
	)
}

func (b *Bot) guiHandleFeedModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rawURL := strings.TrimSpace(interactionFieldString(in, "url"))
	channelID, cok := interactionFieldID(in, "channel")
	kind := strings.ToLower(strings.TrimSpace(interactionFieldString(in, "kind")))
	if kind == "" {
		kind = "rss"
	}
	name := truncate(strings.TrimSpace(interactionFieldString(in, "name")), 100)
	notice := ""
	feedURL, errMsg := normalizeFeedURL(kind, rawURL)
	switch {
	case !cok || channelID < 1:
		notice = "❌ Choose a channel."
	case kind != "rss" && kind != "youtube":
		notice = "❌ Kind must be rss or youtube."
	case errMsg != "":
		notice = "❌ " + errMsg
	default:
		if err := validateFeedURL(feedURL); err != nil {
			notice = "❌ " + err.Error()
		} else {
			now := nowUnix()
			f := &store.Feed{CommunityID: communityID, ChannelID: channelID, URL: feedURL, Kind: kind, Name: name, CreatedAt: now, UpdatedAt: now}
			if err := b.db.AddFeed(f); err != nil {
				b.log.Warn("gui: add feed", "err", err)
				notice = "❌ Could not save the feed."
			} else {
				if items, err := fetchFeedItems(b.httpClient, f.URL); err != nil {
					b.log.Warn("gui: read new feed", "feed_id", f.ID, "err", err)
				} else if len(items) > 0 {
					_ = b.db.SetFeedState(f.ID, items[0].ID, now)
				}
				notice = fmt.Sprintf("✅ Added feed `#%d` for %s.", f.ID, mentionChannel(channelID))
			}
		}
	}
	embed, comps := b.guiFeedsView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleFeedRemove(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	notice := ""
	if len(in.Values) == 0 {
		embed, comps := b.guiFeedsView(communityID, "")
		b.guiUpdate(in, embed, comps)
		return
	}
	id, err := strconv.ParseInt(interactionValue(in, 0), 10, 64)
	if err != nil || id < 1 {
		notice = "❌ That feed is not valid."
	} else if removed, err := b.db.DeleteFeed(communityID, id); err != nil {
		b.log.Warn("gui: remove feed", "err", err)
		notice = "❌ Could not remove the feed."
	} else if !removed {
		notice = "❌ That feed no longer exists."
	} else {
		notice = fmt.Sprintf("✅ Removed feed `#%d`.", id)
	}
	embed, comps := b.guiFeedsView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleFeedCheck(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	feeds, err := b.db.ListFeeds(communityID)
	notice := ""
	newItems := 0
	if err != nil {
		notice = "❌ Could not load feeds."
	} else {
		for i := range feeds {
			n, cerr := b.checkFeed(&feeds[i])
			if cerr != nil {
				b.log.Warn("gui: check feed", "feed_id", feeds[i].ID, "err", cerr)
				continue
			}
			newItems += n
		}
		notice = fmt.Sprintf("✅ Checked %d feed(s): %d new item(s).", len(feeds), newItems)
	}
	embed, comps := b.guiFeedsView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiFeedsView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	feeds, err := b.db.ListFeeds(communityID)
	if err != nil {
		b.log.Warn("gui: list feeds", "err", err)
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	sb.WriteString("Feeds announce new RSS, Atom and YouTube items in a channel.\n\n")
	if len(feeds) == 0 {
		sb.WriteString("No feeds yet. Use **Add feed**.")
	} else {
		for _, f := range feeds {
			name := f.Name
			if name == "" {
				name = f.URL
			}
			fmt.Fprintf(&sb, "• `#%d` **%s** (%s) → %s\n", f.ID, truncate(name, 60), f.Kind, mentionChannel(f.ChannelID))
		}
	}
	embed := mooted.Embed{
		Title:       "Feeds",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(
			guiButton("Check now", 1, guiPrefix+"feedcheck"),
			guiButton("Reload", 2, guiPrefix+"feeds"),
		),
		guiRow(
			guiButton("Add feed", 3, guiPrefix+"feedadd"),
			guiButton("Back", 2, guiPrefix+"home"),
		),
	}
	if len(feeds) > 0 {
		opts := make([]mooted.SelectOption, 0, 25)
		for _, f := range feeds {
			label := f.Name
			if label == "" {
				label = f.URL
			}
			opts = append(opts, mooted.SelectOption{
				Label:       truncate(fmt.Sprintf("#%d %s", f.ID, label), 100),
				Value:       int64String(f.ID),
				Description: truncate(f.Kind+" · "+mentionChannel(f.ChannelID), 100),
			})
			if len(opts) == 25 {
				break
			}
		}
		comps = append([]mooted.Component{guiRow(guiSelect(guiPrefix+"feeddel", "Remove a feed", opts))}, comps...)
	}
	return embed, comps
}

// ---------------------------------------------------------------------------
// Trivia, reminders and moderation overview panels

func (b *Bot) guiHandleTrivia(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiTriviaView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleTriviaReset(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	notice := "✅ Trivia leaderboard reset."
	if err := b.db.ResetTriviaScores(communityID); err != nil {
		b.log.Warn("gui: reset trivia", "err", err)
		notice = "❌ Could not reset the trivia leaderboard."
	}
	embed, comps := b.guiTriviaView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiTriviaView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	scores, err := b.db.ListTriviaScores(communityID, 10)
	if err != nil {
		b.log.Warn("gui: list trivia scores", "err", err)
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	sb.WriteString("Start a game in a channel with `/trivia start`. Members answer in chat.\n\n")
	if len(scores) == 0 {
		sb.WriteString("No trivia scores yet.")
	} else {
		sb.WriteString("**Top players**\n")
		for i, row := range scores {
			name := row.Username
			if name == "" {
				name = int64String(row.UserID)
			}
			fmt.Fprintf(&sb, "`#%d` %s — %d points · %d correct\n", i+1, truncate(name, 40), row.Score, row.Correct)
		}
	}
	embed := mooted.Embed{
		Title:       "Trivia",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(
			guiButton("Reset leaderboard", 4, guiPrefix+"triviareset"),
			guiButton("Refresh", 2, guiPrefix+"trivia"),
		),
		guiRow(guiButton("Back", 2, guiPrefix+"home")),
	}
	return embed, comps
}

func (b *Bot) guiHandleReminders(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiRemindersView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleReminderDelete(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	notice := ""
	if len(in.Values) == 0 {
		embed, comps := b.guiRemindersView(communityID, "")
		b.guiUpdate(in, embed, comps)
		return
	}
	id, err := strconv.ParseInt(interactionValue(in, 0), 10, 64)
	if err != nil || id < 1 {
		notice = "❌ That reminder is not valid."
	} else if removed, err := b.db.DeleteReminder(communityID, id); err != nil {
		b.log.Warn("gui: delete reminder", "err", err)
		notice = "❌ Could not delete the reminder."
	} else if !removed {
		notice = "❌ That reminder no longer exists."
	} else {
		notice = fmt.Sprintf("✅ Deleted reminder `#%d`.", id)
	}
	embed, comps := b.guiRemindersView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiRemindersView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	list, err := b.db.ListReminders(communityID, 25)
	if err != nil {
		b.log.Warn("gui: list reminders", "err", err)
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	sb.WriteString("Upcoming reminders in this community. Members set their own with `/remindme`.\n\n")
	if len(list) == 0 {
		sb.WriteString("No upcoming reminders.")
	} else {
		for _, r := range list {
			fmt.Fprintf(&sb, "• `#%d` %s %s — %s\n", r.ID, formatUnixTime(r.RemindAt), mentionUser(r.UserID), truncate(r.Message, 150))
		}
	}
	embed := mooted.Embed{
		Title:       "Reminders",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(guiButton("Refresh", 2, guiPrefix+"reminders")),
		guiRow(guiButton("Back", 2, guiPrefix+"home")),
	}
	if len(list) > 0 {
		opts := make([]mooted.SelectOption, 0, 25)
		for _, r := range list {
			opts = append(opts, mooted.SelectOption{
				Label:       truncate(fmt.Sprintf("#%d %s", r.ID, r.Message), 100),
				Value:       int64String(r.ID),
				Description: truncate(formatUnixTime(r.RemindAt)+" · "+mentionUser(r.UserID), 100),
			})
			if len(opts) == 25 {
				break
			}
		}
		comps = append([]mooted.Component{guiRow(guiSelect(guiPrefix+"reminderdel", "Delete a reminder", opts))}, comps...)
	}
	return embed, comps
}

func (b *Bot) guiHandleModOverview(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	embed, comps := b.guiModOverviewView(communityID, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiModOverviewView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	settings, err := b.db.GetSettings(communityID)
	if err != nil {
		b.log.Warn("gui: load settings", "err", err)
		settings = &store.GuildSettings{CommunityID: communityID}
	}
	entries, _ := b.db.ListModLog(communityID, 0, 8)
	top, _ := b.db.ListTopWarnings(communityID, 5)
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	fmt.Fprintf(&sb, "**Mod log channel:** %s\n\n", guiChannelOrOff(settings.ModLogChannel))
	if len(top) > 0 {
		sb.WriteString("**Most warnings**\n")
		for _, row := range top {
			fmt.Fprintf(&sb, "• %s — %d warning(s)\n", mentionUser(row.UserID), row.Count)
		}
		sb.WriteString("\n")
	}
	if len(entries) == 0 {
		sb.WriteString("No mod log entries yet.")
	} else {
		sb.WriteString("**Recent mod actions**\n")
		for _, e := range entries {
			sb.WriteString(truncate(formatModLogLine(e), 220) + "\n")
		}
	}
	embed := mooted.Embed{
		Title:       "Moderation overview",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(
			guiButton("Change mod log", 1, guiPrefix+"logs"),
			guiButton("Refresh", 2, guiPrefix+"modpanel"),
		),
		guiRow(guiButton("Back", 2, guiPrefix+"home")),
	}
	return embed, comps
}

func nowDayUTC() string {
	return time.Now().UTC().Format("2006-01-02")
}
