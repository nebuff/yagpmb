package bot

import (
	"strconv"
	"strings"

	"github.com/nebuff/mooted-go"
)

// Slash command definitions and option builders for the features added on top
// of the core moderation, logging, autorole, reaction role, giveaway, automod,
// custom command and utility commands.

func init() {
	for name, build := range featureSlashBuilders {
		slashBuilders[name] = build
	}
}

func featureSlashCommands() []mooted.Command {
	return []mooted.Command{
		appCmd("clearwarnings", "Clear all warnings of a member.", "manageMessages",
			req(opt("user", "Member whose warnings to clear", "user")),
			opt("reason", "Why the warnings are cleared", "string"),
		),
		appCmd("editwarn", "Change the reason of a saved warning.", "manageMessages",
			req(limit(opt("id", "Warning number", "integer"), 1, 1000000000)),
			req(opt("reason", "New warning reason", "string")),
		),
		appCmd("topwarnings", "Show members with the most warnings.", "manageMessages",
			opt("count", "How many members to show (1-25)", "integer"),
		),
		appCmd("reason", "Set the reason of a mod log case.", "manageMessages",
			req(limit(opt("case_id", "Mod log case number", "integer"), 1, 1000000000)),
			req(opt("reason", "New case reason", "string")),
		),
		appCmd("report", "Report a message to the moderators.", "",
			req(limit(opt("message_id", "Message ID to report", "integer"), 1, 1000000000)),
			opt("reason", "Why the message is reported", "string"),
		),
		appCmd("whois", "Show a member's names, roles, warnings, notes and mod actions.", "manageMessages",
			req(opt("user", "Member to look up", "user")),
		),
		appCmd("usernames", "Show saved usernames of a member.", "manageMessages",
			req(opt("user", "Member to look up", "user")),
		),
		appCmd("nicknames", "Show saved nicknames of a member.", "manageMessages",
			req(opt("user", "Member to look up", "user")),
		),
		appCmd("timeout", "Time a member out (alias of /mute).", "moderateMembers",
			req(opt("user", "Member to time out", "user")),
			opt("duration", "Timeout length like 10m, 1h or 1d. Default is 10m.", "string"),
			opt("reason", "Why the member is muted", "string"),
		),
		appCmd("removetimeout", "Remove a member's timeout (alias of /unmute).", "moderateMembers",
			req(opt("user", "Member to unmute", "user")),
			opt("reason", "Why the timeout is removed", "string"),
		),
		appCmd("undelete", "Show or repost recently deleted messages saved by the bot.", "manageMessages",
			opt("count", "How many deleted messages (1-10)", "integer"),
			opt("channel", "Only messages from this channel", "channel"),
			opt("repost", "Repost the deleted message(s) here", "boolean"),
		),
		appCmd("remindme", "Set a reminder. Example: /remindme duration:1h text:Check the oven.", "",
			req(opt("duration", "When to remind you, like 10m, 1h or 1d", "string")),
			req(opt("text", "What to remind you about", "string")),
		),
		appCmd("reminders", "List or delete your reminders.", "",
			sub("list", "List your reminders"),
			sub("delete", "Delete one of your reminders", req(limit(opt("id", "Reminder number", "integer"), 1, 1000000000))),
		),
		appCmd("rep", "Give or take reputation points, show the leaderboard and show reputation history.", "",
			sub("give", "Give reputation points to a member",
				req(opt("user", "Member to give points to", "user")),
				opt("points", "How many points (default 1)", "integer"),
				opt("reason", "Why they get points", "string"),
			),
			sub("take", "Take reputation points from a member",
				req(opt("user", "Member to take points from", "user")),
				opt("points", "How many points (default 1)", "integer"),
				opt("reason", "Why points are taken", "string"),
			),
			sub("leaderboard", "Show the reputation leaderboard",
				opt("count", "How many members (1-25)", "integer"),
			),
			sub("log", "Show the reputation history of a member",
				req(opt("user", "Member to look up", "user")),
				opt("count", "How many entries (1-25)", "integer"),
			),
		),
		appCmd("poll", "Create a Mooted poll or end one and show the results.", "",
			sub("create", "Create a poll in this channel",
				req(opt("question", "The poll question", "string")),
				req(opt("answers", "Answers separated by |, for example Yes | No", "string")),
				choices(opt("duration", "How long the poll runs", "string"), pollDurationChoices()...),
				opt("multiple", "Allow multiple answers", "boolean"),
				opt("anonymous", "Hide who voted", "boolean"),
			),
			sub("end", "End a poll and show the results",
				req(limit(opt("message_id", "Poll message ID", "integer"), 1, 1000000000)),
				opt("channel", "Channel with the poll. Default is this channel.", "channel"),
			),
		),
		appCmd("event", "Create, edit, list and delete community events.", "manageMessages",
			sub("list", "List upcoming community events"),
			sub("create", "Plan a community event",
				req(opt("name", "Event name", "string")),
				req(opt("start", "Start time: RFC3339, 2027-01-02 18:00 UTC or a duration like 2h", "string")),
				opt("description", "Event description", "string"),
				opt("channel", "Voice channel for the event", "channel"),
				opt("location", "External location for an event outside voice", "string"),
				opt("end", "End time", "string"),
				choices(opt("frequency", "Repeat frequency", "string"),
					ch("none", "none"), ch("daily", "daily"), ch("weekly", "weekly"), ch("monthly", "monthly")),
			),
			sub("edit", "Change an event",
				req(limit(opt("event_id", "Event ID", "integer"), 1, 1000000000)),
				opt("name", "New name", "string"),
				opt("description", "New description", "string"),
				choices(opt("status", "New status", "string"),
					ch("scheduled", "scheduled"), ch("active", "active"), ch("completed", "completed"), ch("cancelled", "cancelled")),
				opt("start", "New start time", "string"),
				opt("end", "New end time, or none to clear it", "string"),
				opt("channel", "New voice channel", "channel"),
				choices(opt("frequency", "New repeat frequency", "string"),
					ch("none", "none"), ch("daily", "daily"), ch("weekly", "weekly"), ch("monthly", "monthly")),
			),
			sub("delete", "Delete an event",
				req(limit(opt("event_id", "Event ID", "integer"), 1, 1000000000)),
			),
			sub("help", "Show event help"),
		),
		appCmd("ticket", "Open, close and manage support ticket channels and the ticket panel.", "",
			sub("open", "Open a private ticket channel for yourself",
				opt("subject", "Short subject for the ticket", "string"),
			),
			sub("close", "Close and delete the ticket channel you are in"),
			sub("add", "Add a member to the ticket channel",
				req(opt("user", "Member to add", "user")),
			),
			sub("remove", "Remove a member from the ticket channel",
				req(opt("user", "Member to remove", "user")),
			),
			sub("rename", "Rename the ticket channel",
				req(opt("name", "New channel name", "string")),
			),
			sub("list", "List open tickets"),
			sub("help", "Show ticket help"),
		),
		appCmd("verify", "Give the verified role to a member by hand.", "manageRoles",
			sub("grant", "Give the verified role to a member by hand",
				req(opt("user", "Member to verify", "user")),
			),
			sub("help", "Show verification help"),
		),
		appCmd("stats", "Show server statistics.", "",
			sub("show", "Show server statistics"),
			sub("help", "Show server stats help"),
		),
		appCmd("level", "Show your level, XP, rank and the leaderboard.", "",
			sub("rank", "Show your level or another member's level",
				opt("user", "Member to look up. Default is you.", "user"),
			),
			sub("leaderboard", "Show the XP leaderboard",
				opt("count", "How many members to show (1-25)", "integer"),
			),
			sub("help", "Show leveling help"),
		),
		appCmd("bulkrole", "Assign or remove a role from many members by filter.", "manageRoles",
			sub("assign", "Give a role to matching members",
				req(opt("role", "Role to give", "role")),
				choices(opt("filter", "Which members to change. Default is all.", "string"),
					ch("all", "all"), ch("humans", "humans"), ch("bots", "bots"),
					ch("has role", "has_role"), ch("missing role", "missing_role")),
				opt("filter_role", "Role used by the has_role and missing_role filters", "role"),
				opt("reason", "Why the role is changed", "string"),
			),
			sub("remove", "Take a role from matching members",
				req(opt("role", "Role to remove", "role")),
				choices(opt("filter", "Which members to change. Default is all.", "string"),
					ch("all", "all"), ch("humans", "humans"), ch("bots", "bots"),
					ch("has role", "has_role"), ch("missing role", "missing_role")),
				opt("filter_role", "Role used by the has_role and missing_role filters", "role"),
				opt("reason", "Why the role is changed", "string"),
			),
			sub("help", "Show bulk role help"),
		),
		appCmd("trivia", "Start a trivia game in this channel and view the leaderboard.", "",
			sub("start", "Start a trivia game",
				opt("questions", "How many questions (1-50)", "integer"),
				opt("seconds", "Seconds to answer each question (10-120)", "integer"),
			),
			sub("stop", "Stop the trivia game in this channel"),
			sub("leaderboard", "Show the trivia leaderboard",
				opt("count", "How many players (1-25)", "integer"),
			),
			sub("rank", "Show one player's trivia score",
				opt("user", "Member to look up. Default is you.", "user"),
			),
			sub("reset", "Clear the trivia leaderboard"),
			sub("help", "Show trivia help"),
		),
		appCmd("eightball", "Ask the magic 8-ball a yes or no question.", "",
			req(opt("question", "Your question", "string")),
		),
		appCmd("roll", "Roll dice, like 1d6, 2d20 or 3d8.", "",
			opt("dice", "Dice to roll, for example 2d6. Default is 1d6.", "string"),
		),
		appCmd("calc", "Calculate an arithmetic expression.", "",
			req(opt("expression", "Expression like (2+3)*4 or sqrt(9)", "string")),
		),
		appCmd("customembed", "Send a custom embed from a JSON object.", "manageMessages",
			req(opt("json", "Embed JSON with title, description, color and fields", "string")),
			opt("channel", "Channel to send it in. Default is this channel.", "channel"),
		),
		appCmd("simpleembed", "Send a simple embed with a title, text and colour.", "manageMessages",
			req(opt("text", "Embed text", "string")),
			opt("title", "Embed title", "string"),
			opt("color", "Hex colour like #5865f2 or a colour name", "string"),
			opt("channel", "Channel to send it in. Default is this channel.", "channel"),
		),
		appCmd("createinvite", "Create an invite link for a channel.", "",
			opt("channel", "Channel for the invite. Default is this channel.", "channel"),
			opt("max_uses", "How many uses (0-100). 0 means unlimited.", "integer"),
			opt("expires_in", "How long it works, like 1d or never.", "string"),
		),
		appCmd("invite", "Show the bot's info and how to add it to a community.", ""),
		appCmd("listroles", "List all roles of the community.", ""),
		appCmd("roleinfo", "Show details about a role.", "",
			req(opt("role", "Role to look up", "role")),
		),
		appCmd("currenttime", "Show the current time in a timezone.", "",
			opt("timezone", "IANA timezone like Europe/London or UTC. Default is UTC.", "string"),
		),
		appCmd("setstatus", "Set the bot's status and activity text.", "manageCommunity",
			choices(req(opt("status", "Bot status", "string")),
				ch("online", "online"), ch("idle", "idle"), ch("dnd", "dnd"), ch("invisible", "invisible")),
			opt("activity", "Activity text. Leave empty to clear it.", "string"),
		),
		appCmd("cleardm", "Delete a direct message sent by the bot. Mooted has no DM list API.", "",
			opt("user", "User in the DM. Default is you.", "user"),
			opt("message_id", "DM message ID to delete", "integer"),
		),
		appCmd("viewperms", "Show a member's permissions, optionally in one channel.", "",
			opt("user", "Member to look up. Default is you.", "user"),
			opt("channel", "Channel to check overwrites for", "channel"),
		),
		appCmd("info", "Show information about the bot.", ""),
		appCmd("findserver", "Search communities the bot is installed in.", "manageCommunity",
			opt("query", "Name or ID to search for", "string"),
		),
		appCmd("topgames", "Show the most played games on Steam right now.", "",
			opt("count", "How many games (1-10). Default is 5.", "integer"),
		),
		appCmd("catfact", "Show a random cat fact.", ""),
		appCmd("dogfact", "Show a random dog fact.", ""),
		appCmd("dadjoke", "Show a random dad joke.", ""),
		appCmd("advice", "Show a random piece of advice.", ""),
		appCmd("inspire", "Show an inspiring quote.", ""),
		appCmd("roast", "Show a playful roast.", ""),
		appCmd("topic", "Show a random conversation topic.", ""),
		appCmd("throw", "Throw a random object at someone.", "",
			opt("user", "Member to throw it at. Optional.", "user"),
		),
		appCmd("wouldyourather", "Show a random Would You Rather question.", ""),
		appCmd("xkcd", "Show the latest or a chosen xkcd comic.", "",
			opt("number", "Comic number. Leave empty for the latest.", "integer"),
		),
		appCmd("forex", "Convert currency using live exchange rates.", "",
			req(opt("from", "Currency to convert from, like USD", "string")),
			req(opt("to", "Currency to convert to, like EUR", "string")),
			opt("amount", "How much to convert. Default is 1.", "number"),
		),
		appCmd("weather", "Show the current weather for a place.", "",
			req(opt("location", "City or place, like Paris", "string")),
		),
		appCmd("define", "Look up a word in a dictionary.", "",
			req(opt("word", "Word to define", "string")),
		),
		appCmd("dictionary", "Look up a word in a dictionary (alias of /define).", "",
			req(opt("word", "Word to look up", "string")),
		),
	}
}

func userBuilder(in *mooted.Interaction, option string) (string, string, string) {
	user, ok := optMention(in, option, "<@")
	if !ok {
		return "", "", "Give a member."
	}
	return user, "", ""
}

func appendOpt(args []string, in *mooted.Interaction, name string) []string {
	if v := strings.TrimSpace(optString(in, name)); v != "" {
		args = append(args, v)
	}
	return args
}

func flagStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// featureSlashBuilders maps each new slash command to its argument builder.
var featureSlashBuilders = map[string]slashArgsBuilder{
	"clearwarnings": func(in *mooted.Interaction) ([]string, string, string) {
		user, _, errMsg := userBuilder(in, "user")
		if errMsg != "" {
			return nil, "", errMsg
		}
		return appendOpt([]string{user}, in, "reason"), "", ""
	},
	"editwarn": func(in *mooted.Interaction) ([]string, string, string) {
		id, ok := optInt(in, "id")
		reason := strings.TrimSpace(optString(in, "reason"))
		if !ok || id < 1 || reason == "" {
			return nil, "", "Give the warning number and the new reason."
		}
		return []string{strconv.Itoa(id), reason}, "", ""
	},
	"topwarnings": func(in *mooted.Interaction) ([]string, string, string) {
		if n, ok := optInt(in, "count"); ok && n > 0 {
			return []string{strconv.Itoa(n)}, "", ""
		}
		return nil, "", ""
	},
	"reason": func(in *mooted.Interaction) ([]string, string, string) {
		id, ok := optInt(in, "case_id")
		reason := strings.TrimSpace(optString(in, "reason"))
		if !ok || id < 1 || reason == "" {
			return nil, "", "Give the case number and the new reason."
		}
		return []string{strconv.Itoa(id), reason}, "", ""
	},
	"report": func(in *mooted.Interaction) ([]string, string, string) {
		id, ok := optInt(in, "message_id")
		if !ok || id < 1 {
			return nil, "", "Give the message ID to report."
		}
		return appendOpt([]string{strconv.Itoa(id)}, in, "reason"), "", ""
	},
	"whois": func(in *mooted.Interaction) ([]string, string, string) {
		user, _, errMsg := userBuilder(in, "user")
		if errMsg != "" {
			return nil, "", errMsg
		}
		return []string{user}, "", ""
	},
	"usernames": func(in *mooted.Interaction) ([]string, string, string) {
		user, _, errMsg := userBuilder(in, "user")
		if errMsg != "" {
			return nil, "", errMsg
		}
		return []string{user}, "", ""
	},
	"nicknames": func(in *mooted.Interaction) ([]string, string, string) {
		user, _, errMsg := userBuilder(in, "user")
		if errMsg != "" {
			return nil, "", errMsg
		}
		return []string{user}, "", ""
	},
	"timeout": func(in *mooted.Interaction) ([]string, string, string) {
		user, _, errMsg := userBuilder(in, "user")
		if errMsg != "" {
			return nil, "", errMsg
		}
		args := []string{user}
		args = appendOpt(args, in, "duration")
		args = appendOpt(args, in, "reason")
		return args, "", ""
	},
	"removetimeout": func(in *mooted.Interaction) ([]string, string, string) {
		user, _, errMsg := userBuilder(in, "user")
		if errMsg != "" {
			return nil, "", errMsg
		}
		args := []string{user}
		args = appendOpt(args, in, "reason")
		return args, "", ""
	},
	"undelete": func(in *mooted.Interaction) ([]string, string, string) {
		count := 5
		if n, ok := optInt(in, "count"); ok && n > 0 {
			count = n
		}
		if count > 10 {
			count = 10
		}
		channel := "-"
		if ch, ok := optMention(in, "channel", "<#"); ok {
			channel = ch
		}
		return []string{strconv.Itoa(count), channel, flagStr(optBool(in, "repost"))}, "", ""
	},
	"remindme": func(in *mooted.Interaction) ([]string, string, string) {
		d := strings.TrimSpace(optString(in, "duration"))
		text := strings.TrimSpace(optString(in, "text"))
		if d == "" || text == "" {
			return nil, "", "Give a duration and the reminder text."
		}
		return []string{d, text}, "", ""
	},
	"reminders": func(in *mooted.Interaction) ([]string, string, string) {
		switch sub := interactionSubcommand(in); sub {
		case "", "list":
			return []string{"list"}, "", ""
		case "delete":
			id, ok := optInt(in, "id")
			if !ok || id < 1 {
				return nil, "", "Give the reminder number."
			}
			return []string{"delete", strconv.Itoa(id)}, "", ""
		default:
			return nil, "", "Unknown reminders subcommand."
		}
	},
	"rep": func(in *mooted.Interaction) ([]string, string, string) {
		sub := interactionSubcommand(in)
		if sub == "" {
			sub = "leaderboard"
		}
		switch sub {
		case "give", "take":
			user, _, errMsg := userBuilder(in, "user")
			if errMsg != "" {
				return nil, "", errMsg
			}
			args := []string{sub, user}
			if n, ok := optInt(in, "points"); ok && n > 0 {
				args = append(args, strconv.Itoa(n))
			}
			if r := strings.TrimSpace(optString(in, "reason")); r != "" {
				args = append(args, r)
			}
			return args, "", ""
		case "leaderboard", "top", "lb", "list":
			args := []string{"leaderboard"}
			if n, ok := optInt(in, "count"); ok && n > 0 {
				args = append(args, strconv.Itoa(n))
			}
			return args, "", ""
		case "log":
			user, _, errMsg := userBuilder(in, "user")
			if errMsg != "" {
				return nil, "", errMsg
			}
			args := []string{"log", user}
			if n, ok := optInt(in, "count"); ok && n > 0 {
				args = append(args, strconv.Itoa(n))
			}
			return args, "", ""
		default:
			return nil, "", "Unknown rep subcommand."
		}
	},
	"poll": func(in *mooted.Interaction) ([]string, string, string) {
		switch sub := interactionSubcommand(in); sub {
		case "", "create":
			q := strings.TrimSpace(optString(in, "question"))
			a := strings.TrimSpace(optString(in, "answers"))
			if q == "" || a == "" {
				return nil, "", "Give the poll question and 2 to 10 answers separated by |."
			}
			dur := strings.TrimSpace(optString(in, "duration"))
			if dur == "" {
				dur = "24"
			}
			return []string{"create", q, a, dur, flagStr(optBool(in, "multiple")), flagStr(optBool(in, "anonymous"))}, "", ""
		case "end":
			id, ok := optInt(in, "message_id")
			if !ok || id < 1 {
				return nil, "", "Give the poll message ID."
			}
			channel := "-"
			if ch, ok := optMention(in, "channel", "<#"); ok {
				channel = ch
			}
			return []string{"end", strconv.Itoa(id), channel}, "", ""
		default:
			return nil, "", "Unknown poll subcommand."
		}
	},
	"event": func(in *mooted.Interaction) ([]string, string, string) {
		sub := interactionSubcommand(in)
		if sub == "" {
			sub = "list"
		}
		optOr := func(name string) string {
			if v := strings.TrimSpace(optString(in, name)); v != "" {
				return v
			}
			return "-"
		}
		switch sub {
		case "list":
			return []string{"list"}, "", ""
		case "create":
			name := optOr("name")
			start := optOr("start")
			if name == "-" || start == "-" {
				return nil, "", "Give the event name and start time."
			}
			channel := "-"
			if ch, ok := optMention(in, "channel", "<#"); ok {
				channel = ch
			}
			return []string{"create", name, start, optOr("description"), channel, optOr("location"), optOr("end"), optOr("frequency")}, "", ""
		case "edit":
			id, ok := optInt(in, "event_id")
			if !ok || id < 1 {
				return nil, "", "Give the event ID."
			}
			channel := "-"
			if ch, ok := optMention(in, "channel", "<#"); ok {
				channel = ch
			}
			return []string{"edit", strconv.Itoa(id), optOr("name"), optOr("description"), optOr("status"), optOr("start"), optOr("end"), channel, optOr("frequency")}, "", ""
		case "delete":
			id, ok := optInt(in, "event_id")
			if !ok || id < 1 {
				return nil, "", "Give the event ID."
			}
			return []string{"delete", strconv.Itoa(id)}, "", ""
		case "help":
			return []string{"help"}, "", ""
		default:
			return nil, "", "Unknown event subcommand."
		}
	},
	"ticket": func(in *mooted.Interaction) ([]string, string, string) {
		sub := interactionSubcommand(in)
		if sub == "" {
			sub = "open"
		}
		switch sub {
		case "open":
			args := []string{"open"}
			if s := strings.TrimSpace(optString(in, "subject")); s != "" {
				args = append(args, s)
			}
			return args, "", ""
		case "close":
			return []string{"close"}, "", ""
		case "add", "remove":
			user, _, errMsg := userBuilder(in, "user")
			if errMsg != "" {
				return nil, "", errMsg
			}
			return []string{sub, user}, "", ""
		case "rename":
			name := strings.TrimSpace(optString(in, "name"))
			if name == "" {
				return nil, "", "Give the new channel name."
			}
			return []string{"rename", name}, "", ""
		case "list":
			return []string{"list"}, "", ""
		case "help":
			return []string{"help"}, "", ""
		default:
			return nil, "", "Unknown ticket subcommand."
		}
	},
	"verify": func(in *mooted.Interaction) ([]string, string, string) {
		sub := interactionSubcommand(in)
		if sub == "" {
			sub = "help"
		}
		switch sub {
		case "grant":
			user, _, errMsg := userBuilder(in, "user")
			if errMsg != "" {
				return nil, "", errMsg
			}
			return []string{"grant", user}, "", ""
		case "help":
			return []string{"help"}, "", ""
		default:
			return nil, "", "Unknown verify subcommand."
		}
	},
	"stats": func(in *mooted.Interaction) ([]string, string, string) {
		sub := interactionSubcommand(in)
		if sub == "" {
			sub = "show"
		}
		switch sub {
		case "show":
			return []string{"show"}, "", ""
		case "help":
			return []string{"help"}, "", ""
		default:
			return nil, "", "Unknown stats subcommand."
		}
	},
	"level": func(in *mooted.Interaction) ([]string, string, string) {
		sub := interactionSubcommand(in)
		if sub == "" {
			sub = "rank"
		}
		switch sub {
		case "rank":
			user := "-"
			if u, ok := optMention(in, "user", "<@"); ok {
				user = u
			}
			return []string{"rank", user}, "", ""
		case "leaderboard":
			count := "-"
			if n, ok := optInt(in, "count"); ok && n > 0 {
				count = strconv.Itoa(n)
			}
			return []string{"leaderboard", count}, "", ""
		case "help":
			return []string{"help"}, "", ""
		default:
			return nil, "", "Unknown level subcommand."
		}
	},
	"bulkrole": func(in *mooted.Interaction) ([]string, string, string) {
		sub := interactionSubcommand(in)
		if sub == "" {
			sub = "help"
		}
		if sub == "help" {
			return []string{"help"}, "", ""
		}
		if sub != "assign" && sub != "remove" {
			return nil, "", "Unknown bulkrole subcommand."
		}
		role, ok := optMention(in, "role", "<@&")
		if !ok {
			return nil, "", "Give a role to change."
		}
		filter := strings.TrimSpace(optString(in, "filter"))
		if filter == "" {
			filter = "all"
		}
		filterRole := "-"
		if fr, ok := optMention(in, "filter_role", "<@&"); ok {
			filterRole = fr
		}
		reason := strings.TrimSpace(optString(in, "reason"))
		if reason == "" {
			reason = "-"
		}
		return []string{sub, role, filter, filterRole, reason}, "", ""
	},
	"trivia": func(in *mooted.Interaction) ([]string, string, string) {
		sub := interactionSubcommand(in)
		if sub == "" {
			sub = "start"
		}
		switch sub {
		case "start":
			q := ""
			if n, ok := optInt(in, "questions"); ok && n > 0 {
				q = strconv.Itoa(n)
			}
			s := ""
			if n, ok := optInt(in, "seconds"); ok && n > 0 {
				s = strconv.Itoa(n)
			}
			return []string{"start", q, s}, "", ""
		case "stop":
			return []string{"stop"}, "", ""
		case "leaderboard":
			args := []string{"leaderboard"}
			if n, ok := optInt(in, "count"); ok && n > 0 {
				args = append(args, strconv.Itoa(n))
			}
			return args, "", ""
		case "rank":
			user := "-"
			if u, ok := optMention(in, "user", "<@"); ok {
				user = u
			}
			return []string{"rank", user}, "", ""
		case "reset":
			return []string{"reset"}, "", ""
		case "help":
			return []string{"help"}, "", ""
		default:
			return nil, "", "Unknown trivia subcommand."
		}
	},
	"eightball": func(in *mooted.Interaction) ([]string, string, string) {
		q := strings.TrimSpace(optString(in, "question"))
		if q == "" {
			return nil, "", "Ask a question."
		}
		return []string{q}, "", ""
	},
	"roll": func(in *mooted.Interaction) ([]string, string, string) {
		if d := strings.TrimSpace(optString(in, "dice")); d != "" {
			return []string{d}, "", ""
		}
		return nil, "", ""
	},
	"calc": func(in *mooted.Interaction) ([]string, string, string) {
		expr := strings.TrimSpace(optString(in, "expression"))
		if expr == "" {
			return nil, "", "Give an expression to calculate."
		}
		return []string{expr}, "", ""
	},
	"customembed": func(in *mooted.Interaction) ([]string, string, string) {
		raw := strings.TrimSpace(optString(in, "json"))
		if raw == "" {
			return nil, "", "Give the embed JSON."
		}
		channel := "-"
		if ch, ok := optMention(in, "channel", "<#"); ok {
			channel = ch
		}
		return []string{"customembed", raw, channel}, "", ""
	},
	"simpleembed": func(in *mooted.Interaction) ([]string, string, string) {
		text := strings.TrimSpace(optString(in, "text"))
		if text == "" {
			return nil, "", "Give the embed text."
		}
		title := strings.TrimSpace(optString(in, "title"))
		if title == "" {
			title = "-"
		}
		color := strings.TrimSpace(optString(in, "color"))
		if color == "" {
			color = "-"
		}
		channel := "-"
		if ch, ok := optMention(in, "channel", "<#"); ok {
			channel = ch
		}
		return []string{"simpleembed", text, title, color, channel}, "", ""
	},
	"createinvite": func(in *mooted.Interaction) ([]string, string, string) {
		channel := "-"
		if ch, ok := optMention(in, "channel", "<#"); ok {
			channel = ch
		}
		maxUses := "-"
		if n, ok := optInt(in, "max_uses"); ok {
			if n < 0 || n > 100 {
				return nil, "", "max_uses must be a number from 0 to 100."
			}
			maxUses = strconv.Itoa(n)
		}
		expires := strings.TrimSpace(optString(in, "expires_in"))
		if expires == "" {
			expires = "-"
		}
		return []string{"createinvite", channel, maxUses, expires}, "", ""
	},
	"invite": func(in *mooted.Interaction) ([]string, string, string) {
		return nil, "", ""
	},
	"listroles": func(in *mooted.Interaction) ([]string, string, string) {
		return nil, "", ""
	},
	"roleinfo": func(in *mooted.Interaction) ([]string, string, string) {
		role, ok := optMention(in, "role", "<@&")
		if !ok {
			return nil, "", "Give a role."
		}
		return []string{role}, "", ""
	},
	"currenttime": func(in *mooted.Interaction) ([]string, string, string) {
		if tz := strings.TrimSpace(optString(in, "timezone")); tz != "" {
			return []string{tz}, "", ""
		}
		return nil, "", ""
	},
	"setstatus": func(in *mooted.Interaction) ([]string, string, string) {
		status := strings.ToLower(strings.TrimSpace(optString(in, "status")))
		if status == "" {
			return nil, "", "Give a status: online, idle, dnd or invisible."
		}
		activity := strings.TrimSpace(optString(in, "activity"))
		if activity == "" {
			activity = "-"
		}
		return []string{status, activity}, "", ""
	},
	"cleardm": func(in *mooted.Interaction) ([]string, string, string) {
		user := "-"
		if u, ok := optMention(in, "user", "<@"); ok {
			user = u
		}
		msg := "-"
		if n, ok := optInt(in, "message_id"); ok && n > 0 {
			msg = strconv.Itoa(n)
		}
		return []string{"cleardm", user, msg}, "", ""
	},
	"viewperms": func(in *mooted.Interaction) ([]string, string, string) {
		user := "-"
		if u, ok := optMention(in, "user", "<@"); ok {
			user = u
		}
		channel := "-"
		if ch, ok := optMention(in, "channel", "<#"); ok {
			channel = ch
		}
		return []string{"viewperms", user, channel}, "", ""
	},
	"info": func(in *mooted.Interaction) ([]string, string, string) {
		return nil, "", ""
	},
	"findserver": func(in *mooted.Interaction) ([]string, string, string) {
		if q := strings.TrimSpace(optString(in, "query")); q != "" {
			return []string{q}, "", ""
		}
		return nil, "", ""
	},
	"topgames": func(in *mooted.Interaction) ([]string, string, string) {
		if n, ok := optInt(in, "count"); ok && n > 0 {
			return []string{strconv.Itoa(n)}, "", ""
		}
		return nil, "", ""
	},
	"catfact":        emptyBuilder,
	"dogfact":        emptyBuilder,
	"dadjoke":        emptyBuilder,
	"advice":         emptyBuilder,
	"inspire":        emptyBuilder,
	"roast":          emptyBuilder,
	"topic":          emptyBuilder,
	"wouldyourather": emptyBuilder,
	"throw": func(in *mooted.Interaction) ([]string, string, string) {
		if u, ok := optMention(in, "user", "<@"); ok {
			return []string{u}, "", ""
		}
		return nil, "", ""
	},
	"xkcd": func(in *mooted.Interaction) ([]string, string, string) {
		if n, ok := optInt(in, "number"); ok && n > 0 {
			return []string{strconv.Itoa(n)}, "", ""
		}
		return nil, "", ""
	},
	"forex": func(in *mooted.Interaction) ([]string, string, string) {
		from := strings.TrimSpace(optString(in, "from"))
		to := strings.TrimSpace(optString(in, "to"))
		if from == "" || to == "" {
			return nil, "", "Give the currency codes to convert from and to."
		}
		amount := strings.TrimSpace(optString(in, "amount"))
		if amount == "" {
			amount = "-"
		}
		return []string{"forex", from, to, amount}, "", ""
	},
	"weather": func(in *mooted.Interaction) ([]string, string, string) {
		loc := strings.TrimSpace(optString(in, "location"))
		if loc == "" {
			return nil, "", "Give a place to look up."
		}
		return []string{loc}, "", ""
	},
	"define": func(in *mooted.Interaction) ([]string, string, string) {
		word := strings.TrimSpace(optString(in, "word"))
		if word == "" {
			return nil, "", "Give a word to define."
		}
		return []string{word}, "", ""
	},
	"dictionary": func(in *mooted.Interaction) ([]string, string, string) {
		word := strings.TrimSpace(optString(in, "word"))
		if word == "" {
			return nil, "", "Give a word to look up."
		}
		return []string{word}, "", ""
	},
}

func emptyBuilder(in *mooted.Interaction) ([]string, string, string) {
	return nil, "", ""
}
