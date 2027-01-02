package bot

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

// Reaction roles are role menus: one bot message with emoji → role pairs.
// MESSAGE_REACTION_ADD gives the role and MESSAGE_REACTION_REMOVE takes it away.

const maxReactionRoleOptions = 25

func (b *Bot) registerReactionRoles() {
	b.addCommand(&Command{
		Name: "reactionrole", Category: "Reaction roles",
		Description: "Role menus: members react with an emoji to get a role. Use /reactionrole help for steps.",
		Permissions: []string{"manageRoles", "manageCommunity"},
		Run:         (*Bot).cmdReactionRole,
	})
}

func reactionRoleHelp() string {
	return "**Reaction roles**\n" +
		"`/reactionrole create name:<name> channel:<#channel> title:<title> description:<text> exclusive:<true|false>` — posts a role menu message\n" +
		"`/reactionrole add name:<name> emoji:<emoji> role:<@role>` — adds an emoji → role pair and reacts to the menu\n" +
		"`/reactionrole remove name:<name> emoji:<emoji>` — removes a pair\n" +
		"`/reactionrole show name:<name>` — shows one menu\n" +
		"`/reactionrole list` — lists menus\n" +
		"`/reactionrole delete name:<name>` — deletes a menu and its message\n\n" +
		"Members react with the emoji to get the role, and remove their reaction to lose it. With `exclusive` on, a member can hold only one role from that menu at a time.\n" +
		"The bot needs the **Add reactions** permission to add the menu emojis."
}

func (b *Bot) cmdReactionRole(c *CmdCtx) error {
	sub := "list"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "list", "ls":
		return b.listReactionRoleGroups(c)
	case "help":
		b.reply(c, reactionRoleHelp())
		return nil
	case "show", "info":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("reactionrole", "show")+"`")
			return nil
		}
		return b.showReactionRoleGroup(c, c.Args[1])
	case "create", "addmenu":
		if len(c.Args) < 5 {
			b.reply(c, "Usage: `"+slashSubUsage("reactionrole", "create")+"`")
			return nil
		}
		desc, exclusiveArg := "", ""
		if len(c.Args) > 4 {
			desc = c.Args[4]
		}
		if len(c.Args) > 5 {
			exclusiveArg = c.Args[5]
		}
		group, errMsg, err := b.createReactionRoleMenu(c.CommunityID, c.Args[1], c.Args[2], c.Args[3], desc, exclusiveArg)
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		b.reply(c, fmt.Sprintf("✅ Created role menu `%s` in %s. Add roles with `/reactionrole add`.", group.Name, mentionChannel(group.ChannelID)))
		return nil
	case "add", "addrole":
		if len(c.Args) < 4 {
			b.reply(c, "Usage: `"+slashSubUsage("reactionrole", "add")+"`")
			return nil
		}
		_, warning, errMsg, err := b.addReactionRoleOptionToGroup(c.CommunityID, c.Args[1], c.Args[2], c.Args[3])
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		out := fmt.Sprintf("✅ Added %s to role menu `%s`.", strings.TrimSpace(c.Args[2]), strings.TrimSpace(c.Args[1]))
		if warning != "" {
			out += "\n" + warning
		}
		b.reply(c, out)
		return nil
	case "remove", "removeemoji", "delopt":
		if len(c.Args) < 3 {
			b.reply(c, "Usage: `"+slashSubUsage("reactionrole", "remove")+"`")
			return nil
		}
		warning, errMsg, err := b.removeReactionRoleOptionFromGroup(c.CommunityID, c.Args[1], c.Args[2])
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		out := fmt.Sprintf("✅ Removed %s from role menu `%s`.", strings.TrimSpace(c.Args[2]), strings.TrimSpace(c.Args[1]))
		if warning != "" {
			out += "\n" + warning
		}
		b.reply(c, out)
		return nil
	case "delete", "del", "rm":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("reactionrole", "delete")+"`")
			return nil
		}
		group, err := b.db.GetReactionRoleGroupByName(c.CommunityID, c.Args[1])
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				b.reply(c, fmt.Sprintf("No role menu named `%s`.", c.Args[1]))
				return nil
			}
			return err
		}
		warning, errMsg, err := b.deleteReactionRoleGroupByID(c.CommunityID, group.ID)
		if err != nil {
			return err
		}
		if errMsg != "" {
			b.reply(c, errMsg)
			return nil
		}
		out := fmt.Sprintf("✅ Deleted role menu `%s`.", group.Name)
		if warning != "" {
			out += "\n" + warning
		}
		b.reply(c, out)
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand.\n\n"+reactionRoleHelp())
		return nil
	}
}

func (b *Bot) listReactionRoleGroups(c *CmdCtx) error {
	groups, err := b.db.ListReactionRoleGroups(c.CommunityID)
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		b.reply(c, "No role menus yet. Create one with `/reactionrole create name:<name> channel:<#channel> title:<title>`.")
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Role menus** (%d)\n", len(groups))
	for i := range groups {
		g := &groups[i]
		opts, err := b.db.ListReactionRoleOptions(g.ID)
		if err != nil {
			return err
		}
		mode := ""
		if g.Exclusive {
			mode = ", exclusive"
		}
		fmt.Fprintf(&sb, "`%s` in %s — %d role(s)%s\n", g.Name, mentionChannel(g.ChannelID), len(opts), mode)
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func (b *Bot) showReactionRoleGroup(c *CmdCtx, name string) error {
	group, err := b.db.GetReactionRoleGroupByName(c.CommunityID, name)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			b.reply(c, fmt.Sprintf("No role menu named `%s`.", name))
			return nil
		}
		return err
	}
	opts, err := b.db.ListReactionRoleOptions(group.ID)
	if err != nil {
		return err
	}
	names := b.roleNamesMap(c.CommunityID)
	mode := "any number of roles per member"
	if group.Exclusive {
		mode = "exclusive (one role per member)"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Role menu `%s`** (%s)\nChannel: %s · Message: %d\n", group.Name, mode, mentionChannel(group.ChannelID), group.MessageID)
	if group.Title != "" {
		fmt.Fprintf(&sb, "Title: %s\n", group.Title)
	}
	if group.Description != "" {
		fmt.Fprintf(&sb, "Description: %s\n", truncate(group.Description, 500))
	}
	if len(opts) == 0 {
		sb.WriteString("Options: none yet.\n")
	} else {
		sb.WriteString("Options:\n")
		for i := range opts {
			o := &opts[i]
			label := mentionRole(o.RoleID)
			if n := names[o.RoleID]; n != "" {
				label += " (" + n + ")"
			}
			fmt.Fprintf(&sb, "• %s → %s\n", o.Emoji, label)
		}
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

// ---------------------------------------------------------------------------
// Shared operations used by the slash command and the GUI

// normalizeReactionEmoji trims spaces and drops emoji variation selectors so
// "👍" and "👍️" match each other.
func normalizeReactionEmoji(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\ufe0f", "")
	s = strings.ReplaceAll(s, "\ufe0e", "")
	return s
}

func validateReactionEmoji(s string) (string, string) {
	e := strings.TrimSpace(s)
	if e == "" {
		return "", "Give an emoji."
	}
	if len([]rune(e)) > 60 {
		return "", "The emoji must be 60 characters or fewer."
	}
	for _, r := range e {
		if unicode.IsSpace(r) {
			return "", "The emoji cannot contain spaces."
		}
	}
	return e, ""
}

func (b *Bot) checkAssignableRole(communityID int64, role *mooted.Role) error {
	if role == nil {
		return errors.New("role not found")
	}
	if strings.EqualFold(role.Name, "@everyone") {
		return errors.New("cannot assign the @everyone role")
	}
	if c, err := b.cache.Community(b.ctx(), communityID); err == nil && c != nil && c.EveryoneRoleID == role.ID {
		return errors.New("cannot assign the @everyone role")
	}
	return nil
}

func (b *Bot) roleNamesMap(communityID int64) map[int64]string {
	names := map[int64]string{}
	roles, err := b.cache.Roles(b.ctx(), communityID)
	if err != nil {
		b.log.Debug("could not load roles", "community_id", communityID, "err", err)
		return names
	}
	for i := range roles {
		names[roles[i].ID] = roles[i].Name
	}
	return names
}

func (b *Bot) reactionRoleEmbed(group *store.ReactionRoleGroup, opts []store.ReactionRoleOption, roleNames map[int64]string) mooted.Embed {
	desc := strings.TrimSpace(group.Description)
	if desc != "" {
		desc += "\n\n"
	}
	if len(opts) == 0 {
		desc += "No roles have been added yet."
	} else {
		lines := make([]string, 0, len(opts))
		for i := range opts {
			o := &opts[i]
			label := mentionRole(o.RoleID)
			if n := roleNames[o.RoleID]; n != "" {
				label += " (" + n + ")"
			}
			lines = append(lines, o.Emoji+" → "+label)
		}
		desc += strings.Join(lines, "\n")
		desc += "\n\nReact to get a role. Remove your reaction to take it off."
		if group.Exclusive {
			desc += "\nOnly one role from this menu can be chosen at a time."
		}
	}
	title := group.Title
	if title == "" {
		title = group.Name
	}
	return mooted.Embed{
		Title:       truncate(title, 256),
		Description: truncate(desc, 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Role menu: " + truncate(group.Name, 100)},
	}
}

// syncReactionRoleMessage edits the menu message to match the saved options.
// A message update failure returns a warning for the user, not an error.
func (b *Bot) syncReactionRoleMessage(group *store.ReactionRoleGroup) (string, error) {
	opts, err := b.db.ListReactionRoleOptions(group.ID)
	if err != nil {
		return "", err
	}
	embed := b.reactionRoleEmbed(group, opts, b.roleNamesMap(group.CommunityID))
	_, err = b.api.EditMessage(b.ctx(), group.ChannelID, group.MessageID, mooted.EditMessageOptions{
		Embeds:          mooted.Some([]mooted.Embed{embed}),
		AllowedMentions: mooted.NoMentions(),
	})
	if err != nil {
		b.log.Warn("could not update role menu message", "community_id", group.CommunityID, "group", group.Name, "message_id", group.MessageID, "err", err)
		return "⚠ Could not update the role menu message: " + truncate(apiErrorText(err), 200), nil
	}
	return "", nil
}

func (b *Bot) createReactionRoleMenu(communityID int64, name, channelArg, title, description, exclusiveArg string) (*store.ReactionRoleGroup, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, "❌ Give the role menu a name.", nil
	}
	if len([]rune(name)) > 50 {
		return nil, "❌ The name must be 50 characters or fewer.", nil
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, "❌ Give the menu a title.", nil
	}
	if len([]rune(title)) > 256 {
		return nil, "❌ The title must be 256 characters or fewer.", nil
	}
	description = strings.TrimSpace(description)
	if len([]rune(description)) > 2000 {
		return nil, "❌ The description must be 2000 characters or fewer.", nil
	}
	exclusive := false
	if s := strings.TrimSpace(exclusiveArg); s != "" {
		v, ok := parseBoolOption(s)
		if !ok {
			return nil, "❌ Exclusive must be on or off.", nil
		}
		exclusive = v
	}
	ch, err := b.findTextChannel(communityID, channelArg)
	if err != nil {
		return nil, "❌ " + err.Error(), nil
	}
	if _, err := b.db.GetReactionRoleGroupByName(communityID, name); err == nil {
		return nil, fmt.Sprintf("❌ A role menu named `%s` already exists.", name), nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, "", err
	}

	group := &store.ReactionRoleGroup{
		CommunityID: communityID,
		Name:        name,
		ChannelID:   ch.ID,
		Title:       title,
		Description: description,
		Exclusive:   exclusive,
		CreatedAt:   nowUnix(),
	}
	embed := b.reactionRoleEmbed(group, nil, nil)
	msg, err := b.api.SendMessage(b.ctx(), ch.ID, mooted.MessageOptions{
		Embeds:          []mooted.Embed{embed},
		AllowedMentions: mooted.NoMentions(),
	})
	if err != nil {
		b.log.Warn("could not post role menu", "community_id", communityID, "channel_id", ch.ID, "err", err)
		return nil, "❌ Could not post the role menu: " + truncate(apiErrorText(err), 300), nil
	}
	if msg == nil || msg.ID == 0 {
		return nil, "❌ Could not post the role menu.", nil
	}
	group.MessageID = msg.ID
	if err := b.db.CreateReactionRoleGroup(group); err != nil {
		if derr := b.api.DeleteMessage(b.ctx(), ch.ID, msg.ID); derr != nil && !isNotFound(derr) {
			b.log.Debug("could not delete orphaned role menu message", "err", derr)
		}
		return nil, "", err
	}
	return group, "", nil
}

func (b *Bot) addReactionRoleOptionToGroup(communityID int64, groupName, emojiArg, roleArg string) (*store.ReactionRoleOption, string, string, error) {
	groupName = strings.TrimSpace(groupName)
	group, err := b.db.GetReactionRoleGroupByName(communityID, groupName)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", fmt.Sprintf("❌ No role menu named `%s`.", groupName), nil
		}
		return nil, "", "", err
	}
	emoji, errMsg := validateReactionEmoji(emojiArg)
	if errMsg != "" {
		return nil, "", "❌ " + errMsg, nil
	}
	opts, err := b.db.ListReactionRoleOptions(group.ID)
	if err != nil {
		return nil, "", "", err
	}
	norm := normalizeReactionEmoji(emoji)
	for i := range opts {
		if normalizeReactionEmoji(opts[i].Emoji) == norm {
			return nil, "", fmt.Sprintf("❌ This menu already uses %s.", opts[i].Emoji), nil
		}
	}
	if len(opts) >= maxReactionRoleOptions {
		return nil, "", fmt.Sprintf("❌ A role menu can have at most %d roles.", maxReactionRoleOptions), nil
	}
	role, err := b.resolveRole(communityID, []string{roleArg})
	if err != nil {
		return nil, "", "❌ " + err.Error(), nil
	}
	if err := b.checkAssignableRole(communityID, role); err != nil {
		return nil, "", "❌ " + err.Error(), nil
	}
	for i := range opts {
		if opts[i].RoleID == role.ID {
			return nil, "", fmt.Sprintf("❌ The role %s is already in this menu.", mentionRole(role.ID)), nil
		}
	}

	opt := &store.ReactionRoleOption{GroupID: group.ID, Emoji: emoji, RoleID: role.ID}
	if err := b.db.AddReactionRoleOption(opt); err != nil {
		return nil, "", "", err
	}
	var warnings []string
	if err := b.api.AddReaction(b.ctx(), group.ChannelID, group.MessageID, emoji); err != nil {
		b.log.Warn("could not add reaction to role menu", "community_id", communityID, "group", group.Name, "emoji", emoji, "err", err)
		warnings = append(warnings, "⚠ Could not add the bot reaction (check the Add reactions permission): "+truncate(apiErrorText(err), 200))
	}
	if notice, err := b.syncReactionRoleMessage(group); err != nil {
		return opt, strings.Join(warnings, "\n"), "", err
	} else if notice != "" {
		warnings = append(warnings, notice)
	}
	return opt, strings.Join(warnings, "\n"), "", nil
}

func (b *Bot) removeReactionRoleOptionFromGroup(communityID int64, groupName, emojiArg string) (string, string, error) {
	groupName = strings.TrimSpace(groupName)
	group, err := b.db.GetReactionRoleGroupByName(communityID, groupName)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", fmt.Sprintf("❌ No role menu named `%s`.", groupName), nil
		}
		return "", "", err
	}
	emoji := normalizeReactionEmoji(emojiArg)
	if emoji == "" {
		return "", "❌ Give the emoji to remove.", nil
	}
	opts, err := b.db.ListReactionRoleOptions(group.ID)
	if err != nil {
		return "", "", err
	}
	var target *store.ReactionRoleOption
	for i := range opts {
		if normalizeReactionEmoji(opts[i].Emoji) == emoji {
			target = &opts[i]
			break
		}
	}
	if target == nil {
		return "", fmt.Sprintf("❌ `%s` is not an emoji in menu `%s`.", strings.TrimSpace(emojiArg), group.Name), nil
	}
	return b.removeReactionRoleOption(group, target)
}

func (b *Bot) removeReactionRoleOption(group *store.ReactionRoleGroup, opt *store.ReactionRoleOption) (string, string, error) {
	removed, err := b.db.RemoveReactionRoleOption(group.ID, opt.ID)
	if err != nil {
		return "", "", err
	}
	if !removed {
		return "", "❌ That option no longer exists.", nil
	}
	if err := b.api.RemoveOwnReaction(b.ctx(), group.ChannelID, group.MessageID, opt.Emoji); err != nil && !isNotFound(err) {
		b.log.Debug("could not remove role menu reaction", "community_id", group.CommunityID, "emoji", opt.Emoji, "err", err)
	}
	notice, err := b.syncReactionRoleMessage(group)
	if err != nil {
		return "", "", err
	}
	return notice, "", nil
}

// deleteReactionRoleGroupByID removes a menu from the database and deletes its
// message when possible.
func (b *Bot) deleteReactionRoleGroupByID(communityID, groupID int64) (string, string, error) {
	group, err := b.db.GetReactionRoleGroupByID(communityID, groupID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", "❌ That role menu no longer exists.", nil
		}
		return "", "", err
	}
	removed, err := b.db.DeleteReactionRoleGroup(communityID, groupID)
	if err != nil {
		return "", "", err
	}
	if !removed {
		return "", "❌ That role menu no longer exists.", nil
	}
	if err := b.api.DeleteMessage(b.ctx(), group.ChannelID, group.MessageID); err != nil && !isNotFound(err) {
		b.log.Debug("could not delete role menu message", "community_id", communityID, "message_id", group.MessageID, "err", err)
		return "⚠ Deleted the menu, but could not delete its message: " + truncate(apiErrorText(err), 200), "", nil
	}
	return "", "", nil
}

// ---------------------------------------------------------------------------
// Reaction events

func (b *Bot) handleReactionEvent(ev mooted.Event, add bool) {
	var data mooted.ReactionEvent
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		b.log.Debug("could not decode reaction event", "err", err)
		return
	}
	if data.CommunityID == 0 || data.MessageID == 0 || data.UserID == 0 || data.Emoji == "" {
		return
	}
	if !b.moduleActive(data.CommunityID, "reactionroles") {
		return
	}
	if b.me != nil && data.UserID == b.me.ID {
		return
	}
	if data.User.ID != 0 && (data.User.IsBot() || (b.me != nil && data.User.ID == b.me.ID)) {
		return
	}
	group, err := b.db.GetReactionRoleGroupByMessage(data.CommunityID, data.MessageID)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			b.log.Warn("could not load reaction role menu", "community_id", data.CommunityID, "message_id", data.MessageID, "err", err)
		}
		return
	}
	if group.ChannelID != 0 && data.ChannelID != 0 && group.ChannelID != data.ChannelID {
		return
	}
	opts, err := b.db.ListReactionRoleOptions(group.ID)
	if err != nil {
		b.log.Warn("could not load reaction role options", "group_id", group.ID, "err", err)
		return
	}
	want := normalizeReactionEmoji(data.Emoji)
	var opt *store.ReactionRoleOption
	for i := range opts {
		if normalizeReactionEmoji(opts[i].Emoji) == want {
			opt = &opts[i]
			break
		}
	}
	if opt == nil {
		return
	}
	if add {
		b.giveReactionRole(group, opts, opt, data.UserID)
	} else {
		b.takeReactionRole(group, opt, data.UserID)
	}
}

func reactionRoleHasID(ids []int64, want int64) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func (b *Bot) giveReactionRole(group *store.ReactionRoleGroup, opts []store.ReactionRoleOption, opt *store.ReactionRoleOption, userID int64) {
	if group.Exclusive {
		// Take the roles of the other options first so the member ends with only the new role.
		member, err := b.api.GetMember(b.ctx(), group.CommunityID, int64String(userID))
		if err != nil {
			b.log.Debug("could not read member for exclusive reaction role", "community_id", group.CommunityID, "user_id", userID, "err", err)
		} else if member != nil {
			for i := range opts {
				other := &opts[i]
				if other.ID == opt.ID || other.RoleID == opt.RoleID {
					continue
				}
				if !reactionRoleHasID(member.RoleIDs, other.RoleID) {
					continue
				}
				if err := b.api.RemoveMemberRole(b.ctx(), group.CommunityID, userID, other.RoleID); err != nil {
					if !isNotFound(err) {
						b.log.Warn("could not remove other reaction role", "community_id", group.CommunityID, "user_id", userID, "role_id", other.RoleID, "err", err)
					}
					continue
				}
				b.cache.InvalidateMember(group.CommunityID, userID)
				if err := b.api.RemoveUserReaction(b.ctx(), group.ChannelID, group.MessageID, userID, other.Emoji); err != nil {
					b.log.Debug("could not remove other reaction", "community_id", group.CommunityID, "user_id", userID, "emoji", other.Emoji, "err", err)
				}
			}
		}
	}
	if err := b.api.AddMemberRole(b.ctx(), group.CommunityID, userID, opt.RoleID); err != nil {
		b.log.Warn("could not give reaction role", "community_id", group.CommunityID, "user_id", userID, "role_id", opt.RoleID, "err", err)
		return
	}
	b.cache.InvalidateMember(group.CommunityID, userID)
	b.log.Info("gave reaction role", "community_id", group.CommunityID, "user_id", userID, "role_id", opt.RoleID, "group", group.Name)
}

func (b *Bot) takeReactionRole(group *store.ReactionRoleGroup, opt *store.ReactionRoleOption, userID int64) {
	if err := b.api.RemoveMemberRole(b.ctx(), group.CommunityID, userID, opt.RoleID); err != nil {
		if isNotFound(err) {
			b.log.Debug("reaction role not found when taking it away", "community_id", group.CommunityID, "user_id", userID, "role_id", opt.RoleID)
			return
		}
		b.log.Warn("could not remove reaction role", "community_id", group.CommunityID, "user_id", userID, "role_id", opt.RoleID, "err", err)
		return
	}
	b.cache.InvalidateMember(group.CommunityID, userID)
	b.log.Info("removed reaction role", "community_id", group.CommunityID, "user_id", userID, "role_id", opt.RoleID, "group", group.Name)
}
