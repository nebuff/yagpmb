package bot

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"time"
	"unicode"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

func (b *Bot) registerCustomCommands() {
	b.addCommand(&Command{
		Name: "cc", Category: "Custom commands",
		Description: "Manages custom commands: automatic responses with simple template variables. Use /cc help for examples.",
		Permissions: []string{"manageMessages", "manageCommunity"},
		Run:         (*Bot).cmdCustomCommands,
	})
}

func customCommandHelp() string {
	return "**Custom commands**\n" +
		"`/cc add type:<type> trigger:<trigger> response:<response>`\n" +
		"Types: `command` (message starts with -trigger), `startswith`, `contains`, `exact`, `regex`. Pick a case-sensitive type to make the trigger case-sensitive (default ignores case).\n" +
		"Example: `/cc add type:startswith trigger:hello response:Hi {{.User.Mention}}, welcome to {{.Server.Name}}!`\n" +
		"`/cc list` — lists commands with their IDs\n" +
		"`/cc remove id:<id>` — deletes a command\n\n" +
		"**Variables** (Go template style, written inside double braces):\n" +
		"`.User.Mention`, `.User.Username`, `.User.DisplayName`, `.User.ID`\n" +
		"`.Channel.Mention`, `.Channel.Name`, `.Channel.ID`\n" +
		"`.Server.Name`, `.Server.ID` (`.Guild` is an alias)\n" +
		"`.Message.Content`, `.Message.ID`, `.StrippedMsg` (text after the trigger)\n" +
		"`.Cmd` (matched text), `.CmdArgs` (words after the trigger), `.Args` (all words; use `{{index .Args 0}}`)\n" +
		"Functions: `upper`, `lower`, `title`, `trim`, `join` (for example `{{join \", \" .CmdArgs}}`).\n" +
		"Example with arguments: `/cc add type:startswith trigger:!say response:{{index .CmdArgs 0}}`"
}

func (b *Bot) cmdCustomCommands(c *CmdCtx) error {
	if len(c.Args) == 0 {
		b.reply(c, customCommandHelp())
		return nil
	}
	sub := strings.ToLower(c.Args[0])
	switch sub {
	case "help":
		b.reply(c, customCommandHelp())
		return nil
	case "list", "ls":
		cmds, err := b.db.ListCustomCommands(c.CommunityID)
		if err != nil {
			return err
		}
		if len(cmds) == 0 {
			b.reply(c, "No custom commands yet. Add one with `/cc add type:startswith trigger:hello response:Hi {{.User.Mention}}!`")
			return nil
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "**Custom commands** (%d)\n", len(cmds))
		for _, cc := range cmds {
			flags := ""
			if cc.CaseSensitive {
				flags = ", case-sensitive"
			}
			state := ""
			if !cc.Enabled {
				state = ", disabled"
			}
			fmt.Fprintf(&sb, "`#%d` [%s%s%s] `%s` → %s\n", cc.ID, cc.TriggerType, flags, state,
				truncate(cc.TriggerText, 80), truncate(strings.ReplaceAll(cc.Response, "\n", " "), 100))
		}
		b.reply(c, truncate(sb.String(), 4000))
		return nil
	case "add", "create":
		return b.addCustomCommand(c)
	case "remove", "delete", "del", "rm":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("cc", "remove")+"`")
			return nil
		}
		id, err := strconv.ParseInt(c.Args[1], 10, 64)
		if err != nil {
			b.reply(c, "❌ Custom command ID must be a number.")
			return nil
		}
		deleted, err := b.db.DeleteCustomCommand(c.CommunityID, id)
		if err != nil {
			return err
		}
		if !deleted {
			b.reply(c, fmt.Sprintf("Could not find custom command `#%d`.", id))
			return nil
		}
		b.reply(c, fmt.Sprintf("Removed custom command `#%d`.", id))
		return nil
	default:
		b.reply(c, "❌ Unknown subcommand.\n\n"+customCommandHelp())
		return nil
	}
}

func (b *Bot) addCustomCommand(c *CmdCtx) error {
	// c.Rest is the raw text after "cc"; cut off the subcommand word to keep the response spacing intact.
	_, afterSub := splitFirstField(c.Rest)
	spec := afterSub
	caseSensitive := false
	if spec == "-cs" || strings.HasPrefix(strings.ToLower(spec), "-cs ") || strings.HasPrefix(spec, "-cs\t") {
		caseSensitive = true
		spec = strings.TrimLeft(spec[len("-cs"):], " \t")
	}
	typeStr, afterType := splitFirstField(spec)
	if typeStr == "" {
		b.reply(c, "Usage: `"+slashSubUsage("cc", "add")+"`\n\n"+customCommandHelp())
		return nil
	}
	triggerType := ""
	switch strings.ToLower(typeStr) {
	case "startswith", "starts_with", "starts-with", "prefix":
		triggerType = "startswith"
	case "contains", "contain":
		triggerType = "contains"
	case "exact", "equals", "equal":
		triggerType = "exact"
	case "regex", "regexp":
		triggerType = "regex"
	case "command", "cmd":
		triggerType = "command"
	default:
		b.reply(c, "❌ Trigger type must be command, startswith, contains, exact or regex.")
		return nil
	}

	before, after, ok := strings.Cut(afterType, "|")
	if !ok {
		b.reply(c, "❌ Put a `|` between the trigger and the response, for example:\n`/cc add type:startswith trigger:hello response:Hi {{.User.Mention}}!`")
		return nil
	}
	cc, errMsg, err := b.createCustomCommand(c.CommunityID, triggerType, strings.TrimSpace(before), strings.TrimSpace(after), caseSensitive)
	if err != nil {
		return err
	}
	if errMsg != "" {
		b.reply(c, "❌ "+errMsg)
		return nil
	}
	kind := "case-insensitive"
	if caseSensitive {
		kind = "case-sensitive"
	}
	b.reply(c, fmt.Sprintf("Added custom command `#%d` (%s, %s): `%s` → %s",
		cc.ID, triggerType, kind, cc.TriggerText, truncate(strings.ReplaceAll(cc.Response, "\n", " "), 200)))
	return nil
}

// validateCustomCommand checks the fields of a custom command and returns them
// trimmed and normalized. When a field is invalid it returns a message for the
// user in errMsg.
func validateCustomCommand(triggerType, triggerText, response string, caseSensitive bool) (typ, trig, resp, errMsg string) {
	typ = strings.ToLower(strings.TrimSpace(triggerType))
	trig = strings.TrimSpace(triggerText)
	resp = strings.TrimSpace(response)
	switch typ {
	case "command", "startswith", "contains", "exact", "regex":
	default:
		return "", "", "", "Trigger type must be command, startswith, contains, exact or regex."
	}
	if typ == "command" {
		trig = strings.TrimSpace(strings.TrimPrefix(trig, "-"))
		if strings.ContainsAny(trig, " \t\n\r") {
			return "", "", "", "A command trigger cannot contain spaces."
		}
	}
	if trig == "" {
		return "", "", "", "The trigger cannot be empty."
	}
	if len([]rune(trig)) > 500 {
		return "", "", "", "The trigger must be 500 characters or fewer."
	}
	if resp == "" {
		return "", "", "", "The response cannot be empty."
	}
	if len([]rune(resp)) > 4000 {
		return "", "", "", "The response must be 4000 characters or fewer (Mooted's message limit)."
	}
	if typ == "regex" {
		pattern := "(?m)" + trig
		if !caseSensitive {
			pattern = "(?mi)" + trig
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return "", "", "", "Invalid regex: " + err.Error()
		}
	}
	if _, err := parseTemplate(resp); err != nil {
		return "", "", "", "Invalid template: " + err.Error()
	}
	return typ, trig, resp, ""
}

// createCustomCommand validates the fields and saves a new custom command.
// When a field is invalid it returns a message for the user in errMsg and a nil error.
func (b *Bot) createCustomCommand(communityID int64, triggerType, triggerText, response string, caseSensitive bool) (cc *store.CustomCommand, errMsg string, err error) {
	triggerType, triggerText, response, errMsg = validateCustomCommand(triggerType, triggerText, response, caseSensitive)
	if errMsg != "" {
		return nil, errMsg, nil
	}
	cc = &store.CustomCommand{
		CommunityID:   communityID,
		TriggerType:   triggerType,
		TriggerText:   triggerText,
		Response:      response,
		CaseSensitive: caseSensitive,
		Enabled:       true,
		CreatedAt:     time.Now().Unix(),
	}
	if err := b.db.AddCustomCommand(cc); err != nil {
		return nil, "", err
	}
	return cc, "", nil
}

// updateCustomCommand validates the fields and saves changes to an existing
// custom command. A non-empty errMsg means a field is invalid.
func (b *Bot) updateCustomCommand(communityID, id int64, triggerType, triggerText, response string, caseSensitive bool) (found bool, errMsg string, err error) {
	triggerType, triggerText, response, errMsg = validateCustomCommand(triggerType, triggerText, response, caseSensitive)
	if errMsg != "" {
		return false, errMsg, nil
	}
	found, err = b.db.UpdateCustomCommand(communityID, id, triggerType, triggerText, response, caseSensitive)
	return found, "", err
}

// ---------------------------------------------------------------------------
// Matching and templates

func triggerPriority(triggerType string) int {
	switch triggerType {
	case "exact":
		return 0
	case "command":
		return 1
	case "startswith":
		return 2
	case "contains":
		return 3
	case "regex":
		return 4
	}
	return 5
}

// matchCustomTrigger checks one trigger against the message content.
// It returns matched, text after the trigger (stripped) and text up to the trigger.
func matchCustomTrigger(cc *store.CustomCommand, content string) (matched bool, stripped, cmdText string) {
	trigger := cc.TriggerText
	if trigger == "" {
		return false, "", ""
	}
	hay, needle := content, trigger
	if !cc.CaseSensitive {
		hay = strings.ToLower(content)
		needle = strings.ToLower(trigger)
	}
	switch cc.TriggerType {
	case "command":
		prefix := "-" + needle
		if strings.HasPrefix(hay, prefix) {
			end := len(prefix)
			if end == len(content) || content[end] == ' ' || content[end] == '\t' || content[end] == '\n' {
				return true, strings.TrimSpace(content[end:]), strings.TrimSpace(content[:end])
			}
		}
	case "startswith":
		if strings.HasPrefix(hay, needle) {
			end := len(trigger)
			if end > len(content) {
				end = len(content)
			}
			return true, strings.TrimSpace(content[end:]), strings.TrimSpace(content[:end])
		}
	case "contains":
		if idx := strings.Index(hay, needle); idx >= 0 {
			end := idx + len(trigger)
			if end > len(content) {
				end = len(content)
			}
			return true, strings.TrimSpace(content[end:]), strings.TrimSpace(content[:end])
		}
	case "exact":
		if hay == needle {
			return true, "", strings.TrimSpace(content)
		}
	case "regex":
		pattern := "(?m)" + trigger
		if !cc.CaseSensitive {
			pattern = "(?mi)" + trigger
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return false, "", ""
		}
		if loc := re.FindStringIndex(content); loc != nil {
			return true, strings.TrimSpace(content[loc[1]:]), strings.TrimSpace(content[:loc[1]])
		}
	}
	return false, "", ""
}

type tmplUser struct {
	ID          int64
	Username    string
	DisplayName string
	Mention     string
	AvatarURL   string
}

type tmplChannel struct {
	ID      int64
	Name    string
	Mention string
}

type tmplServer struct {
	ID   int64
	Name string
}

type tmplMessage struct {
	ID        int64
	ChannelID int64
	Content   string
}

var templateFuncs = template.FuncMap{
	"upper": strings.ToUpper,
	"lower": strings.ToLower,
	"title": titleCase,
	"trim":  strings.TrimSpace,
	"join": func(sep string, items []string) string {
		return strings.Join(items, sep)
	},
}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		if len(r) == 0 {
			continue
		}
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

func parseTemplate(text string) (*template.Template, error) {
	return template.New("custom_command").Funcs(templateFuncs).Option("missingkey=zero").Parse(text)
}

func renderTemplate(text string, data map[string]any) (string, error) {
	t, err := parseTemplate(text)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (b *Bot) templateData(msg *mooted.Message, cmdText, stripped string) map[string]any {
	user := tmplUser{
		ID:          msg.Author.ID,
		Username:    msg.Author.Username,
		DisplayName: msg.Author.DisplayName,
		Mention:     mentionUser(msg.Author.ID),
		AvatarURL:   msg.Author.AvatarURL,
	}
	chName := ""
	if ch := b.cache.Channel(b.ctx(), msg.CommunityID, msg.ChannelID); ch != nil {
		chName = ch.Name
	}
	ch := tmplChannel{ID: msg.ChannelID, Name: chName, Mention: mentionChannel(msg.ChannelID)}
	srv := tmplServer{ID: msg.CommunityID}
	if community, err := b.cache.Community(b.ctx(), msg.CommunityID); err == nil && community != nil {
		srv.Name = community.Name
	}
	message := tmplMessage{ID: msg.ID, ChannelID: msg.ChannelID, Content: msg.Content}
	var botUser tmplUser
	if b.me != nil {
		botUser = tmplUser{
			ID:          b.me.ID,
			Username:    b.me.Username,
			DisplayName: b.me.DisplayName,
			Mention:     mentionUser(b.me.ID),
			AvatarURL:   b.me.AvatarURL,
		}
	}
	return map[string]any{
		"User": user, "user": user,
		"Channel": ch, "channel": ch,
		"Server": srv, "server": srv,
		"Guild": srv, "guild": srv,
		"Message": message, "message": message,
		"Args":          strings.Fields(msg.Content),
		"CmdArgs":       strings.Fields(stripped),
		"StrippedMsg":   stripped,
		"Cmd":           cmdText,
		"IsMessageEdit": false,
		"BotUser":       botUser,
	}
}

// runCustomCommands runs the best matching custom command for a message, if any.
func (b *Bot) runCustomCommands(msg *mooted.Message) {
	if !b.moduleActive(msg.CommunityID, "customcommands") {
		return
	}
	cmds, err := b.db.ListCustomCommands(msg.CommunityID)
	if err != nil {
		b.log.Warn("could not load custom commands", "community_id", msg.CommunityID, "err", err)
		return
	}
	if len(cmds) == 0 {
		return
	}
	sort.SliceStable(cmds, func(i, j int) bool {
		pi, pj := triggerPriority(cmds[i].TriggerType), triggerPriority(cmds[j].TriggerType)
		if pi != pj {
			return pi < pj
		}
		return cmds[i].ID < cmds[j].ID
	})

	for i := range cmds {
		cc := &cmds[i]
		if !cc.Enabled || cc.TriggerText == "" {
			continue
		}
		matched, stripped, cmdText := matchCustomTrigger(cc, msg.Content)
		if !matched {
			continue
		}
		out, err := renderTemplate(cc.Response, b.templateData(msg, cmdText, stripped))
		if err != nil {
			b.log.Warn("custom command template failed", "community_id", msg.CommunityID, "custom_command_id", cc.ID, "err", err)
			if _, sendErr := b.send(msg.ChannelID, mooted.MessageOptions{
				Content: fmt.Sprintf("⚠ Custom command #%d failed: %s", cc.ID, truncate(err.Error(), 300)),
			}); sendErr != nil {
				b.log.Debug("could not report custom command error", "err", sendErr)
			}
			return
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return
		}
		// Custom command replies keep Mooted's default mention rules so {{.User.Mention}} can notify.
		if _, err := b.api.SendMessage(b.ctx(), msg.ChannelID, mooted.MessageOptions{Content: truncate(out, 4000)}); err != nil {
			b.log.Warn("could not send custom command response", "community_id", msg.CommunityID, "custom_command_id", cc.ID, "err", err)
		}
		return
	}
}
