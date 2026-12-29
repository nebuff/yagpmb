package bot

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

type modStyle struct {
	Emoji string
	Verb  string
	Color int
}

var modActionStyles = map[string]modStyle{
	"ban":        {"🔨", "Banned", 0xd64848},
	"unban":      {"🔓", "Unbanned", 0x62c65f},
	"kick":       {"👢", "Kicked", 0xf2a013},
	"mute":       {"🔇", "Muted", 0x57728e},
	"unmute":     {"🔊", "Unmuted", 0x62c65f},
	"warn":       {"⚠", "Warned", 0xfca253},
	"delwarn":    {"🧽", "Warning removed from", 0xfca253},
	"clearwarns": {"👌", "Cleared warnings", 0x62c65f},
	"note":       {"📝", "Note added to", 0x607d8b},
	"delnote":    {"🗑", "Note removed from", 0x607d8b},
}

func (b *Bot) registerModeration() {
	b.addCommand(&Command{
		Name: "ban", Category: "Moderation",
		Description: "Bans a member. Add a duration (10, 1h, 7d, 2w) for a timed ban; delete_days removes days of messages (0-7).",
		Permissions: []string{"banMembers"},
		Run:         (*Bot).cmdBan,
	})
	b.addCommand(&Command{
		Name: "unban", Category: "Moderation",
		Description: "Lifts a ban so the person can join again (also cancels a pending timed unban).",
		Permissions: []string{"banMembers"},
		Run:         (*Bot).cmdUnban,
	})
	b.addCommand(&Command{
		Name: "kick", Category: "Moderation",
		Description: "Kicks a member from the community.",
		Permissions: []string{"kickMembers"},
		Run:         (*Bot).cmdKick,
	})
	b.addCommand(&Command{
		Name: "mute", Category: "Moderation",
		Description: "Times a member out so they cannot send messages, react or join voice. Default is 10m; maximum is 28 days.",
		Permissions: []string{"moderateMembers"},
		Run:         (*Bot).cmdMute,
	})
	b.addCommand(&Command{
		Name: "unmute", Category: "Moderation",
		Description: "Removes a member's timeout.",
		Permissions: []string{"moderateMembers"},
		Run:         (*Bot).cmdUnmute,
	})
	b.addCommand(&Command{
		Name: "warn", Category: "Moderation",
		Description: "Warns a member and saves the warning. View warnings with /warnings.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdWarn,
	})
	b.addCommand(&Command{
		Name: "warnings", Category: "Moderation",
		Description: "Lists a member's saved warnings.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdWarnings,
	})
	b.addCommand(&Command{
		Name: "delwarn", Category: "Moderation",
		Description: "Deletes a saved warning by its number.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdDelwarn,
	})
	b.addCommand(&Command{
		Name: "note", Category: "Moderation",
		Description: "Adds a private note about a member (no punishment).",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdNote,
	})
	b.addCommand(&Command{
		Name: "notes", Category: "Moderation",
		Description: "Lists the notes about a member.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdNotes,
	})
	b.addCommand(&Command{
		Name: "delnote", Category: "Moderation",
		Description: "Deletes a saved note by its number.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdDelnote,
	})
	b.addCommand(&Command{
		Name: "clean", Category: "Moderation",
		Description: "Deletes up to 100 recent messages, with optional filters for user, regex, age, pins, bots and attachments.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdClean,
	})
	b.addCommand(&Command{
		Name: "modlog", Category: "Moderation",
		Description: "Shows or sets the mod log channel. Give a user to list their mod actions, or nothing to see the channel and recent actions.",
		Permissions: []string{"manageMessages"},
		Run:         (*Bot).cmdModlog,
	})
}

// ---------------------------------------------------------------------------
// Helpers

func authorName(u mooted.User) string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	if u.Username != "" {
		return u.Username
	}
	return "Unknown"
}

func memberDisplayName(m *mooted.Member) string {
	if m == nil {
		return ""
	}
	if m.Nickname != "" {
		return m.Nickname
	}
	return m.Name()
}

func reasonPhrase(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ""
	}
	return " — " + truncate(reason, 300)
}

func actionReply(style modStyle, verb string, targetID int64, duration time.Duration, reason string) string {
	s := fmt.Sprintf("%s **%s** %s", style.Emoji, verb, mentionUser(targetID))
	if duration > 0 {
		s += " for " + formatDuration(duration)
	}
	return s + reasonPhrase(reason)
}

func formatUnixTime(ts int64) string {
	return time.Unix(ts, 0).UTC().Format("2006-01-02 15:04 UTC")
}

// requireMember resolves the first argument to a community member.
func (b *Bot) requireMember(c *CmdCtx, arg string) (*mooted.Member, bool) {
	idStr, ok := parseUserArg(arg)
	if !ok {
		b.reply(c, "❌ Please give a user mention or user ID.")
		return nil, false
	}
	m, err := b.api.GetMember(b.ctx(), c.CommunityID, idStr)
	if err != nil {
		if isNotFound(err) {
			b.reply(c, "❌ Member not found.")
		} else {
			b.replyAPIError(c, err)
		}
		return nil, false
	}
	return m, true
}

// logModAction stores a mod log entry and posts it to the mod log channel when set.
func (b *Bot) logModAction(communityID int64, action string, targetID int64, targetName string, modID int64, modName string, reason string, duration time.Duration) int64 {
	now := time.Now()
	entry := &store.ModLogEntry{
		CommunityID:     communityID,
		Action:          action,
		UserID:          targetID,
		UserName:        targetName,
		ModeratorID:     modID,
		ModeratorName:   modName,
		Reason:          reason,
		DurationSeconds: int64(duration / time.Second),
		CreatedAt:       now.Unix(),
	}
	if duration > 0 && (action == "ban" || action == "mute") {
		entry.ExpiresAt = now.Add(duration).Unix()
	}
	if err := b.db.AddModLog(entry); err != nil {
		b.log.Error("could not save mod log entry", "err", err)
		return 0
	}

	settings, err := b.db.GetSettings(communityID)
	if err != nil {
		b.log.Warn("could not read settings for mod log", "err", err)
		return entry.ID
	}
	if settings.ModLogChannel == 0 {
		return entry.ID
	}
	if err := b.sendEmbed(settings.ModLogChannel, b.modLogEmbed(entry)); err != nil {
		b.log.Warn("could not post mod log entry", "community_id", communityID, "channel_id", settings.ModLogChannel, "err", err)
	}
	return entry.ID
}

func (b *Bot) modLogEmbed(e *store.ModLogEntry) mooted.Embed {
	style, ok := modActionStyles[e.Action]
	if !ok {
		style = modStyle{"📋", e.Action, 0x607d8b}
	}
	reason := strings.TrimSpace(e.Reason)
	if reason == "" {
		reason = "(no reason specified)"
	}
	target := fmt.Sprintf("<@%d> *(ID %d)*", e.UserID, e.UserID)
	if e.UserName != "" {
		target = fmt.Sprintf("**%s** (<@%d>) *(ID %d)*", e.UserName, e.UserID, e.UserID)
	}
	desc := fmt.Sprintf("**%s %s** %s\n📄 **Reason:** %s", style.Emoji, style.Verb, target, reason)
	if e.DurationSeconds > 0 && (e.Action == "ban" || e.Action == "mute") {
		desc += "\n⏳ **Duration:** " + formatDuration(time.Duration(e.DurationSeconds)*time.Second)
	}
	author := e.ModeratorName
	if author == "" {
		author = "Unknown"
	}
	if e.ModeratorID != 0 {
		author = fmt.Sprintf("%s (ID %d)", author, e.ModeratorID)
	}
	return mooted.Embed{
		Description: truncate(desc, 4000),
		Color:       mooted.Ptr(style.Color),
		Author:      &mooted.EmbedAuthor{Name: truncate(author, 256)},
		Footer:      &mooted.EmbedFooter{Text: fmt.Sprintf("Case #%d", e.ID)},
	}
}

// extractDdays pulls the -ddays N switch out of the ban arguments.
func extractDdays(args []string) (positional []string, days int, errMsg string) {
	for i := 0; i < len(args); i++ {
		if args[i] == "-ddays" {
			if i+1 >= len(args) {
				return nil, 0, "-ddays needs a number from 0 to 7"
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 0 || n > 7 {
				return nil, 0, "-ddays must be a number from 0 to 7"
			}
			days = n
			i++
			continue
		}
		positional = append(positional, args[i])
	}
	return positional, days, ""
}

// ---------------------------------------------------------------------------
// Ban / unban / kick

func (b *Bot) cmdBan(c *CmdCtx) error {
	pos, ddays, errMsg := extractDdays(c.Args)
	if errMsg != "" {
		b.reply(c, "❌ "+errMsg)
		return nil
	}
	if len(pos) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("ban")+"`")
		return nil
	}

	var duration time.Duration
	rest := pos[1:]
	if len(rest) > 0 {
		if d, err := parseDuration(rest[0]); err == nil {
			duration = d
			rest = rest[1:]
		}
	}
	reason := strings.TrimSpace(strings.Join(rest, " "))

	m, ok := b.requireMember(c, pos[0])
	if !ok {
		return nil
	}
	targetID := m.ID
	targetName := memberDisplayName(m)

	if err := b.api.BanMember(b.ctx(), c.CommunityID, targetID, &mooted.BanOptions{
		Reason:               truncate(reason, 500),
		DeleteMessageSeconds: ddays * 86400,
	}); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	if err := b.db.DeleteTimedBansForUser(c.CommunityID, targetID); err != nil {
		b.log.Warn("could not clear old timed bans", "err", err)
	}

	warning := ""
	if duration > 0 {
		now := time.Now()
		tb := &store.TimedBan{
			CommunityID:   c.CommunityID,
			UserID:        targetID,
			UserName:      targetName,
			ModeratorID:   c.Author.ID,
			ModeratorName: authorName(c.Author),
			Reason:        reason,
			ExpiresAt:     now.Add(duration).Unix(),
			CreatedAt:     now.Unix(),
		}
		if err := b.db.AddTimedBan(tb); err != nil {
			b.log.Error("could not schedule timed unban", "err", err)
			warning = " (warning: timed unban could not be saved)"
		}
	}

	b.cache.InvalidateMember(c.CommunityID, targetID)
	b.logModAction(c.CommunityID, "ban", targetID, targetName, c.Author.ID, authorName(c.Author), reason, duration)
	b.reply(c, actionReply(modActionStyles["ban"], "Banned", targetID, duration, reason)+warning)
	return nil
}

func (b *Bot) cmdUnban(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("unban")+"`")
		return nil
	}
	idStr, ok := parseUserArg(c.Args[0])
	if !ok {
		b.reply(c, "❌ Please give a user mention or user ID.")
		return nil
	}
	uid, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		b.reply(c, "❌ Please give a user mention or user ID.")
		return nil
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))

	// Accept public IDs too: GET /users/{id} resolves them to the internal ID.
	if u, err := b.api.GetUser(b.ctx(), idStr); err == nil && u != nil && u.ID != 0 {
		uid = u.ID
	}

	ban, err := b.api.GetBan(b.ctx(), c.CommunityID, uid)
	if err != nil {
		if isNotFound(err) {
			b.reply(c, "User is not banned!")
			return nil
		}
		b.replyAPIError(c, err)
		return nil
	}
	if err := b.api.UnbanMember(b.ctx(), c.CommunityID, uid); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	if err := b.db.DeleteTimedBansForUser(c.CommunityID, uid); err != nil {
		b.log.Warn("could not clear timed bans after unban", "err", err)
	}
	targetName := ""
	if ban.User.ID != 0 {
		targetName = ban.User.Name()
	}
	b.logModAction(c.CommunityID, "unban", uid, targetName, c.Author.ID, authorName(c.Author), reason, 0)
	b.reply(c, actionReply(modActionStyles["unban"], "Unbanned", uid, 0, reason))
	return nil
}

func (b *Bot) cmdKick(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("kick")+"`")
		return nil
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	if err := b.api.KickMember(b.ctx(), c.CommunityID, m.ID, truncate(reason, 500)); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.cache.InvalidateMember(c.CommunityID, m.ID)
	b.logModAction(c.CommunityID, "kick", m.ID, memberDisplayName(m), c.Author.ID, authorName(c.Author), reason, 0)
	b.reply(c, actionReply(modActionStyles["kick"], "Kicked", m.ID, 0, reason))
	return nil
}

// ---------------------------------------------------------------------------
// Mute (Mooted timeout) / unmute

func (b *Bot) cmdMute(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("mute")+"`")
		return nil
	}
	duration := 10 * time.Minute
	rest := c.Args[1:]
	if len(rest) > 0 {
		if d, err := parseDuration(rest[0]); err == nil {
			duration = d
			rest = rest[1:]
		}
	}
	if duration < time.Minute {
		duration = time.Minute
	}
	if duration > 28*24*time.Hour {
		b.reply(c, "❌ Max mute duration is 28 days.")
		return nil
	}
	reason := strings.TrimSpace(strings.Join(rest, " "))

	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	until := time.Now().Add(duration)
	if _, err := b.api.EditMember(b.ctx(), c.CommunityID, m.ID, mooted.EditMemberOptions{
		TimeoutUntil: mooted.Some(until),
		Reason:       optionalString(truncate(reason, 500)),
	}); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.cache.InvalidateMember(c.CommunityID, m.ID)
	b.logModAction(c.CommunityID, "mute", m.ID, memberDisplayName(m), c.Author.ID, authorName(c.Author), reason, duration)
	b.reply(c, actionReply(modActionStyles["mute"], "Muted", m.ID, duration, reason))
	return nil
}

func (b *Bot) cmdUnmute(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("unmute")+"`")
		return nil
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	if strings.TrimSpace(m.TimeoutUntil) == "" {
		b.reply(c, "Member is not timed out.")
		return nil
	}
	if until, ok := parseMootedTime(m.TimeoutUntil); ok && !until.After(time.Now()) {
		b.reply(c, "Member is not timed out.")
		return nil
	}
	if _, err := b.api.EditMember(b.ctx(), c.CommunityID, m.ID, mooted.EditMemberOptions{
		TimeoutUntil: mooted.Null[time.Time](),
		Reason:       optionalString(truncate(reason, 500)),
	}); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.cache.InvalidateMember(c.CommunityID, m.ID)
	b.logModAction(c.CommunityID, "unmute", m.ID, memberDisplayName(m), c.Author.ID, authorName(c.Author), reason, 0)
	b.reply(c, actionReply(modActionStyles["unmute"], "Unmuted", m.ID, 0, reason))
	return nil
}

// ---------------------------------------------------------------------------
// Warnings and notes

func (b *Bot) cmdWarn(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashUsageFor("warn")+"`")
		return nil
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if reason == "" {
		b.reply(c, "❌ Please give a reason.")
		return nil
	}
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	w := &store.Warning{
		CommunityID:   c.CommunityID,
		UserID:        m.ID,
		ModeratorID:   c.Author.ID,
		ModeratorName: authorName(c.Author),
		Reason:        reason,
		CreatedAt:     time.Now().Unix(),
	}
	wid, err := b.db.AddWarning(w)
	if err != nil {
		return err
	}
	b.logModAction(c.CommunityID, "warn", m.ID, memberDisplayName(m), c.Author.ID, authorName(c.Author), reason, 0)
	b.reply(c, actionReply(modActionStyles["warn"], "Warned", m.ID, 0, reason)+fmt.Sprintf(" (Warning #%d)", wid))
	return nil
}

func (b *Bot) cmdWarnings(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("warnings")+"`")
		return nil
	}
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	warns, err := b.db.ListWarnings(c.CommunityID, m.ID)
	if err != nil {
		return err
	}
	if len(warns) == 0 {
		b.reply(c, fmt.Sprintf("No warnings for %s.", mentionUser(m.ID)))
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "⚠ **Warnings for %s** — %d total (newest first)\n", mentionUser(m.ID), len(warns))
	for i, w := range warns {
		if i >= 15 {
			fmt.Fprintf(&sb, "… and %d more.", len(warns)-15)
			break
		}
		by := w.ModeratorName
		if by == "" {
			by = "unknown"
		}
		fmt.Fprintf(&sb, "`#%d` · %s · by %s: %s\n", w.ID, formatUnixTime(w.CreatedAt), by, truncate(w.Reason, 200))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdDelwarn(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("delwarn")+"`")
		return nil
	}
	id, err := strconv.ParseInt(c.Args[0], 10, 64)
	if err != nil {
		b.reply(c, "❌ Warning ID must be a number.")
		return nil
	}
	w, err := b.db.DeleteWarning(c.CommunityID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			b.reply(c, fmt.Sprintf("Could not find warning with ID `%d`.", id))
			return nil
		}
		return err
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if reason == "" {
		reason = fmt.Sprintf("Removed warning #%d: %s", w.ID, w.Reason)
	}
	b.logModAction(c.CommunityID, "delwarn", w.UserID, "", c.Author.ID, authorName(c.Author), reason, 0)
	b.reply(c, fmt.Sprintf("🧽 Removed warning #%d from %s.", w.ID, mentionUser(w.UserID)))
	return nil
}

func (b *Bot) cmdNote(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashUsageFor("note")+"`")
		return nil
	}
	text := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if text == "" {
		b.reply(c, "❌ Please give the note text.")
		return nil
	}
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	n := &store.Note{
		CommunityID:   c.CommunityID,
		UserID:        m.ID,
		ModeratorID:   c.Author.ID,
		ModeratorName: authorName(c.Author),
		Text:          text,
		CreatedAt:     time.Now().Unix(),
	}
	nid, err := b.db.AddNote(n)
	if err != nil {
		return err
	}
	b.logModAction(c.CommunityID, "note", m.ID, memberDisplayName(m), c.Author.ID, authorName(c.Author), text, 0)
	b.reply(c, fmt.Sprintf("📝 Note #%d added for %s.", nid, mentionUser(m.ID)))
	return nil
}

func (b *Bot) cmdNotes(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("notes")+"`")
		return nil
	}
	m, ok := b.requireMember(c, c.Args[0])
	if !ok {
		return nil
	}
	notes, err := b.db.ListNotes(c.CommunityID, m.ID)
	if err != nil {
		return err
	}
	if len(notes) == 0 {
		b.reply(c, fmt.Sprintf("No notes for %s.", mentionUser(m.ID)))
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "📝 **Notes for %s** — %d total (newest first)\n", mentionUser(m.ID), len(notes))
	for i, n := range notes {
		if i >= 15 {
			fmt.Fprintf(&sb, "… and %d more.", len(notes)-15)
			break
		}
		by := n.ModeratorName
		if by == "" {
			by = "unknown"
		}
		fmt.Fprintf(&sb, "`#%d` · %s · by %s: %s\n", n.ID, formatUnixTime(n.CreatedAt), by, truncate(n.Text, 200))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) cmdDelnote(c *CmdCtx) error {
	if len(c.Args) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("delnote")+"`")
		return nil
	}
	id, err := strconv.ParseInt(c.Args[0], 10, 64)
	if err != nil {
		b.reply(c, "❌ Note ID must be a number.")
		return nil
	}
	n, err := b.db.DeleteNote(c.CommunityID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			b.reply(c, fmt.Sprintf("Could not find note with ID `%d`.", id))
			return nil
		}
		return err
	}
	reason := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if reason == "" {
		reason = fmt.Sprintf("Removed note #%d: %s", n.ID, n.Text)
	}
	b.logModAction(c.CommunityID, "delnote", n.UserID, "", c.Author.ID, authorName(c.Author), reason, 0)
	b.reply(c, fmt.Sprintf("🗑 Removed note #%d from %s.", n.ID, mentionUser(n.UserID)))
	return nil
}

// ---------------------------------------------------------------------------
// Clean

type cleanOpts struct {
	num             int
	userID          int64
	re              *regexp.Regexp
	invert          bool
	minAge, maxAge  time.Duration
	noPin           bool
	onlyBots        bool
	onlyAttachments bool
}

func (b *Bot) cmdClean(c *CmdCtx) error {
	var (
		positional []string
		rawRegex   string
		ignoreCase bool
		opts       cleanOpts
		parseErr   string
	)
	for i := 0; i < len(c.Args) && parseErr == ""; i++ {
		a := c.Args[i]
		next := func() (string, bool) {
			if i+1 >= len(c.Args) {
				return "", false
			}
			i++
			return c.Args[i], true
		}
		switch a {
		case "-r":
			v, ok := next()
			if !ok {
				parseErr = "-r needs a regex"
				break
			}
			rawRegex = v
		case "-i":
			ignoreCase = true
		case "-im":
			opts.invert = true
		case "-ma":
			v, ok := next()
			if !ok {
				parseErr = "-ma needs a duration (for example 1h)"
				break
			}
			d, err := parseDuration(v)
			if err != nil {
				parseErr = "Invalid duration for -ma: " + v
				break
			}
			opts.maxAge = d
		case "-minage":
			v, ok := next()
			if !ok {
				parseErr = "-minage needs a duration (for example 10m)"
				break
			}
			d, err := parseDuration(v)
			if err != nil {
				parseErr = "Invalid duration for -minage: " + v
				break
			}
			opts.minAge = d
		case "-nopin":
			opts.noPin = true
		case "-bots":
			opts.onlyBots = true
		case "-a":
			opts.onlyAttachments = true
		default:
			if strings.HasPrefix(a, "-") && len(a) > 1 {
				parseErr = "Unknown switch " + a
			} else {
				positional = append(positional, a)
			}
		}
	}
	if parseErr != "" {
		b.reply(c, "❌ "+parseErr)
		return nil
	}
	if rawRegex != "" {
		expr := rawRegex
		if ignoreCase && !strings.HasPrefix(expr, "(?i)") {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			b.reply(c, "❌ Invalid regex: "+err.Error())
			return nil
		}
		opts.re = re
	}
	if len(positional) < 1 {
		b.reply(c, "Usage: `"+slashUsageFor("clean")+"`")
		return nil
	}
	if len(positional) > 2 {
		b.reply(c, "❌ Too many arguments. Use the clean options: count, user, regex, max_age and so on.")
		return nil
	}
	n, err := strconv.Atoi(positional[0])
	if err != nil || n < 1 || n > 100 {
		b.reply(c, "❌ Number of messages must be between 1 and 100.")
		return nil
	}
	opts.num = n

	if len(positional) == 2 {
		idStr, ok := parseUserArg(positional[1])
		if !ok {
			b.reply(c, "❌ Please give a user mention or user ID as the filter.")
			return nil
		}
		m, err := b.api.GetMember(b.ctx(), c.CommunityID, idStr)
		if err != nil {
			if isNotFound(err) {
				b.reply(c, "❌ Member not found.")
			} else {
				b.replyAPIError(c, err)
			}
			return nil
		}
		opts.userID = m.ID
	}

	hasFilter := opts.re != nil || opts.userID != 0 || opts.maxAge > 0 || opts.minAge > 0 || opts.noPin || opts.onlyBots || opts.onlyAttachments
	fetchLimit := opts.num + 1 // +1 for the command message itself
	if hasFilter {
		fetchLimit = opts.num * 50
	}
	if fetchLimit > 1000 {
		fetchLimit = 1000
	}

	now := time.Now()
	var messages []mooted.Message
	before := int64(0)
	for len(messages) < fetchLimit {
		want := 100
		if rem := fetchLimit - len(messages); rem < want {
			want = rem
		}
		page, err := b.api.ListMessages(b.ctx(), c.ChannelID, &mooted.ListMessagesOptions{Limit: want, Before: before})
		if err != nil {
			b.replyAPIError(c, err)
			return nil
		}
		if len(page) == 0 {
			break
		}
		messages = append(messages, page...)
		last := page[len(page)-1]
		before = last.ID
		if t, ok := parseMootedTime(last.CreatedAt); ok && now.Sub(t) > 14*24*time.Hour {
			break
		}
		if len(page) < want {
			break
		}
	}

	maxAgeLimit := 14*24*time.Hour - time.Minute
	var toDelete []int64
	for i := range messages {
		if len(toDelete) >= opts.num {
			break
		}
		m := &messages[i]
		created, ok := parseMootedTime(m.CreatedAt)
		if !ok {
			created = now
		}
		age := now.Sub(created)
		if age > maxAgeLimit {
			continue
		}
		if opts.userID != 0 && m.Author.ID != opts.userID {
			continue
		}
		if opts.noPin && m.Pinned {
			continue
		}
		if opts.onlyBots && !m.Author.IsBot() {
			continue
		}
		if opts.onlyAttachments && len(m.Attachments) == 0 {
			continue
		}
		if opts.minAge > 0 && age < opts.minAge {
			continue
		}
		if opts.maxAge > 0 && age > opts.maxAge {
			continue
		}
		if opts.re != nil {
			matched := opts.re.MatchString(m.Content)
			if opts.invert {
				matched = !matched
			}
			if !matched {
				continue
			}
		}
		toDelete = append(toDelete, m.ID)
	}

	deleted := 0
	switch len(toDelete) {
	case 0:
	case 1:
		if err := b.api.DeleteMessage(b.ctx(), c.ChannelID, toDelete[0]); err != nil {
			b.replyAPIError(c, err)
			return nil
		}
		deleted = 1
	default:
		reason := truncate("Cleaned by "+authorName(c.Author), 500)
		for i := 0; i < len(toDelete); i += 100 {
			end := i + 100
			if end > len(toDelete) {
				end = len(toDelete)
			}
			ids, err := b.api.BulkDeleteMessages(b.ctx(), c.ChannelID, toDelete[i:end], reason)
			if err != nil {
				b.replyAPIError(c, err)
				return nil
			}
			deleted += len(ids)
		}
	}

	word := "messages"
	if deleted == 1 {
		word = "message"
	}
	b.replyTemp(c, fmt.Sprintf("Deleted %d %s! :')", deleted, word), 5*time.Second)
	return nil
}

// ---------------------------------------------------------------------------
// Mod log command

func formatModLogLine(e store.ModLogEntry) string {
	style, ok := modActionStyles[e.Action]
	if !ok {
		style = modStyle{"📋", e.Action, 0x607d8b}
	}
	line := fmt.Sprintf("`#%d` %s %s %s", e.ID, style.Emoji, style.Verb, mentionUser(e.UserID))
	if e.DurationSeconds > 0 && (e.Action == "ban" || e.Action == "mute") {
		line += " (" + formatDuration(time.Duration(e.DurationSeconds)*time.Second) + ")"
	}
	mod := e.ModeratorName
	if mod == "" {
		mod = "unknown"
	}
	line += " by " + mod
	if strings.TrimSpace(e.Reason) != "" {
		line += ": " + truncate(e.Reason, 160)
	}
	line += " · " + formatUnixTime(e.CreatedAt)
	return line
}

func (b *Bot) cmdModlog(c *CmdCtx) error {
	if len(c.Args) == 0 {
		settings, err := b.db.GetSettings(c.CommunityID)
		if err != nil {
			return err
		}
		entries, err := b.db.ListModLog(c.CommunityID, 0, 10)
		if err != nil {
			return err
		}
		var sb strings.Builder
		if settings.ModLogChannel != 0 {
			fmt.Fprintf(&sb, "Mod log channel: %s\n", mentionChannel(settings.ModLogChannel))
		} else {
			sb.WriteString("Mod log channel: not set. Use `/modlog channel:<#channel>`.\n")
		}
		if len(entries) == 0 {
			sb.WriteString("No mod log entries yet.")
		} else {
			sb.WriteString("\n**Recent mod actions**\n")
			for _, e := range entries {
				sb.WriteString(formatModLogLine(e) + "\n")
			}
		}
		b.reply(c, truncate(sb.String(), 4000))
		return nil
	}

	arg := c.Args[0]
	lower := strings.ToLower(arg)
	if lower == "off" || lower == "none" || lower == "disable" || lower == "disabled" {
		if err := b.db.SetLogChannel(c.CommunityID, "mod", 0, time.Now().Unix()); err != nil {
			return err
		}
		b.reply(c, "Mod log channel disabled.")
		return nil
	}
	if strings.HasPrefix(arg, "<@") && !strings.HasPrefix(arg, "<@&") {
		return b.showModlogForUser(c, arg)
	}
	if arg == "-" {
		b.reply(c, "Usage: `"+slashUsageFor("modlog")+"`")
		return nil
	}

	ch, err := b.findTextChannel(c.CommunityID, arg)
	if err == nil {
		if err := b.db.SetLogChannel(c.CommunityID, "mod", ch.ID, time.Now().Unix()); err != nil {
			return err
		}
		b.reply(c, fmt.Sprintf("Mod log channel set to %s.", mentionChannel(ch.ID)))
		return nil
	}
	if isDigits(arg) {
		return b.showModlogForUserID(c, arg)
	}
	b.reply(c, "❌ "+err.Error())
	return nil
}

func (b *Bot) showModlogForUser(c *CmdCtx, arg string) error {
	idStr, ok := parseUserArg(arg)
	if !ok {
		b.reply(c, "❌ Please give a user mention or user ID.")
		return nil
	}
	return b.showModlogForUserID(c, idStr)
}

func (b *Bot) showModlogForUserID(c *CmdCtx, idStr string) error {
	uid, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		b.reply(c, "❌ Please give a user mention or user ID.")
		return nil
	}
	if u, err := b.api.GetUser(b.ctx(), idStr); err == nil && u != nil && u.ID != 0 {
		uid = u.ID
	}
	entries, err := b.db.ListModLog(c.CommunityID, uid, 15)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		b.reply(c, fmt.Sprintf("No mod log entries for %s.", mentionUser(uid)))
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Mod log for %s**\n", mentionUser(uid))
	for _, e := range entries {
		sb.WriteString(formatModLogLine(e) + "\n")
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func isDigits(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// findTextChannel resolves a channel mention, numeric ID or channel name to a visible text channel.
func (b *Bot) findTextChannel(communityID int64, arg string) (*mooted.Channel, error) {
	arg = strings.TrimSpace(arg)
	channels, err := b.cache.Channels(b.ctx(), communityID)
	if err != nil {
		return nil, err
	}
	if idStr, ok := parseChannelArg(arg); ok {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		for i := range channels {
			if channels[i].ID == id {
				if channels[i].Kind != "" && channels[i].Kind != "text" {
					return nil, fmt.Errorf("channel <#%d> is not a text channel", id)
				}
				return &channels[i], nil
			}
		}
		return nil, fmt.Errorf("channel <#%d> not found", id)
	}
	name := strings.TrimPrefix(arg, "#")
	for i := range channels {
		if strings.EqualFold(channels[i].Name, name) {
			if channels[i].Kind != "" && channels[i].Kind != "text" {
				return nil, fmt.Errorf("#%s is not a text channel", channels[i].Name)
			}
			return &channels[i], nil
		}
	}
	return nil, fmt.Errorf("channel %q not found (use a channel mention like <#123> or its name)", arg)
}
