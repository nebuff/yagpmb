// Package store keeps YAGPMB data in SQLite: settings, warnings, notes,
// mod log entries, timed bans, automod rules, custom commands, reaction roles
// and giveaways.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = sql.ErrNoRows

const schema = `
CREATE TABLE IF NOT EXISTS meta (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS guild_settings (
	community_id INTEGER PRIMARY KEY,
	mod_log_channel INTEGER NOT NULL DEFAULT 0,
	log_join_channel INTEGER NOT NULL DEFAULT 0,
	log_leave_channel INTEGER NOT NULL DEFAULT 0,
	log_names_channel INTEGER NOT NULL DEFAULT 0,
	log_messages_channel INTEGER NOT NULL DEFAULT 0,
	log_channels_channel INTEGER NOT NULL DEFAULT 0,
	log_roles_channel INTEGER NOT NULL DEFAULT 0,
	log_voice_channel INTEGER NOT NULL DEFAULT 0,
	log_bans_channel INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS autoroles (
	community_id INTEGER NOT NULL,
	role_id INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (community_id, role_id)
);

CREATE TABLE IF NOT EXISTS reaction_role_groups (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	name TEXT NOT NULL COLLATE NOCASE,
	channel_id INTEGER NOT NULL,
	message_id INTEGER NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	exclusive INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	UNIQUE (community_id, name)
);
CREATE INDEX IF NOT EXISTS idx_reaction_role_groups_message ON reaction_role_groups (community_id, message_id);

CREATE TABLE IF NOT EXISTS reaction_role_options (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	group_id INTEGER NOT NULL,
	emoji TEXT NOT NULL,
	role_id INTEGER NOT NULL,
	UNIQUE (group_id, emoji)
);
CREATE INDEX IF NOT EXISTS idx_reaction_role_options_group ON reaction_role_options (group_id, id);

CREATE TABLE IF NOT EXISTS giveaways (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	channel_id INTEGER NOT NULL,
	message_id INTEGER NOT NULL DEFAULT 0,
	prize TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	winner_count INTEGER NOT NULL DEFAULT 1,
	required_role_id INTEGER NOT NULL DEFAULT 0,
	host_id INTEGER NOT NULL DEFAULT 0,
	host_name TEXT NOT NULL DEFAULT '',
	ends_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	ended_at INTEGER NOT NULL DEFAULT 0,
	winners TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX IF NOT EXISTS idx_giveaways_due ON giveaways (ended_at, ends_at);
CREATE INDEX IF NOT EXISTS idx_giveaways_message ON giveaways (community_id, message_id);

CREATE TABLE IF NOT EXISTS giveaway_entries (
	giveaway_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	entered_at INTEGER NOT NULL,
	PRIMARY KEY (giveaway_id, user_id)
);

CREATE TABLE IF NOT EXISTS warnings (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	moderator_id INTEGER NOT NULL,
	moderator_name TEXT NOT NULL DEFAULT '',
	reason TEXT NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_warnings_user ON warnings (community_id, user_id, id);

CREATE TABLE IF NOT EXISTS notes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	moderator_id INTEGER NOT NULL,
	moderator_name TEXT NOT NULL DEFAULT '',
	text TEXT NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notes_user ON notes (community_id, user_id, id);

CREATE TABLE IF NOT EXISTS mod_log (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	action TEXT NOT NULL,
	user_id INTEGER NOT NULL,
	user_name TEXT NOT NULL DEFAULT '',
	moderator_id INTEGER NOT NULL DEFAULT 0,
	moderator_name TEXT NOT NULL DEFAULT '',
	reason TEXT NOT NULL DEFAULT '',
	duration_seconds INTEGER NOT NULL DEFAULT 0,
	expires_at INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mod_log_user ON mod_log (community_id, user_id, id);

CREATE TABLE IF NOT EXISTS timed_bans (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	user_name TEXT NOT NULL DEFAULT '',
	moderator_id INTEGER NOT NULL DEFAULT 0,
	moderator_name TEXT NOT NULL DEFAULT '',
	reason TEXT NOT NULL DEFAULT '',
	expires_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	last_error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_timed_bans_due ON timed_bans (expires_at);
CREATE INDEX IF NOT EXISTS idx_timed_bans_user ON timed_bans (community_id, user_id);

CREATE TABLE IF NOT EXISTS automod_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	name TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	trigger_type TEXT NOT NULL,
	config TEXT NOT NULL DEFAULT '{}',
	threshold INTEGER NOT NULL DEFAULT 1,
	window_seconds INTEGER NOT NULL DEFAULT 600,
	action TEXT NOT NULL DEFAULT 'mute',
	duration_seconds INTEGER NOT NULL DEFAULT 600,
	delete_message INTEGER NOT NULL DEFAULT 1,
	alert_channel_id INTEGER NOT NULL DEFAULT 0,
	custom_message TEXT NOT NULL DEFAULT '',
	exempt_roles TEXT NOT NULL DEFAULT '[]',
	exempt_channels TEXT NOT NULL DEFAULT '[]',
	created_at INTEGER NOT NULL,
	UNIQUE (community_id, name)
);

CREATE TABLE IF NOT EXISTS automod_violations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	rule_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_automod_violations ON automod_violations (community_id, rule_id, user_id, created_at);

CREATE TABLE IF NOT EXISTS custom_commands (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	trigger_type TEXT NOT NULL,
	trigger_text TEXT NOT NULL,
	response TEXT NOT NULL,
	case_sensitive INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_custom_commands ON custom_commands (community_id, id);

CREATE TABLE IF NOT EXISTS member_names (
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	display_name TEXT NOT NULL DEFAULT '',
	nickname TEXT NOT NULL DEFAULT '',
	has_nickname INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (community_id, user_id)
);

CREATE TABLE IF NOT EXISTS member_history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	kind TEXT NOT NULL,
	value TEXT NOT NULL DEFAULT '',
	changed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_member_history ON member_history (community_id, user_id, kind, id);

CREATE TABLE IF NOT EXISTS reminders (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	channel_id INTEGER NOT NULL,
	message TEXT NOT NULL,
	remind_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_reminders_due ON reminders (remind_at);
CREATE INDEX IF NOT EXISTS idx_reminders_user ON reminders (community_id, user_id, id);

CREATE TABLE IF NOT EXISTS rep_configs (
	community_id INTEGER PRIMARY KEY,
	points_name TEXT NOT NULL DEFAULT 'points',
	cooldown_seconds INTEGER NOT NULL DEFAULT 1800,
	max_points INTEGER NOT NULL DEFAULT 5,
	admin_role_id INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1,
	updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS rep_points (
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	points INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (community_id, user_id)
);

CREATE TABLE IF NOT EXISTS rep_log (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	sender_id INTEGER NOT NULL,
	sender_name TEXT NOT NULL DEFAULT '',
	receiver_id INTEGER NOT NULL,
	receiver_name TEXT NOT NULL DEFAULT '',
	points INTEGER NOT NULL,
	reason TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_rep_log ON rep_log (community_id, receiver_id, id);
CREATE INDEX IF NOT EXISTS idx_rep_log_sender ON rep_log (community_id, sender_id, receiver_id, created_at);

CREATE TABLE IF NOT EXISTS ticket_configs (
	community_id INTEGER PRIMARY KEY,
	staff_role_id INTEGER NOT NULL DEFAULT 0,
	category_id INTEGER NOT NULL DEFAULT 0,
	log_channel_id INTEGER NOT NULL DEFAULT 0,
	panel_channel_id INTEGER NOT NULL DEFAULT 0,
	panel_message_id INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL DEFAULT 'Support tickets',
	description TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS tickets (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	channel_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	subject TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	closed_at INTEGER NOT NULL DEFAULT 0,
	closed_by INTEGER NOT NULL DEFAULT 0,
	UNIQUE (community_id, channel_id)
);
CREATE INDEX IF NOT EXISTS idx_tickets_user ON tickets (community_id, user_id, closed_at);

CREATE TABLE IF NOT EXISTS verification_configs (
	community_id INTEGER PRIMARY KEY,
	role_id INTEGER NOT NULL DEFAULT 0,
	channel_id INTEGER NOT NULL DEFAULT 0,
	message_id INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL DEFAULT 'Verification',
	description TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS voiceroles (
	community_id INTEGER NOT NULL,
	channel_id INTEGER NOT NULL,
	role_id INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (community_id, channel_id, role_id)
);

CREATE TABLE IF NOT EXISTS stat_counters (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	channel_id INTEGER NOT NULL,
	kind TEXT NOT NULL,
	template TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL DEFAULT 0,
	UNIQUE (community_id, channel_id)
);

CREATE TABLE IF NOT EXISTS message_stats (
	community_id INTEGER NOT NULL,
	day TEXT NOT NULL,
	count INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (community_id, day)
);

CREATE TABLE IF NOT EXISTS feeds (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	channel_id INTEGER NOT NULL,
	url TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'rss',
	name TEXT NOT NULL DEFAULT '',
	last_id TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_feeds_community ON feeds (community_id, id);

CREATE TABLE IF NOT EXISTS trivia_scores (
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	score INTEGER NOT NULL DEFAULT 0,
	correct INTEGER NOT NULL DEFAULT 0,
	incorrect INTEGER NOT NULL DEFAULT 0,
	streak INTEGER NOT NULL DEFAULT 0,
	max_streak INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (community_id, user_id)
);

CREATE TABLE IF NOT EXISTS deleted_messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	community_id INTEGER NOT NULL,
	channel_id INTEGER NOT NULL,
	message_id INTEGER NOT NULL,
	author_id INTEGER NOT NULL DEFAULT 0,
	author_name TEXT NOT NULL DEFAULT '',
	content TEXT NOT NULL DEFAULT '',
	deleted_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_deleted_messages ON deleted_messages (community_id, channel_id, id);

CREATE TABLE IF NOT EXISTS module_states (
	community_id INTEGER NOT NULL,
	module TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (community_id, module)
);

CREATE TABLE IF NOT EXISTS levels (
	community_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	xp INTEGER NOT NULL DEFAULT 0,
	messages INTEGER NOT NULL DEFAULT 0,
	last_xp_at INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (community_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_levels_top ON levels (community_id, xp DESC);

CREATE TABLE IF NOT EXISTS level_configs (
	community_id INTEGER PRIMARY KEY,
	announce_channel INTEGER NOT NULL DEFAULT 0,
	announce INTEGER NOT NULL DEFAULT 1,
	cooldown_secs INTEGER NOT NULL DEFAULT 60,
	min_xp INTEGER NOT NULL DEFAULT 15,
	max_xp INTEGER NOT NULL DEFAULT 25,
	updated_at INTEGER NOT NULL DEFAULT 0
);
`

// Open opens (and creates if needed) the SQLite database at path.
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("empty database path")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database folder: %w", err)
		}
	}
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// One connection keeps writes serialized and avoids SQLITE_BUSY for this workload.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}
	return &Store{db: db}, nil
}

// migrate adds columns that are missing in databases created by older versions.
func migrate(db *sql.DB) error {
	tables := map[string]map[string]string{
		"guild_settings": {
			"log_channels_channel": "INTEGER NOT NULL DEFAULT 0",
			"log_roles_channel":    "INTEGER NOT NULL DEFAULT 0",
			"log_voice_channel":    "INTEGER NOT NULL DEFAULT 0",
			"log_bans_channel":     "INTEGER NOT NULL DEFAULT 0",
		},
		"automod_rules": {
			"alert_channel_id": "INTEGER NOT NULL DEFAULT 0",
			"custom_message":   "TEXT NOT NULL DEFAULT ''",
			"exempt_roles":     "TEXT NOT NULL DEFAULT '[]'",
			"exempt_channels":  "TEXT NOT NULL DEFAULT '[]'",
		},
	}
	for table, columns := range tables {
		rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			return err
		}
		have := map[string]bool{}
		for rows.Next() {
			var cid int
			var name, typ string
			var notnull, pk int
			var dflt any
			if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
				rows.Close()
				return err
			}
			have[name] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for col, def := range columns {
			if have[col] {
				continue
			}
			if _, err := db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + col + ` ` + def); err != nil {
				return err
			}
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// GetMeta returns a stored string value.
func (s *Store) GetMeta(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// SetMeta stores a string value.
func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// GuildSettings holds per-community channel settings.
type GuildSettings struct {
	CommunityID        int64
	ModLogChannel      int64
	LogJoinChannel     int64
	LogLeaveChannel    int64
	LogNamesChannel    int64
	LogMessagesChannel int64
	LogChannelsChannel int64
	LogRolesChannel    int64
	LogVoiceChannel    int64
	LogBansChannel     int64
}

// ChannelFor returns the configured channel for a log kind.
func (g *GuildSettings) ChannelFor(kind string) int64 {
	if g == nil {
		return 0
	}
	switch kind {
	case "mod":
		return g.ModLogChannel
	case "join":
		return g.LogJoinChannel
	case "leave":
		return g.LogLeaveChannel
	case "names":
		return g.LogNamesChannel
	case "messages":
		return g.LogMessagesChannel
	case "channels":
		return g.LogChannelsChannel
	case "roles":
		return g.LogRolesChannel
	case "voice":
		return g.LogVoiceChannel
	case "bans":
		return g.LogBansChannel
	default:
		return 0
	}
}

var settingColumns = map[string]string{
	"mod":      "mod_log_channel",
	"join":     "log_join_channel",
	"leave":    "log_leave_channel",
	"names":    "log_names_channel",
	"messages": "log_messages_channel",
	"channels": "log_channels_channel",
	"roles":    "log_roles_channel",
	"voice":    "log_voice_channel",
	"bans":     "log_bans_channel",
}

// GetSettings returns the settings of a community (zero values when none are saved).
func (s *Store) GetSettings(communityID int64) (*GuildSettings, error) {
	g := &GuildSettings{CommunityID: communityID}
	err := s.db.QueryRow(`SELECT mod_log_channel, log_join_channel, log_leave_channel, log_names_channel, log_messages_channel,
		log_channels_channel, log_roles_channel, log_voice_channel, log_bans_channel
		FROM guild_settings WHERE community_id = ?`, communityID).
		Scan(&g.ModLogChannel, &g.LogJoinChannel, &g.LogLeaveChannel, &g.LogNamesChannel, &g.LogMessagesChannel,
			&g.LogChannelsChannel, &g.LogRolesChannel, &g.LogVoiceChannel, &g.LogBansChannel)
	if errors.Is(err, sql.ErrNoRows) {
		return g, nil
	}
	if err != nil {
		return nil, err
	}
	return g, nil
}

// SetLogChannel sets (or clears, with channelID 0) one logging channel.
// kind is one of mod, join, leave, names, messages.
func (s *Store) SetLogChannel(communityID int64, kind string, channelID int64, now int64) error {
	col, ok := settingColumns[kind]
	if !ok {
		return fmt.Errorf("unknown log kind %q", kind)
	}
	q := fmt.Sprintf(`INSERT INTO guild_settings (community_id, %s, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(community_id) DO UPDATE SET %s = excluded.%s, updated_at = excluded.updated_at`, col, col, col)
	_, err := s.db.Exec(q, communityID, channelID, now)
	return err
}

// ListAutoroles returns the autorole IDs of a community.
func (s *Store) ListAutoroles(communityID int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT role_id FROM autoroles WHERE community_id = ? ORDER BY role_id`, communityID)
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

// AddAutorole adds an autorole. It reports false when it already existed.
func (s *Store) AddAutorole(communityID, roleID, now int64) (bool, error) {
	res, err := s.db.Exec(`INSERT OR IGNORE INTO autoroles (community_id, role_id, created_at) VALUES (?, ?, ?)`, communityID, roleID, now)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RemoveAutorole removes an autorole. It reports false when it was not configured.
func (s *Store) RemoveAutorole(communityID, roleID int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM autoroles WHERE community_id = ? AND role_id = ?`, communityID, roleID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ClearAutoroles removes all autoroles and returns how many were removed.
func (s *Store) ClearAutoroles(communityID int64) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM autoroles WHERE community_id = ?`, communityID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}
