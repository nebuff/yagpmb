package bot

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

// automodCustomCategory is one member-made content category with regex patterns.
type automodCustomCategory struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Patterns []string `json:"patterns"`
}

// automodConfig is the JSON stored in automod_rules.config.
type automodConfig struct {
	Count            int                     `json:"count,omitempty"`             // spam: identical messages; mentions: number of mentions
	Seconds          int                     `json:"seconds,omitempty"`           // spam: time limit
	Percent          int                     `json:"percent,omitempty"`           // caps: minimum percentage of capital letters
	MinLen           int                     `json:"minlen,omitempty"`            // caps: minimum number of letters
	Words            []string                `json:"words,omitempty"`             // words: bad words
	Domains          []string                `json:"domains,omitempty"`           // links: allowed domains
	Pattern          string                  `json:"pattern,omitempty"`           // regex: the regular expression
	CaseSensitive    bool                    `json:"case_sensitive,omitempty"`    // regex: case-sensitive matching
	Categories       []string                `json:"categories,omitempty"`        // multi rules: preset categories to block
	AllowedWords     []string                `json:"allowed_words,omitempty"`     // multi rules: words and phrases that never trigger
	SpamCount        int                     `json:"spam_count,omitempty"`        // multi rules: identical messages before spam triggers
	SpamSeconds      int                     `json:"spam_seconds,omitempty"`      // multi rules: spam time window
	MentionLimit     int                     `json:"mention_limit,omitempty"`     // multi rules: mentions before mention spam triggers
	CategoryPatterns map[string][]string     `json:"category_patterns,omitempty"` // multi rules: edited regex patterns per built-in category
	CustomCategories []automodCustomCategory `json:"custom_categories,omitempty"` // multi rules: custom categories
	AlertDM          bool                    `json:"alert_dm,omitempty"`          // send the alert to the member by direct message
}

var (
	automodLinkRegex   = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s<>()\[\]{}"']+`)
	automodInviteRegex = regexp.MustCompile(`(?i)\b(?:https?://)?(?:www\.)?(?:mooted\.app/invite|discord(?:app)?\.com/invite|discord\.gg|discord\.me)/[a-z0-9-]+`)
)

func (b *Bot) registerAutomod() {
	b.addCommand(&Command{
		Name: "automod", Category: "Automod",
		Description: "Auto moderation rules for spam, links, invites, bad words, caps and mentions. Use /automod help for the settings syntax.",
		Permissions: []string{"manageMessages", "manageCommunity"},
		Run:         (*Bot).cmdAutomod,
	})
}

func automodHelpText() string {
	return "**Auto moderation**\n" +
		"`/automod list` — lists rules\n" +
		"`/automod show name:<name>` — shows one rule\n" +
		"`/automod enable name:<name>` / `/automod disable name:<name>` — turns a rule on or off\n" +
		"`/automod remove name:<name>` — deletes a rule\n" +
		"`/automod add name:<name> type:<type> settings:<key=value ...>`\n" +
		"Types: `spam`, `links`, `invites`, `words`, `caps`, `mentions`, `regex`.\n" +
		"Settings: `threshold=N` (violations before the action, default 1), `window=10m` (timeframe), `action=warn|mute|kick|ban`, `duration=10m` (mute length or timed ban length; ban 0 = permanent), `delete=on|off` (delete the message, default on).\n" +
		"Type settings: `spam`: `count=4 seconds=30` (identical messages in a row); `links`: `domains=a.com,b.com` (allowed domains); `words`: `words=badword1,badword2`; `caps`: `percent=70 minlen=10`; `mentions`: `count=5`; `regex`: `pattern=...` and optional `case_sensitive=on|off`.\n" +
		"The action runs when a member reaches `threshold` violations of the rule inside `window`. Example: `/automod add name:badwords type:words settings:words=foo,bar threshold=2 window=1h action=mute duration=30m`"
}

func (b *Bot) cmdAutomod(c *CmdCtx) error {
	if len(c.Args) == 0 {
		return b.listAutomodRules(c)
	}
	switch strings.ToLower(c.Args[0]) {
	case "list", "ls":
		return b.listAutomodRules(c)
	case "show", "info":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("automod", "show")+"`")
			return nil
		}
		rule, err := b.db.GetAutomodRuleByName(c.CommunityID, c.Args[1])
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				b.reply(c, fmt.Sprintf("No automod rule named `%s`.", c.Args[1]))
				return nil
			}
			return err
		}
		state := "off"
		if rule.Enabled {
			state = "on"
		}
		b.reply(c, fmt.Sprintf("**Automod rule `%s`** (%s)\nTrigger: %s\nEffect: %s",
			rule.Name, state, automodTriggerSummary(rule), automodEffectSummary(rule)))
		return nil
	case "add", "create":
		return b.addAutomodRule(c, c.Args[1:])
	case "remove", "delete", "del", "rm":
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("automod", "remove")+"`")
			return nil
		}
		removed, err := b.db.DeleteAutomodRule(c.CommunityID, c.Args[1])
		if err != nil {
			return err
		}
		if !removed {
			b.reply(c, fmt.Sprintf("No automod rule named `%s`.", c.Args[1]))
			return nil
		}
		b.reply(c, fmt.Sprintf("Removed automod rule `%s`.", c.Args[1]))
		return nil
	case "enable", "on", "disable", "off":
		enable := strings.ToLower(c.Args[0]) == "enable" || strings.ToLower(c.Args[0]) == "on"
		if len(c.Args) < 2 {
			b.reply(c, "Usage: `"+slashSubUsage("automod", "enable")+"` or `"+slashSubUsage("automod", "disable")+"`")
			return nil
		}
		found, err := b.db.SetAutomodRuleEnabled(c.CommunityID, c.Args[1], enable)
		if err != nil {
			return err
		}
		if !found {
			b.reply(c, fmt.Sprintf("No automod rule named `%s`.", c.Args[1]))
			return nil
		}
		if enable {
			b.reply(c, fmt.Sprintf("Enabled automod rule `%s`.", c.Args[1]))
		} else {
			b.reply(c, fmt.Sprintf("Disabled automod rule `%s`.", c.Args[1]))
		}
		return nil
	case "help":
		b.reply(c, automodHelpText())
		return nil
	default:
		b.reply(c, "Unknown subcommand.\n\n"+automodHelpText())
		return nil
	}
}

func (b *Bot) listAutomodRules(c *CmdCtx) error {
	rules, err := b.db.ListAutomodRules(c.CommunityID)
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		b.reply(c, "No automod rules yet. Add one with `/automod add name:<name> type:<type> settings:<key=value ...>` (see `/automod help`).")
		return nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**Automod rules** (%d)\n", len(rules))
	for i := range rules {
		r := &rules[i]
		state := "off"
		if r.Enabled {
			state = "on"
		}
		fmt.Fprintf(&sb, "`%s` [%s] %s → %s\n", r.Name, state, automodTriggerSummary(r), automodEffectSummary(r))
	}
	b.reply(c, truncate(sb.String(), 4000))
	return nil
}

func normalizeAutomodType(t string) string {
	switch strings.ToLower(t) {
	case "spam":
		return "spam"
	case "links", "link", "url", "urls":
		return "links"
	case "invites", "invite":
		return "invites"
	case "words", "word", "badwords", "bad_words":
		return "words"
	case "caps", "allcaps", "all_caps":
		return "caps"
	case "mentions", "mention":
		return "mentions"
	case "regex", "regexp":
		return "regex"
	}
	return ""
}

func splitList(v string) []string {
	parts := strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' })
	var out []string
	seen := make(map[string]bool)
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

func normalizeDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	if i := strings.IndexAny(d, "/?#"); i >= 0 {
		d = d[:i]
	}
	if h, _, ok := strings.Cut(d, ":"); ok {
		d = h
	}
	d = strings.TrimPrefix(d, "www.")
	d = strings.Trim(d, ".")
	return d
}

func parseBoolOption(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "true", "yes", "1", "enable", "enabled":
		return true, true
	case "off", "false", "no", "0", "disable", "disabled":
		return false, true
	}
	return false, false
}

// buildAutomodRule validates the name, trigger type and key=value settings of
// an automod rule. It returns a rule ready to save, or a message for the user
// in errMsg. It does not check whether the name is already used.
func buildAutomodRule(communityID int64, args []string) (*store.AutomodRule, string, error) {
	if len(args) < 2 {
		return nil, "Usage: `" + slashSubUsage("automod", "add") + "`\n\n" + automodHelpText(), nil
	}
	name := strings.TrimSpace(args[0])
	if name == "" {
		return nil, "Give the rule a name.", nil
	}
	if len([]rune(name)) > 50 {
		return nil, "Rule name must be 50 characters or fewer.", nil
	}
	triggerType := normalizeAutomodType(args[1])
	if triggerType == "" {
		return nil, "Type must be one of: spam, links, invites, words, caps, mentions, regex.", nil
	}

	rule := &store.AutomodRule{
		CommunityID:     communityID,
		Name:            name,
		Enabled:         true,
		TriggerType:     triggerType,
		Threshold:       1,
		WindowSeconds:   600,
		Action:          "mute",
		DurationSeconds: 600,
		DeleteMessage:   true,
		CreatedAt:       nowUnix(),
	}
	var cfg automodConfig
	durationSet := false

	for _, kv := range args[2:] {
		key, val, ok := strings.Cut(kv, "=")
		if !ok {
			return nil, fmt.Sprintf("Option %q must be key=value (for example `threshold=2`).", kv), nil
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		intVal := func(min, max int) (int, bool) {
			n, err := strconv.Atoi(val)
			if err != nil || n < min || n > max {
				return 0, false
			}
			return n, true
		}
		intMsg := func(min, max int) string {
			return fmt.Sprintf("`%s` must be a number from %d to %d.", key, min, max)
		}
		switch key {
		case "count":
			n, ok := intVal(1, 1000)
			if !ok {
				return nil, intMsg(1, 1000), nil
			}
			cfg.Count = n
		case "seconds":
			n, ok := intVal(1, 86400)
			if !ok {
				return nil, intMsg(1, 86400), nil
			}
			cfg.Seconds = n
		case "percent":
			n, ok := intVal(1, 100)
			if !ok {
				return nil, intMsg(1, 100), nil
			}
			cfg.Percent = n
		case "minlen":
			n, ok := intVal(1, 5000)
			if !ok {
				return nil, intMsg(1, 5000), nil
			}
			cfg.MinLen = n
		case "words":
			cfg.Words = splitList(val)
			if len(cfg.Words) == 0 {
				return nil, "`words` needs at least one word (words=foo,bar).", nil
			}
			if len(cfg.Words) > 1000 {
				return nil, "Too many words (maximum 1000).", nil
			}
		case "domains":
			raw := splitList(val)
			for _, d := range raw {
				if nd := normalizeDomain(d); nd != "" {
					cfg.Domains = append(cfg.Domains, nd)
				}
			}
		case "pattern", "regex":
			cfg.Pattern = val
			if cfg.Pattern == "" {
				return nil, "`pattern` needs a regular expression.", nil
			}
		case "case_sensitive":
			cs, ok := parseBoolOption(val)
			if !ok {
				return nil, "`case_sensitive` must be on or off.", nil
			}
			cfg.CaseSensitive = cs
		case "threshold":
			n, ok := intVal(1, 1000)
			if !ok {
				return nil, intMsg(1, 1000), nil
			}
			rule.Threshold = n
		case "window":
			d, err := parseDuration(val)
			if err != nil || d < time.Second {
				return nil, "`window` must be a duration of at least 1s (for example 10m, 1h, 7d).", nil
			}
			if d > 365*24*time.Hour {
				return nil, "`window` cannot be longer than 365 days.", nil
			}
			rule.WindowSeconds = int(d / time.Second)
		case "action":
			act := strings.ToLower(val)
			if act != "warn" && act != "mute" && act != "kick" && act != "ban" {
				return nil, "`action` must be warn, mute, kick or ban.", nil
			}
			rule.Action = act
		case "duration":
			d, err := parseDuration(val)
			if err != nil {
				return nil, "`duration` must be a duration (for example 10m, 1h, 7d; 0 for a permanent ban).", nil
			}
			rule.DurationSeconds = int(d / time.Second)
			durationSet = true
		case "delete":
			del, ok := parseBoolOption(val)
			if !ok {
				return nil, "`delete` must be on or off.", nil
			}
			rule.DeleteMessage = del
		default:
			return nil, "Unknown option `" + key + "`. Options: count, seconds, percent, minlen, words, domains, pattern, case_sensitive, threshold, window, action, duration, delete.", nil
		}
	}

	// Defaults and checks per trigger type.
	switch triggerType {
	case "spam":
		if cfg.Count == 0 {
			cfg.Count = 4
		}
		if cfg.Count < 2 || cfg.Count > 50 {
			return nil, "`count` for spam must be between 2 and 50 identical messages.", nil
		}
		if cfg.Seconds == 0 {
			cfg.Seconds = 30
		}
		if cfg.Seconds < 1 || cfg.Seconds > 3600 {
			return nil, "`seconds` for spam must be between 1 and 3600.", nil
		}
	case "words":
		if len(cfg.Words) == 0 {
			return nil, "The words type needs a list: `words=badword1,badword2`.", nil
		}
	case "caps":
		if cfg.Percent == 0 {
			cfg.Percent = 70
		}
		if cfg.MinLen == 0 {
			cfg.MinLen = 10
		}
	case "mentions":
		if cfg.Count == 0 {
			cfg.Count = 5
		}
		if cfg.Count < 1 || cfg.Count > 100 {
			return nil, "`count` for mentions must be between 1 and 100.", nil
		}
	case "regex":
		if strings.TrimSpace(cfg.Pattern) == "" {
			return nil, "The regex type needs a pattern: `pattern=^spam.*`.", nil
		}
		if len(cfg.Pattern) > 500 {
			return nil, "The regex pattern must be 500 characters or fewer.", nil
		}
		expr := "(?m)" + cfg.Pattern
		if !cfg.CaseSensitive {
			expr = "(?mi)" + cfg.Pattern
		}
		if _, err := regexp.Compile(expr); err != nil {
			return nil, "Invalid regex pattern: " + err.Error(), nil
		}
	}

	// Action duration rules.
	switch rule.Action {
	case "warn":
		rule.DurationSeconds = 0
	case "kick":
		rule.DurationSeconds = 0
	case "mute":
		if rule.DurationSeconds == 0 {
			if durationSet {
				return nil, "`duration` for a mute must be at least 1m.", nil
			}
			rule.DurationSeconds = 600
		}
		if rule.DurationSeconds < 60 {
			rule.DurationSeconds = 60
		}
		if rule.DurationSeconds > 28*86400 {
			return nil, "A mute cannot be longer than 28 days. Use a ban for longer punishments.", nil
		}
	case "ban":
		if !durationSet {
			rule.DurationSeconds = 0 // permanent ban by default
		}
	}

	rawCfg, err := json.Marshal(cfg)
	if err != nil {
		return nil, "", err
	}
	rule.Config = string(rawCfg)
	return rule, "", nil
}

func (b *Bot) addAutomodRule(c *CmdCtx, args []string) error {
	rule, errMsg, err := buildAutomodRule(c.CommunityID, args)
	if err != nil {
		return err
	}
	if errMsg != "" {
		b.reply(c, errMsg)
		return nil
	}

	if existing, err := b.db.GetAutomodRuleByName(c.CommunityID, rule.Name); err == nil && existing != nil {
		b.reply(c, fmt.Sprintf("A rule named `%s` already exists.", rule.Name))
		return nil
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}

	if err := b.db.CreateAutomodRule(rule); err != nil {
		return err
	}
	b.reply(c, fmt.Sprintf("Added automod rule `%s`: %s → %s", rule.Name, automodTriggerSummary(rule), automodEffectSummary(rule)))
	return nil
}

// automodSettingsString turns a stored rule back into key=value settings text,
// used to fill the edit form.
func automodSettingsString(rule *store.AutomodRule) string {
	c := parseAutomodConfig(rule.Config)
	threshold := rule.Threshold
	if threshold < 1 {
		threshold = 1
	}
	window := rule.WindowSeconds
	if window < 1 {
		window = 600
	}
	parts := []string{
		fmt.Sprintf("threshold=%d", threshold),
		"window=" + formatDuration(time.Duration(window)*time.Second),
		"action=" + rule.Action,
	}
	switch rule.Action {
	case "mute":
		dur := rule.DurationSeconds
		if dur < 60 {
			dur = 600
		}
		parts = append(parts, "duration="+formatDuration(time.Duration(dur)*time.Second))
	case "ban":
		parts = append(parts, "duration="+formatDuration(time.Duration(rule.DurationSeconds)*time.Second))
	}
	if rule.DeleteMessage {
		parts = append(parts, "delete=on")
	} else {
		parts = append(parts, "delete=off")
	}
	switch rule.TriggerType {
	case "spam":
		count, seconds := automodSpamParams(c)
		parts = append(parts, fmt.Sprintf("count=%d", count), fmt.Sprintf("seconds=%d", seconds))
	case "links":
		if len(c.Domains) > 0 {
			parts = append(parts, "domains="+strings.Join(c.Domains, ","))
		}
	case "words":
		if len(c.Words) > 0 {
			parts = append(parts, "words="+strings.Join(c.Words, ","))
		}
	case "caps":
		percent, minlen := automodCapsParams(c)
		parts = append(parts, fmt.Sprintf("percent=%d", percent), fmt.Sprintf("minlen=%d", minlen))
	case "mentions":
		parts = append(parts, fmt.Sprintf("count=%d", automodMentionThreshold(c)))
	case "regex":
		if c.Pattern != "" {
			parts = append(parts, "pattern="+c.Pattern)
		}
		if c.CaseSensitive {
			parts = append(parts, "case_sensitive=on")
		} else {
			parts = append(parts, "case_sensitive=off")
		}
	}
	return strings.Join(parts, " ")
}

func parseAutomodConfig(raw string) automodConfig {
	var c automodConfig
	_ = json.Unmarshal([]byte(raw), &c)
	return c
}

func automodSpamParams(c automodConfig) (count, seconds int) {
	count, seconds = c.Count, c.Seconds
	if count < 2 {
		count = 4
	}
	if seconds < 1 {
		seconds = 30
	}
	return count, seconds
}

func automodMentionThreshold(c automodConfig) int {
	if c.Count < 1 {
		return 5
	}
	return c.Count
}

func automodCapsParams(c automodConfig) (percent, minlen int) {
	percent, minlen = c.Percent, c.MinLen
	if percent < 1 || percent > 100 {
		percent = 70
	}
	if minlen < 1 {
		minlen = 10
	}
	return percent, minlen
}

func automodTriggerSummary(rule *store.AutomodRule) string {
	c := parseAutomodConfig(rule.Config)
	if rule.TriggerType == "multi" {
		return automodMultiTriggerSummary(rule, c)
	}
	switch rule.TriggerType {
	case "spam":
		count, seconds := automodSpamParams(c)
		return fmt.Sprintf("spam (%d identical messages in %ds)", count, seconds)
	case "links":
		if len(c.Domains) > 0 {
			return "links (allowed: " + truncate(strings.Join(c.Domains, ", "), 300) + ")"
		}
		return "links"
	case "invites":
		return "invite links"
	case "words":
		return "bad words (" + truncate(strings.Join(c.Words, ", "), 300) + ")"
	case "caps":
		percent, minlen := automodCapsParams(c)
		return fmt.Sprintf("caps (at least %d%% capitals, %d+ letters)", percent, minlen)
	case "mentions":
		return fmt.Sprintf("mentions (%d or more)", automodMentionThreshold(c))
	case "regex":
		if c.Pattern != "" {
			return "regex (" + truncate(c.Pattern, 300) + ")"
		}
		return "regex"
	}
	return rule.TriggerType
}

func automodEffectSummary(rule *store.AutomodRule) string {
	if rule.TriggerType == "multi" {
		return automodMultiEffectSummary(rule)
	}
	var parts []string
	if rule.DeleteMessage {
		parts = append(parts, "delete message")
	}
	switch rule.Action {
	case "mute":
		parts = append(parts, "mute "+formatDuration(time.Duration(rule.DurationSeconds)*time.Second))
	case "ban":
		if rule.DurationSeconds > 0 {
			parts = append(parts, "ban "+formatDuration(time.Duration(rule.DurationSeconds)*time.Second))
		} else {
			parts = append(parts, "permanent ban")
		}
	case "kick":
		parts = append(parts, "kick")
	case "warn":
		parts = append(parts, "warn")
	default:
		parts = append(parts, rule.Action)
	}
	unit := "violations"
	if rule.Threshold == 1 {
		unit = "violation"
	}
	return fmt.Sprintf("%s after %d %s in %s", strings.Join(parts, ", then "), rule.Threshold, unit,
		formatDuration(time.Duration(rule.WindowSeconds)*time.Second))
}

// ---------------------------------------------------------------------------
// Rule engine

// handleAutomod checks all enabled rules for a new message. It reports whether any rule matched.
func (b *Bot) handleAutomod(msg *mooted.Message, now time.Time) bool {
	if !b.moduleActive(msg.CommunityID, "automod") {
		return false
	}
	rules, err := b.db.ListAutomodRules(msg.CommunityID)
	if err != nil {
		b.log.Warn("could not load automod rules", "community_id", msg.CommunityID, "err", err)
		return false
	}
	if len(rules) == 0 {
		return false
	}

	key := spamKey(msg.CommunityID, msg.ChannelID, msg.Author.ID)
	triggeredAny := false
	deleted := false

	for i := range rules {
		rule := &rules[i]
		if !rule.Enabled {
			continue
		}
		if b.automodExempt(rule, msg) {
			continue
		}
		triggered, detail := b.automodTriggered(rule, msg, key, now)
		if !triggered {
			continue
		}
		triggeredAny = true
		b.log.Debug("automod rule triggered", "rule", rule.Name, "community_id", msg.CommunityID, "user_id", msg.Author.ID, "detail", detail)

		if rule.DeleteMessage && !deleted {
			if err := b.api.DeleteMessage(b.ctx(), msg.ChannelID, msg.ID); err != nil && !isNotFound(err) {
				b.log.Warn("automod could not delete message", "community_id", msg.CommunityID, "message_id", msg.ID, "err", err)
			} else {
				deleted = true
			}
		}

		if err := b.db.AddAutomodViolation(msg.CommunityID, rule.ID, msg.Author.ID, now.Unix()); err != nil {
			b.log.Warn("could not record automod violation", "err", err)
			continue
		}
		window := time.Duration(rule.WindowSeconds) * time.Second
		if window <= 0 {
			window = 10 * time.Minute
		}
		count, err := b.db.CountAutomodViolations(msg.CommunityID, rule.ID, msg.Author.ID, now.Add(-window).Unix())
		if err != nil {
			b.log.Warn("could not count automod violations", "err", err)
			continue
		}
		threshold := rule.Threshold
		if threshold < 1 {
			threshold = 1
		}
		if count >= threshold {
			b.applyAutomodAction(rule, msg, detail)
			if err := b.db.ClearAutomodViolations(msg.CommunityID, rule.ID, msg.Author.ID); err != nil {
				b.log.Warn("could not clear automod violations", "err", err)
			}
		}
	}
	return triggeredAny
}

func (b *Bot) automodTriggered(rule *store.AutomodRule, msg *mooted.Message, key string, now time.Time) (bool, string) {
	cfg := parseAutomodConfig(rule.Config)
	if rule.TriggerType == "multi" {
		return b.evaluateAutomodMulti(rule, cfg, msg, key, now)
	}
	content := msg.Content

	if rule.TriggerType == "spam" {
		if content == "" {
			return false, ""
		}
		count, seconds := automodSpamParams(cfg)
		if b.spam.IsSpam(key, content, count, time.Duration(seconds)*time.Second, now) {
			return true, fmt.Sprintf("%d identical messages in %ds", count, seconds)
		}
		return false, ""
	}

	mentionCount := len(msg.Mentions) + len(msg.MentionRoleIDs)
	if content != "" {
		lower := strings.ToLower(content)
		mentionCount += strings.Count(lower, "@everyone") + strings.Count(lower, "@here")
	}
	if rule.TriggerType == "mentions" {
		threshold := automodMentionThreshold(cfg)
		if mentionCount >= threshold {
			return true, fmt.Sprintf("%d mentions", mentionCount)
		}
		return false, ""
	}
	if content == "" {
		return false, ""
	}
	return evaluateAutomodText(rule.TriggerType, cfg, content, mentionCount)
}

// evaluateAutomodText checks the content-based triggers (links, invites, words, caps, mentions).
func evaluateAutomodText(triggerType string, cfg automodConfig, content string, mentionCount int) (bool, string) {
	switch triggerType {
	case "links":
		matches := automodLinkRegex.FindAllString(content, -1)
		for _, raw := range matches {
			host := linkHost(raw)
			if host == "" {
				continue
			}
			if !domainAllowed(host, cfg.Domains) {
				return true, "link: " + host
			}
		}
		return false, ""
	case "invites":
		if m := automodInviteRegex.FindString(content); m != "" {
			return true, "invite: " + m
		}
		return false, ""
	case "words":
		normalized := normalizeForWords(content)
		for _, w := range cfg.Words {
			nw := normalizeForWords(w)
			if nw == "" {
				continue
			}
			if containsWord(normalized, nw) {
				return true, "word: " + w
			}
		}
		return false, ""
	case "caps":
		percent, minlen := automodCapsParams(cfg)
		upper, cased := 0, 0
		for _, r := range content {
			if unicode.IsUpper(r) {
				upper++
				cased++
			} else if unicode.IsLower(r) {
				cased++
			}
		}
		if cased < minlen || cased == 0 {
			return false, ""
		}
		pct := upper * 100 / cased
		if pct >= percent {
			return true, fmt.Sprintf("%d%% capitals", pct)
		}
		return false, ""
	case "mentions":
		threshold := automodMentionThreshold(cfg)
		if mentionCount >= threshold {
			return true, fmt.Sprintf("%d mentions", mentionCount)
		}
		return false, ""
	case "regex":
		if strings.TrimSpace(cfg.Pattern) == "" {
			return false, ""
		}
		expr := "(?m)" + cfg.Pattern
		if !cfg.CaseSensitive {
			expr = "(?mi)" + cfg.Pattern
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return false, ""
		}
		if re.MatchString(content) {
			return true, "regex matched"
		}
		return false, ""
	}
	return false, ""
}

func domainAllowed(host string, allowed []string) bool {
	if len(allowed) == 0 {
		return false
	}
	host = strings.ToLower(strings.TrimPrefix(host, "www."))
	for _, d := range allowed {
		d = normalizeDomain(d)
		if d == "" {
			continue
		}
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func linkHost(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimRight(s, ".,!?;:")
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func normalizeForWords(s string) string {
	s = strings.ToLower(s)
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// containsWord checks content for word with boundaries that are not letters or digits.
func containsWord(content, word string) bool {
	if word == "" || content == "" {
		return false
	}
	for from := 0; from <= len(content)-len(word); {
		idx := strings.Index(content[from:], word)
		if idx < 0 {
			return false
		}
		start := from + idx
		end := start + len(word)
		leftOK := start == 0
		if !leftOK {
			r, _ := utf8.DecodeLastRuneInString(content[:start])
			leftOK = !isWordRune(r)
		}
		rightOK := end == len(content)
		if !rightOK {
			r, _ := utf8.DecodeRuneInString(content[end:])
			rightOK = !isWordRune(r)
		}
		if leftOK && rightOK {
			return true
		}
		from = start + 1
	}
	return false
}

// applyAutomodAction runs the configured responses after enough violations.
func (b *Bot) applyAutomodAction(rule *store.AutomodRule, msg *mooted.Message, detail string) {
	modName := "Automoderator (" + rule.Name + ")"
	reason := truncate("Automod: "+rule.Name, 500)
	now := time.Now()
	b.applyAutomodAlerts(rule, msg, detail)

	switch rule.Action {
	case "warn":
		w := &store.Warning{
			CommunityID:   msg.CommunityID,
			UserID:        msg.Author.ID,
			ModeratorID:   0,
			ModeratorName: modName,
			Reason:        reason,
			CreatedAt:     now.Unix(),
		}
		if _, err := b.db.AddWarning(w); err != nil {
			b.log.Warn("automod warn failed", "community_id", msg.CommunityID, "rule", rule.Name, "user_id", msg.Author.ID, "err", err)
			return
		}
		b.logModAction(msg.CommunityID, "warn", msg.Author.ID, msg.Author.Name(), 0, modName, reason, 0)
	case "mute":
		dur := time.Duration(rule.DurationSeconds) * time.Second
		if dur < time.Minute {
			dur = 10 * time.Minute
		}
		if dur > 28*24*time.Hour {
			dur = 28 * 24 * time.Hour
		}
		until := now.Add(dur)
		_, err := b.api.EditMember(b.ctx(), msg.CommunityID, msg.Author.ID, mooted.EditMemberOptions{
			TimeoutUntil: mooted.Some(until),
			Reason:       optionalString(reason),
		})
		if err != nil {
			b.log.Warn("automod mute failed", "community_id", msg.CommunityID, "rule", rule.Name, "user_id", msg.Author.ID, "err", err)
			return
		}
		b.cache.InvalidateMember(msg.CommunityID, msg.Author.ID)
		b.logModAction(msg.CommunityID, "mute", msg.Author.ID, msg.Author.Name(), 0, modName, reason, dur)
	case "kick":
		if err := b.api.KickMember(b.ctx(), msg.CommunityID, msg.Author.ID, reason); err != nil {
			b.log.Warn("automod kick failed", "community_id", msg.CommunityID, "rule", rule.Name, "user_id", msg.Author.ID, "err", err)
			return
		}
		b.cache.InvalidateMember(msg.CommunityID, msg.Author.ID)
		b.logModAction(msg.CommunityID, "kick", msg.Author.ID, msg.Author.Name(), 0, modName, reason, 0)
	case "ban":
		dur := time.Duration(rule.DurationSeconds) * time.Second
		if err := b.api.BanMember(b.ctx(), msg.CommunityID, msg.Author.ID, &mooted.BanOptions{Reason: reason}); err != nil {
			b.log.Warn("automod ban failed", "community_id", msg.CommunityID, "rule", rule.Name, "user_id", msg.Author.ID, "err", err)
			return
		}
		if err := b.db.DeleteTimedBansForUser(msg.CommunityID, msg.Author.ID); err != nil {
			b.log.Warn("could not clear old timed bans", "err", err)
		}
		if dur > 0 {
			tb := &store.TimedBan{
				CommunityID:   msg.CommunityID,
				UserID:        msg.Author.ID,
				UserName:      msg.Author.Name(),
				ModeratorID:   0,
				ModeratorName: modName,
				Reason:        reason,
				ExpiresAt:     now.Add(dur).Unix(),
				CreatedAt:     now.Unix(),
			}
			if err := b.db.AddTimedBan(tb); err != nil {
				b.log.Error("could not schedule timed unban after automod ban", "err", err)
			}
		}
		b.cache.InvalidateMember(msg.CommunityID, msg.Author.ID)
		b.logModAction(msg.CommunityID, "ban", msg.Author.ID, msg.Author.Name(), 0, modName, reason, dur)
	}
}
