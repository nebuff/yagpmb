package bot

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/nebuff/mooted-go"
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
	if b.moduleActive(msg.CommunityID, "serverstats") {
		if err := b.db.BumpMessageStat(msg.CommunityID, now.UTC().Format("2006-01-02")); err != nil {
			b.log.Debug("could not bump message stat", "err", err)
		}
	}

	b.messages.Put(cachedMessage{
		ID:          msg.ID,
		ChannelID:   msg.ChannelID,
		CommunityID: msg.CommunityID,
		Content:     msg.Content,
		Author:      msg.Author,
	})
	b.spam.Record(spamKey(msg.CommunityID, msg.ChannelID, msg.Author.ID), msg.Content, now)

	// Trivia answers are handled before automod and custom commands.
	if b.handleTriviaAnswer(&msg) {
		return
	}

	// Auto moderation first: a rule may delete the message and punish the author.
	if b.handleAutomod(&msg, now) {
		return
	}
	b.trackLevelingMessage(&msg, now)
	if msg.Content == "" {
		return
	}

	b.runCustomCommands(&msg)
}

func (b *Bot) handleMessageUpdate(ev mooted.Event) {
	var data mooted.MessageUpdateEvent
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		b.log.Debug("could not decode MESSAGE_UPDATE", "err", err)
		return
	}
	msg := data.Message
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
		if u, err := b.cache.User(b.ctx(), author.ID); err == nil {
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
	if data.PreviousContent != "" {
		oldContent = data.PreviousContent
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

	author := data.Author
	if author.ID == 0 {
		switch {
		case hasOld:
			author = old.Author
		case data.AuthorID != 0:
			author.ID = data.AuthorID
		case data.UserID != 0:
			author.ID = data.UserID
		}
	}
	if author.ID != 0 && author.Username == "" {
		if u, err := b.cache.User(b.ctx(), author.ID); err == nil {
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
	if err := b.db.AddDeletedMessage(&store.DeletedMessage{
		CommunityID: data.CommunityID,
		ChannelID:   data.ChannelID,
		MessageID:   msgID,
		AuthorID:    author.ID,
		AuthorName:  author.Name(),
		Content:     content,
		DeletedAt:   nowUnix(),
	}); err != nil {
		b.log.Debug("could not save deleted message", "err", err)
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
	member, err := b.api.GetMember(b.ctx(), data.CommunityID, int64String(data.UserID))
	if err != nil {
		b.log.Debug("could not look up new member", "community_id", data.CommunityID, "user_id", data.UserID, "err", err)
	}
	user := data.User
	hasUser := user.ID != 0
	nickname := ""
	hasNickname := false
	currentRoles := data.RoleIDs
	if member != nil {
		user = member.User
		hasUser = user.ID != 0
		nickname = member.Nickname
		hasNickname = true
		currentRoles = member.RoleIDs
	}
	if hasUser {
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
	if hasUser {
		_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "username", user.Username, now)
		_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "display", user.DisplayName, now)
	}
	if hasNickname && nickname != "" {
		_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "nickname", nickname, now)
	}

	var userPtr *mooted.User
	if hasUser {
		userPtr = &user
	}
	b.logMemberJoin(data.CommunityID, data.UserID, userPtr, nickname)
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
	if data.User.ID != 0 {
		u := data.User
		user = &u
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
	if data.User.ID != 0 {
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
			_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "username", old.Username, now)
			_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "username", username, now)
			b.logNameChange(data.CommunityID, data.UserID, usernameOrEmpty(old.Username), "Username", old.Username, username)
		}
		if displayName != "" && old.DisplayName != "" && displayName != old.DisplayName {
			_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "display", old.DisplayName, now)
			_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "display", displayName, now)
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
			if old.Nickname != "" {
				_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "nickname", old.Nickname, now)
			}
			if newNick != "" {
				_ = b.db.AddMemberHistory(data.CommunityID, data.UserID, "nickname", newNick, now)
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
