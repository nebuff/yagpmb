package bot

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

// Giveaways post one embed with an Enter button. Members enter by clicking the
// button, and the bot picks random winners when the end time arrives.

const (
	giveawayPrefix         = "giveaway:"
	giveawayActiveColor    = 0x5865f2
	giveawayEndedColor     = 0x99aab5
	maxGiveawayWinners     = 20
	minGiveawayDuration    = time.Second
	maxGiveawayDuration    = 365 * 24 * time.Hour
	giveawayLoopInterval   = 5 * time.Second
	giveawayListLineBudget = 3500
)

func (b *Bot) registerGiveaways() {
	b.addCommand(&Command{
		Name: "giveaway", Category: "Giveaways",
		Description: "Start giveaways with an Enter button, end them, pick winners and reroll winners.",
		Permissions: []string{"manageMessages", "manageCommunity"},
		Run:         (*Bot).cmdGiveaway,
	})
}

func giveawayHelp() string {
	return "**Giveaways**\n" +
		"`/giveaway create prize:<prize> duration:<time> [winners:<count>] [channel:<#channel>] [role:<@role>] [description:<text>]` — posts a giveaway with an **Enter giveaway** button\n" +
		"`/giveaway list` — lists giveaways\n" +
		"`/giveaway show id:<n>` — shows one giveaway\n" +
		"`/giveaway end id:<n>` — ends a giveaway now and picks the winners\n" +
		"`/giveaway reroll id:<n> [winners:<count>]` — picks new winner(s) to replace old winners (default is 1)\n" +
		"`/giveaway delete id:<n>` — deletes a giveaway and its message\n\n" +
		"Members click **Enter giveaway** to join. Each member can enter once. When the time ends, the bot picks random winner(s) from the entries and announces them in the channel. Use `duration` formats like `10m`, `2h`, `1d` or `1w`. Use `role` to require a role to enter. Up to 20 winners can be picked.\n" +
		"The bot needs the **Send messages** permission."
}

func (b *Bot) cmdGiveaway(c *CmdCtx) error {
	sub := "list"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "list", "ls":
		return b.listGiveawaysCmd(c)
	case "help":
		b.reply(c, giveawayHelp())
		return nil
	case "show", "info":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("giveaway", "show")+"`")
			return nil
		}
		id, ok := parseGiveawayID(c.Args[1])
		if !ok {
			b.reply(c, "❌ Give the giveaway number.")
			return nil
		}
		return b.showGiveawayCmd(c, id)
	case "create", "start":
		if len(c.Args) < 5 {
			b.reply(c, "Usage: `"+slashSubUsage("giveaway", "create")+"`")
			return nil
		}
		winners := 1
		if s := strings.TrimSpace(c.Args[3]); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > maxGiveawayWinners {
				b.reply(c, fmt.Sprintf("❌ Winners must be a number from 1 to %d.", maxGiveawayWinners))
				return nil
			}
			winners = n
		}
		channelID := c.ChannelID
		if channelArg := strings.TrimSpace(c.Args[4]); channelArg != "" {
			ch, err := b.findTextChannel(c.CommunityID, channelArg)
			if err != nil {
				b.reply(c, "❌ "+err.Error())
				return nil
			}
			channelID = ch.ID
		}
		roleArg := ""
		if len(c.Args) > 5 {
			roleArg = c.Args[5]
		}
		desc := ""
		if len(c.Args) > 6 {
			desc = c.Args[6]
		}
		g, errMsg, err := b.createGiveaway(c.CommunityID, channelID, c.Args[1], desc, c.Args[2], winners, roleArg, c.Author.ID, c.Author.Name())
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		b.reply(c, fmt.Sprintf("✅ Started giveaway `#%d` in %s. Ends %s. Members can click **Enter giveaway**.",
			g.ID, mentionChannel(g.ChannelID), formatUnixTime(g.EndsAt)))
		return nil
	case "end", "stop":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("giveaway", "end")+"`")
			return nil
		}
		id, ok := parseGiveawayID(c.Args[1])
		if !ok {
			b.reply(c, "❌ Give the giveaway number.")
			return nil
		}
		g, winners, errMsg, warning, err := b.endGiveawayByID(c.CommunityID, id)
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		var out string
		if len(winners) == 0 {
			out = fmt.Sprintf("✅ Ended giveaway `#%d` (**%s**). It had no entries, so no winner was picked.", g.ID, g.Prize)
		} else {
			out = fmt.Sprintf("✅ Ended giveaway `#%d` (**%s**). Winner(s): %s.", g.ID, g.Prize, giveawayWinnerMentions(winners))
		}
		if warning != "" {
			out += "\n" + warning
		}
		b.reply(c, truncate(out, 4000))
		return nil
	case "reroll":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("giveaway", "reroll")+"`")
			return nil
		}
		id, ok := parseGiveawayID(c.Args[1])
		if !ok {
			b.reply(c, "❌ Give the giveaway number.")
			return nil
		}
		count := 1
		if len(c.Args) > 2 {
			if s := strings.TrimSpace(c.Args[2]); s != "" {
				n, err := strconv.Atoi(s)
				if err != nil || n < 1 || n > maxGiveawayWinners {
					b.reply(c, fmt.Sprintf("❌ Winners must be a number from 1 to %d.", maxGiveawayWinners))
					return nil
				}
				count = n
			}
		}
		g, newWinners, errMsg, warning, err := b.rerollGiveaway(c.CommunityID, id, count)
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		out := fmt.Sprintf("🎉 Rerolled giveaway `#%d` (**%s**). New winner(s): %s.", g.ID, g.Prize, giveawayWinnerMentions(newWinners))
		if warning != "" {
			out += "\n" + warning
		}
		b.reply(c, truncate(out, 4000))
		return nil
	case "delete", "del", "rm":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("giveaway", "delete")+"`")
			return nil
		}
		id, ok := parseGiveawayID(c.Args[1])
		if !ok {
			b.reply(c, "❌ Give the giveaway number.")
			return nil
		}
		warning, errMsg, err := b.deleteGiveawayByID(c.CommunityID, id)
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		out := fmt.Sprintf("✅ Deleted giveaway `#%d`.", id)
		if warning != "" {
			out += "\n" + warning
		}
		b.reply(c, out)
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand.\n\n"+giveawayHelp())
		return nil
	}
}

func (b *Bot) listGiveawaysCmd(c *CmdCtx) error {
	gs, err := b.db.ListGiveaways(c.CommunityID)
	if err != nil {
		return err
	}
	if len(gs) == 0 {
		b.reply(c, "No giveaways yet. Start one with `/giveaway create prize:<prize> duration:<time>`.")
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Giveaways** (%d)\n", len(gs))
	for i := range gs {
		if sb.Len() > giveawayListLineBudget {
			fmt.Fprintf(&sb, "… and %d more.\n", len(gs)-i)
			break
		}
		g := &gs[i]
		count, cerr := b.db.CountGiveawayEntries(g.ID)
		if cerr != nil {
			b.log.Debug("could not count giveaway entries", "giveaway_id", g.ID, "err", cerr)
		}
		status := "active"
		tail := ""
		if g.EndedAt == 0 {
			tail = ", ends " + formatUnixTime(g.EndsAt)
		} else {
			status = "ended"
			tail = ", winners: " + giveawayWinnerMentions(g.Winners)
		}
		fmt.Fprintf(&sb, "• `#%d` **%s** in %s — %s, %s%s\n", g.ID, truncate(g.Prize, 80), mentionChannel(g.ChannelID), status, giveawayEntryLabel(count), tail)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) showGiveawayCmd(c *CmdCtx, id int64) error {
	g, err := b.db.GetGiveaway(c.CommunityID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			b.reply(c, fmt.Sprintf("❌ Giveaway `#%d` does not exist.", id))
			return nil
		}
		return err
	}
	count, err := b.db.CountGiveawayEntries(g.ID)
	if err != nil {
		return err
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Giveaway `#%d`**\n**Prize:** %s\n", g.ID, g.Prize)
	if g.EndedAt == 0 {
		fmt.Fprintf(&sb, "**Status:** active, ends %s\n", formatUnixTime(g.EndsAt))
	} else {
		fmt.Fprintf(&sb, "**Status:** ended %s\n", formatUnixTime(g.EndedAt))
	}
	fmt.Fprintf(&sb, "**Channel:** %s (message %d)\n", mentionChannel(g.ChannelID), g.MessageID)
	fmt.Fprintf(&sb, "**Winners:** %d\n**Entries:** %d\n", g.WinnerCount, count)
	if g.RequiredRoleID != 0 {
		label := mentionRole(g.RequiredRoleID)
		if n := b.roleNamesMap(c.CommunityID)[g.RequiredRoleID]; n != "" {
			label += " (" + n + ")"
		}
		fmt.Fprintf(&sb, "**Required role:** %s\n", label)
	}
	if g.HostID != 0 {
		host := mentionUser(g.HostID)
		if g.HostName != "" {
			host += " (" + truncate(g.HostName, 80) + ")"
		}
		fmt.Fprintf(&sb, "**Host:** %s\n", host)
	}
	if g.Description != "" {
		fmt.Fprintf(&sb, "**Description:** %s\n", truncate(g.Description, 500))
	}
	if g.EndedAt != 0 {
		fmt.Fprintf(&sb, "**Won by:** %s\n", giveawayWinnerMentions(g.Winners))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

// ---------------------------------------------------------------------------
// Shared operations used by the slash command, the GUI and the scheduler

func parseGiveawayID(s string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

func giveawayEntryLabel(n int) string {
	if n == 1 {
		return "1 entry"
	}
	return fmt.Sprintf("%d entries", n)
}

func giveawayWinnerMentions(ids []int64) string {
	if len(ids) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, mentionUser(id))
	}
	return strings.Join(parts, ", ")
}

func (b *Bot) checkGiveawayRole(communityID int64, role *mooted.Role) error {
	if role == nil {
		return errors.New("role not found")
	}
	if strings.EqualFold(role.Name, "@everyone") {
		return errors.New("cannot require the @everyone role")
	}
	if c, err := b.cache.Community(b.ctx(), communityID); err == nil && c != nil && c.EveryoneRoleID == role.ID {
		return errors.New("cannot require the @everyone role")
	}
	return nil
}

func (b *Bot) createGiveaway(communityID, channelID int64, prize, description, durationArg string, winnerCount int, roleArg string, hostID int64, hostName string) (*store.Giveaway, string, error) {
	prize = strings.TrimSpace(prize)
	if prize == "" {
		return nil, "❌ Give the giveaway a prize.", nil
	}
	if len([]rune(prize)) > 200 {
		return nil, "❌ The prize must be 200 characters or fewer.", nil
	}
	description = strings.TrimSpace(description)
	if len([]rune(description)) > 2000 {
		return nil, "❌ The description must be 2000 characters or fewer.", nil
	}
	d, err := parseDuration(durationArg)
	if err != nil || d < minGiveawayDuration {
		return nil, "❌ Give a valid duration like 10m, 2h, 1d or 1w.", nil
	}
	if d > maxGiveawayDuration {
		return nil, "❌ The duration must be 1 year or less.", nil
	}
	if winnerCount < 1 || winnerCount > maxGiveawayWinners {
		return nil, fmt.Sprintf("❌ Winners must be a number from 1 to %d.", maxGiveawayWinners), nil
	}
	if channelID < 1 {
		return nil, "❌ Choose a text channel.", nil
	}
	ch, err := b.findTextChannel(communityID, int64String(channelID))
	if err != nil {
		return nil, "❌ " + err.Error(), nil
	}
	requiredRoleID := int64(0)
	if strings.TrimSpace(roleArg) != "" {
		role, rerr := b.resolveRole(communityID, []string{roleArg})
		if rerr != nil {
			return nil, "❌ " + rerr.Error(), nil
		}
		if cerr := b.checkGiveawayRole(communityID, role); cerr != nil {
			return nil, "❌ " + cerr.Error(), nil
		}
		requiredRoleID = role.ID
	}

	now := nowUnix()
	g := &store.Giveaway{
		CommunityID:    communityID,
		ChannelID:      ch.ID,
		Prize:          prize,
		Description:    description,
		WinnerCount:    winnerCount,
		RequiredRoleID: requiredRoleID,
		HostID:         hostID,
		HostName:       strings.TrimSpace(hostName),
		EndsAt:         now + int64(d/time.Second),
		CreatedAt:      now,
	}
	if err := b.db.CreateGiveaway(g); err != nil {
		return nil, "", err
	}

	embed := b.giveawayEmbed(g, 0, b.roleNamesMap(communityID))
	msg, err := b.send(ch.ID, mooted.MessageOptions{
		Embeds:     []mooted.Embed{embed},
		Components: giveawayMessageComponents(g),
	})
	if err != nil {
		b.log.Warn("could not post giveaway", "community_id", communityID, "channel_id", ch.ID, "err", err)
		_, _ = b.db.DeleteGiveaway(communityID, g.ID)
		return nil, "❌ Could not post the giveaway: " + truncate(apiErrorText(err), 300), nil
	}
	if msg == nil || msg.ID == 0 {
		_, _ = b.db.DeleteGiveaway(communityID, g.ID)
		return nil, "❌ Could not post the giveaway.", nil
	}
	g.MessageID = msg.ID
	if err := b.db.SetGiveawayMessage(communityID, g.ID, msg.ID); err != nil {
		if derr := b.api.DeleteMessage(b.ctx(), ch.ID, msg.ID); derr != nil && !isNotFound(derr) {
			b.log.Debug("could not delete orphaned giveaway message", "err", derr)
		}
		_, _ = b.db.DeleteGiveaway(communityID, g.ID)
		return nil, "", err
	}
	b.log.Info("giveaway created", "community_id", communityID, "giveaway_id", g.ID, "channel_id", ch.ID, "winners", g.WinnerCount)
	return g, "", nil
}

func (b *Bot) giveawayEmbed(g *store.Giveaway, entries int, roleNames map[int64]string) mooted.Embed {
	color := giveawayActiveColor
	status := "Active"
	desc := strings.TrimSpace(g.Description)
	if g.EndedAt != 0 {
		color = giveawayEndedColor
		status = "Ended"
		line := "**Giveaway ended**"
		if len(g.Winners) > 0 {
			line += " — winner(s): " + giveawayWinnerMentions(g.Winners)
		} else {
			line += " — no valid entries, so no winner was picked."
		}
		if desc != "" {
			desc += "\n\n"
		}
		desc += line
	} else {
		line := "Click **Enter giveaway** to join."
		if desc != "" {
			desc += "\n\n"
		}
		desc += line
	}
	embed := mooted.Embed{
		Title:       "🎉 " + truncate(g.Prize, 250),
		Description: truncate(desc, 4096),
		Color:       mooted.Ptr(color),
		Fields: []mooted.EmbedField{
			{Name: "Status", Value: status, Inline: true},
			{Name: "Entries", Value: strconv.Itoa(entries), Inline: true},
			{Name: "Winners", Value: strconv.Itoa(g.WinnerCount), Inline: true},
		},
		Footer: &mooted.EmbedFooter{Text: fmt.Sprintf("Giveaway #%d", g.ID)},
	}
	if g.HostID != 0 {
		host := mentionUser(g.HostID)
		if g.HostName != "" {
			host += " (" + truncate(g.HostName, 60) + ")"
		}
		embed.Fields = append(embed.Fields, mooted.EmbedField{Name: "Host", Value: host, Inline: true})
	}
	if g.RequiredRoleID != 0 {
		label := mentionRole(g.RequiredRoleID)
		if n := roleNames[g.RequiredRoleID]; n != "" {
			label += " (" + n + ")"
		}
		embed.Fields = append(embed.Fields, mooted.EmbedField{Name: "Required role", Value: truncate(label, 1024)})
	}
	if g.EndedAt != 0 {
		embed.Fields = append(embed.Fields,
			mooted.EmbedField{Name: "Ended", Value: formatUnixTime(g.EndedAt), Inline: true},
			mooted.EmbedField{Name: "Winning entries", Value: truncate(giveawayWinnerMentions(g.Winners), 1024)},
		)
	} else {
		embed.Fields = append(embed.Fields, mooted.EmbedField{Name: "Ends", Value: formatUnixTime(g.EndsAt), Inline: true})
	}
	return embed
}

func giveawayMessageComponents(g *store.Giveaway) []mooted.Component {
	btn := mooted.Component{
		Type:     2,
		Style:    3,
		Label:    "Enter giveaway",
		CustomID: giveawayPrefix + "enter:" + int64String(g.ID),
	}
	if g.EndedAt != 0 {
		btn.Style = 2
		btn.Label = "Giveaway ended"
		btn.Disabled = true
	}
	return []mooted.Component{{Type: 1, Components: []mooted.Component{btn}}}
}

// syncGiveawayMessage edits the giveaway message to match the saved state.
func (b *Bot) syncGiveawayMessage(g *store.Giveaway) (string, error) {
	count, err := b.db.CountGiveawayEntries(g.ID)
	if err != nil {
		return "", err
	}
	embed := b.giveawayEmbed(g, count, b.roleNamesMap(g.CommunityID))
	_, err = b.api.EditMessage(b.ctx(), g.ChannelID, g.MessageID, mooted.EditMessageOptions{
		Embeds:          mooted.Some([]mooted.Embed{embed}),
		Components:      mooted.Some(giveawayMessageComponents(g)),
		AllowedMentions: mooted.NoMentions(),
	})
	if err != nil {
		b.log.Warn("could not update giveaway message", "community_id", g.CommunityID, "giveaway_id", g.ID, "message_id", g.MessageID, "err", err)
		return "⚠ Could not update the giveaway message: " + truncate(apiErrorText(err), 200), nil
	}
	return "", nil
}

func pickGiveawayWinners(entries []store.GiveawayEntry, count int, exclude map[int64]bool) []int64 {
	if count < 1 {
		return nil
	}
	eligible := make([]int64, 0, len(entries))
	seen := make(map[int64]bool, len(entries))
	for i := range entries {
		uid := entries[i].UserID
		if uid == 0 || seen[uid] || exclude[uid] {
			continue
		}
		seen[uid] = true
		eligible = append(eligible, uid)
	}
	if len(eligible) == 0 {
		return nil
	}
	if count > len(eligible) {
		count = len(eligible)
	}
	rand.Shuffle(len(eligible), func(i, j int) {
		eligible[i], eligible[j] = eligible[j], eligible[i]
	})
	return append([]int64(nil), eligible[:count]...)
}

func (b *Bot) sendGiveawayAnnouncement(g *store.Giveaway, winners []int64, reroll bool) error {
	var content string
	switch {
	case len(winners) == 0:
		content = fmt.Sprintf("😢 Giveaway `#%d` for **%s** ended with no entries, so no winner was picked.", g.ID, truncate(g.Prize, 300))
	case reroll:
		content = fmt.Sprintf("🎉 New winner(s) for giveaway `#%d` (**%s**): %s!", g.ID, truncate(g.Prize, 300), giveawayWinnerMentions(winners))
	default:
		content = fmt.Sprintf("🎉 Congratulations %s! You won **%s** in giveaway `#%d`!", giveawayWinnerMentions(winners), truncate(g.Prize, 300), g.ID)
	}
	msg := mooted.MessageOptions{Content: truncate(content, 4000)}
	if len(winners) > 0 {
		msg.AllowedMentions = &mooted.AllowedMentions{Parse: []string{}, Users: winners}
	}
	_, err := b.send(g.ChannelID, msg)
	return err
}

func (b *Bot) endGiveawayByID(communityID, id int64) (*store.Giveaway, []int64, string, string, error) {
	g, err := b.db.GetGiveaway(communityID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, fmt.Sprintf("❌ Giveaway `#%d` does not exist.", id), "", nil
		}
		return nil, nil, "", "", err
	}
	if g.EndedAt != 0 {
		return g, g.Winners, fmt.Sprintf("❌ Giveaway `#%d` has already ended.", id), "", nil
	}
	return b.finishGiveaway(g, nowUnix())
}

func (b *Bot) finishGiveaway(g *store.Giveaway, now int64) (*store.Giveaway, []int64, string, string, error) {
	entries, err := b.db.ListGiveawayEntries(g.ID)
	if err != nil {
		return g, nil, "", "", err
	}
	winners := pickGiveawayWinners(entries, g.WinnerCount, nil)
	updated, err := b.db.EndGiveaway(g.CommunityID, g.ID, winners, now)
	if err != nil {
		return g, nil, "", "", err
	}
	if !updated {
		return g, nil, fmt.Sprintf("❌ Giveaway `#%d` has already ended.", g.ID), "", nil
	}
	g.EndedAt = now
	g.Winners = winners

	var warnings []string
	if notice, serr := b.syncGiveawayMessage(g); serr != nil {
		return g, winners, "", strings.Join(warnings, "\n"), serr
	} else if notice != "" {
		warnings = append(warnings, notice)
	}
	if err := b.sendGiveawayAnnouncement(g, winners, false); err != nil {
		b.log.Warn("could not announce giveaway winners", "community_id", g.CommunityID, "giveaway_id", g.ID, "err", err)
		warnings = append(warnings, "⚠ Could not announce the winners: "+truncate(apiErrorText(err), 200))
	}
	b.log.Info("giveaway ended", "community_id", g.CommunityID, "giveaway_id", g.ID, "entries", len(entries), "winners", winners)
	return g, winners, "", strings.Join(warnings, "\n"), nil
}

func (b *Bot) rerollGiveaway(communityID, id int64, count int) (*store.Giveaway, []int64, string, string, error) {
	g, err := b.db.GetGiveaway(communityID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, fmt.Sprintf("❌ Giveaway `#%d` does not exist.", id), "", nil
		}
		return nil, nil, "", "", err
	}
	if g.EndedAt == 0 {
		return g, nil, fmt.Sprintf("❌ Giveaway `#%d` has not ended yet. End it first.", id), "", nil
	}
	if count < 1 {
		count = 1
	}
	if count > maxGiveawayWinners {
		return g, nil, fmt.Sprintf("❌ Pick at most %d new winners.", maxGiveawayWinners), "", nil
	}
	entries, err := b.db.ListGiveawayEntries(g.ID)
	if err != nil {
		return g, nil, "", "", err
	}
	current := make(map[int64]bool, len(g.Winners))
	for _, uid := range g.Winners {
		current[uid] = true
	}
	eligible := 0
	for i := range entries {
		if !current[entries[i].UserID] {
			eligible++
		}
	}
	if eligible < count {
		return g, nil, fmt.Sprintf("❌ Not enough entrants to reroll: need %d new winner(s), but only %d entrant(s) have not won yet.", count, eligible), "", nil
	}
	newWinners := pickGiveawayWinners(entries, count, current)
	if len(newWinners) == 0 {
		return g, nil, "❌ Not enough entrants to reroll.", "", nil
	}
	keep := len(g.Winners) - count
	if keep < 0 {
		keep = 0
	}
	next := make([]int64, 0, keep+len(newWinners))
	next = append(next, g.Winners[:keep]...)
	next = append(next, newWinners...)
	updated, err := b.db.SetGiveawayWinners(communityID, id, next)
	if err != nil {
		return g, nil, "", "", err
	}
	if !updated {
		return g, nil, fmt.Sprintf("❌ Giveaway `#%d` no longer exists or has not ended.", id), "", nil
	}
	g.Winners = next

	var warnings []string
	if notice, serr := b.syncGiveawayMessage(g); serr != nil {
		return g, newWinners, "", strings.Join(warnings, "\n"), serr
	} else if notice != "" {
		warnings = append(warnings, notice)
	}
	if err := b.sendGiveawayAnnouncement(g, newWinners, true); err != nil {
		b.log.Warn("could not announce rerolled giveaway winners", "community_id", g.CommunityID, "giveaway_id", g.ID, "err", err)
		warnings = append(warnings, "⚠ Could not announce the new winners: "+truncate(apiErrorText(err), 200))
	}
	b.log.Info("giveaway rerolled", "community_id", g.CommunityID, "giveaway_id", g.ID, "new_winners", newWinners)
	return g, newWinners, "", strings.Join(warnings, "\n"), nil
}

func (b *Bot) deleteGiveawayByID(communityID, id int64) (string, string, error) {
	g, err := b.db.GetGiveaway(communityID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", fmt.Sprintf("❌ Giveaway `#%d` no longer exists.", id), nil
		}
		return "", "", err
	}
	removed, err := b.db.DeleteGiveaway(communityID, id)
	if err != nil {
		return "", "", err
	}
	if !removed {
		return "", fmt.Sprintf("❌ Giveaway `#%d` no longer exists.", id), nil
	}
	if g.MessageID != 0 {
		if err := b.api.DeleteMessage(b.ctx(), g.ChannelID, g.MessageID); err != nil && !isNotFound(err) {
			b.log.Warn("could not delete giveaway message", "community_id", communityID, "giveaway_id", id, "message_id", g.MessageID, "err", err)
			return "⚠ Deleted the giveaway, but could not delete its message: " + truncate(apiErrorText(err), 200), "", nil
		}
	}
	b.log.Info("giveaway deleted", "community_id", communityID, "giveaway_id", id)
	return "", "", nil
}

// ---------------------------------------------------------------------------
// Scheduler

func (b *Bot) giveawayLoop(ctx context.Context) {
	ticker := time.NewTicker(giveawayLoopInterval)
	defer ticker.Stop()
	b.processDueGiveaways()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.processDueGiveaways()
		}
	}
}

func (b *Bot) processDueGiveaways() {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("panic in giveaway loop", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	now := nowUnix()
	due, err := b.db.DueGiveaways(now)
	if err != nil {
		b.log.Error("could not read due giveaways", "err", err)
		return
	}
	for i := range due {
		g := &due[i]
		if !b.moduleActive(g.CommunityID, "giveaways") {
			continue
		}
		_, _, errMsg, warning, err := b.finishGiveaway(g, now)
		if err != nil {
			b.log.Warn("could not end due giveaway", "community_id", g.CommunityID, "giveaway_id", g.ID, "err", err)
			continue
		}
		if errMsg != "" {
			b.log.Debug("due giveaway was already ended", "giveaway_id", g.ID)
			continue
		}
		if warning != "" {
			b.log.Warn("due giveaway ended with a warning", "giveaway_id", g.ID, "warning", warning)
		}
	}
}

// ---------------------------------------------------------------------------
// Component interactions (Enter button)

func (b *Bot) handleGiveawayComponent(in *mooted.Interaction) {
	if !b.moduleActive(interactionCommunityID(in), "giveaways") {
		b.respondInteraction(in, "The Giveaways module is disabled. Ask a manager to turn it on in `/gui`.")
		return
	}
	rest := strings.TrimPrefix(in.CustomID, giveawayPrefix)
	action, arg, _ := strings.Cut(rest, ":")
	switch action {
	case "enter":
		b.handleGiveawayEnter(in, arg)
	default:
		b.respondInteraction(in, "❌ This giveaway control is not supported.")
	}
}

func interactionUserID(in *mooted.Interaction) int64 {
	if in == nil {
		return 0
	}
	if in.User.ID != 0 {
		return in.User.ID
	}
	return in.UserID
}

func interactionUserName(in *mooted.Interaction) string {
	if in == nil {
		return ""
	}
	if n := strings.TrimSpace(in.User.Name()); n != "" {
		return n
	}
	return strings.TrimSpace(in.User.Username)
}

func (b *Bot) interactionHasRole(in *mooted.Interaction, communityID, userID, roleID int64) (bool, error) {
	if roleID == 0 {
		return true, nil
	}
	if in != nil && in.Member != nil {
		for _, id := range in.Member.RoleIDs {
			if id == roleID {
				return true, nil
			}
		}
	}
	m, err := b.cache.Member(b.ctx(), communityID, userID)
	if err != nil {
		return false, err
	}
	if m == nil {
		return false, nil
	}
	for _, id := range m.RoleIDs {
		if id == roleID {
			return true, nil
		}
	}
	return false, nil
}

func (b *Bot) handleGiveawayEnter(in *mooted.Interaction, idStr string) {
	id, ok := parseGiveawayID(idStr)
	if !ok {
		b.respondInteraction(in, "❌ That giveaway is not valid.")
		return
	}
	g, err := b.db.GetGiveaway(interactionCommunityID(in), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			b.respondInteraction(in, "❌ That giveaway no longer exists.")
			return
		}
		b.log.Warn("could not load giveaway for entry", "community_id", interactionCommunityID(in), "giveaway_id", id, "err", err)
		b.respondInteraction(in, "❌ Could not load the giveaway. Try again later.")
		return
	}
	now := nowUnix()
	if g.EndedAt != 0 || g.EndsAt <= now {
		b.respondInteraction(in, "❌ This giveaway has ended.")
		return
	}
	uid := interactionUserID(in)
	if uid == 0 {
		return
	}
	if g.RequiredRoleID != 0 {
		has, rerr := b.interactionHasRole(in, g.CommunityID, uid, g.RequiredRoleID)
		if rerr != nil {
			b.log.Warn("could not check giveaway role", "community_id", g.CommunityID, "user_id", uid, "role_id", g.RequiredRoleID, "err", rerr)
			b.respondInteraction(in, "❌ Could not check your roles. Try again later.")
			return
		}
		if !has {
			b.respondInteraction(in, fmt.Sprintf("❌ You need the role %s to enter this giveaway.", mentionRole(g.RequiredRoleID)))
			return
		}
	}
	added, err := b.db.AddGiveawayEntry(g.ID, uid, interactionUserName(in), now)
	if err != nil {
		b.log.Warn("could not add giveaway entry", "community_id", g.CommunityID, "giveaway_id", g.ID, "user_id", uid, "err", err)
		b.respondInteraction(in, "❌ Could not enter the giveaway. Try again later.")
		return
	}
	if !added {
		b.respondInteraction(in, fmt.Sprintf("✅ You are already entered in giveaway `#%d`.", g.ID))
		return
	}
	b.respondInteraction(in, fmt.Sprintf("🎉 You entered giveaway `#%d` for **%s**! Good luck.", g.ID, truncate(g.Prize, 200)))
	if notice, serr := b.syncGiveawayMessage(g); serr != nil {
		b.log.Warn("could not refresh giveaway message after entry", "giveaway_id", g.ID, "err", serr)
	} else if notice != "" {
		b.log.Warn("giveaway message refresh warning", "giveaway_id", g.ID, "warning", notice)
	}
	b.log.Info("giveaway entry", "community_id", g.CommunityID, "giveaway_id", g.ID, "user_id", uid)
}
