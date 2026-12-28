package mooted

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	restTimeout = 25 * time.Second
	pollTimeout = 45 * time.Second
	maxAttempts = 5
	maxBodySize = 8 << 20
)

// APIError is a non-2xx response from Mooted (or a transport error with a status).
type APIError struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
	Cursor     *int64
}

func (e *APIError) Error() string {
	parts := []string{fmt.Sprintf("mooted API HTTP %d", e.Status)}
	if e.Code != "" {
		parts = append(parts, e.Code)
	}
	if e.Message != "" {
		parts = append(parts, e.Message)
	}
	return strings.Join(parts, ": ")
}

// IsNotFound reports a 404 response.
func (e *APIError) IsNotFound() bool { return e.Status == http.StatusNotFound }

// UserMessage returns a short message that is safe to show in chat.
func (e *APIError) UserMessage() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Code != "" {
		return e.Code
	}
	return fmt.Sprintf("Mooted API error (HTTP %d)", e.Status)
}

// Client talks to the Mooted Bot API with Authorization: Bot $TOKEN.
type Client struct {
	baseURL  string
	token    string
	log      *slog.Logger
	http     *http.Client
	pollHTTP *http.Client

	mu           sync.Mutex
	blockedUntil time.Time
}

// NewClient creates a REST client. baseURL is the API root, e.g. https://mooted.app/api/v1.
func NewClient(baseURL, token string, log *slog.Logger) *Client {
	if log == nil {
		log = slog.Default()
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 16
	transport.MaxIdleConnsPerHost = 8
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		token:    token,
		log:      log,
		http:     &http.Client{Timeout: restTimeout, Transport: transport},
		pollHTTP: &http.Client{Timeout: pollTimeout, Transport: transport},
	}
}

// ---------------------------------------------------------------------------
// Core request handling

type errorBody struct {
	Error         string   `json:"error"`
	Message       string   `json:"message"`
	Code          string   `json:"code"`
	RetryAfter    *float64 `json:"retry_after"`
	RetryAfterAlt *float64 `json:"retryAfter"`
	Cursor        *int64   `json:"cursor"`
}

func parseAPIError(status int, h http.Header, body []byte) *APIError {
	e := &APIError{Status: status}
	var eb errorBody
	if len(body) > 0 && json.Unmarshal(body, &eb) == nil {
		e.Message = eb.Error
		if e.Message == "" {
			e.Message = eb.Message
		}
		e.Code = eb.Code
		switch {
		case eb.RetryAfter != nil:
			e.RetryAfter = time.Duration(*eb.RetryAfter * float64(time.Second))
		case eb.RetryAfterAlt != nil:
			e.RetryAfter = time.Duration(*eb.RetryAfterAlt * float64(time.Second))
		}
		e.Cursor = eb.Cursor
	}
	if h != nil {
		if ra := parseRetryAfterHeader(h.Get("Retry-After")); ra > 0 {
			e.RetryAfter = ra
		}
	}
	return e
}

func parseRetryAfterHeader(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.ParseFloat(v, 64); err == nil {
		if secs < 0 {
			return 0
		}
		return time.Duration(secs * float64(time.Second))
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// waitForBudget blocks until the REST minute budget has room again.
func (c *Client) waitForBudget() {
	for {
		c.mu.Lock()
		until := c.blockedUntil
		c.mu.Unlock()
		d := time.Until(until)
		if d <= 0 {
			return
		}
		if d > 90*time.Second {
			d = 90 * time.Second
		}
		time.Sleep(d)
	}
}

func (c *Client) blockFor(d time.Duration) {
	if d <= 0 {
		return
	}
	until := time.Now().Add(d)
	c.mu.Lock()
	if until.After(c.blockedUntil) {
		c.blockedUntil = until
	}
	c.mu.Unlock()
}

// updateRateLimit reads the X-RateLimit-* headers and pauses when the minute is spent.
func (c *Client) updateRateLimit(h http.Header) {
	rem, errRem := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	reset, errReset := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	if errRem != nil || errReset != nil {
		return
	}
	if rem > 0 {
		return
	}
	until := time.Unix(reset, 0).Add(300 * time.Millisecond)
	if d := time.Until(until); d > 0 {
		c.blockFor(d)
	}
}

// do sends one REST request with 429 and 5xx retries. It returns an *APIError for non-2xx.
func (c *Client) do(method, path string, body any, out any) error {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
	}

	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		c.waitForBudget()

		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequest(method, c.baseURL+path, reader)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bot "+c.token)
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("%s %s: %w", method, path, err)
			if attempt < 2 {
				time.Sleep(time.Duration(attempt+1) * time.Second)
				continue
			}
			return lastErr
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("%s %s: read response: %w", method, path, readErr)
			continue
		}

		c.updateRateLimit(resp.Header)

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if out != nil && len(data) > 0 {
				if err := json.Unmarshal(data, out); err != nil {
					return fmt.Errorf("%s %s: decode response: %w", method, path, err)
				}
			}
			return nil
		}

		apiErr := parseAPIError(resp.StatusCode, resp.Header, data)
		lastErr = apiErr

		if resp.StatusCode == http.StatusTooManyRequests {
			wait := apiErr.RetryAfter
			if wait <= 0 {
				wait = time.Second
			}
			if wait > 90*time.Second {
				return apiErr
			}
			c.blockFor(wait + 100*time.Millisecond)
			continue
		}
		if resp.StatusCode >= 500 && attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * time.Second)
			continue
		}
		return apiErr
	}
	if lastErr == nil {
		lastErr = errors.New("request failed after retries")
	}
	return lastErr
}

func (c *Client) get(path string, out any) error { return c.do(http.MethodGet, path, nil, out) }
func (c *Client) post(path string, body, out any) error {
	return c.do(http.MethodPost, path, body, out)
}
func (c *Client) patch(path string, body, out any) error {
	return c.do(http.MethodPatch, path, body, out)
}
func (c *Client) put(path string, body, out any) error { return c.do(http.MethodPut, path, body, out) }
func (c *Client) del(path string, body any) error      { return c.do(http.MethodDelete, path, body, nil) }

// ---------------------------------------------------------------------------
// Gateway

// PollEvents waits up to ~25 seconds for events after the given cursor.
// Polls are not counted toward the REST budget.
func (c *Client) PollEvents(ctx context.Context, after int64) (*EventsResponse, error) {
	u := c.baseURL + "/gateway/events?after=" + strconv.FormatInt(after, 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bot "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.pollHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, parseAPIError(resp.StatusCode, resp.Header, data)
	}
	var out EventsResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decode gateway events: %w", err)
	}
	return &out, nil
}

// GetGateway returns gateway info and the newest cursor.
func (c *Client) GetGateway() (*GatewayInfo, error) {
	var out GatewayInfo
	if err := c.get("/gateway", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ---------------------------------------------------------------------------
// Bot, communities, channels, roles, members

// GetMe returns the bot account behind the token.
func (c *Client) GetMe() (*User, error) {
	var out User
	if err := c.get("/users/@me", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetCommunities lists communities the bot is installed in.
func (c *Client) GetCommunities() ([]CommunityListItem, error) {
	var out struct {
		Communities []CommunityListItem `json:"communities"`
	}
	if err := c.get("/communities", &out); err != nil {
		return nil, err
	}
	return out.Communities, nil
}

// GetCommunity returns one community.
func (c *Client) GetCommunity(communityID int64) (*Community, error) {
	var out Community
	if err := c.get(fmt.Sprintf("/communities/%d", communityID), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetChannels lists channels the bot can see in a community.
func (c *Client) GetChannels(communityID int64) ([]Channel, error) {
	var out struct {
		Channels []Channel `json:"channels"`
	}
	if err := c.get(fmt.Sprintf("/communities/%d/channels", communityID), &out); err != nil {
		return nil, err
	}
	return out.Channels, nil
}

// GetRoles lists community roles, highest first.
func (c *Client) GetRoles(communityID int64) ([]Role, error) {
	var out struct {
		Roles []Role `json:"roles"`
	}
	if err := c.get(fmt.Sprintf("/communities/%d/roles", communityID), &out); err != nil {
		return nil, err
	}
	return out.Roles, nil
}

// GetMember returns one member. userID may be an internal ID or a public ID.
func (c *Client) GetMember(communityID int64, userID string) (*Member, error) {
	var out Member
	path := fmt.Sprintf("/communities/%d/members/%s", communityID, url.PathEscape(userID))
	if err := c.get(path, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetUser returns a user who shares a community with the bot.
func (c *Client) GetUser(userID string) (*User, error) {
	var out User
	if err := c.get("/users/"+url.PathEscape(userID), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetBan returns one ban, or a 404 APIError when the user is not banned.
func (c *Client) GetBan(communityID, userID int64) (*Ban, error) {
	var out Ban
	if err := c.get(fmt.Sprintf("/communities/%d/bans/%d", communityID, userID), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ---------------------------------------------------------------------------
// Messages

// SendMessage posts a message to a text channel.
func (c *Client) SendMessage(channelID int64, msg SendMessage) (*Message, error) {
	var out Message
	if err := c.post(fmt.Sprintf("/channels/%d/messages", channelID), msg, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// EditMessage edits a message the bot sent.
func (c *Client) EditMessage(channelID, messageID int64, msg SendMessage) (*Message, error) {
	var out Message
	if err := c.patch(fmt.Sprintf("/channels/%d/messages/%d", channelID, messageID), msg, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteMessage deletes a message.
func (c *Client) DeleteMessage(channelID, messageID int64) error {
	return c.del(fmt.Sprintf("/channels/%d/messages/%d", channelID, messageID), nil)
}

// GetMessage returns one message.
func (c *Client) GetMessage(channelID, messageID int64) (*Message, error) {
	var out Message
	if err := c.get(fmt.Sprintf("/channels/%d/messages/%d", channelID, messageID), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetMessages reads channel history, newest first. before=0 starts at the newest message.
func (c *Client) GetMessages(channelID int64, limit int, before int64) ([]Message, error) {
	if limit < 1 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}
	path := fmt.Sprintf("/channels/%d/messages?limit=%d", channelID, limit)
	if before > 0 {
		path += "&before=" + strconv.FormatInt(before, 10)
	}
	var out struct {
		Messages []Message `json:"messages"`
	}
	if err := c.get(path, &out); err != nil {
		return nil, err
	}
	return out.Messages, nil
}

// AddReaction adds the bot's reaction to a message.
func (c *Client) AddReaction(channelID, messageID int64, emoji string) error {
	return c.put(fmt.Sprintf("/channels/%d/messages/%d/reactions/%s", channelID, messageID, url.PathEscape(emoji)), nil, nil)
}

// RemoveOwnReaction removes the bot's own reaction from a message.
func (c *Client) RemoveOwnReaction(channelID, messageID int64, emoji string) error {
	return c.del(fmt.Sprintf("/channels/%d/messages/%d/reactions/%s", channelID, messageID, url.PathEscape(emoji)), nil)
}

// RemoveUserReaction removes someone else's reaction from a message.
func (c *Client) RemoveUserReaction(channelID, messageID int64, emoji string, userID int64) error {
	return c.del(fmt.Sprintf("/channels/%d/messages/%d/reactions/%s/%d", channelID, messageID, url.PathEscape(emoji), userID), nil)
}

// BulkDeleteMessages deletes up to 100 messages from one channel and returns the deleted IDs.
func (c *Client) BulkDeleteMessages(channelID int64, ids []int64, reason string) ([]int64, error) {
	body := struct {
		Messages []int64 `json:"messages"`
		Reason   string  `json:"reason,omitempty"`
	}{Messages: ids, Reason: reason}
	var out struct {
		Deleted []int64 `json:"deleted"`
	}
	if err := c.post(fmt.Sprintf("/channels/%d/messages/bulk-delete", channelID), body, &out); err != nil {
		return nil, err
	}
	return out.Deleted, nil
}

// ---------------------------------------------------------------------------
// Moderation and roles

// KickMember removes a member from a community.
func (c *Client) KickMember(communityID, userID int64, reason string) error {
	path := fmt.Sprintf("/communities/%d/members/%d", communityID, userID)
	if reason == "" {
		return c.del(path, nil)
	}
	return c.del(path, map[string]string{"reason": reason})
}

// BanMember bans a member. deleteMessageSeconds is clamped to 0..604800 by Mooted.
func (c *Client) BanMember(communityID, userID int64, reason string, deleteMessageSeconds int) error {
	body := struct {
		Reason               string `json:"reason,omitempty"`
		DeleteMessageSeconds int    `json:"deleteMessageSeconds,omitempty"`
	}{Reason: reason, DeleteMessageSeconds: deleteMessageSeconds}
	return c.put(fmt.Sprintf("/communities/%d/bans/%d", communityID, userID), body, nil)
}

// UnbanMember lifts a ban.
func (c *Client) UnbanMember(communityID, userID int64) error {
	return c.del(fmt.Sprintf("/communities/%d/bans/%d", communityID, userID), nil)
}

// SetTimeout times a member out until the given time, or lifts the timeout when until is nil.
func (c *Client) SetTimeout(communityID, userID int64, until *time.Time, reason string) (*Member, error) {
	body := struct {
		TimeoutUntil *string `json:"timeoutUntil"`
		Reason       string  `json:"reason,omitempty"`
	}{Reason: reason}
	if until != nil {
		v := until.UTC().Format("2006-01-02T15:04:05.000Z")
		body.TimeoutUntil = &v
	}
	var out Member
	if err := c.patch(fmt.Sprintf("/communities/%d/members/%d", communityID, userID), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddMemberRole gives a member a role.
func (c *Client) AddMemberRole(communityID, userID, roleID int64) error {
	return c.put(fmt.Sprintf("/communities/%d/members/%d/roles/%d", communityID, userID, roleID), nil, nil)
}

// RemoveMemberRole takes a role from a member.
func (c *Client) RemoveMemberRole(communityID, userID, roleID int64) error {
	return c.del(fmt.Sprintf("/communities/%d/members/%d/roles/%d", communityID, userID, roleID), nil)
}

// ---------------------------------------------------------------------------
// Slash commands and interactions

// ReplaceCommands replaces the application's whole slash command list.
func (c *Client) ReplaceCommands(commands []ApplicationCommand) error {
	body := struct {
		Commands []ApplicationCommand `json:"commands"`
	}{Commands: commands}
	return c.put("/applications/@me/commands", body, nil)
}

// RespondInteraction answers an interaction. An empty Type means "reply".
func (c *Client) RespondInteraction(interactionID string, resp InteractionResponse) error {
	if resp.Type == "" {
		resp.Type = "reply"
	}
	return c.post("/interactions/"+url.PathEscape(interactionID)+"/response", resp, nil)
}

// DeleteInteractionResponse deletes the original response to an interaction.
func (c *Client) DeleteInteractionResponse(interactionID string) error {
	return c.del("/interactions/"+url.PathEscape(interactionID)+"/response", nil)
}
