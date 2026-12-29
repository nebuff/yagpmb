package bot

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/nebuff/mooted-go"
)

const (
	communityTTL = 10 * time.Minute
	channelsTTL  = 5 * time.Minute
	rolesTTL     = 5 * time.Minute
	memberTTL    = 20 * time.Second
	userTTL      = 10 * time.Minute
)

type expiry[V any] struct {
	val V
	at  time.Time
}

// Cache keeps short-lived copies of Mooted lookups to stay well inside 120 REST requests per minute.
type Cache struct {
	api *mooted.Client

	mu          sync.Mutex
	communities map[int64]expiry[*mooted.Community]
	channels    map[int64]expiry[[]mooted.Channel]
	roles       map[int64]expiry[[]mooted.Role]
	members     map[string]expiry[*mooted.Member]
	users       map[int64]expiry[*mooted.User]
}

func newCache(api *mooted.Client) *Cache {
	return &Cache{
		api:         api,
		communities: make(map[int64]expiry[*mooted.Community]),
		channels:    make(map[int64]expiry[[]mooted.Channel]),
		roles:       make(map[int64]expiry[[]mooted.Role]),
		members:     make(map[string]expiry[*mooted.Member]),
		users:       make(map[int64]expiry[*mooted.User]),
	}
}

// Community returns the community, cached for a short time.
func (c *Cache) Community(ctx context.Context, id int64) (*mooted.Community, error) {
	c.mu.Lock()
	if e, ok := c.communities[id]; ok && time.Now().Before(e.at) {
		c.mu.Unlock()
		return e.val, nil
	}
	c.mu.Unlock()

	v, err := c.api.GetCommunity(ctx, id)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.communities[id] = expiry[*mooted.Community]{val: v, at: time.Now().Add(communityTTL)}
	c.mu.Unlock()
	return v, nil
}

// InvalidateCommunity drops the cached community.
func (c *Cache) InvalidateCommunity(id int64) {
	c.mu.Lock()
	delete(c.communities, id)
	c.mu.Unlock()
}

// Channels returns the visible channels of a community, cached for a short time.
func (c *Cache) Channels(ctx context.Context, communityID int64) ([]mooted.Channel, error) {
	c.mu.Lock()
	if e, ok := c.channels[communityID]; ok && time.Now().Before(e.at) {
		c.mu.Unlock()
		return e.val, nil
	}
	c.mu.Unlock()

	v, err := c.api.ListChannels(ctx, communityID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.channels[communityID] = expiry[[]mooted.Channel]{val: v, at: time.Now().Add(channelsTTL)}
	c.mu.Unlock()
	return v, nil
}

// Channel returns one channel from the cached channel list, or nil when unknown.
func (c *Cache) Channel(ctx context.Context, communityID, channelID int64) *mooted.Channel {
	list, err := c.Channels(ctx, communityID)
	if err != nil {
		return nil
	}
	for i := range list {
		if list[i].ID == channelID {
			return &list[i]
		}
	}
	return nil
}

// InvalidateChannels drops the cached channel list.
func (c *Cache) InvalidateChannels(communityID int64) {
	c.mu.Lock()
	delete(c.channels, communityID)
	c.mu.Unlock()
}

// Roles returns the roles of a community, cached for a short time.
func (c *Cache) Roles(ctx context.Context, communityID int64) ([]mooted.Role, error) {
	c.mu.Lock()
	if e, ok := c.roles[communityID]; ok && time.Now().Before(e.at) {
		c.mu.Unlock()
		return e.val, nil
	}
	c.mu.Unlock()

	v, err := c.api.ListRoles(ctx, communityID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.roles[communityID] = expiry[[]mooted.Role]{val: v, at: time.Now().Add(rolesTTL)}
	c.mu.Unlock()
	return v, nil
}

// InvalidateRoles drops the cached role list.
func (c *Cache) InvalidateRoles(communityID int64) {
	c.mu.Lock()
	delete(c.roles, communityID)
	c.mu.Unlock()
}

// Member returns a member (with permissions) cached briefly for permission checks.
func (c *Cache) Member(ctx context.Context, communityID, userID int64) (*mooted.Member, error) {
	key := memberKey(communityID, userID)
	c.mu.Lock()
	if e, ok := c.members[key]; ok && time.Now().Before(e.at) {
		c.mu.Unlock()
		return e.val, nil
	}
	c.mu.Unlock()

	v, err := c.api.GetMember(ctx, communityID, int64String(userID))
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.members[key] = expiry[*mooted.Member]{val: v, at: time.Now().Add(memberTTL)}
	c.mu.Unlock()
	return v, nil
}

// InvalidateMember drops a cached member.
func (c *Cache) InvalidateMember(communityID, userID int64) {
	c.mu.Lock()
	delete(c.members, memberKey(communityID, userID))
	c.mu.Unlock()
}

// User returns a user lookup, cached for a short time.
func (c *Cache) User(ctx context.Context, userID int64) (*mooted.User, error) {
	c.mu.Lock()
	if e, ok := c.users[userID]; ok && time.Now().Before(e.at) {
		c.mu.Unlock()
		return e.val, nil
	}
	c.mu.Unlock()

	v, err := c.api.GetUser(ctx, int64String(userID))
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.users[userID] = expiry[*mooted.User]{val: v, at: time.Now().Add(userTTL)}
	c.mu.Unlock()
	return v, nil
}

func memberKey(communityID, userID int64) string {
	return int64String(communityID) + ":" + int64String(userID)
}

// ---------------------------------------------------------------------------
// Recent message cache (for delete and edit logs when events omit details)

type cachedMessage struct {
	ID          int64
	ChannelID   int64
	CommunityID int64
	Content     string
	Author      mooted.User
}

// MessageCache remembers recent messages by ID.
type MessageCache struct {
	mu    sync.Mutex
	max   int
	items map[int64]cachedMessage
	order []int64
}

func newMessageCache(max int) *MessageCache {
	if max <= 0 {
		max = 5000
	}
	return &MessageCache{max: max, items: make(map[int64]cachedMessage)}
}

func (c *MessageCache) Put(m cachedMessage) {
	if m.ID == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.items[m.ID]; !exists {
		c.order = append(c.order, m.ID)
	}
	c.items[m.ID] = m
	for len(c.items) > c.max && len(c.order) > 0 {
		old := c.order[0]
		c.order = c.order[1:]
		delete(c.items, old)
	}
}

func (c *MessageCache) Get(id int64) (cachedMessage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.items[id]
	return m, ok
}

func (c *MessageCache) Delete(id int64) {
	c.mu.Lock()
	delete(c.items, id)
	c.mu.Unlock()
}

// ---------------------------------------------------------------------------
// Spam tracker (per user and channel)

type spamEntry struct {
	content string
	at      time.Time
}

// SpamTracker keeps recent message content for the "spam" automod trigger
// (x identical messages in a row within a time limit, like YAGPDB).
type SpamTracker struct {
	mu   sync.Mutex
	seen map[string][]spamEntry
}

func newSpamTracker() *SpamTracker {
	return &SpamTracker{seen: make(map[string][]spamEntry)}
}

func spamKey(communityID, channelID, userID int64) string {
	return int64String(communityID) + ":" + int64String(channelID) + ":" + int64String(userID)
}

func normalizeSpamContent(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// Record adds a message to the user's recent history in that channel.
func (s *SpamTracker) Record(key, content string, at time.Time) {
	content = normalizeSpamContent(content)
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.seen) > 20000 {
		// Safety valve: forget old keys under heavy load.
		for k, entries := range s.seen {
			if len(entries) == 0 || at.Sub(entries[len(entries)-1].at) > 15*time.Minute {
				delete(s.seen, k)
			}
			if len(s.seen) < 10000 {
				break
			}
		}
	}

	entries := append(s.seen[key], spamEntry{content: content, at: at})
	cutoff := at.Add(-15 * time.Minute)
	i := 0
	for i < len(entries) && entries[i].at.Before(cutoff) {
		i++
	}
	entries = entries[i:]
	if len(entries) > 20 {
		entries = entries[len(entries)-20:]
	}
	s.seen[key] = entries
}

// IsSpam reports whether the last count messages (including the current one) are identical
// and fall inside window.
func (s *SpamTracker) IsSpam(key, content string, count int, window time.Duration, now time.Time) bool {
	if count < 2 {
		count = 2
	}
	content = normalizeSpamContent(content)
	if content == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entries := s.seen[key]
	if len(entries) < count {
		return false
	}
	recent := entries[len(entries)-count:]
	for _, e := range recent {
		if e.content != content {
			return false
		}
		if e.at.Before(now.Add(-window)) || e.at.After(now) {
			return false
		}
	}
	return true
}
