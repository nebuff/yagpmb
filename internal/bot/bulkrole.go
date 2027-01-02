package bot

import (
	"fmt"
	"strings"

	"github.com/nebuff/mooted-go"
)

const guiBulkModalID = "gui:bulkmodal"

func (b *Bot) registerBulkRole() {
	b.addCommand(&Command{
		Name:        "bulkrole",
		Category:    "Roles",
		Description: "Assigns or removes a role from many members by filter.",
		Permissions: []string{"manageRoles", "manageCommunity"},
		Run:         (*Bot).cmdBulkRole,
	})
}

func bulkRoleHelp() string {
	return "**Bulk roles**\n" +
		"`/bulkrole assign role:<@role> [filter:all|humans|bots|has_role|missing_role] [filter_role:<@role>] [reason:<text>]`\n" +
		"`/bulkrole remove role:<@role> [filter:...] [filter_role:<@role>] [reason:<text>]`\n" +
		"Filters: `all` everyone, `humans` members only, `bots` bots only, `has_role` members with the filter role, `missing_role` members without the filter role.\n" +
		"You can also use the Bulk roles panel in `/gui`."
}

func normalizeBulkFilter(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "-", "all", "everyone", "*":
		return "all"
	case "human", "humans", "members", "nonbots", "non-bots":
		return "humans"
	case "bot", "bots":
		return "bots"
	case "has_role", "hasrole", "has-role", "with_role", "with-role":
		return "has_role"
	case "missing_role", "missingrole", "missing-role", "without_role", "without-role", "no_role", "no-role":
		return "missing_role"
	}
	return ""
}

func normalizeBulkOperation(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "assign", "add", "give", "+":
		return "assign"
	case "remove", "take", "del", "delete", "rm", "-":
		return "remove"
	}
	return ""
}

type bulkRoleResult struct {
	Processed int
	Changed   int
	Failed    int
	Truncated bool
}

func containsRoleID(ids []int64, roleID int64) bool {
	for _, id := range ids {
		if id == roleID {
			return true
		}
	}
	return false
}

func (b *Bot) runBulkRole(communityID, roleID int64, operation, filter string, filterRoleID int64, reason string, actorID int64) (bulkRoleResult, error) {
	var res bulkRoleResult
	if operation == "" {
		return res, fmt.Errorf("operation must be assign or remove")
	}
	if filter == "" {
		filter = "all"
	}
	if (filter == "has_role" || filter == "missing_role") && filterRoleID == 0 {
		return res, fmt.Errorf("give a filter role for the %s filter", filter)
	}
	after := int64(0)
	for pageNum := 0; pageNum < 200; pageNum++ {
		opts := &mooted.ListMembersOptions{Limit: 100}
		if after > 0 {
			opts.After = after
		}
		page, err := b.api.ListMembers(b.ctx(), communityID, opts)
		if err != nil {
			return res, err
		}
		if page == nil || len(page.Members) == 0 {
			break
		}
		for i := range page.Members {
			m := &page.Members[i]
			res.Processed++
			switch filter {
			case "humans":
				if m.IsBot() {
					continue
				}
			case "bots":
				if !m.IsBot() {
					continue
				}
			case "has_role":
				if !containsRoleID(m.RoleIDs, filterRoleID) {
					continue
				}
			case "missing_role":
				if containsRoleID(m.RoleIDs, filterRoleID) {
					continue
				}
			}
			has := containsRoleID(m.RoleIDs, roleID)
			if operation == "assign" && has {
				continue
			}
			if operation == "remove" && !has {
				continue
			}
			var rerr error
			if operation == "assign" {
				rerr = b.api.AddMemberRole(b.ctx(), communityID, m.User.ID, roleID)
			} else {
				rerr = b.api.RemoveMemberRole(b.ctx(), communityID, m.User.ID, roleID)
			}
			if rerr != nil {
				res.Failed++
				b.log.Debug("bulkrole member update failed", "community_id", communityID, "user_id", m.User.ID, "role_id", roleID, "operation", operation, "err", rerr)
				continue
			}
			res.Changed++
		}
		if page.Next == nil || *page.Next <= after {
			break
		}
		after = *page.Next
		if pageNum == 199 {
			res.Truncated = true
		}
	}
	if reason != "" {
		b.log.Info("bulkrole operation", "community_id", communityID, "actor_id", actorID, "role_id", roleID, "operation", operation, "filter", filter, "filter_role_id", filterRoleID, "changed", res.Changed, "failed", res.Failed)
		b.logModAction(communityID, "role"+operation, actorID, "", roleID, "", reason, 0)
	}
	return res, nil
}

func bulkRoleSummary(roleID int64, operation, filter string, res bulkRoleResult) string {
	verb := "gave"
	if operation == "remove" {
		verb = "removed"
	}
	filterNote := filter
	if filterNote == "" {
		filterNote = "all"
	}
	s := fmt.Sprintf("✅ Bulk role %s: %s %s (%s filter) · checked %d · changed %d · failed %d.",
		operation, verb, mentionRole(roleID), filterNote, res.Processed, res.Changed, res.Failed)
	if res.Truncated {
		s += "\n⚠ Stopped at the 200 page safety limit. Run it again to continue with the rest."
	}
	return s
}

func (b *Bot) cmdBulkRole(c *CmdCtx) error {
	sub := "help"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "help", "":
		b.reply(c, bulkRoleHelp())
		return nil
	case "assign", "add", "give", "+", "remove", "take", "del", "delete", "rm", "-":
	default:
		b.reply(c, "❌ Unknown bulkrole subcommand.\n\n"+bulkRoleHelp())
		return nil
	}
	operation := normalizeBulkOperation(sub)
	if len(c.Args) < 2 {
		b.reply(c, "Usage: `"+slashSubUsage("bulkrole", operation)+"`")
		return nil
	}
	role, err := b.resolveRole(c.CommunityID, []string{c.Args[1]})
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	if err := b.checkAssignableRole(c.CommunityID, role); err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	get := func(i int) string {
		if i < len(c.Args) {
			return strings.TrimSpace(c.Args[i])
		}
		return ""
	}
	filter := "all"
	if v := get(2); v != "" {
		filter = normalizeBulkFilter(v)
		if filter == "" {
			b.reply(c, "❌ Unknown filter. Use all, humans, bots, has_role or missing_role.")
			return nil
		}
	}
	filterRoleID := int64(0)
	if v := get(3); v != "" && v != "-" && v != "none" {
		fr, ferr := b.resolveRole(c.CommunityID, []string{v})
		if ferr != nil {
			b.reply(c, "❌ Filter role: "+ferr.Error())
			return nil
		}
		filterRoleID = fr.ID
	}
	if (filter == "has_role" || filter == "missing_role") && filterRoleID == 0 {
		b.reply(c, "❌ The has_role and missing_role filters need a filter role.")
		return nil
	}
	reason := get(4)
	if reason == "-" {
		reason = ""
	}
	res, err := b.runBulkRole(c.CommunityID, role.ID, operation, filter, filterRoleID, reason, c.Author.ID)
	if err != nil {
		b.replyAPIError(c, err)
		return nil
	}
	b.reply(c, bulkRoleSummary(role.ID, operation, filter, res))
	return nil
}

// ---------------------------------------------------------------------------
// /gui bulk role panel

func (b *Bot) guiHandleBulkRoles(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	embed, comps := b.guiBulkRolesView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiHandleBulkForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	opOptions := []mooted.SelectOption{
		{Label: "Assign — give the role", Value: "assign", Default: true},
		{Label: "Remove — take the role away", Value: "remove"},
	}
	filterOptions := []mooted.SelectOption{
		{Label: "All members", Value: "all", Default: true},
		{Label: "Humans only", Value: "humans"},
		{Label: "Bots only", Value: "bots"},
		{Label: "Members with a role", Value: "has_role"},
		{Label: "Members without a role", Value: "missing_role"},
	}
	b.guiOpenModal(in, guiBulkModalID, "Bulk role",
		guiModalPart("Target role", "The role to give or remove.", guiModalRoleSelect("role", "Choose a role")),
		guiModalPart("Operation", "Give the role or take it away.", guiModalRadio("operation", opOptions)),
		guiModalPart("Filter", "Which members to change.", guiModalRadio("filter", filterOptions)),
		guiModalPart("Filter role", "Only used by the with/without role filters (optional).", guiModalSelectOptional(guiModalRoleSelect("filter_role", "Choose a filter role (optional)"))),
		guiModalPart("Reason", "Optional note saved in the mod log.", guiModalInputOptional(guiModalInput("reason", "Role cleanup", 1, 200))),
	)
}

func (b *Bot) guiHandleBulkModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	roleID, ok := interactionFieldID(in, "role")
	if !ok || roleID < 1 {
		embed, comps := b.guiBulkRolesView(communityID, "❌ Choose a target role.")
		b.guiUpdate(in, embed, comps)
		return
	}
	roles, _ := b.cache.Roles(b.ctx(), communityID)
	var role *mooted.Role
	for i := range roles {
		if roles[i].ID == roleID {
			role = &roles[i]
			break
		}
	}
	if role == nil {
		embed, comps := b.guiBulkRolesView(communityID, "❌ That role was not found.")
		b.guiUpdate(in, embed, comps)
		return
	}
	if err := b.checkAssignableRole(communityID, role); err != nil {
		embed, comps := b.guiBulkRolesView(communityID, "❌ "+guiUpperFirst(err.Error())+".")
		b.guiUpdate(in, embed, comps)
		return
	}
	operation := normalizeBulkOperation(interactionFieldString(in, "operation"))
	if operation == "" {
		operation = "assign"
	}
	filter := normalizeBulkFilter(interactionFieldString(in, "filter"))
	if filter == "" {
		filter = "all"
	}
	filterRoleID, _ := interactionFieldID(in, "filter_role")
	if (filter == "has_role" || filter == "missing_role") && filterRoleID == 0 {
		embed, comps := b.guiBulkRolesView(communityID, "❌ Choose a filter role for the with/without role filter.")
		b.guiUpdate(in, embed, comps)
		return
	}
	reason := truncate(strings.TrimSpace(interactionFieldString(in, "reason")), 200)
	res, err := b.runBulkRole(communityID, roleID, operation, filter, filterRoleID, reason, interactionUserID(in))
	notice := ""
	if err != nil {
		b.log.Warn("gui: bulk role", "err", err)
		notice = "❌ Bulk role failed: " + truncate(apiErrorText(err), 200)
	} else {
		notice = bulkRoleSummary(roleID, operation, filter, res)
	}
	embed, comps := b.guiBulkRolesView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiBulkRolesView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n\n")
	}
	sb.WriteString("Assign or remove one role from many members at once.\n\n")
	sb.WriteString("Use **Run bulk role** to pick a role, an operation and a filter. You can filter all members, humans, bots, or members with or without another role.\n\n")
	sb.WriteString("The bot changes each matching member and reports how many changed. Large communities can take some time. Only roles the bot can manage are allowed.")
	embed := mooted.Embed{
		Title:       "Bulk roles",
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	comps := []mooted.Component{guiRow(
		guiButton("Run bulk role", 3, guiPrefix+"bulkform"),
		guiButton("Back", 2, guiPrefix+"home"),
	)}
	return embed, comps
}
