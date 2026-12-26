package tgbot_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"flatmatch/api/internal/tgbot"
	"flatmatch/api/internal/tgbot/tgfake"
)

func TestPollHandsOverUpdatesAndStops(t *testing.T) {
	telegram := tgfake.New()
	server := httptest.NewServer(telegram)
	defer server.Close()
	telegram.Push(tgbot.Update{Message: &tgbot.Message{Chat: tgbot.Chat{ID: 7, Type: "private"}}})

	ctx, cancel := context.WithCancel(t.Context())
	var got int64
	err := tgbot.NewClient(server.URL, "t").Poll(ctx, slog.New(slog.DiscardHandler), func(_ context.Context, u tgbot.Update) {
		got = u.Message.Chat.ID
		cancel()
	})
	if err != nil || got != 7 {
		t.Errorf("Poll = %v, chat %d", err, got)
	}
}

func TestErrorsDoNotLeakTheToken(t *testing.T) {
	err := tgbot.NewClient("http://127.0.0.1:1", "secret-token").Send(t.Context(), tgbot.Outgoing{ChatID: 1, HTML: "x"})
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("Send = %v", err)
	}
}

func TestKindsOfFailure(t *testing.T) {
	for _, c := range []struct {
		err                   error
		unreachable, hopeless bool
	}{
		{&tgbot.APIError{Code: 403, Description: "Forbidden: bot was blocked by the user"}, true, true},
		{&tgbot.APIError{Code: 400, Description: "Bad Request: chat not found"}, true, true},
		{&tgbot.APIError{Code: 400, Description: "Bad Request: can't parse entities"}, false, true},
		{&tgbot.APIError{Code: 429, Description: "Too Many Requests"}, false, false},
		{&tgbot.APIError{Code: 502, Description: "Bad Gateway"}, false, false},
		{errors.New("connection reset"), false, false},
	} {
		if tgbot.Unreachable(c.err) != c.unreachable || tgbot.Hopeless(c.err) != c.hopeless {
			t.Errorf("%v: unreachable %v, hopeless %v", c.err, tgbot.Unreachable(c.err), tgbot.Hopeless(c.err))
		}
	}
}
