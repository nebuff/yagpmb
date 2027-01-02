// Package bot contains the YAGPMB runtime: gateway polling, commands and features.
package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/config"
	"yagpmb/internal/store"
)

const metaCursor = "gateway_cursor"

// Bot is the YAGPMB runtime.
type Bot struct {
	cfg *config.Config
	api *mooted.Client
	db  *store.Store
	log *slog.Logger

	runCtx         context.Context
	me             *mooted.User
	started        time.Time
	cursor         int64
	cache          *Cache
	messages       *MessageCache
	spam           *SpamTracker
	commands       map[string]*Command
	commandOrder   []*Command
	httpClient     *http.Client
	triviaMu       sync.Mutex
	triviaSessions map[int64]*triviaSession
}

// New builds a Bot with all commands registered.
func New(cfg *config.Config, api *mooted.Client, db *store.Store, log *slog.Logger) *Bot {
	if log == nil {
		log = slog.Default()
	}
	b := &Bot{
		cfg:            cfg,
		api:            api,
		db:             db,
		log:            log,
		started:        time.Now(),
		cache:          newCache(api),
		messages:       newMessageCache(5000),
		spam:           newSpamTracker(),
		commands:       make(map[string]*Command),
		httpClient:     &http.Client{Timeout: 15 * time.Second},
		triviaSessions: make(map[int64]*triviaSession),
	}
	b.registerHelp()
	b.registerModeration()
	b.registerModerationExtra()
	b.registerGiveaways()
	b.registerUtility()
	b.registerReminders()
	b.registerReputation()
	b.registerPolls()
	b.registerCommunityEvents()
	b.registerTickets()
	b.registerVerification()
	b.registerServerStats()
	b.registerTrivia()
	b.registerStdCommands()
	b.registerLeveling()
	b.registerBulkRole()
	b.registerGUI()
	return b
}

// Run logs in, resumes the gateway cursor and polls events until ctx is canceled.
func (b *Bot) Run(ctx context.Context) error {
	b.runCtx = ctx
	me, err := b.api.GetCurrentBot(b.ctx())
	if err != nil {
		return fmt.Errorf("check bot token with GET /users/@me: %w", err)
	}
	b.me = me
	b.log.Info("connected to Mooted", "bot", me.Name(), "bot_id", me.ID, "username", me.Username)

	slashCmds := slashCommands()
	if _, err := b.api.ReplaceCommands(b.ctx(), slashCmds); err != nil {
		b.log.Warn("could not register slash commands", "err", err)
	} else {
		b.log.Info("slash commands registered", "count", len(slashCmds))
	}

	if communities, err := b.api.ListCommunities(b.ctx()); err != nil {
		b.log.Warn("could not list installed communities", "err", err)
	} else {
		names := make([]string, 0, len(communities))
		for _, c := range communities {
			names = append(names, fmt.Sprintf("%s (%d)", c.Name, c.CommunityID))
		}
		b.log.Info("installed communities", "count", len(communities), "communities", strings.Join(names, ", "))
		for _, c := range communities {
			b.maybeSendWelcomeDMForCommunity(c.CommunityID)
		}
	}

	gateway := b.api.Gateway()
	var gw *mooted.GatewayInfo
	if info, err := gateway.Info(ctx); err != nil {
		b.log.Warn("could not read gateway information", "err", err)
	} else {
		gw = info
		if !info.Bot.MessageContent {
			b.log.Warn("Message Content intent is OFF in the Mooted developer portal: other people's message text arrives empty, so commands, automod and custom commands cannot read it")
		}
		if !info.Bot.MembersIntent {
			b.log.Warn("Server Members intent is OFF in the Mooted developer portal: joins, leaves and autoroles will not arrive")
		}
	}

	resumed := false
	if v, ok, err := b.db.GetMeta(metaCursor); err != nil {
		return fmt.Errorf("read gateway cursor: %w", err)
	} else if ok {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			b.cursor = n
			resumed = true
		}
	}
	if !resumed {
		// No saved cursor: start from the newest event so old messages are not replayed.
		if gw != nil {
			b.cursor = gw.Cursor
		}
		b.saveCursor()
	}
	b.log.Info("gateway polling started", "cursor", b.cursor, "resumed", resumed)

	schedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go b.timedBanLoop(schedCtx)
	go b.giveawayLoop(schedCtx)
	go b.reminderLoop(schedCtx)
	go b.statsLoop(schedCtx)
	go b.feedLoop(schedCtx)

	return b.pollLoop(ctx, gateway)
}

func (b *Bot) saveCursor() {
	if err := b.db.SetMeta(metaCursor, strconv.FormatInt(b.cursor, 10)); err != nil {
		b.log.Warn("could not save gateway cursor", "err", err)
	}
}

func (b *Bot) setCursor(cursor int64) {
	if cursor == b.cursor {
		return
	}
	b.cursor = cursor
	b.saveCursor()
}

func (b *Bot) pollLoop(ctx context.Context, gateway *mooted.Gateway) error {
	for {
		if ctx.Err() != nil {
			return nil
		}
		resp, err := gateway.Poll(ctx, b.cursor)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var apiErr *mooted.APIError
			if errors.As(err, &apiErr) {
				if apiErr.Code == mooted.ErrorCodeGatewayReplayLimit && apiErr.Cursor != nil {
					b.setCursor(*apiErr.Cursor)
					b.log.Warn("gateway replay limit hit; continuing from the cursor Mooted returned", "cursor", *apiErr.Cursor)
					continue
				}
				if apiErr.StatusCode == 401 {
					b.log.Error("gateway rejected the bot token; check MOOTED_BOT_TOKEN", "err", err)
					if !sleepCtx(ctx, 30*time.Second) {
						return nil
					}
					continue
				}
				wait := apiErr.RetryAfter
				if wait <= 0 {
					wait = 2 * time.Second
				}
				if wait > 30*time.Second {
					wait = 30 * time.Second
				}
				b.log.Warn("gateway poll failed; retrying", "err", err, "retry_in", wait.Round(time.Second))
				if !sleepCtx(ctx, wait) {
					return nil
				}
				continue
			}
			b.log.Warn("gateway poll failed; retrying", "err", err)
			if !sleepCtx(ctx, 2*time.Second) {
				return nil
			}
			continue
		}

		for _, ev := range resp.Events {
			b.handleEvent(ev)
			if ev.ID > 0 {
				b.setCursor(ev.ID)
			}
			if ctx.Err() != nil {
				return nil
			}
		}
		if resp.Cursor != b.cursor {
			b.setCursor(resp.Cursor)
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (b *Bot) handleEvent(ev mooted.Event) {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("panic while handling event", "type", ev.Type, "event_id", ev.ID, "panic", r, "stack", string(debug.Stack()))
		}
	}()

	switch ev.Type {
	case "MESSAGE_CREATE":
		b.handleMessageCreate(ev)
	case "MESSAGE_UPDATE":
		b.handleMessageUpdate(ev)
	case "MESSAGE_DELETE":
		b.handleMessageDelete(ev)
	case "MESSAGE_REACTION_ADD":
		b.handleReactionEvent(ev, true)
	case "MESSAGE_REACTION_REMOVE":
		b.handleReactionEvent(ev, false)
	case "MEMBER_ADD":
		b.handleMemberAdd(ev)
	case "MEMBER_REMOVE":
		b.handleMemberRemove(ev)
	case "MEMBER_UPDATE":
		b.handleMemberUpdate(ev)
	case "COMMUNITY_CREATE":
		var data mooted.CommunityCreateEvent
		if json.Unmarshal(ev.Data, &data) == nil && data.CommunityID != 0 {
			b.cache.InvalidateCommunity(data.CommunityID)
			b.maybeSendWelcomeDM(data.CommunityID, data.OwnerID, data.Name)
		}
	case "COMMUNITY_DELETE":
		var data mooted.CommunityDeleteEvent
		if json.Unmarshal(ev.Data, &data) == nil && data.CommunityID != 0 {
			b.cache.InvalidateCommunity(data.CommunityID)
			b.cache.InvalidateChannels(data.CommunityID)
			b.cache.InvalidateRoles(data.CommunityID)
			b.log.Info("bot was removed from a community", "community_id", data.CommunityID)
		}
	case "CHANNEL_CREATE", "CHANNEL_UPDATE", "CHANNEL_DELETE":
		var data mooted.ChannelEvent
		if json.Unmarshal(ev.Data, &data) == nil && data.CommunityID != 0 {
			b.cache.InvalidateChannels(data.CommunityID)
			b.handleChannelEvent(strings.ToUpper(ev.Type), &data)
		}
	case "ROLE_CREATE", "ROLE_UPDATE", "ROLE_DELETE":
		var data mooted.RoleEvent
		if json.Unmarshal(ev.Data, &data) == nil && data.CommunityID != 0 {
			b.cache.InvalidateRoles(data.CommunityID)
			b.handleRoleEvent(strings.ToUpper(ev.Type), &data)
		}
	case "MEMBER_BAN_ADD", "MEMBER_BAN_REMOVE":
		b.handleBanEvent(ev.Type == "MEMBER_BAN_ADD", ev)
	case "VOICE_STATE_UPDATE":
		b.handleVoiceStateUpdate(ev)
	case "INTERACTION_CREATE":
		b.handleInteraction(ev)
	}
}

// ---------------------------------------------------------------------------
// Sending messages

func (b *Bot) send(channelID int64, msg mooted.MessageOptions) (*mooted.Message, error) {
	if msg.AllowedMentions == nil {
		msg.AllowedMentions = mooted.NoMentions()
	}
	msg.Content = truncate(msg.Content, 4000)
	return b.api.SendMessage(b.ctx(), channelID, msg)
}

func (b *Bot) sendEmbed(channelID int64, embed mooted.Embed) error {
	_, err := b.send(channelID, mooted.MessageOptions{Embeds: []mooted.Embed{embed}})
	return err
}

// reply sends a plain command response without pinging anybody. For slash
// commands the response is sent as the interaction reply instead.
func (b *Bot) reply(c *CmdCtx, text string) {
	if c == nil {
		return
	}
	if c.interaction != nil {
		if c.replied {
			b.log.Debug("skipping second reply to an interaction", "interaction_id", c.interaction.ID)
			return
		}
		c.replied = true
		b.respondInteraction(c.interaction, text)
		return
	}
	if _, err := b.send(c.ChannelID, mooted.MessageOptions{Content: text}); err != nil {
		b.log.Warn("could not send reply", "channel_id", c.ChannelID, "err", err)
	}
}

// replyEmbed sends a command response with one embed. For slash commands the
// response is sent as the hidden interaction reply instead.
func (b *Bot) replyEmbed(c *CmdCtx, embed mooted.Embed) {
	if c == nil {
		return
	}
	if c.interaction != nil {
		if c.replied {
			return
		}
		c.replied = true
		_, err := b.api.RespondToInteraction(b.ctx(), c.interaction.ID, mooted.InteractionResponse{
			Type:            "reply",
			Ephemeral:       true,
			Embeds:          []mooted.Embed{embed},
			AllowedMentions: mooted.NoMentions(),
		})
		if err != nil {
			b.log.Warn("could not answer interaction", "interaction_id", c.interaction.ID, "err", err)
		}
		return
	}
	if err := b.sendEmbed(c.ChannelID, embed); err != nil {
		b.log.Warn("could not send embed reply", "channel_id", c.ChannelID, "err", err)
	}
}

// replyTemp sends a reply and deletes it after a short delay (used by clean).
func (b *Bot) replyTemp(c *CmdCtx, text string, d time.Duration) {
	if c == nil {
		return
	}
	if c.interaction != nil {
		if c.replied {
			return
		}
		c.replied = true
		id := c.interaction.ID
		_, err := b.api.RespondToInteraction(b.ctx(), id, mooted.InteractionResponse{
			Type:            "reply",
			Ephemeral:       true,
			Content:         truncate(text, 4000),
			AllowedMentions: mooted.NoMentions(),
		})
		if err != nil {
			b.log.Warn("could not answer interaction", "interaction_id", id, "err", err)
			return
		}
		go func() {
			time.Sleep(d)
			if err := b.api.DeleteInteractionResponse(b.ctx(), id); err != nil && !isNotFound(err) {
				b.log.Debug("could not delete interaction response", "interaction_id", id, "err", err)
			}
		}()
		return
	}
	msg, err := b.send(c.ChannelID, mooted.MessageOptions{Content: text})
	if err != nil {
		b.log.Warn("could not send reply", "channel_id", c.ChannelID, "err", err)
		return
	}
	if msg == nil || msg.ID == 0 {
		return
	}
	go func(channelID, messageID int64) {
		time.Sleep(d)
		if err := b.api.DeleteMessage(b.ctx(), channelID, messageID); err != nil && !isNotFound(err) {
			b.log.Debug("could not delete temporary reply", "channel_id", channelID, "message_id", messageID, "err", err)
		}
	}(c.ChannelID, msg.ID)
}

// replyAPIError shows a Mooted API error to the user and logs it.
func (b *Bot) replyAPIError(c *CmdCtx, err error) {
	if err == nil {
		return
	}
	name := ""
	if c != nil && c.command != nil {
		name = c.command.Name
	}
	b.log.Warn("command failed", "command", name, "err", err)
	if c != nil {
		b.reply(c, "❌ "+truncate(apiErrorText(err), 1500))
	}
}

// hasPermission checks the cached member's resolved community permissions.
func (b *Bot) hasPermission(communityID, userID int64, perms ...string) (bool, error) {
	if len(perms) == 0 {
		return true, nil
	}
	m, err := b.cache.Member(b.ctx(), communityID, userID)
	if err != nil {
		return false, err
	}
	for _, p := range perms {
		if m.HasPermission(p) {
			return true, nil
		}
	}
	return false, nil
}
