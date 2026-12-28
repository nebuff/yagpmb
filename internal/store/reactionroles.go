package store

// ReactionRoleGroup is one role menu message with emoji → role options.
type ReactionRoleGroup struct {
	ID          int64
	CommunityID int64
	Name        string
	ChannelID   int64
	MessageID   int64
	Title       string
	Description string
	Exclusive   bool
	CreatedAt   int64
}

// ReactionRoleOption is one emoji → role pair in a role menu.
type ReactionRoleOption struct {
	ID      int64
	GroupID int64
	Emoji   string
	RoleID  int64
}

const reactionRoleGroupCols = `id, community_id, name, channel_id, message_id, title, description, exclusive, created_at`

func scanReactionRoleGroup(scanner interface{ Scan(...any) error }) (*ReactionRoleGroup, error) {
	var g ReactionRoleGroup
	var exclusive int
	err := scanner.Scan(&g.ID, &g.CommunityID, &g.Name, &g.ChannelID, &g.MessageID,
		&g.Title, &g.Description, &exclusive, &g.CreatedAt)
	if err != nil {
		return nil, err
	}
	g.Exclusive = exclusive != 0
	return &g, nil
}

// CreateReactionRoleGroup inserts a group and sets its ID.
func (s *Store) CreateReactionRoleGroup(g *ReactionRoleGroup) error {
	res, err := s.db.Exec(`INSERT INTO reaction_role_groups
		(community_id, name, channel_id, message_id, title, description, exclusive, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		g.CommunityID, g.Name, g.ChannelID, g.MessageID, g.Title, g.Description, boolToInt(g.Exclusive), g.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	g.ID = id
	return err
}

// GetReactionRoleGroupByName finds a role menu by name (case-insensitive).
func (s *Store) GetReactionRoleGroupByName(communityID int64, name string) (*ReactionRoleGroup, error) {
	row := s.db.QueryRow(`SELECT `+reactionRoleGroupCols+` FROM reaction_role_groups WHERE community_id = ? AND name = ? COLLATE NOCASE`, communityID, name)
	g, err := scanReactionRoleGroup(row)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return g, err
}

// GetReactionRoleGroupByID finds a role menu by ID.
func (s *Store) GetReactionRoleGroupByID(communityID, id int64) (*ReactionRoleGroup, error) {
	row := s.db.QueryRow(`SELECT `+reactionRoleGroupCols+` FROM reaction_role_groups WHERE community_id = ? AND id = ?`, communityID, id)
	g, err := scanReactionRoleGroup(row)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return g, err
}

// GetReactionRoleGroupByMessage finds the role menu attached to a message.
func (s *Store) GetReactionRoleGroupByMessage(communityID, messageID int64) (*ReactionRoleGroup, error) {
	row := s.db.QueryRow(`SELECT `+reactionRoleGroupCols+` FROM reaction_role_groups WHERE community_id = ? AND message_id = ? ORDER BY id LIMIT 1`, communityID, messageID)
	g, err := scanReactionRoleGroup(row)
	if errorsIsNoRows(err) {
		return nil, ErrNotFound
	}
	return g, err
}

// ListReactionRoleGroups returns all role menus of a community in creation order.
func (s *Store) ListReactionRoleGroups(communityID int64) ([]ReactionRoleGroup, error) {
	rows, err := s.db.Query(`SELECT `+reactionRoleGroupCols+` FROM reaction_role_groups WHERE community_id = ? ORDER BY id`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReactionRoleGroup
	for rows.Next() {
		g, err := scanReactionRoleGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// DeleteReactionRoleGroup removes a role menu and its options.
func (s *Store) DeleteReactionRoleGroup(communityID, id int64) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM reaction_role_options WHERE group_id IN
		(SELECT id FROM reaction_role_groups WHERE community_id = ? AND id = ?)`, communityID, id); err != nil {
		return false, err
	}
	res, err := tx.Exec(`DELETE FROM reaction_role_groups WHERE community_id = ? AND id = ?`, communityID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return n > 0, nil
}

// AddReactionRoleOption inserts an option and sets its ID.
func (s *Store) AddReactionRoleOption(o *ReactionRoleOption) error {
	res, err := s.db.Exec(`INSERT INTO reaction_role_options (group_id, emoji, role_id) VALUES (?, ?, ?)`,
		o.GroupID, o.Emoji, o.RoleID)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	o.ID = id
	return err
}

// ListReactionRoleOptions returns the options of a role menu in creation order.
func (s *Store) ListReactionRoleOptions(groupID int64) ([]ReactionRoleOption, error) {
	rows, err := s.db.Query(`SELECT id, group_id, emoji, role_id FROM reaction_role_options WHERE group_id = ? ORDER BY id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReactionRoleOption
	for rows.Next() {
		var o ReactionRoleOption
		if err := rows.Scan(&o.ID, &o.GroupID, &o.Emoji, &o.RoleID); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// RemoveReactionRoleOption removes one option from a role menu.
func (s *Store) RemoveReactionRoleOption(groupID, optionID int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM reaction_role_options WHERE group_id = ? AND id = ?`, groupID, optionID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
