package bot

import (
	"context"
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

func (b *Bot) registerReminders() {
	b.addCommand(&Command{
		Name: "remindme", Category: "Reminders",
		Description: "Sets a reminder. Example: /remindme duration:1h text:Check the oven.",
		Run:         (*Bot).cmdRemindMe,
	})
	b.addCommand(&Command{
		Name: "reminders", Category: "Reminders",
		Description: "Lists or deletes your reminders.",
		Run:         (*Bot).cmdReminders,
	})
}

func (b *Bot) cmdRemindMe(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashUsageFor("remindme")+"`")
		return nil
	}
	d, err := parseDuration(c.Args[0])
	if err != nil || d < time.Second {
		b.reply(c, "❌ Give a valid duration like 10m, 1h, 2d or 1w.")
		return nil
	}
	if d > 365*24*time.Hour {
		b.reply(c, "❌ The reminder cannot be more than 1 year away.")
		return nil
	}
	text := strings.TrimSpace(strings.Join(c.Args[1:], " "))
	if text == "" {
		b.reply(c, "❌ Give the reminder text.")
		return nil
	}
	now := time.Now()
	r := &store.Reminder{
		CommunityID: c.CommunityID,
		UserID:      c.Author.ID,
		ChannelID:   c.ChannelID,
		Message:     truncate(text, 1500),
		RemindAt:    now.Add(d).Unix(),
		CreatedAt:   now.Unix(),
	}
	if err := b.db.AddReminder(r); err != nil {
		return err
	}
	b.reply(c, fmt.Sprintf("⏰ Reminder `#%d` set for %s (%s from now): %s", r.ID, formatUnixTime(r.RemindAt), formatDuration(d), truncate(text, 300)))
	return nil
}

func (b *Bot) cmdReminders(c *CmdCtx) error {
	sub := "list"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "list", "ls":
		list, err := b.db.ListRemindersByUser(c.CommunityID, c.Author.ID, 20)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			b.reply(c, "You have no reminders. Set one with `/remindme duration:1h text:...`.")
			return nil
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "**Your reminders** (%d)\n", len(list))
		for _, r := range list {
			fmt.Fprintf(&sb, "`#%d` %s — %s\n", r.ID, formatUnixTime(r.RemindAt), truncate(r.Message, 200))
		}
		b.reply(c, truncate(sb.String(), 4000))
		return nil
	case "delete", "del", "remove", "rm":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("reminders", "delete")+"`")
			return nil
		}
		id, err := strconv.ParseInt(c.Args[1], 10, 64)
		if err != nil || id < 1 {
			b.reply(c, "❌ Reminder ID must be a number.")
			return nil
		}
		r, err := b.db.GetReminder(c.CommunityID, id)
		if err != nil || r == nil {
			b.reply(c, fmt.Sprintf("Could not find reminder `#%d`.", id))
			return nil
		}
		if r.UserID != c.Author.ID {
			b.reply(c, "❌ You can only delete your own reminders.")
			return nil
		}
		removed, err := b.db.DeleteReminder(c.CommunityID, id)
		if err != nil {
			return err
		}
		if !removed {
			b.reply(c, fmt.Sprintf("Could not find reminder `#%d`.", id))
			return nil
		}
		b.reply(c, fmt.Sprintf("🗑 Deleted reminder `#%d`.", id))
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand. Use `list` or `delete`.")
		return nil
	}
}

func (b *Bot) reminderLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.processDueReminders()
		}
	}
}

func (b *Bot) processDueReminders() {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("panic in reminder loop", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	due, err := b.db.DueReminders(nowUnix())
	if err != nil {
		b.log.Error("could not read due reminders", "err", err)
		return
	}
	for i := range due {
		r := &due[i]
		if !b.moduleActive(r.CommunityID, "reminders") {
			continue
		}
		_, err := b.send(r.ChannelID, mooted.MessageOptions{
			Content: fmt.Sprintf("⏰ %s reminder: %s", mentionUser(r.UserID), r.Message),
			AllowedMentions: &mooted.AllowedMentions{
				Parse: []string{},
				Users: []int64{r.UserID},
			},
		})
		if err != nil {
			b.log.Warn("could not send reminder", "reminder_id", r.ID, "channel_id", r.ChannelID, "err", err)
		}
		if _, err := b.db.DeleteReminder(r.CommunityID, r.ID); err != nil {
			b.log.Warn("could not delete reminder", "reminder_id", r.ID, "err", err)
		}
	}
}
