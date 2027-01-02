package store

import (
	"database/sql"
	"errors"
)

// LevelConfig holds the leveling settings of a community.
type LevelConfig struct {
	CommunityID     int64
	AnnounceChannel int64
	Announce        bool
	CooldownSecs    int
	MinXP           int
	MaxXP           int
}

// DefaultLevelConfig returns the default leveling settings for a community.
func DefaultLevelConfig(communityID int64) *LevelConfig {
	return &LevelConfig{
		CommunityID:  communityID,
		Announce:     true,
		CooldownSecs: 60,
		MinXP:        15,
		MaxXP:        25,
	}
}

// GetLevelConfig returns the saved leveling settings, or defaults when unset.
func (s *Store) GetLevelConfig(communityID int64) (*LevelConfig, error) {
	c := DefaultLevelConfig(communityID)
	var announce int
	err := s.db.QueryRow(`SELECT announce_channel, announce, cooldown_secs, min_xp, max_xp FROM level_configs WHERE community_id = ?`, communityID).
		Scan(&c.AnnounceChannel, &announce, &c.CooldownSecs, &c.MinXP, &c.MaxXP)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	c.Announce = announce != 0
	return c, nil
}

// SetLevelConfig saves the leveling settings.
func (s *Store) SetLevelConfig(c *LevelConfig, now int64) error {
	announce := 0
	if c.Announce {
		announce = 1
	}
	_, err := s.db.Exec(`INSERT INTO level_configs (community_id, announce_channel, announce, cooldown_secs, min_xp, max_xp, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(community_id) DO UPDATE SET announce_channel = excluded.announce_channel, announce = excluded.announce,
			cooldown_secs = excluded.cooldown_secs, min_xp = excluded.min_xp, max_xp = excluded.max_xp, updated_at = excluded.updated_at`,
		c.CommunityID, c.AnnounceChannel, announce, c.CooldownSecs, c.MinXP, c.MaxXP, now)
	return err
}

// LevelRow is one member's saved leveling progress.
type LevelRow struct {
	CommunityID int64
	UserID      int64
	Username    string
	XP          int
	Messages    int
	LastXPAt    int64
	UpdatedAt   int64
}

func scanLevelRow(row interface{ Scan(...any) error }) (*LevelRow, error) {
	var r LevelRow
	err := row.Scan(&r.CommunityID, &r.UserID, &r.Username, &r.XP, &r.Messages, &r.LastXPAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// GetLevel returns a member's leveling row. When the member has no row yet it
// returns a zero row instead of an error.
func (s *Store) GetLevel(communityID, userID int64) (*LevelRow, error) {
	r, err := scanLevelRow(s.db.QueryRow(`SELECT community_id, user_id, username, xp, messages, last_xp_at, updated_at
		FROM levels WHERE community_id = ? AND user_id = ?`, communityID, userID))
	if errors.Is(err, ErrNotFound) {
		return &LevelRow{CommunityID: communityID, UserID: userID}, nil
	}
	return r, err
}

// AddLevelXP adds XP and one message to a member's row and returns the new row.
func (s *Store) AddLevelXP(communityID, userID int64, username string, xp int, now int64) (*LevelRow, error) {
	_, err := s.db.Exec(`INSERT INTO levels (community_id, user_id, username, xp, messages, last_xp_at, updated_at)
		VALUES (?, ?, ?, ?, 1, ?, ?)
		ON CONFLICT(community_id, user_id) DO UPDATE SET
			username = excluded.username,
			xp = levels.xp + excluded.xp,
			messages = levels.messages + 1,
			last_xp_at = excluded.last_xp_at,
			updated_at = excluded.updated_at`,
		communityID, userID, username, xp, now, now)
	if err != nil {
		return nil, err
	}
	return s.GetLevel(communityID, userID)
}

// ListLevels returns the top leveling rows of a community.
func (s *Store) ListLevels(communityID int64, limit int) ([]LevelRow, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`SELECT community_id, user_id, username, xp, messages, last_xp_at, updated_at
		FROM levels WHERE community_id = ? AND xp > 0 ORDER BY xp DESC, user_id LIMIT ?`, communityID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LevelRow
	for rows.Next() {
		r, err := scanLevelRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ListAllLevels returns every leveling row of a community, used to find XP positions.
func (s *Store) ListAllLevels(communityID int64) ([]LevelRow, error) {
	rows, err := s.db.Query(`SELECT community_id, user_id, username, xp, messages, last_xp_at, updated_at
		FROM levels WHERE community_id = ? ORDER BY xp DESC, user_id`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LevelRow
	for rows.Next() {
		r, err := scanLevelRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ResetLevels clears every leveling row of a community.
func (s *Store) ResetLevels(communityID int64) error {
	_, err := s.db.Exec(`DELETE FROM levels WHERE community_id = ?`, communityID)
	return err
}

// LevelRank returns the 1-based rank of a member by XP, or 0 when the member
// has no XP.
func (s *Store) LevelRank(communityID, userID int64) (int, error) {
	row, err := s.GetLevel(communityID, userID)
	if err != nil {
		return 0, err
	}
	if row.XP <= 0 {
		return 0, nil
	}
	var ahead int
	err = s.db.QueryRow(`SELECT COUNT(*) FROM levels WHERE community_id = ? AND xp > ?`, communityID, row.XP).Scan(&ahead)
	if err != nil {
		return 0, err
	}
	return ahead + 1, nil
}
