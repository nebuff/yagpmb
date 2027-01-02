package bot

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nebuff/mooted-go"
)

func (b *Bot) registerAutorole() {
	b.addCommand(&Command{
		Name: "autorole", Category: "Autorole",
		Description: "Shows or changes roles that are given automatically when someone joins. Example: /autorole add role:@Member.",
		Permissions: []string{"manageRoles", "manageCommunity"},
		Run:         (*Bot).cmdAutorole,
	})
}

// assignAutoroles gives the configured join roles to a new member, skipping roles they already have.
func (b *Bot) assignAutoroles(communityID, userID int64, currentRoles []int64) {
	if !b.moduleActive(communityID, "autoroles") {
		return
	}
	roleIDs, err := b.db.ListAutoroles(communityID)
	if err != nil {
		b.log.Warn("could not read autoroles", "community_id", communityID, "err", err)
		return
	}
	if len(roleIDs) == 0 {
		return
	}
	have := make(map[int64]bool, len(currentRoles))
	for _, r := range currentRoles {
		have[r] = true
	}
	for _, roleID := range roleIDs {
		if have[roleID] {
			continue
		}
		if err := b.api.AddMemberRole(b.ctx(), communityID, userID, roleID); err != nil {
			b.log.Warn("could not give autorole", "community_id", communityID, "user_id", userID, "role_id", roleID, "err", err)
			continue
		}
		b.log.Info("gave autorole", "community_id", communityID, "user_id", userID, "role_id", roleID)
	}
}

func (b *Bot) resolveRole(communityID int64, args []string) (*mooted.Role, error) {
	if len(args) == 0 {
		return nil, errors.New("give a role mention, role ID or role name")
	}
	roles, err := b.cache.Roles(b.ctx(), communityID)
	if err != nil {
		return nil, err
	}
	if idStr, ok := parseRoleArg(args[0]); ok {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		for i := range roles {
			if roles[i].ID == id {
				return &roles[i], nil
			}
		}
		return nil, fmt.Errorf("role <@&%d> not found in this community", id)
	}
	name := strings.TrimPrefix(strings.TrimSpace(strings.Join(args, " ")), "@")
	for i := range roles {
		if strings.EqualFold(roles[i].Name, name) {
			return &roles[i], nil
		}
	}
	return nil, fmt.Errorf("role %q not found (use a role mention like <@&123>, its ID or its name)", name)
}

func (b *Bot) checkAutoroleAllowed(communityID int64, role *mooted.Role) error {
	if role == nil {
		return errors.New("role not found")
	}
	if strings.EqualFold(role.Name, "@everyone") {
		return errors.New("cannot use @everyone as an autorole")
	}
	if c, err := b.cache.Community(b.ctx(), communityID); err == nil && c.EveryoneRoleID == role.ID {
		return errors.New("cannot use @everyone as an autorole")
	}
	return nil
}

func (b *Bot) cmdAutorole(c *CmdCtx) error {
	sub := "list"
	if len(c.Args) > 0 {
		sub = strings.ToLower(c.Args[0])
	}
	switch sub {
	case "list":
		return b.listAutoroles(c)
	case "add", "set":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("autorole", "add")+"`")
			return nil
		}
		return b.addAutorole(c, c.Args[1:])
	case "remove", "del", "delete", "rm":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("autorole", "remove")+"`")
			return nil
		}
		role, err := b.resolveRole(c.CommunityID, c.Args[1:])
		if err != nil {
			b.reply(c, "❌ "+err.Error())
			return nil
		}
		removed, err := b.db.RemoveAutorole(c.CommunityID, role.ID)
		if err != nil {
			return err
		}
		if !removed {
			b.reply(c, fmt.Sprintf("%s was not an autorole.", mentionRole(role.ID)))
			return nil
		}
		b.reply(c, fmt.Sprintf("Removed autorole %s (%s).", mentionRole(role.ID), role.Name))
		return nil
	case "clear", "reset", "off":
		n, err := b.db.ClearAutoroles(c.CommunityID)
		if err != nil {
			return err
		}
		b.reply(c, fmt.Sprintf("Removed %d autorole(s).", n))
		return nil
	case "help":
		b.reply(c, b.autoroleUsage())
		return nil
	default:
		if len(c.Args) > 0 {
			if role, err := b.resolveRole(c.CommunityID, c.Args); err == nil {
				return b.addAutoroleResolved(c, role)
			}
		}
		b.reply(c, b.autoroleUsage())
		return nil
	}
}

func (b *Bot) autoroleUsage() string {
	return "**Autorole**\n`/autorole list` — shows join roles\n`/autorole add role:<role>` — adds a join role\n`/autorole remove role:<role>` — removes one\n`/autorole clear` — removes all"
}

func (b *Bot) listAutoroles(c *CmdCtx) error {
	ids, err := b.db.ListAutoroles(c.CommunityID)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		b.reply(c, "No autoroles configured. Add one with `/autorole add role:<role>`.")
		return nil
	}
	roles, _ := b.cache.Roles(b.ctx(), c.CommunityID)
	names := make(map[int64]string, len(roles))
	for _, r := range roles {
		names[r.ID] = r.Name
	}
	var sb strings.Builder
	sb.WriteString("**Autoroles on join**\n")
	for _, id := range ids {
		if name := names[id]; name != "" {
			fmt.Fprintf(&sb, "• %s (%s)\n", mentionRole(id), name)
		} else {
			fmt.Fprintf(&sb, "• %s\n", mentionRole(id))
		}
	}
	b.reply(c, sb.String())
	return nil
}

func (b *Bot) addAutorole(c *CmdCtx, args []string) error {
	role, err := b.resolveRole(c.CommunityID, args)
	if err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	return b.addAutoroleResolved(c, role)
}

func (b *Bot) addAutoroleResolved(c *CmdCtx, role *mooted.Role) error {
	if err := b.checkAutoroleAllowed(c.CommunityID, role); err != nil {
		b.reply(c, "❌ "+err.Error())
		return nil
	}
	added, err := b.db.AddAutorole(c.CommunityID, role.ID, nowUnix())
	if err != nil {
		return err
	}
	if !added {
		b.reply(c, fmt.Sprintf("%s (%s) is already an autorole.", mentionRole(role.ID), role.Name))
		return nil
	}
	b.reply(c, fmt.Sprintf("Added autorole %s (%s). New members will get it when they join.", mentionRole(role.ID), role.Name))
	return nil
}
