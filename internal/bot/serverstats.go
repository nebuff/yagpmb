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

var statKinds = []struct {
	Value string
	Label string
}{
	{"members", "Member count"},
	{"channels", "Channel count"},
	{"roles", "Role count"},
	{"messages_today", "Messages today"},
}

func statKindLabel(kind string) string {
	for _, k := range statKinds {
		if k.Value == kind {
			return k.Label
		}
	}
	return kind
}

func statKindChoices() []mooted.Choice {
	out := make([]mooted.Choice, 0, len(statKinds))
	for _, k := range statKinds {
		out = append(out, ch(k.Label, k.Value))
	}
	return out
}

func (b *Bot) registerServerStats() {
	b.addCommand(&Command{
		Name: "stats", Category: "Server stats",
		Description: "Shows server statistics and manages live counter channels.",
		Run:         (*Bot).cmdStats,
	})
}

func (b *Bot) cmdStats(c *CmdCtx) error {
	sub := "show"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "show", "info":
		return b.statsShow(c)
	case "list", "ls":
		return b.statsList(c)
	case "add", "set":
		if !b.statsCanManage(c) {
			b.reply(c, "❌ You don't have permission to change server stats counters.")
			return nil
		}
		return b.statsAdd(c)
	case "remove", "del", "delete", "rm":
		if !b.statsCanManage(c) {
			b.reply(c, "❌ You don't have permission to change server stats counters.")
			return nil
		}
		return b.statsRemove(c)
	case "refresh", "update":
		if !b.statsCanManage(c) {
			b.reply(c, "❌ You don't have permission to refresh server stats counters.")
			return nil
		}
		count, err := b.refreshStatCounters(c.CommunityID)
		if err != nil {
			b.replyAPIError(c, err)
			return nil
		}
		b.reply(c, fmt.Sprintf("✅ Refreshed %d counter channel(s).", count))
		return nil
	case "help":
		b.reply(c, "**Server stats**\n`/stats show` — shows member, channel, role and message stats\nAdd, remove and refresh counter channels in `/gui` under Server stats. Counters are renamed every few minutes with live numbers.")
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand. Use `show` or `help`. Open `/gui` to manage counter channels.")
		return nil
	}
}

func (b *Bot) statsCanManage(c *CmdCtx) bool {
	ok, err := b.hasPermission(c.CommunityID, c.Author.ID, "manageChannels", "manageCommunity")
	return err == nil && ok
}

func (b *Bot) statValue(communityID int64, kind string) (string, error) {
	switch kind {
	case "members":
		comm, err := b.cache.Community(b.ctx(), communityID)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(comm.MemberCount), nil
	case "channels":
		channels, err := b.cache.Channels(b.ctx(), communityID)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(len(channels)), nil
	case "roles":
		roles, err := b.cache.Roles(b.ctx(), communityID)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(len(roles)), nil
	case "messages_today":
		n, err := b.db.GetMessageStat(communityID, time.Now().UTC().Format("2006-01-02"))
		if err != nil {
			return "", err
		}
		return strconv.Itoa(n), nil
	}
	return "", fmt.Errorf("unknown stat kind %q", kind)
}

func defaultStatTemplate(kind string) string {
	return statKindLabel(kind) + ": {count}"
}

func renderStatName(template, kind, value string) string {
	if strings.TrimSpace(template) == "" {
		template = defaultStatTemplate(kind)
	}
	if !strings.Contains(template, "{count}") {
		template += ": {count}"
	}
	name := strings.ReplaceAll(template, "{count}", value)
	if name == "" {
		name = statKindLabel(kind) + ": " + value
	}
	return truncate(name, 100)
}

func (b *Bot) updateStatCounter(counter *store.StatCounter) error {
	value, err := b.statValue(counter.CommunityID, counter.Kind)
	if err != nil {
		return err
	}
	name := renderStatName(counter.Template, counter.Kind, value)
	if _, err := b.api.EditChannel(b.ctx(), counter.ChannelID, mooted.EditChannelOptions{Name: mooted.Some(name)}); err != nil {
		return err
	}
	b.cache.InvalidateChannels(counter.CommunityID)
	return b.db.SetStatCounterUpdated(counter.ID, nowUnix())
}

func (b *Bot) refreshStatCounters(communityID int64) (int, error) {
	counters, err := b.db.ListStatCounters(communityID)
	if err != nil {
		return 0, err
	}
	updated := 0
	var firstErr error
	for i := range counters {
		if err := b.updateStatCounter(&counters[i]); err != nil {
			b.log.Warn("could not update stat counter", "community_id", communityID, "channel_id", counters[i].ChannelID, "err", err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		updated++
	}
	return updated, firstErr
}

func (b *Bot) statsShow(c *CmdCtx) error {
	comm, err := b.cache.Community(b.ctx(), c.CommunityID)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	channels, _ := b.cache.Channels(b.ctx(), c.CommunityID)
	roles, _ := b.cache.Roles(b.ctx(), c.CommunityID)
	msgsToday, _ := b.db.GetMessageStat(c.CommunityID, time.Now().UTC().Format("2006-01-02"))
	cfg, _ := b.db.GetRepConfig(c.CommunityID)
	_ = cfg
	var sb strings.Builder
	fmt.Fprintf(&sb, "**%s — server stats**\n", comm.Name)
	fmt.Fprintf(&sb, "**Members:** %d\n", comm.MemberCount)
	fmt.Fprintf(&sb, "**Channels:** %d\n", len(channels))
	fmt.Fprintf(&sb, "**Roles:** %d\n", len(roles))
	fmt.Fprintf(&sb, "**Messages today (UTC):** %d\n", msgsToday)
	counters, _ := b.db.ListStatCounters(c.CommunityID)
	if len(counters) > 0 {
		fmt.Fprintf(&sb, "**Counter channels:** %d (see `/stats list`)\n", len(counters))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) statsList(c *CmdCtx) error {
	counters, err := b.db.ListStatCounters(c.CommunityID)
	if err != nil {
		return err
	}
	if len(counters) == 0 {
		b.reply(c, "No server stats counters yet. Add one with `/stats add channel:<#channel> kind:<kind>`.")
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Server stats counters** (%d)\n", len(counters))
	for _, counter := range counters {
		value, verr := b.statValue(c.CommunityID, counter.Kind)
		valLabel := "?"
		if verr == nil {
			valLabel = value
		}
		fmt.Fprintf(&sb, "• %s — %s (`%s`) → %s · template `%s`\n", mentionChannel(counter.ChannelID), statKindLabel(counter.Kind), counter.Kind, valLabel, truncate(counter.Template, 80))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) statsAdd(c *CmdCtx) error {
	if len(c.Args) < 3 {
		b.reply(c, "Usage: `"+slashSubUsage("stats", "add")+"`")
		return nil
	}
	ch, err := b.findChannel(c.CommunityID, c.Args[1])
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	kind := strings.ToLower(strings.TrimSpace(c.Args[2]))
	valid := false
	for _, k := range statKinds {
		if k.Value == kind {
			valid = true
			break
		}
	}
	if !valid {
		b.reply(c, "❌ Kind must be members, channels, roles or messages_today.")
		return nil
	}
	template := ""
	if len(c.Args) > 3 && c.Args[3] != "-" {
		template = c.Args[3]
	}
	counter := &store.StatCounter{
		CommunityID: c.CommunityID,
		ChannelID:   ch.ID,
		Kind:        kind,
		Template:    truncate(template, 200),
		UpdatedAt:   nowUnix(),
	}
	if err := b.db.AddStatCounter(counter); err != nil {
		return err
	}
	if err := b.updateStatCounter(counter); err != nil {
		b.log.Warn("could not update new stat counter", "err", err)
		b.reply(c, fmt.Sprintf("✅ Saved counter for %s (%s), but the first rename failed: %s", mentionChannel(ch.ID), kind, truncate(apiErrorText(err), 200)))
		return nil
	}
	value, _ := b.statValue(c.CommunityID, kind)
	b.reply(c, fmt.Sprintf("✅ Counter set: %s will be renamed to `%s`.", mentionChannel(ch.ID), renderStatName(template, kind, value)))
	return nil
}

func (b *Bot) statsRemove(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashSubUsage("stats", "remove")+"`")
		return nil
	}
	ch, err := b.findChannel(c.CommunityID, c.Args[1])
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	removed, err := b.db.RemoveStatCounter(c.CommunityID, ch.ID)
	if err != nil {
		return err
	}
	if !removed {
		b.reply(c, fmt.Sprintf("%s is not a counter channel.", mentionChannel(ch.ID)))
		return nil
	}
	b.reply(c, fmt.Sprintf("✅ Removed the counter for %s.", mentionChannel(ch.ID)))
	return nil
}

func (b *Bot) statsLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.processStatCounters()
		}
	}
}

func (b *Bot) processStatCounters() {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("panic in stats loop", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	comms, err := b.api.ListCommunities(b.ctx())
	if err != nil {
		b.log.Warn("could not list communities for stat counters", "err", err)
		return
	}
	for _, comm := range comms {
		if !b.moduleActive(comm.CommunityID, "serverstats") {
			continue
		}
		counters, err := b.db.ListStatCounters(comm.CommunityID)
		if err != nil {
			b.log.Warn("could not read stat counters", "community_id", comm.CommunityID, "err", err)
			continue
		}
		for i := range counters {
			if err := b.updateStatCounter(&counters[i]); err != nil {
				b.log.Debug("could not update stat counter", "community_id", comm.CommunityID, "channel_id", counters[i].ChannelID, "err", err)
			}
		}
	}
}
