package store

import "database/sql"

// AutomodRule is one auto moderation rule.
type AutomodRule struct {
	ID              int64
	CommunityID     int64
	Name            string
	Enabled         bool
	TriggerType     string
	Config          string // JSON object with trigger settings
	Threshold       int    // violations before the action runs
	WindowSeconds   int    // timeframe for counting violations
	Action          string // mute, kick or ban
	DurationSeconds int    // mute length or timed ban length; 0 = permanent ban
	DeleteMessage   bool
	AlertChannelID  int64
	CustomMessage   string
	ExemptRoles     string // JSON array of role IDs
	ExemptChannels  string // JSON array of channel IDs
	CreatedAt       int64
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CreateAutomodRule inserts a rule and sets its ID.
func (s *Store) CreateAutomodRule(r *AutomodRule) error {
	exemptRoles := r.ExemptRoles
	if exemptRoles == "" {
		exemptRoles = "[]"
	}
	exemptChannels := r.ExemptChannels
	if exemptChannels == "" {
		exemptChannels = "[]"
	}
	res, err := s.db.Exec(`INSERT INTO automod_rules
		(community_id, name, enabled, trigger_type, config, threshold, window_seconds, action, duration_seconds, delete_message, alert_channel_id, custom_message, exempt_roles, exempt_channels, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.CommunityID, r.Name, boolToInt(r.Enabled), r.TriggerType, r.Config, r.Threshold, r.WindowSeconds,
		r.Action, r.DurationSeconds, boolToInt(r.DeleteMessage), r.AlertChannelID, r.CustomMessage, exemptRoles, exemptChannels, r.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	r.ID = id
	return err
}

func scanAutomodRule(scanner interface{ Scan(...any) error }) (*AutomodRule, error) {
	var r AutomodRule
	var enabled, del int
	err := scanner.Scan(&r.ID, &r.CommunityID, &r.Name, &enabled, &r.TriggerType, &r.Config, &r.Threshold,
		&r.WindowSeconds, &r.Action, &r.DurationSeconds, &del, &r.AlertChannelID, &r.CustomMessage,
		&r.ExemptRoles, &r.ExemptChannels, &r.CreatedAt)
	if err != nil {
		return nil, err
	}
	r.Enabled = enabled != 0
	r.DeleteMessage = del != 0
	return &r, nil
}

const automodRuleCols = `id, community_id, name, enabled, trigger_type, config, threshold, window_seconds, action, duration_seconds, delete_message, alert_channel_id, custom_message, exempt_roles, exempt_channels, created_at`

// GetAutomodRuleByName finds a rule by name (case-insensitive).
func (s *Store) GetAutomodRuleByName(communityID int64, name string) (*AutomodRule, error) {
	row := s.db.QueryRow(`SELECT `+automodRuleCols+` FROM automod_rules WHERE community_id = ? AND name = ? COLLATE NOCASE`, communityID, name)
	r, err := scanAutomodRule(row)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return r, err
}

// GetAutomodRuleByID finds a rule by ID.
func (s *Store) GetAutomodRuleByID(communityID, id int64) (*AutomodRule, error) {
	row := s.db.QueryRow(`SELECT `+automodRuleCols+` FROM automod_rules WHERE community_id = ? AND id = ?`, communityID, id)
	r, err := scanAutomodRule(row)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return r, err
}

// ListAutomodRules returns all rules of a community in creation order.
func (s *Store) ListAutomodRules(communityID int64) ([]AutomodRule, error) {
	rows, err := s.db.Query(`SELECT `+automodRuleCols+` FROM automod_rules WHERE community_id = ? ORDER BY id`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AutomodRule
	for rows.Next() {
		r, err := scanAutomodRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// SetAutomodRuleEnabled turns a rule on or off. It reports whether the rule exists.
func (s *Store) SetAutomodRuleEnabled(communityID int64, name string, enabled bool) (bool, error) {
	res, err := s.db.Exec(`UPDATE automod_rules SET enabled = ? WHERE community_id = ? AND name = ? COLLATE NOCASE`, boolToInt(enabled), communityID, name)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// UpdateAutomodRule saves the editable fields of a rule. It reports whether the rule exists.
func (s *Store) UpdateAutomodRule(r *AutomodRule) (bool, error) {
	exemptRoles := r.ExemptRoles
	if exemptRoles == "" {
		exemptRoles = "[]"
	}
	exemptChannels := r.ExemptChannels
	if exemptChannels == "" {
		exemptChannels = "[]"
	}
	res, err := s.db.Exec(`UPDATE automod_rules SET name = ?, trigger_type = ?, config = ?, threshold = ?, window_seconds = ?,
		action = ?, duration_seconds = ?, delete_message = ?, alert_channel_id = ?, custom_message = ?, exempt_roles = ?, exempt_channels = ?
		WHERE community_id = ? AND id = ?`,
		r.Name, r.TriggerType, r.Config, r.Threshold, r.WindowSeconds, r.Action, r.DurationSeconds, boolToInt(r.DeleteMessage),
		r.AlertChannelID, r.CustomMessage, exemptRoles, exemptChannels, r.CommunityID, r.ID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// DeleteAutomodRule deletes a rule and its violation history. It reports whether the rule existed.
func (s *Store) DeleteAutomodRule(communityID int64, name string) (bool, error) {
	rule, err := s.GetAutomodRuleByName(communityID, name)
	if err != nil {
		if err == ErrNotFound {
			return false, nil
		}
		return false, err
	}
	if _, err := s.db.Exec(`DELETE FROM automod_violations WHERE community_id = ? AND rule_id = ?`, communityID, rule.ID); err != nil {
		return false, err
	}
	res, err := s.db.Exec(`DELETE FROM automod_rules WHERE community_id = ? AND id = ?`, communityID, rule.ID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// AddAutomodViolation records one violation.
func (s *Store) AddAutomodViolation(communityID, ruleID, userID, createdAt int64) error {
	_, err := s.db.Exec(`INSERT INTO automod_violations (community_id, rule_id, user_id, created_at) VALUES (?, ?, ?, ?)`,
		communityID, ruleID, userID, createdAt)
	return err
}

// CountAutomodViolations counts a user's violations of one rule since the given time.
func (s *Store) CountAutomodViolations(communityID, ruleID, userID, since int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM automod_violations WHERE community_id = ? AND rule_id = ? AND user_id = ? AND created_at >= ?`,
		communityID, ruleID, userID, since).Scan(&n)
	return n, err
}

// ClearAutomodViolations removes a user's violations of one rule.
func (s *Store) ClearAutomodViolations(communityID, ruleID, userID int64) error {
	_, err := s.db.Exec(`DELETE FROM automod_violations WHERE community_id = ? AND rule_id = ? AND user_id = ?`,
		communityID, ruleID, userID)
	return err
}

// CustomCommand is one custom command.
type CustomCommand struct {
	ID            int64
	CommunityID   int64
	TriggerType   string // startswith, contains, exact, regex
	TriggerText   string
	Response      string
	CaseSensitive bool
	Enabled       bool
	CreatedAt     int64
}

// AddCustomCommand inserts a custom command and sets its ID.
func (s *Store) AddCustomCommand(c *CustomCommand) error {
	res, err := s.db.Exec(`INSERT INTO custom_commands (community_id, trigger_type, trigger_text, response, case_sensitive, enabled, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, c.CommunityID, c.TriggerType, c.TriggerText, c.Response, boolToInt(c.CaseSensitive), boolToInt(c.Enabled), c.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	c.ID = id
	return err
}

// ListCustomCommands returns the enabled and disabled custom commands of a community.
func (s *Store) ListCustomCommands(communityID int64) ([]CustomCommand, error) {
	rows, err := s.db.Query(`SELECT id, community_id, trigger_type, trigger_text, response, case_sensitive, enabled, created_at
		FROM custom_commands WHERE community_id = ? ORDER BY id`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CustomCommand
	for rows.Next() {
		var c CustomCommand
		var cs, en int
		if err := rows.Scan(&c.ID, &c.CommunityID, &c.TriggerType, &c.TriggerText, &c.Response, &cs, &en, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.CaseSensitive = cs != 0
		c.Enabled = en != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCustomCommand returns one custom command of a community.
func (s *Store) GetCustomCommand(communityID, id int64) (*CustomCommand, error) {
	row := s.db.QueryRow(`SELECT id, community_id, trigger_type, trigger_text, response, case_sensitive, enabled, created_at
		FROM custom_commands WHERE community_id = ? AND id = ?`, communityID, id)
	var c CustomCommand
	var cs, en int
	if err := row.Scan(&c.ID, &c.CommunityID, &c.TriggerType, &c.TriggerText, &c.Response, &cs, &en, &c.CreatedAt); err != nil {
		if errorsIsNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.CaseSensitive = cs != 0
	c.Enabled = en != 0
	return &c, nil
}

// UpdateCustomCommand saves the trigger and response of a command. It reports whether the command exists.
func (s *Store) UpdateCustomCommand(communityID, id int64, triggerType, triggerText, response string, caseSensitive bool) (bool, error) {
	res, err := s.db.Exec(`UPDATE custom_commands SET trigger_type = ?, trigger_text = ?, response = ?, case_sensitive = ?
		WHERE community_id = ? AND id = ?`,
		triggerType, triggerText, response, boolToInt(caseSensitive), communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetCustomCommandEnabled turns a custom command on or off. It reports whether the command exists.
func (s *Store) SetCustomCommandEnabled(communityID, id int64, enabled bool) (bool, error) {
	res, err := s.db.Exec(`UPDATE custom_commands SET enabled = ? WHERE community_id = ? AND id = ?`,
		boolToInt(enabled), communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// DeleteCustomCommand removes a custom command scoped to its community.
func (s *Store) DeleteCustomCommand(communityID, id int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM custom_commands WHERE community_id = ? AND id = ?`, communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MemberName remembers names seen for a member.
type MemberName struct {
	CommunityID int64
	UserID      int64
	Username    string
	DisplayName string
	Nickname    string
	HasNickname bool
	UpdatedAt   int64
}

// GetMemberName returns the remembered names of a member, or ErrNotFound.
func (s *Store) GetMemberName(communityID, userID int64) (*MemberName, error) {
	m := &MemberName{CommunityID: communityID, UserID: userID}
	var has int
	err := s.db.QueryRow(`SELECT username, display_name, nickname, has_nickname, updated_at FROM member_names
		WHERE community_id = ? AND user_id = ?`, communityID, userID).
		Scan(&m.Username, &m.DisplayName, &m.Nickname, &has, &m.UpdatedAt)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.HasNickname = has != 0
	return m, nil
}

// RememberUser saves the account username and display name without touching the nickname.
func (s *Store) RememberUser(communityID, userID int64, username, displayName string, now int64) error {
	_, err := s.db.Exec(`INSERT INTO member_names (community_id, user_id, username, display_name, nickname, has_nickname, updated_at)
		VALUES (?, ?, ?, ?, '', 0, ?)
		ON CONFLICT(community_id, user_id) DO UPDATE SET
			username = CASE WHEN excluded.username <> '' THEN excluded.username ELSE member_names.username END,
			display_name = CASE WHEN excluded.display_name <> '' THEN excluded.display_name ELSE member_names.display_name END,
			updated_at = excluded.updated_at`, communityID, userID, username, displayName, now)
	return err
}

// RememberNickname saves the community nickname of a member.
func (s *Store) RememberNickname(communityID, userID int64, nickname string, now int64) error {
	_, err := s.db.Exec(`INSERT INTO member_names (community_id, user_id, nickname, has_nickname, updated_at)
		VALUES (?, ?, ?, 1, ?)
		ON CONFLICT(community_id, user_id) DO UPDATE SET
			nickname = excluded.nickname, has_nickname = 1, updated_at = excluded.updated_at`, communityID, userID, nickname, now)
	return err
}

func errorsIsNoRows(err error) bool { return err == sql.ErrNoRows }
