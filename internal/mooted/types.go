// Package mooted is a small plain-HTTP client for the Mooted Bot API (v1).
// It is written for Mooted's own API and does not use Discord libraries.
package mooted

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// FlexBool accepts true/false or 0/1 from the Mooted API.
type FlexBool bool

func (b *FlexBool) UnmarshalJSON(data []byte) error {
	s := strings.Trim(strings.TrimSpace(string(data)), `"`)
	switch strings.ToLower(s) {
	case "true", "1":
		*b = true
	case "false", "0", "null", "":
		*b = false
	default:
		return fmt.Errorf("invalid boolean %q", string(data))
	}
	return nil
}

// FlexString accepts a JSON string or number.
type FlexString string

// FlexStrings accepts a JSON array of strings or numbers (select menu values).
type FlexStrings []string

func (s *FlexStrings) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		t := strings.TrimSpace(string(item))
		if t == "" || t == "null" {
			continue
		}
		if t[0] == '"' {
			var v string
			if err := json.Unmarshal(item, &v); err != nil {
				return err
			}
			out = append(out, v)
			continue
		}
		out = append(out, t)
	}
	*s = out
	return nil
}

func (s *FlexString) UnmarshalJSON(data []byte) error {
	t := strings.TrimSpace(string(data))
	if t == "null" || t == "" {
		*s = ""
		return nil
	}
	if t[0] == '"' {
		var v string
		if err := json.Unmarshal(data, &v); err != nil {
			return err
		}
		*s = FlexString(v)
		return nil
	}
	*s = FlexString(t)
	return nil
}

// User is a Mooted user or bot account.
type User struct {
	ID            int64      `json:"id"`
	ApplicationID string     `json:"applicationId,omitempty"`
	PublicID      FlexString `json:"publicId,omitempty"`
	Username      string     `json:"username"`
	DisplayName   string     `json:"displayName"`
	AvatarURL     string     `json:"avatarUrl,omitempty"`
	BannerURL     string     `json:"bannerUrl,omitempty"`
	Bot           FlexBool   `json:"bot"`
}

// Name returns the display name, or the username when there is none.
func (u User) Name() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Username
}

// Mention returns a Mooted user mention.
func (u User) Mention() string {
	return "<@" + strconv.FormatInt(u.ID, 10) + ">"
}

// IsBot reports whether the account is a bot.
func (u User) IsBot() bool { return bool(u.Bot) }

// Member is a community member with roles and resolved permissions.
type Member struct {
	User
	Nickname     string   `json:"nickname"`
	JoinedAt     string   `json:"joinedAt"`
	TimeoutUntil *string  `json:"timeoutUntil"`
	RoleIDs      []int64  `json:"roleIds"`
	Owner        FlexBool `json:"owner"`
	Permissions  []string `json:"permissions"`
}

// HasPermission reports whether a resolved permission list allows perm.
// Administrator allows everything.
func (m *Member) HasPermission(perms ...string) bool {
	for _, p := range m.Permissions {
		if p == "administrator" {
			return true
		}
	}
	for _, want := range perms {
		if want == "" {
			continue
		}
		for _, p := range m.Permissions {
			if p == want {
				return true
			}
		}
	}
	return false
}

// Community is a Mooted community (a server).
type Community struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	IconURL        string `json:"iconUrl"`
	OwnerID        int64  `json:"ownerId"`
	MemberCount    int    `json:"memberCount"`
	EveryoneRoleID int64  `json:"everyoneRoleId"`
	CreatedAt      string `json:"createdAt"`
}

// CommunityListItem is one entry of GET /communities.
type CommunityListItem struct {
	CommunityID int64    `json:"communityId"`
	Name        string   `json:"name"`
	IconURL     string   `json:"iconUrl"`
	Permissions []string `json:"permissions"`
	CreatedAt   string   `json:"createdAt"`
}

// Overwrite is a channel or category permission overwrite.
type Overwrite struct {
	ID    int64    `json:"id"`
	Type  string   `json:"type"`
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}

// Channel is a Mooted text, voice or forum channel.
type Channel struct {
	ID                   int64       `json:"id"`
	CommunityID          int64       `json:"communityId"`
	Name                 string      `json:"name"`
	Kind                 string      `json:"kind"`
	Topic                string      `json:"topic"`
	CategoryID           *int64      `json:"categoryId"`
	Position             int         `json:"position"`
	Slowmode             int         `json:"slowmode"`
	Private              bool        `json:"private"`
	PermissionOverwrites []Overwrite `json:"permissionOverwrites"`
}

// Role is a community role.
type Role struct {
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	Color       string          `json:"color"`
	Position    int             `json:"position"`
	Permissions json.RawMessage `json:"permissions,omitempty"`
	Mentionable bool            `json:"mentionable"`
	Hoist       bool            `json:"hoist"`
	Managed     bool            `json:"managed"`
}

// Embed is a Mooted rich embed.
type Embed struct {
	Title       string       `json:"title,omitempty"`
	Description string       `json:"description,omitempty"`
	URL         string       `json:"url,omitempty"`
	Color       int          `json:"color,omitempty"`
	Fields      []EmbedField `json:"fields,omitempty"`
	Author      *EmbedAuthor `json:"author,omitempty"`
	Footer      *EmbedFooter `json:"footer,omitempty"`
	Image       *EmbedMedia  `json:"image,omitempty"`
	Thumbnail   *EmbedMedia  `json:"thumbnail,omitempty"`
}

type EmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

type EmbedAuthor struct {
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"`
	IconURL string `json:"icon_url,omitempty"`
}

type EmbedFooter struct {
	Text    string `json:"text"`
	IconURL string `json:"icon_url,omitempty"`
}

type EmbedMedia struct {
	URL string `json:"url"`
}

// AllowedMentions mirrors Mooted's allowed_mentions object.
type AllowedMentions struct {
	Parse []string `json:"parse"`
	Users []int64  `json:"users,omitempty"`
	Roles []int64  `json:"roles,omitempty"`
}

// NoMentions renders mentions without notifying anybody.
func NoMentions() *AllowedMentions { return &AllowedMentions{Parse: []string{}} }

// Component is one action row (type 1) in a message, or one part of a modal:
// a label (type 18) around a field, or a short text (type 10).
type Component struct {
	Type        int              `json:"type"`
	Components  []ComponentChild `json:"components,omitempty"`
	Content     string           `json:"content,omitempty"`
	Label       string           `json:"label,omitempty"`
	Description string           `json:"description,omitempty"`
	Field       *ComponentChild  `json:"component,omitempty"`
}

// ComponentChild is a button (type 2), select menu (types 3, 5, 6, 8) or
// modal field (types 4, 3, 5, 6, 8, 21, 22, 23).
type ComponentChild struct {
	Type          int             `json:"type"`
	Style         int             `json:"style,omitempty"`
	Label         string          `json:"label,omitempty"`
	CustomID      string          `json:"custom_id,omitempty"`
	URL           string          `json:"url,omitempty"`
	Disabled      bool            `json:"disabled,omitempty"`
	Placeholder   string          `json:"placeholder,omitempty"`
	MinValues     *int            `json:"min_values,omitempty"`
	MaxValues     *int            `json:"max_values,omitempty"`
	Options       []SelectOption  `json:"options,omitempty"`
	Value         string          `json:"value,omitempty"`
	Required      *bool           `json:"required,omitempty"`
	MinLength     *int            `json:"min_length,omitempty"`
	MaxLength     *int            `json:"max_length,omitempty"`
	ChannelTypes  []string        `json:"channel_types,omitempty"`
	DefaultValues []SelectDefault `json:"default_values,omitempty"`
	Default       bool            `json:"default,omitempty"`
}

// SelectDefault preselects one entry of a people, role or channel menu.
type SelectDefault struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

// SelectOption is one choice in a string select menu or a radio/checkbox group.
type SelectOption struct {
	Label       string `json:"label"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
	Default     bool   `json:"default,omitempty"`
}

// Attachment is a message attachment.
type Attachment struct {
	URL string `json:"url"`
}

// Reaction is one emoji summary on a message.
type Reaction struct {
	Emoji string   `json:"emoji"`
	Count int      `json:"count"`
	Me    FlexBool `json:"me"`
}

// Message is a Mooted message. Event payloads reuse it and add communityId/userId.
type Message struct {
	ID              int64           `json:"id"`
	ChannelID       int64           `json:"channelId"`
	CommunityID     int64           `json:"communityId"`
	Content         string          `json:"content"`
	Embeds          []Embed         `json:"embeds"`
	Components      json.RawMessage `json:"components"`
	Attachments     []Attachment    `json:"attachments"`
	Pinned          bool            `json:"pinned"`
	Reactions       []Reaction      `json:"reactions"`
	CreatedAt       string          `json:"createdAt"`
	UpdatedAt       *string         `json:"updatedAt"`
	ReplyToID       *int64          `json:"replyToId"`
	Author          User            `json:"author"`
	UserID          int64           `json:"userId"`
	Mentions        []User          `json:"mentions"`
	MentionRoleIDs  []int64         `json:"mentionRoleIds"`
	PreviousContent *string         `json:"previousContent"`
}

// SendMessage is the body of Send a message / Edit a message.
type SendMessage struct {
	Content         string           `json:"content,omitempty"`
	Embeds          []Embed          `json:"embeds,omitempty"`
	Components      []Component      `json:"components,omitempty"`
	ReplyToID       int64            `json:"replyToId,omitempty"`
	AllowedMentions *AllowedMentions `json:"allowed_mentions,omitempty"`
}

// Ban is one entry of the community ban list.
type Ban struct {
	UserID      int64  `json:"userId"`
	User        User   `json:"user"`
	Reason      string `json:"reason"`
	ModeratorID int64  `json:"moderatorId"`
	CreatedAt   string `json:"createdAt"`
}

// GatewayInfo is returned by GET /gateway.
type GatewayInfo struct {
	Transport   string `json:"transport"`
	EventsURL   string `json:"eventsUrl"`
	Cursor      int64  `json:"cursor"`
	PollTimeout int    `json:"pollTimeout"`
	Bot         struct {
		UserID         int64  `json:"userId"`
		Username       string `json:"username"`
		Name           string `json:"name"`
		MessageContent bool   `json:"messageContent"`
		MembersIntent  bool   `json:"membersIntent"`
		PresenceIntent bool   `json:"presenceIntent"`
	} `json:"bot"`
}

// Event is one gateway event.
type Event struct {
	ID   int64           `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// EventsResponse is returned by GET /gateway/events.
type EventsResponse struct {
	Events []Event `json:"events"`
	Cursor int64   `json:"cursor"`
}

// MemberAddEvent is the data of a MEMBER_ADD event.
type MemberAddEvent struct {
	CommunityID int64   `json:"communityId"`
	UserID      int64   `json:"userId"`
	RoleIDs     []int64 `json:"roleIds"`
	User        *User   `json:"user,omitempty"`
	Nickname    *string `json:"nickname,omitempty"`
}

// MemberRemoveEvent is the data of a MEMBER_REMOVE event.
type MemberRemoveEvent struct {
	CommunityID int64   `json:"communityId"`
	UserID      int64   `json:"userId"`
	Reason      string  `json:"reason"`
	RoleIDs     []int64 `json:"roleIds"`
	User        *User   `json:"user,omitempty"`
}

// MemberUpdateEvent is the data of a MEMBER_UPDATE event.
type MemberUpdateEvent struct {
	CommunityID  int64   `json:"communityId"`
	UserID       int64   `json:"userId"`
	RoleIDs      []int64 `json:"roleIds"`
	Nickname     *string `json:"nickname"`
	TimeoutUntil *string `json:"timeoutUntil"`
	User         *User   `json:"user,omitempty"`
}

// ReactionEvent is the data of MESSAGE_REACTION_ADD and MESSAGE_REACTION_REMOVE.
type ReactionEvent struct {
	MessageID       int64  `json:"messageId"`
	ChannelID       int64  `json:"channelId"`
	CommunityID     int64  `json:"communityId"`
	UserID          int64  `json:"userId"`
	Emoji           string `json:"emoji"`
	MessageAuthorID int64  `json:"messageAuthorId"`
	User            *User  `json:"user,omitempty"`
}

// MessageDeleteEvent is the data of a MESSAGE_DELETE event.
type MessageDeleteEvent struct {
	ID          int64  `json:"id"`
	MessageID   int64  `json:"messageId"`
	ChannelID   int64  `json:"channelId"`
	CommunityID int64  `json:"communityId"`
	Content     string `json:"content"`
	Author      *User  `json:"author"`
	UserID      int64  `json:"userId"`
	AuthorID    int64  `json:"authorId"`
}

// CommunityEvent is the data of COMMUNITY_CREATE / COMMUNITY_DELETE.
type CommunityEvent struct {
	CommunityID int64    `json:"communityId"`
	Name        string   `json:"name"`
	IconURL     string   `json:"iconUrl"`
	OwnerID     int64    `json:"ownerId"`
	Permissions []string `json:"permissions"`
}

// IDEvent carries communityId/id for channel and role events.
type IDEvent struct {
	ID          int64 `json:"id"`
	CommunityID int64 `json:"communityId"`
}

// ApplicationCommand is one slash command sent to PUT /applications/@me/commands.
type ApplicationCommand struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Permission  string          `json:"permission,omitempty"`
	Contexts    []int           `json:"contexts,omitempty"`
	Options     []CommandOption `json:"options,omitempty"`
}

// CommandOption is one typed slash command option or a subcommand.
type CommandOption struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Required    bool            `json:"required,omitempty"`
	MinValue    *int            `json:"minValue,omitempty"`
	MaxValue    *int            `json:"maxValue,omitempty"`
	Choices     []CommandChoice `json:"choices,omitempty"`
	Options     []CommandOption `json:"options,omitempty"`
}

// CommandChoice is one allowed value of a string or number option.
type CommandChoice struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// Interaction is the data of an INTERACTION_CREATE event.
type Interaction struct {
	ID              FlexString                 `json:"id"`
	Type            string                     `json:"type"`
	CommunityID     int64                      `json:"communityId"`
	ChannelID       int64                      `json:"channelId"`
	UserID          int64                      `json:"userId"`
	DM              FlexBool                   `json:"dm"`
	User            User                       `json:"user"`
	Member          *InteractionMember         `json:"member"`
	Name            string                     `json:"name"`
	Arguments       string                     `json:"arguments"`
	Options         map[string]json.RawMessage `json:"options"`
	CommandPath     []string                   `json:"commandPath"`
	Subcommand      string                     `json:"subcommand"`
	SubcommandGroup string                     `json:"subcommandGroup"`
	MessageID       *int64                     `json:"messageId"`
	// Component and modal interactions.
	CustomID      string                     `json:"customId"`
	ComponentType int                        `json:"componentType"`
	Values        FlexStrings                `json:"values"`
	Fields        map[string]json.RawMessage `json:"fields"`
	Message       *Message                   `json:"message"`
}

// FieldString returns a modal field as text. A single-choice menu that arrives
// as a list returns its first value.
func (in *Interaction) FieldString(name string) string {
	raw, ok := in.Fields[name]
	if !ok {
		return ""
	}
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return ""
	}
	if t[0] == '[' {
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) == nil {
			for _, item := range list {
				if v := rawFieldText(item); v != "" {
					return v
				}
			}
			// An empty list means the member picked nothing (for example an
			// optional dropdown). Treat it as an empty value, not as "[]".
			return ""
		}
	}
	return rawFieldText(raw)
}

func rawFieldText(raw json.RawMessage) string {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return ""
	}
	if t[0] == '"' {
		var v string
		if json.Unmarshal(raw, &v) == nil {
			return v
		}
	}
	return t
}

// FieldIDs returns the numeric IDs chosen in a people, role or channel menu.
func (in *Interaction) FieldIDs(name string) []int64 {
	raw, ok := in.Fields[name]
	if !ok {
		return nil
	}
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return nil
	}
	var items []json.RawMessage
	if t[0] == '[' {
		if json.Unmarshal(raw, &items) != nil {
			return nil
		}
	} else {
		items = []json.RawMessage{raw}
	}
	var out []int64
	for _, item := range items {
		s := strings.Trim(strings.TrimSpace(string(item)), `"`)
		if id, err := strconv.ParseInt(s, 10, 64); err == nil && id != 0 {
			out = append(out, id)
		}
	}
	return out
}

// FieldID returns the first chosen ID of a people, role or channel menu.
func (in *Interaction) FieldID(name string) (int64, bool) {
	ids := in.FieldIDs(name)
	if len(ids) == 0 {
		return 0, false
	}
	return ids[0], true
}

// FieldBool returns a checkbox or boolean form field.
func (in *Interaction) FieldBool(name string) (bool, bool) {
	raw, ok := in.Fields[name]
	if !ok {
		return false, false
	}
	switch strings.ToLower(strings.TrimSpace(string(raw))) {
	case "true", `"true"`, "1", `"1"`, "on", `"on"`:
		return true, true
	case "false", `"false"`, "0", `"0"`, "off", `"off"`, "null", "":
		return false, true
	}
	return false, false
}

// InteractionMember is the invoking member as sent with an interaction.
type InteractionMember struct {
	RoleIDs      []int64  `json:"roleIds"`
	Nickname     *string  `json:"nickname"`
	JoinedAt     string   `json:"joinedAt"`
	TimeoutUntil *string  `json:"timeoutUntil"`
	Owner        FlexBool `json:"owner"`
	Permissions  []string `json:"permissions"`
}

// InteractionResponse is the body of POST /interactions/{interactionId}/response.
type InteractionResponse struct {
	Type            string           `json:"type,omitempty"`
	Ephemeral       bool             `json:"ephemeral,omitempty"`
	Content         string           `json:"content,omitempty"`
	Embeds          []Embed          `json:"embeds,omitempty"`
	Components      []Component      `json:"components,omitempty"`
	AllowedMentions *AllowedMentions `json:"allowed_mentions,omitempty"`
	// Modal responses.
	CustomID string `json:"custom_id,omitempty"`
	Title    string `json:"title,omitempty"`
}
