package bot

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

const verifyPrefix = "verify:"

func (b *Bot) registerVerification() {
	b.addCommand(&Command{
		Name: "verify", Category: "Verification",
		Description: "Sets up a verification button that gives a role, and manages the verification panel.",
		Permissions: []string{"manageRoles", "manageCommunity"},
		Run:         (*Bot).cmdVerify,
	})
}

func (b *Bot) cmdVerify(c *CmdCtx) error {
	sub := "setup"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "setup", "config":
		return b.verifySetup(c)
	case "panel", "post":
		return b.verifyPostPanel(c)
	case "disable", "off":
		cfg, err := b.db.GetVerificationConfig(c.CommunityID)
		if err != nil {
			return err
		}
		cfg.RoleID = 0
		if cfg.MessageID != 0 && cfg.ChannelID != 0 {
			if err := b.api.DeleteMessage(b.ctx(), cfg.ChannelID, cfg.MessageID); err != nil && !isNotFound(err) {
				b.log.Debug("could not delete verification panel message", "err", err)
			}
		}
		cfg.MessageID = 0
		cfg.ChannelID = 0
		if err := b.db.SetVerificationConfig(cfg, nowUnix()); err != nil {
			return err
		}
		b.reply(c, "✅ Verification turned off.")
		return nil
	case "grant":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("verify", "grant")+"`")
			return nil
		}
		cfg, err := b.db.GetVerificationConfig(c.CommunityID)
		if err != nil {
			return err
		}
		if cfg.RoleID == 0 {
			b.reply(c, "❌ Verification is not set up. Open `/gui` and choose Verification to set it up.")
			return nil
		}
		m, ok := b.requireMember(c, c.Args[1])
		if !ok {
			return nil
		}
		if err := b.api.AddMemberRole(b.ctx(), c.CommunityID, m.ID, cfg.RoleID); err != nil {
			b.replyAPIError(c, err)
			return nil
		}
		b.cache.InvalidateMember(c.CommunityID, m.ID)
		b.reply(c, fmt.Sprintf("✅ Gave the verified role %s to %s.", mentionRole(cfg.RoleID), mentionUser(m.ID)))
		return nil
	case "help":
		b.reply(c, "**Verification**\n`/verify setup role:<@role> [channel:<#channel>] [title:<text>] [description:<text>]` — saves settings and posts the Verify button panel\n`/verify panel` — posts the panel again\n`/verify grant user:<@user>` — gives the verified role by hand\n`/verify disable` — turns verification off")
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand. Use `setup`, `panel`, `grant`, `disable` or `help`.")
		return nil
	}
}

func (b *Bot) verifySetup(c *CmdCtx) error {
	cfg, err := b.db.GetVerificationConfig(c.CommunityID)
	if err != nil {
		return err
	}
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	roleArg := get(1)
	if roleArg == "" {
		b.reply(c, "Usage: `"+slashSubUsage("verify", "setup")+"`")
		return nil
	}
	role, err := b.resolveRole(c.CommunityID, []string{roleArg})
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	if err := b.checkAssignableRole(c.CommunityID, role); err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	cfg.RoleID = role.ID
	channelID := c.ChannelID
	if v := get(2); v != "" && v != "-" {
		ch, err := b.findTextChannel(c.CommunityID, v)
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		channelID = ch.ID
	}
	if v := get(3); v != "" && v != "-" {
		cfg.Title = truncate(v, 256)
	}
	if v := get(4); v != "" && v != "-" {
		cfg.Description = truncate(v, 2000)
	}
	if cfg.Title == "" {
		cfg.Title = "Verification"
	}
	if cfg.Description == "" {
		cfg.Description = "Click the button below to verify and get access."
	}
	oldChannel, oldMessage := cfg.ChannelID, cfg.MessageID
	msg, err := b.postVerificationPanel(channelID, cfg)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	cfg.ChannelID = channelID
	cfg.MessageID = 0
	if msg != nil {
		cfg.MessageID = msg.ID
	}
	if err := b.db.SetVerificationConfig(cfg, nowUnix()); err != nil {
		return err
	}
	if oldMessage != 0 && oldChannel != 0 && (oldChannel != cfg.ChannelID || oldMessage != cfg.MessageID) {
		if err := b.api.DeleteMessage(b.ctx(), oldChannel, oldMessage); err != nil && !isNotFound(err) {
			b.log.Debug("could not delete old verification panel", "err", err)
		}
	}
	b.reply(c, fmt.Sprintf("✅ Verification set up: members who press **Verify** get %s. Panel posted in %s.", mentionRole(cfg.RoleID), mentionChannel(channelID)))
	return nil
}

func (b *Bot) postVerificationPanel(channelID int64, cfg *store.VerificationConfig) (*mooted.Message, error) {
	title := cfg.Title
	if title == "" {
		title = "Verification"
	}
	desc := cfg.Description
	if desc == "" {
		desc = "Click the button below to verify and get access."
	}
	embed := mooted.Embed{
		Title:       title,
		Description: desc,
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Verification"},
	}
	btn := mooted.Component{Type: 2, Style: 3, Label: "Verify", CustomID: verifyPrefix + "grant"}
	return b.send(channelID, mooted.MessageOptions{
		Embeds:     []mooted.Embed{embed},
		Components: []mooted.Component{{Type: 1, Components: []mooted.Component{btn}}},
	})
}

func (b *Bot) verifyPostPanel(c *CmdCtx) error {
	cfg, err := b.db.GetVerificationConfig(c.CommunityID)
	if err != nil {
		return err
	}
	if cfg.RoleID == 0 {
		b.reply(c, "❌ Verification is not set up. Use `/verify setup role:<@role>` first.")
		return nil
	}
	channelID := cfg.ChannelID
	if channelID == 0 {
		channelID = c.ChannelID
	}
	msg, err := b.postVerificationPanel(channelID, cfg)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	cfg.ChannelID = channelID
	if msg != nil {
		cfg.MessageID = msg.ID
	}
	if err := b.db.SetVerificationConfig(cfg, nowUnix()); err != nil {
		return err
	}
	b.reply(c, fmt.Sprintf("✅ Verification panel posted in %s.", mentionChannel(channelID)))
	return nil
}

func (b *Bot) handleVerifyComponent(in *mooted.Interaction) {
	action := strings.TrimPrefix(in.CustomID, verifyPrefix)
	communityID := interactionCommunityID(in)
	uid := in.UserID
	if in.User.ID != 0 {
		uid = in.User.ID
	}
	switch action {
	case "grant":
		if !b.moduleActive(communityID, "verification") {
			b.respondInteraction(in, "The Verification module is disabled. Ask a manager to turn it on in `/gui`.")
			return
		}
		cfg, err := b.db.GetVerificationConfig(communityID)
		if err != nil {
			b.log.Warn("verification config load failed", "err", err)
			b.respondInteraction(in, "❌ Verification is not available right now.")
			return
		}
		if cfg.RoleID == 0 {
			b.respondInteraction(in, "❌ Verification is not set up.")
			return
		}
		m, err := b.api.GetMember(b.ctx(), communityID, int64String(uid))
		if err != nil {
			b.respondInteraction(in, "❌ Could not read your member profile.")
			return
		}
		for _, id := range m.RoleIDs {
			if id == cfg.RoleID {
				b.respondInteraction(in, "✅ You are already verified.")
				return
			}
		}
		if err := b.api.AddMemberRole(b.ctx(), communityID, uid, cfg.RoleID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				b.respondInteraction(in, "❌ The verified role no longer exists.")
				return
			}
			b.log.Warn("verification role grant failed", "err", err)
			b.respondInteraction(in, "❌ Could not give you the verified role: "+truncate(apiErrorText(err), 200))
			return
		}
		b.cache.InvalidateMember(communityID, uid)
		b.respondInteraction(in, "✅ You are verified. Welcome!")
	default:
		b.respondInteraction(in, "❌ Unknown verification action. Ask staff to run `/verify setup` again.")
	}
}
