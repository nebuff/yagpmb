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

## Control panel

`/gui` opens a hidden control panel for every setting of the bot. It uses embeds, buttons, select menus and modal forms.

- **Logging** — shows each log type. Pick a type, then pick a channel or turn it off.
- **Autoroles** — shows current autoroles. Pick a role to add it, pick an autorole to remove it, or use **Clear all** to remove every autorole.
- **Automod** — lists rules. Pick a rule to view, edit, turn it on or off, or delete it. Use **Add rule** to make a new rule in a form.
- **Custom commands** — lists commands. Pick a command to view, edit, turn it on or off, or delete it. Use **Add command** to open a form.
- **Refresh** — reloads the panel with current data.

The panel checks your permissions on each click. If you lack permission, the bot shows a hidden error and leaves the panel unchanged.

## License

MIT. See [LICENSE](LICENSE).
