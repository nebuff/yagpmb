package store

import "database/sql"

// Warning is a saved warning.
type Warning struct {
	ID            int64
	CommunityID   int64
	UserID        int64
	ModeratorID   int64
	ModeratorName string
	Reason        string
	CreatedAt     int64
}

// AddWarning stores a warning and returns its ID.
func (s *Store) AddWarning(w *Warning) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO warnings (community_id, user_id, moderator_id, moderator_name, reason, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, w.CommunityID, w.UserID, w.ModeratorID, w.ModeratorName, w.Reason, w.CreatedAt)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	w.ID = id
	return id, err
}

// ListWarnings returns a user's warnings, newest first.
func (s *Store) ListWarnings(communityID, userID int64) ([]Warning, error) {
	rows, err := s.db.Query(`SELECT id, community_id, user_id, moderator_id, moderator_name, reason, created_at
		FROM warnings WHERE community_id = ? AND user_id = ? ORDER BY id DESC`, communityID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Warning
	for rows.Next() {
		var w Warning
		if err := rows.Scan(&w.ID, &w.CommunityID, &w.UserID, &w.ModeratorID, &w.ModeratorName, &w.Reason, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// GetWarning returns one warning from a community.
func (s *Store) GetWarning(communityID, id int64) (*Warning, error) {
	w := &Warning{}
	err := s.db.QueryRow(`SELECT id, community_id, user_id, moderator_id, moderator_name, reason, created_at
		FROM warnings WHERE community_id = ? AND id = ?`, communityID, id).
		Scan(&w.ID, &w.CommunityID, &w.UserID, &w.ModeratorID, &w.ModeratorName, &w.Reason, &w.CreatedAt)
	if err != nil {
		return nil, err
	}
	return w, nil
}

// DeleteWarning deletes one warning and returns it. It returns ErrNotFound when missing.
func (s *Store) DeleteWarning(communityID, id int64) (*Warning, error) {
	w, err := s.GetWarning(communityID, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(`DELETE FROM warnings WHERE community_id = ? AND id = ?`, communityID, id); err != nil {
		return nil, err
	}
	return w, nil
}

// ClearWarnings deletes all warnings of a user and returns how many were deleted.
func (s *Store) ClearWarnings(communityID, userID int64) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM warnings WHERE community_id = ? AND user_id = ?`, communityID, userID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// Note is a saved moderator note.
type Note struct {
	ID            int64
	CommunityID   int64
	UserID        int64
	ModeratorID   int64
	ModeratorName string
	Text          string
	CreatedAt     int64
}

// AddNote stores a note and returns its ID.
func (s *Store) AddNote(n *Note) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO notes (community_id, user_id, moderator_id, moderator_name, text, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, n.CommunityID, n.UserID, n.ModeratorID, n.ModeratorName, n.Text, n.CreatedAt)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	n.ID = id
	return id, err
}

// ListNotes returns a user's notes, newest first.
func (s *Store) ListNotes(communityID, userID int64) ([]Note, error) {
	rows, err := s.db.Query(`SELECT id, community_id, user_id, moderator_id, moderator_name, text, created_at
		FROM notes WHERE community_id = ? AND user_id = ? ORDER BY id DESC`, communityID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.CommunityID, &n.UserID, &n.ModeratorID, &n.ModeratorName, &n.Text, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// GetNote returns one note from a community.
func (s *Store) GetNote(communityID, id int64) (*Note, error) {
	n := &Note{}
	err := s.db.QueryRow(`SELECT id, community_id, user_id, moderator_id, moderator_name, text, created_at
		FROM notes WHERE community_id = ? AND id = ?`, communityID, id).
		Scan(&n.ID, &n.CommunityID, &n.UserID, &n.ModeratorID, &n.ModeratorName, &n.Text, &n.CreatedAt)
	if err != nil {
		return nil, err
	}
	return n, nil
}

// DeleteNote deletes one note and returns it. It returns ErrNotFound when missing.
func (s *Store) DeleteNote(communityID, id int64) (*Note, error) {
	n, err := s.GetNote(communityID, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(`DELETE FROM notes WHERE community_id = ? AND id = ?`, communityID, id); err != nil {
		return nil, err
	}
	return n, nil
}

// ModLogEntry is one moderation action.
type ModLogEntry struct {
	ID              int64
	CommunityID     int64
	Action          string
	UserID          int64
	UserName        string
	ModeratorID     int64
	ModeratorName   string
	Reason          string
	DurationSeconds int64
	ExpiresAt       int64
	CreatedAt       int64
}

// AddModLog stores a mod log entry and sets its ID.
func (s *Store) AddModLog(e *ModLogEntry) error {
	res, err := s.db.Exec(`INSERT INTO mod_log
		(community_id, action, user_id, user_name, moderator_id, moderator_name, reason, duration_seconds, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.CommunityID, e.Action, e.UserID, e.UserName, e.ModeratorID, e.ModeratorName, e.Reason,
		e.DurationSeconds, e.ExpiresAt, e.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	e.ID = id
	return err
}

// ListModLog returns recent mod log entries, newest first. userID 0 returns all users.
func (s *Store) ListModLog(communityID, userID int64, limit int) ([]ModLogEntry, error) {
	if limit <= 0 {
		limit = 10
	}
	var (
		rows *sql.Rows
		err  error
	)
	if userID > 0 {
		rows, err = s.db.Query(`SELECT id, community_id, action, user_id, user_name, moderator_id, moderator_name, reason,
			duration_seconds, expires_at, created_at FROM mod_log WHERE community_id = ? AND user_id = ? ORDER BY id DESC LIMIT ?`,
			communityID, userID, limit)
	} else {
		rows, err = s.db.Query(`SELECT id, community_id, action, user_id, user_name, moderator_id, moderator_name, reason,
			duration_seconds, expires_at, created_at FROM mod_log WHERE community_id = ? ORDER BY id DESC LIMIT ?`,
			communityID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ModLogEntry
	for rows.Next() {
		var e ModLogEntry
		if err := rows.Scan(&e.ID, &e.CommunityID, &e.Action, &e.UserID, &e.UserName, &e.ModeratorID, &e.ModeratorName,
			&e.Reason, &e.DurationSeconds, &e.ExpiresAt, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// TimedBan is a ban that ends when ExpiresAt is reached.
type TimedBan struct {
	ID            int64
	CommunityID   int64
	UserID        int64
	UserName      string
	ModeratorID   int64
	ModeratorName string
	Reason        string
	ExpiresAt     int64
	CreatedAt     int64
	LastError     string
}

// AddTimedBan stores a pending unban and sets its ID.
func (s *Store) AddTimedBan(b *TimedBan) error {
	res, err := s.db.Exec(`INSERT INTO timed_bans
		(community_id, user_id, user_name, moderator_id, moderator_name, reason, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		b.CommunityID, b.UserID, b.UserName, b.ModeratorID, b.ModeratorName, b.Reason, b.ExpiresAt, b.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	b.ID = id
	return err
}

// DueTimedBans returns timed bans whose expiry is at or before now.
func (s *Store) DueTimedBans(now int64) ([]TimedBan, error) {
	rows, err := s.db.Query(`SELECT id, community_id, user_id, user_name, moderator_id, moderator_name, reason, expires_at, created_at, last_error
		FROM timed_bans WHERE expires_at <= ? ORDER BY expires_at LIMIT 50`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TimedBan
	for rows.Next() {
		var b TimedBan
		if err := rows.Scan(&b.ID, &b.CommunityID, &b.UserID, &b.UserName, &b.ModeratorID, &b.ModeratorName, &b.Reason,
			&b.ExpiresAt, &b.CreatedAt, &b.LastError); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// DeleteTimedBan removes a pending unban.
func (s *Store) DeleteTimedBan(id int64) error {
	_, err := s.db.Exec(`DELETE FROM timed_bans WHERE id = ?`, id)
	return err
}

// DeleteTimedBansForUser removes all pending unbans for a user.
func (s *Store) DeleteTimedBansForUser(communityID, userID int64) error {
	_, err := s.db.Exec(`DELETE FROM timed_bans WHERE community_id = ? AND user_id = ?`, communityID, userID)
	return err
}

// SetTimedBanError remembers the last unban error for a pending timed ban.
func (s *Store) SetTimedBanError(id int64, message string) error {
	_, err := s.db.Exec(`UPDATE timed_bans SET last_error = ? WHERE id = ?`, message, id)
	return err
}
