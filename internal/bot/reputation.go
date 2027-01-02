package bot

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"yagpmb/internal/store"
)

func (b *Bot) registerReputation() {
	b.addCommand(&Command{
		Name: "rep", Category: "Reputation",
		Description: "Gives or takes reputation points, shows the leaderboard and shows reputation history.",
		Run:         (*Bot).cmdRep,
	})
}

func (b *Bot) cmdRep(c *CmdCtx) error {
	sub := "leaderboard"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "give", "take", "g", "t":
		return b.repTransfer(c, sub)
	case "leaderboard", "top", "lb", "list":
		return b.repLeaderboard(c)
	case "log", "history":
		return b.repLog(c)
	default:
		b.reply(c, "❌ Unknown subcommand. Use `give`, `take`, `leaderboard` or `log`.")
		return nil
	}
}

func (b *Bot) repAllowedAdmin(c *CmdCtx, cfg *store.RepConfig) bool {
	if cfg != nil && cfg.AdminRoleID != 0 {
		if m, err := b.cache.Member(b.ctx(), c.CommunityID, c.Author.ID); err == nil && m != nil {
			for _, id := range m.RoleIDs {
				if id == cfg.AdminRoleID {
					return true
				}
			}
		}
	}
	ok, err := b.hasPermission(c.CommunityID, c.Author.ID, "manageRoles", "manageCommunity")
	return err == nil && ok
}

func (b *Bot) repTransfer(c *CmdCtx, sub string) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashSubUsage("rep", "give")+"`")
		return nil
	}
	cfg, err := b.db.GetRepConfig(c.CommunityID)
	if err != nil {
		return err
	}
	m, ok := b.requireMember(c, c.Args[1])
	if !ok {
		return nil
	}
	if m.ID == c.Author.ID {
		b.reply(c, "❌ You cannot give or take points from yourself.")
		return nil
	}
	amount := 1
	rest := c.Args[2:]
	if len(rest) > 0 {
		if n, err := strconv.Atoi(rest[0]); err == nil {
			amount = n
			rest = rest[1:]
		}
	}
	if amount < 1 {
		b.reply(c, "❌ Points must be at least 1.")
		return nil
	}
	isAdmin := b.repAllowedAdmin(c, cfg)
	if !isAdmin {
		if amount > cfg.MaxPoints {
			b.reply(c, fmt.Sprintf("❌ You can give at most %d %s at a time.", cfg.MaxPoints, cfg.PointsName))
			return nil
		}
		if cfg.CooldownSecs > 0 {
			last, err := b.db.LastRepTransfer(c.CommunityID, c.Author.ID, m.ID)
			if err != nil {
				return err
			}
			if wait := int64(cfg.CooldownSecs) - (nowUnix() - last); last > 0 && wait > 0 {
				b.reply(c, fmt.Sprintf("⏳ You can give %s again in %s.", mentionUser(m.ID), formatDuration(time.Duration(wait)*time.Second)))
				return nil
			}
		}
	} else if amount > 1000 {
		amount = 1000
	}
	delta := amount
	if sub == "take" || sub == "t" {
		delta = -amount
	}
	reason := strings.TrimSpace(strings.Join(rest, " "))
	total, err := b.db.AddRepPoints(c.CommunityID, m.ID, delta, nowUnix())
	if err != nil {
		return err
	}
	_ = b.db.AddRepLog(&store.RepLogEntry{
		CommunityID:  c.CommunityID,
		SenderID:     c.Author.ID,
		SenderName:   authorName(c.Author),
		ReceiverID:   m.ID,
		ReceiverName: memberDisplayName(m),
		Points:       delta,
		Reason:       reason,
		CreatedAt:    nowUnix(),
	})
	verb := "gave"
	if delta < 0 {
		verb = "took"
	}
	msg := fmt.Sprintf("⭐ %s %s %d %s to %s. They now have %d.", authorName(c.Author), verb, amount, cfg.PointsName, mentionUser(m.ID), total)
	if reason != "" {
		msg += " Reason: " + truncate(reason, 200)
	}
	b.reply(c, msg)
	return nil
}

func applyRepSetting(cfg *store.RepConfig, key, val string) string {
	switch key {
	case "points_name", "name":
		val = strings.TrimSpace(val)
		if val == "" || len([]rune(val)) > 40 {
			return "points_name must be 1 to 40 characters."
		}
		cfg.PointsName = val
	case "cooldown":
		if val == "off" || val == "0" || val == "none" {
			cfg.CooldownSecs = 0
			return ""
		}
		d, err := parseDuration(val)
		if err != nil || d < 0 {
			return "cooldown must be a duration like 30m, 1h or off."
		}
		if d > 365*24*time.Hour {
			return "cooldown cannot be longer than 1 year."
		}
		cfg.CooldownSecs = int(d / time.Second)
	case "max", "max_points":
		n, err := strconv.Atoi(val)
		if err != nil || n < 1 || n > 1000 {
			return "max_points must be a number from 1 to 1000."
		}
		cfg.MaxPoints = n
	case "admin_role":
		roleArg := strings.TrimSpace(val)
		if roleArg == "off" || roleArg == "none" || roleArg == "0" || roleArg == "-" {
			cfg.AdminRoleID = 0
			return ""
		}
		role, err := parseRoleOption(roleArg)
		if err != nil {
			return err.Error()
		}
		cfg.AdminRoleID = role
	default:
		return "Unknown setting `" + key + "`. Use points_name, cooldown, max_points or admin_role."
	}
	return ""
}

// parseRoleOption accepts a role mention, role ID or raw numeric string.
func parseRoleOption(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<@&") && strings.HasSuffix(s, ">") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, "<@&"), ">")
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id < 1 {
		return 0, errors.New("admin_role must be a role mention or numeric role ID.")
	}
	return id, nil
}

func (b *Bot) repLeaderboard(c *CmdCtx) error {
	limit := 10
	if len(c.Args) > 1 {
		if n, err := strconv.Atoi(c.Args[1]); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 25 {
		limit = 25
	}
	cfg, err := b.db.GetRepConfig(c.CommunityID)
	if err != nil {
		return err
	}
	rows, err := b.db.ListRepTop(c.CommunityID, limit)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		b.reply(c, "No reputation points have been given yet.")
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "⭐ **%s leaderboard**\n", guiUpperFirst(cfg.PointsName))
	for i, row := range rows {
		fmt.Fprintf(&sb, "`#%d` %s — %d %s\n", i+1, mentionUser(row.UserID), row.Points, cfg.PointsName)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) repLog(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashSubUsage("rep", "log")+"`")
		return nil
	}
	m, ok := b.requireMember(c, c.Args[1])
	if !ok {
		return nil
	}
	limit := 10
	if len(c.Args) > 2 {
		if n, err := strconv.Atoi(c.Args[2]); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 25 {
		limit = 25
	}
	entries, err := b.db.ListRepLog(c.CommunityID, m.ID, limit)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		b.reply(c, fmt.Sprintf("No reputation history for %s.", mentionUser(m.ID)))
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "⭐ **Reputation log for %s**\n", mentionUser(m.ID))
	for _, e := range entries {
		sign := "+"
		if e.Points < 0 {
			sign = ""
		}
		reason := ""
		if strings.TrimSpace(e.Reason) != "" {
			reason = " — " + truncate(e.Reason, 120)
		}
		fmt.Fprintf(&sb, "• %s · %s → %s: %s%d%s\n", formatUnixTime(e.CreatedAt), truncate(e.SenderName, 50), truncate(e.ReceiverName, 50), sign, e.Points, reason)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}
