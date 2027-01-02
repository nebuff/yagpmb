package store

// Reminder is a scheduled reminder for one member in one channel.
type Reminder struct {
	ID          int64
	CommunityID int64
	UserID      int64
	ChannelID   int64
	Message     string
	RemindAt    int64
	CreatedAt   int64
}

// AddReminder saves a reminder and sets its ID.
func (s *Store) AddReminder(r *Reminder) error {
	res, err := s.db.Exec(`INSERT INTO reminders (community_id, user_id, channel_id, message, remind_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, r.CommunityID, r.UserID, r.ChannelID, r.Message, r.RemindAt, r.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	r.ID = id
	return err
}

// DueReminders returns reminders whose time has come.
func (s *Store) DueReminders(now int64) ([]Reminder, error) {
	rows, err := s.db.Query(`SELECT id, community_id, user_id, channel_id, message, remind_at, created_at
		FROM reminders WHERE remind_at <= ? ORDER BY remind_at, id LIMIT 50`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reminder
	for rows.Next() {
		var r Reminder
		if err := rows.Scan(&r.ID, &r.CommunityID, &r.UserID, &r.ChannelID, &r.Message, &r.RemindAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRemindersByUser returns a member's upcoming reminders.
func (s *Store) ListRemindersByUser(communityID, userID int64, limit int) ([]Reminder, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`SELECT id, community_id, user_id, channel_id, message, remind_at, created_at
		FROM reminders WHERE community_id = ? AND user_id = ? ORDER BY remind_at, id LIMIT ?`, communityID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReminders(rows)
}

// ListReminders returns upcoming reminders of a community.
func (s *Store) ListReminders(communityID int64, limit int) ([]Reminder, error) {
	if limit <= 0 {
		limit = 25
	}
	rows, err := s.db.Query(`SELECT id, community_id, user_id, channel_id, message, remind_at, created_at
		FROM reminders WHERE community_id = ? ORDER BY remind_at, id LIMIT ?`, communityID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReminders(rows)
}

func scanReminders(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]Reminder, error) {
	var out []Reminder
	for rows.Next() {
		var r Reminder
		if err := rows.Scan(&r.ID, &r.CommunityID, &r.UserID, &r.ChannelID, &r.Message, &r.RemindAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetReminder returns one reminder of a community.
func (s *Store) GetReminder(communityID, id int64) (*Reminder, error) {
	r := &Reminder{}
	err := s.db.QueryRow(`SELECT id, community_id, user_id, channel_id, message, remind_at, created_at
		FROM reminders WHERE community_id = ? AND id = ?`, communityID, id).
		Scan(&r.ID, &r.CommunityID, &r.UserID, &r.ChannelID, &r.Message, &r.RemindAt, &r.CreatedAt)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return r, err
}

// DeleteReminder removes a reminder from a community.
func (s *Store) DeleteReminder(communityID, id int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM reminders WHERE community_id = ? AND id = ?`, communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ---------------------------------------------------------------------------
// Reputation

// RepConfig holds the reputation settings of a community.
type RepConfig struct {
	CommunityID  int64
	PointsName   string
	CooldownSecs int
	MaxPoints    int
	AdminRoleID  int64
}

// RepLogEntry is one reputation transfer.
type RepLogEntry struct {
	ID           int64
	CommunityID  int64
	SenderID     int64
	SenderName   string
	ReceiverID   int64
	ReceiverName string
	Points       int
	Reason       string
	CreatedAt    int64
}

// GetRepConfig returns the reputation configuration, or defaults when unset.
func (s *Store) GetRepConfig(communityID int64) (*RepConfig, error) {
	c := &RepConfig{CommunityID: communityID, PointsName: "points", CooldownSecs: 1800, MaxPoints: 5}
	err := s.db.QueryRow(`SELECT points_name, cooldown_seconds, max_points, admin_role_id
		FROM rep_configs WHERE community_id = ?`, communityID).
		Scan(&c.PointsName, &c.CooldownSecs, &c.MaxPoints, &c.AdminRoleID)
	if errorsIsNoRows(err) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if c.PointsName == "" {
		c.PointsName = "points"
	}
	return c, nil
}

// SetRepConfig saves the reputation configuration of a community.
func (s *Store) SetRepConfig(c *RepConfig, now int64) error {
	_, err := s.db.Exec(`INSERT INTO rep_configs (community_id, points_name, cooldown_seconds, max_points, admin_role_id, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(community_id) DO UPDATE SET points_name = excluded.points_name, cooldown_seconds = excluded.cooldown_seconds,
			max_points = excluded.max_points, admin_role_id = excluded.admin_role_id, updated_at = excluded.updated_at`,
		c.CommunityID, c.PointsName, c.CooldownSecs, c.MaxPoints, c.AdminRoleID, now)
	return err
}

// AddRepPoints adds delta points to a member and returns the new total.
func (s *Store) AddRepPoints(communityID, userID int64, delta int, now int64) (int, error) {
	_, err := s.db.Exec(`INSERT INTO rep_points (community_id, user_id, points, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(community_id, user_id) DO UPDATE SET points = rep_points.points + excluded.points, updated_at = excluded.updated_at`,
		communityID, userID, delta, now)
	if err != nil {
		return 0, err
	}
	return s.GetRepPoints(communityID, userID)
}

// GetRepPoints returns a member's reputation points.
func (s *Store) GetRepPoints(communityID, userID int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT points FROM rep_points WHERE community_id = ? AND user_id = ?`, communityID, userID).Scan(&n)
	if errorsIsNoRows(err) {
		return 0, nil
	}
	return n, err
}

// RepTop is one row of the reputation leaderboard.
type RepTop struct {
	UserID int64
	Points int
}

// ListRepTop returns the top members by reputation points.
func (s *Store) ListRepTop(communityID int64, limit int) ([]RepTop, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`SELECT user_id, points FROM rep_points WHERE community_id = ? AND points <> 0 ORDER BY points DESC, user_id LIMIT ?`, communityID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RepTop
	for rows.Next() {
		var t RepTop
		if err := rows.Scan(&t.UserID, &t.Points); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AddRepLog stores one reputation transfer.
func (s *Store) AddRepLog(e *RepLogEntry) error {
	res, err := s.db.Exec(`INSERT INTO rep_log (community_id, sender_id, sender_name, receiver_id, receiver_name, points, reason, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.CommunityID, e.SenderID, e.SenderName, e.ReceiverID, e.ReceiverName, e.Points, e.Reason, e.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	e.ID = id
	return err
}

// LastRepTransfer returns the unix time of the last transfer from sender to receiver.
func (s *Store) LastRepTransfer(communityID, senderID, receiverID int64) (int64, error) {
	var ts int64
	err := s.db.QueryRow(`SELECT COALESCE(MAX(created_at), 0) FROM rep_log
		WHERE community_id = ? AND sender_id = ? AND receiver_id = ?`, communityID, senderID, receiverID).Scan(&ts)
	return ts, err
}

// ListRepLog returns the latest transfers involving a member.
func (s *Store) ListRepLog(communityID, userID int64, limit int) ([]RepLogEntry, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`SELECT id, community_id, sender_id, sender_name, receiver_id, receiver_name, points, reason, created_at
		FROM rep_log WHERE community_id = ? AND (receiver_id = ? OR sender_id = ?) ORDER BY id DESC LIMIT ?`, communityID, userID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RepLogEntry
	for rows.Next() {
		var e RepLogEntry
		if err := rows.Scan(&e.ID, &e.CommunityID, &e.SenderID, &e.SenderName, &e.ReceiverID, &e.ReceiverName, &e.Points, &e.Reason, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ResetRepPoints clears all reputation points of a community.
func (s *Store) ResetRepPoints(communityID int64) error {
	_, err := s.db.Exec(`DELETE FROM rep_points WHERE community_id = ?`, communityID)
	return err
}

// ---------------------------------------------------------------------------
// Tickets

// TicketConfig holds the ticket settings of a community.
type TicketConfig struct {
	CommunityID    int64
	StaffRoleID    int64
	CategoryID     int64
	LogChannelID   int64
	PanelChannelID int64
	PanelMessageID int64
	Title          string
	Description    string
}

// Ticket is one opened ticket channel.
type Ticket struct {
	ID          int64
	CommunityID int64
	ChannelID   int64
	UserID      int64
	Username    string
	Subject     string
	CreatedAt   int64
	ClosedAt    int64
	ClosedBy    int64
}

// GetTicketConfig returns the ticket configuration, or defaults when unset.
func (s *Store) GetTicketConfig(communityID int64) (*TicketConfig, error) {
	c := &TicketConfig{CommunityID: communityID, Title: "Support tickets"}
	err := s.db.QueryRow(`SELECT staff_role_id, category_id, log_channel_id, panel_channel_id, panel_message_id, title, description
		FROM ticket_configs WHERE community_id = ?`, communityID).
		Scan(&c.StaffRoleID, &c.CategoryID, &c.LogChannelID, &c.PanelChannelID, &c.PanelMessageID, &c.Title, &c.Description)
	if errorsIsNoRows(err) {
		return c, nil
	}
	return c, err
}

// SetTicketConfig saves the ticket configuration.
func (s *Store) SetTicketConfig(c *TicketConfig, now int64) error {
	_, err := s.db.Exec(`INSERT INTO ticket_configs
		(community_id, staff_role_id, category_id, log_channel_id, panel_channel_id, panel_message_id, title, description, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(community_id) DO UPDATE SET staff_role_id = excluded.staff_role_id, category_id = excluded.category_id,
			log_channel_id = excluded.log_channel_id, panel_channel_id = excluded.panel_channel_id,
			panel_message_id = excluded.panel_message_id, title = excluded.title, description = excluded.description,
			updated_at = excluded.updated_at`,
		c.CommunityID, c.StaffRoleID, c.CategoryID, c.LogChannelID, c.PanelChannelID, c.PanelMessageID, c.Title, c.Description, now)
	return err
}

// CreateTicket stores an open ticket and sets its ID.
func (s *Store) CreateTicket(t *Ticket) error {
	res, err := s.db.Exec(`INSERT INTO tickets (community_id, channel_id, user_id, username, subject, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, t.CommunityID, t.ChannelID, t.UserID, t.Username, t.Subject, t.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	t.ID = id
	return err
}

// GetTicketByChannel returns the ticket in a channel.
func (s *Store) GetTicketByChannel(communityID, channelID int64) (*Ticket, error) {
	t := &Ticket{}
	err := s.db.QueryRow(`SELECT id, community_id, channel_id, user_id, username, subject, created_at, closed_at, closed_by
		FROM tickets WHERE community_id = ? AND channel_id = ?`, communityID, channelID).
		Scan(&t.ID, &t.CommunityID, &t.ChannelID, &t.UserID, &t.Username, &t.Subject, &t.CreatedAt, &t.ClosedAt, &t.ClosedBy)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return t, err
}

// ListTickets returns tickets of a community. When activeOnly is true, closed tickets are skipped.
func (s *Store) ListTickets(communityID int64, activeOnly bool, limit int) ([]Ticket, error) {
	if limit <= 0 {
		limit = 25
	}
	query := `SELECT id, community_id, channel_id, user_id, username, subject, created_at, closed_at, closed_by
		FROM tickets WHERE community_id = ?`
	if activeOnly {
		query += ` AND closed_at = 0`
	}
	query += ` ORDER BY id DESC LIMIT ?`
	rows, err := s.db.Query(query, communityID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Ticket
	for rows.Next() {
		var t Ticket
		if err := rows.Scan(&t.ID, &t.CommunityID, &t.ChannelID, &t.UserID, &t.Username, &t.Subject, &t.CreatedAt, &t.ClosedAt, &t.ClosedBy); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CloseTicket marks a ticket closed.
func (s *Store) CloseTicket(communityID, id, closedBy, closedAt int64) (bool, error) {
	res, err := s.db.Exec(`UPDATE tickets SET closed_at = ?, closed_by = ? WHERE community_id = ? AND id = ? AND closed_at = 0`,
		closedAt, closedBy, communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ---------------------------------------------------------------------------
// Verification

// VerificationConfig holds the verification panel settings of a community.
type VerificationConfig struct {
	CommunityID int64
	RoleID      int64
	ChannelID   int64
	MessageID   int64
	Title       string
	Description string
}

// GetVerificationConfig returns the verification settings or defaults.
func (s *Store) GetVerificationConfig(communityID int64) (*VerificationConfig, error) {
	c := &VerificationConfig{CommunityID: communityID, Title: "Verification", Description: "Click the button to verify and get access."}
	err := s.db.QueryRow(`SELECT role_id, channel_id, message_id, title, description FROM verification_configs WHERE community_id = ?`, communityID).
		Scan(&c.RoleID, &c.ChannelID, &c.MessageID, &c.Title, &c.Description)
	if errorsIsNoRows(err) {
		return c, nil
	}
	return c, err
}

// SetVerificationConfig saves the verification settings.
func (s *Store) SetVerificationConfig(c *VerificationConfig, now int64) error {
	_, err := s.db.Exec(`INSERT INTO verification_configs (community_id, role_id, channel_id, message_id, title, description, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(community_id) DO UPDATE SET role_id = excluded.role_id, channel_id = excluded.channel_id,
			message_id = excluded.message_id, title = excluded.title, description = excluded.description, updated_at = excluded.updated_at`,
		c.CommunityID, c.RoleID, c.ChannelID, c.MessageID, c.Title, c.Description, now)
	return err
}

// ---------------------------------------------------------------------------
// Voice roles

// VoiceRole grants a role while a member is in one voice channel.
type VoiceRole struct {
	CommunityID int64
	ChannelID   int64
	RoleID      int64
	CreatedAt   int64
}

// AddVoiceRole adds a voice role rule. It reports false when it already exists.
func (s *Store) AddVoiceRole(v *VoiceRole) (bool, error) {
	res, err := s.db.Exec(`INSERT OR IGNORE INTO voiceroles (community_id, channel_id, role_id, created_at) VALUES (?, ?, ?, ?)`,
		v.CommunityID, v.ChannelID, v.RoleID, v.CreatedAt)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RemoveVoiceRole removes a voice role rule.
func (s *Store) RemoveVoiceRole(communityID, channelID, roleID int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM voiceroles WHERE community_id = ? AND channel_id = ? AND role_id = ?`, communityID, channelID, roleID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListVoiceRoles returns the voice role rules of a community.
func (s *Store) ListVoiceRoles(communityID int64) ([]VoiceRole, error) {
	rows, err := s.db.Query(`SELECT community_id, channel_id, role_id, created_at FROM voiceroles WHERE community_id = ? ORDER BY channel_id, role_id`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VoiceRole
	for rows.Next() {
		var v VoiceRole
		if err := rows.Scan(&v.CommunityID, &v.ChannelID, &v.RoleID, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// VoiceRolesForChannel returns the voice roles granted for one voice channel.
func (s *Store) VoiceRolesForChannel(communityID, channelID int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT role_id FROM voiceroles WHERE community_id = ? AND channel_id = ?`, communityID, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Server stats counters

// StatCounter is one channel renamed with a live statistic.
type StatCounter struct {
	ID          int64
	CommunityID int64
	ChannelID   int64
	Kind        string
	Template    string
	UpdatedAt   int64
}

// AddStatCounter inserts or replaces a counter for a channel.
func (s *Store) AddStatCounter(c *StatCounter) error {
	_, err := s.db.Exec(`INSERT INTO stat_counters (community_id, channel_id, kind, template, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(community_id, channel_id) DO UPDATE SET kind = excluded.kind, template = excluded.template`,
		c.CommunityID, c.ChannelID, c.Kind, c.Template, c.UpdatedAt)
	return err
}

// RemoveStatCounter removes the counter of one channel.
func (s *Store) RemoveStatCounter(communityID, channelID int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM stat_counters WHERE community_id = ? AND channel_id = ?`, communityID, channelID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListStatCounters returns the counters of a community.
func (s *Store) ListStatCounters(communityID int64) ([]StatCounter, error) {
	rows, err := s.db.Query(`SELECT id, community_id, channel_id, kind, template, updated_at FROM stat_counters WHERE community_id = ? ORDER BY id`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StatCounter
	for rows.Next() {
		var c StatCounter
		if err := rows.Scan(&c.ID, &c.CommunityID, &c.ChannelID, &c.Kind, &c.Template, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetStatCounterUpdated records when a counter was last updated.
func (s *Store) SetStatCounterUpdated(id, now int64) error {
	_, err := s.db.Exec(`UPDATE stat_counters SET updated_at = ? WHERE id = ?`, now, id)
	return err
}

// BumpMessageStat adds one to the message count of a community on a day.
func (s *Store) BumpMessageStat(communityID int64, day string) error {
	_, err := s.db.Exec(`INSERT INTO message_stats (community_id, day, count) VALUES (?, ?, 1)
		ON CONFLICT(community_id, day) DO UPDATE SET count = count + 1`, communityID, day)
	return err
}

// GetMessageStat returns the message count of a community on a day.
func (s *Store) GetMessageStat(communityID int64, day string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT count FROM message_stats WHERE community_id = ? AND day = ?`, communityID, day).Scan(&n)
	if errorsIsNoRows(err) {
		return 0, nil
	}
	return n, err
}

// ---------------------------------------------------------------------------
// Feeds

// Feed is one RSS/Atom/YouTube feed announcement subscription.
type Feed struct {
	ID          int64
	CommunityID int64
	ChannelID   int64
	URL         string
	Kind        string
	Name        string
	LastID      string
	CreatedAt   int64
	UpdatedAt   int64
}

// AddFeed inserts a feed and sets its ID.
func (s *Store) AddFeed(f *Feed) error {
	res, err := s.db.Exec(`INSERT INTO feeds (community_id, channel_id, url, kind, name, last_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, f.CommunityID, f.ChannelID, f.URL, f.Kind, f.Name, f.LastID, f.CreatedAt, f.UpdatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	f.ID = id
	return err
}

// GetFeed returns one feed of a community.
func (s *Store) GetFeed(communityID, id int64) (*Feed, error) {
	f := &Feed{}
	err := s.db.QueryRow(`SELECT id, community_id, channel_id, url, kind, name, last_id, created_at, updated_at
		FROM feeds WHERE community_id = ? AND id = ?`, communityID, id).
		Scan(&f.ID, &f.CommunityID, &f.ChannelID, &f.URL, &f.Kind, &f.Name, &f.LastID, &f.CreatedAt, &f.UpdatedAt)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return f, err
}

// ListFeeds returns all feeds of a community.
func (s *Store) ListFeeds(communityID int64) ([]Feed, error) {
	rows, err := s.db.Query(`SELECT id, community_id, channel_id, url, kind, name, last_id, created_at, updated_at
		FROM feeds WHERE community_id = ? ORDER BY id`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Feed
	for rows.Next() {
		var f Feed
		if err := rows.Scan(&f.ID, &f.CommunityID, &f.ChannelID, &f.URL, &f.Kind, &f.Name, &f.LastID, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ListAllFeeds returns every feed of every community, for the poller.
func (s *Store) ListAllFeeds() ([]Feed, error) {
	rows, err := s.db.Query(`SELECT id, community_id, channel_id, url, kind, name, last_id, created_at, updated_at FROM feeds ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Feed
	for rows.Next() {
		var f Feed
		if err := rows.Scan(&f.ID, &f.CommunityID, &f.ChannelID, &f.URL, &f.Kind, &f.Name, &f.LastID, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// SetFeedState saves the last seen item ID of a feed.
func (s *Store) SetFeedState(id int64, lastID string, now int64) error {
	_, err := s.db.Exec(`UPDATE feeds SET last_id = ?, updated_at = ? WHERE id = ?`, lastID, now, id)
	return err
}

// DeleteFeed removes a feed.
func (s *Store) DeleteFeed(communityID, id int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM feeds WHERE community_id = ? AND id = ?`, communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ---------------------------------------------------------------------------
// Trivia

// TriviaScore is one member's trivia record.
type TriviaScore struct {
	CommunityID int64
	UserID      int64
	Username    string
	Score       int
	Correct     int
	Incorrect   int
	Streak      int
	MaxStreak   int
}

// GetTriviaScore returns a member's trivia score (zero when absent).
func (s *Store) GetTriviaScore(communityID, userID int64) (*TriviaScore, error) {
	t := &TriviaScore{CommunityID: communityID, UserID: userID}
	err := s.db.QueryRow(`SELECT username, score, correct, incorrect, streak, max_streak
		FROM trivia_scores WHERE community_id = ? AND user_id = ?`, communityID, userID).
		Scan(&t.Username, &t.Score, &t.Correct, &t.Incorrect, &t.Streak, &t.MaxStreak)
	if errorsIsNoRows(err) {
		return t, nil
	}
	return t, err
}

// RecordTriviaAnswer updates a member's score after an answer.
func (s *Store) RecordTriviaAnswer(communityID, userID int64, username string, correct bool) (*TriviaScore, error) {
	t, err := s.GetTriviaScore(communityID, userID)
	if err != nil {
		return nil, err
	}
	if username != "" {
		t.Username = username
	}
	if correct {
		t.Correct++
		t.Score += 10 + t.Streak*2
		t.Streak++
		if t.Streak > t.MaxStreak {
			t.MaxStreak = t.Streak
		}
	} else {
		t.Incorrect++
		t.Streak = 0
		t.Score -= 5
		if t.Score < 0 {
			t.Score = 0
		}
	}
	_, err = s.db.Exec(`INSERT INTO trivia_scores (community_id, user_id, username, score, correct, incorrect, streak, max_streak)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(community_id, user_id) DO UPDATE SET username = excluded.username, score = excluded.score,
			correct = excluded.correct, incorrect = excluded.incorrect, streak = excluded.streak, max_streak = excluded.max_streak`,
		t.CommunityID, t.UserID, t.Username, t.Score, t.Correct, t.Incorrect, t.Streak, t.MaxStreak)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// ListTriviaScores returns the leaderboard of a community, highest score first.
func (s *Store) ListTriviaScores(communityID int64, limit int) ([]TriviaScore, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`SELECT community_id, user_id, username, score, correct, incorrect, streak, max_streak
		FROM trivia_scores WHERE community_id = ? ORDER BY score DESC, correct DESC, user_id LIMIT ?`, communityID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TriviaScore
	for rows.Next() {
		var t TriviaScore
		if err := rows.Scan(&t.CommunityID, &t.UserID, &t.Username, &t.Score, &t.Correct, &t.Incorrect, &t.Streak, &t.MaxStreak); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ResetTriviaScores clears the leaderboard of a community.
func (s *Store) ResetTriviaScores(communityID int64) error {
	_, err := s.db.Exec(`DELETE FROM trivia_scores WHERE community_id = ?`, communityID)
	return err
}

// ---------------------------------------------------------------------------
// Moderation extras

// UpdateWarning changes the reason of a warning. It reports whether it exists.
func (s *Store) UpdateWarning(communityID, id int64, reason string) (bool, error) {
	res, err := s.db.Exec(`UPDATE warnings SET reason = ? WHERE community_id = ? AND id = ?`, reason, communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// WarningCount is one member's warning count for the leaderboard.
type WarningCount struct {
	UserID int64
	Count  int
}

// ListTopWarnings returns members with the most warnings.
func (s *Store) ListTopWarnings(communityID int64, limit int) ([]WarningCount, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`SELECT user_id, COUNT(*) AS n FROM warnings WHERE community_id = ? GROUP BY user_id ORDER BY n DESC, user_id LIMIT ?`, communityID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WarningCount
	for rows.Next() {
		var w WarningCount
		if err := rows.Scan(&w.UserID, &w.Count); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// UpdateModLogReason changes the reason of a mod log entry and returns the entry.
func (s *Store) UpdateModLogReason(communityID, id int64, reason string) (*ModLogEntry, error) {
	res, err := s.db.Exec(`UPDATE mod_log SET reason = ? WHERE community_id = ? AND id = ?`, reason, communityID, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	e := &ModLogEntry{}
	err = s.db.QueryRow(`SELECT id, community_id, action, user_id, user_name, moderator_id, moderator_name, reason,
		duration_seconds, expires_at, created_at FROM mod_log WHERE community_id = ? AND id = ?`, communityID, id).
		Scan(&e.ID, &e.CommunityID, &e.Action, &e.UserID, &e.UserName, &e.ModeratorID, &e.ModeratorName,
			&e.Reason, &e.DurationSeconds, &e.ExpiresAt, &e.CreatedAt)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return e, err
}

// CountWarnings returns how many warnings a member has in a community.
func (s *Store) CountWarnings(communityID, userID int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM warnings WHERE community_id = ? AND user_id = ?`, communityID, userID).Scan(&n)
	return n, err
}

// ---------------------------------------------------------------------------
// Member name history

// HistoryEntry is one saved name value of a member.
type HistoryEntry struct {
	ID        int64
	UserID    int64
	Kind      string
	Value     string
	ChangedAt int64
}

// AddMemberHistory appends a name history entry.
func (s *Store) AddMemberHistory(communityID, userID int64, kind, value string, now int64) error {
	if value == "" {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO member_history (community_id, user_id, kind, value, changed_at) VALUES (?, ?, ?, ?, ?)`,
		communityID, userID, kind, value, now)
	return err
}

// DeletedMessage is one saved copy of a deleted message.
type DeletedMessage struct {
	ID          int64
	CommunityID int64
	ChannelID   int64
	MessageID   int64
	AuthorID    int64
	AuthorName  string
	Content     string
	DeletedAt   int64
}

// AddDeletedMessage saves a deleted message for the undelete command.
func (s *Store) AddDeletedMessage(m *DeletedMessage) error {
	res, err := s.db.Exec(`INSERT INTO deleted_messages (community_id, channel_id, message_id, author_id, author_name, content, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, m.CommunityID, m.ChannelID, m.MessageID, m.AuthorID, m.AuthorName, m.Content, m.DeletedAt)
	if err != nil {
		return err
	}
	m.ID, err = res.LastInsertId()
	if err == nil {
		// Keep the table small: only the newest 5000 rows are useful.
		_, _ = s.db.Exec(`DELETE FROM deleted_messages WHERE id NOT IN (SELECT id FROM deleted_messages ORDER BY id DESC LIMIT 5000)`)
	}
	return err
}

// ListDeletedMessages returns the newest deleted messages of a community, optionally by one channel.
func (s *Store) ListDeletedMessages(communityID, channelID int64, limit int) ([]DeletedMessage, error) {
	if limit <= 0 {
		limit = 10
	}
	var (
		rows interface {
			Next() bool
			Scan(...any) error
			Err() error
			Close() error
		}
		err error
	)
	if channelID != 0 {
		rows, err = s.db.Query(`SELECT id, community_id, channel_id, message_id, author_id, author_name, content, deleted_at
			FROM deleted_messages WHERE community_id = ? AND channel_id = ? ORDER BY id DESC LIMIT ?`, communityID, channelID, limit)
	} else {
		rows, err = s.db.Query(`SELECT id, community_id, channel_id, message_id, author_id, author_name, content, deleted_at
			FROM deleted_messages WHERE community_id = ? ORDER BY id DESC LIMIT ?`, communityID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeletedMessage
	for rows.Next() {
		var m DeletedMessage
		if err := rows.Scan(&m.ID, &m.CommunityID, &m.ChannelID, &m.MessageID, &m.AuthorID, &m.AuthorName, &m.Content, &m.DeletedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteDeletedMessage removes one saved deleted message row.
func (s *Store) DeleteDeletedMessage(communityID, id int64) error {
	_, err := s.db.Exec(`DELETE FROM deleted_messages WHERE community_id = ? AND id = ?`, communityID, id)
	return err
}

// ListMemberHistory returns the latest name history entries of a member.
func (s *Store) ListMemberHistory(communityID, userID int64, kind string, limit int) ([]HistoryEntry, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT id, user_id, kind, value, changed_at FROM member_history
		WHERE community_id = ? AND user_id = ? AND kind = ? ORDER BY id DESC LIMIT ?`, communityID, userID, kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HistoryEntry
	for rows.Next() {
		var h HistoryEntry
		if err := rows.Scan(&h.ID, &h.UserID, &h.Kind, &h.Value, &h.ChangedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
