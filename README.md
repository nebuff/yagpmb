# YAGPMB

YAGPMB is a Go port of YAGPDB for Mooted. It gives a Mooted community moderation, automod, logging, autoroles and simple custom commands. It stores all settings in SQLite.

All built-in commands are slash commands. Replies to slash commands are hidden and visible only to the person who ran the command. Custom commands post a reply in the channel.

## Invite the bot

Use this link to install YAGPMB in a Mooted community:

```text
https://mooted.app/developers/authorize?application_id=b7afe07061d954d45bdeb475&permissions=viewChannel%2CsendMessages%2CreadHistory%2CmanageMessages%2CmanageRoles%2CkickMembers%2CbanMembers%2CmoderateMembers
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

To change the permissions or make a new link, open the [Mooted Developer Portal](https://mooted.app/developers/applications), open your application and go to the **Installation** page.

The bot's highest role must be above each role it gives or removes. The same rule applies to members the bot kicks, bans or times out.

## Control panel

`/gui` opens a hidden control panel. It uses embeds, buttons, select menus and a modal form.

- **Logging** — shows each log type. Pick a type, then pick a channel or turn it off.
- **Autoroles** — shows current autoroles. Pick a role to add it, or pick an autorole to remove it.
- **Automod** — lists rules. Pick a rule to view it, turn it on or off, or delete it. Add new rules with `/automod add`.
- **Custom commands** — lists commands. Pick a command to view or delete it, or use **Add command** to open a form. You can also remove a command with `/cc remove`.
- **Refresh** — reloads the panel with current data.

The panel checks your permissions on each click. If you lack permission, the bot shows a hidden error and leaves the panel unchanged.

## License

MIT. See [LICENSE](LICENSE).
