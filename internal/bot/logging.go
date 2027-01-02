package bot

import (
	"fmt"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
)

func (b *Bot) registerLogging() {
	b.addCommand(&Command{
		Name: "logs", Category: "Logging",
		Description: "Shows logging channels or sets one: joins, leaves, name changes, messages and mod actions. Example: /logs type:messages channel:#message-logs.",
		Permissions: []string{"manageChannels", "manageCommunity"},
		Run:         (*Bot).cmdLogs,
	})
}

// logEvent posts an embed to the configured logging channel for kind (join, leave, names, messages).
func (b *Bot) logEvent(communityID int64, kind string, embed mooted.Embed) {
	if !b.moduleActive(communityID, "logging") {
		return
	}
	settings, err := b.db.GetSettings(communityID)
	if err != nil {
		b.log.Warn("could not read logging settings", "community_id", communityID, "err", err)
		return
	}
	channelID := settings.ChannelFor(kind)
	if channelID == 0 {
		return
	}
	if err := b.sendEmbed(channelID, embed); err != nil {
		b.log.Warn("could not post log message", "kind", kind, "community_id", communityID, "channel_id", channelID, "err", err)
	}
}

func userLabel(user *mooted.User) string {
	if user == nil || user.ID == 0 {
		return ""
	}
	if user.Username != "" {
		return fmt.Sprintf("**%s** (%s)", user.Username, mentionUser(user.ID))
	}
	return mentionUser(user.ID)
}

func (b *Bot) logMemberJoin(communityID, userID int64, user *mooted.User, nickname string) {
	who := mentionUser(userID)
	if user != nil && user.Username != "" {
		who = userLabel(user)
	}
	e := mooted.Embed{
		Title:       "Member Joined",
		Description: fmt.Sprintf("👋 %s joined the community.", who),
		Color:       mooted.Ptr(0x62c65f),
		Footer:      &mooted.EmbedFooter{Text: "User ID: " + int64String(userID)},
	}
	if user != nil && user.AvatarURL != "" {
		e.Thumbnail = &mooted.EmbedImage{URL: user.AvatarURL}
	}
	if nickname != "" {
		e.Fields = append(e.Fields, mooted.EmbedField{Name: "Nickname", Value: truncate(nickname, 1024), Inline: true})
	}
	b.logEvent(communityID, "join", e)
}

func (b *Bot) logMemberLeave(communityID, userID int64, user *mooted.User, reason string) {
	who := mentionUser(userID)
	if user != nil && user.Username != "" {
		who = userLabel(user)
	}
	text := "left the community"
	color := 0x99aab5
	switch strings.ToLower(reason) {
	case "kick":
		text = "was kicked from the community"
		color = 0xf2a013
	case "ban":
		text = "was banned from the community"
		color = 0xd64848
	case "leave", "":
		text = "left the community"
	}
	e := mooted.Embed{
		Title:       "Member Left",
		Description: fmt.Sprintf("👋 %s %s.", who, text),
		Color:       mooted.Ptr(color),
		Footer:      &mooted.EmbedFooter{Text: "User ID: " + int64String(userID)},
	}
	if user != nil && user.AvatarURL != "" {
		e.Thumbnail = &mooted.EmbedImage{URL: user.AvatarURL}
	}
	b.logEvent(communityID, "leave", e)
}

func (b *Bot) logNameChange(communityID, userID int64, username, label, oldName, newName string) {
	who := mentionUser(userID)
	if strings.TrimSpace(username) != "" {
		who = fmt.Sprintf("**%s** (%s)", strings.TrimSpace(username), mentionUser(userID))
	}
	e := mooted.Embed{
		Title:       "Name Changed",
		Description: fmt.Sprintf("✏️ %s's %s changed.", who, strings.ToLower(label)),
		Color:       mooted.Ptr(0xfaa61a),
		Fields: []mooted.EmbedField{
			{Name: "Before", Value: truncate(oldName, 1024), Inline: true},
			{Name: "After", Value: truncate(newName, 1024), Inline: true},
		},
		Footer: &mooted.EmbedFooter{Text: "User ID: " + int64String(userID)},
	}
	b.logEvent(communityID, "names", e)
}

func messageAuthorLabel(author mooted.User) string {
	if author.ID == 0 {
		return "Unknown user"
	}
	if name := author.Name(); name != "" {
		return fmt.Sprintf("**%s** (%s)", name, mentionUser(author.ID))
	}
	return mentionUser(author.ID)
}

func (b *Bot) logMessageDelete(communityID, channelID, messageID int64, author mooted.User, content string) {
	if strings.TrimSpace(content) == "" {
		content = "(content unavailable — enable the Message Content intent to log message text)"
	}
	e := mooted.Embed{
		Title:       "Message Deleted",
		Description: fmt.Sprintf("🗑️ A message by %s in %s was deleted.", messageAuthorLabel(author), mentionChannel(channelID)),
		Color:       mooted.Ptr(0xed4245),
		Fields: []mooted.EmbedField{
			{Name: "Content", Value: truncate(content, 1024)},
		},
		Footer: &mooted.EmbedFooter{Text: fmt.Sprintf("Message ID: %d", messageID)},
	}
	if author.AvatarURL != "" {
		e.Thumbnail = &mooted.EmbedImage{URL: author.AvatarURL}
	}
	b.logEvent(communityID, "messages", e)
}

func (b *Bot) logMessageEdit(communityID, channelID, messageID int64, author mooted.User, oldContent, newContent string) {
	before := oldContent
	if strings.TrimSpace(before) == "" {
		before = "(empty)"
	}
	after := newContent
	if strings.TrimSpace(after) == "" {
		after = "(empty)"
	}
	e := mooted.Embed{
		Title:       "Message Edited",
		Description: fmt.Sprintf("✏️ %s edited a message in %s.", messageAuthorLabel(author), mentionChannel(channelID)),
		Color:       mooted.Ptr(0xfaa61a),
		Fields: []mooted.EmbedField{
			{Name: "Before", Value: truncate(before, 1024)},
			{Name: "After", Value: truncate(after, 1024)},
		},
		Footer: &mooted.EmbedFooter{Text: fmt.Sprintf("Message ID: %d", messageID)},
	}
	if author.AvatarURL != "" {
		e.Thumbnail = &mooted.EmbedImage{URL: author.AvatarURL}
	}
	b.logEvent(communityID, "messages", e)
}

var logKinds = []struct {
	Key   string
	Label string
}{
	{"join", "Join logs"},
	{"leave", "Leave logs"},
	{"names", "Name change logs"},
	{"messages", "Message logs"},
	{"mod", "Mod log"},
	{"channels", "Channel logs"},
	{"roles", "Role logs"},
	{"voice", "Voice logs"},
	{"bans", "Ban logs"},
}

func (b *Bot) cmdLogs(c *CmdCtx) error {
	settings, err := b.db.GetSettings(c.CommunityID)
	if err != nil {
		return err
	}
	if len(c.Args) == 0 {
		var sb strings.Builder
		sb.WriteString("**Logging channels**\n")
		for _, k := range logKinds {
			ch := settings.ChannelFor(k.Key)
			if ch != 0 {
				fmt.Fprintf(&sb, "%s: %s\n", k.Label, mentionChannel(ch))
			} else {
				fmt.Fprintf(&sb, "%s: off\n", k.Label)
			}
		}
		sb.WriteString("\nSet one with `/logs type:<join|leave|names|messages|mod|channels|roles|voice|bans|all> channel:<#channel>` (or `off:true`).")
		b.reply(c, sb.String())
		return nil
	}

	kind := strings.ToLower(c.Args[0])
	keys := []string{kind}
	switch kind {
	case "join", "leave", "names", "messages", "mod", "channels", "roles", "voice", "bans":
	case "all":
		keys = []string{"join", "leave", "names", "messages", "mod", "channels", "roles", "voice", "bans"}
	default:
		b.reply(c, "❌ Unknown log type. Use join, leave, names, messages, mod, channels, roles, voice, bans or all.")
		return nil
	}
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashUsageFor("logs")+"`")
		return nil
	}

	var channelID int64
	arg := c.Args[1]
	switch strings.ToLower(arg) {
	case "off", "none", "disable", "disabled":
		channelID = 0
	default:
		ch, err := b.findTextChannel(c.CommunityID, arg)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		channelID = ch.ID
	}

	now := time.Now().Unix()
	for _, k := range keys {
		if err := b.db.SetLogChannel(c.CommunityID, k, channelID, now); err != nil {
			return err
		}
	}

	if channelID == 0 {
		if kind == "all" {
			b.reply(c, "All logging channels disabled.")
		} else {
			b.reply(c, fmt.Sprintf("%s disabled.", logKindLabel(kind)))
		}
		return nil
	}
	if kind == "all" {
		b.reply(c, fmt.Sprintf("All logging channels set to %s.", mentionChannel(channelID)))
		return nil
	}
	b.reply(c, fmt.Sprintf("%s set to %s.", logKindLabel(kind), mentionChannel(channelID)))
	return nil
}

func logKindLabel(kind string) string {
	for _, k := range logKinds {
		if k.Key == kind {
			return k.Label
		}
	}
	return kind
}
