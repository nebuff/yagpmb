package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"yagpmb/internal/config"
	"yagpmb/internal/mooted"
	"yagpmb/internal/store"
)

// ---------------------------------------------------------------------------
// Fake Mooted API server

type recordedCall struct {
	Method string
	Path   string
	Body   string
}

type fakeMooted struct {
	t           *testing.T
	mu          sync.Mutex
	calls       []recordedCall
	overrides   map[string]http.HandlerFunc
	permissions map[int64][]string
	nextID      int64
	srv         *httptest.Server
}

func newFakeMooted(t *testing.T) *fakeMooted {
	t.Helper()
	f := &fakeMooted{
		t:         t,
		overrides: map[string]http.HandlerFunc{},
		nextID:    6000,
		permissions: map[int64][]string{
			100: {"viewChannel", "sendMessages", "readHistory", "manageMessages", "kickMembers", "banMembers", "moderateMembers", "manageChannels", "manageRoles", "manageCommunity"},
			200: {"viewChannel", "sendMessages", "readHistory"},
			2:   {"viewChannel", "sendMessages"},
		},
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeMooted) override(method, path string, h http.HandlerFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.overrides[method+" "+path] = h
}

func (f *fakeMooted) resetCalls() {
	f.mu.Lock()
	f.calls = nil
	f.mu.Unlock()
}

func (f *fakeMooted) callsMatching(method, pathPart string) []recordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []recordedCall
	for _, c := range f.calls {
		if (method == "" || c.Method == method) && strings.Contains(c.Path, pathPart) {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeMooted) nextMessageID() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	return f.nextID
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func memberMap(uid int64, perms []string) map[string]any {
	if perms == nil {
		perms = []string{}
	}
	m := map[string]any{
		"id": uid, "username": fmt.Sprintf("user%d", uid), "displayName": fmt.Sprintf("User %d", uid),
		"bot": 0, "roleIds": []int64{}, "permissions": perms, "owner": false,
	}
	if uid == 2 {
		m["username"] = "sam"
		m["displayName"] = "Sam"
		m["nickname"] = "Sam"
		m["timeoutUntil"] = "2099-01-01T00:00:00.000Z"
	}
	return m
}

func (f *fakeMooted) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))

	key := r.Method + " " + r.URL.Path
	f.mu.Lock()
	f.calls = append(f.calls, recordedCall{Method: r.Method, Path: r.URL.RequestURI(), Body: string(body)})
	h := f.overrides[key]
	f.mu.Unlock()
	if h != nil {
		h(w, r)
		return
	}

	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && path == "/api/v1/users/@me":
		writeJSON(w, 200, map[string]any{"id": 999, "username": "yagpmb#0001", "displayName": "YAGPMB", "bot": true})
	case r.Method == http.MethodGet && path == "/api/v1/communities":
		writeJSON(w, 200, map[string]any{"communities": []any{map[string]any{"communityId": 1, "name": "Test Community"}}})
	case r.Method == http.MethodGet && path == "/api/v1/communities/1":
		writeJSON(w, 200, map[string]any{"id": 1, "name": "Test Community", "everyoneRoleId": 1, "ownerId": 100, "memberCount": 12, "createdAt": "2026-01-02 03:04:05"})
	case r.Method == http.MethodGet && path == "/api/v1/communities/1/channels":
		writeJSON(w, 200, map[string]any{"channels": []any{
			map[string]any{"id": 10, "name": "general", "kind": "text"},
			map[string]any{"id": 11, "name": "mod-log", "kind": "text"},
			map[string]any{"id": 12, "name": "logs", "kind": "text"},
		}})
	case r.Method == http.MethodGet && path == "/api/v1/communities/1/roles":
		writeJSON(w, 200, map[string]any{"roles": []any{
			map[string]any{"id": 1, "name": "@everyone", "position": 0},
			map[string]any{"id": 7, "name": "Member", "position": 1},
			map[string]any{"id": 8, "name": "Staff", "position": 2},
		}})
	case strings.HasPrefix(path, "/api/v1/communities/1/members/"):
		rest := strings.TrimPrefix(path, "/api/v1/communities/1/members/")
		if strings.Contains(rest, "/roles/") {
			if r.Method == http.MethodPut || r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			writeJSON(w, 404, map[string]any{"error": "not found", "code": "NOT_FOUND"})
			return
		}
		uid, err := strconv.ParseInt(rest, 10, 64)
		if err != nil {
			writeJSON(w, 404, map[string]any{"error": "not found", "code": "NOT_FOUND"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			perms, ok := f.permissions[uid]
			if !ok {
				writeJSON(w, 404, map[string]any{"error": "Member not found", "code": "NOT_FOUND"})
				return
			}
			writeJSON(w, 200, memberMap(uid, perms))
		case http.MethodPatch:
			writeJSON(w, 200, memberMap(uid, f.permissions[uid]))
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			writeJSON(w, 404, map[string]any{"error": "not found", "code": "NOT_FOUND"})
		}
	case strings.HasPrefix(path, "/api/v1/communities/1/bans/"):
		switch r.Method {
		case http.MethodPut, http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			writeJSON(w, 404, map[string]any{"error": "This user is not banned.", "code": "NOT_FOUND"})
		}
	case strings.HasPrefix(path, "/api/v1/users/"):
		idStr := strings.TrimPrefix(path, "/api/v1/users/")
		uid, _ := strconv.ParseInt(idStr, 10, 64)
		writeJSON(w, 200, map[string]any{"id": uid, "username": fmt.Sprintf("user%d", uid), "displayName": fmt.Sprintf("User %d", uid), "bot": 0})
	case r.Method == http.MethodPut && path == "/api/v1/applications/@me/commands":
		writeJSON(w, 200, map[string]any{"commands": []any{}})
	case strings.HasPrefix(path, "/api/v1/interactions/") && strings.HasSuffix(path, "/response"):
		switch r.Method {
		case http.MethodPost:
			writeJSON(w, 201, map[string]any{"id": f.nextMessageID(), "channelId": 10, "content": ""})
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			writeJSON(w, 405, map[string]any{"error": "method not allowed", "code": "METHOD_NOT_ALLOWED"})
		}
	case strings.HasPrefix(path, "/api/v1/channels/"):
		f.serveChannel(w, r)
	default:
		writeJSON(w, 404, map[string]any{"error": "not found: " + path, "code": "NOT_FOUND"})
	}
}

func (f *fakeMooted) serveChannel(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/channels/")
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[1] != "messages" {
		writeJSON(w, 404, map[string]any{"error": "not found", "code": "NOT_FOUND"})
		return
	}
	cid, _ := strconv.ParseInt(parts[0], 10, 64)
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodPost:
			var body mooted.SendMessage
			_ = json.NewDecoder(r.Body).Decode(&body)
			id := f.nextMessageID()
			writeJSON(w, 201, map[string]any{"id": id, "channelId": cid, "content": body.Content, "embeds": body.Embeds})
		case http.MethodGet:
			writeJSON(w, 200, map[string]any{"messages": []any{}})
		default:
			writeJSON(w, 405, map[string]any{"error": "method not allowed", "code": "METHOD_NOT_ALLOWED"})
		}
		return
	}
	if len(parts) == 3 && parts[2] == "bulk-delete" && r.Method == http.MethodPost {
		var body struct {
			Messages []int64 `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		writeJSON(w, 200, map[string]any{"deleted": body.Messages})
		return
	}
	if len(parts) >= 5 && parts[1] == "messages" && parts[3] == "reactions" {
		if r.Method == http.MethodPut || r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, 200, map[string]any{"users": []any{}, "next": nil})
		return
	}
	if len(parts) == 3 {
		mid, _ := strconv.ParseInt(parts[2], 10, 64)
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPatch:
			writeJSON(w, 200, map[string]any{"id": mid, "channelId": cid})
		default:
			writeJSON(w, 404, map[string]any{"error": "not found", "code": "NOT_FOUND"})
		}
		return
	}
	writeJSON(w, 404, map[string]any{"error": "not found", "code": "NOT_FOUND"})
}

// ---------------------------------------------------------------------------
// Test environment helpers

type testEnv struct {
	t       *testing.T
	b       *Bot
	f       *fakeMooted
	db      *store.Store
	nextMsg int64
	nextInt int64
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	f := newFakeMooted(t)
	cfg := &config.Config{DBPath: filepath.Join(t.TempDir(), "test.db")}
	db, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var logOut io.Writer = io.Discard
	if os.Getenv("YAGPMB_TEST_LOG") != "" {
		logOut = os.Stderr
	}
	logger := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: slog.LevelDebug}))
	api := mooted.NewClient(f.srv.URL+"/api/v1", "test-token", logger)
	b := New(cfg, api, db, logger)
	b.me = &mooted.User{ID: 999, Username: "yagpmb#0001", DisplayName: "YAGPMB", Bot: true}
	return &testEnv{t: t, b: b, f: f, db: db, nextMsg: 1000}
}

func (e *testEnv) event(evType string, data any) {
	e.t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		e.t.Fatalf("marshal event data: %v", err)
	}
	e.b.handleEvent(mooted.Event{Type: evType, Data: raw})
}

func (e *testEnv) sendMessage(channelID, authorID int64, username, content string) int64 {
	e.nextMsg++
	id := e.nextMsg
	e.event("MESSAGE_CREATE", map[string]any{
		"id": id, "channelId": channelID, "communityId": 1, "content": content, "userId": authorID,
		"author":         map[string]any{"id": authorID, "username": username, "displayName": username, "bot": 0},
		"mentions":       []any{},
		"mentionRoleIds": []any{},
	})
	return id
}

func decodeSend(t *testing.T, c recordedCall) mooted.SendMessage {
	t.Helper()
	var msg mooted.SendMessage
	if err := json.Unmarshal([]byte(c.Body), &msg); err != nil {
		t.Fatalf("decode send body: %v (body %s)", err, c.Body)
	}
	return msg
}

func sendText(t *testing.T, c recordedCall) string {
	t.Helper()
	return decodeSend(t, c).Content
}

func embedText(c recordedCall) string {
	var msg mooted.SendMessage
	if err := json.Unmarshal([]byte(c.Body), &msg); err != nil {
		return ""
	}
	var sb strings.Builder
	for _, e := range msg.Embeds {
		sb.WriteString(e.Title + "\n" + e.Description + "\n")
		if e.Author != nil {
			sb.WriteString(e.Author.Name + "\n")
		}
		if e.Footer != nil {
			sb.WriteString(e.Footer.Text + "\n")
		}
		for _, f := range e.Fields {
			sb.WriteString(f.Name + ": " + f.Value + "\n")
		}
	}
	return sb.String()
}

func lastSend(t *testing.T, f *fakeMooted, channelID int64) recordedCall {
	t.Helper()
	calls := f.callsMatching("POST", fmt.Sprintf("/channels/%d/messages", channelID))
	if len(calls) == 0 {
		t.Fatalf("no messages were sent to channel %d", channelID)
	}
	return calls[len(calls)-1]
}

func decodeMap(t *testing.T, c recordedCall) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(c.Body), &m); err != nil {
		t.Fatalf("decode body: %v (body %s)", err, c.Body)
	}
	return m
}

// ---------------------------------------------------------------------------
// Moderation tests

func TestWarnFlowAndPermissions(t *testing.T) {
	e := newTestEnv(t)
	id := e.slash("modlog", 100, map[string]any{"channel": 11}, nil)
	settings, err := e.db.GetSettings(1)
	if err != nil || settings.ModLogChannel != 11 {
		t.Fatalf("mod log channel = %d, err %v (want 11)", settings.ModLogChannel, err)
	}
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "<#11>") {
		t.Errorf("unexpected modlog reply: %q", msg)
	}
	e.f.resetCalls()

	id = e.slash("warn", 100, map[string]any{"user": 2, "reason": "being rude"}, nil)
	warns, err := e.db.ListWarnings(1, 2)
	if err != nil || len(warns) != 1 || warns[0].Reason != "being rude" || warns[0].ModeratorID != 100 {
		t.Fatalf("warnings = %+v, %v", warns, err)
	}
	entries, _ := e.db.ListModLog(1, 2, 10)
	if len(entries) != 1 || entries[0].Action != "warn" {
		t.Fatalf("mod log = %+v", entries)
	}
	// Mod log embed went to channel 11.
	modPosts := e.f.callsMatching("POST", "/channels/11/messages")
	if len(modPosts) != 1 {
		t.Fatalf("mod log posts = %d, want 1", len(modPosts))
	}
	text := embedText(modPosts[0])
	for _, want := range []string{"Warned", "<@2>", "being rude", "Case #1", "moderator (ID 100)"} {
		if !strings.Contains(text, want) {
			t.Errorf("mod log embed missing %q:\n%s", want, text)
		}
	}
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "Warning #1") || !strings.Contains(msg, "being rude") {
		t.Errorf("unexpected warn reply: %q", msg)
	}

	// Warnings list.
	e.f.resetCalls()
	id = e.slash("warnings", 100, map[string]any{"user": 2}, nil)
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "being rude") || !strings.Contains(msg, "1 total") {
		t.Errorf("unexpected warnings list: %q", msg)
	}

	// Regular user: permission denied.
	e.f.resetCalls()
	id = e.slash("warn", 200, map[string]any{"user": 2, "reason": "nope"}, nil)
	if warns, _ := e.db.ListWarnings(1, 2); len(warns) != 1 {
		t.Fatalf("unauthorised warning was saved: %+v", warns)
	}
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "permission") {
		t.Errorf("expected permission error, got %q", msg)
	}
	if posts := e.f.callsMatching("POST", "/channels/11/messages"); len(posts) != 0 {
		t.Errorf("unauthorised warn posted to mod log: %+v", posts)
	}
}

func TestBanTimedUnbanAndUnban(t *testing.T) {
	e := newTestEnv(t)
	e.f.override("GET", "/api/v1/communities/1/bans/2", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"userId": 2, "user": map[string]any{"id": 2, "username": "sam", "displayName": "Sam"}, "reason": "spam raid"})
	})

	banID := e.slash("ban", 100, map[string]any{"user": 2, "duration": "2h", "reason": "spam raid", "delete_days": 1}, nil)
	put := e.f.callsMatching("PUT", "/communities/1/bans/2")
	if len(put) != 1 {
		t.Fatalf("ban PUT calls = %d, want 1", len(put))
	}
	body := decodeMap(t, put[0])
	if body["reason"] != "spam raid" {
		t.Errorf("ban reason = %v, want %q", body["reason"], "spam raid")
	}
	if body["deleteMessageSeconds"] != float64(86400) {
		t.Errorf("deleteMessageSeconds = %v, want 86400", body["deleteMessageSeconds"])
	}
	if msg := interactionResponse(t, e.f, banID).Content; !strings.Contains(msg, "Banned") || !strings.Contains(msg, "2h") {
		t.Errorf("unexpected ban reply: %q", msg)
	}

	entries, _ := e.db.ListModLog(1, 2, 10)
	if len(entries) != 1 || entries[0].Action != "ban" || entries[0].DurationSeconds != 7200 || entries[0].ExpiresAt == 0 {
		t.Fatalf("ban mod log = %+v", entries)
	}
	due, _ := e.db.DueTimedBans(time.Now().Add(3 * time.Hour).Unix())
	if len(due) != 1 || due[0].UserID != 2 || due[0].Reason != "spam raid" {
		t.Fatalf("timed bans = %+v", due)
	}

	// Force the timed ban to be due, then run the scheduler step.
	_ = e.db.DeleteTimedBansForUser(1, 2)
	if err := e.db.AddTimedBan(&store.TimedBan{CommunityID: 1, UserID: 2, UserName: "Sam", Reason: "spam raid", ExpiresAt: time.Now().Add(-time.Second).Unix(), CreatedAt: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	e.f.resetCalls()
	e.b.processDueBans()
	unbans := e.f.callsMatching("DELETE", "/communities/1/bans/2")
	if len(unbans) != 1 {
		t.Fatalf("timed unban DELETE calls = %d, want 1", len(unbans))
	}
	if due, _ := e.db.DueTimedBans(time.Now().Unix()); len(due) != 0 {
		t.Fatalf("timed ban was not removed: %+v", due)
	}
	entries, _ = e.db.ListModLog(1, 2, 10)
	if len(entries) < 2 || entries[0].Action != "unban" || entries[0].ModeratorName != "Timed ban expiry" {
		t.Fatalf("after timed unban, mod log = %+v", entries)
	}

	// Unban command.
	e.f.resetCalls()
	e.slash("unban", 100, map[string]any{"user": 2, "reason": "sorry"}, nil)
	if del := e.f.callsMatching("DELETE", "/communities/1/bans/2"); len(del) != 1 {
		t.Fatalf("unban DELETE calls = %d, want 1", len(del))
	}
	entries, _ = e.db.ListModLog(1, 2, 10)
	if entries[0].Action != "unban" || entries[0].ModeratorID != 100 || entries[0].Reason != "sorry" {
		t.Fatalf("latest mod log = %+v", entries[0])
	}
}

func TestMuteUnmuteKick(t *testing.T) {
	e := newTestEnv(t)

	// Mute with a duration.
	before := time.Now()
	muteID := e.slash("mute", 100, map[string]any{"user": 2, "duration": "15m", "reason": "spamming"}, nil)
	patches := e.f.callsMatching("PATCH", "/communities/1/members/2")
	if len(patches) != 1 {
		t.Fatalf("mute PATCH calls = %d, want 1", len(patches))
	}
	body := decodeMap(t, patches[0])
	untilStr, _ := body["timeoutUntil"].(string)
	until, err := time.Parse("2006-01-02T15:04:05.000Z", untilStr)
	if err != nil {
		t.Fatalf("timeoutUntil %q: %v", untilStr, err)
	}
	if d := until.Sub(before); d < 14*time.Minute || d > 16*time.Minute {
		t.Errorf("timeout is %v from now, want about 15m", d)
	}
	if body["reason"] != "spamming" {
		t.Errorf("mute reason = %v", body["reason"])
	}
	if msg := interactionResponse(t, e.f, muteID).Content; !strings.Contains(msg, "Muted") || !strings.Contains(msg, "15m") {
		t.Errorf("unexpected mute reply: %q", msg)
	}

	// Too long a mute is refused.
	e.f.resetCalls()
	id := e.slash("mute", 100, map[string]any{"user": 2, "duration": "30d", "reason": "too long"}, nil)
	if patches := e.f.callsMatching("PATCH", "/communities/1/members/2"); len(patches) != 0 {
		t.Fatalf("30d mute should not call PATCH: %+v", patches)
	}
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "28 days") {
		t.Errorf("expected 28 day limit reply, got %q", msg)
	}

	// Unmute clears the timeout (nil timeoutUntil).
	e.f.resetCalls()
	e.slash("unmute", 100, map[string]any{"user": 2, "reason": "calm down"}, nil)
	patches = e.f.callsMatching("PATCH", "/communities/1/members/2")
	if len(patches) != 1 {
		t.Fatalf("unmute PATCH calls = %d, want 1", len(patches))
	}
	body = decodeMap(t, patches[0])
	if v, ok := body["timeoutUntil"]; !ok || v != nil {
		t.Errorf("unmute timeoutUntil = %v (present %v), want null", v, ok)
	}
	entries, _ := e.db.ListModLog(1, 2, 10)
	if len(entries) < 2 || entries[0].Action != "unmute" || entries[1].Action != "mute" {
		t.Fatalf("mute/unmute mod log = %+v", entries)
	}

	// Kick.
	e.f.resetCalls()
	e.slash("kick", 100, map[string]any{"user": 2, "reason": "bye"}, nil)
	kicks := e.f.callsMatching("DELETE", "/communities/1/members/2")
	if len(kicks) != 1 {
		t.Fatalf("kick DELETE calls = %d, want 1", len(kicks))
	}
	if body := decodeMap(t, kicks[0]); body["reason"] != "bye" {
		t.Errorf("kick reason = %v", body["reason"])
	}
	entries, _ = e.db.ListModLog(1, 2, 10)
	if entries[0].Action != "kick" || entries[0].Reason != "bye" {
		t.Fatalf("kick mod log = %+v", entries[0])
	}
}

func TestClean(t *testing.T) {
	e := newTestEnv(t)
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(d).Format("2006-01-02T15:04:05.000Z") }
	messages := []map[string]any{
		{"id": 105, "channelId": 10, "content": "spam three", "createdAt": ts(-1 * time.Minute), "author": map[string]any{"id": 2, "username": "sam", "bot": 0}},
		{"id": 104, "channelId": 10, "content": "pinned spam", "pinned": true, "createdAt": ts(-2 * time.Minute), "author": map[string]any{"id": 2, "username": "sam", "bot": 0}},
		{"id": 103, "channelId": 10, "content": "spam by mod", "createdAt": ts(-3 * time.Minute), "author": map[string]any{"id": 100, "username": "mod", "bot": 0}},
		{"id": 102, "channelId": 10, "content": "normal message", "createdAt": ts(-4 * time.Minute), "author": map[string]any{"id": 2, "username": "sam", "bot": 0}},
		{"id": 101, "channelId": 10, "content": "SPAM one", "createdAt": ts(-5 * time.Minute), "author": map[string]any{"id": 2, "username": "sam", "bot": 0}},
		{"id": 100, "channelId": 10, "content": "old spam", "createdAt": ts(-20 * 24 * time.Hour), "author": map[string]any{"id": 2, "username": "sam", "bot": 0}},
	}
	e.f.override("GET", "/api/v1/channels/10/messages", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"messages": messages})
	})

	id := e.slash("clean", 100, map[string]any{"count": 2, "user": 2, "regex": "spam", "ignore_case": true, "keep_pinned": true}, nil)
	bulk := e.f.callsMatching("POST", "/channels/10/messages/bulk-delete")
	if len(bulk) != 1 {
		t.Fatalf("bulk-delete calls = %d, want 1", len(bulk))
	}
	var body struct {
		Messages []int64 `json:"messages"`
		Reason   string  `json:"reason"`
	}
	if err := json.Unmarshal([]byte(bulk[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Messages) != 2 || body.Messages[0] != 105 || body.Messages[1] != 101 {
		t.Fatalf("bulk deleted %v, want [105 101]", body.Messages)
	}
	if singles := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(singles) != 0 {
		t.Errorf("unexpected single deletes: %+v", singles)
	}
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "Deleted 2 messages") {
		t.Errorf("unexpected clean reply: %q", msg)
	}
	if logEntries, _ := e.db.ListModLog(1, 0, 10); len(logEntries) != 0 {
		t.Errorf("clean should not add mod log entries: %+v", logEntries)
	}
}

// ---------------------------------------------------------------------------
// Automod tests

func TestAutomodWordRule(t *testing.T) {
	e := newTestEnv(t)
	id := e.slash("automod", 100, map[string]any{"name": "badwords", "type": "words", "settings": "words=badword threshold=2 window=1h action=mute duration=5m"}, subExtra("add", "automod", "add"))
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "Added automod rule `badwords`") {
		t.Fatalf("unexpected automod add reply: %q", msg)
	}
	rule, err := e.db.GetAutomodRuleByName(1, "badwords")
	if err != nil {
		t.Fatalf("rule not saved: %v", err)
	}
	if rule.TriggerType != "words" || rule.Threshold != 2 || rule.WindowSeconds != 3600 || rule.Action != "mute" || rule.DurationSeconds != 300 || !rule.DeleteMessage {
		t.Fatalf("rule = %+v", rule)
	}

	// First violation: message deleted, no punishment yet.
	e.f.resetCalls()
	m1 := e.sendMessage(10, 2, "sam", "this has badword in it")
	if d := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", m1)); len(d) != 1 {
		t.Fatalf("first violation delete calls = %d, want 1", len(d))
	}
	if p := e.f.callsMatching("PATCH", "/communities/1/members/2"); len(p) != 0 {
		t.Fatalf("first violation must not mute: %+v", p)
	}
	if n, _ := e.db.CountAutomodViolations(1, rule.ID, 2, 0); n != 1 {
		t.Fatalf("violations = %d, want 1", n)
	}

	// Second violation inside the window: message deleted and member muted.
	e.f.resetCalls()
	m2 := e.sendMessage(10, 2, "sam", "badword again")
	if d := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", m2)); len(d) != 1 {
		t.Fatalf("second violation delete calls = %d, want 1", len(d))
	}
	patches := e.f.callsMatching("PATCH", "/communities/1/members/2")
	if len(patches) != 1 {
		t.Fatalf("second violation mute PATCH calls = %d, want 1", len(patches))
	}
	body := decodeMap(t, patches[0])
	if body["reason"] != "Automod: badwords" {
		t.Errorf("automod mute reason = %v", body["reason"])
	}
	untilStr, _ := body["timeoutUntil"].(string)
	until, err := time.Parse("2006-01-02T15:04:05.000Z", untilStr)
	if err != nil {
		t.Fatalf("timeoutUntil %q: %v", untilStr, err)
	}
	if d := time.Until(until); d < 4*time.Minute || d > 6*time.Minute {
		t.Errorf("automod mute lasts %v, want about 5m", d)
	}
	if n, _ := e.db.CountAutomodViolations(1, rule.ID, 2, 0); n != 0 {
		t.Errorf("violations after punishment = %d, want 0", n)
	}
	entries, _ := e.db.ListModLog(1, 2, 5)
	if len(entries) != 1 || entries[0].Action != "mute" || entries[0].ModeratorName != "Automoderator (badwords)" || entries[0].DurationSeconds != 300 {
		t.Fatalf("automod mod log = %+v", entries)
	}

	// Clean message: not deleted, and no bot reply was sent for any automod message.
	e.f.resetCalls()
	m3 := e.sendMessage(10, 2, "sam", "all good here")
	if d := e.f.callsMatching("DELETE", fmt.Sprintf("/messages/%d", m3)); len(d) != 0 {
		t.Errorf("clean message was deleted")
	}
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Errorf("automod sent unexpected replies: %+v", posts)
	}

	// Rule management and permissions.
	id = e.slash("automod", 200, nil, subExtra("list", "automod", "list"))
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "permission") {
		t.Errorf("expected permission error, got %q", msg)
	}
	e.slash("automod", 100, map[string]any{"name": "badwords"}, subExtra("disable", "automod", "disable"))
	if r, _ := e.db.GetAutomodRuleByName(1, "badwords"); r == nil || r.Enabled {
		t.Fatalf("rule should be disabled: %+v", r)
	}
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "badword while disabled")
	if d := e.f.callsMatching("DELETE", "/channels/10/messages/"); len(d) != 0 {
		t.Errorf("disabled rule still deleted a message")
	}
}

func TestAutomodSpamRule(t *testing.T) {
	e := newTestEnv(t)
	e.slash("automod", 100, map[string]any{"name": "spammer", "type": "spam", "settings": "count=3 seconds=60 threshold=1 action=kick"}, subExtra("add", "automod", "add"))
	rule, err := e.db.GetAutomodRuleByName(1, "spammer")
	if err != nil {
		t.Fatalf("rule not saved: %v", err)
	}
	if rule.TriggerType != "spam" || rule.Action != "kick" || rule.DurationSeconds != 0 || rule.Threshold != 1 || rule.WindowSeconds != 600 {
		t.Fatalf("rule = %+v", rule)
	}
	// The words type needs a words list.
	id := e.slash("automod", 100, map[string]any{"name": "bad1", "type": "words"}, subExtra("add", "automod", "add"))
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "needs a list") {
		t.Errorf("expected words list error, got %q", msg)
	}

	e.f.resetCalls()
	var ids []int64
	for i := 0; i < 3; i++ {
		ids = append(ids, e.sendMessage(10, 200, "reg", "buy my stuff now"))
	}
	// Only the third identical message reaches count=3 and triggers the rule.
	for i, id := range ids {
		want := 0
		if i == 2 {
			want = 1
		}
		if d := e.f.callsMatching("DELETE", fmt.Sprintf("/channels/10/messages/%d", id)); len(d) != want {
			t.Errorf("message %d delete calls = %d, want %d", id, len(d), want)
		}
	}
	kicks := e.f.callsMatching("DELETE", "/communities/1/members/200")
	if len(kicks) != 1 {
		t.Fatalf("spam kick calls = %d, want 1", len(kicks))
	}
	if body := decodeMap(t, kicks[0]); body["reason"] != "Automod: spammer" {
		t.Errorf("spam kick reason = %v", body["reason"])
	}
	entries, _ := e.db.ListModLog(1, 200, 5)
	if len(entries) != 1 || entries[0].Action != "kick" || entries[0].ModeratorName != "Automoderator (spammer)" {
		t.Fatalf("spam mod log = %+v", entries)
	}
}

// ---------------------------------------------------------------------------
// Logging, autoroles and custom commands

func TestAutoroleJoinNameChangeAndLeaveLogs(t *testing.T) {
	e := newTestEnv(t)
	e.slash("logs", 100, map[string]any{"type": "join", "channel": 12}, nil)
	e.slash("logs", 100, map[string]any{"type": "leave", "channel": 12}, nil)
	e.slash("logs", 100, map[string]any{"type": "names", "channel": 12}, nil)
	e.slash("autorole", 100, map[string]any{"role": 7}, subExtra("add", "autorole", "add"))
	settings, _ := e.db.GetSettings(1)
	if settings.LogJoinChannel != 12 || settings.LogLeaveChannel != 12 || settings.LogNamesChannel != 12 {
		t.Fatalf("log settings = %+v", settings)
	}
	autos, _ := e.db.ListAutoroles(1)
	if len(autos) != 1 || autos[0] != 7 {
		t.Fatalf("autoroles = %v, want [7]", autos)
	}

	// @everyone must be refused as an autorole.
	id := e.slash("autorole", 100, map[string]any{"role": 1}, subExtra("add", "autorole", "add"))
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "@everyone") {
		t.Errorf("expected @everyone refusal, got %q", msg)
	}
	if autos, _ := e.db.ListAutoroles(1); len(autos) != 1 {
		t.Fatalf("@everyone was added as an autorole: %v", autos)
	}

	// Join: role is given and the join log embed is posted.
	e.f.resetCalls()
	e.event("MEMBER_ADD", map[string]any{"communityId": 1, "userId": 2, "roleIds": []int64{}})
	rolePuts := e.f.callsMatching("PUT", "/communities/1/members/2/roles/7")
	if len(rolePuts) != 1 {
		t.Fatalf("autorole PUT calls = %d, want 1", len(rolePuts))
	}
	joinPosts := e.f.callsMatching("POST", "/channels/12/messages")
	if len(joinPosts) != 1 {
		t.Fatalf("join log posts = %d, want 1", len(joinPosts))
	}
	joinText := embedText(joinPosts[0])
	for _, want := range []string{"Member Joined", "sam", "<@2>", "Nickname: Sam"} {
		if !strings.Contains(joinText, want) {
			t.Errorf("join embed missing %q:\n%s", want, joinText)
		}
	}

	// Nickname change: logged with before and after.
	e.f.resetCalls()
	e.event("MEMBER_UPDATE", map[string]any{"communityId": 1, "userId": 2, "roleIds": []int64{7}, "nickname": "Sammy"})
	namePosts := e.f.callsMatching("POST", "/channels/12/messages")
	if len(namePosts) != 1 {
		t.Fatalf("name change log posts = %d, want 1", len(namePosts))
	}
	nameText := embedText(namePosts[0])
	for _, want := range []string{"Name Changed", "nickname", "Before: Sam", "After: Sammy"} {
		if !strings.Contains(nameText, want) {
			t.Errorf("name change embed missing %q:\n%s", want, nameText)
		}
	}

	// Same nickname again: no log.
	e.f.resetCalls()
	e.event("MEMBER_UPDATE", map[string]any{"communityId": 1, "userId": 2, "roleIds": []int64{7}, "nickname": "Sammy"})
	if posts := e.f.callsMatching("POST", "/channels/12/messages"); len(posts) != 0 {
		t.Errorf("unchanged nickname posted a log: %+v", posts)
	}

	// Leave.
	e.f.resetCalls()
	e.event("MEMBER_REMOVE", map[string]any{"communityId": 1, "userId": 2, "reason": "leave", "roleIds": []int64{7}})
	leavePosts := e.f.callsMatching("POST", "/channels/12/messages")
	if len(leavePosts) != 1 || !strings.Contains(embedText(leavePosts[0]), "Member Left") {
		t.Fatalf("leave log posts = %+v", leavePosts)
	}

	// Unset a log channel.
	e.f.resetCalls()
	e.slash("logs", 100, map[string]any{"type": "join", "off": true}, nil)
	if settings, _ := e.db.GetSettings(1); settings.LogJoinChannel != 0 || settings.LogNamesChannel != 12 {
		t.Fatalf("log settings after off = %+v", settings)
	}
}

func TestMessageLogsAndCustomCommand(t *testing.T) {
	e := newTestEnv(t)
	e.slash("logs", 100, map[string]any{"type": "messages", "channel": 12}, nil)
	id := e.slash("cc", 100, map[string]any{
		"type": "startswith", "trigger": "hello",
		"response": `Hi {{.User.Mention}} from {{.Channel.Name}} on {{.Server.Name}}! args={{join "," .CmdArgs}}`,
	}, subExtra("add", "cc", "add"))
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "Added custom command `#1`") {
		t.Fatalf("unexpected cc add reply: %q", msg)
	}
	cmds, _ := e.db.ListCustomCommands(1)
	if len(cmds) != 1 || cmds[0].TriggerType != "startswith" || cmds[0].TriggerText != "hello" || !cmds[0].Enabled || cmds[0].CaseSensitive {
		t.Fatalf("stored custom command = %+v", cmds)
	}

	// Trigger the custom command as a regular user.
	e.f.resetCalls()
	msgID := e.sendMessage(10, 2, "sam", "hello there world")
	replies := e.f.callsMatching("POST", "/channels/10/messages")
	if len(replies) != 1 {
		t.Fatalf("custom command replies = %d, want 1", len(replies))
	}
	want := "Hi <@2> from general on Test Community! args=there,world"
	if got := sendText(t, replies[0]); got != want {
		t.Errorf("custom command reply = %q, want %q", got, want)
	}

	// Edit the message: edit log embed.
	e.f.resetCalls()
	e.event("MESSAGE_UPDATE", map[string]any{
		"id": msgID, "channelId": 10, "communityId": 1,
		"content": "hello there world edited", "previousContent": "hello there world",
		"userId": 2, "author": map[string]any{"id": 2, "username": "sam", "displayName": "sam", "bot": 0},
	})
	editPosts := e.f.callsMatching("POST", "/channels/12/messages")
	if len(editPosts) != 1 {
		t.Fatalf("edit log posts = %d, want 1", len(editPosts))
	}
	editText := embedText(editPosts[0])
	for _, want := range []string{"Message Edited", "Before: hello there world", "After: hello there world edited", fmt.Sprintf("Message ID: %d", msgID)} {
		if !strings.Contains(editText, want) {
			t.Errorf("edit embed missing %q:\n%s", want, editText)
		}
	}

	// Delete the message: delete log embed uses the event content.
	e.f.resetCalls()
	e.event("MESSAGE_DELETE", map[string]any{
		"id": msgID, "channelId": 10, "communityId": 1,
		"content": "hello there world edited",
		"author":  map[string]any{"id": 2, "username": "sam", "displayName": "sam", "bot": 0},
	})
	delPosts := e.f.callsMatching("POST", "/channels/12/messages")
	if len(delPosts) != 1 {
		t.Fatalf("delete log posts = %d, want 1", len(delPosts))
	}
	delText := embedText(delPosts[0])
	for _, want := range []string{"Message Deleted", "Content: hello there world edited", "<#10>"} {
		if !strings.Contains(delText, want) {
			t.Errorf("delete embed missing %q:\n%s", want, delText)
		}
	}

	// A message from a bot must not trigger the custom command.
	e.f.resetCalls()
	e.event("MESSAGE_CREATE", map[string]any{
		"id": 3001, "channelId": 10, "communityId": 1, "content": "hello bot", "userId": 888,
		"author": map[string]any{"id": 888, "username": "otherbot", "displayName": "OtherBot", "bot": 1},
	})
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Errorf("bot message triggered a custom command: %+v", posts)
	}

	// Regex custom command with case-sensitive flag, then removal.
	id = e.slash("cc", 100, map[string]any{"type": "regex_cs", "trigger": `^ping\d+$`, "response": "pong {{.User.Username}}"}, subExtra("add", "cc", "add"))
	if msg := interactionResponse(t, e.f, id).Content; !strings.Contains(msg, "Added custom command `#2`") {
		t.Fatalf("unexpected regex cc add reply: %q", msg)
	}
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "ping42")
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 1 || sendText(t, posts[0]) != "pong sam" {
		t.Fatalf("regex custom command reply = %+v", posts)
	}
	e.f.resetCalls()
	e.sendMessage(10, 2, "sam", "PING42")
	if posts := e.f.callsMatching("POST", "/channels/10/messages"); len(posts) != 0 {
		t.Errorf("case-sensitive regex matched wrong case: %+v", posts)
	}

	e.slash("cc", 100, map[string]any{"id": 1}, subExtra("remove", "cc", "remove"))
	if cmds, _ := e.db.ListCustomCommands(1); len(cmds) != 1 || cmds[0].ID != 2 {
		t.Fatalf("custom commands after remove = %+v", cmds)
	}
}

func TestRunPollsGatewayAndStopsOnCancel(t *testing.T) {
	e := newTestEnv(t)
	if err := e.db.AddCustomCommand(&store.CustomCommand{CommunityID: 1, TriggerType: "startswith", TriggerText: "hi", Response: "hello from custom", Enabled: true, CreatedAt: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}

	e.f.override("GET", "/api/v1/gateway", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"transport": "http", "cursor": 500, "pollTimeout": 25, "bot": map[string]any{"userId": 999, "messageContent": true, "membersIntent": true}})
	})
	var once sync.Once
	secondPoll := make(chan struct{})
	e.f.override("GET", "/api/v1/gateway/events", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("after") {
		case "500":
			writeJSON(w, 200, map[string]any{
				"events": []any{
					map[string]any{"id": 7001, "type": "MESSAGE_CREATE", "data": map[string]any{
						"id": 7001, "channelId": 10, "communityId": 1, "content": "hi there", "userId": 2,
						"author": map[string]any{"id": 2, "username": "sam", "displayName": "sam", "bot": 0},
					}},
					map[string]any{"id": 7002, "type": "INTERACTION_CREATE", "data": map[string]any{
						"id": "int_run_1", "type": "APPLICATION_COMMAND", "communityId": 1, "channelId": 10, "userId": 2,
						"user": map[string]any{"id": 2, "username": "sam", "displayName": "sam", "bot": 0},
						"name": "help", "options": map[string]any{},
					}},
				},
				"cursor": 501,
			})
		default:
			once.Do(func() { close(secondPoll) })
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
			writeJSON(w, 200, map[string]any{"events": []any{}, "cursor": 501})
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.b.Run(ctx) }()

	deadline := time.Now().Add(3 * time.Second)
	for {
		posts := e.f.callsMatching("POST", "/channels/10/messages")
		if len(posts) == 1 {
			if got := sendText(t, posts[0]); got != "hello from custom" {
				t.Errorf("polled custom command reply = %q, want %q", got, "hello from custom")
			}
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("timed out waiting for the polled event to be handled")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-secondPoll:
	case <-time.After(2 * time.Second):
		t.Error("second poll with cursor 501 did not start")
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not stop after context cancel")
	}
	if v, ok, _ := e.db.GetMeta(metaCursor); !ok || v != "501" {
		t.Errorf("saved cursor = %q (ok=%v), want 501", v, ok)
	}

	// Startup registered the slash commands, and the polled INTERACTION_CREATE was answered.
	regs := e.f.callsMatching("PUT", "/applications/@me/commands")
	if len(regs) != 1 {
		t.Fatalf("slash command registrations = %d, want 1", len(regs))
	}
	var regBody struct {
		Commands []mooted.ApplicationCommand `json:"commands"`
	}
	if err := json.Unmarshal([]byte(regs[0].Body), &regBody); err != nil {
		t.Fatalf("decode command registration: %v", err)
	}
	if len(regBody.Commands) != len(slashCommands()) {
		t.Errorf("registered %d commands, want %d", len(regBody.Commands), len(slashCommands()))
	}
	foundBan := false
	for _, c := range regBody.Commands {
		if c.Name == "ban" {
			foundBan = true
			if c.Permission != "banMembers" || len(c.Options) == 0 || c.Options[0].Type != "user" || !c.Options[0].Required {
				t.Errorf("unexpected /ban definition: %+v", c)
			}
		}
	}
	if !foundBan {
		t.Error("registered commands do not include /ban")
	}
	resps := e.f.callsMatching("POST", "/interactions/int_run_1/response")
	if len(resps) != 1 {
		t.Fatalf("gateway interaction responses = %d, want 1", len(resps))
	}
	if got := decodeMap(t, resps[0])["content"]; got == nil || !strings.Contains(fmt.Sprint(got), "YAGPMB slash commands") {
		t.Errorf("unexpected /help response: %v", got)
	}
}

func TestEditAndDeleteLogsWithoutCache(t *testing.T) {
	e := newTestEnv(t)
	e.slash("logs", 100, map[string]any{"type": "messages", "channel": 12}, nil)
	e.f.resetCalls()
	// No cached message and no previousContent: the event's own fields must be used.
	e.event("MESSAGE_UPDATE", map[string]any{
		"id": 4001, "channelId": 10, "communityId": 1, "content": "new text",
		"userId": 2, "author": map[string]any{"id": 2, "username": "sam", "bot": 0},
	})
	posts := e.f.callsMatching("POST", "/channels/12/messages")
	if len(posts) != 1 || !strings.Contains(embedText(posts[0]), "After: new text") {
		t.Fatalf("edit log post = %+v", posts)
	}
	e.f.resetCalls()
	e.event("MESSAGE_DELETE", map[string]any{"id": 4002, "channelId": 10, "communityId": 1, "content": "gone text", "userId": 2})
	posts = e.f.callsMatching("POST", "/channels/12/messages")
	if len(posts) != 1 || !strings.Contains(embedText(posts[0]), "Content: gone text") {
		t.Fatalf("delete log post = %+v", posts)
	}
}
