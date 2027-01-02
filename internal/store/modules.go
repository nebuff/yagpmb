package store

import (
	"database/sql"
	"errors"
)

// ModuleEnabled reports whether a feature module is enabled in a community.
// Modules are disabled by default when no row exists.
func (s *Store) ModuleEnabled(communityID int64, module string) (bool, error) {
	var enabled int
	err := s.db.QueryRow(`SELECT enabled FROM module_states WHERE community_id = ? AND module = ?`, communityID, module).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return enabled != 0, nil
}

// SetModuleEnabled turns a feature module on or off for a community.
func (s *Store) SetModuleEnabled(communityID int64, module string, enabled bool, now int64) error {
	v := 0
	if enabled {
		v = 1
	}
	_, err := s.db.Exec(`INSERT INTO module_states (community_id, module, enabled, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(community_id, module) DO UPDATE SET enabled = excluded.enabled, updated_at = excluded.updated_at`,
		communityID, module, v, now)
	return err
}

// ListModuleStates returns the saved enabled state of every module that has a row.
func (s *Store) ListModuleStates(communityID int64) (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT module, enabled FROM module_states WHERE community_id = ?`, communityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var module string
		var enabled int
		if err := rows.Scan(&module, &enabled); err != nil {
			return nil, err
		}
		out[module] = enabled != 0
	}
	return out, rows.Err()
}
