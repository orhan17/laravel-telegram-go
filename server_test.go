package telegram_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
	"go.laravel.com/laraveltest"

	telegram "github.com/orhan17/laravel-telegram-go"
)

// TestTheTokenStaysOutOfErrorsAndHooks sends to a real server with an
// application client that turns failed responses into errors and records
// every response, as an application may configure it.
func TestTheTokenStaysOutOfErrorsAndHooks(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`))
	}))
	defer server.Close()

	var (
		mu   sync.Mutex
		seen []string
	)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{telegram.New()},
		HTTP: func(c *httpclient.Client) *httpclient.Client {
			return c.EnsureSuccessful().AfterResponse(func(res *httpclient.Response) {
				mu.Lock()
				defer mu.Unlock()
				seen = append(seen, res.URL.String())
			})
		},
	}, laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN":    botToken,
		"TELEGRAM_API_BASE_URL": server.URL,
		"QUEUE_CONNECTION":      "sync",
	}))

	_, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi"})

	if len(paths) != 1 || paths[0] != "/bot"+botToken+"/sendMessage" {
		t.Fatalf("the server got %q", paths)
	}
	var failure *telegram.Error
	if !errors.As(err, &failure) || !failure.Blocked() {
		t.Fatalf("err = %v (%T), want a blocked *telegram.Error", err, err)
	}
	if strings.Contains(err.Error(), botToken) {
		t.Fatalf("the error holds the token: %v", err)
	}
	if len(seen) != 1 || strings.Contains(seen[0], botToken) || !strings.HasSuffix(seen[0], "/bot/sendMessage") {
		t.Fatalf("the hook saw %q", seen)
	}
}

// Telegram's short waits still happen when the application's client turns
// a 429 into an error.
func TestTooManyRequestsWaitsWithAnEnsuringClient(t *testing.T) {
	answers := []string{
		`{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 1","parameters":{"retry_after":1}}`,
		`{"ok":true,"result":{"message_id":7,"chat":{"id":42,"type":"private"}}}`,
	}
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if calls == 0 {
			w.WriteHeader(http.StatusTooManyRequests)
		}
		w.Write([]byte(answers[calls]))
		calls++
	}))
	defer server.Close()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{telegram.New()},
		HTTP:     func(c *httpclient.Client) *httpclient.Client { return c.EnsureSuccessful() },
	}, laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN":    botToken,
		"TELEGRAM_API_BASE_URL": server.URL,
	}))

	messages, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi"})
	if err != nil || len(messages) != 1 || messages[0].MessageID != 7 || calls != 2 {
		t.Fatalf("sent %+v, %v after %d requests", messages, err, calls)
	}
}

// A message's Bot picks the token of another bot, which goes only into the
// path of the request that leaves for Telegram.
func TestAnotherBotSendsWithItsToken(t *testing.T) {
	const newsToken = "987654321:news_bot_secret"
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true,"result":{"message_id":3,"chat":{"id":42,"type":"private"}}}`))
	}))
	defer server.Close()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{telegram.New(func(cfg *telegram.Config) {
			cfg.Bots = map[string]string{"news": newsToken}
		})},
	}, laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN":    botToken,
		"TELEGRAM_API_BASE_URL": server.URL,
	}))

	if _, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi", Bot: "news"}); err != nil {
		t.Fatal(err)
	}
	if _, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi"}); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0] != "/bot"+newsToken+"/sendMessage" || paths[1] != "/bot"+botToken+"/sendMessage" {
		t.Errorf("the server got %q", paths)
	}
}

func TestMalformedTokensStopTheApplication(t *testing.T) {
	for name, c := range map[string]struct {
		env       string
		configure func(cfg *telegram.Config)
		want      string
	}{
		"env":  {"not a token", nil, "TELEGRAM_BOT_TOKEN"},
		"bots": {botToken, func(cfg *telegram.Config) { cfg.Bots = map[string]string{"news": "secret"} }, `"news"`},
	} {
		var configure []func(cfg *telegram.Config)
		if c.configure != nil {
			configure = append(configure, c.configure)
		}
		_, err := laravel.New(laravel.Options{
			Config:   laraveltest.Config(),
			Env:      config.NewEnv(map[string]string{"TELEGRAM_BOT_TOKEN": c.env}),
			Packages: []laravel.Package{telegram.New(configure...)},
		})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: the error is %v", name, err)
		}
	}
}
