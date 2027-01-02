package bot

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
)

func (b *Bot) registerCommunityEvents() {
	b.addCommand(&Command{
		Name: "event", Category: "Events",
		Description: "Creates, edits, lists and deletes community events.",
		Permissions: []string{"manageMessages", "manageCommunity"},
		Run:         (*Bot).cmdEvent,
	})
}

func (b *Bot) cmdEvent(c *CmdCtx) error {
	sub := "list"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "list", "ls":
		return b.eventList(c)
	case "create", "new":
		return b.eventCreate(c)
	case "edit", "update":
		return b.eventEdit(c)
	case "delete", "del", "remove", "rm":
		return b.eventDelete(c)
	case "help":
		b.reply(c, "**Community events**\n`/event list`\n`/event create name:<name> start:<time> [channel:<voice>] [location:<text>] [description:<text>] [end:<time>] [frequency:<none|daily|weekly|monthly>]`\n`/event edit event_id:<id> [name] [description] [status] [start] [end] [location] [frequency]`\n`/event delete event_id:<id>`\nStart and end accept RFC3339 (`2027-01-02T18:00:00Z`), `2027-01-02 18:00` (UTC) or a duration from now such as `2h`.")
		return nil
	default:
		b.reply(c, "❌ Unknown event subcommand. Use `list`, `create`, `edit` or `delete`.")
		return nil
	}
}

// parseEventTime accepts RFC3339, "2006-01-02 15:04" in UTC, or a relative
// duration such as 2h meaning now + 2h.
func parseEventTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	if d, err := parseDuration(s); err == nil {
		return time.Now().UTC().Add(d), nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid time %q", s)
}

func validEventFrequency(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "none":
		return mooted.CommunityEventFrequencyNone, true
	case "daily":
		return mooted.CommunityEventFrequencyDaily, true
	case "weekly":
		return mooted.CommunityEventFrequencyWeekly, true
	case "monthly":
		return mooted.CommunityEventFrequencyMonthly, true
	}
	return "", false
}

func validEventStatus(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "scheduled":
		return mooted.CommunityEventStatusScheduled, true
	case "active", "start":
		return mooted.CommunityEventStatusActive, true
	case "completed", "end", "ended":
		return mooted.CommunityEventStatusCompleted, true
	case "cancelled", "canceled", "cancel":
		return mooted.CommunityEventStatusCancelled, true
	}
	return "", false
}

func eventTimeLabel(iso string) string {
	if t, ok := parseMootedTime(iso); ok {
		return formatUnixTime(t.Unix())
	}
	return iso
}

func (b *Bot) eventList(c *CmdCtx) error {
	events, err := b.api.ListCommunityEvents(b.ctx(), c.CommunityID)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	if len(events) == 0 {
		b.reply(c, "No upcoming events. Create one with `/event create name:<name> start:<time> location:<place>`.")
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Community events** (%d)\n", len(events))
	for _, ev := range events {
		loc := ev.Location
		if ev.LocationType == mooted.CommunityEventLocationVoice && ev.ChannelID != nil {
			loc = mentionChannel(*ev.ChannelID)
		} else if loc == "" {
			loc = ev.LocationType
		}
		fmt.Fprintf(&sb, "• `#%d` **%s** — %s · starts %s · %s · %d interested\n", ev.ID, truncate(ev.Name, 80), truncOrDash(ev.Status), eventTimeLabel(ev.ScheduledStart), truncOrDash(loc), ev.InterestedCount)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func truncOrDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return truncate(s, 80)
}

func (b *Bot) eventCreate(c *CmdCtx) error {
	// Slash args: create, name, start, description, channel, location, end, frequency
	if len(c.Args) < 3 {
		b.reply(c, "Usage: `"+slashSubUsage("event", "create")+"`")
		return nil
	}
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	name := get(1)
	startArg := get(2)
	desc := get(3)
	channelArg := get(4)
	location := get(5)
	endArg := get(6)
	freqArg := get(7)
	if name == "" {
		b.reply(c, "❌ Give the event a name.")
		return nil
	}
	if len([]rune(name)) > 100 {
		b.reply(c, "❌ The name must be 100 characters or fewer.")
		return nil
	}
	start, err := parseEventTime(startArg)
	if err != nil {
		b.reply(c, "❌ Start time is not valid. Use RFC3339 (`2027-01-02T18:00:00Z`), `2027-01-02 18:00`, or a duration like `2h`.")
		return nil
	}
	if !start.After(time.Now().Add(-time.Minute)) {
		b.reply(c, "❌ Start time must be in the future.")
		return nil
	}
	freq, ok := validEventFrequency(freqArg)
	if !ok {
		b.reply(c, "❌ Frequency must be none, daily, weekly or monthly.")
		return nil
	}
	opts := mooted.CreateCommunityEventOptions{
		Name:           name,
		Description:    desc,
		ScheduledStart: start.UTC().Format(time.RFC3339),
		Frequency:      freq,
	}
	if endArg != "" && endArg != "-" {
		end, err := parseEventTime(endArg)
		if err != nil || !end.After(start) {
			b.reply(c, "❌ End time must be valid and after the start time.")
			return nil
		}
		iso := end.UTC().Format(time.RFC3339)
		opts.ScheduledEnd = &iso
	}
	if channelArg != "" && channelArg != "-" {
		ch, err := b.findChannel(c.CommunityID, channelArg)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		if ch.Kind != "" && ch.Kind != "voice" {
			b.reply(c, "❌ Events can only use a voice channel.")
			return nil
		}
		id := ch.ID
		opts.LocationType = mooted.CommunityEventLocationVoice
		opts.ChannelID = &id
	} else if location != "" && location != "-" {
		opts.LocationType = mooted.CommunityEventLocationExternal
		opts.Location = location
	} else {
		b.reply(c, "❌ Give a voice channel or an external location.")
		return nil
	}
	ev, err := b.api.CreateCommunityEvent(b.ctx(), c.CommunityID, opts)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Created event `#%d` **%s** starting %s.", ev.ID, ev.Name, eventTimeLabel(ev.ScheduledStart)))
	return nil
}

func (b *Bot) eventEdit(c *CmdCtx) error {
	// Slash args: edit, id, name, description, status, start, end, location, frequency
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashSubUsage("event", "edit")+"`")
		return nil
	}
	id, err := strconv.ParseInt(strings.TrimSpace(c.Args[1]), 10, 64)
	if err != nil || id < 1 {
		b.reply(c, "❌ Event ID must be a number.")
		return nil
	}
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	var opts mooted.EditCommunityEventOptions
	changed := false
	if v := get(2); v != "" && v != "-" {
		opts.Name = mooted.Some(v)
		changed = true
	}
	if v := get(3); v != "" && v != "-" {
		opts.Description = mooted.Some(v)
		changed = true
	}
	if v := get(4); v != "" && v != "-" {
		st, ok := validEventStatus(v)
		if !ok {
			b.reply(c, "❌ Status must be scheduled, active, completed or cancelled.")
			return nil
		}
		opts.Status = mooted.Some(st)
		changed = true
	}
	if v := get(5); v != "" && v != "-" {
		t, err := parseEventTime(v)
		if err != nil {
			b.reply(c, "❌ Start time is not valid.")
			return nil
		}
		opts.ScheduledStart = mooted.Some(t.UTC().Format(time.RFC3339))
		changed = true
	}
	if v := get(6); v != "" && v != "-" {
		if v == "none" || v == "off" {
			opts.ScheduledEnd = mooted.Null[string]()
		} else {
			t, err := parseEventTime(v)
			if err != nil {
				b.reply(c, "❌ End time is not valid. Use `none` to clear it.")
				return nil
			}
			opts.ScheduledEnd = mooted.Some(t.UTC().Format(time.RFC3339))
		}
		changed = true
	}
	if v := get(7); v != "" && v != "-" {
		ch, err := b.findChannel(c.CommunityID, v)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		opts.LocationType = mooted.Some(mooted.CommunityEventLocationVoice)
		opts.ChannelID = mooted.Some(ch.ID)
		changed = true
	}
	if v := get(8); v != "" && v != "-" {
		freq, ok := validEventFrequency(v)
		if !ok {
			b.reply(c, "❌ Frequency must be none, daily, weekly or monthly.")
			return nil
		}
		opts.Frequency = mooted.Some(freq)
		changed = true
	}
	if !changed {
		b.reply(c, "❌ Give at least one field to change.")
		return nil
	}
	ev, err := b.api.EditCommunityEvent(b.ctx(), c.CommunityID, id, opts)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Updated event `#%d` **%s** (status: %s, starts %s).", ev.ID, ev.Name, ev.Status, eventTimeLabel(ev.ScheduledStart)))
	return nil
}

func (b *Bot) eventDelete(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashSubUsage("event", "delete")+"`")
		return nil
	}
	id, err := strconv.ParseInt(strings.TrimSpace(c.Args[1]), 10, 64)
	if err != nil || id < 1 {
		b.reply(c, "❌ Event ID must be a number.")
		return nil
	}
	if err := b.api.DeleteCommunityEvent(b.ctx(), c.CommunityID, id); err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Deleted event `#%d`.", id))
	return nil
}

func timeHours(h int) time.Duration {
	return time.Duration(h) * time.Hour
}

// findChannel resolves a channel mention, ID or name to any visible channel.
func (b *Bot) findChannel(communityID int64, arg string) (*mooted.Channel, error) {
	arg = strings.TrimSpace(arg)
	channels, err := b.cache.Channels(b.ctx(), communityID)
	if err != nil {
		return nil, err
	}
	if idStr, ok := parseChannelArg(arg); ok {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		for i := range channels {
			if channels[i].ID == id {
				return &channels[i], nil
			}
		}
		return nil, fmt.Errorf("channel <#%d> not found", id)
	}
	name := strings.TrimPrefix(arg, "#")
	for i := range channels {
		if strings.EqualFold(channels[i].Name, name) {
			return &channels[i], nil
		}
	}
	return nil, fmt.Errorf("channel %q not found", arg)
}
