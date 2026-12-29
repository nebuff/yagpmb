package bot

import (
	"context"
	"errors"
	"runtime/debug"
	"time"

	"github.com/nebuff/mooted-go"
)

// timedBanLoop lifts timed bans when they expire. Mooted bans have no duration,
// so YAGPMB stores the expiry in SQLite and unbans when the time comes.
func (b *Bot) timedBanLoop(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	b.processDueBans()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.processDueBans()
		}
	}
}

func (b *Bot) processDueBans() {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("panic in timed ban loop", "panic", r, "stack", string(debug.Stack()))
		}
	}()

	due, err := b.db.DueTimedBans(time.Now().Unix())
	if err != nil {
		b.log.Error("could not read due timed bans", "err", err)
		return
	}
	for _, tb := range due {
		if err := b.api.UnbanMember(b.ctx(), tb.CommunityID, tb.UserID); err != nil {
			var ae *mooted.APIError
			if errors.As(err, &ae) && ae.IsNotFound() {
				// The ban is already gone (lifted by hand or by another moderator).
				if err := b.db.DeleteTimedBan(tb.ID); err != nil {
					b.log.Warn("could not delete finished timed ban", "err", err)
				}
				continue
			}
			b.log.Warn("timed unban failed; will retry", "community_id", tb.CommunityID, "user_id", tb.UserID, "err", err)
			if err := b.db.SetTimedBanError(tb.ID, err.Error()); err != nil {
				b.log.Debug("could not save timed ban error", "err", err)
			}
			continue
		}
		if err := b.db.DeleteTimedBan(tb.ID); err != nil {
			b.log.Warn("could not delete finished timed ban", "err", err)
		}
		reason := "Timed ban expired"
		if tb.Reason != "" {
			reason += " (original reason: " + tb.Reason + ")"
		}
		b.logModAction(tb.CommunityID, "unban", tb.UserID, tb.UserName, 0, "Timed ban expiry", reason, 0)
		b.log.Info("timed ban expired; unbanned", "community_id", tb.CommunityID, "user_id", tb.UserID)
	}
}
