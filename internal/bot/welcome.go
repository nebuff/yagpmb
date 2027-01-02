package bot

import (
	"strconv"

	"github.com/nebuff/mooted-go"
)

func welcomeKey(communityID int64) string {
	return "welcome:" + strconv.FormatInt(communityID, 10)
}

func welcomeDMText(communityName string) string {
	name := communityName
	if name == "" {
		name = "your community"
	}
	return "**Thanks for inviting YAGPMB to " + name + "!**\n\n" +
		"All modules are **off by default**, so the bot will not run anything until you turn it on.\n\n" +
		"**Quick start:**\n" +
		"1. Run `/gui` in a channel. You need a manager permission (manage messages, channels, roles or community).\n" +
		"2. Every module is color coded: red means disabled, green means enabled.\n" +
		"3. Open a module and press **Enable module** at the bottom of the panel to turn it on.\n" +
		"4. Good modules to enable first: **Moderation**, **Logging** and **Leveling**.\n" +
		"5. Run `/help` to see every command, or `/help <command>` for one command.\n\n" +
		"Only managers can use `/gui`. Change module settings and press the toggle again to turn a module off."
}

// maybeSendWelcomeDM sends the first-run setup DM to the community owner once.
func (b *Bot) maybeSendWelcomeDM(communityID, ownerID int64, communityName string) {
	if communityID == 0 {
		return
	}
	key := welcomeKey(communityID)
	if v, ok, err := b.db.GetMeta(key); err != nil {
		b.log.Debug("welcome: could not read marker", "community_id", communityID, "err", err)
	} else if ok && v != "" {
		return
	}
	if ownerID == 0 {
		return
	}
	if _, err := b.api.SendDM(b.ctx(), int64String(ownerID), mooted.MessageContent{Content: welcomeDMText(communityName)}); err != nil {
		b.log.Warn("could not send welcome DM to community owner", "community_id", communityID, "owner_id", ownerID, "err", err)
		return
	}
	if err := b.db.SetMeta(key, strconv.FormatInt(nowUnix(), 10)); err != nil {
		b.log.Warn("could not save welcome DM marker", "community_id", communityID, "err", err)
	}
	b.log.Info("sent welcome DM to community owner", "community_id", communityID, "owner_id", ownerID)
}

// maybeSendWelcomeDMForCommunity looks up the community owner and sends the welcome DM once.
func (b *Bot) maybeSendWelcomeDMForCommunity(communityID int64) {
	if communityID == 0 {
		return
	}
	if v, ok, err := b.db.GetMeta(welcomeKey(communityID)); err == nil && ok && v != "" {
		return
	}
	comm, err := b.api.GetCommunity(b.ctx(), communityID)
	if err != nil {
		b.log.Debug("welcome: could not read community", "community_id", communityID, "err", err)
		return
	}
	b.maybeSendWelcomeDM(communityID, comm.OwnerID, comm.Name)
}
