package bot

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

// automodCategoryDef describes one preset content category in the GUI editor.
type automodCategoryDef struct {
	Key   string
	Label string
	Hint  string
}

// automodCategoryDefs lists the content categories in editor order.
var automodCategoryDefs = []automodCategoryDef{
	{"insults", "Insults", "Common insults and name-calling"},
	{"sexual", "Sexual content", "Common explicit and sexual terms"},
	{"profanity", "Profanity", "Common swear words"},
	{"spam", "Spam content", "Repeated text, links, invites, and scam patterns"},
	{"mentions", "Mention spam", "Block messages over the mention limit"},
}

var (
	automodInsultWords = []string{
		"idiot", "moron", "stupid", "dumb", "loser", "clown", "pathetic", "ugly", "trash",
		"worthless", "imbecile", "fool", "jerk", "scumbag", "creep", "freak", "noob",
		"cringe", "shut up", "piece of garbage",
	}
	automodSexualWords = []string{
		"porn", "porno", "nudes", "nude", "sext", "sexting", "horny", "boobs", "dick", "cock",
		"pussy", "orgasm", "hentai", "nsfw", "onlyfans", "sexual", "blowjob", "handjob",
	}
	automodProfanityWords = []string{
		"fuck", "fucking", "shit", "bitch", "asshole", "bastard", "damn", "crap", "whore",
		"slut", "motherfucker", "bullshit", "prick", "twat",
	}
	automodScamPhrases = []string{
		"free nitro", "free robux", "free crypto", "claim your", "dm me", "telegram",
		"whatsapp", "click here", "earn money", "work from home", "investment opportunity",
		"giveaway bot", "crypto",
	}
)

// automodParseIDList reads a JSON array of IDs from a rule field.
func automodParseIDList(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil
	}
	seen := map[int64]bool{}
	var out []int64
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// automodIDListJSON writes a JSON array of IDs for a rule field.
func automodIDListJSON(ids []int64) string {
	if len(ids) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// automodLines splits a textarea into trimmed non-empty lines.
func automodLines(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.FieldsFunc(raw, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key := strings.ToLower(line)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, line)
		if len(out) >= 1000 {
			break
		}
	}
	return out
}

// automodRuleCategories returns the categories shown for a rule, mapping old
// single-trigger rules onto the new category keys.
func automodRuleCategories(rule *store.AutomodRule) []string {
	cfg := parseAutomodConfig(rule.Config)
	if rule.TriggerType == "multi" {
		return append([]string(nil), cfg.Categories...)
	}
	switch rule.TriggerType {
	case "spam":
		return []string{"spam"}
	case "mentions":
		return []string{"mentions"}
	case "links":
		return []string{"links"}
	case "invites":
		return []string{"invites"}
	case "caps":
		return []string{"caps"}
	case "regex":
		return []string{"regex"}
	}
	return nil
}

func automodHasCategory(cats []string, key string) bool {
	for _, c := range cats {
		if c == key {
			return true
		}
	}
	return false
}

// automodBuiltinCategory reports whether key is one of the five preset categories.
func automodBuiltinCategory(key string) bool {
	for _, def := range automodCategoryDefs {
		if def.Key == key {
			return true
		}
	}
	return false
}

// automodWordRegexPatterns turns words and phrases into editable regex patterns.
func automodWordRegexPatterns(words []string) []string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		esc := regexp.QuoteMeta(w)
		esc = strings.ReplaceAll(esc, " ", `\s+`)
		out = append(out, `\b`+esc+`\b`)
	}
	return out
}

// automodDefaultCategoryPatterns returns the starting regex list of a built-in category.
func automodDefaultCategoryPatterns(key string) []string {
	switch key {
	case "insults":
		return automodWordRegexPatterns(automodInsultWords)
	case "sexual":
		return automodWordRegexPatterns(automodSexualWords)
	case "profanity":
		return automodWordRegexPatterns(automodProfanityWords)
	case "spam":
		patterns := []string{
			strings.TrimPrefix(automodLinkRegex.String(), "(?i)"),
			strings.TrimPrefix(automodInviteRegex.String(), "(?i)"),
		}
		return append(patterns, automodWordRegexPatterns(automodScamPhrases)...)
	}
	return nil
}

// automodCustomCategoryIndex returns the index of a custom category, or -1.
func automodCustomCategoryIndex(cfg automodConfig, key string) int {
	for i := range cfg.CustomCategories {
		if cfg.CustomCategories[i].Key == key {
			return i
		}
	}
	return -1
}

// automodCategoryExists reports whether a built-in or custom category has this key.
func automodCategoryExists(cfg automodConfig, key string) bool {
	return automodBuiltinCategory(key) || automodCustomCategoryIndex(cfg, key) >= 0
}

// automodCategoryLabelFor returns the shown label, including custom categories.
func automodCategoryLabelFor(cfg automodConfig, key string) string {
	if i := automodCustomCategoryIndex(cfg, key); i >= 0 {
		return cfg.CustomCategories[i].Label
	}
	return automodCategoryLabel(key)
}

// automodAllCategoryDefs lists built-in categories followed by custom categories.
func automodAllCategoryDefs(cfg automodConfig) []automodCategoryDef {
	out := make([]automodCategoryDef, 0, len(automodCategoryDefs)+len(cfg.CustomCategories))
	out = append(out, automodCategoryDefs...)
	for i := range cfg.CustomCategories {
		out = append(out, automodCategoryDef{Key: cfg.CustomCategories[i].Key, Label: cfg.CustomCategories[i].Label, Hint: "Custom category"})
	}
	return out
}

// automodCategoryPatterns returns the patterns shown and checked for a category.
func automodCategoryPatterns(cfg automodConfig, key string) []string {
	if pats, ok := cfg.CategoryPatterns[key]; ok {
		return append([]string(nil), pats...)
	}
	if i := automodCustomCategoryIndex(cfg, key); i >= 0 {
		return append([]string(nil), cfg.CustomCategories[i].Patterns...)
	}
	if automodBuiltinCategory(key) {
		return automodDefaultCategoryPatterns(key)
	}
	return nil
}

// automodNextCustomKey returns an unused key for a new custom category.
func automodNextCustomKey(cfg automodConfig) string {
	used := map[string]bool{}
	for _, c := range cfg.CustomCategories {
		used[c.Key] = true
	}
	for n := 1; ; n++ {
		key := fmt.Sprintf("custom%d", n)
		if !used[key] {
			return key
		}
	}
}

// automodValidateCategoryPatterns checks regex syntax and limits.
func automodValidateCategoryPatterns(patterns []string) string {
	if len(patterns) > 200 {
		return "Use at most 200 patterns per category."
	}
	total := 0
	for _, p := range patterns {
		if len([]rune(p)) > 500 {
			return "Each pattern must be 500 characters or fewer."
		}
		total += len(p) + 1
		if _, err := regexp.Compile("(?i)" + p); err != nil {
			return fmt.Sprintf("Invalid regex pattern `%s`: %s", truncate(p, 60), truncate(err.Error(), 120))
		}
	}
	if total > 4000 {
		return "Patterns text is too long (maximum 4000 characters)."
	}
	return ""
}

// automodCategoryNameExists checks for a duplicate category name.
func automodCategoryNameExists(cfg automodConfig, name, skipKey string) bool {
	for _, def := range automodAllCategoryDefs(cfg) {
		if def.Key == skipKey {
			continue
		}
		if strings.EqualFold(def.Label, name) {
			return true
		}
	}
	return false
}

// automodMatchRegexPatterns checks content against editable category patterns.
func automodMatchRegexPatterns(content string, patterns []string) (string, bool) {
	for _, raw := range patterns {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		re, err := regexp.Compile("(?i)" + p)
		if err != nil {
			continue
		}
		if re.MatchString(content) {
			return p, true
		}
	}
	return "", false
}

func automodCategoryLabel(key string) string {
	for _, def := range automodCategoryDefs {
		if def.Key == key {
			return def.Label
		}
	}
	switch key {
	case "links":
		return "Links"
	case "invites":
		return "Invite links"
	case "caps":
		return "Caps"
	case "regex":
		return "Regex"
	}
	return key
}

func automodMultiParams(c automodConfig) (spamCount, spamSeconds, mentionLimit int) {
	spamCount = c.SpamCount
	if spamCount < 2 {
		spamCount = 4
	}
	if spamCount > 50 {
		spamCount = 50
	}
	spamSeconds = c.SpamSeconds
	if spamSeconds < 1 {
		spamSeconds = 30
	}
	mentionLimit = c.MentionLimit
	if mentionLimit < 1 {
		mentionLimit = 5
	}
	if mentionLimit > 100 {
		mentionLimit = 100
	}
	return spamCount, spamSeconds, mentionLimit
}

func automodMultiTriggerSummary(rule *store.AutomodRule, c automodConfig) string {
	var parts []string
	if len(c.Categories) > 0 {
		var labels []string
		for _, key := range c.Categories {
			labels = append(labels, automodCategoryLabelFor(c, key))
		}
		parts = append(parts, strings.Join(labels, ", "))
	}
	if len(c.Words) > 0 {
		parts = append(parts, "words: "+truncate(strings.Join(c.Words, ", "), 300))
	}
	if len(parts) == 0 {
		return "no content checks set"
	}
	return strings.Join(parts, "; ")
}

func automodMultiEffectSummary(rule *store.AutomodRule) string {
	var parts []string
	if rule.DeleteMessage {
		parts = append(parts, "block message")
	}
	cfg := parseAutomodConfig(rule.Config)
	if cfg.AlertDM {
		parts = append(parts, "alert by direct message")
	} else if rule.AlertChannelID != 0 {
		parts = append(parts, "alert in "+mentionChannel(rule.AlertChannelID))
	}
	switch rule.Action {
	case "mute":
		if rule.DurationSeconds > 0 {
			parts = append(parts, "time out "+formatDuration(time.Duration(rule.DurationSeconds)*time.Second))
		}
	case "warn", "kick", "ban":
		parts = append(parts, rule.Action)
	}
	if len(parts) == 0 {
		return "no response set"
	}
	return strings.Join(parts, ", ")
}

// automodConvertRuleToMulti turns an old single-trigger rule into a multi rule
// while keeping its current detection settings.
func automodConvertRuleToMulti(rule *store.AutomodRule) {
	if rule.TriggerType == "multi" {
		if rule.Threshold < 1 {
			rule.Threshold = 1
		}
		if rule.WindowSeconds < 1 {
			rule.WindowSeconds = 600
		}
		return
	}
	cfg := parseAutomodConfig(rule.Config)
	switch rule.TriggerType {
	case "spam":
		if !automodHasCategory(cfg.Categories, "spam") {
			cfg.Categories = append(cfg.Categories, "spam")
		}
		cfg.SpamCount, cfg.SpamSeconds = automodSpamParams(cfg)
	case "mentions":
		if !automodHasCategory(cfg.Categories, "mentions") {
			cfg.Categories = append(cfg.Categories, "mentions")
		}
		cfg.MentionLimit = automodMentionThreshold(cfg)
	case "links", "invites", "caps", "regex":
		if !automodHasCategory(cfg.Categories, rule.TriggerType) {
			cfg.Categories = append(cfg.Categories, rule.TriggerType)
		}
	}
	rule.TriggerType = "multi"
	rule.Threshold = 1
	if rule.WindowSeconds < 1 {
		rule.WindowSeconds = 600
	}
	if rule.Action == "" {
		rule.Action = "none"
	}
	raw, err := json.Marshal(cfg)
	if err == nil {
		rule.Config = string(raw)
	}
}

// automodExempt reports whether a rule skips a message because of its channel,
// roles, or the author's permissions.
func (b *Bot) automodExempt(rule *store.AutomodRule, msg *mooted.Message) bool {
	for _, id := range automodParseIDList(rule.ExemptChannels) {
		if id == msg.ChannelID {
			return true
		}
	}
	roleIDs := automodParseIDList(rule.ExemptRoles)
	needMember := len(roleIDs) > 0 || rule.TriggerType == "multi"
	if !needMember {
		return false
	}
	m, err := b.cache.Member(b.ctx(), msg.CommunityID, msg.Author.ID)
	if err != nil {
		b.log.Debug("automod could not load member for exemptions", "community_id", msg.CommunityID, "user_id", msg.Author.ID, "err", err)
		return false
	}
	if m.HasPermission("manageCommunity") {
		return true
	}
	if len(roleIDs) > 0 {
		for _, id := range m.RoleIDs {
			for _, exempt := range roleIDs {
				if id == exempt {
					return true
				}
			}
		}
	}
	return false
}

func automodStripAllowed(content string, allowed []string) string {
	for _, raw := range allowed {
		a := strings.TrimSpace(raw)
		if a == "" {
			continue
		}
		re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(a))
		if err != nil {
			continue
		}
		content = re.ReplaceAllString(content, " ")
	}
	return content
}

func automodMatchPattern(content, pattern string) bool {
	pat := normalizeForWords(pattern)
	if pat == "" {
		return false
	}
	leading := strings.HasPrefix(pat, "*")
	trailing := strings.HasSuffix(pat, "*")
	core := normalizeForWords(strings.Trim(pat, "*"))
	if core == "" {
		return false
	}
	content = normalizeForWords(content)
	if content == "" {
		return false
	}
	if !leading && !trailing {
		return containsWord(content, core)
	}
	for from := 0; from <= len(content)-len(core); {
		idx := strings.Index(content[from:], core)
		if idx < 0 {
			return false
		}
		start := from + idx
		end := start + len(core)
		leftOK := leading || start == 0
		if !leftOK {
			r, _ := utf8.DecodeLastRuneInString(content[:start])
			leftOK = !isWordRune(r)
		}
		rightOK := trailing || end == len(content)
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

func automodContainsAny(normalized string, words []string) (string, bool) {
	for _, w := range words {
		nw := normalizeForWords(w)
		if nw == "" {
			continue
		}
		if containsWord(normalized, nw) {
			return w, true
		}
	}
	return "", false
}

func automodMentionCount(msg *mooted.Message) int {
	count := len(msg.Mentions) + len(msg.MentionRoleIDs)
	if msg.Content != "" {
		lower := strings.ToLower(msg.Content)
		count += strings.Count(lower, "@everyone") + strings.Count(lower, "@here")
	}
	return count
}

// evaluateAutomodMulti checks all categories, custom words and legacy hidden
// categories of a multi rule.
func (b *Bot) evaluateAutomodMulti(rule *store.AutomodRule, cfg automodConfig, msg *mooted.Message, key string, now time.Time) (bool, string) {
	content := automodStripAllowed(msg.Content, cfg.AllowedWords)
	mentionCount := automodMentionCount(msg)
	cats := cfg.Categories

	if automodHasCategory(cats, "mentions") {
		_, _, limit := automodMultiParams(cfg)
		if mentionCount >= limit {
			return true, fmt.Sprintf("%d mentions", mentionCount)
		}
	}
	for _, key := range cats {
		switch key {
		case "links", "invites", "caps", "regex":
			if ok, detail := evaluateAutomodText(key, cfg, content, mentionCount); ok {
				return true, detail
			}
		}
	}
	if strings.TrimSpace(content) == "" {
		return false, ""
	}
	normalized := normalizeForWords(content)
	wordCategories := []struct {
		key, prefix string
		words       []string
	}{
		{"insults", "insult", automodInsultWords},
		{"sexual", "sexual content", automodSexualWords},
		{"profanity", "profanity", automodProfanityWords},
	}
	for _, cat := range wordCategories {
		if !automodHasCategory(cats, cat.key) {
			continue
		}
		if patterns, edited := cfg.CategoryPatterns[cat.key]; edited {
			if p, ok := automodMatchRegexPatterns(content, patterns); ok {
				return true, cat.prefix + " pattern: " + p
			}
			continue
		}
		if w, ok := automodContainsAny(normalized, cat.words); ok {
			return true, cat.prefix + ": " + w
		}
	}
	if automodHasCategory(cats, "spam") {
		spamCount, spamSeconds, _ := automodMultiParams(cfg)
		if b.spam.IsSpam(key, content, spamCount, time.Duration(spamSeconds)*time.Second, now) {
			return true, fmt.Sprintf("repeated message (%d in %ds)", spamCount, spamSeconds)
		}
		if patterns, edited := cfg.CategoryPatterns["spam"]; edited {
			if p, ok := automodMatchRegexPatterns(content, patterns); ok {
				return true, "spam pattern: " + p
			}
		} else {
			if m := automodLinkRegex.FindString(content); m != "" {
				return true, "link: " + linkHost(m)
			}
			if m := automodInviteRegex.FindString(content); m != "" {
				return true, "invite: " + m
			}
			if w, ok := automodContainsAny(normalized, automodScamPhrases); ok {
				return true, "scam pattern: " + w
			}
		}
	}
	if automodHasCategory(cats, "mentions") {
		if patterns, edited := cfg.CategoryPatterns["mentions"]; edited {
			if p, ok := automodMatchRegexPatterns(content, patterns); ok {
				return true, "mention pattern: " + p
			}
		}
	}
	for _, key := range cats {
		if i := automodCustomCategoryIndex(cfg, key); i >= 0 {
			cat := cfg.CustomCategories[i]
			if p, ok := automodMatchRegexPatterns(content, cat.Patterns); ok {
				return true, cat.Label + ": " + p
			}
		}
	}
	for _, w := range cfg.Words {
		if automodMatchPattern(content, w) {
			return true, "word: " + w
		}
	}
	return false, ""
}

// applyAutomodAlerts sends the optional alert embed and custom blocked message.
func (b *Bot) applyAutomodAlerts(rule *store.AutomodRule, msg *mooted.Message, detail string) {
	cfg := parseAutomodConfig(rule.Config)
	if cfg.AlertDM {
		embed := mooted.Embed{
			Title: "AutoMod alert",
			Description: fmt.Sprintf("Your message in %s was caught by rule **%s**.\n**Reason:** %s",
				mentionChannel(msg.ChannelID), truncate(rule.Name, 100), truncate(detail, 300)),
			Color:  mooted.Ptr(guiModuleDisabledColor),
			Footer: &mooted.EmbedFooter{Text: "Automod"},
		}
		if _, err := b.api.SendDM(b.ctx(), int64String(msg.Author.ID), mooted.MessageContent{Embeds: []mooted.Embed{embed}}); err != nil {
			b.log.Warn("automod alert DM failed", "community_id", msg.CommunityID, "rule", rule.Name, "user_id", msg.Author.ID, "err", err)
		}
	} else if rule.AlertChannelID != 0 {
		embed := mooted.Embed{
			Title: "AutoMod alert",
			Description: fmt.Sprintf("A message from %s was caught by rule **%s**.\n**Channel:** %s\n**Reason:** %s",
				mentionUser(msg.Author.ID), truncate(rule.Name, 100), mentionChannel(msg.ChannelID), truncate(detail, 300)),
			Color:  mooted.Ptr(guiModuleDisabledColor),
			Footer: &mooted.EmbedFooter{Text: "Automod"},
		}
		if _, err := b.send(rule.AlertChannelID, mooted.MessageOptions{Embeds: []mooted.Embed{embed}}); err != nil {
			b.log.Warn("automod alert failed", "community_id", msg.CommunityID, "rule", rule.Name, "channel_id", rule.AlertChannelID, "err", err)
		}
	}
	if rule.DeleteMessage && strings.TrimSpace(rule.CustomMessage) != "" {
		if _, err := b.api.SendDM(b.ctx(), int64String(msg.Author.ID), mooted.MessageContent{Content: truncate(rule.CustomMessage, 2000)}); err != nil {
			b.log.Debug("automod blocked message DM failed", "community_id", msg.CommunityID, "rule", rule.Name, "user_id", msg.Author.ID, "err", err)
		}
	}
}
