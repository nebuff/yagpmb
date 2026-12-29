package store

import "encoding/json"

// Giveaway is one giveaway message and its current state. EndedAt is 0 while
// the giveaway is active. Winners holds the user IDs of the current winners.
type Giveaway struct {
	ID             int64
	CommunityID    int64
	ChannelID      int64
	MessageID      int64
	Prize          string
	Description    string
	WinnerCount    int
	RequiredRoleID int64
	HostID         int64
	HostName       string
	EndsAt         int64
	CreatedAt      int64
	EndedAt        int64
	Winners        []int64
}

// GiveawayEntry is one member who entered a giveaway.
type GiveawayEntry struct {
	GiveawayID int64
	UserID     int64
	Username   string
	EnteredAt  int64
}

func encodeGiveawayWinners(ids []int64) string {
	if len(ids) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func decodeGiveawayWinners(raw string) []int64 {
	if raw == "" {
		return nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil
	}
	return ids
}

const giveawayCols = `id, community_id, channel_id, message_id, prize, description, winner_count,
	required_role_id, host_id, host_name, ends_at, created_at, ended_at, winners`

func scanGiveaway(scanner interface{ Scan(...any) error }) (*Giveaway, error) {
	var g Giveaway
	var winnersRaw string
	err := scanner.Scan(&g.ID, &g.CommunityID, &g.ChannelID, &g.MessageID, &g.Prize, &g.Description,
		&g.WinnerCount, &g.RequiredRoleID, &g.HostID, &g.HostName, &g.EndsAt, &g.CreatedAt, &g.EndedAt, &winnersRaw)
	if err != nil {
		return nil, err
	}
	g.Winners = decodeGiveawayWinners(winnersRaw)
	return &g, nil
}

// CreateGiveaway inserts a giveaway and sets its ID.
func (s *Store) CreateGiveaway(g *Giveaway) error {
	res, err := s.db.Exec(`INSERT INTO giveaways
		(community_id, channel_id, message_id, prize, description, winner_count, required_role_id, host_id, host_name, ends_at, created_at, ended_at, winners)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.CommunityID, g.ChannelID, g.MessageID, g.Prize, g.Description, g.WinnerCount, g.RequiredRoleID,
		g.HostID, g.HostName, g.EndsAt, g.CreatedAt, g.EndedAt, encodeGiveawayWinners(g.Winners))
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	g.ID = id
	return err
}

// GetGiveaway finds a giveaway by community and ID.
func (s *Store) GetGiveaway(communityID, id int64) (*Giveaway, error) {
	row := s.db.QueryRow(`SELECT `+giveawayCols+` FROM giveaways WHERE community_id = ? AND id = ?`, communityID, id)
	g, err := scanGiveaway(row)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return g, err
}

// ListGiveaways returns all giveaways of a community, newest first.
func (s *Store) ListGiveaways(communityID int64) ([]Giveaway, error) {
	rows, err := s.db.Query(`SELECT `+giveawayCols+` FROM giveaways WHERE community_id = ? ORDER BY id DESC`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Giveaway
	for rows.Next() {
		g, err := scanGiveaway(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// DueGiveaways returns active giveaways whose end time has passed.
func (s *Store) DueGiveaways(now int64) ([]Giveaway, error) {
	rows, err := s.db.Query(`SELECT `+giveawayCols+` FROM giveaways WHERE ended_at = 0 AND ends_at <= ? ORDER BY ends_at, id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Giveaway
	for rows.Next() {
		g, err := scanGiveaway(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// SetGiveawayMessage saves the message ID of a giveaway after it is posted.
func (s *Store) SetGiveawayMessage(communityID, id, messageID int64) error {
	_, err := s.db.Exec(`UPDATE giveaways SET message_id = ? WHERE community_id = ? AND id = ?`, messageID, communityID, id)
	return err
}

// AddGiveawayEntry adds a member to a giveaway. It reports false when the
// member had already entered.
func (s *Store) AddGiveawayEntry(giveawayID, userID int64, username string, now int64) (bool, error) {
	res, err := s.db.Exec(`INSERT OR IGNORE INTO giveaway_entries (giveaway_id, user_id, username, entered_at) VALUES (?, ?, ?, ?)`,
		giveawayID, userID, username, now)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListGiveawayEntries returns the entries of a giveaway in entry order.
func (s *Store) ListGiveawayEntries(giveawayID int64) ([]GiveawayEntry, error) {
	rows, err := s.db.Query(`SELECT giveaway_id, user_id, username, entered_at FROM giveaway_entries WHERE giveaway_id = ? ORDER BY entered_at, user_id`, giveawayID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GiveawayEntry
	for rows.Next() {
		var e GiveawayEntry
		if err := rows.Scan(&e.GiveawayID, &e.UserID, &e.Username, &e.EnteredAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// CountGiveawayEntries returns how many members entered a giveaway.
func (s *Store) CountGiveawayEntries(giveawayID int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM giveaway_entries WHERE giveaway_id = ?`, giveawayID).Scan(&n)
	return n, err
}

// EndGiveaway marks an active giveaway as ended and saves its winners. It
// reports false when the giveaway was already ended or does not exist.
func (s *Store) EndGiveaway(communityID, id int64, winners []int64, endedAt int64) (bool, error) {
	res, err := s.db.Exec(`UPDATE giveaways SET winners = ?, ended_at = ? WHERE community_id = ? AND id = ? AND ended_at = 0`,
		encodeGiveawayWinners(winners), endedAt, communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetGiveawayWinners replaces the winners of an ended giveaway. It reports
// false when the giveaway is missing or still active.
func (s *Store) SetGiveawayWinners(communityID, id int64, winners []int64) (bool, error) {
	res, err := s.db.Exec(`UPDATE giveaways SET winners = ? WHERE community_id = ? AND id = ? AND ended_at > 0`,
		encodeGiveawayWinners(winners), communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// DeleteGiveaway removes a giveaway and its entries.
func (s *Store) DeleteGiveaway(communityID, id int64) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM giveaway_entries WHERE giveaway_id IN
		(SELECT id FROM giveaways WHERE community_id = ? AND id = ?)`, communityID, id); err != nil {
		return false, err
	}
	res, err := tx.Exec(`DELETE FROM giveaways WHERE community_id = ? AND id = ?`, communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return n > 0, nil
}
