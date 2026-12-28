package mooted

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestParseAPIError(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", "7")
	body := []byte(`{"error":"Too many events","code":"GATEWAY_REPLAY_LIMIT","cursor":1500}`)
	e := parseAPIError(429, h, body)
	if e.Status != 429 || e.Code != "GATEWAY_REPLAY_LIMIT" || e.Message != "Too many events" {
		t.Fatalf("unexpected error: %+v", e)
	}
	if e.Cursor == nil || *e.Cursor != 1500 {
		t.Fatalf("cursor = %v", e.Cursor)
	}
	if e.RetryAfter != 7*time.Second {
		t.Fatalf("RetryAfter = %v, want 7s", e.RetryAfter)
	}
	if e.IsNotFound() {
		t.Fatal("429 must not be not-found")
	}

	e2 := parseAPIError(404, nil, []byte(`{"error":"User is not banned.","code":"NOT_FOUND"}`))
	if !e2.IsNotFound() || e2.UserMessage() != "User is not banned." {
		t.Fatalf("unexpected 404 error: %+v", e2)
	}
}

func TestPollEventsAndErrors(t *testing.T) {
	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bot secret" {
			t.Errorf("missing auth header: %q", r.Header.Get("Authorization"))
		}
		switch mode {
		case "ok":
			if r.URL.Path != "/api/v1/gateway/events" || r.URL.Query().Get("after") != "41" {
				t.Errorf("unexpected poll URL: %s", r.URL.RequestURI())
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"events":[{"id":42,"type":"MESSAGE_CREATE","data":{"id":5}}],"cursor":42}`))
		case "replay":
			w.WriteHeader(429)
			w.Header().Set("Retry-After", "0")
			_, _ = w.Write([]byte(`{"error":"replay limit","code":"GATEWAY_REPLAY_LIMIT","cursor":900}`))
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/api/v1", "secret", quietLogger())
	mode = "ok"
	resp, err := c.PollEvents(context.Background(), 41)
	if err != nil {
		t.Fatalf("PollEvents: %v", err)
	}
	if resp.Cursor != 42 || len(resp.Events) != 1 || resp.Events[0].Type != "MESSAGE_CREATE" || resp.Events[0].ID != 42 {
		t.Fatalf("unexpected response: %+v", resp)
	}

	mode = "replay"
	_, err = c.PollEvents(context.Background(), 41)
	var ae *APIError
	if !errors.As(err, &ae) {
		t.Fatalf("expected APIError, got %v", err)
	}
	if ae.Code != "GATEWAY_REPLAY_LIMIT" || ae.Cursor == nil || *ae.Cursor != 900 {
		t.Fatalf("unexpected replay error: %+v", ae)
	}
}

func TestRESTPathsAndQuery(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.RequestURI())
		if r.Method == http.MethodDelete && r.URL.Path == "/api/v1/channels/10/messages/20" {
			w.WriteHeader(204)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/api/v1/", "secret", quietLogger())
	if _, err := c.GetMessages(10, 500, 77); err != nil {
		t.Fatalf("GetMessages: %v", err)
	}
	if err := c.DeleteMessage(10, 20); err != nil {
		t.Fatalf("DeleteMessage: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("calls = %v", got)
	}
	if got[0] != "GET /api/v1/channels/10/messages?limit=100&before=77" {
		t.Errorf("GetMessages call = %q", got[0])
	}
	if got[1] != "DELETE /api/v1/channels/10/messages/20" {
		t.Errorf("DeleteMessage call = %q", got[1])
	}
}

func TestSlashCommandAndInteractionPaths(t *testing.T) {
	var got, bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.RequestURI())
		bodies = append(bodies, string(body))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/applications/@me/commands":
			_, _ = w.Write([]byte(`{"commands":[]}`))
		case r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":1}`))
		default:
			w.WriteHeader(204)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/api/v1", "secret", quietLogger())
	if err := c.ReplaceCommands([]ApplicationCommand{{Name: "help", Description: "List commands", Contexts: []int{0}}}); err != nil {
		t.Fatalf("ReplaceCommands: %v", err)
	}
	if err := c.RespondInteraction("int_1", InteractionResponse{Content: "hi", AllowedMentions: NoMentions()}); err != nil {
		t.Fatalf("RespondInteraction: %v", err)
	}
	if err := c.DeleteInteractionResponse("int_1"); err != nil {
		t.Fatalf("DeleteInteractionResponse: %v", err)
	}
	want := []string{
		"PUT /api/v1/applications/@me/commands",
		"POST /api/v1/interactions/int_1/response",
		"DELETE /api/v1/interactions/int_1/response",
	}
	if len(got) != len(want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("call %d = %q, want %q", i, got[i], want[i])
		}
	}
	if bodies[0] != `{"commands":[{"name":"help","description":"List commands","contexts":[0]}]}` {
		t.Errorf("ReplaceCommands body = %s", bodies[0])
	}
	for _, part := range []string{`"type":"reply"`, `"content":"hi"`, `"allowed_mentions":{"parse":[]}`} {
		if !strings.Contains(bodies[1], part) {
			t.Errorf("RespondInteraction body missing %s: %s", part, bodies[1])
		}
	}
}

func TestFlexTypes(t *testing.T) {
	var u User
	if err := json.Unmarshal([]byte(`{"id":5,"username":"sam#1","displayName":"Sam","bot":0,"publicId":104857600005}`), &u); err != nil {
		t.Fatalf("unmarshal user: %v", err)
	}
	if u.IsBot() || u.Name() != "Sam" || u.PublicID != "104857600005" || u.Mention() != "<@5>" {
		t.Fatalf("unexpected user: %+v", u)
	}
	var m Member
	if err := json.Unmarshal([]byte(`{"id":6,"username":"bot#1","bot":1,"owner":false,"permissions":["administrator"]}`), &m); err != nil {
		t.Fatalf("unmarshal member: %v", err)
	}
	if !m.IsBot() || !m.HasPermission("anything") {
		t.Fatalf("unexpected member: %+v", m)
	}
}
