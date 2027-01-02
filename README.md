# YAGPMB

YAGPMB is a Go port of YAGPDB for Mooted. It gives a Mooted community moderation, automod, logging, autoroles, reaction roles, giveaways, custom commands, reminders, reputation, polls, community events, tickets, verification, voice roles, leveling, server stats, feeds, trivia, bulk roles and a set of fun and utility commands. It stores all settings in SQLite.

**All feature modules are disabled by default.** When the bot first joins a community, it sends a direct message to the community owner with quick setup instructions. Open `/gui`, enable the modules you need and start using commands.

All built-in commands are slash commands. Replies to slash commands are hidden and visible only to the person who ran the command. Custom commands post a reply in the channel.

## Invite the bot

Use this link to install YAGPMB in a Mooted community:

```text
https://mooted.app/developers/authorize?application_id=f387cddb975110efe07fdfbc&permissions=viewChannel%2CsendMessages%2CreadHistory%2CmanageMessages%2CmanageChannels%2CmanageRoles%2CkickMembers%2CbanMembers%2CmoderateMembers%2CaddReactions
```

You need **Manage community** in the community to install the bot.

The link asks for these permissions:

- View channels
- Send messages
- Read message history
- Manage messages
- Manage channels (ticket channels, counter channel names)
- Manage roles
- Kick members
- Ban and unban members
- Time out members
- Add reactions

## Control panel

`/gui` opens a hidden control panel for every setting of the bot. It uses embeds, buttons, select menus and modal forms. Role and channel fields are searchable dropdowns. Each panel checks your permissions on every click and shows a hidden error when you lack permission.

Every module is color coded:

- **Red** means the module is disabled. Home buttons are red, the panel embed is red, and the home panel shows Disabled.
- **Green** means the module is enabled. Home buttons are green, the panel embed is green, and the home panel shows Enabled.
- Every menu uses the same rows. The last row holds the main action or delete button (optional), then **Back** (or **Refresh** on the home panel), then **Enable module** or **Disable module** on module panels. Editing controls go in the rows above. Press the module button on the last row to change the module state. Colors show the state; module panels do not add status text.
- Commands and automatic behavior of a disabled module do not run until you turn the module on.

- **Logging** — shows each log type: mod, join, leave, name change, message, channel, role, voice and ban logs. Pick a type, then pick a channel or turn it off.
- **Autoroles** — shows current autoroles. Pick a role to add it, pick an autorole to remove it, or use **Clear all**.
- **Reaction roles** — lists role menus. Pick one to view it, add/remove an option or delete it. Use **Add menu** to post a new menu.
- **Giveaways** — lists giveaways. Pick one to view, end, reroll or delete it. Use **Start giveaway** to open a form with prize, duration, winners, channel and optional required role.
- **Automod** — lists rules and has **Create rule**. **Create rule** asks only for a rule name. The new rule starts disabled and opens its rule panel right away. Each rule has an on/off button and three sections: **Content** (custom words with `*` wildcards, allowed words, mention limit and Insults, Sexual content, Profanity, Spam content and Mention spam categories), **Response** (block message, alert channel or direct message, time out and custom blocked message) and **Exemptions** (roles and channels; admins and members with Manage Server are always exempt). In **Content**, pick a category from the menu to view and edit its regex patterns. Built-in categories start with regex patterns you can change or remove, and you can add, rename or delete your own categories. Pick a rule to open it, turn it on/off, edit a section or delete it.
- **Custom commands** — lists commands. Pick one to view, edit, turn on/off or delete it. Use **Add command** to open a form. Trigger types: command, startswith, contains, exact and regex.
- **Reputation** — shows points name, cooldown, max points per give and admin role. Use **Edit settings** to change them. Reputation has no separate on/off setting; the module toggle at the bottom controls it.
- **Tickets** — shows staff role, category, log channel, panel and open tickets. Use **Edit settings** to change them and **Post panel here** to post the Open ticket button.
- **Verification** — shows the verified role and panel. Use **Edit setup** to pick a role and post the Verify button, or **Turn off** to disable it.
- **Voice roles** — lists voice channel and role rules. Use **Add rule** to pick a voice channel and role, or pick a rule to remove it.
- **Leveling** — shows leveling settings and top members. Use **Edit settings** to change announcements, announce channel, cooldown and XP range, **Reset leaderboard**, or the module toggle.
- **Server stats** — shows member and message counts and counter channels. Use **Add counter** to pick a channel, kind and name template, **Refresh now**, or pick a counter to remove it.
- **Feeds** — lists RSS, Atom and YouTube feeds. Use **Add feed**, **Check now**, or pick a feed to remove it.
- **Trivia** — shows the top players. Use **Reset leaderboard** to clear scores.
- **Reminders** — lists upcoming reminders. Pick a reminder to delete it.
- **Moderation** — shows the mod log channel, members with the most warnings and recent mod actions.
- **Bulk roles** — use **Run bulk role** to pick a role, assign/remove operation and filter (all, humans, bots, with role, without role).
- **Refresh** — reloads the panel with current data.

## Modules

These modules can be enabled and disabled in `/gui`:

Logging, Autoroles, Reaction roles, Giveaways, Automod, Custom commands, Reputation, Tickets, Verification, Voice roles, Leveling, Server stats, Feeds, Trivia, Reminders, Moderation and Bulk roles.

All modules start **disabled**. Their commands explain that the module is disabled and tell you to open `/gui`. Their events and background tasks also stop while the module is off. For example, leveling gives no XP, automod does not check messages, tickets and giveaways do not respond, and logs are not posted until the module is enabled.

The core commands `/gui`, `/help`, `/ping` and the fun and utility commands always work.

## Moderation

- `/ban <user> [duration] [delete_days] [reason]` — bans a member. Add a duration (10, 1h, 7d, 2w) for a timed ban; `delete_days` removes days of messages (0-7).
- `/unban <user> [reason]` — lifts a ban or cancels a pending timed unban.
- `/kick <user> [reason]` — kicks a member.
- `/mute <user> [duration] [reason]` and `/timeout <user> [duration] [reason]` — time out a member. Default 10m, maximum 28 days.
- `/unmute <user> [reason]` and `/removetimeout <user> [reason]` — remove a timeout.
- `/warn <user> <reason>`, `/warnings <user>`, `/delwarn <id> [reason]`, `/clearwarnings <user> [reason]`, `/editwarn <id> <reason>`, `/topwarnings [count]` — manage saved warnings.
- `/note <user> <text>`, `/notes <user>`, `/delnote <id> [reason]` — private moderator notes.
- `/clean <count> [user] [regex] [ignore_case] [invert] [max_age] [min_age] [keep_pinned] [only_bots] [only_attachments]` — deletes up to 100 recent messages with filters.
- `/modlog [user]` — show recent mod actions or a member's mod actions. Set the mod log channel in `/gui` under Logging.
- `/reason <case_id> <reason>` — change the reason of a mod log case.
- `/report <message_id> [reason]` — report a message to the moderators.
- `/whois <user>`, `/usernames <user>`, `/nicknames <user>` — member history, names, roles, warnings, notes and mod actions.
- `/undelete [count] [channel] [repost]` — show or repost recently deleted messages saved by the bot.

## Logging

Set log channels in `/gui` under **Logging** for joins, leaves, name changes, messages, mod actions, channels, roles, voice and bans.

## Autoroles, reaction roles and giveaways

- Autoroles and reaction role menus are configured in `/gui` under **Autoroles** and **Reaction roles**. For reaction roles, members react to get a role; removing the reaction removes it. Exclusive menus allow only one role.
- `/giveaway create|list|show|end|reroll|delete|help` — button giveaways with winners, optional required role and reroll. Durations use `30s`, `10m`, `2h`, `1d`, `1w`.

## Automod

Manage all AutoMod rules in `/gui` under **Automod**. Pick a rule to open its editor, turn it on or off, or delete it. **Create rule** asks only for a rule name. The new rule starts disabled and opens its panel, where you can set the content, response and exemptions. Each content category shows its regex patterns when opened. Edit the patterns, reset a built-in category to its defaults, or add and delete custom categories.

Each rule has three sections:

- **Content** — turn content categories on or off: Insults, Sexual content, Profanity, Spam content (repeated text, links, invites and scam patterns) and Mention spam. Set custom words and phrases (one per line; use `*` at the start or end for partial matching), allowed words and phrases, and the mention limit. **Edit words and limit** changes the rule name, words, allowed words and limit.
- **Response** — turn **Block message** on or off, pick an alert channel or send the alert as a direct message to the member, pick a time out duration (from 1 minute to 28 days) and set a custom blocked message sent by DM.
- **Exemptions** — pick roles and channels that never trigger the rule. Admins and members with Manage Server are always exempt.

A rule triggers once when any selected check matches. Older single-trigger rules still work and switch to the multi-rule editor when you edit them.

## Custom commands

Manage custom commands in `/gui` under **Custom commands**. Use **Add command** to make an automatic reply with template variables such as `{{.User.Mention}}`, `{{.User.Username}}`, `{{.Channel.Name}}` and `{{.CmdArgs}}`. Trigger types are command (message starts with `-trigger`), startswith, contains, exact and regex. Case-sensitive variants are available. Responses support Go text templates with helper functions.

## Reminders and reputation

- `/remindme <duration> <text>` sets a reminder. `/reminders list|delete` lists and removes your reminders.
- `/rep give|take|leaderboard|log` gives or takes reputation points and shows the leaderboard and history. Change points name, cooldown, max points per give and admin role in `/gui` under **Reputation**. Reputation has no separate on/off setting; use the module toggle at the bottom of the panel.

## Polls and community events

- `/poll create <question> <answers> [duration] [multiple] [anonymous]` creates a Mooted poll. Answers are separated by `|`. `/poll end <message_id> [channel]` ends a poll and shows results.
- `/event list|create|edit|delete|help` manages Mooted community events with start/end times, description, voice channel or location and repeat frequency.

## Tickets and verification

- Set ticket staff role, category, log channel and panel in `/gui` under **Tickets**.
- `/ticket open [subject]`, `/ticket close`, `/ticket add|remove <user>`, `/ticket rename <name>`, `/ticket list`, `/ticket help` manage ticket channels.
- Tickets are private channels for the member, staff role and bot. Closing a ticket announces it and deletes the channel.
- Set up verification in `/gui` under **Verification** to pick the role and post the **Verify** button that gives the role. `/verify grant <user>` gives the role by hand and `/verify help` shows help.

## Leveling

`/level` commands:

- `/level rank [user]` — shows level, XP, progress to the next level, rank and counted messages.
- `/level leaderboard [count]` — shows the top members (default 10, maximum 25).
- `/level help` — shows leveling help.

Members gain 15 to 25 XP per message by default, with a 60 second cooldown. Level 1 needs 100 total XP, level 2 needs 400, level 3 needs 900, and so on. The bot announces level ups in the same channel by default. Managers can change the cooldown, minimum XP, maximum XP, announce channel and announcements in the **Leveling** panel in `/gui`, clear the leaderboard with **Reset leaderboard**, or turn the whole module on or off.

## Voice roles, server stats and bulk roles

- Configure voice role rules in `/gui` under **Voice roles**. The bot gives roles while members are in a voice channel and removes them when they leave.
- `/stats show|help` shows server statistics. Configure live counter channels in `/gui` under **Server stats**.
- `/bulkrole assign|remove role:<role> [filter] [filter_role] [reason]` gives or removes a role from many members. Filters: `all`, `humans`, `bots`, `has_role`, `missing_role`. Large runs stop at a 200-page safety limit and can be run again.
- `/bulkrole assign|remove role:<role> [filter] [filter_role] [reason]` gives or removes a role from many members. Filters: `all`, `humans`, `bots`, `has_role`, `missing_role`. Large runs stop at a 200-page safety limit and can be run again.

## Feeds and trivia

- Configure feeds in `/gui` under **Feeds** to announce new RSS, Atom and YouTube items in a channel. YouTube accepts a channel ID (`UC...`) or feed URL. Feeds are checked every 5 minutes.
- `/trivia start|stop|leaderboard|rank|reset|help` starts a quiz in the channel. Members answer in chat; scores, correct answers and streaks are saved.

## Fun and utility commands

- `/eightball <question>`, `/roll [dice]`, `/calc <expression>`, `/customembed <json> [channel]`, `/simpleembed <text> [title] [color] [channel]`
- `/createinvite [channel] [max_uses] [expires_in]`, `/invite`, `/listroles`, `/roleinfo <role>`, `/role <list|add|remove>`
- `/currenttime [timezone]`, `/setstatus <status> [activity]`, `/cleardm [user] [message_id]`, `/viewperms [user] [channel]`
- `/info`, `/ping`, `/userinfo [user]`, `/serverinfo`, `/avatar [user]`, `/findserver [query]`, `/topgames [count]`
- `/catfact`, `/dogfact`, `/dadjoke`, `/advice`, `/inspire`, `/roast`, `/topic`, `/throw [user]`, `/wouldyourather`, `/xkcd [number]`, `/forex <from> <to> [amount]`, `/weather <location>`, `/define <word>`, `/dictionary <word>`
- `/help [command]` and `/gui` show command help and the control panel.

## Mooted API limits and differences

Some YAGPDB features depend on Discord or YAGPDB's own web services and cannot be fully ported with the Mooted API:

- **Voice audio**: soundboard, streaming and voice audio playback are not supported because the Mooted API has no voice audio endpoints. Voice role assignments and voice join/leave logging do work.
- **Direct messages**: Mooted has no API to list DMs. `/cleardm` deletes a DM when you give the user and message ID.
- **Web dashboard and operator tools**: YAGPDB's web admin panel, quick setup wizard and operator/diagnostic commands (shards, memory stats, cache/state debug, top servers/events, analytics counters) are not part of this bot. `/gui` is the control panel.
- **Custom commands**: templates support common variables and functions, not the full YAGPDB scripting environment. Trigger types are command, startswith, contains, exact and regex.
- **Other services**: Twitch live notifications, Reddit-specific integrations, anti-phishing/safe-browsing lookups and Cards Against Humanity are not included. RSS/Atom feeds cover normal feed sources.
- **Bulk roles** run one member at a time through the API and stop at the page safety limit.

## License

MIT. See [LICENSE](LICENSE).
