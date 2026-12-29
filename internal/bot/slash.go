package bot

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"yagpmb/internal/mooted"
)

// This file registers the Mooted slash commands (/ban, /help, ...) and turns
// INTERACTION_CREATE events into the same command handlers the text commands use.

// ---------------------------------------------------------------------------
// Slash command definitions (sent to PUT /applications/@me/commands)

func intLimit(n int) *int { return &n }

func opt(name, description, typ string) mooted.CommandOption {
	return mooted.CommandOption{Name: name, Description: description, Type: typ}
}

func req(o mooted.CommandOption) mooted.CommandOption {
	o.Required = true
	return o
}

func limit(o mooted.CommandOption, min, max int) mooted.CommandOption {
	o.MinValue = intLimit(min)
	o.MaxValue = intLimit(max)
	return o
}

func choices(o mooted.CommandOption, cs ...mooted.CommandChoice) mooted.CommandOption {
	o.Choices = cs
	return o
}

func ch(name string, value any) mooted.CommandChoice {
	return mooted.CommandChoice{Name: name, Value: value}
}

func sub(name, description string, options ...mooted.CommandOption) mooted.CommandOption {
	return mooted.CommandOption{Name: name, Description: description, Type: "subcommand", Options: options}
}

func appCmd(name, description, permission string, options ...mooted.CommandOption) mooted.ApplicationCommand {
	return mooted.ApplicationCommand{
		Name:        name,
		Description: description,
		Permission:  permission,
		Contexts:    []int{0},
		Options:     options,
	}
}

// slashCommands is the full slash command list. Each name matches a text command.
func slashCommands() []mooted.ApplicationCommand {
	return []mooted.ApplicationCommand{
		appCmd("help", "List all commands or show help for one command.", "",
			opt("command", "Command name to show help for", "string"),
		),
		appCmd("gui", "Open the control panel to view and change server settings.", ""),
		appCmd("ban", "Ban a member, with an optional duration and message cleanup.", "banMembers",
			req(opt("user", "Member to ban", "user")),
			opt("duration", "Ban length like 10, 1h, 7d or 2w. Leave empty for a permanent ban.", "string"),
			limit(opt("delete_days", "Also delete this many days of their messages (0-7)", "integer"), 0, 7),
			opt("reason", "Why the member is banned", "string"),
		),
		appCmd("unban", "Unban a user so they can join again.", "banMembers",
			req(opt("user", "User mention, ID or public ID to unban", "user")),
			opt("reason", "Why the ban is lifted", "string"),
		),
		appCmd("kick", "Kick a member from the community.", "kickMembers",
			req(opt("user", "Member to kick", "user")),
			opt("reason", "Why the member is kicked", "string"),
		),
		appCmd("mute", "Time a member out so they cannot send messages. Maximum is 28 days.", "moderateMembers",
			req(opt("user", "Member to time out", "user")),
			opt("duration", "Timeout length like 10m, 1h or 1d. Default is 10m.", "string"),
			opt("reason", "Why the member is muted", "string"),
		),
		appCmd("unmute", "Remove a member's timeout.", "moderateMembers",
			req(opt("user", "Member to unmute", "user")),
			opt("reason", "Why the timeout is removed", "string"),
		),
		appCmd("warn", "Warn a member and save the warning.", "manageMessages",
			req(opt("user", "Member to warn", "user")),
			req(opt("reason", "Why the member is warned", "string")),
		),
		appCmd("warnings", "List a member's saved warnings.", "manageMessages",
			req(opt("user", "Member to look up", "user")),
		),
		appCmd("delwarn", "Delete a saved warning by its number.", "manageMessages",
			req(limit(opt("id", "Warning number", "integer"), 1, 1000000000)),
			opt("reason", "Why the warning is removed", "string"),
		),
		appCmd("note", "Add a private note about a member.", "manageMessages",
			req(opt("user", "Member to add a note about", "user")),
			req(opt("text", "Note text", "string")),
		),
		appCmd("notes", "List the notes about a member.", "manageMessages",
			req(opt("user", "Member to look up", "user")),
		),
		appCmd("delnote", "Delete a saved note by its number.", "manageMessages",
			req(limit(opt("id", "Note number", "integer"), 1, 1000000000)),
			opt("reason", "Why the note is removed", "string"),
		),
		appCmd("clean", "Delete recent messages, with optional filters.", "manageMessages",
			req(limit(opt("count", "How many messages to delete (1-100)", "integer"), 1, 100)),
			opt("user", "Only delete messages from this member", "user"),
			opt("regex", "Only delete messages that match this regex", "string"),
			opt("ignore_case", "Ignore case in the regex", "boolean"),
			opt("invert", "Delete messages that do NOT match the regex", "boolean"),
			opt("max_age", "Only messages newer than this, like 1h or 30m", "string"),
			opt("min_age", "Only messages older than this, like 10m", "string"),
			opt("keep_pinned", "Keep pinned messages", "boolean"),
			opt("only_bots", "Only delete messages from bots", "boolean"),
			opt("only_attachments", "Only delete messages with attachments", "boolean"),
		),
		appCmd("modlog", "Show or set the mod log channel, or show a member's mod actions.", "manageMessages",
			opt("channel", "Channel for mod log embeds", "channel"),
			opt("user", "Member whose mod actions to show", "user"),
			opt("off", "Turn the mod log channel off", "boolean"),
		),
		appCmd("logs", "Show logging channels or set one for joins, leaves, names, messages or mods.", "",
			choices(opt("type", "Which log to set. Leave empty to see all settings.", "string"),
				ch("join logs", "join"), ch("leave logs", "leave"), ch("name change logs", "names"),
				ch("message logs", "messages"), ch("mod log", "mod"), ch("all", "all")),
			opt("channel", "Channel for these logs", "channel"),
			opt("off", "Turn this log type off", "boolean"),
		),
		appCmd("autorole", "Show or change the roles given automatically when someone joins.", "",
			sub("list", "Show roles given on join"),
			sub("add", "Give a role when someone joins", req(opt("role", "Role to give on join", "role"))),
			sub("remove", "Stop giving a role on join", req(opt("role", "Role to stop giving on join", "role"))),
			sub("clear", "Remove all join roles"),
		),
		appCmd("automod", "Manage auto moderation rules for spam, links, invites, words, caps and mentions.", "",
			sub("list", "List automod rules"),
			sub("show", "Show one automod rule", req(opt("name", "Rule name", "string"))),
			sub("add", "Add an automod rule",
				req(opt("name", "Rule name", "string")),
				req(choices(opt("type", "What to check", "string"),
					ch("spam", "spam"), ch("links", "links"), ch("invites", "invites"),
					ch("words", "words"), ch("caps", "caps"), ch("mentions", "mentions"))),
				opt("settings", "key=value options, like words=foo,bar threshold=2 action=mute duration=10m", "string"),
			),
			sub("remove", "Remove an automod rule", req(opt("name", "Rule name", "string"))),
			sub("enable", "Turn an automod rule on", req(opt("name", "Rule name", "string"))),
			sub("disable", "Turn an automod rule off", req(opt("name", "Rule name", "string"))),
			sub("help", "Show the automod add options"),
		),
		appCmd("cc", "Manage custom commands with automatic replies.", "",
			sub("add", "Add a custom command",
				req(choices(opt("type", "How the trigger matches", "string"),
					ch("startswith", "startswith"), ch("contains", "contains"),
					ch("exact (whole message)", "exact"), ch("regex", "regex"),
					ch("startswith (case-sensitive)", "startswith_cs"),
					ch("contains (case-sensitive)", "contains_cs"),
					ch("exact (case-sensitive)", "exact_cs"),
					ch("regex (case-sensitive)", "regex_cs"))),
				req(opt("trigger", "Text to match", "string")),
				req(opt("response", "Reply text; supports variables like {{.User.Mention}}", "string")),
			),
			sub("list", "List custom commands"),
			sub("remove", "Remove a custom command", req(limit(opt("id", "Custom command ID", "integer"), 1, 1000000000))),
			sub("help", "Show custom command help and variables"),
		),
		appCmd("reactionrole", "Manage reaction role menus: react with an emoji to get a role.", "manageRoles",
			sub("list", "List reaction role menus"),
			sub("show", "Show one reaction role menu", req(opt("name", "Menu name", "string"))),
			sub("create", "Post a new reaction role menu",
				req(opt("name", "Menu name", "string")),
				req(opt("channel", "Channel for the menu message", "channel")),
				req(opt("title", "Embed title", "string")),
				opt("description", "Text above the role list", "string"),
				opt("exclusive", "Only one role from this menu at a time", "boolean"),
			),
			sub("add", "Add an emoji and role to a menu",
				req(opt("name", "Menu name", "string")),
				req(opt("emoji", "Emoji members react with", "string")),
				req(opt("role", "Role to give", "role")),
			),
			sub("remove", "Remove an emoji option from a menu",
				req(opt("name", "Menu name", "string")),
				req(opt("emoji", "Emoji to remove", "string")),
			),
			sub("delete", "Delete a reaction role menu and its message", req(opt("name", "Menu name", "string"))),
			sub("help", "Show reaction role help"),
		),
		appCmd("giveaway", "Start and manage giveaways with an Enter button and random winners.", "manageMessages",
			sub("list", "List giveaways"),
			sub("show", "Show one giveaway", req(limit(opt("id", "Giveaway number", "integer"), 1, 1000000000))),
			sub("create", "Start a giveaway",
				req(opt("prize", "What the winner gets", "string")),
				req(opt("duration", "How long it runs: 10m, 2h, 1d or 1w", "string")),
				limit(opt("winners", "How many winners (1-20). Default is 1.", "integer"), 1, 20),
				opt("channel", "Channel to post it in. Default is this channel.", "channel"),
				opt("role", "Role members need to enter. Optional.", "role"),
				opt("description", "Extra text for the giveaway embed. Optional.", "string"),
			),
			sub("end", "End a giveaway now and pick winners", req(limit(opt("id", "Giveaway number", "integer"), 1, 1000000000))),
			sub("reroll", "Pick new winner(s) to replace old winners",
				req(limit(opt("id", "Giveaway number", "integer"), 1, 1000000000)),
				limit(opt("winners", "How many new winners (1-20). Default is 1.", "integer"), 1, 20),
			),
			sub("delete", "Delete a giveaway and its message", req(limit(opt("id", "Giveaway number", "integer"), 1, 1000000000))),
			sub("help", "Show giveaway help"),
		),
		appCmd("ping", "Show the bot's API latency and uptime.", ""),
		appCmd("userinfo", "Show information about a member.", "",
			opt("user", "Member to look up. Default is you.", "user"),
		),
		appCmd("serverinfo", "Show information about this community.", ""),
		appCmd("avatar", "Show a member's avatar.", "",
			opt("user", "Member whose avatar to show. Default is you.", "user"),
		),
		appCmd("role", "Give, take or list roles of a member.", "manageRoles",
			sub("list", "List a member's roles", opt("user", "Member to look up. Default is you.", "user")),
			sub("add", "Give a role to a member",
				req(opt("user", "Member to give the role to", "user")),
				req(opt("role", "Role to give", "role")),
			),
			sub("remove", "Take a role from a member",
				req(opt("user", "Member to take the role from", "user")),
				req(opt("role", "Role to take", "role")),
			),
		),
	}
}

// ---------------------------------------------------------------------------
// Reading interaction options

func lookupOption(opts map[string]json.RawMessage, name string) (json.RawMessage, bool) {
	if opts == nil {
		return nil, false
	}
	raw, ok := opts[name]
	if !ok {
		return nil, false
	}
	if t := strings.TrimSpace(string(raw)); t == "" || t == "null" {
		return nil, false
	}
	return raw, true
}

// optRaw returns the raw value of one option. As a fallback it also looks inside
// a nested object named after the subcommand.
func optRaw(in *mooted.Interaction, name string) (json.RawMessage, bool) {
	if in == nil {
		return nil, false
	}
	if raw, ok := lookupOption(in.Options, name); ok {
		return raw, true
	}
	if sub := interactionSubcommand(in); sub != "" {
		if raw, ok := lookupOption(in.Options, sub); ok {
			var nested map[string]json.RawMessage
			if json.Unmarshal(raw, &nested) == nil {
				return lookupOption(nested, name)
			}
		}
	}
	return nil, false
}

// rawText turns a JSON string, number or boolean into text.
func rawText(raw json.RawMessage) (string, bool) {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return "", false
	}
	if t[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", false
		}
		return s, true
	}
	return t, true
}

func optString(in *mooted.Interaction, name string) string {
	raw, ok := optRaw(in, name)
	if !ok {
		return ""
	}
	s, _ := rawText(raw)
	return s
}

func optInt(in *mooted.Interaction, name string) (int, bool) {
	raw, ok := optRaw(in, name)
	if !ok {
		return 0, false
	}
	s, ok := rawText(raw)
	if !ok {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return int(f), true
}

func optBool(in *mooted.Interaction, name string) bool {
	raw, ok := optRaw(in, name)
	if !ok {
		return false
	}
	s, ok := rawText(raw)
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1", "yes", "on":
		return true
	}
	return false
}

// optMention turns a user, role or channel option value into a mention such as
// <@123>. open is "<@", "<@&" or "<#". Non-numeric values pass through unchanged.
func optMention(in *mooted.Interaction, name, open string) (string, bool) {
	raw, ok := optRaw(in, name)
	if !ok {
		return "", false
	}
	v, ok := rawText(raw)
	if !ok {
		return "", false
	}
	v = strings.TrimSpace(v)
	if v == "" {
		return "", false
	}
	if strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">") {
		return v, true
	}
	if isDigits(v) {
		return open + v + ">", true
	}
	return v, true
}

// interactionSubcommand returns the subcommand name from subcommand or commandPath.
func interactionSubcommand(in *mooted.Interaction) string {
	if in == nil {
		return ""
	}
	if s := strings.ToLower(strings.TrimSpace(in.Subcommand)); s != "" {
		return s
	}
	if n := len(in.CommandPath); n >= 2 {
		return strings.ToLower(strings.TrimSpace(in.CommandPath[n-1]))
	}
	return ""
}

// ---------------------------------------------------------------------------
// Interaction -> text command arguments

type slashArgsBuilder func(in *mooted.Interaction) (args []string, rest string, errMsg string)

// slashBuilders maps a slash command name to the function that turns its typed
// options into the argument list the text command handlers already accept.
var slashBuilders = map[string]slashArgsBuilder{
	"help": func(in *mooted.Interaction) ([]string, string, string) {
		v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(optString(in, "command")), "/"))
		if v == "" {
			return nil, "", ""
		}
		return []string{v}, "", ""
	},
	"ban": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a member to ban."
		}
		args := []string{user}
		if d := strings.TrimSpace(optString(in, "duration")); d != "" {
			args = append(args, d)
		}
		if n, ok := optInt(in, "delete_days"); ok && n != 0 {
			if n < 0 || n > 7 {
				return nil, "", "delete_days must be a number from 0 to 7."
			}
			args = append(args, "-ddays", strconv.Itoa(n))
		}
		if r := strings.TrimSpace(optString(in, "reason")); r != "" {
			args = append(args, r)
		}
		return args, "", ""
	},
	"unban": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a user to unban."
		}
		args := []string{user}
		if r := strings.TrimSpace(optString(in, "reason")); r != "" {
			args = append(args, r)
		}
		return args, "", ""
	},
	"kick": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a member to kick."
		}
		args := []string{user}
		if r := strings.TrimSpace(optString(in, "reason")); r != "" {
			args = append(args, r)
		}
		return args, "", ""
	},
	"mute": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a member to time out."
		}
		args := []string{user}
		if d := strings.TrimSpace(optString(in, "duration")); d != "" {
			args = append(args, d)
		}
		if r := strings.TrimSpace(optString(in, "reason")); r != "" {
			args = append(args, r)
		}
		return args, "", ""
	},
	"unmute": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a member to unmute."
		}
		args := []string{user}
		if r := strings.TrimSpace(optString(in, "reason")); r != "" {
			args = append(args, r)
		}
		return args, "", ""
	},
	"warn": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a member to warn."
		}
		reason := strings.TrimSpace(optString(in, "reason"))
		if reason == "" {
			return nil, "", "Give a reason for the warning."
		}
		return []string{user, reason}, "", ""
	},
	"warnings": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a member to look up."
		}
		return []string{user}, "", ""
	},
	"delwarn": func(in *mooted.Interaction) ([]string, string, string) {
		id, ok := optInt(in, "id")
		if !ok || id < 1 {
			return nil, "", "Give the warning number."
		}
		args := []string{strconv.Itoa(id)}
		if r := strings.TrimSpace(optString(in, "reason")); r != "" {
			args = append(args, r)
		}
		return args, "", ""
	},
	"note": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a member to add a note about."
		}
		text := strings.TrimSpace(optString(in, "text"))
		if text == "" {
			return nil, "", "Give the note text."
		}
		return []string{user, text}, "", ""
	},
	"notes": func(in *mooted.Interaction) ([]string, string, string) {
		user, ok := optMention(in, "user", "<@")
		if !ok {
			return nil, "", "Give a member to look up."
		}
		return []string{user}, "", ""
	},
	"delnote": func(in *mooted.Interaction) ([]string, string, string) {
		id, ok := optInt(in, "id")
		if !ok || id < 1 {
			return nil, "", "Give the note number."
		}
		args := []string{strconv.Itoa(id)}
		if r := strings.TrimSpace(optString(in, "reason")); r != "" {
			args = append(args, r)
		}
		return args, "", ""
	},
	"clean": func(in *mooted.Interaction) ([]string, string, string) {
		count, ok := optInt(in, "count")
		if !ok || count < 1 || count > 100 {
			return nil, "", "count must be a number from 1 to 100."
		}
		args := []string{strconv.Itoa(count)}
		if user, ok := optMention(in, "user", "<@"); ok {
			args = append(args, user)
		}
		if v := strings.TrimSpace(optString(in, "regex")); v != "" {
			args = append(args, "-r", v)
		}
		if optBool(in, "ignore_case") {
			args = append(args, "-i")
		}
		if optBool(in, "invert") {
			args = append(args, "-im")
		}
		if v := strings.TrimSpace(optString(in, "max_age")); v != "" {
			args = append(args, "-ma", v)
		}
		if v := strings.TrimSpace(optString(in, "min_age")); v != "" {
			args = append(args, "-minage", v)
		}
		if optBool(in, "keep_pinned") {
			args = append(args, "-nopin")
		}
		if optBool(in, "only_bots") {
			args = append(args, "-bots")
		}
		if optBool(in, "only_attachments") {
			args = append(args, "-a")
		}
		return args, "", ""
	},
	"modlog": func(in *mooted.Interaction) ([]string, string, string) {
		if optBool(in, "off") {
			return []string{"off"}, "", ""
		}
		if ch, ok := optMention(in, "channel", "<#"); ok {
			return []string{ch}, "", ""
		}
		if user, ok := optMention(in, "user", "<@"); ok {
			return []string{user}, "", ""
		}
		return nil, "", ""
	},
	"logs": func(in *mooted.Interaction) ([]string, string, string) {
		typ := strings.ToLower(strings.TrimSpace(optString(in, "type")))
		if typ == "" {
			return nil, "", ""
		}
		args := []string{typ}
		if optBool(in, "off") {
			return append(args, "off"), "", ""
		}
		if ch, ok := optMention(in, "channel", "<#"); ok {
			return append(args, ch), "", ""
		}
		return args, "", ""
	},
	"autorole": func(in *mooted.Interaction) ([]string, string, string) {
		switch sub := interactionSubcommand(in); sub {
		case "", "list":
			return []string{"list"}, "", ""
		case "add", "remove":
			role, ok := optMention(in, "role", "<@&")
			if !ok {
				return nil, "", "Choose a role."
			}
			return []string{sub, role}, "", ""
		case "clear":
			return []string{"clear"}, "", ""
		default:
			return nil, "", "Unknown autorole subcommand."
		}
	},
	"automod": func(in *mooted.Interaction) ([]string, string, string) {
		switch sub := interactionSubcommand(in); sub {
		case "", "list":
			return []string{"list"}, "", ""
		case "help":
			return []string{"help"}, "", ""
		case "show", "remove", "enable", "disable":
			name := strings.TrimSpace(optString(in, "name"))
			if name == "" {
				return nil, "", "Give the rule name."
			}
			return []string{sub, name}, "", ""
		case "add":
			name := strings.TrimSpace(optString(in, "name"))
			typ := strings.TrimSpace(optString(in, "type"))
			if name == "" || typ == "" {
				return nil, "", "Give a rule name and a type."
			}
			args := []string{"add", name, typ}
			if settings := strings.TrimSpace(optString(in, "settings")); settings != "" {
				args = append(args, splitArgs(settings)...)
			}
			return args, "", ""
		default:
			return nil, "", "Unknown automod subcommand."
		}
	},
	"gui": func(in *mooted.Interaction) ([]string, string, string) {
		return nil, "", ""
	},
	"cc": func(in *mooted.Interaction) ([]string, string, string) {
		switch sub := interactionSubcommand(in); sub {
		case "", "help":
			return []string{"help"}, "", ""
		case "list":
			return []string{"list"}, "", ""
		case "remove":
			id, ok := optInt(in, "id")
			if !ok || id < 1 {
				return nil, "", "Give the custom command ID."
			}
			return []string{"remove", strconv.Itoa(id)}, "", ""
		case "add":
			typ := strings.ToLower(strings.TrimSpace(optString(in, "type")))
			trigger := strings.TrimSpace(optString(in, "trigger"))
			response := strings.TrimSpace(optString(in, "response"))
			if typ == "" || trigger == "" || response == "" {
				return nil, "", "Give a trigger type, a trigger and a response."
			}
			caseSensitive := false
			if strings.HasSuffix(typ, "_cs") {
				caseSensitive = true
				typ = strings.TrimSuffix(typ, "_cs")
			}
			switch typ {
			case "startswith", "contains", "exact", "regex":
			default:
				return nil, "", "Trigger type must be startswith, contains, exact or regex."
			}
			var spec strings.Builder
			spec.WriteString("add ")
			if caseSensitive {
				spec.WriteString("-cs ")
			}
			spec.WriteString(typ + " " + trigger + " | " + response)
			rest := spec.String()
			return splitArgs(rest), rest, ""
		default:
			return nil, "", "Unknown cc subcommand."
		}
	},
	"reactionrole": func(in *mooted.Interaction) ([]string, string, string) {
		switch sub := interactionSubcommand(in); sub {
		case "", "list":
			return []string{"list"}, "", ""
		case "help":
			return []string{"help"}, "", ""
		case "show", "delete":
			name := strings.TrimSpace(optString(in, "name"))
			if name == "" {
				return nil, "", "Give the menu name."
			}
			return []string{sub, name}, "", ""
		case "create":
			name := strings.TrimSpace(optString(in, "name"))
			channel, ok := optMention(in, "channel", "<#")
			title := strings.TrimSpace(optString(in, "title"))
			if name == "" || !ok || title == "" {
				return nil, "", "Give a menu name, a channel and a title."
			}
			desc := strings.TrimSpace(optString(in, "description"))
			exclusive := "off"
			if optBool(in, "exclusive") {
				exclusive = "on"
			}
			return []string{"create", name, channel, title, desc, exclusive}, "", ""
		case "add":
			name := strings.TrimSpace(optString(in, "name"))
			emoji := strings.TrimSpace(optString(in, "emoji"))
			role, ok := optMention(in, "role", "<@&")
			if name == "" || emoji == "" || !ok {
				return nil, "", "Give a menu name, an emoji and a role."
			}
			return []string{"add", name, emoji, role}, "", ""
		case "remove":
			name := strings.TrimSpace(optString(in, "name"))
			emoji := strings.TrimSpace(optString(in, "emoji"))
			if name == "" || emoji == "" {
				return nil, "", "Give a menu name and an emoji."
			}
			return []string{"remove", name, emoji}, "", ""
		default:
			return nil, "", "Unknown reactionrole subcommand."
		}
	},
	"giveaway": func(in *mooted.Interaction) ([]string, string, string) {
		switch sub := interactionSubcommand(in); sub {
		case "", "list":
			return []string{"list"}, "", ""
		case "help":
			return []string{"help"}, "", ""
		case "show", "end", "stop", "delete", "del":
			id, ok := optInt(in, "id")
			if !ok || id < 1 {
				return nil, "", "Give the giveaway number."
			}
			return []string{sub, strconv.Itoa(id)}, "", ""
		case "create", "start":
			prize := strings.TrimSpace(optString(in, "prize"))
			duration := strings.TrimSpace(optString(in, "duration"))
			if prize == "" || duration == "" {
				return nil, "", "Give a prize and a duration."
			}
			winners := 1
			if n, ok := optInt(in, "winners"); ok {
				if n < 1 || n > maxGiveawayWinners {
					return nil, "", fmt.Sprintf("Winners must be a number from 1 to %d.", maxGiveawayWinners)
				}
				winners = n
			}
			channel := "<#" + int64String(in.ChannelID) + ">"
			if ch, ok := optMention(in, "channel", "<#"); ok {
				channel = ch
			}
			role := ""
			if r, ok := optMention(in, "role", "<@&"); ok {
				role = r
			}
			desc := strings.TrimSpace(optString(in, "description"))
			return []string{"create", prize, duration, strconv.Itoa(winners), channel, role, desc}, "", ""
		case "reroll":
			id, ok := optInt(in, "id")
			if !ok || id < 1 {
				return nil, "", "Give the giveaway number."
			}
			count := 1
			if n, ok := optInt(in, "winners"); ok {
				if n < 1 || n > maxGiveawayWinners {
					return nil, "", fmt.Sprintf("Winners must be a number from 1 to %d.", maxGiveawayWinners)
				}
				count = n
			}
			return []string{"reroll", strconv.Itoa(id), strconv.Itoa(count)}, "", ""
		default:
			return nil, "", "Unknown giveaway subcommand."
		}
	},
	"ping": func(in *mooted.Interaction) ([]string, string, string) {
		return nil, "", ""
	},
	"userinfo": func(in *mooted.Interaction) ([]string, string, string) {
		if user, ok := optMention(in, "user", "<@"); ok {
			return []string{user}, "", ""
		}
		return nil, "", ""
	},
	"serverinfo": func(in *mooted.Interaction) ([]string, string, string) {
		return nil, "", ""
	},
	"avatar": func(in *mooted.Interaction) ([]string, string, string) {
		if user, ok := optMention(in, "user", "<@"); ok {
			return []string{user}, "", ""
		}
		return nil, "", ""
	},
	"role": func(in *mooted.Interaction) ([]string, string, string) {
		switch sub := interactionSubcommand(in); sub {
		case "", "list":
			if user, ok := optMention(in, "user", "<@"); ok {
				return []string{"list", user}, "", ""
			}
			return []string{"list"}, "", ""
		case "help":
			return []string{"help"}, "", ""
		case "add", "remove":
			user, uok := optMention(in, "user", "<@")
			role, rok := optMention(in, "role", "<@&")
			if !uok || !rok {
				return nil, "", "Give a member and a role."
			}
			return []string{sub, user, role}, "", ""
		default:
			return nil, "", "Unknown role subcommand."
		}
	},
}

// ---------------------------------------------------------------------------
// Handling INTERACTION_CREATE

func (b *Bot) handleInteraction(ev mooted.Event) {
	var in mooted.Interaction
	if err := json.Unmarshal(ev.Data, &in); err != nil {
		b.log.Debug("could not decode INTERACTION_CREATE", "err", err)
		return
	}
	if in.ID == "" {
		return
	}
	if bool(in.DM) || in.CommunityID == 0 || in.ChannelID == 0 {
		b.log.Debug("ignoring interaction outside a community channel", "interaction_id", string(in.ID))
		return
	}
	author := in.User
	if author.ID == 0 {
		author.ID = in.UserID
	}
	if author.ID == 0 || author.IsBot() || (b.me != nil && author.ID == b.me.ID) {
		return
	}
	switch strings.ToUpper(in.Type) {
	case "MESSAGE_COMPONENT":
		b.handleComponentInteraction(&in)
		return
	case "MODAL_SUBMIT":
		b.handleModalSubmit(&in)
		return
	case "", "APPLICATION_COMMAND":
	default:
		return
	}

	cmd := b.lookupCommand(in.Name)
	build, ok := slashBuilders[in.Name]
	if cmd == nil || !ok {
		b.respondInteraction(&in, "❌ Unknown command. Type `/` in a channel to see the commands.")
		return
	}
	args, rest, errMsg := build(&in)
	if errMsg != "" {
		b.respondInteraction(&in, "❌ "+errMsg)
		return
	}

	c := &CmdCtx{
		CommunityID: in.CommunityID,
		ChannelID:   in.ChannelID,
		Author:      author,
		Args:        args,
		Rest:        rest,
		command:     cmd,
		interaction: &in,
	}
	if len(cmd.Permissions) > 0 {
		allow, err := b.hasPermission(c.CommunityID, c.Author.ID, cmd.Permissions...)
		if err != nil {
			b.log.Warn("permission check failed", "command", cmd.Name, "err", err)
			b.reply(c, "❌ Could not check your permissions: "+truncate(apiErrorText(err), 300))
			return
		}
		if !allow {
			b.reply(c, "❌ You don't have permission to use this command.")
			return
		}
	}
	if err := cmd.Run(b, c); err != nil {
		b.log.Error("slash command error", "command", cmd.Name, "err", err)
		b.reply(c, "❌ Something went wrong. Check the bot logs.")
	}
}

// respondInteraction sends one reply to an interaction. Failures are logged only.
func (b *Bot) respondInteraction(in *mooted.Interaction, text string) {
	if in == nil || in.ID == "" {
		return
	}
	err := b.api.RespondInteraction(string(in.ID), mooted.InteractionResponse{
		Type:            "reply",
		Ephemeral:       true,
		Content:         truncate(text, 4000),
		AllowedMentions: mooted.NoMentions(),
	})
	if err != nil {
		b.log.Warn("could not answer interaction", "interaction_id", string(in.ID), "err", err)
	}
}

// ---------------------------------------------------------------------------
// Slash help

func slashDef(name string) *mooted.ApplicationCommand {
	defs := slashCommands()
	for i := range defs {
		if defs[i].Name == name {
			return &defs[i]
		}
	}
	return nil
}

func optionUsage(o mooted.CommandOption) string {
	if o.Required {
		return "<" + o.Name + ">"
	}
	return "[" + o.Name + "]"
}

// slashUsage builds a short usage line like "/ban <user> [duration] [reason]".
func slashUsage(def *mooted.ApplicationCommand) string {
	if def == nil {
		return ""
	}
	if len(def.Options) == 0 {
		return "/" + def.Name
	}
	isSubs := true
	for _, o := range def.Options {
		if o.Type != "subcommand" {
			isSubs = false
			break
		}
	}
	var sb strings.Builder
	sb.WriteString("/" + def.Name)
	if isSubs {
		names := make([]string, 0, len(def.Options))
		for _, o := range def.Options {
			names = append(names, o.Name)
		}
		sb.WriteString(" <" + strings.Join(names, "|") + ">")
		return sb.String()
	}
	for _, o := range def.Options {
		sb.WriteString(" " + optionUsage(o))
	}
	return sb.String()
}

// slashUsageFor returns the usage line of a slash command, for example
// "/ban <user> [duration] [delete_days] [reason]".
func slashUsageFor(name string) string {
	return slashUsage(slashDef(name))
}

// slashSubUsage returns the usage line of one subcommand, for example
// "/automod add <name> <type> [settings]".
func slashSubUsage(cmdName, subName string) string {
	def := slashDef(cmdName)
	if def != nil {
		for _, o := range def.Options {
			if o.Type == "subcommand" && o.Name == subName {
				return "/" + cmdName + " " + subUsage(o)
			}
		}
	}
	return "/" + cmdName
}

func (b *Bot) slashFullHelp() string {
	defs := slashCommands()
	byName := make(map[string]mooted.ApplicationCommand, len(defs))
	for _, d := range defs {
		byName[d.Name] = d
	}
	categories := []string{"Moderation", "Logging", "Autorole", "Reaction roles", "Giveaways", "Automod", "Custom commands", "Roles", "Utility", "General"}
	var out strings.Builder
	out.WriteString("**YAGPMB slash commands**\nType `/` in a channel to pick a command.\n")
	for _, cat := range categories {
		printed := false
		for _, cmd := range b.commandOrder {
			if cmd.Category != cat {
				continue
			}
			def, ok := byName[cmd.Name]
			if !ok {
				continue
			}
			if !printed {
				fmt.Fprintf(&out, "\n**%s**\n", cat)
				printed = true
			}
			fmt.Fprintf(&out, "`%s` — %s\n", slashUsage(&def), cmd.Description)
		}
	}
	out.WriteString("\nUse `/help <command>` for details on one command.")
	return truncate(out.String(), 4000)
}

func (b *Bot) slashCommandHelp(cmd *Command) string {
	def := slashDef(cmd.Name)
	var out strings.Builder
	fmt.Fprintf(&out, "**%s** — %s\n**Usage:** `%s`", cmd.Name, cmd.Description, slashUsage(def))
	if def != nil && len(def.Options) > 0 {
		hasFields := false
		var lines []string
		for _, o := range def.Options {
			if o.Type == "subcommand" {
				line := fmt.Sprintf("• `%s %s` — %s", cmd.Name, subUsage(o), o.Description)
				lines = append(lines, line)
				continue
			}
			hasFields = true
			mark := ""
			if o.Required {
				mark = " (required)"
			}
			lines = append(lines, fmt.Sprintf("• `%s`%s — %s", o.Name, mark, o.Description))
		}
		if hasFields {
			out.WriteString("\n**Options:**")
		}
		if len(lines) > 0 {
			out.WriteString("\n" + strings.Join(lines, "\n"))
		}
	}
	if len(cmd.Permissions) > 0 {
		fmt.Fprintf(&out, "\n**Needs permission:** %s", strings.Join(cmd.Permissions, " or "))
	} else {
		out.WriteString("\n**Needs permission:** none")
	}
	return out.String()
}

// subUsage renders a subcommand with its fields, e.g. "add name type [settings]".
func subUsage(o mooted.CommandOption) string {
	var sb strings.Builder
	sb.WriteString(o.Name)
	for _, f := range o.Options {
		sb.WriteString(" " + optionUsage(f))
	}
	return sb.String()
}

// slashHelpFor answers /help: all slash commands, or details for one command.
func (b *Bot) slashHelpFor(c *CmdCtx) string {
	if len(c.Args) == 0 {
		return b.slashFullHelp()
	}
	name := strings.TrimSpace(c.Args[0])
	name = strings.TrimPrefix(name, "/")
	cmd := b.lookupCommand(name)
	if cmd == nil {
		return "Unknown command. Use `/help` to list the slash commands."
	}
	return b.slashCommandHelp(cmd)
}

// slashHelpNames lists defined slash command names sorted, used by tests.
func slashHelpNames() []string {
	defs := slashCommands()
	names := make([]string, 0, len(defs))
	for _, d := range defs {
		names = append(names, d.Name)
	}
	sort.Strings(names)
	return names
}
