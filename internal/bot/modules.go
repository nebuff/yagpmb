package bot

import (
	"strings"

	"github.com/nebuff/mooted-go"
)

const (
	guiModuleEnabledColor  = 0x57F287
	guiModuleDisabledColor = 0xED4245
)

// moduleDef describes one feature module shown in the /gui control panel.
type moduleDef struct {
	Key         string
	Label       string
	Action      string
	Description string
	Commands    []string
}

// moduleDefs lists every feature module in home panel order.
var moduleDefs = []moduleDef{
	{"logging", "Logging", "logs", "Log joins, leaves, names, messages, mod actions, channels, roles, voice and bans.", nil},
	{"autoroles", "Autoroles", "autoroles", "Give roles automatically when a member joins.", nil},
	{"reactionroles", "Reaction roles", "reactionroles", "Emoji role menus: react to get a role.", nil},
	{"giveaways", "Giveaways", "giveaways", "Start giveaways with an Enter button, end them and reroll winners.", []string{"giveaway"}},
	{"automod", "Automod", "automod", "Auto moderation for words, preset content categories, spam, mentions, alerts and time outs.", nil},
	{"customcommands", "Custom commands", "cc", "Automatic replies with trigger types and template variables.", nil},
	{"reputation", "Reputation", "rep", "Let members give and take reputation points.", []string{"rep"}},
	{"tickets", "Tickets", "tickets", "Private support ticket channels with staff controls.", []string{"ticket"}},
	{"verification", "Verification", "verify", "A Verify button that gives a role to new members.", []string{"verify"}},
	{"voiceroles", "Voice roles", "voiceroles", "Give roles while members are in a voice channel.", nil},
	{"leveling", "Leveling", "leveling", "Members gain XP for messages, level up and climb the leaderboard.", []string{"level"}},
	{"serverstats", "Server stats", "stats", "Show server statistics and live counter channels.", []string{"stats"}},
	{"feeds", "Feeds", "feeds", "Announce new RSS, Atom and YouTube items in a channel.", nil},
	{"trivia", "Trivia", "trivia", "Start chat quiz games with a leaderboard.", []string{"trivia"}},
	{"reminders", "Reminders", "reminders", "Members set reminders and the bot reminds them later.", []string{"remindme", "reminders"}},
	{"moderation", "Moderation", "modpanel", "Bans, kicks, timeouts, warnings, notes, mod log and reports.", []string{
		"ban", "unban", "kick", "mute", "unmute", "warn", "warnings", "delwarn", "note", "notes", "delnote",
		"clean", "modlog", "clearwarnings", "editwarn", "topwarnings", "reason", "report", "whois",
		"usernames", "nicknames", "timeout", "removetimeout", "undelete",
	}},
	{"bulkroles", "Bulk roles", "bulkroles", "Assign or remove a role from many members by filter.", []string{"bulkrole"}},
}

func findModule(key string) *moduleDef {
	for i := range moduleDefs {
		if moduleDefs[i].Key == key {
			return &moduleDefs[i]
		}
	}
	return nil
}

func moduleLabel(key string) string {
	if m := findModule(key); m != nil {
		return m.Label
	}
	return key
}

func moduleForCommand(name string) string {
	for i := range moduleDefs {
		for _, c := range moduleDefs[i].Commands {
			if c == name {
				return moduleDefs[i].Key
			}
		}
	}
	return ""
}

// moduleActive reports whether a module is enabled in a community.
func (b *Bot) moduleActive(communityID int64, key string) bool {
	if communityID == 0 || key == "" {
		return false
	}
	enabled, err := b.db.ModuleEnabled(communityID, key)
	if err != nil {
		b.log.Warn("could not read module state", "community_id", communityID, "module", key, "err", err)
		return false
	}
	return enabled
}

var moduleActionMap = map[string]string{
	"logs": "logging", "logpick": "logging", "logch": "logging", "logoff": "logging",
	"autoroles": "autoroles", "aradd": "autoroles", "arremove": "autoroles", "arclear": "autoroles",
	"reactionroles": "reactionroles", "rrpick": "reactionroles", "rrcreate": "reactionroles", "rradd": "reactionroles", "rrrmopt": "reactionroles", "rrdel": "reactionroles",
	"giveaways": "giveaways", "gwcreate": "giveaways", "gwpick": "giveaways", "gwend": "giveaways", "gwreroll": "giveaways", "gwdel": "giveaways",
	"automod": "automod", "amadd": "automod", "amrule": "automod", "amopen": "automod", "amcontent": "automod", "amresponse": "automod", "amexempt": "automod", "amtoggle": "automod", "amdelete": "automod", "amcat": "automod", "amcatview": "automod", "amcatadd": "automod", "amcatedit": "automod", "amcatdel": "automod", "amcatreset": "automod", "amcontentedit": "automod", "amblock": "automod", "amalert": "automod", "amtimeout": "automod", "ammessage": "automod", "amexemptedit": "automod",
	"cc": "customcommands", "ccpick": "customcommands", "cctoggle": "customcommands", "ccedit": "customcommands", "ccdel": "customcommands", "ccadd": "customcommands",
	"rep": "reputation", "repedit": "reputation",
	"tickets": "tickets", "ticketedit": "tickets", "ticketpanel": "tickets",
	"verify": "verification", "verifyedit": "verification", "verifyoff": "verification", "verifypanel": "verification",
	"voiceroles": "voiceroles", "vradd": "voiceroles", "vrremove": "voiceroles",
	"leveling": "leveling", "leveledit": "leveling", "levelreset": "leveling",
	"stats": "serverstats", "statsadd": "serverstats", "statsdel": "serverstats", "statsrefresh": "serverstats",
	"feeds": "feeds", "feedadd": "feeds", "feeddel": "feeds", "feedcheck": "feeds",
	"trivia": "trivia", "triviareset": "trivia",
	"reminders": "reminders", "reminderdel": "reminders",
	"modpanel":  "moderation",
	"bulkroles": "bulkroles", "bulkform": "bulkroles",
}

// moduleForInteraction returns the module key for a /gui interaction, or "".
func moduleForInteraction(in *mooted.Interaction) string {
	if in == nil || !strings.HasPrefix(in.CustomID, guiPrefix) {
		return ""
	}
	rest := strings.TrimPrefix(in.CustomID, guiPrefix)
	action, arg, _ := strings.Cut(rest, ":")
	if action == "modtoggle" {
		return arg
	}
	if key, ok := moduleActionMap[action]; ok {
		return key
	}
	modalPrefixes := []struct{ prefix, module string }{
		{guiCCModalID, "customcommands"},
		{guiCCEditModalPrefix, "customcommands"},
		{guiAutomodCreateModalID, "automod"},
		{guiAutomodCategoryAddModalPrefix, "automod"},
		{guiAutomodCategoryModalPrefix, "automod"},
		{guiAutomodContentModalPrefix, "automod"},
		{guiAutomodMessageModalPrefix, "automod"},
		{guiAutomodExemptModalPrefix, "automod"},
		{guiRRCreateModalID, "reactionroles"},
		{guiRRAddModalPrefix, "reactionroles"},
		{guiGWCreateModalID, "giveaways"},
		{guiRepModalID, "reputation"},
		{guiTicketModalID, "tickets"},
		{guiVerifyModalID, "verification"},
		{guiVRModalID, "voiceroles"},
		{guiStatsModalID, "serverstats"},
		{guiFeedModalID, "feeds"},
		{guiBulkModalID, "bulkroles"},
		{guiLevelModalID, "leveling"},
	}
	for _, mp := range modalPrefixes {
		if strings.HasPrefix(in.CustomID, mp.prefix) {
			return mp.module
		}
	}
	return ""
}

// applyModuleStyle colors a panel by enabled state.
func applyModuleStyle(embed mooted.Embed, module string, enabled bool) mooted.Embed {
	color := guiModuleDisabledColor
	if enabled {
		color = guiModuleEnabledColor
	}
	embed.Color = mooted.Ptr(color)
	return embed
}

func isButtonRow(c mooted.Component) bool {
	if c.Type != 1 || len(c.Components) == 0 || len(c.Components) >= 5 {
		return false
	}
	for i := range c.Components {
		if c.Components[i].Type != 2 {
			return false
		}
	}
	return true
}

// guiAddModuleToggle adds the enable/disable button to a module panel.
func guiAddModuleToggle(comps []mooted.Component, module string, enabled bool) []mooted.Component {
	label := "Enable module"
	style := 3
	if enabled {
		label = "Disable module"
		style = 4
	}
	toggle := guiButton(label, style, guiPrefix+"modtoggle:"+module)
	for i := len(comps) - 1; i >= 0; i-- {
		if isButtonRow(comps[i]) {
			comps[i].Components = append(comps[i].Components, toggle)
			return comps
		}
	}
	for i := range comps {
		if isButtonRow(comps[i]) {
			comps[i].Components = append(comps[i].Components, toggle)
			return comps
		}
	}
	if len(comps) < 5 {
		comps = append(comps, guiRow(toggle))
	}
	return comps
}

// guiModuleButton is a home panel button colored green when enabled and red when disabled.
func guiModuleButton(label, action string, enabled bool) mooted.Component {
	style := 4
	if enabled {
		style = 3
	}
	return guiButton(label, style, guiPrefix+action)
}

func (b *Bot) guiHandleModuleToggle(in *mooted.Interaction, module string) {
	if !b.guiAllowed(in, guiPanelPerms...) {
		return
	}
	def := findModule(module)
	if def == nil {
		b.respondInteraction(in, "Unknown module. Run `/gui` again.")
		return
	}
	communityID := interactionCommunityID(in)
	enabled, err := b.db.ModuleEnabled(communityID, module)
	if err != nil {
		b.log.Warn("gui: read module state", "err", err)
		b.respondInteraction(in, "Could not read the module state.")
		return
	}
	next := !enabled
	if err := b.db.SetModuleEnabled(communityID, module, next, nowUnix()); err != nil {
		b.log.Warn("gui: save module state", "err", err)
		b.respondInteraction(in, "Could not change the module state.")
		return
	}
	b.log.Info("module state changed", "community_id", communityID, "module", module, "enabled", next)
	b.guiOpenModulePanel(in, module)
}

// guiOpenModulePanel redraws the home panel or one module panel after a toggle.
func (b *Bot) guiOpenModulePanel(in *mooted.Interaction, module string) {
	switch module {
	case "logging":
		b.guiHandleLogs(in)
	case "autoroles":
		b.guiHandleAutoroles(in)
	case "reactionroles":
		b.guiHandleReactionRoles(in)
	case "giveaways":
		b.guiHandleGiveaways(in)
	case "automod":
		b.guiAutomodList(in)
	case "customcommands":
		b.guiHandleCCList(in)
	case "reputation":
		b.guiHandleRep(in)
	case "tickets":
		b.guiHandleTickets(in)
	case "verification":
		b.guiHandleVerification(in)
	case "voiceroles":
		b.guiHandleVoiceRoles(in)
	case "leveling":
		b.guiHandleLeveling(in)
	case "serverstats":
		b.guiHandleStats(in)
	case "feeds":
		b.guiHandleFeeds(in)
	case "trivia":
		b.guiHandleTrivia(in)
	case "reminders":
		b.guiHandleReminders(in)
	case "moderation":
		b.guiHandleModOverview(in)
	case "bulkroles":
		b.guiHandleBulkRoles(in)
	}
}
