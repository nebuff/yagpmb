package bot

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

// The /gui command shows one hidden control panel message. Every view is built
// from the database, so the bot keeps no session state. Buttons and select
// menus carry the view and the target in their custom IDs (prefix "gui:").

const (
	guiPrefix                 = "gui:"
	guiCCModalID              = "gui:ccmodal"
	guiCCEditModalPrefix      = "gui:cceditmodal:"
	guiAutomodModalID         = "gui:ammodal"
	guiAutomodEditModalPrefix = "gui:amemodal:"
	guiRRCreateModalID        = "gui:rrcreatemodal"
	guiRRAddModalPrefix       = "gui:rraddmodal:"
	guiGWCreateModalID        = "gui:gwcreatemodal"
	guiEmbedColor             = 0x5865f2
)

var (
	// guiPanelPerms may open the home view.
	guiPanelPerms = []string{"manageMessages", "manageChannels", "manageRoles", "manageCommunity"}
	// guiLogsPerms may open the logging overview.
	guiLogsPerms = []string{"manageMessages", "manageChannels", "manageCommunity"}
	// guiAutorolePerms may change autoroles and reaction roles.
	guiAutorolePerms = []string{"manageRoles", "manageCommunity"}
	// guiReactionRolePerms may change reaction role menus.
	guiReactionRolePerms = []string{"manageRoles", "manageCommunity"}
	// guiGiveawayPerms may create and manage giveaways.
	guiGiveawayPerms = []string{"manageMessages", "manageCommunity"}
	// guiManagePerms may change automod rules and custom commands.
	guiManagePerms = []string{"manageMessages", "manageCommunity"}
)

// guiLogKinds lists the log types in panel order.
var guiLogKinds = []struct {
	Key   string
	Label string
	Hint  string
}{
	{"mod", "Mod log", "Where mod actions such as bans and warns are posted"},
	{"join", "Join logs", "New members"},
	{"leave", "Leave logs", "Members who leave"},
	{"names", "Name change logs", "Nickname and username changes"},
	{"messages", "Message logs", "Edited and deleted messages"},
	{"channels", "Channel logs", "Created, edited and deleted channels"},
	{"roles", "Role logs", "Created, edited and deleted roles"},
	{"voice", "Voice logs", "Members joining and leaving voice"},
	{"bans", "Ban logs", "Members banned and unbanned"},
}

// registerGUI adds the /gui command that opens the control panel.
func (b *Bot) registerGUI() {
	b.addCommand(&Command{
		Name:        "gui",
		Description: "Open the control panel to view and change server settings.",
		Category:    "General",
		Run:         (*Bot).cmdGUI,
	})
}

func (b *Bot) cmdGUI(c *CmdCtx) error {
	if c.interaction == nil {
		b.reply(c, "Use `/gui` in a channel.")
		return nil
	}
	ok, err := b.hasPermission(c.CommunityID, c.Author.ID, guiPanelPerms...)
	if err != nil {
		b.reply(c, "❌ Could not check your permissions: "+truncate(apiErrorText(err), 300))
		return nil
	}
	if !ok {
		b.reply(c, "❌ You need a manager permission (manage messages, channels, roles or community) to use the control panel.")
		return nil
	}
	embed, comps := b.guiHomeView(c.CommunityID, "")
	if err := b.guiOpen(c.interaction, embed, comps); err != nil {
		return err
	}
	c.replied = true
	return nil
}

// ---------------------------------------------------------------------------
// Interaction routing

func (b *Bot) handleComponentInteraction(in *mooted.Interaction) {
	if strings.HasPrefix(in.CustomID, giveawayPrefix) {
		b.handleGiveawayComponent(in)
		return
	}
	if strings.HasPrefix(in.CustomID, ticketPrefix) {
		b.handleTicketComponent(in)
		return
	}
	if strings.HasPrefix(in.CustomID, verifyPrefix) {
		b.handleVerifyComponent(in)
		return
	}
	if !strings.HasPrefix(in.CustomID, guiPrefix) {
		return
	}
	rest := strings.TrimPrefix(in.CustomID, guiPrefix)
	action := rest
	arg := ""
	if a, r, ok := strings.Cut(rest, ":"); ok {
		action, arg = a, r
	}
	switch action {
	case "home":
		b.guiHandleHome(in)
	case "logs":
		b.guiHandleLogs(in)
	case "logpick":
		b.guiHandleLogPick(in)
	case "logch":
		b.guiHandleLogChannel(in, arg)
	case "logoff":
		b.guiHandleLogOff(in, arg)
	case "autoroles":
		b.guiHandleAutoroles(in)
	case "aradd":
		b.guiHandleAutoroleAdd(in)
	case "arremove":
		b.guiHandleAutoroleRemove(in)
	case "arclear":
		b.guiHandleAutoroleClear(in)
	case "reactionroles":
		b.guiHandleReactionRoles(in)
	case "rrpick":
		b.guiHandleRRPick(in)
	case "rrcreate":
		b.guiHandleRRCreateForm(in)
	case "rradd":
		b.guiHandleRRAddForm(in, arg)
	case "rrrmopt":
		b.guiHandleRRRemoveOption(in, arg)
	case "rrdel":
		b.guiHandleRRDelete(in, arg)
	case "giveaways":
		b.guiHandleGiveaways(in)
	case "gwcreate":
		b.guiHandleGWCreateForm(in)
	case "gwpick":
		b.guiHandleGWPick(in)
	case "gwend":
		b.guiHandleGWEnd(in, arg)
	case "gwreroll":
		b.guiHandleGWReroll(in, arg)
	case "gwdel":
		b.guiHandleGWDelete(in, arg)
	case "automod":
		b.guiAutomodList(in)
	case "amadd":
		b.guiAutomodAddForm(in)
	case "amrule":
		b.guiAutomodPick(in)
	case "amopen":
		b.guiAutomodOpen(in, arg, "")
	case "amcontent":
		b.guiAutomodContent(in, arg)
	case "amresponse":
		b.guiAutomodResponse(in, arg)
	case "amexempt":
		b.guiAutomodExempt(in, arg)
	case "amtoggle":
		b.guiAutomodToggle(in, arg)
	case "amdelete":
		b.guiAutomodDelete(in, arg)
	case "amcat":
		b.guiAutomodCategoryToggle(in, arg)
	case "amcatview":
		b.guiAutomodCategoryPick(in)
	case "amcatadd":
		b.guiAutomodCategoryAddForm(in, arg)
	case "amcatedit":
		b.guiAutomodCategoryEditForm(in, arg)
	case "amcatdel":
		b.guiAutomodCategoryDelete(in, arg)
	case "amcatreset":
		b.guiAutomodCategoryReset(in, arg)
	case "amcontentedit":
		b.guiAutomodContentForm(in, arg)
	case "amblock":
		b.guiAutomodBlockToggle(in, arg)
	case "amalert":
		b.guiAutomodAlertSelect(in, arg)
	case "amtimeout":
		b.guiAutomodTimeoutSelect(in, arg)
	case "ammessage":
		b.guiAutomodMessageForm(in, arg)
	case "amexemptedit":
		b.guiAutomodExemptForm(in, arg)
	case "cc":
		b.guiHandleCCList(in)
	case "ccpick":
		b.guiHandleCCPick(in)
	case "cctoggle":
		b.guiHandleCCToggle(in, arg)
	case "ccedit":
		b.guiHandleCCEditForm(in, arg)
	case "ccdel":
		b.guiHandleCCDelete(in, arg)
	case "ccadd":
		b.guiHandleCCAdd(in)
	case "rep":
		b.guiHandleRep(in)
	case "repedit":
		b.guiHandleRepEditForm(in)
	case "tickets":
		b.guiHandleTickets(in)
	case "ticketedit":
		b.guiHandleTicketEditForm(in)
	case "ticketpanel":
		b.guiHandleTicketPanelPost(in)
	case "verify":
		b.guiHandleVerification(in)
	case "verifyedit":
		b.guiHandleVerifyEditForm(in)
	case "verifyoff":
		b.guiHandleVerifyDisable(in)
	case "verifypanel":
		b.guiHandleVerifyPostPanel(in)
	case "voiceroles":
		b.guiHandleVoiceRoles(in)
	case "vradd":
		b.guiHandleVRAddForm(in)
	case "vrremove":
		b.guiHandleVRRemove(in)
	case "stats":
		b.guiHandleStats(in)
	case "statsadd":
		b.guiHandleStatsAddForm(in)
	case "statsdel":
		b.guiHandleStatsRemove(in)
	case "statsrefresh":
		b.guiHandleStatsRefresh(in)
	case "feeds":
		b.guiHandleFeeds(in)
	case "feedadd":
		b.guiHandleFeedAddForm(in)
	case "feeddel":
		b.guiHandleFeedRemove(in)
	case "feedcheck":
		b.guiHandleFeedCheck(in)
	case "trivia":
		b.guiHandleTrivia(in)
	case "triviareset":
		b.guiHandleTriviaReset(in)
	case "reminders":
		b.guiHandleReminders(in)
	case "reminderdel":
		b.guiHandleReminderDelete(in)
	case "modpanel":
		b.guiHandleModOverview(in)
	case "bulkroles":
		b.guiHandleBulkRoles(in)
	case "bulkform":
		b.guiHandleBulkForm(in)
	case "modtoggle":
		b.guiHandleModuleToggle(in, arg)
	case "leveling":
		b.guiHandleLeveling(in)
	case "leveledit":
		b.guiHandleLevelEditForm(in)
	case "levelreset":
		b.guiHandleLevelReset(in)
	default:
		b.respondInteraction(in, "❌ This control is not supported. Run `/gui` again.")
	}
}

func (b *Bot) handleModalSubmit(in *mooted.Interaction) {
	switch {
	case in.CustomID == guiCCModalID:
		b.guiHandleCCModalAdd(in)
	case strings.HasPrefix(in.CustomID, guiCCEditModalPrefix):
		b.guiHandleCCModalEdit(in, strings.TrimPrefix(in.CustomID, guiCCEditModalPrefix))
	case in.CustomID == guiAutomodCreateModalID:
		b.guiAutomodCreateModal(in)
	case strings.HasPrefix(in.CustomID, guiAutomodCategoryAddModalPrefix):
		b.guiAutomodCategoryAddModal(in, strings.TrimPrefix(in.CustomID, guiAutomodCategoryAddModalPrefix))
	case strings.HasPrefix(in.CustomID, guiAutomodCategoryModalPrefix):
		b.guiAutomodCategoryModal(in, strings.TrimPrefix(in.CustomID, guiAutomodCategoryModalPrefix))
	case strings.HasPrefix(in.CustomID, guiAutomodContentModalPrefix):
		b.guiAutomodContentModal(in, strings.TrimPrefix(in.CustomID, guiAutomodContentModalPrefix))
	case strings.HasPrefix(in.CustomID, guiAutomodMessageModalPrefix):
		b.guiAutomodMessageModal(in, strings.TrimPrefix(in.CustomID, guiAutomodMessageModalPrefix))
	case strings.HasPrefix(in.CustomID, guiAutomodExemptModalPrefix):
		b.guiAutomodExemptModal(in, strings.TrimPrefix(in.CustomID, guiAutomodExemptModalPrefix))
	case in.CustomID == guiRRCreateModalID:
		b.guiHandleRRModalCreate(in)
	case strings.HasPrefix(in.CustomID, guiRRAddModalPrefix):
		b.guiHandleRRModalAddOption(in, strings.TrimPrefix(in.CustomID, guiRRAddModalPrefix))
	case in.CustomID == guiGWCreateModalID:
		b.guiHandleGWModalCreate(in)
	case in.CustomID == guiRepModalID:
		b.guiHandleRepModal(in)
	case in.CustomID == guiTicketModalID:
		b.guiHandleTicketModal(in)
	case in.CustomID == guiVerifyModalID:
		b.guiHandleVerifyModal(in)
	case in.CustomID == guiVRModalID:
		b.guiHandleVRModal(in)
	case in.CustomID == guiStatsModalID:
		b.guiHandleStatsModal(in)
	case in.CustomID == guiFeedModalID:
		b.guiHandleFeedModal(in)
	case in.CustomID == guiBulkModalID:
		b.guiHandleBulkModal(in)
	case in.CustomID == guiLevelModalID:
		b.guiHandleLevelModal(in)
	}
}

func (b *Bot) guiHandleCCModalAdd(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	typ, caseSensitive := parseCCTypeInput(interactionFieldString(in, "type"))
	if v, _ := interactionFieldBool(in, "case_sensitive"); v {
		caseSensitive = true
	}
	trigger := interactionFieldString(in, "trigger")
	response := interactionFieldString(in, "response")
	notice := ""
	cc, errMsg, err := b.createCustomCommand(interactionCommunityID(in), typ, trigger, response, caseSensitive)
	switch {
	case err != nil:
		b.log.Warn("gui: add custom command", "err", err)
		notice = "❌ Could not save the custom command."
	case errMsg != "":
		notice = "❌ " + errMsg
	default:
		notice = fmt.Sprintf("✅ Added custom command `#%d`.", cc.ID)
	}
	embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleCCModalEdit(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 1 {
		embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), "❌ That custom command is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	typ, caseSensitive := parseCCTypeInput(interactionFieldString(in, "type"))
	if v, _ := interactionFieldBool(in, "case_sensitive"); v {
		caseSensitive = true
	}
	trigger := interactionFieldString(in, "trigger")
	response := interactionFieldString(in, "response")
	found, errMsg, err := b.updateCustomCommand(interactionCommunityID(in), id, typ, trigger, response, caseSensitive)
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: edit custom command", "err", err)
		notice = "❌ Could not save the custom command."
	case errMsg != "":
		notice = "❌ " + errMsg
	case !found:
		notice = fmt.Sprintf("❌ Custom command `#%d` no longer exists.", id)
	default:
		notice = fmt.Sprintf("✅ Saved custom command `#%d`.", id)
	}
	embed, comps := b.guiCustomCommandView(interactionCommunityID(in), id, notice)
	b.guiUpdate(in, embed, comps)
}

// guiAllowed checks the invoking member's permissions. When the member lacks
// all of perms it replies with a hidden error and returns false.
func (b *Bot) guiAllowed(in *mooted.Interaction, perms ...string) bool {
	uid := in.UserID
	if in.User.ID != 0 {
		uid = in.User.ID
	}
	ok, err := b.hasPermission(interactionCommunityID(in), uid, perms...)
	if err != nil {
		b.log.Warn("gui: permission check failed", "err", err)
		b.respondInteraction(in, "❌ Could not check your permissions: "+truncate(apiErrorText(err), 300))
		return false
	}
	if !ok {
		b.respondInteraction(in, "❌ You don't have permission to do that.")
		return false
	}
	return true
}

// guiOpen replies to /gui with the hidden control panel.
func (b *Bot) guiOpen(in *mooted.Interaction, embed mooted.Embed, components []mooted.Component) error {
	_, err := b.api.RespondToInteraction(b.ctx(), in.ID, mooted.InteractionResponse{
		Type:            "reply",
		Ephemeral:       true,
		Embeds:          []mooted.Embed{embed},
		Components:      components,
		AllowedMentions: mooted.NoMentions(),
	})
	return err
}

// guiUpdate edits the panel message in place. Failures are logged only.
func (b *Bot) guiUpdate(in *mooted.Interaction, embed mooted.Embed, components []mooted.Component) {
	if module := moduleForInteraction(in); module != "" {
		enabled := b.moduleActive(interactionCommunityID(in), module)
		embed = applyModuleStyle(embed, module, enabled)
		components = guiAddModuleToggle(components, module, enabled)
	}
	_, err := b.api.RespondToInteraction(b.ctx(), in.ID, mooted.InteractionResponse{
		Type:            "update",
		Embeds:          []mooted.Embed{embed},
		Components:      components,
		AllowedMentions: mooted.NoMentions(),
	})
	if err != nil {
		b.log.Warn("could not update GUI panel", "interaction_id", in.ID, "err", err)
	}
}

// ---------------------------------------------------------------------------
// Component handlers

func (b *Bot) guiHandleHome(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiHomeView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleLogs(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiLogsPerms...) {
		return
	}
	embed, comps := b.guiLogsView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleLogPick(in *mooted.Interaction) {
	kind := ""
	if len(in.Values) > 0 {
		kind = interactionValue(in, 0)
	}
	if kind == "" {
		if !b.guiAllowed(in, guiLogsPerms...) {
			return
		}
		embed, comps := b.guiLogsView(interactionCommunityID(in), "")
		b.guiUpdate(in, embed, comps)
		return
	}
	if _, ok := guiLogKindLabel(kind); !ok {
		b.respondInteraction(in, "❌ Unknown log type. Run `/gui` again.")
		return
	}
	if !b.guiAllowed(in, guiLogPerms(kind)...) {
		return
	}
	embed, comps := b.guiLogKindView(interactionCommunityID(in), kind, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleLogChannel(in *mooted.Interaction, kind string) {
	label, ok := guiLogKindLabel(kind)
	if !ok {
		b.respondInteraction(in, "❌ Unknown log type. Run `/gui` again.")
		return
	}
	if !b.guiAllowed(in, guiLogPerms(kind)...) {
		return
	}
	if len(in.Values) == 0 {
		embed, comps := b.guiLogKindView(interactionCommunityID(in), kind, "")
		b.guiUpdate(in, embed, comps)
		return
	}
	channelID, err := strconv.ParseInt(interactionValue(in, 0), 10, 64)
	notice := ""
	if err != nil || channelID < 1 {
		notice = "❌ That channel is not valid."
	} else if _, err := b.findTextChannel(interactionCommunityID(in), interactionValue(in, 0)); err != nil {
		notice = "❌ " + guiUpperFirst(err.Error()) + "."
	} else if err := b.db.SetLogChannel(interactionCommunityID(in), kind, channelID, nowUnix()); err != nil {
		b.log.Warn("gui: set log channel", "err", err)
		notice = "❌ Could not save the log channel."
	} else {
		notice = fmt.Sprintf("✅ %s set to %s.", label, mentionChannel(channelID))
	}
	embed, comps := b.guiLogKindView(interactionCommunityID(in), kind, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleLogOff(in *mooted.Interaction, kind string) {
	label, ok := guiLogKindLabel(kind)
	if !ok {
		b.respondInteraction(in, "❌ Unknown log type. Run `/gui` again.")
		return
	}
	if !b.guiAllowed(in, guiLogPerms(kind)...) {
		return
	}
	notice := fmt.Sprintf("✅ %s turned off.", label)
	if err := b.db.SetLogChannel(interactionCommunityID(in), kind, 0, nowUnix()); err != nil {
		b.log.Warn("gui: turn off log channel", "err", err)
		notice = "❌ Could not save the log channel."
	}
	embed, comps := b.guiLogKindView(interactionCommunityID(in), kind, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutoroles(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiAutorolePerms...) {
		return
	}
	embed, comps := b.guiAutorolesView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutoroleAdd(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiAutorolePerms...) {
		return
	}
	notice := ""
	if len(in.Values) == 0 {
		notice = ""
	} else if roleID, err := strconv.ParseInt(interactionValue(in, 0), 10, 64); err != nil || roleID < 1 {
		notice = "❌ That role is not valid."
	} else if roles, err := b.cache.Roles(b.ctx(), interactionCommunityID(in)); err != nil {
		b.log.Debug("gui: load roles", "err", err)
		notice = "❌ Could not load the roles."
	} else {
		var role *mooted.Role
		for i := range roles {
			if roles[i].ID == roleID {
				role = &roles[i]
				break
			}
		}
		if role == nil {
			notice = "❌ That role was not found."
		} else if err := b.checkAutoroleAllowed(interactionCommunityID(in), role); err != nil {
			notice = "❌ " + guiUpperFirst(err.Error()) + "."
		} else if added, err := b.db.AddAutorole(interactionCommunityID(in), roleID, nowUnix()); err != nil {
			b.log.Warn("gui: add autorole", "err", err)
			notice = "❌ Could not save the autorole."
		} else if added {
			notice = fmt.Sprintf("✅ Added %s as an autorole.", role.Name)
		} else {
			notice = fmt.Sprintf("❌ %s is already an autorole.", role.Name)
		}
	}
	embed, comps := b.guiAutorolesView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutoroleRemove(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiAutorolePerms...) {
		return
	}
	notice := ""
	if len(in.Values) > 0 {
		roleID, err := strconv.ParseInt(interactionValue(in, 0), 10, 64)
		switch {
		case err != nil || roleID < 1:
			notice = "❌ That role is not valid."
		default:
			removed, err := b.db.RemoveAutorole(interactionCommunityID(in), roleID)
			switch {
			case err != nil:
				b.log.Warn("gui: remove autorole", "err", err)
				notice = "❌ Could not remove the autorole."
			case removed:
				name := b.guiRoleNames(interactionCommunityID(in))[roleID]
				if name == "" {
					name = mentionRole(roleID)
				}
				notice = fmt.Sprintf("✅ Removed %s from the autoroles.", name)
			default:
				notice = "❌ That role is not an autorole."
			}
		}
	}
	embed, comps := b.guiAutorolesView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutoroleClear(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiAutorolePerms...) {
		return
	}
	n, err := b.db.ClearAutoroles(interactionCommunityID(in))
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: clear autoroles", "err", err)
		notice = "❌ Could not clear the autoroles."
	case n == 0:
		notice = "❌ There are no autoroles to clear."
	default:
		notice = fmt.Sprintf("✅ Removed %d autorole(s).", n)
	}
	embed, comps := b.guiAutorolesView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleReactionRoles(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiReactionRolePerms...) {
		return
	}
	embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleRRPick(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiReactionRolePerms...) {
		return
	}
	if len(in.Values) == 0 {
		embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "")
		b.guiUpdate(in, embed, comps)
		return
	}
	groupID, err := strconv.ParseInt(interactionValue(in, 0), 10, 64)
	if err != nil || groupID < 1 {
		embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "❌ That role menu is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiReactionRoleView(interactionCommunityID(in), groupID, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleRRCreateForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiReactionRolePerms...) {
		return
	}
	req := mooted.InteractionResponse{
		Type:     "modal",
		CustomID: guiRRCreateModalID,
		Title:    "Add role menu",
		Components: []mooted.Component{
			guiModalPart("Menu name", "Used in /gui and /reactionrole.", guiModalInput("name", "roles", 1, 50)),
			guiModalPart("Channel", "Where the role menu message is posted.", guiModalChannelSelect("channel", "Choose a text channel")),
			guiModalPart("Menu title", "The embed title.", guiModalInput("title", "Pick your roles", 1, 256)),
			guiModalPart("Description", "Optional text under the title.", guiModalInputOptional(guiModalInput("description", "Choose the roles you want.", 2, 2000))),
			guiModalPart("Exclusive", "One role per member, or any number of roles.", guiModalRadio("exclusive", []mooted.SelectOption{
				{Label: "No — any number of roles", Value: "off", Default: true},
				{Label: "Yes — one role per member", Value: "on"},
			})),
		},
	}
	if _, err := b.api.RespondToInteraction(b.ctx(), in.ID, req); err != nil {
		b.log.Warn("could not open reaction role form", "interaction_id", in.ID, "err", err)
	}
}

func (b *Bot) guiHandleRRModalCreate(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiReactionRolePerms...) {
		return
	}
	channelArg := interactionFieldString(in, "channel")
	if id, ok := interactionFieldID(in, "channel"); ok {
		channelArg = int64String(id)
	}
	group, errMsg, err := b.createReactionRoleMenu(interactionCommunityID(in),
		interactionFieldString(in, "name"), channelArg, interactionFieldString(in, "title"), interactionFieldString(in, "description"), interactionFieldString(in, "exclusive"))
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: add role menu", "err", err)
		notice = "❌ Could not save the role menu."
	case errMsg != "":
		notice = errMsg
	default:
		notice = fmt.Sprintf("✅ Created role menu `%s`.", group.Name)
	}
	embed, comps := b.guiReactionRolesView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleRRAddForm(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiReactionRolePerms...) {
		return
	}
	groupID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || groupID < 1 {
		embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "❌ That role menu is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	if _, err := b.db.GetReactionRoleGroupByID(interactionCommunityID(in), groupID); err != nil {
		embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "❌ That role menu no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	req := mooted.InteractionResponse{
		Type:     "modal",
		CustomID: guiRRAddModalPrefix + int64String(groupID),
		Title:    "Add role option",
		Components: []mooted.Component{
			guiModalPart("Emoji", "One emoji like 👍, or a custom emoji like :party_cat:.", guiModalInput("emoji", "👍", 1, 60)),
			guiModalPart("Role", "Pick any role in this community. @everyone cannot be assigned.", guiModalRoleSelect("role", "Choose a role")),
		},
	}
	if _, err := b.api.RespondToInteraction(b.ctx(), in.ID, req); err != nil {
		b.log.Warn("could not open reaction role option form", "interaction_id", in.ID, "err", err)
	}
}

func (b *Bot) guiHandleRRModalAddOption(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiReactionRolePerms...) {
		return
	}
	groupID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || groupID < 1 {
		embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "❌ That role menu is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	group, err := b.db.GetReactionRoleGroupByID(interactionCommunityID(in), groupID)
	if err != nil {
		embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "❌ That role menu no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	emoji := interactionFieldString(in, "emoji")
	roleArg := interactionFieldString(in, "role")
	if id, ok := interactionFieldID(in, "role"); ok {
		roleArg = int64String(id)
	}
	_, warning, errMsg, err := b.addReactionRoleOptionToGroup(interactionCommunityID(in), group.Name, emoji, roleArg)
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: add role option", "err", err)
		notice = "❌ Could not save the role option."
	case errMsg != "":
		notice = errMsg
	default:
		notice = fmt.Sprintf("✅ Added %s to `%s`.", strings.TrimSpace(emoji), group.Name)
		if warning != "" {
			notice += "\n" + warning
		}
	}
	embed, comps := b.guiReactionRoleView(interactionCommunityID(in), groupID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleRRRemoveOption(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiReactionRolePerms...) {
		return
	}
	groupID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || groupID < 1 {
		embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "❌ That role menu is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	if len(in.Values) == 0 {
		embed, comps := b.guiReactionRoleView(interactionCommunityID(in), groupID, "")
		b.guiUpdate(in, embed, comps)
		return
	}
	group, err := b.db.GetReactionRoleGroupByID(interactionCommunityID(in), groupID)
	if err != nil {
		embed, comps := b.guiReactionRolesView(interactionCommunityID(in), "❌ That role menu no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	notice := ""
	optID, err := strconv.ParseInt(interactionValue(in, 0), 10, 64)
	if err != nil || optID < 1 {
		notice = "❌ That option is not valid."
	} else {
		opts, oerr := b.db.ListReactionRoleOptions(group.ID)
		if oerr != nil {
			b.log.Warn("gui: list role options", "err", oerr)
			notice = "❌ Could not load the role menu."
		} else {
			var target *store.ReactionRoleOption
			for i := range opts {
				if opts[i].ID == optID {
					target = &opts[i]
					break
				}
			}
			if target == nil {
				notice = "❌ That option no longer exists."
			} else {
				warning, errMsg, rerr := b.removeReactionRoleOption(group, target)
				switch {
				case rerr != nil:
					b.log.Warn("gui: remove role option", "err", rerr)
					notice = "❌ Could not remove the option."
				case errMsg != "":
					notice = errMsg
				default:
					notice = fmt.Sprintf("✅ Removed %s from `%s`.", target.Emoji, group.Name)
					if warning != "" {
						notice += "\n" + warning
					}
				}
			}
		}
	}
	embed, comps := b.guiReactionRoleView(interactionCommunityID(in), groupID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleRRDelete(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiReactionRolePerms...) {
		return
	}
	groupID, err := strconv.ParseInt(idStr, 10, 64)
	notice := ""
	if err != nil || groupID < 1 {
		notice = "❌ That role menu is not valid."
	} else {
		name := ""
		if group, gerr := b.db.GetReactionRoleGroupByID(interactionCommunityID(in), groupID); gerr == nil {
			name = group.Name
		}
		warning, errMsg, derr := b.deleteReactionRoleGroupByID(interactionCommunityID(in), groupID)
		switch {
		case derr != nil:
			b.log.Warn("gui: delete role menu", "err", derr)
			notice = "❌ Could not delete the role menu."
		case errMsg != "":
			notice = errMsg
		default:
			if name != "" {
				notice = fmt.Sprintf("✅ Deleted role menu `%s`.", name)
			} else {
				notice = "✅ Deleted role menu."
			}
			if warning != "" {
				notice += "\n" + warning
			}
		}
	}
	embed, comps := b.guiReactionRolesView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutomodList(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	embed, comps := b.guiAutomodView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutomodRule(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	name := ""
	if len(in.Values) > 0 {
		name = interactionValue(in, 0)
	}
	if name == "" {
		embed, comps := b.guiAutomodView(interactionCommunityID(in), "")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiAutomodRuleView(interactionCommunityID(in), name, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutomodToggle(in *mooted.Interaction, name string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	rule, err := b.db.GetAutomodRuleByName(interactionCommunityID(in), name)
	if err != nil {
		embed, comps := b.guiAutomodView(interactionCommunityID(in), "❌ That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	notice := "✅ Rule enabled."
	if rule.Enabled {
		notice = "✅ Rule disabled."
	}
	if _, err := b.db.SetAutomodRuleEnabled(interactionCommunityID(in), name, !rule.Enabled); err != nil {
		b.log.Warn("gui: toggle automod rule", "err", err)
		notice = "❌ Could not change the rule."
	}
	embed, comps := b.guiAutomodRuleView(interactionCommunityID(in), name, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutomodDelete(in *mooted.Interaction, name string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	removed, err := b.db.DeleteAutomodRule(interactionCommunityID(in), name)
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: delete automod rule", "err", err)
		notice = "❌ Could not delete the rule."
	case removed:
		notice = fmt.Sprintf("✅ Deleted rule `%s`.", name)
	default:
		notice = "❌ That rule no longer exists."
	}
	embed, comps := b.guiAutomodView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutomodAddForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	req := mooted.InteractionResponse{
		Type:     "modal",
		CustomID: guiAutomodModalID,
		Title:    "Add automod rule",
		Components: []mooted.Component{
			guiModalPart("Rule name", "Shown in /gui and log messages.", guiModalInput("name", "badwords", 1, 50)),
			guiModalPart("Trigger type", "What the rule watches for.", guiModalRadio("type", automodTypeOptions(""))),
			guiModalPart("Settings (key=value)", "Optional. Example: threshold=2 window=1h action=mute duration=5m words=foo,bar", guiModalInputOptional(guiModalInput("settings", "threshold=2 window=1h action=mute", 2, 2000))),
		},
	}
	if _, err := b.api.RespondToInteraction(b.ctx(), in.ID, req); err != nil {
		b.log.Warn("could not open automod rule form", "interaction_id", in.ID, "err", err)
	}
}

func (b *Bot) guiHandleAutomodEditForm(in *mooted.Interaction, name string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	rule, err := b.db.GetAutomodRuleByName(interactionCommunityID(in), name)
	if err != nil {
		embed, comps := b.guiAutomodView(interactionCommunityID(in), "❌ That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	req := mooted.InteractionResponse{
		Type:     "modal",
		CustomID: guiAutomodEditModalPrefix + rule.Name,
		Title:    "Edit automod rule",
		Components: []mooted.Component{
			guiModalPart("Trigger type", "What the rule watches for.", guiModalRadio("type", automodTypeOptions(rule.TriggerType))),
			guiModalPart("Settings (key=value)", "Change only what you need. `count`, `seconds`, `words`, etc.", guiModalInputOptional(guiModalInputPrefilled("settings", "words=foo,bar threshold=2 action=mute", automodSettingsString(rule), 2, 2000))),
		},
	}
	if _, err := b.api.RespondToInteraction(b.ctx(), in.ID, req); err != nil {
		b.log.Warn("could not open automod rule edit form", "interaction_id", in.ID, "err", err)
	}
}

func (b *Bot) guiHandleAutomodModalAdd(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	args := []string{strings.TrimSpace(interactionFieldString(in, "name")), strings.TrimSpace(interactionFieldString(in, "type"))}
	args = append(args, splitArgs(strings.TrimSpace(interactionFieldString(in, "settings")))...)
	rule, errMsg, err := buildAutomodRule(interactionCommunityID(in), args)
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: add automod rule", "err", err)
		notice = "❌ Could not save the rule."
	case errMsg != "":
		notice = errMsg
	default:
		existing, gerr := b.db.GetAutomodRuleByName(interactionCommunityID(in), rule.Name)
		switch {
		case gerr == nil && existing != nil:
			notice = fmt.Sprintf("❌ A rule named `%s` already exists.", rule.Name)
		case gerr != nil && !errors.Is(gerr, store.ErrNotFound):
			b.log.Warn("gui: check automod rule", "err", gerr)
			notice = "❌ Could not save the rule."
		default:
			if cerr := b.db.CreateAutomodRule(rule); cerr != nil {
				b.log.Warn("gui: add automod rule", "err", cerr)
				notice = "❌ Could not save the rule."
			} else {
				notice = fmt.Sprintf("✅ Added rule `%s`.", rule.Name)
			}
		}
	}
	embed, comps := b.guiAutomodView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleAutomodModalEdit(in *mooted.Interaction, name string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	existing, err := b.db.GetAutomodRuleByName(interactionCommunityID(in), name)
	if err != nil {
		embed, comps := b.guiAutomodView(interactionCommunityID(in), "❌ That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	args := []string{existing.Name, strings.TrimSpace(interactionFieldString(in, "type"))}
	args = append(args, splitArgs(strings.TrimSpace(interactionFieldString(in, "settings")))...)
	rule, errMsg, err := buildAutomodRule(interactionCommunityID(in), args)
	notice := ""
	switch {
	case err != nil:
		b.log.Warn("gui: edit automod rule", "err", err)
		notice = "❌ Could not save the rule."
	case errMsg != "":
		notice = errMsg
	default:
		rule.ID = existing.ID
		rule.Enabled = existing.Enabled
		rule.CreatedAt = existing.CreatedAt
		found, uerr := b.db.UpdateAutomodRule(rule)
		switch {
		case uerr != nil:
			b.log.Warn("gui: edit automod rule", "err", uerr)
			notice = "❌ Could not save the rule."
		case !found:
			embed, comps := b.guiAutomodView(interactionCommunityID(in), "❌ That rule no longer exists.")
			b.guiUpdate(in, embed, comps)
			return
		default:
			notice = fmt.Sprintf("✅ Saved rule `%s`.", existing.Name)
		}
	}
	embed, comps := b.guiAutomodRuleView(interactionCommunityID(in), existing.Name, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleCCList(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleCCPick(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	if len(in.Values) == 0 {
		embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), "")
		b.guiUpdate(in, embed, comps)
		return
	}
	id, err := strconv.ParseInt(interactionValue(in, 0), 10, 64)
	if err != nil || id < 1 {
		embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), "❌ That custom command is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiCustomCommandView(interactionCommunityID(in), id, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleCCDelete(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	notice := ""
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 1 {
		notice = "❌ That custom command is not valid."
	} else if removed, err := b.db.DeleteCustomCommand(interactionCommunityID(in), id); err != nil {
		b.log.Warn("gui: delete custom command", "err", err)
		notice = "❌ Could not delete the custom command."
	} else if removed {
		notice = fmt.Sprintf("✅ Deleted custom command `#%d`.", id)
	} else {
		notice = fmt.Sprintf("❌ Custom command `#%d` no longer exists.", id)
	}
	embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleCCToggle(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 1 {
		embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), "❌ That custom command is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	cc, err := b.db.GetCustomCommand(interactionCommunityID(in), id)
	if err != nil {
		embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), fmt.Sprintf("❌ Custom command `#%d` no longer exists.", id))
		b.guiUpdate(in, embed, comps)
		return
	}
	notice := fmt.Sprintf("✅ Custom command `#%d` disabled.", id)
	if !cc.Enabled {
		notice = fmt.Sprintf("✅ Custom command `#%d` enabled.", id)
	}
	if _, err := b.db.SetCustomCommandEnabled(interactionCommunityID(in), id, !cc.Enabled); err != nil {
		b.log.Warn("gui: toggle custom command", "err", err)
		notice = "❌ Could not change the custom command."
	}
	embed, comps := b.guiCustomCommandView(interactionCommunityID(in), id, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleCCEditForm(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 1 {
		embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), "❌ That custom command is not valid.")
		b.guiUpdate(in, embed, comps)
		return
	}
	cc, err := b.db.GetCustomCommand(interactionCommunityID(in), id)
	if err != nil {
		embed, comps := b.guiCustomCommandsView(interactionCommunityID(in), fmt.Sprintf("❌ Custom command `#%d` no longer exists.", id))
		b.guiUpdate(in, embed, comps)
		return
	}
	req := mooted.InteractionResponse{
		Type:     "modal",
		CustomID: guiCCEditModalPrefix + int64String(cc.ID),
		Title:    "Edit custom command",
		Components: []mooted.Component{
			guiModalPart("Trigger type", "How the message is matched.", guiModalRadio("type", ccTypeOptions(cc.TriggerType))),
			guiModalPart("Trigger text", "The text or pattern to match.", guiModalInputPrefilled("trigger", "hello", cc.TriggerText, 1, 500)),
			guiModalPart("Response", "Supports {{.User.Mention}}, {{.User.Username}} and {{.Channel.Name}}.", guiModalInputPrefilled("response", "Hi {{.User.Mention}}!", cc.Response, 2, 4000)),
			guiModalPart("Case sensitive", "Match capital and small letters exactly.", guiModalCheckbox("case_sensitive", cc.CaseSensitive)),
		},
	}
	if _, err := b.api.RespondToInteraction(b.ctx(), in.ID, req); err != nil {
		b.log.Warn("could not open custom command edit form", "interaction_id", in.ID, "err", err)
	}
}

func (b *Bot) guiHandleCCAdd(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	req := mooted.InteractionResponse{
		Type:     "modal",
		CustomID: guiCCModalID,
		Title:    "Add custom command",
		Components: []mooted.Component{
			guiModalPart("Trigger type", "How the message is matched.", guiModalRadio("type", ccTypeOptions(""))),
			guiModalPart("Trigger text", "The text or pattern to match.", guiModalInput("trigger", "hello", 1, 500)),
			guiModalPart("Response", "Supports {{.User.Mention}}, {{.User.Username}} and {{.Channel.Name}}.", guiModalInput("response", "Hi {{.User.Mention}}!", 2, 4000)),
			guiModalPart("Case sensitive", "Match capital and small letters exactly.", guiModalCheckbox("case_sensitive", false)),
		},
	}
	if _, err := b.api.RespondToInteraction(b.ctx(), in.ID, req); err != nil {
		b.log.Warn("could not open custom command form", "interaction_id", in.ID, "err", err)
	}
}

// ---------------------------------------------------------------------------
// Reaction role views

func (b *Bot) guiReactionRolesView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	groups, err := b.db.ListReactionRoleGroups(communityID)
	if err != nil {
		b.log.Warn("gui: list reaction role groups", "err", err)
	}
	embed := mooted.Embed{Title: "Reaction roles", Color: mooted.Ptr(guiEmbedColor)}
	desc := "Pick a role menu to view or change it. Use **Add menu** to post a new role menu."
	if notice != "" {
		desc = notice + "\n" + desc
	}
	if len(groups) == 0 {
		desc += "\n\nNo role menus yet."
	} else {
		var sb strings.Builder
		sb.WriteString("\n\n")
		limit := len(groups)
		if limit > 25 {
			limit = 25
		}
		for i := 0; i < limit; i++ {
			g := &groups[i]
			count := 0
			if opts, oerr := b.db.ListReactionRoleOptions(g.ID); oerr == nil {
				count = len(opts)
			}
			mode := "any roles"
			if g.Exclusive {
				mode = "exclusive"
			}
			fmt.Fprintf(&sb, "• `%s` in %s — %d role(s), %s\n", g.Name, mentionChannel(g.ChannelID), count, mode)
		}
		if len(groups) > limit {
			fmt.Fprintf(&sb, "… and %d more.\n", len(groups)-limit)
		}
		desc += sb.String()
	}
	embed.Description = truncate(desc, 4096)
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}
	var comps []mooted.Component
	if len(groups) > 0 {
		var selOpts []mooted.SelectOption
		for i := range groups {
			g := &groups[i]
			count := 0
			if opts, oerr := b.db.ListReactionRoleOptions(g.ID); oerr == nil {
				count = len(opts)
			}
			mode := "any roles"
			if g.Exclusive {
				mode = "exclusive"
			}
			selOpts = append(selOpts, mooted.SelectOption{
				Label:       truncate(g.Name, 100),
				Value:       int64String(g.ID),
				Description: truncate(fmt.Sprintf("%d role(s) · %s", count, mode), 100),
			})
			if len(selOpts) == 25 {
				break
			}
		}
		comps = append(comps, guiRow(guiSelect(guiPrefix+"rrpick", "Choose a role menu", selOpts)))
	}
	comps = append(comps, guiRow(guiButton("Add menu", 3, guiPrefix+"rrcreate"), guiButton("Back", 2, guiPrefix+"home")))
	return embed, comps
}

func (b *Bot) guiReactionRoleView(communityID, groupID int64, notice string) (mooted.Embed, []mooted.Component) {
	group, err := b.db.GetReactionRoleGroupByID(communityID, groupID)
	if err != nil {
		return b.guiReactionRolesView(communityID, "❌ That role menu no longer exists.")
	}
	opts, err := b.db.ListReactionRoleOptions(group.ID)
	if err != nil {
		b.log.Warn("gui: list reaction role options", "err", err)
	}
	names := b.guiRoleNames(communityID)
	embed := mooted.Embed{
		Title:  "Role menu: " + truncate(group.Name, 200),
		Color:  mooted.Ptr(guiEmbedColor),
		Footer: &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	mode := "any number of roles per member"
	if group.Exclusive {
		mode = "exclusive (one role per member)"
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n")
	}
	fmt.Fprintf(&sb, "**Channel:** %s\n**Message ID:** %d\n**Mode:** %s\n", mentionChannel(group.ChannelID), group.MessageID, mode)
	if group.Title != "" {
		fmt.Fprintf(&sb, "**Title:** %s\n", group.Title)
	}
	if group.Description != "" {
		fmt.Fprintf(&sb, "**Description:** %s\n", truncate(group.Description, 300))
	}
	if len(opts) == 0 {
		sb.WriteString("\n**Options:** none yet. Use **Add option**.")
	} else {
		sb.WriteString("\n**Options:**\n")
		for i := range opts {
			o := &opts[i]
			label := mentionRole(o.RoleID)
			if n := names[o.RoleID]; n != "" {
				label += " (" + n + ")"
			}
			fmt.Fprintf(&sb, "• %s → %s\n", o.Emoji, label)
		}
	}
	embed.Description = truncate(sb.String(), 4096)
	var comps []mooted.Component
	if len(opts) > 0 {
		var selOpts []mooted.SelectOption
		for i := range opts {
			o := &opts[i]
			label := o.Emoji + " → " + mentionRole(o.RoleID)
			if n := names[o.RoleID]; n != "" {
				label = o.Emoji + " → " + n
			}
			selOpts = append(selOpts, mooted.SelectOption{Label: truncate(label, 100), Value: int64String(o.ID)})
		}
		comps = append(comps, guiRow(guiSelect(fmt.Sprintf("%srrrmopt:%d", guiPrefix, group.ID), "Remove an option", selOpts)))
	}
	comps = append(comps,
		guiRow(guiButton("Add option", 3, fmt.Sprintf("%srradd:%d", guiPrefix, group.ID))),
		guiRow(
			guiButton("Delete menu", 4, fmt.Sprintf("%srrdel:%d", guiPrefix, group.ID)),
			guiButton("Back", 2, guiPrefix+"reactionroles"),
		),
	)
	return embed, comps
}

// ---------------------------------------------------------------------------
// Views

func (b *Bot) guiHomeView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	states, err := b.db.ListModuleStates(communityID)
	if err != nil {
		b.log.Warn("gui: load module states", "err", err)
		states = map[string]bool{}
	}
	embed := mooted.Embed{Title: "YAGPMB Control Panel", Color: mooted.Ptr(guiEmbedColor)}
	if notice != "" {
		embed.Description = notice
	}
	for _, m := range moduleDefs {
		value := "Disabled"
		if states[m.Key] {
			value = "Enabled"
		}
		embed.Fields = append(embed.Fields, mooted.EmbedField{Name: m.Label, Value: value, Inline: true})
	}
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}
	enabled := func(key string) bool { return states[key] }
	comps := []mooted.Component{
		guiRow(
			guiModuleButton("Logging", "logs", enabled("logging")),
			guiModuleButton("Autoroles", "autoroles", enabled("autoroles")),
			guiModuleButton("Reaction roles", "reactionroles", enabled("reactionroles")),
			guiModuleButton("Giveaways", "giveaways", enabled("giveaways")),
			guiModuleButton("Automod", "automod", enabled("automod")),
		),
		guiRow(
			guiModuleButton("Custom commands", "cc", enabled("customcommands")),
			guiModuleButton("Reputation", "rep", enabled("reputation")),
			guiModuleButton("Tickets", "tickets", enabled("tickets")),
			guiModuleButton("Verification", "verify", enabled("verification")),
			guiModuleButton("Voice roles", "voiceroles", enabled("voiceroles")),
		),
		guiRow(
			guiModuleButton("Leveling", "leveling", enabled("leveling")),
			guiModuleButton("Server stats", "stats", enabled("serverstats")),
			guiModuleButton("Feeds", "feeds", enabled("feeds")),
			guiModuleButton("Trivia", "trivia", enabled("trivia")),
			guiModuleButton("Reminders", "reminders", enabled("reminders")),
		),
		guiRow(
			guiModuleButton("Moderation", "modpanel", enabled("moderation")),
			guiModuleButton("Bulk roles", "bulkroles", enabled("bulkroles")),
		),
		guiRow(guiButton("Refresh", 2, guiPrefix+"home")),
	}
	return embed, comps
}

func (b *Bot) guiLogsView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	settings, err := b.db.GetSettings(communityID)
	if err != nil {
		b.log.Warn("gui: load settings", "err", err)
		settings = &store.GuildSettings{CommunityID: communityID}
	}
	embed := mooted.Embed{Title: "Logging channels", Color: mooted.Ptr(guiEmbedColor)}
	desc := "Pick a log type to change its channel."
	if notice != "" {
		desc = notice + "\n" + desc
	}
	embed.Description = desc
	var opts []mooted.SelectOption
	for _, k := range guiLogKinds {
		embed.Fields = append(embed.Fields, mooted.EmbedField{Name: k.Label, Value: guiChannelOrOff(settings.ChannelFor(k.Key)), Inline: true})
		opts = append(opts, mooted.SelectOption{Label: k.Label, Value: k.Key, Description: k.Hint})
	}
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}
	comps := []mooted.Component{
		guiRow(guiSelect(guiPrefix+"logpick", "Choose a log type to change", opts)),
		guiRow(guiButton("Back", 2, guiPrefix+"home")),
	}
	return embed, comps
}

func (b *Bot) guiLogKindView(communityID int64, kind, notice string) (mooted.Embed, []mooted.Component) {
	label, _ := guiLogKindLabel(kind)
	settings, err := b.db.GetSettings(communityID)
	if err != nil {
		b.log.Warn("gui: load settings", "err", err)
		settings = &store.GuildSettings{CommunityID: communityID}
	}
	cur := settings.ChannelFor(kind)
	embed := mooted.Embed{Title: label, Color: mooted.Ptr(guiEmbedColor)}
	if cur != 0 {
		embed.Description = "Current channel: " + mentionChannel(cur)
	} else {
		embed.Description = "Currently off."
	}
	if notice != "" {
		embed.Description = notice + "\n" + embed.Description
	}
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}
	comps := []mooted.Component{
		guiRow(guiChannelSelect(guiPrefix+"logch:"+kind, "Choose a channel for "+strings.ToLower(label))),
	}
	off := guiButton("Turn off", 4, guiPrefix+"logoff:"+kind)
	off.Disabled = cur == 0
	comps = append(comps, guiRow(off, guiButton("Back to logging", 2, guiPrefix+"logs")))
	return embed, comps
}

func (b *Bot) guiAutorolesView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	ids, err := b.db.ListAutoroles(communityID)
	if err != nil {
		b.log.Warn("gui: list autoroles", "err", err)
	}
	roles, err := b.cache.Roles(b.ctx(), communityID)
	if err != nil {
		b.log.Debug("gui: load roles", "err", err)
	}
	names := make(map[int64]string, len(roles))
	for i := range roles {
		names[roles[i].ID] = roles[i].Name
	}
	embed := mooted.Embed{Title: "Autoroles", Color: mooted.Ptr(guiEmbedColor)}
	desc := "Pick a role to add it as an autorole. Pick an autorole to remove it, or use **Clear all** to remove every autorole."
	if notice != "" {
		desc = notice + "\n" + desc
	}
	if len(ids) == 0 {
		desc += "\n\n**Current autoroles:** none"
	} else {
		var lines []string
		for _, id := range ids {
			if n := names[id]; n != "" {
				lines = append(lines, "• "+mentionRole(id)+" ("+n+")")
			} else {
				lines = append(lines, "• "+mentionRole(id))
			}
		}
		desc += "\n\n**Current autoroles:**\n" + strings.Join(lines, "\n")
	}
	embed.Description = truncate(desc, 4000)
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}

	comps := []mooted.Component{
		guiRow(guiRoleSelect(guiPrefix+"aradd", "Add an autorole")),
	}
	var remOpts []mooted.SelectOption
	for _, id := range ids {
		label := names[id]
		if label == "" {
			label = fmt.Sprintf("Role %d", id)
		}
		remOpts = append(remOpts, mooted.SelectOption{Label: truncate(label, 100), Value: int64String(id)})
		if len(remOpts) == 25 {
			break
		}
	}
	if len(remOpts) > 0 {
		comps = append(comps, guiRow(guiSelect(guiPrefix+"arremove", "Remove an autorole", remOpts)))
	}
	row := []mooted.Component{}
	if len(ids) > 0 {
		row = append(row, guiButton("Clear all", 4, guiPrefix+"arclear"))
	}
	row = append(row, guiButton("Back", 2, guiPrefix+"home"))
	comps = append(comps, guiRow(row...))
	return embed, comps
}

func (b *Bot) guiAutomodView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	rules, err := b.db.ListAutomodRules(communityID)
	if err != nil {
		b.log.Warn("gui: list automod rules", "err", err)
	}
	embed := mooted.Embed{Title: "Automod rules", Color: mooted.Ptr(guiEmbedColor)}
	desc := "Pick a rule to view, edit, turn it on or off, or delete it. Use **Add rule** to make a new one."
	if notice != "" {
		desc = notice + "\n" + desc
	}
	if len(rules) == 0 {
		desc += "\n\nNo automod rules yet."
	} else {
		var sb strings.Builder
		sb.WriteString("\n\n")
		limit := len(rules)
		if limit > 25 {
			limit = 25
		}
		for i := 0; i < limit; i++ {
			r := &rules[i]
			state := "off"
			if r.Enabled {
				state = "on"
			}
			fmt.Fprintf(&sb, "• `%s` [%s] %s → %s\n", r.Name, state, automodTriggerSummary(r), automodEffectSummary(r))
		}
		if len(rules) > limit {
			fmt.Fprintf(&sb, "… and %d more.\n", len(rules)-limit)
		}
		desc += sb.String()
	}
	embed.Description = truncate(desc, 4096)
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}
	var comps []mooted.Component
	if len(rules) > 0 {
		var opts []mooted.SelectOption
		for i := range rules {
			r := &rules[i]
			state := "off"
			if r.Enabled {
				state = "on"
			}
			opts = append(opts, mooted.SelectOption{
				Label:       truncate(r.Name, 100),
				Value:       r.Name,
				Description: truncate(state+" · "+automodTriggerSummary(r), 100),
			})
			if len(opts) == 25 {
				break
			}
		}
		comps = append(comps, guiRow(guiSelect(guiPrefix+"amrule", "Choose an automod rule", opts)))
	}
	comps = append(comps, guiRow(guiButton("Add rule", 3, guiPrefix+"amadd"), guiButton("Back", 2, guiPrefix+"home")))
	return embed, comps
}

func (b *Bot) guiAutomodRuleView(communityID int64, name, notice string) (mooted.Embed, []mooted.Component) {
	rule, err := b.db.GetAutomodRuleByName(communityID, name)
	if err != nil {
		return b.guiAutomodView(communityID, "❌ That rule no longer exists.")
	}
	state := "off"
	if rule.Enabled {
		state = "on"
	}
	embed := mooted.Embed{
		Title:  "Automod rule: " + truncate(rule.Name, 200),
		Color:  mooted.Ptr(guiEmbedColor),
		Footer: &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	desc := fmt.Sprintf("**State:** %s\n**Trigger:** %s\n**Effect:** %s", state, automodTriggerSummary(rule), automodEffectSummary(rule))
	if notice != "" {
		desc = notice + "\n" + desc
	}
	embed.Description = truncate(desc, 4000)
	toggle := guiButton("Disable", 4, guiPrefix+"amtoggle:"+rule.Name)
	if !rule.Enabled {
		toggle = guiButton("Enable", 3, guiPrefix+"amtoggle:"+rule.Name)
	}
	comps := []mooted.Component{
		guiRow(toggle, guiButton("Edit rule", 1, guiPrefix+"amedit:"+rule.Name), guiButton("Delete rule", 4, guiPrefix+"amdel:"+rule.Name), guiButton("Back", 2, guiPrefix+"automod")),
	}
	return embed, comps
}

func (b *Bot) guiCustomCommandsView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	cmds, err := b.db.ListCustomCommands(communityID)
	if err != nil {
		b.log.Warn("gui: list custom commands", "err", err)
	}
	embed := mooted.Embed{Title: "Custom commands", Color: mooted.Ptr(guiEmbedColor)}
	desc := "Pick a command to view, edit, turn it on or off, or delete it. Use **Add command** to make a new one."
	if notice != "" {
		desc = notice + "\n" + desc
	}
	if len(cmds) == 0 {
		desc += "\n\nNo custom commands yet."
	} else {
		var sb strings.Builder
		sb.WriteString("\n\n")
		limit := len(cmds)
		if limit > 25 {
			limit = 25
		}
		for i := 0; i < limit; i++ {
			cc := &cmds[i]
			flags := ""
			if cc.CaseSensitive {
				flags += ", case-sensitive"
			}
			if !cc.Enabled {
				flags += ", disabled"
			}
			fmt.Fprintf(&sb, "• `#%d` [%s%s] `%s` → %s\n", cc.ID, cc.TriggerType, flags,
				truncate(cc.TriggerText, 60), truncate(strings.ReplaceAll(cc.Response, "\n", " "), 80))
		}
		if len(cmds) > limit {
			fmt.Fprintf(&sb, "… and %d more.\n", len(cmds)-limit)
		}
		desc += sb.String()
	}
	embed.Description = truncate(desc, 4096)
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}
	var comps []mooted.Component
	if len(cmds) > 0 {
		var opts []mooted.SelectOption
		for i := range cmds {
			cc := &cmds[i]
			label := truncate(fmt.Sprintf("#%d %s", cc.ID, cc.TriggerText), 100)
			optDesc := fmt.Sprintf("%s · %s", cc.TriggerType, truncate(strings.ReplaceAll(cc.Response, "\n", " "), 70))
			opts = append(opts, mooted.SelectOption{Label: label, Value: int64String(cc.ID), Description: truncate(optDesc, 100)})
			if len(opts) == 25 {
				break
			}
		}
		comps = append(comps, guiRow(guiSelect(guiPrefix+"ccpick", "Choose a custom command", opts)))
	}
	comps = append(comps, guiRow(guiButton("Add command", 3, guiPrefix+"ccadd"), guiButton("Back", 2, guiPrefix+"home")))
	return embed, comps
}

func (b *Bot) guiCustomCommandView(communityID, id int64, notice string) (mooted.Embed, []mooted.Component) {
	cmds, err := b.db.ListCustomCommands(communityID)
	if err != nil {
		b.log.Warn("gui: list custom commands", "err", err)
		return b.guiCustomCommandsView(communityID, "❌ Could not load the custom commands.")
	}
	var cc *store.CustomCommand
	for i := range cmds {
		if cmds[i].ID == id {
			cc = &cmds[i]
			break
		}
	}
	if cc == nil {
		return b.guiCustomCommandsView(communityID, fmt.Sprintf("❌ Custom command `#%d` no longer exists.", id))
	}
	kind := "ignores case"
	if cc.CaseSensitive {
		kind = "case-sensitive"
	}
	state := "on"
	if !cc.Enabled {
		state = "off"
	}
	embed := mooted.Embed{
		Title: fmt.Sprintf("Custom command #%d", cc.ID),
		Color: mooted.Ptr(guiEmbedColor),
		Fields: []mooted.EmbedField{
			{Name: "State", Value: state},
			{Name: "Trigger", Value: truncate(fmt.Sprintf("`%s` (%s, %s)", cc.TriggerText, cc.TriggerType, kind), 1024)},
			{Name: "Response", Value: truncate(cc.Response, 1024)},
		},
		Footer: &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	if notice != "" {
		embed.Description = truncate(notice, 4000)
	}
	toggle := guiButton("Disable", 4, fmt.Sprintf("%scctoggle:%d", guiPrefix, cc.ID))
	if !cc.Enabled {
		toggle = guiButton("Enable", 3, fmt.Sprintf("%scctoggle:%d", guiPrefix, cc.ID))
	}
	comps := []mooted.Component{
		guiRow(
			toggle,
			guiButton("Edit command", 1, fmt.Sprintf("%sccedit:%d", guiPrefix, cc.ID)),
		),
		guiRow(
			guiButton("Delete command", 4, fmt.Sprintf("%sccdel:%d", guiPrefix, cc.ID)),
			guiButton("Back", 2, guiPrefix+"cc"),
		),
	}
	return embed, comps
}

// ---------------------------------------------------------------------------
// Small helpers

func guiRow(items ...mooted.Component) mooted.Component {
	return mooted.Component{Type: 1, Components: items}
}

func guiButton(label string, style int, customID string) mooted.Component {
	return mooted.Component{Type: 2, Style: style, Label: truncate(label, 80), CustomID: customID}
}

func guiSelect(customID, placeholder string, options []mooted.SelectOption) mooted.Component {
	return mooted.Component{Type: 3, CustomID: customID, Placeholder: truncate(placeholder, 150), Options: options}
}

func guiMenuSelect(typ int, customID, placeholder string, channelTypes []string) mooted.Component {
	one := 1
	return mooted.Component{
		Type:         typ,
		CustomID:     customID,
		Placeholder:  truncate(placeholder, 150),
		MinValues:    &one,
		MaxValues:    &one,
		ChannelTypes: channelTypes,
	}
}

// guiRoleSelect is a searchable role menu filled in by Mooted.
func guiRoleSelect(customID, placeholder string) mooted.Component {
	return guiMenuSelect(6, customID, placeholder, nil)
}

// guiChannelSelect is a searchable text-channel menu filled in by Mooted.
func guiChannelSelect(customID, placeholder string) mooted.Component {
	return guiMenuSelect(8, customID, placeholder, []string{"text"})
}

// guiModalPart wraps one field in a labelled modal part (type 18).
func guiModalPart(label, description string, field mooted.Component) mooted.Component {
	return mooted.Component{
		Type:        18,
		Label:       truncate(label, 45),
		Description: truncate(description, 100),
		Component:   &field,
	}
}

// guiModalInput is a short or paragraph text field for a modal.
func guiModalInput(customID, placeholder string, style, maxLength int) mooted.Component {
	return mooted.Component{
		Type:        4,
		CustomID:    customID,
		Style:       style,
		Placeholder: truncate(placeholder, 100),
		MaxLength:   intLimit(maxLength),
	}
}

// guiModalInputOptional marks a modal field as not required.
func guiModalInputOptional(c mooted.Component) mooted.Component {
	f := false
	c.Required = &f
	return c
}

// guiModalSelectOptional marks a dropdown field as optional, so the member can
// skip it. The minimum number of choices becomes zero.
func guiModalSelectOptional(c mooted.Component) mooted.Component {
	c = guiModalInputOptional(c)
	zero := 0
	c.MinValues = &zero
	return c
}

// guiModalInputPrefilled builds a text field with a starting value.
func guiModalInputPrefilled(customID, placeholder, value string, style, maxLength int) mooted.Component {
	c := guiModalInput(customID, placeholder, style, maxLength)
	c.Value = truncate(value, maxLength)
	return c
}

// guiModalRadio is a radio group field: the member picks one option.
func guiModalRadio(customID string, options []mooted.SelectOption) mooted.Component {
	return mooted.Component{Type: 21, CustomID: customID, Options: options}
}

// guiModalCheckbox is a single true/false checkbox field.
func guiModalCheckbox(customID string, value bool) mooted.Component {
	return mooted.Component{Type: 23, CustomID: customID, Default: mooted.Ptr(value)}
}

// guiModalRoleSelect is a role dropdown field filled in by Mooted.
func guiModalRoleSelect(customID, placeholder string) mooted.Component {
	return guiMenuSelect(6, customID, placeholder, nil)
}

// guiModalChannelSelect is a text-channel dropdown field filled in by Mooted.
func guiModalChannelSelect(customID, placeholder string) mooted.Component {
	return guiMenuSelect(8, customID, placeholder, []string{"text"})
}

// automodTypeOptions lists all automod triggers for a radio group.
func automodTypeOptions(current string) []mooted.SelectOption {
	types := []struct{ value, label string }{
		{"spam", "Spam — repeated messages"},
		{"links", "Links — messages with links"},
		{"invites", "Invites — invite links"},
		{"words", "Bad words — a word list"},
		{"caps", "Caps — too many capital letters"},
		{"mentions", "Mentions — many mentions"},
		{"regex", "Regex — a regular expression"},
	}
	opts := make([]mooted.SelectOption, 0, len(types))
	for _, t := range types {
		opts = append(opts, mooted.SelectOption{Label: t.label, Value: t.value, Default: t.value == current})
	}
	return opts
}

// ccTypeOptions lists all custom command match types for a radio group.
func ccTypeOptions(current string) []mooted.SelectOption {
	types := []struct{ value, label string }{
		{"command", "Command — message starts with -trigger"},
		{"startswith", "Starts with — the message begins with it"},
		{"contains", "Contains — the message includes it"},
		{"exact", "Exact — the whole message matches"},
		{"regex", "Regex — a regular expression"},
	}
	opts := make([]mooted.SelectOption, 0, len(types))
	for _, t := range types {
		opts = append(opts, mooted.SelectOption{Label: t.label, Value: t.value, Default: t.value == current})
	}
	return opts
}

// parseCCTypeInput reads the trigger type field of a custom command form.
// A suffix of -cs, _cs or " cs" makes the trigger case-sensitive.
func parseCCTypeInput(v string) (string, bool) {
	typ := strings.ToLower(strings.TrimSpace(v))
	caseSensitive := false
	if strings.HasSuffix(typ, "-cs") || strings.HasSuffix(typ, "_cs") || strings.HasSuffix(typ, " cs") {
		caseSensitive = true
		typ = strings.TrimSpace(typ[:len(typ)-3])
	}
	return typ, caseSensitive
}

func guiChannelOrOff(id int64) string {
	if id == 0 {
		return "off"
	}
	return mentionChannel(id)
}

func guiLogKindLabel(kind string) (string, bool) {
	for _, k := range guiLogKinds {
		if k.Key == kind {
			return k.Label, true
		}
	}
	return "", false
}

// guiLogPerms returns the permissions needed to change one log type.
func guiLogPerms(kind string) []string {
	if kind == "mod" {
		return []string{"manageMessages"}
	}
	return []string{"manageChannels", "manageCommunity"}
}

func guiUpperFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] = r[0] - 'a' + 'A'
	}
	return string(r)
}

func (b *Bot) guiRoleNames(communityID int64) map[int64]string {
	names := map[int64]string{}
	roles, err := b.cache.Roles(b.ctx(), communityID)
	if err != nil {
		b.log.Debug("gui: load roles", "err", err)
		return names
	}
	for i := range roles {
		names[roles[i].ID] = roles[i].Name
	}
	return names
}

func (b *Bot) guiAutoroleSummary(communityID int64) string {
	ids, err := b.db.ListAutoroles(communityID)
	if err != nil {
		b.log.Warn("gui: list autoroles", "err", err)
		return "none"
	}
	if len(ids) == 0 {
		return "none"
	}
	names := b.guiRoleNames(communityID)
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		if n := names[id]; n != "" {
			parts = append(parts, mentionRole(id)+" "+n)
		} else {
			parts = append(parts, mentionRole(id))
		}
	}
	return truncate(strings.Join(parts, ", "), 1024)
}
