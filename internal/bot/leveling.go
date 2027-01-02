package bot

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

const guiLevelModalID = "gui:levelmodal"

func (b *Bot) registerLeveling() {
	b.addCommand(&Command{
		Name:        "level",
		Category:    "Leveling",
		Description: "Shows your level, XP and rank, the leaderboard, or resets levels.",
		Run:         (*Bot).cmdLevel,
	})
}

// xpForLevel returns the total XP needed to reach a level.
func xpForLevel(level int) int {
	if level <= 0 {
		return 0
	}
	return 100 * level * level
}

// levelForXP returns the level for a total XP amount.
func levelForXP(xp int) int {
	if xp < 100 {
		return 0
	}
	level := int(math.Sqrt(float64(xp) / 100))
	for level > 0 && xpForLevel(level) > xp {
		level--
	}
	for xpForLevel(level+1) <= xp {
		level++
	}
	return level
}

// ---------------------------------------------------------------------------
// XP tracking on messages

// trackLevelingMessage adds XP for a message and announces level ups.
func (b *Bot) trackLevelingMessage(msg *mooted.Message, now time.Time) {
	if msg == nil || msg.Author.ID == 0 || msg.Author.IsBot() {
		return
	}
	if !b.moduleActive(msg.CommunityID, "leveling") {
		return
	}
	cfg, err := b.db.GetLevelConfig(msg.CommunityID)
	if err != nil {
		b.log.Debug("leveling: load config", "err", err)
		return
	}
	if cfg.CooldownSecs > 0 {
		if row, gerr := b.db.GetLevel(msg.CommunityID, msg.Author.ID); gerr == nil && row.LastXPAt > 0 && now.Unix()-row.LastXPAt < int64(cfg.CooldownSecs) {
			return
		}
	}
	minXP, maxXP := cfg.MinXP, cfg.MaxXP
	if minXP < 1 {
		minXP = 1
	}
	if maxXP < minXP {
		maxXP = minXP
	}
	xp := minXP
	if maxXP > minXP {
		xp += rand.Intn(maxXP - minXP + 1)
	}
	before, _ := b.db.GetLevel(msg.CommunityID, msg.Author.ID)
	oldLevel := levelForXP(before.XP)
	username := msg.Author.Username
	if username == "" {
		username = msg.Author.Name()
	}
	row, err := b.db.AddLevelXP(msg.CommunityID, msg.Author.ID, username, xp, now.Unix())
	if err != nil {
		b.log.Debug("leveling: add xp", "err", err)
		return
	}
	newLevel := levelForXP(row.XP)
	if newLevel <= oldLevel || !cfg.Announce || msg.CommunityID == 0 {
		return
	}
	channelID := cfg.AnnounceChannel
	if channelID == 0 {
		channelID = msg.ChannelID
	}
	if channelID == 0 {
		return
	}
	embed := mooted.Embed{
		Title:       "Level up!",
		Description: fmt.Sprintf("🎉 %s reached **level %d**!", mentionUser(msg.Author.ID), newLevel),
		Color:       mooted.Ptr(guiModuleEnabledColor),
		Footer:      &mooted.EmbedFooter{Text: fmt.Sprintf("%d XP", row.XP)},
	}
	if err := b.sendEmbed(channelID, embed); err != nil {
		b.log.Debug("leveling: could not announce level up", "err", err)
	}
}

// ---------------------------------------------------------------------------
// /level command

func levelingHelp() string {
	return "**Leveling**\n" +
		"Members gain XP for messages and level up. Each level needs more XP: level 1 needs 100 XP, level 2 needs 400 XP, level 3 needs 900 XP.\n" +
		"`/level rank [user]` — show your level or another member's level and rank\n" +
		"`/level leaderboard [count]` — show the top members\n" +
		"Use the Leveling panel in `/gui` to turn the module on, change the cooldown, XP range and announce channel, or reset the leaderboard."
}

func (b *Bot) cmdLevel(c *CmdCtx) error {
	sub := "rank"
	if len(c.Args) > 0 && strings.TrimSpace(c.Args[0]) != "" {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "help":
		b.reply(c, levelingHelp())
		return nil
	case "rank", "level", "me":
		targetID := c.Author.ID
		targetName := c.Author.Name()
		if len(c.Args) > 1 && strings.TrimSpace(c.Args[1]) != "" && c.Args[1] != "-" {
			m, ok := b.requireMember(c, c.Args[1])
			if !ok {
				return nil
			}
			targetID = m.User.ID
			targetName = m.User.Name()
		}
		row, err := b.db.GetLevel(c.CommunityID, targetID)
		if err != nil {
			return err
		}
		rank, err := b.db.LevelRank(c.CommunityID, targetID)
		if err != nil {
			return err
		}
		level := levelForXP(row.XP)
		current := xpForLevel(level)
		next := xpForLevel(level + 1)
		needed := next - current
		into := row.XP - current
		if into < 0 {
			into = 0
		}
		rankText := "unranked"
		if rank > 0 {
			rankText = fmt.Sprintf("#%d", rank)
		}
		var sb strings.Builder
		if targetID == c.Author.ID {
			sb.WriteString("**Your level**\n")
		} else {
			sb.WriteString("**Level of " + truncate(targetName, 60) + "**\n")
		}
		fmt.Fprintf(&sb, "**Level:** %d\n**XP:** %d / %d to level %d\n**Rank:** %s\n**Messages counted:** %d",
			level, row.XP, next, level+1, rankText, row.Messages)
		if needed > 0 {
			fmt.Fprintf(&sb, "\n**Progress:** %d / %d XP", into, needed)
		}
		b.reply(c, sb.String())
		return nil
	case "leaderboard", "top", "lb":
		limit := 10
		if len(c.Args) > 1 && strings.TrimSpace(c.Args[1]) != "" && c.Args[1] != "-" {
			if n, err := strconv.Atoi(strings.TrimSpace(c.Args[1])); err == nil && n > 0 {
				limit = n
			}
		}
		if limit > 25 {
			limit = 25
		}
		rows, err := b.db.ListLevels(c.CommunityID, limit)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			b.reply(c, "No one has XP yet. Send messages to start leveling up.")
			return nil
		}
		var sb strings.Builder
		sb.WriteString("**XP leaderboard**\n")
		for i := range rows {
			r := &rows[i]
			fmt.Fprintf(&sb, "`#%d` %s — level %d · %d XP\n", i+1, mentionUser(r.UserID), levelForXP(r.XP), r.XP)
		}
		b.reply(c, truncate(sb.String(), 4000))
		return nil
	default:
		b.reply(c, "❌ Unknown level subcommand.\n\n"+levelingHelp())
		return nil
	}
}

// ---------------------------------------------------------------------------
// /gui leveling panel

func (b *Bot) guiHandleLeveling(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiLevelingView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleLevelEditForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetLevelConfig(communityID)
	if err != nil {
		embed, comps := b.guiLevelingView(communityID, "❌ Could not load leveling settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	announceOpts := []mooted.SelectOption{
		{Label: "On — announce level ups", Value: "on", Default: cfg.Announce},
		{Label: "Off — do not announce", Value: "off", Default: !cfg.Announce},
	}
	channelSelect := guiModalSelectOptional(guiModalChannelSelect("channel", "Announce channel (optional)"))
	if cfg.AnnounceChannel != 0 {
		channelSelect = guiModalDefaults(channelSelect, cfg.AnnounceChannel)
	}
	b.guiOpenModal(in, guiLevelModalID, "Leveling settings",
		guiModalPart("Announcements", "Send a message when a member levels up.", guiModalRadio("announce", announceOpts)),
		guiModalPart("Announce channel", "Where level-up messages go. Leave empty for the same channel.", channelSelect),
		guiModalPart("Cooldown", "Time between XP gains, like 30s, 1m or 0s for none.", guiModalInputPrefilled("cooldown", "60s", formatDuration(time.Duration(cfg.CooldownSecs)*time.Second), 1, 30)),
		guiModalPart("Min XP", "Lowest XP a message gives (1-1000).", guiModalInputPrefilled("min_xp", "15", strconv.Itoa(cfg.MinXP), 1, 5)),
		guiModalPart("Max XP", "Highest XP a message gives (1-1000).", guiModalInputPrefilled("max_xp", "25", strconv.Itoa(cfg.MaxXP), 1, 5)),
	)
}

func (b *Bot) guiHandleLevelModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	cfg, err := b.db.GetLevelConfig(communityID)
	if err != nil {
		b.log.Warn("gui: load leveling config", "err", err)
		embed, comps := b.guiLevelingView(communityID, "❌ Could not load leveling settings.")
		b.guiUpdate(in, embed, comps)
		return
	}
	notice := ""
	if v := strings.ToLower(strings.TrimSpace(interactionFieldString(in, "announce"))); v != "" {
		cfg.Announce = v == "on" || v == "true" || v == "yes"
	}
	if id, ok := interactionFieldID(in, "channel"); ok && id > 0 {
		cfg.AnnounceChannel = id
	} else {
		cfg.AnnounceChannel = 0
	}
	if v := strings.TrimSpace(interactionFieldString(in, "cooldown")); v != "" {
		d, derr := parseDuration(v)
		if derr != nil || d < 0 || d > 365*24*time.Hour {
			notice = "❌ Cooldown must be a duration like 30s, 1m or 0s."
		} else {
			cfg.CooldownSecs = int(d / time.Second)
		}
	}
	if notice == "" {
		if v := strings.TrimSpace(interactionFieldString(in, "min_xp")); v != "" {
			if n, aerr := strconv.Atoi(v); aerr != nil || n < 1 || n > 1000 {
				notice = "❌ Min XP must be a number from 1 to 1000."
			} else {
				cfg.MinXP = n
			}
		}
	}
	if notice == "" {
		if v := strings.TrimSpace(interactionFieldString(in, "max_xp")); v != "" {
			if n, aerr := strconv.Atoi(v); aerr != nil || n < 1 || n > 1000 {
				notice = "❌ Max XP must be a number from 1 to 1000."
			} else {
				cfg.MaxXP = n
			}
		}
	}
	if notice == "" && cfg.MaxXP < cfg.MinXP {
		notice = "❌ Max XP must be at least Min XP."
	}
	if notice == "" {
		if err := b.db.SetLevelConfig(cfg, nowUnix()); err != nil {
			b.log.Warn("gui: save leveling config", "err", err)
			notice = "❌ Could not save leveling settings."
		} else {
			notice = "✅ Leveling settings saved."
		}
	}
	embed, comps := b.guiLevelingView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleLevelReset(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	notice := "✅ Leveling leaderboard reset."
	if err := b.db.ResetLevels(communityID); err != nil {
		b.log.Warn("gui: reset levels", "err", err)
		notice = "❌ Could not reset the leveling leaderboard."
	}
	embed, comps := b.guiLevelingView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiLevelingView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	cfg, err := b.db.GetLevelConfig(communityID)
	if err != nil {
		b.log.Warn("gui: load leveling config", "err", err)
		cfg = store.DefaultLevelConfig(communityID)
	}
	rows, err := b.db.ListLevels(communityID, 5)
	if err != nil {
		b.log.Warn("gui: list levels", "err", err)
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n\n")
	}
	sb.WriteString("Members gain XP for messages and level up. Use `/level rank` and `/level leaderboard`.\n\n")
	announceText := "off"
	if cfg.Announce {
		announceText = "on"
	}
	channelText := "same channel"
	if cfg.AnnounceChannel != 0 {
		channelText = mentionChannel(cfg.AnnounceChannel)
	}
	cooldownText := "off"
	if cfg.CooldownSecs > 0 {
		cooldownText = formatDuration(time.Duration(cfg.CooldownSecs) * time.Second)
	}
	fmt.Fprintf(&sb, "**Announcements:** %s\n**Announce channel:** %s\n**Cooldown:** %s\n**XP per message:** %d–%d\n\n", announceText, channelText, cooldownText, cfg.MinXP, cfg.MaxXP)
	if len(rows) == 0 {
		sb.WriteString("No one has XP yet.")
	} else {
		sb.WriteString("**Top members**\n")
		for i := range rows {
			r := &rows[i]
			fmt.Fprintf(&sb, "`#%d` %s — level %d · %d XP\n", i+1, mentionUser(r.UserID), levelForXP(r.XP), r.XP)
		}
	}
	embed := mooted.Embed{
		Title:       "Leveling",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{
		guiRow(
			guiButton("Edit settings", 1, guiPrefix+"leveledit"),
			guiButton("Reset leaderboard", 4, guiPrefix+"levelreset"),
			guiButton("Refresh", 2, guiPrefix+"leveling"),
		),
		guiRow(guiButton("Back", 2, guiPrefix+"home")),
	}
	return embed, comps
}
