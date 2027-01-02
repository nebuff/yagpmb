package bot

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/store"
)

const (
	guiAutomodCreateModalID          = "gui:amcreatemodal"
	guiAutomodContentModalPrefix     = "gui:amcontentmodal:"
	guiAutomodMessageModalPrefix     = "gui:ammsgmodal:"
	guiAutomodExemptModalPrefix      = "gui:amexemptmodal:"
	guiAutomodCategoryAddModalPrefix = "gui:amcataddmodal:"
	guiAutomodCategoryModalPrefix    = "gui:amcatmodal:"
	automodDefaultBlockedMessage     = "Your message was blocked by AutoMod."
	automodMaxBlockedWordsPerRule    = 1000
)

// automodTimeoutOptions lists the time out choices in the response panel.
var automodTimeoutOptions = []struct {
	Value int
	Label string
}{
	{0, "Don't time out"},
	{60, "1 minute"},
	{300, "5 minutes"},
	{600, "10 minutes"},
	{1800, "30 minutes"},
	{3600, "1 hour"},
	{21600, "6 hours"},
	{86400, "1 day"},
	{604800, "7 days"},
	{1209600, "14 days"},
	{2419200, "28 days"},
}

func (b *Bot) automodRuleByID(communityID int64, idStr string) (*store.AutomodRule, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
	if err != nil || id < 1 {
		return nil, store.ErrNotFound
	}
	return b.db.GetAutomodRuleByID(communityID, id)
}

func (b *Bot) automodSaveRule(rule *store.AutomodRule) error {
	automodConvertRuleToMulti(rule)
	found, err := b.db.UpdateAutomodRule(rule)
	if err != nil {
		return err
	}
	if !found {
		return store.ErrNotFound
	}
	return nil
}

func (b *Bot) automodSetConfig(rule *store.AutomodRule, cfg automodConfig) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	rule.Config = string(raw)
	return nil
}

func automodParseCategoryArg(arg string) (string, string, bool) {
	idStr, key, ok := strings.Cut(arg, ":")
	if !ok || idStr == "" || key == "" {
		return "", "", false
	}
	return idStr, key, true
}

func automodRoleList(ids []int64) string {
	if len(ids) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, mentionRole(id))
	}
	return truncate(strings.Join(parts, ", "), 1000)
}

func automodChannelList(ids []int64) string {
	if len(ids) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, mentionChannel(id))
	}
	return truncate(strings.Join(parts, ", "), 1000)
}

// ---------------------------------------------------------------------------
// Actions

func (b *Bot) guiAutomodList(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	embed, comps := b.guiAutomodNewListView(interactionCommunityID(in), "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodPick(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	if len(in.Values) == 0 {
		embed, comps := b.guiAutomodNewListView(interactionCommunityID(in), "")
		b.guiUpdate(in, embed, comps)
		return
	}
	b.guiAutomodOpen(in, interactionValue(in, 0), "")
}

func (b *Bot) guiAutomodOpen(in *mooted.Interaction, idStr, notice string) {
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiAutomodRuleMainView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodContent(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiAutomodContentView(rule, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodResponse(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiAutomodResponseView(rule, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodExempt(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiAutomodExemptView(rule, "")
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodToggle(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	next := !rule.Enabled
	notice := "Rule enabled."
	if !next {
		notice = "Rule disabled."
	}
	if _, err := b.db.SetAutomodRuleEnabled(communityID, rule.Name, next); err != nil {
		b.log.Warn("gui: toggle automod rule", "err", err)
		notice = "Could not change the rule."
	} else {
		rule.Enabled = next
	}
	embed, comps := b.guiAutomodRuleMainView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodDelete(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	notice := ""
	removed, err := b.db.DeleteAutomodRule(communityID, rule.Name)
	switch {
	case err != nil:
		b.log.Warn("gui: delete automod rule", "err", err)
		notice = "Could not delete the rule."
	case removed:
		notice = fmt.Sprintf("Deleted rule `%s`.", rule.Name)
	default:
		notice = "That rule no longer exists."
	}
	embed, comps := b.guiAutomodNewListView(communityID, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodCategoryToggle(in *mooted.Interaction, arg string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	idStr, key, ok := automodParseCategoryArg(arg)
	if !ok {
		b.respondInteraction(in, "That content category is not valid.")
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	cfg := parseAutomodConfig(rule.Config)
	if !automodCategoryExists(cfg, key) {
		b.respondInteraction(in, "That content category is not valid.")
		return
	}
	if automodHasCategory(cfg.Categories, key) {
		filtered := cfg.Categories[:0]
		for _, c := range cfg.Categories {
			if c != key {
				filtered = append(filtered, c)
			}
		}
		cfg.Categories = filtered
	} else {
		cfg.Categories = append(cfg.Categories, key)
	}
	notice := "Category turned on."
	if !automodHasCategory(cfg.Categories, key) {
		notice = "Category turned off."
	}
	if err := b.automodSetConfig(rule, cfg); err != nil {
		b.log.Warn("gui: save automod category", "err", err)
		notice = "Could not save the rule."
	} else if err := b.automodSaveRule(rule); err != nil {
		b.log.Warn("gui: save automod category", "err", err)
		notice = "Could not save the rule."
	}
	embed, comps := b.guiAutomodContentView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodCategoryPick(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	if len(in.Values) == 0 {
		return
	}
	idStr, key, ok := automodParseCategoryArg(interactionValue(in, 0))
	if !ok {
		b.respondInteraction(in, "That content category is not valid.")
		return
	}
	b.guiAutomodCategoryOpen(in, idStr, key, "")
}

func (b *Bot) guiAutomodCategoryOpen(in *mooted.Interaction, idStr, key, notice string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	cfg := parseAutomodConfig(rule.Config)
	if !automodCategoryExists(cfg, key) {
		embed, comps := b.guiAutomodContentView(rule, "That category no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiAutomodCategoryView(rule, key, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodCategoryAddForm(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	if _, err := b.automodRuleByID(communityID, idStr); err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	b.guiOpenModal(in, guiAutomodCategoryAddModalPrefix+idStr, "Add category",
		guiModalPart("Category name", "Shown in the content list.", guiModalInput("name", "Scam links", 1, 50)),
		guiModalPart("Regex patterns", "One pattern per line. Matching ignores case.", guiModalInput("patterns", `\bexample\b`, 2, 4000)),
	)
}

func (b *Bot) guiAutomodCategoryAddModal(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	name := strings.TrimSpace(interactionFieldString(in, "name"))
	patterns := automodLines(interactionFieldString(in, "patterns"))
	notice := ""
	if name == "" || len([]rune(name)) > 50 {
		notice = "Category name must be 1 to 50 characters."
	} else if msg := automodValidateCategoryPatterns(patterns); msg != "" {
		notice = msg
	} else if len(patterns) == 0 {
		notice = "Add at least one regex pattern."
	}
	if notice != "" {
		embed, comps := b.guiAutomodContentView(rule, notice)
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	cfg := parseAutomodConfig(rule.Config)
	switch {
	case len(cfg.CustomCategories) >= 20:
		notice = "You can add at most 20 custom categories."
	case automodCategoryNameExists(cfg, name, ""):
		notice = fmt.Sprintf("A category named `%s` already exists.", name)
	}
	if notice != "" {
		embed, comps := b.guiAutomodContentView(rule, notice)
		b.guiUpdate(in, embed, comps)
		return
	}
	key := automodNextCustomKey(cfg)
	cfg.CustomCategories = append(cfg.CustomCategories, automodCustomCategory{Key: key, Label: name, Patterns: patterns})
	cfg.Categories = append(cfg.Categories, key)
	if err := b.automodSetConfig(rule, cfg); err != nil {
		b.log.Warn("gui: save automod custom category", "err", err)
		notice = "Could not save the category."
	} else if err := b.automodSaveRule(rule); err != nil {
		b.log.Warn("gui: save automod custom category", "err", err)
		notice = "Could not save the category."
	} else {
		notice = fmt.Sprintf("Category `%s` created and turned on.", name)
	}
	embed, comps := b.guiAutomodCategoryView(rule, key, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodCategoryEditForm(in *mooted.Interaction, arg string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	idStr, key, ok := automodParseCategoryArg(arg)
	if !ok {
		b.respondInteraction(in, "That content category is not valid.")
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	cfg := parseAutomodConfig(rule.Config)
	if !automodCategoryExists(cfg, key) {
		embed, comps := b.guiAutomodContentView(rule, "That category no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	id := int64String(rule.ID)
	modalID := guiAutomodCategoryModalPrefix + id + ":" + key
	patterns := strings.Join(automodCategoryPatterns(cfg, key), "\n")
	if idx := automodCustomCategoryIndex(cfg, key); idx >= 0 {
		b.guiOpenModal(in, modalID, "Edit category",
			guiModalPart("Category name", "Shown in the content list.", guiModalInputPrefilled("name", "Scam links", cfg.CustomCategories[idx].Label, 1, 50)),
			guiModalPart("Regex patterns", "One pattern per line. Matching ignores case.", guiModalInputPrefilled("patterns", `\bexample\b`, patterns, 2, 4000)),
		)
		return
	}
	b.guiOpenModal(in, modalID, "Edit category",
		guiModalPart("Regex patterns", "One pattern per line. Empty removes all patterns.", guiModalInputPrefilled("patterns", `\bexample\b`, patterns, 2, 4000)),
	)
}

func (b *Bot) guiAutomodCategoryModal(in *mooted.Interaction, arg string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	idStr, key, ok := automodParseCategoryArg(arg)
	if !ok {
		b.respondInteraction(in, "That content category is not valid.")
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	cfg := parseAutomodConfig(rule.Config)
	idx := automodCustomCategoryIndex(cfg, key)
	if !automodCategoryExists(cfg, key) {
		embed, comps := b.guiAutomodContentView(rule, "That category no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	patterns := automodLines(interactionFieldString(in, "patterns"))
	notice := ""
	label := automodCategoryLabelFor(cfg, key)
	if idx >= 0 {
		name := strings.TrimSpace(interactionFieldString(in, "name"))
		switch {
		case name == "" || len([]rune(name)) > 50:
			notice = "Category name must be 1 to 50 characters."
		case automodCategoryNameExists(cfg, name, key):
			notice = fmt.Sprintf("A category named `%s` already exists.", name)
		default:
			label = name
		}
	}
	if notice == "" {
		if msg := automodValidateCategoryPatterns(patterns); msg != "" {
			notice = msg
		}
	}
	if notice == "" {
		if idx >= 0 {
			cfg.CustomCategories[idx].Label = label
			cfg.CustomCategories[idx].Patterns = patterns
		} else {
			if cfg.CategoryPatterns == nil {
				cfg.CategoryPatterns = map[string][]string{}
			}
			cfg.CategoryPatterns[key] = patterns
		}
		if err := b.automodSetConfig(rule, cfg); err != nil {
			b.log.Warn("gui: save automod category patterns", "err", err)
			notice = "Could not save the category."
		} else if err := b.automodSaveRule(rule); err != nil {
			b.log.Warn("gui: save automod category patterns", "err", err)
			notice = "Could not save the category."
		} else {
			notice = "Category saved."
		}
	}
	embed, comps := b.guiAutomodCategoryView(rule, key, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodCategoryDelete(in *mooted.Interaction, arg string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	idStr, key, ok := automodParseCategoryArg(arg)
	if !ok {
		b.respondInteraction(in, "That content category is not valid.")
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	cfg := parseAutomodConfig(rule.Config)
	idx := automodCustomCategoryIndex(cfg, key)
	if idx < 0 {
		embed, comps := b.guiAutomodCategoryView(rule, key, "Built-in categories can be turned off, but not deleted.")
		b.guiUpdate(in, embed, comps)
		return
	}
	label := cfg.CustomCategories[idx].Label
	cfg.CustomCategories = append(cfg.CustomCategories[:idx], cfg.CustomCategories[idx+1:]...)
	var kept []string
	for _, c := range cfg.Categories {
		if c != key {
			kept = append(kept, c)
		}
	}
	cfg.Categories = kept
	if cfg.CategoryPatterns != nil {
		delete(cfg.CategoryPatterns, key)
	}
	notice := fmt.Sprintf("Deleted category `%s`.", label)
	if err := b.automodSetConfig(rule, cfg); err != nil {
		notice = "Could not delete the category."
	} else if err := b.automodSaveRule(rule); err != nil {
		b.log.Warn("gui: delete automod category", "err", err)
		notice = "Could not delete the category."
	}
	embed, comps := b.guiAutomodContentView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodCategoryReset(in *mooted.Interaction, arg string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	idStr, key, ok := automodParseCategoryArg(arg)
	if !ok {
		b.respondInteraction(in, "That content category is not valid.")
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	cfg := parseAutomodConfig(rule.Config)
	if !automodBuiltinCategory(key) {
		if automodCustomCategoryIndex(cfg, key) >= 0 {
			embed, comps := b.guiAutomodCategoryView(rule, key, "Custom categories have no default patterns.")
			b.guiUpdate(in, embed, comps)
			return
		}
		embed, comps := b.guiAutomodContentView(rule, "That category no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	if cfg.CategoryPatterns != nil {
		delete(cfg.CategoryPatterns, key)
	}
	notice := "Patterns reset to defaults."
	if err := b.automodSetConfig(rule, cfg); err != nil {
		notice = "Could not reset the category."
	} else if err := b.automodSaveRule(rule); err != nil {
		b.log.Warn("gui: reset automod category", "err", err)
		notice = "Could not reset the category."
	}
	embed, comps := b.guiAutomodCategoryView(rule, key, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodBlockToggle(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	rule.DeleteMessage = !rule.DeleteMessage
	notice := "Block message turned on."
	if !rule.DeleteMessage {
		notice = "Block message turned off."
	}
	if err := b.automodSaveRule(rule); err != nil {
		b.log.Warn("gui: save automod block toggle", "err", err)
		notice = "Could not save the rule."
	}
	embed, comps := b.guiAutomodResponseView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodAlertSelect(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	cfg := parseAutomodConfig(rule.Config)
	notice := "Alert channel updated."
	failed := false
	raw := strings.TrimSpace(interactionValue(in, 0))
	switch {
	case raw == "dm":
		cfg.AlertDM = true
		rule.AlertChannelID = 0
		notice = "Alerts will be sent by direct message."
	case raw == "0" || raw == "":
		cfg.AlertDM = false
		rule.AlertChannelID = 0
		notice = "Alerts turned off."
	default:
		if id, perr := strconv.ParseInt(raw, 10, 64); perr != nil || id < 1 {
			notice = "That alert channel is not valid."
			failed = true
		} else {
			cfg.AlertDM = false
			rule.AlertChannelID = id
		}
	}
	if !failed {
		if err := b.automodSetConfig(rule, cfg); err != nil {
			b.log.Warn("gui: save automod alert config", "err", err)
			notice = "Could not save the rule."
		} else if err := b.automodSaveRule(rule); err != nil {
			b.log.Warn("gui: save automod alert channel", "err", err)
			notice = "Could not save the rule."
		}
	}
	embed, comps := b.guiAutomodResponseView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodTimeoutSelect(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	notice := "Time out updated."
	failed := false
	raw := strings.TrimSpace(interactionValue(in, 0))
	secs, perr := strconv.Atoi(raw)
	if perr != nil || !automodValidTimeout(secs) {
		notice = "That time out duration is not valid."
		failed = true
	} else if secs == 0 {
		rule.Action = "none"
		rule.DurationSeconds = 0
		notice = "Time out turned off."
	} else {
		rule.Action = "mute"
		rule.DurationSeconds = secs
	}
	if !failed {
		if err := b.automodSaveRule(rule); err != nil {
			b.log.Warn("gui: save automod timeout", "err", err)
			notice = "Could not save the rule."
		}
	}
	embed, comps := b.guiAutomodResponseView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func automodValidTimeout(secs int) bool {
	for _, opt := range automodTimeoutOptions {
		if opt.Value == secs {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Modal forms

func (b *Bot) guiAutomodAddForm(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	b.guiOpenModal(in, guiAutomodCreateModalID, "Create AutoMod rule",
		guiModalPart("Rule name", "Shown in the rules list and alerts.", guiModalInput("name", "Block Custom Words", 1, 50)),
	)
}

func (b *Bot) guiAutomodCreateModal(in *mooted.Interaction) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	name := strings.TrimSpace(interactionFieldString(in, "name"))
	if name == "" || len([]rune(name)) > 50 {
		embed, comps := b.guiAutomodNewListView(communityID, "Rule name must be 1 to 50 characters.")
		b.guiUpdate(in, embed, comps)
		return
	}
	if existing, err := b.db.GetAutomodRuleByName(communityID, name); err == nil && existing != nil {
		embed, comps := b.guiAutomodNewListView(communityID, fmt.Sprintf("A rule named `%s` already exists.", name))
		b.guiUpdate(in, embed, comps)
		return
	} else if err != nil && err != store.ErrNotFound {
		b.log.Warn("gui: check automod rule name", "err", err)
		embed, comps := b.guiAutomodNewListView(communityID, "Could not save the rule.")
		b.guiUpdate(in, embed, comps)
		return
	}
	cfg := automodConfig{
		Words:        nil,
		AllowedWords: nil,
		MentionLimit: 5,
		SpamCount:    4,
		SpamSeconds:  30,
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "Could not save the rule.")
		b.guiUpdate(in, embed, comps)
		return
	}
	rule := &store.AutomodRule{
		CommunityID:     communityID,
		Name:            name,
		Enabled:         false,
		TriggerType:     "multi",
		Config:          string(raw),
		Threshold:       1,
		WindowSeconds:   600,
		Action:          "none",
		DurationSeconds: 0,
		DeleteMessage:   true,
		CustomMessage:   "",
		ExemptRoles:     "[]",
		ExemptChannels:  "[]",
		CreatedAt:       nowUnix(),
	}
	if err := b.db.CreateAutomodRule(rule); err != nil {
		b.log.Warn("gui: create automod rule", "err", err)
		embed, comps := b.guiAutomodNewListView(communityID, "Could not save the rule.")
		b.guiUpdate(in, embed, comps)
		return
	}
	embed, comps := b.guiAutomodRuleMainView(rule, fmt.Sprintf("Created rule `%s`. It is off until you enable it.", rule.Name))
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodContentForm(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	cfg := parseAutomodConfig(rule.Config)
	_, _, limit := automodMultiParams(cfg)
	words := ""
	if len(cfg.Words) > 0 {
		words = strings.Join(cfg.Words, "\n")
	}
	allowed := ""
	if len(cfg.AllowedWords) > 0 {
		allowed = strings.Join(cfg.AllowedWords, "\n")
	}
	b.guiOpenModal(in, guiAutomodContentModalPrefix+int64String(rule.ID), "Rule content",
		guiModalPart("Rule name", "Shown in the rules list and alerts.", guiModalInputPrefilled("name", "Block Custom Words", rule.Name, 1, 50)),
		guiModalPart("Words and phrases to block", "One per line. Use * at the beginning or end for partial matching.", guiModalInputOptional(guiModalInputPrefilled("words", "badword", words, 2, 4000))),
		guiModalPart("Allowed words and phrases", "Optional. Words that never trigger this rule, one per line.", guiModalInputOptional(guiModalInputPrefilled("allowed_words", "allowed phrase", allowed, 2, 4000))),
		guiModalPart("Mention limit", "Used when mention spam is on (1-100). Default is 5.", guiModalInputOptional(guiModalInputPrefilled("mention_limit", "5", strconv.Itoa(limit), 1, 3))),
	)
}

func (b *Bot) guiAutomodContentModal(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	cfg := parseAutomodConfig(rule.Config)
	notice := ""
	name := strings.TrimSpace(interactionFieldString(in, "name"))
	if name == "" || len([]rune(name)) > 50 {
		notice = "Rule name must be 1 to 50 characters."
	} else if name != rule.Name {
		if other, gerr := b.db.GetAutomodRuleByName(communityID, name); gerr == nil && other != nil && other.ID != rule.ID {
			notice = fmt.Sprintf("A rule named `%s` already exists.", name)
		} else if gerr != nil && gerr != store.ErrNotFound {
			notice = "Could not save the rule."
		}
	}
	if notice == "" {
		_, _, limit := automodMultiParams(cfg)
		if raw := strings.TrimSpace(interactionFieldString(in, "mention_limit")); raw != "" {
			n, perr := strconv.Atoi(raw)
			if perr != nil || n < 1 || n > 100 {
				notice = "Mention limit must be a number from 1 to 100."
			} else {
				limit = n
			}
		}
		if notice == "" {
			cfg.Words = automodLines(interactionFieldString(in, "words"))
			cfg.AllowedWords = automodLines(interactionFieldString(in, "allowed_words"))
			cfg.MentionLimit = limit
			rule.Name = name
			if err := b.automodSetConfig(rule, cfg); err != nil {
				notice = "Could not save the rule."
			} else if err := b.automodSaveRule(rule); err != nil {
				b.log.Warn("gui: save automod content", "err", err)
				notice = "Could not save the rule."
			} else {
				notice = "Content settings saved."
			}
		}
	}
	embed, comps := b.guiAutomodContentView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodMessageForm(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	b.guiOpenModal(in, guiAutomodMessageModalPrefix+int64String(rule.ID), "Blocked message",
		guiModalPart("Custom blocked message", "Optional DM sent when a message is blocked.", guiModalInputOptional(guiModalInputPrefilled("message", automodDefaultBlockedMessage, rule.CustomMessage, 2, 1000))),
	)
}

func (b *Bot) guiAutomodMessageModal(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	rule.CustomMessage = truncate(strings.TrimSpace(interactionFieldString(in, "message")), 1000)
	notice := "Blocked message saved."
	if err := b.automodSaveRule(rule); err != nil {
		b.log.Warn("gui: save automod custom message", "err", err)
		notice = "Could not save the rule."
	}
	embed, comps := b.guiAutomodResponseView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func (b *Bot) guiAutomodExemptForm(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	roleIDs := automodParseIDList(rule.ExemptRoles)
	channelIDs := automodParseIDList(rule.ExemptChannels)
	roles := guiModalMultiSelectOptional(guiMenuMultiSelect(6, "exempt_roles", "Exempt roles (optional)", nil, 25))
	if len(roleIDs) > 0 {
		roles = guiModalDefaults(roles, roleIDs...)
	}
	channels := guiModalMultiSelectOptional(guiMenuMultiSelect(8, "exempt_channels", "Exempt channels (optional)", []string{"text"}, 25))
	if len(channelIDs) > 0 {
		channels = guiModalDefaults(channels, channelIDs...)
	}
	b.guiOpenModal(in, guiAutomodExemptModalPrefix+int64String(rule.ID), "Exemptions",
		guiModalPart("Exempt roles", "Roles that never trigger this rule (optional).", roles),
		guiModalPart("Exempt channels", "Channels where this rule never runs (optional).", channels),
	)
}

func (b *Bot) guiAutomodExemptModal(in *mooted.Interaction, idStr string) {
	if !b.guiAllowed(in, guiManagePerms...) {
		return
	}
	communityID := interactionCommunityID(in)
	rule, err := b.automodRuleByID(communityID, idStr)
	if err != nil {
		embed, comps := b.guiAutomodNewListView(communityID, "That rule no longer exists.")
		b.guiUpdate(in, embed, comps)
		return
	}
	automodConvertRuleToMulti(rule)
	rule.ExemptRoles = automodIDListJSON(interactionFieldIDs(in, "exempt_roles"))
	rule.ExemptChannels = automodIDListJSON(interactionFieldIDs(in, "exempt_channels"))
	notice := "Exemptions saved."
	if err := b.automodSaveRule(rule); err != nil {
		b.log.Warn("gui: save automod exemptions", "err", err)
		notice = "Could not save the rule."
	}
	embed, comps := b.guiAutomodExemptView(rule, notice)
	b.guiUpdate(in, embed, comps)
}

func guiMenuMultiSelect(typ int, customID, placeholder string, channelTypes []string, max int) mooted.Component {
	zero := 0
	top := max
	if top < 1 {
		top = 1
	}
	return mooted.Component{
		Type:         typ,
		CustomID:     customID,
		Placeholder:  truncate(placeholder, 150),
		MinValues:    &zero,
		MaxValues:    &top,
		ChannelTypes: channelTypes,
	}
}

func guiModalMultiSelectOptional(c mooted.Component) mooted.Component {
	f := false
	c.Required = &f
	return c
}

// ---------------------------------------------------------------------------
// Views

func (b *Bot) guiAutomodNewListView(communityID int64, notice string) (mooted.Embed, []mooted.Component) {
	rules, err := b.db.ListAutomodRules(communityID)
	if err != nil {
		b.log.Warn("gui: list automod rules", "err", err)
	}
	embed := mooted.Embed{Title: "Automod rules", Color: mooted.Ptr(guiEmbedColor)}
	desc := "Each rule blocks its own words, spam or mention limits. Use the switch to turn a rule on or off. Pick a rule to manage it, or create a new rule."
	if notice != "" {
		desc = notice + "\n\n" + desc
	}
	if len(rules) == 0 {
		desc += "\n\n**No AutoMod rules yet**\nCreate a rule to start blocking unwanted messages."
	} else {
		var sb strings.Builder
		sb.WriteString("\n\n")
		limit := len(rules)
		if limit > 25 {
			limit = 25
		}
		for i := 0; i < limit; i++ {
			r := &rules[i]
			state := "Off"
			if r.Enabled {
				state = "On"
			}
			fmt.Fprintf(&sb, "• `%s` (%s) — %s → %s\n", r.Name, state, automodTriggerSummary(r), automodEffectSummary(r))
		}
		if len(rules) > limit {
			fmt.Fprintf(&sb, "… and %d more.\n", len(rules)-limit)
		}
		desc += sb.String()
	}
	embed.Description = truncate(desc, 4096)
	embed.Footer = &mooted.EmbedFooter{Text: "Only you can see this panel."}
	var comps []mooted.Component
	if len(rules) > 0 {
		var opts []mooted.SelectOption
		for i := range rules {
			r := &rules[i]
			state := "Off"
			if r.Enabled {
				state = "On"
			}
			opts = append(opts, mooted.SelectOption{
				Label:       truncate(r.Name, 100),
				Value:       int64String(r.ID),
				Description: truncate(state+" · "+automodTriggerSummary(r), 100),
			})
			if len(opts) == 25 {
				break
			}
		}
		comps = append(comps, guiRow(guiSelect(guiPrefix+"amrule", "Choose a rule to manage", opts)))
	}
	comps = append(comps, guiRow(guiButton("Create rule", 1, guiPrefix+"amadd"), guiButton("Back", 2, guiPrefix+"home")))
	return embed, comps
}

func (b *Bot) guiAutomodRuleMainView(rule *store.AutomodRule, notice string) (mooted.Embed, []mooted.Component) {
	cfg := parseAutomodConfig(rule.Config)
	cats := automodRuleCategories(rule)
	var catNames []string
	for _, key := range cats {
		catNames = append(catNames, automodCategoryLabelFor(cfg, key))
	}
	state := "Off"
	if rule.Enabled {
		state = "On"
	}
	blocked := "none"
	if len(cfg.Words) > 0 {
		blocked = fmt.Sprintf("%d custom words or phrases", len(cfg.Words))
	}
	alert := "none"
	if cfg.AlertDM {
		alert = "direct message to member"
	} else if rule.AlertChannelID != 0 {
		alert = mentionChannel(rule.AlertChannelID)
	}
	timeout := "none"
	if rule.Action == "mute" && rule.DurationSeconds > 0 {
		timeout = formatDuration(timeDurationSeconds(rule.DurationSeconds))
	}
	msg := "none"
	if strings.TrimSpace(rule.CustomMessage) != "" {
		msg = truncate(rule.CustomMessage, 200)
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n\n")
	}
	fmt.Fprintf(&sb, "**Rule status:** %s\n\n**What to block**\nCategories: %s\nCustom words: %s\nMention limit: %d\nAllowed words: %d\n\n**Response**\nBlock message: %s\nAlert: %s\nTime out: %s\nCustom blocked message: %s\n\n**Exemptions**\nRoles: %s\nChannels: %s\nAdmins and members with Manage Server are always exempt.",
		state, emptyDash(strings.Join(catNames, ", ")), blocked, func() int { _, _, l := automodMultiParams(cfg); return l }(), len(cfg.AllowedWords),
		onOff(rule.DeleteMessage), alert, timeout, msg,
		automodRoleList(automodParseIDList(rule.ExemptRoles)), automodChannelList(automodParseIDList(rule.ExemptChannels)))
	embed := mooted.Embed{
		Title:       "Automod rule: " + truncate(rule.Name, 200),
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	id := int64String(rule.ID)
	toggleLabel := "Disable rule"
	toggleStyle := 4
	if !rule.Enabled {
		toggleLabel = "Enable rule"
		toggleStyle = 3
	}
	comps := []mooted.Component{
		guiRow(
			guiButton(toggleLabel, toggleStyle, guiPrefix+"amtoggle:"+id),
			guiButton("Content", 1, guiPrefix+"amcontent:"+id),
			guiButton("Response", 1, guiPrefix+"amresponse:"+id),
			guiButton("Exemptions", 1, guiPrefix+"amexempt:"+id),
		),
		guiRow(
			guiButton("Delete rule", 4, guiPrefix+"amdelete:"+id),
			guiButton("Back", 2, guiPrefix+"automod"),
		),
	}
	return embed, comps
}

func onOff(v bool) string {
	if v {
		return "On"
	}
	return "Off"
}

func (b *Bot) guiAutomodContentView(rule *store.AutomodRule, notice string) (mooted.Embed, []mooted.Component) {
	cfg := parseAutomodConfig(rule.Config)
	cats := automodRuleCategories(rule)
	allDefs := automodAllCategoryDefs(cfg)
	var onNames, offNames []string
	for _, def := range allDefs {
		label := automodCategoryLabelFor(cfg, def.Key)
		if automodHasCategory(cats, def.Key) {
			onNames = append(onNames, label)
		} else {
			offNames = append(offNames, label)
		}
	}
	_, _, limit := automodMultiParams(cfg)
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n\n")
	}
	sb.WriteString("Use the buttons to turn categories on or off. Pick a category from the menu to view and edit its regex patterns, or add your own category. Words are one per line; use * at the beginning or end for partial matching.\n\n")
	if len(onNames) == 0 {
		sb.WriteString("**Categories on:** none\n")
	} else {
		fmt.Fprintf(&sb, "**Categories on:** %s\n", strings.Join(onNames, ", "))
	}
	if len(offNames) > 0 {
		fmt.Fprintf(&sb, "**Categories off:** %s\n", strings.Join(offNames, ", "))
	}
	fmt.Fprintf(&sb, "**Mention limit:** %d\n", limit)
	fmt.Fprintf(&sb, "**Custom words and phrases:** %s\n", truncate(emptyDash(strings.Join(cfg.Words, ", ")), 500))
	fmt.Fprintf(&sb, "**Allowed words and phrases:** %s", truncate(emptyDash(strings.Join(cfg.AllowedWords, ", ")), 500))
	embed := mooted.Embed{
		Title:       "Content: " + truncate(rule.Name, 180),
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	id := int64String(rule.ID)
	row := make([]mooted.Component, 0, len(automodCategoryDefs))
	for _, def := range automodCategoryDefs {
		style := 4
		if automodHasCategory(cats, def.Key) {
			style = 3
		}
		row = append(row, guiButton(def.Label, style, guiPrefix+"amcat:"+id+":"+def.Key))
	}
	var opts []mooted.SelectOption
	for _, def := range allDefs {
		label := automodCategoryLabelFor(cfg, def.Key)
		state := "Off"
		if automodHasCategory(cats, def.Key) {
			state = "On"
		}
		desc := fmt.Sprintf("%s · %d pattern(s)", state, len(automodCategoryPatterns(cfg, def.Key)))
		if def.Key == "spam" || def.Key == "mentions" {
			desc = state + " · special rules and patterns"
		}
		opts = append(opts, mooted.SelectOption{
			Label:       truncate(label, 100),
			Value:       id + ":" + def.Key,
			Description: truncate(desc, 100),
		})
		if len(opts) == 25 {
			break
		}
	}
	comps := []mooted.Component{
		guiRow(row...),
		guiRow(guiSelect(guiPrefix+"amcatview", "Choose a category to view or edit", opts)),
		guiRow(guiButton("Edit words and limit", 1, guiPrefix+"amcontentedit:"+id)),
		guiRow(
			guiButton("Add category", 3, guiPrefix+"amcatadd:"+id),
			guiButton("Back to rule", 2, guiPrefix+"amopen:"+id),
		),
	}
	return embed, comps
}

func automodPatternsBlock(patterns []string) string {
	if len(patterns) == 0 {
		return "none"
	}
	var sb strings.Builder
	sb.WriteString("```\n")
	shown := 0
	for i, p := range patterns {
		line := fmt.Sprintf("%d. %s\n", i+1, truncate(p, 300))
		if sb.Len()+len(line) > 1500 {
			break
		}
		sb.WriteString(line)
		shown++
	}
	if shown < len(patterns) {
		fmt.Fprintf(&sb, "… and %d more\n", len(patterns)-shown)
	}
	sb.WriteString("```")
	return sb.String()
}

func (b *Bot) guiAutomodCategoryView(rule *store.AutomodRule, key, notice string) (mooted.Embed, []mooted.Component) {
	cfg := parseAutomodConfig(rule.Config)
	label := automodCategoryLabelFor(cfg, key)
	on := automodHasCategory(automodRuleCategories(rule), key)
	patterns := automodCategoryPatterns(cfg, key)
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n\n")
	}
	fmt.Fprintf(&sb, "**Category:** %s\n**Status:** %s\n\n**Patterns:**\n%s", label, onOff(on), automodPatternsBlock(patterns))
	switch key {
	case "spam":
		spamCount, spamSeconds, _ := automodMultiParams(cfg)
		fmt.Fprintf(&sb, "\n\nThis category also blocks %d repeated messages in %ds. The patterns above check links, invites and scam text.", spamCount, spamSeconds)
	case "mentions":
		_, _, limit := automodMultiParams(cfg)
		fmt.Fprintf(&sb, "\n\nThis category also blocks messages with %d or more mentions.", limit)
	default:
		if len(patterns) == 0 {
			sb.WriteString("\n\nThis category has no patterns, so it blocks nothing.")
		}
	}
	embed := mooted.Embed{
		Title:       "Category: " + truncate(label, 180),
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	id := int64String(rule.ID)
	toggleLabel := "Turn category on"
	toggleStyle := 3
	if on {
		toggleLabel = "Turn category off"
		toggleStyle = 4
	}
	editRow := []mooted.Component{
		guiButton(toggleLabel, toggleStyle, guiPrefix+"amcat:"+id+":"+key),
		guiButton("Edit patterns", 1, guiPrefix+"amcatedit:"+id+":"+key),
	}
	if automodBuiltinCategory(key) {
		editRow = append(editRow, guiButton("Reset to defaults", 1, guiPrefix+"amcatreset:"+id+":"+key))
	}
	lastRow := []mooted.Component{}
	if automodCustomCategoryIndex(cfg, key) >= 0 {
		lastRow = append(lastRow, guiButton("Delete category", 4, guiPrefix+"amcatdel:"+id+":"+key))
	}
	lastRow = append(lastRow, guiButton("Back to content", 2, guiPrefix+"amcontent:"+id))
	comps := []mooted.Component{
		guiRow(editRow...),
		guiRow(lastRow...),
	}
	return embed, comps
}

func (b *Bot) guiAutomodResponseView(rule *store.AutomodRule, notice string) (mooted.Embed, []mooted.Component) {
	cfg := parseAutomodConfig(rule.Config)
	alert := "none"
	if cfg.AlertDM {
		alert = "Direct message to member"
	} else if rule.AlertChannelID != 0 {
		alert = mentionChannel(rule.AlertChannelID)
	}
	timeout := "none"
	if rule.Action == "mute" && rule.DurationSeconds > 0 {
		timeout = formatDuration(timeDurationSeconds(rule.DurationSeconds))
	}
	msg := "none"
	if strings.TrimSpace(rule.CustomMessage) != "" {
		msg = truncate(rule.CustomMessage, 500)
	}
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n\n")
	}
	sb.WriteString("Choose a response. You can block the message, send an alert to a moderator channel or by direct message to the member, and time out the member.\n\n")
	fmt.Fprintf(&sb, "**Block message:** %s\n**Alert:** %s\n**Time out member:** %s\n**Custom blocked message:** %s",
		onOff(rule.DeleteMessage), alert, timeout, msg)
	embed := mooted.Embed{
		Title:       "Response: " + truncate(rule.Name, 180),
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	id := int64String(rule.ID)
	alertOpts := []mooted.SelectOption{
		{Label: "Don't send alerts", Value: "0", Description: "Turn alert messages off", Default: !cfg.AlertDM && rule.AlertChannelID == 0},
		{Label: "Direct message to the member", Value: "dm", Description: "Send the alert to the member as a DM", Default: cfg.AlertDM},
	}
	if channels, err := b.cache.Channels(b.ctx(), rule.CommunityID); err == nil {
		for _, ch := range channels {
			if ch.Kind != "text" {
				continue
			}
			alertOpts = append(alertOpts, mooted.SelectOption{
				Label:       truncate("#"+ch.Name, 100),
				Value:       int64String(ch.ID),
				Description: "Send alerts to this channel",
				Default:     !cfg.AlertDM && rule.AlertChannelID == ch.ID,
			})
		}
	}
	timeoutOpts := make([]mooted.SelectOption, 0, len(automodTimeoutOptions))
	for _, opt := range automodTimeoutOptions {
		timeoutOpts = append(timeoutOpts, mooted.SelectOption{
			Label:   opt.Label,
			Value:   strconv.Itoa(opt.Value),
			Default: (opt.Value == 0 && rule.Action != "mute") || (rule.Action == "mute" && rule.DurationSeconds == opt.Value),
		})
	}
	blockLabel := "Block message: Off"
	blockStyle := 4
	if rule.DeleteMessage {
		blockLabel = "Block message: On"
		blockStyle = 3
	}
	comps := []mooted.Component{
		guiRow(guiSelect(guiPrefix+"amalert:"+id, "Send alerts to a channel or by direct message", alertOpts)),
		guiRow(guiSelect(guiPrefix+"amtimeout:"+id, "Time out member", timeoutOpts)),
		guiRow(
			guiButton(blockLabel, blockStyle, guiPrefix+"amblock:"+id),
			guiButton("Edit blocked message", 1, guiPrefix+"ammessage:"+id),
		),
		guiRow(guiButton("Back to rule", 2, guiPrefix+"amopen:"+id)),
	}
	return embed, comps
}

func (b *Bot) guiAutomodExemptView(rule *store.AutomodRule, notice string) (mooted.Embed, []mooted.Component) {
	roles := automodParseIDList(rule.ExemptRoles)
	channels := automodParseIDList(rule.ExemptChannels)
	var sb strings.Builder
	if notice != "" {
		sb.WriteString(notice + "\n\n")
	}
	sb.WriteString("Admins and members with Manage Server are always exempt.\n\n")
	fmt.Fprintf(&sb, "**Exempt roles:** %s\n**Exempt channels:** %s", automodRoleList(roles), automodChannelList(channels))
	embed := mooted.Embed{
		Title:       "Exemptions: " + truncate(rule.Name, 180),
		Description: truncate(sb.String(), 4096),
		Color:       mooted.Ptr(guiEmbedColor),
		Footer:      &mooted.EmbedFooter{Text: "Only you can see this panel."},
	}
	id := int64String(rule.ID)
	comps := []mooted.Component{
		guiRow(guiButton("Edit exemptions", 1, guiPrefix+"amexemptedit:"+id)),
		guiRow(guiButton("Back to rule", 2, guiPrefix+"amopen:"+id)),
	}
	return embed, comps
}
