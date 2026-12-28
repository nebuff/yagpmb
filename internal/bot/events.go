package bot

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"yagpmb/internal/mooted"
	"yagpmb/internal/store"
)

func (b *Bot) handleMessageCreate(ev mooted.Event) {
	var msg mooted.Message
	if err := json.Unmarshal(ev.Data, &msg); err != nil {
		b.log.Debug("could not decode MESSAGE_CREATE", "err", err)
		return
	}
	if msg.CommunityID == 0 || msg.ID == 0 || msg.ChannelID == 0 {
		return
	}
	if msg.Author.ID == 0 {
		msg.Author.ID = msg.UserID
	}
	if msg.Author.ID == 0 {
		return
	}
	if msg.Author.IsBot() || (b.me != nil && msg.Author.ID == b.me.ID) {
		return
	}

	now := time.Now()
	if err := b.db.RememberUser(msg.CommunityID, msg.Author.ID, msg.Author.Username, msg.Author.DisplayName, now.Unix()); err != nil {
		b.log.Debug("could not remember user names", "err", err)
	}

	b.messages.Put(cachedMessage{
		ID:          msg.ID,
		ChannelID:   msg.ChannelID,
		CommunityID: msg.CommunityID,
		Content:     msg.Content,
		Author:      msg.Author,
	})
	b.spam.Record(spamKey(msg.CommunityID, msg.ChannelID, msg.Author.ID), msg.Content, now)

	// Auto moderation first: a rule may delete the message and punish the author.
	if b.handleAutomod(&msg, now) {
		return
	}
	if msg.Content == "" {
		return
	}

	b.runCustomCommands(&msg)
}

func (b *Bot) handleMessageUpdate(ev mooted.Event) {
	var msg mooted.Message
	if err := json.Unmarshal(ev.Data, &msg); err != nil {
		b.log.Debug("could not decode MESSAGE_UPDATE", "err", err)
		return
	}
	old, hasOld := b.messages.Get(msg.ID)

	if msg.ChannelID == 0 && hasOld {
		msg.ChannelID = old.ChannelID
	}
	if msg.CommunityID == 0 && hasOld {
		msg.CommunityID = old.CommunityID
	}
	if msg.CommunityID == 0 || msg.ChannelID == 0 {
		return
	}

	author := msg.Author
	if author.ID == 0 {
		if hasOld {
			author = old.Author
		} else if msg.UserID > 0 {
			author.ID = msg.UserID
		}
	}
	if author.ID != 0 && (author.Username == "" || author.DisplayName == "") {
		if u, err := b.cache.User(author.ID); err == nil {
			if author.Username == "" {
				author.Username = u.Username
			}
			if author.DisplayName == "" {
				author.DisplayName = u.DisplayName
			}
			if author.AvatarURL == "" {
				author.AvatarURL = u.AvatarURL
			}
			if u.IsBot() {
				author.Bot = true
			}
		}
	}
	if author.IsBot() || (b.me != nil && author.ID == b.me.ID) {
		return
	}

	newContent := msg.Content
	oldContent := ""
	if hasOld {
		oldContent = old.Content
	}
	if msg.PreviousContent != nil {
		oldContent = *msg.PreviousContent
	}

	b.messages.Put(cachedMessage{
		ID:          msg.ID,
		ChannelID:   msg.ChannelID,
		CommunityID: msg.CommunityID,
		Content:     newContent,
		Author:      author,
	})

	if oldContent == newContent {
		return
	}
	if oldContent == "" && newContent == "" {
		return
	}

	b.logMessageEdit(msg.CommunityID, msg.ChannelID, msg.ID, author, oldContent, newContent)
}

func (b *Bot) handleMessageDelete(ev mooted.Event) {
	var data mooted.MessageDeleteEvent
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		b.log.Debug("could not decode MESSAGE_DELETE", "err", err)
		return
	}
	msgID := data.ID
	if msgID == 0 {
		msgID = data.MessageID
	}
	if msgID == 0 {
		return
	}
	old, hasOld := b.messages.Get(msgID)
	b.messages.Delete(msgID)

	if data.ChannelID == 0 && hasOld {
		data.ChannelID = old.ChannelID
	}
	if data.CommunityID == 0 && hasOld {
		data.CommunityID = old.CommunityID
	}
	if data.CommunityID == 0 || data.ChannelID == 0 {
		return
	}

	var author mooted.User
	switch {
	case data.Author != nil && data.Author.ID != 0:
		author = *data.Author
	case hasOld:
		author = old.Author
	case data.UserID != 0:
		author.ID = data.UserID
	case data.AuthorID != 0:
		author.ID = data.AuthorID
	}
	if author.ID != 0 && author.Username == "" {
		if u, err := b.cache.User(author.ID); err == nil {
			if author.Username == "" {
				author.Username = u.Username
			}
			if author.DisplayName == "" {
				author.DisplayName = u.DisplayName
			}
			if author.AvatarURL == "" {
				author.AvatarURL = u.AvatarURL
			}
			if u.IsBot() {
				author.Bot = true
			}
		}
	}
	if author.IsBot() || (b.me != nil && author.ID == b.me.ID) {
		return
	}

	content := data.Content
	if content == "" && hasOld {
		content = old.Content
	}
	b.logMessageDelete(data.CommunityID, data.ChannelID, msgID, author, content)
}

func (b *Bot) handleMemberAdd(ev mooted.Event) {
	var data mooted.MemberAddEvent
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		b.log.Debug("could not decode MEMBER_ADD", "err", err)
		return
	}
	if data.CommunityID == 0 || data.UserID == 0 {
		return
	}
	now := time.Now().Unix()

	// Look up the member for names, nickname (for later name-change logs) and current roles.
	member, err := b.api.GetMember(data.CommunityID, int64String(data.UserID))
	if err != nil {
		b.log.Debug("could not look up new member", "community_id", data.CommunityID, "user_id", data.UserID, "err", err)
	}
	user := data.User
	nickname := ""
	hasNickname := false
	currentRoles := data.RoleIDs
	if member != nil {
		u := member.User
		user = &u
		nickname = member.Nickname
		hasNickname = true
		currentRoles = member.RoleIDs
	}
	if user != nil {
		if err := b.db.RememberUser(data.CommunityID, data.UserID, user.Username, user.DisplayName, now); err != nil {
			b.log.Debug("could not remember user names", "err", err)
		}
	} else if data.Nickname != nil {
		nickname = *data.Nickname
		hasNickname = true
	}
	if hasNickname {
		if err := b.db.RememberNickname(data.CommunityID, data.UserID, nickname, now); err != nil {
			b.log.Debug("could not remember nickname", "err", err)
		}
	}

	b.logMemberJoin(data.CommunityID, data.UserID, user, nickname)
	b.assignAutoroles(data.CommunityID, data.UserID, currentRoles)
}

func (b *Bot) handleMemberRemove(ev mooted.Event) {
	var data mooted.MemberRemoveEvent
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		b.log.Debug("could not decode MEMBER_REMOVE", "err", err)
		return
	}
	if data.CommunityID == 0 || data.UserID == 0 {
		return
	}
	var user *mooted.User
	if data.User != nil {
		user = data.User
	}
	b.logMemberLeave(data.CommunityID, data.UserID, user, data.Reason)
}

func (b *Bot) handleMemberUpdate(ev mooted.Event) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(ev.Data, &raw); err != nil {
		b.log.Debug("could not decode MEMBER_UPDATE", "err", err)
		return
	}
	var data mooted.MemberUpdateEvent
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		b.log.Debug("could not decode MEMBER_UPDATE fields", "err", err)
		return
	}
	if data.CommunityID == 0 || data.UserID == 0 {
		return
	}
	now := time.Now().Unix()

	old, err := b.db.GetMemberName(data.CommunityID, data.UserID)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			b.log.Debug("could not read stored member names", "err", err)
		}
		old = nil
	}

	var (
		username, displayName string
		userKnown             bool
	)
	if data.User != nil {
		username, displayName = data.User.Username, data.User.DisplayName
		userKnown = true
	} else {
		if v, ok := raw["username"]; ok {
			_ = json.Unmarshal(v, &username)
			userKnown = true
		}
		if v, ok := raw["displayName"]; ok {
			_ = json.Unmarshal(v, &displayName)
			userKnown = true
		}
	}

	if old != nil && userKnown {
		if username != "" && old.Username != "" && username != old.Username {
			b.logNameChange(data.CommunityID, data.UserID, usernameOrEmpty(old.Username), "Username", old.Username, username)
		}
		if displayName != "" && old.DisplayName != "" && displayName != old.DisplayName {
			b.logNameChange(data.CommunityID, data.UserID, old.Username, "Display name", old.DisplayName, displayName)
		}
	}
	if userKnown {
		if err := b.db.RememberUser(data.CommunityID, data.UserID, username, displayName, now); err != nil {
			b.log.Debug("could not remember user names", "err", err)
		}
	}

	if v, ok := raw["nickname"]; ok {
		var newNick string
		if string(v) != "null" {
			_ = json.Unmarshal(v, &newNick)
		}
		if old != nil && old.HasNickname && old.Nickname != newNick {
			shownOld := old.Nickname
			if shownOld == "" {
				shownOld = "(none)"
			}
			shownNew := newNick
			if shownNew == "" {
				shownNew = "(none)"
			}
			b.logNameChange(data.CommunityID, data.UserID, usernameOrEmpty(old.Username), "Nickname", shownOld, shownNew)
		}
		if err := b.db.RememberNickname(data.CommunityID, data.UserID, newNick, now); err != nil {
			b.log.Debug("could not remember nickname", "err", err)
		}
	}
}

func usernameOrEmpty(s string) string {
	return strings.TrimSpace(s)
}
