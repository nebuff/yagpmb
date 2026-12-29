package bot

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

// Giveaway views and forms for the /gui control panel.

func (b *Bot) guiHandleGiveaways(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiGiveawayPerms...) {
		return
	}
	embed, comps := b.guiGiveawaysView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleGWCreateForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiGiveawayPerms...) {
		return
	}
	req := mooted.InteractionResponse{
		Type:     "modal",
		CustomID: guiGWCreateModalID,
		Title:    "Start giveaway",
		Components: []mooted.Component{
			guiModalPart("Prize", "What the winner gets.", guiModalInput("prize", "Plus", 1, 200)),
			guiModalPart("Duration", "Use 10m, 2h, 1d or 1w. Minimum is 1s.", guiModalInput("duration", "1h", 1, 30)),
			guiModalPart("Winners", "How many winners to pick (1-20).", guiModalInput("winners", "1", 1, 2)),
			guiModalPart("Channel", "Where the giveaway message is posted.", guiModalChannelSelect("channel", "Choose a text channel")),
			guiModalPart("Required role", "Optional. Members need this role to enter.", guiModalSelectOptional(guiModalRoleSelect("role", "Choose a role (optional)"))),
		},
	}
	if _, err := b.api.RespondToInteraction(b.ctx(), in.ID, req); err != nil {
		b.log.Warn("could not open giveaway form", "interaction_id", in.ID, "err", err)
	}
}

func (b *Bot) guiHandleGWModalCreate(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiGiveawayPerms...) {
		return
	}
	winners := 1
	if s := strings.TrimSpace(interactionFieldString(in, "winners")); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxGiveawayWinners {
			embed, comps := b.guiGiveawaysView(interactionCommunityID(in), fmt.Sprintf("❌ Winners must be a number from 1 to %d.", maxGiveawayWinners))
			b.guiUpdate(in, embed, comps)
			return
		}
		winners = n
	}
	channelID, ok := interactionFieldID(in, "channel")
	if !ok {
		if s := strings.TrimSpace(interactionFieldString(in, "channel")); s != "" {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
				channelID, ok = n, true
			}
		}
	}
	if !ok || channelID < 1 {
		embed, comps := b.guiGiveawaysView(interactionCommunityID(in), "❌ Choose a text channel.")
		b.guiUpdate(in, embed, comps)
		return
	}
	roleArg := ""
	if id, ok := interactionFieldID(in, "role"); ok && id > 0 {
		roleArg = int64String(id)
	} else if s := strings.TrimSpace(interactionFieldString(in, "role")); s != "" {
		roleArg = s
	}
	g, errMsg, err := b.createGiveaway(interactionCommunityID(in), channelID,
		interactionFieldString(in, "prize"), "", interactionFieldString(in, "duration"), winners, roleArg,
		interactionUserID(in), interactionUserName(in))
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: start giveaway", "err", err)
		notice = "❌ Could not save the giveaway."
	case errMsg != "":
		notice = errMsg
	default:
		notice = fmt.Sprintf("✅ Started giveaway `#%d` in %s.", g.ID, mentionChannel(g.ChannelID))
	}
	embed, comps := b.guiGiveawaysView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleGWPick(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiGiveawayPerms...) {
		return
	}
	if len(in.Values) == 0 {
		embed, comps := b.guiGiveawaysView(interactionCommunityID(in), "")
		b.guiUpdate(in, embed, comps)
		return
	}
	id, ok := parseGiveawayID(interactionValue(in, 0))
	if !ok {
		embed, comps := b.guiGiveawaysView(interactionCommunityID(in), "❌ That giveaway is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiGiveawayView(interactionCommunityID(in), id, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleGWEnd(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiGiveawayPerms...) {
		return
	}
	id, ok := parseGiveawayID(idStr)
	if !ok {
		embed, comps := b.guiGiveawaysView(interactionCommunityID(in), "❌ That giveaway is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	g, winners, errMsg, warning, err := b.endGiveawayByID(interactionCommunityID(in), id)
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: end giveaway", "err", err)
		notice = "❌ Could not end the giveaway."
	case errMsg != "":
		notice = errMsg
	case len(winners) == 0:
		notice = fmt.Sprintf("✅ Ended giveaway `#%d`. It had no entries, so no winner was picked.", id)
	default:
		notice = fmt.Sprintf("✅ Ended giveaway `#%d`. Winner(s): %s.", id, giveawayWinnerMentions(winners))
	}
	if warning != "" {
		notice += "\n" + warning
	}
	if g == nil {
		embed, comps := b.guiGiveawaysView(interactionCommunityID(in), notice)
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiGiveawayView(interactionCommunityID(in), id, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleGWReroll(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiGiveawayPerms...) {
		return
	}
	id, ok := parseGiveawayID(idStr)
	if !ok {
		embed, comps := b.guiGiveawaysView(interactionCommunityID(in), "❌ That giveaway is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	g, newWinners, errMsg, warning, err := b.rerollGiveaway(interactionCommunityID(in), id, 1)
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: reroll giveaway", "err", err)
		notice = "❌ Could not reroll the giveaway."
	case errMsg != "":
		notice = errMsg
	default:
		notice = fmt.Sprintf("🎉 Rerolled giveaway `#%d`. New winner(s): %s.", id, giveawayWinnerMentions(newWinners))
	}
	if warning != "" {
		notice += "\n" + warning
	}
	if g == nil {
		embed, comps := b.guiGiveawaysView(interactionCommunityID(in), notice)
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiGiveawayView(interactionCommunityID(in), id, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleGWDelete(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiGiveawayPerms...) {
		return
	}
	id, ok := parseGiveawayID(idStr)
	notice := ""
	if !ok {
		notice = "❌ That giveaway is not valid."
	} else {
		warning, errMsg, err := b.deleteGiveawayByID(interactionCommunityID(in), id)
		switch {
		case err != nil:
			b.log.Warn("gui: delete giveaway", "err", err)
			notice = "❌ Could not delete the giveaway."
		case errMsg != "":
			notice = errMsg
		default:
			notice = fmt.Sprintf("✅ Deleted giveaway `#%d`.", id)
			if warning != "" {
				notice += "\n" + warning
			}
		}
	}
	embed, comps := b.guiGiveawaysView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

// ---------------------------------------------------------------------------
// Giveaway panel views

func (b *Bot) guiGiveawaysView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	gs, err := b.db.ListGiveaways(communityID)
	if err != nil {
		b.log.Warn("gui: list giveaways", "err", err)
	}
	embed := mooted.Embed{Title: "Giveaways", Color: mooted.Ptr(guiEmbedColor)}
	desc := "Pick a giveaway to view, end, reroll or delete it. Use **Start giveaway** to post a new one."
	if notice != "" {
		desc = notice + "\n" + desc
	}
	if len(gs) == 0 {
		desc += "\n\nNo giveaways yet."
	} else {
		var sb strings.Builder
		sb.WriteString("\n\n")
		limit := len(gs)
		if limit > 25 {
			limit = 25
		}
		for i := 0; i < limit; i++ {
			g := &gs[i]
			count := 0
			if n, cerr := b.db.CountGiveawayEntries(g.ID); cerr == nil {
				count = n
			}
			status := "active"
			tail := ", ends " + formatUnixTime(g.EndsAt)
			if g.EndedAt != 0 {
				status = "ended"
				tail = ", winners: " + giveawayWinnerMentions(g.Winners)
			}
			fmt.Fprintf(&sb, "• `#%d` **%s** in %s — %s, %s%s\n", g.ID, truncate(g.Prize, 60), mentionChannel(g.ChannelID), status, giveawayEntryLabel(count), tail)
		}
		if len(gs) > limit {
			fmt.Fprintf(&sb, "… and %d more.\n", len(gs)-limit)
		}
		desc += sb.String()
	}
	embed.Description = truncate(desc, 4096)
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}
	var comps []mooted.Component
	if len(gs) > 0 {
		opts := make([]mooted.SelectOption, 0, 25)
		for i := range gs {
			g := &gs[i]
			count := 0
			if n, cerr := b.db.CountGiveawayEntries(g.ID); cerr == nil {
				count = n
			}
			status := "active"
			if g.EndedAt != 0 {
				status = "ended"
			}
			opts = append(opts, mooted.SelectOption{
				Label:       truncate(fmt.Sprintf("#%d %s", g.ID, g.Prize), 100),
				Value:       int64String(g.ID),
				Description: truncate(fmt.Sprintf("%s · %s", status, giveawayEntryLabel(count)), 100),
			})
			if len(opts) == 25 {
				break
			}
		}
		comps = append(comps, guiRow(guiSelect(guiPrefix+"gwpick", "Choose a giveaway", opts)))
	}
	comps = append(comps, guiRow(guiButton("Start giveaway", 3, guiPrefix+"gwcreate"), guiButton("Back", 2, guiPrefix+"home")))
	return embed, comps
}

func (b *Bot) guiGiveawayView(communityID, id int64, notice string) (mooted.Embed, []mooted.Component) {
	g, err := b.db.GetGiveaway(communityID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return b.guiGiveawaysView(communityID, "❌ That giveaway no longer exists.")
		}
		b.log.Warn("gui: load giveaway", "err", err)
		return b.guiGiveawaysView(communityID, "❌ Could not load the giveaway.")
	}
	count, err := b.db.CountGiveawayEntries(g.ID)
	if err != nil {
		b.log.Warn("gui: count giveaway entries", "err", err)
	}
	names := b.guiRoleNames(communityID)
	embed := mooted.Embed{
		Title:  fmt.Sprintf("Giveaway #%d: %s", g.ID, truncate(g.Prize, 180)),
		Color:  mooted.Ptr(guiEmbedColor),
		Footer: &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	if g.EndedAt == 0 {
		fmt.Fprintf(&sb, "**Status:** active, ends %s\n", formatUnixTime(g.EndsAt))
	} else {
		fmt.Fprintf(&sb, "**Status:** ended %s\n", formatUnixTime(g.EndedAt))
	}
	fmt.Fprintf(&sb, "**Channel:** %s (message %d)\n", mentionChannel(g.ChannelID), g.MessageID)
	fmt.Fprintf(&sb, "**Entries:** %d\n**Winners:** %d\n", count, g.WinnerCount)
	if g.RequiredRoleID != 0 {
		label := mentionRole(g.RequiredRoleID)
		if n := names[g.RequiredRoleID]; n != "" {
			label += " (" + n + ")"
		}
		fmt.Fprintf(&sb, "**Required role:** %s\n", label)
	}
	if g.HostID != 0 {
		host := mentionUser(g.HostID)
		if g.HostName != "" {
			host += " (" + truncate(g.HostName, 60) + ")"
		}
		fmt.Fprintf(&sb, "**Host:** %s\n", host)
	}
	if g.Description != "" {
		fmt.Fprintf(&sb, "**Description:** %s\n", truncate(g.Description, 300))
	}
	if g.EndedAt != 0 {
		fmt.Fprintf(&sb, "**Won by:** %s\n", giveawayWinnerMentions(g.Winners))
	}
	embed.Description = truncate(sb.String(), 4096)

	buttons := make([]mooted.Component, 0, 3)
	if g.EndedAt == 0 {
		buttons = append(buttons, guiButton("End now", 4, fmt.Sprintf("%sgwend:%d", guiPrefix, g.ID)))
	} else {
		buttons = append(buttons, guiButton("Reroll 1 winner", 1, fmt.Sprintf("%sgwreroll:%d", guiPrefix, g.ID)))
	}
	buttons = append(buttons,
		guiButton("Delete giveaway", 4, fmt.Sprintf("%sgwdel:%d", guiPrefix, g.ID)),
		guiButton("Back", 2, guiPrefix+"giveaways"),
	)
	return embed, []mooted.Component{guiRow(buttons...)}
}

func (b *Bot) guiGiveawaySummary(communityID int64) string {
	gs, err := b.db.ListGiveaways(communityID)
	if err != nil {
		b.log.Warn("gui: list giveaways", "err", err)
		return "none"
	}
	if len(gs) == 0 {
		return "none"
	}
	active := 0
	for i := range gs {
		if gs[i].EndedAt == 0 {
			active++
		}
	}
	if active == 0 {
		if len(gs) == 1 {
			return "1 ended"
		}
		return fmt.Sprintf("%d ended", len(gs))
	}
	if active == len(gs) {
		if active == 1 {
			return "1 active"
		}
		return fmt.Sprintf("%d active", active)
	}
	return fmt.Sprintf("%d active, %d total", active, len(gs))
}
