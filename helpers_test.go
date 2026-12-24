package telegram_test

import (
	"context"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	telegram "github.com/orhan17/laravel-telegram-go"
)

// botToken is the token the tests configure. It must never show up in a URL
// that the HTTP client logs, traces or reports.
const botToken = "123456789:AAH-test_token_secret"

// User is the notifiable the tests send to.
type User struct {
	Name   string
	ChatID string
}

func (u *User) TelegramChatID() string { return u.ChatID }

// Note is a notification with one Telegram message.
type Note struct {
	Message telegram.Message
}

func (n Note) Messages(context.Context, *User) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.Message}}, nil
}

func newApp(t testing.TB, configure ...func(cfg *telegram.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{telegram.New(configure...)},
	}, laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN": botToken,
		"QUEUE_CONNECTION":   "sync",
	}))
}

// sent is the Bot API's answer to a sent message.
func sent(id int64) httpclienttest.Answer {
	return httpclienttest.JSON(map[string]any{
		"ok":     true,
		"result": map[string]any{"message_id": id, "chat": map[string]any{"id": 42, "type": "private"}},
	})
}

func failed(code int, description string, parameters map[string]any) httpclienttest.Answer {
	body := map[string]any{"ok": false, "error_code": code, "description": description}
	if parameters != nil {
		body["parameters"] = parameters
	}

	return httpclienttest.JSON(body).WithStatus(code)
}

// fakeBot answers every Bot API request with a sent message.
func fakeBot(client *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(client).Respond("api.telegram.org/*", sent(1))
}

func method(req *httpclienttest.Request) string {
	return req.URL[len("https://api.telegram.org/bot/"):]
}
