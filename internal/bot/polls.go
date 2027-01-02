package bot

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nebuff/mooted-go"
)

var pollDurations = []struct {
	Value string
	Hours int
	Label string
}{
	{"1", 1, "1 hour"},
	{"4", 4, "4 hours"},
	{"8", 8, "8 hours"},
	{"24", 24, "24 hours"},
	{"72", 72, "3 days"},
	{"168", 168, "7 days"},
	{"336", 336, "14 days"},
}

func (b *Bot) registerPolls() {
	b.addCommand(&Command{
		Name: "poll", Category: "Polls",
		Description: "Creates a Mooted poll or ends one and shows the results.",
		Run:         (*Bot).cmdPoll,
	})
}

func pollDurationChoices() []mooted.Choice {
	out := make([]mooted.Choice, 0, len(pollDurations))
	for _, d := range pollDurations {
		out = append(out, ch(d.Label, d.Value))
	}
	return out
}

func (b *Bot) cmdPoll(c *CmdCtx) error {
	sub := "create"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "create", "new":
		return b.pollCreate(c)
	case "end", "close":
		return b.pollEnd(c)
	default:
		b.reply(c, "❌ Unknown poll subcommand. Use `create` or `end`.")
		return nil
	}
}

func splitPollAnswers(raw string) []string {
	raw = strings.TrimSpace(raw)
	var parts []string
	if strings.Contains(raw, "|") {
		parts = strings.Split(raw, "|")
	} else if strings.Contains(raw, "\n") {
		parts = strings.Split(raw, "\n")
	} else {
		parts = strings.Split(raw, ";")
	}
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (b *Bot) pollCreate(c *CmdCtx) error {
	if len(c.Args) < 3 {
		b.reply(c, "Usage: `"+slashSubUsage("poll", "create")+"`\nPut answers in one option separated by `|`, for example: `answers:Yes | No | Maybe`.")
		return nil
	}
	question := strings.TrimSpace(c.Args[1])
	answers := splitPollAnswers(c.Args[2])
	if question == "" {
		b.reply(c, "❌ Give the poll question.")
		return nil
	}
	if len(question) > 300 {
		b.reply(c, "❌ The question must be 300 characters or fewer.")
		return nil
	}
	if len(answers) < 2 || len(answers) > 10 {
		b.reply(c, "❌ Give 2 to 10 answers separated by `|`.")
		return nil
	}
	hours := 24
	if len(c.Args) > 3 && strings.TrimSpace(c.Args[3]) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(c.Args[3]))
		if err != nil {
			b.reply(c, "❌ Duration must be one of the offered choices.")
			return nil
		}
		hours = n
	}
	allowed := false
	for _, d := range pollDurations {
		if d.Hours == hours {
			allowed = true
			break
		}
	}
	if !allowed {
		b.reply(c, "❌ Duration must be 1, 4, 8, 24, 72, 168 or 336 hours.")
		return nil
	}
	multiple := len(c.Args) > 4 && strings.EqualFold(c.Args[4], "true")
	anonymous := len(c.Args) > 5 && strings.EqualFold(c.Args[5], "true")
	opts := mooted.CreatePollOptions{
		Question:      question,
		DurationHours: hours,
		AllowMultiple: multiple,
		Anonymous:     anonymous,
	}
	for _, a := range answers {
		if len([]rune(a)) > 150 {
			b.reply(c, "❌ Each answer must be 150 characters or fewer.")
			return nil
		}
		opts.Answers = append(opts.Answers, mooted.PollAnswer{Text: a})
	}
	poll, err := b.api.CreatePoll(b.ctx(), c.ChannelID, opts)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	msg := fmt.Sprintf("✅ Poll created (message `%d`). It runs for %s.", poll.MessageID, formatDuration(timeHours(hours)))
	if multiple {
		msg += " Multiple answers allowed."
	}
	if anonymous {
		msg += " Anonymous."
	}
	b.reply(c, msg)
	return nil
}

func (b *Bot) pollEnd(c *CmdCtx) error {
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashSubUsage("poll", "end")+"`")
		return nil
	}
	msgID, err := strconv.ParseInt(strings.TrimSpace(c.Args[1]), 10, 64)
	if err != nil || msgID < 1 {
		b.reply(c, "❌ Poll message ID must be a number.")
		return nil
	}
	channelID := c.ChannelID
	if len(c.Args) > 2 && strings.TrimSpace(c.Args[2]) != "" && c.Args[2] != "-" {
		ch, cerr := b.findTextChannel(c.CommunityID, c.Args[2])
		if cerr != nil {
			b.reply(c, "❌ "+cerr.Error())
			return nil
		}
		channelID = ch.ID
	}
	poll, err := b.api.EndPoll(b.ctx(), channelID, msgID)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.replyEmbed(c, pollResultEmbed(poll))
	return nil
}

func pollResultEmbed(poll *mooted.Poll) mooted.Embed {
	var sb strings.Builder
	if poll.Question != "" {
		sb.WriteString("**" + truncate(poll.Question, 300) + "**\n")
	}
	for i, a := range poll.Answers {
		label := a.Text
		if a.Emoji != "" {
			label = a.Emoji + " " + label
		}
		fmt.Fprintf(&sb, "%d. %s — %d vote(s)\n", i+1, truncate(label, 150), a.Votes)
	}
	fmt.Fprintf(&sb, "\nTotal voters: %d", poll.TotalVoters)
	if poll.Ended {
		sb.WriteString(" · Poll ended")
	}
	return mooted.Embed{
		Title:       "Poll results",
		Description: truncate(sb.String(), 4000),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: fmt.Sprintf("Message ID: %d", poll.MessageID)},
	}
}
