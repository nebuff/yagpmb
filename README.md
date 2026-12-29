# YAGPMB

YAGPMB is a Go port of YAGPDB for Mooted. It gives a Mooted community moderation, automod, logging, autoroles, reaction roles, giveaways and simple custom commands. It stores all settings in SQLite.

All built-in commands are slash commands. Replies to slash commands are hidden and visible only to the person who ran the command. Custom commands post a reply in the channel.

## Invite the bot

Use this link to install YAGPMB in a Mooted community:

```text
https://mooted.app/developers/authorize?application_id=f387cddb975110efe07fdfbc&permissions=viewChannel%2CsendMessages%2CreadHistory%2CmanageMessages%2CmanageRoles%2CkickMembers%2CbanMembers%2CmoderateMembers%2CaddReactions
```

You need **Manage community** in the community to install the bot.

The link asks for these permissions:

- View channels
- Send messages
- Read message history
- Manage messages
- Manage roles
- Kick members
- Ban and unban members
- Time out members
- Add reactions

## Control panel

`/gui` opens a hidden control panel for every setting of the bot. It uses embeds, buttons, select menus and modal forms. Role and channel fields are searchable dropdowns, so you do not need to type role names, IDs or channel names. Custom command and automod trigger types are choice lists.

- **Logging** — shows each log type. Pick a type, then pick a channel or turn it off.
- **Autoroles** — shows current autoroles. Pick a role to add it, pick an autorole to remove it, or use **Clear all** to remove every autorole.
- **Reaction roles** — lists role menus. Pick a menu to view it, add an option, remove an option or delete it. Use **Add menu** to post a new menu.
- **Giveaways** — lists giveaways. Pick one to view it, end it, reroll a winner or delete it. Use **Start giveaway** to open a form with a prize, duration, winner count, channel and an optional required role.
- **Automod** — lists rules. Pick a rule to view, edit, turn it on or off, or delete it. Use **Add rule** to make a new rule in a form.
- **Custom commands** — lists commands. Pick a command to view, edit, turn it on or off, or delete it. Use **Add command** to open a form.
- **Refresh** — reloads the panel with current data.

The panel checks your permissions on each click. If you lack permission, the bot shows a hidden error and leaves the panel unchanged.

## Reaction roles

`/reactionrole` manages role menus. A role menu is a bot message with emojis and roles.

- `/reactionrole create name:<name> channel:<#channel> title:<title> [description:<text>] [exclusive:<true|false>]` posts a role menu.
- `/reactionrole add name:<name> emoji:<emoji> role:<@role>` adds an emoji and role pair and adds the bot's reaction.
- `/reactionrole remove name:<name> emoji:<emoji>` removes a pair.
- `/reactionrole list`, `/reactionrole show name:<name>` and `/reactionrole delete name:<name>` manage menus.

Members react with the emoji to get the role. Removing the reaction removes the role. With `exclusive` on, a member can hold only one role from that menu.

## Giveaways

`/giveaway` starts and manages giveaways. A giveaway is a bot message with an embed and an **Enter giveaway** button.

- `/giveaway create prize:<prize> duration:<time> [winners:<count>] [channel:<#channel>] [role:<@role>] [description:<text>]` posts a giveaway. `channel` defaults to the current channel. `winners` defaults to 1 and can be up to 20. Use `role` to require a role to enter.
- `/giveaway list`, `/giveaway show id:<n>`, `/giveaway end id:<n>`, `/giveaway reroll id:<n> [winners:<count>]`, `/giveaway delete id:<n>` and `/giveaway help` manage giveaways.

Members click **Enter giveaway** to join once. When the time ends, the bot picks random winner(s), updates the message and announces the winners in the channel. If no one entered, no winner is picked. `reroll` picks new winner(s) to replace old winners (1 by default).

Durations use formats like `30s`, `10m`, `2h`, `1d` and `1w`.

## Other commands

- `/ping` — shows Mooted API latency and bot uptime.
- `/userinfo [user]` — shows a member's names, ID, join date, roles and timeout.
- `/serverinfo` — shows community details.
- `/avatar [user]` — shows a member's avatar.
- `/role list|add|remove` — lists, gives or takes roles (needs Manage roles).

## License

MIT. See [LICENSE](LICENSE).
