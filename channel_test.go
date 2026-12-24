package telegram_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/notification"

	telegram "github.com/orhan17/laravel-telegram-go"
)

func TestATextMessageWithButtons(t *testing.T) {
	client := newApp(t)
	bot := fakeBot(client)
	user := &User{Name: "Taylor", ChatID: "42"}

	message := telegram.Message{
		Text: "Invoice #7 is paid",
		Buttons: []telegram.Button{
			{Text: "View", URL: "https://example.com/invoices/7"},
			{Text: "Refund", CallbackData: "refund:7"},
			{Text: "Open app", WebApp: "https://example.com/app"},
		},
	}
	if err := notification.Send(client.Context(), Note{message}, user); err != nil {
		t.Fatal(err)
	}

	bot.AssertSent(func(req *httpclienttest.Request) bool {
		type message struct {
			ChatID      string `json:"chat_id"`
			Text        string `json:"text"`
			ParseMode   string `json:"parse_mode"`
			ReplyMarkup struct {
				InlineKeyboard [][]map[string]any `json:"inline_keyboard"`
			} `json:"reply_markup"`
		}
		body, err := req.JSON[message]()
		if err != nil {
			return false
		}
		rows := body.ReplyMarkup.InlineKeyboard

		return method(req) == "sendMessage" && body.ChatID == "42" && body.Text == "Invoice #7 is paid" &&
			body.ParseMode == "" &&
			len(rows) == 2 && len(rows[0]) == 2 && len(rows[1]) == 1 &&
			rows[0][1]["callback_data"] == "refund:7" &&
			rows[1][0]["web_app"].(map[string]any)["url"] == "https://example.com/app"
	})
}

// The Bot API takes the token in the URL path. The HTTP client logs and
// traces URLs, and names them in errors, so the token must not be in them.
func TestTheTokenIsNeverInTheURL(t *testing.T) {
	client := newApp(t)
	bot := fakeBot(client)

	if _, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi"}); err != nil {
		t.Fatal(err)
	}

	for _, req := range bot.Sent() {
		if strings.Contains(req.URL, botToken) || req.URL != "https://api.telegram.org/bot/sendMessage" {
			t.Errorf("a request went to %s", req.URL)
		}
	}
}

func TestANotifiableWithoutAChatIsSkipped(t *testing.T) {
	client := newApp(t)
	bot := fakeBot(client)

	if err := notification.Send(client.Context(), Note{telegram.Message{Text: "Hi"}}, &User{Name: "Taylor"}); err != nil {
		t.Fatal(err)
	}
	bot.AssertNothingSent()
}

func TestAnOnDemandNotificationGoesToAChannel(t *testing.T) {
	client := newApp(t)
	bot := fakeBot(client)

	if err := notification.Send(client.Context(), Announcement{}, notification.Routes{"telegram": "@acme_news"}); err != nil {
		t.Fatal(err)
	}

	bot.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["chat_id"] == "@acme_news"
	})
}

type Announcement struct{}

func (Announcement) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{telegram.Message{Text: "We shipped v2"}}}, nil
}

// A queued notification stores the message as JSON, files included.
func TestAQueuedFileArrivesWhole(t *testing.T) {
	client := newApp(t)
	bot := fakeBot(client)
	user := &User{Name: "Taylor", ChatID: "42"}

	message := telegram.Message{
		Text:    "Your report",
		File:    &telegram.File{Contents: []byte("%PDF-1.7"), Filename: "report.pdf"},
		Buttons: []telegram.Button{{Text: "Open", URL: "https://example.com"}},
	}
	if err := notification.Queue(client.Context(), Note{message}, user); err != nil {
		t.Fatal(err)
	}

	bot.AssertSent(func(req *httpclienttest.Request) bool {
		return method(req) == "sendDocument" && req.HasFile("document", "report.pdf") &&
			req.Data()["caption"] == "Your report" && req.Data()["chat_id"] == "42" &&
			strings.Contains(req.Data()["reply_markup"].(string), `"inline_keyboard"`)
	})
}

func TestBlockedUsersFailPermanently(t *testing.T) {
	client := newApp(t)
	httpclienttest.New(client).Respond("api.telegram.org/*", failed(403, "Forbidden: bot was blocked by the user", nil))

	err := notification.Send(client.Context(), Note{telegram.Message{Text: "Hi"}}, &User{ChatID: "42"})

	var tgErr *telegram.Error
	if !errors.As(err, &tgErr) || !tgErr.Blocked() || !tgErr.Permanent() || tgErr.Method != "sendMessage" {
		t.Fatalf("the error is %#v", err)
	}
	if strings.Contains(err.Error(), botToken) || !strings.Contains(err.Error(), "bot was blocked") {
		t.Errorf("the error says %q", err)
	}
}

func TestServerErrorsAreRetried(t *testing.T) {
	client := newApp(t)
	httpclienttest.New(client).Respond("api.telegram.org/*", httpclienttest.Text("<html>Bad Gateway</html>").WithStatus(502))

	_, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi"})

	var tgErr *telegram.Error
	if !errors.As(err, &tgErr) || tgErr.Code != 502 || tgErr.Permanent() {
		t.Fatalf("the error is %#v", err)
	}
}

func TestTooManyRequestsWaitsOnceWhenTheWaitIsShort(t *testing.T) {
	client := newApp(t)
	bot := httpclienttest.New(client).Respond("api.telegram.org/*", httpclienttest.NewSequence(
		failed(429, "Too Many Requests: retry after 1", map[string]any{"retry_after": 1}),
		sent(5),
	))

	messages, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi"})
	if err != nil || len(messages) != 1 || messages[0].MessageID != 5 {
		t.Fatalf("sent %+v, %v", messages, err)
	}
	if len(bot.Sent()) != 2 {
		t.Errorf("%d requests, want 2", len(bot.Sent()))
	}
}

func TestTooManyRequestsWithALongWaitIsLeftToTheQueue(t *testing.T) {
	client := newApp(t)
	bot := httpclienttest.New(client).Respond("api.telegram.org/*", failed(429, "Too Many Requests: retry after 600", map[string]any{"retry_after": 600}))

	_, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi"})

	var tgErr *telegram.Error
	if !errors.As(err, &tgErr) || tgErr.RetryAfter != 600 || tgErr.Permanent() || len(bot.Sent()) != 1 {
		t.Fatalf("the error is %v after %d requests", err, len(bot.Sent()))
	}
}

func TestLongTextIsChunkedWithTheButtonsOnTheLastPart(t *testing.T) {
	client := newApp(t)
	bot := fakeBot(client)

	text := strings.Repeat("word ", 2000) // 10,000 characters
	messages, err := telegram.Send(client.Context(), "42", telegram.Message{
		Text: text, Chunk: true,
		Buttons: []telegram.Button{{Text: "More", URL: "https://example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	requests := bot.Sent()
	if len(requests) != 3 || len(messages) != 3 {
		t.Fatalf("%d requests and %d messages, want 3", len(requests), len(messages))
	}
	var joined []string
	for i, req := range requests {
		data := req.Data()
		part := data["text"].(string)
		if len(part) > telegram.MaxTextLength {
			t.Errorf("part %d is %d characters", i+1, len(part))
		}
		if _, ok := data["reply_markup"]; ok != (i == len(requests)-1) {
			t.Errorf("part %d has buttons: %v", i+1, ok)
		}
		joined = append(joined, part)
	}
	if strings.Join(joined, " ") != strings.TrimSuffix(text, " ") && strings.Join(joined, " ") != text {
		t.Error("the parts don't add up to the text")
	}
}

func TestEachKindOfMessageCallsItsMethod(t *testing.T) {
	yes := false
	for _, c := range []struct {
		message telegram.Message
		method  string
		check   func(data map[string]any) bool
	}{
		{telegram.Message{Text: "*Paid*", ParseMode: telegram.MarkdownV2, DisableLinkPreview: true}, "sendMessage", func(d map[string]any) bool {
			return d["parse_mode"] == "MarkdownV2" && d["link_preview_options"].(map[string]any)["is_disabled"] == true
		}},
		{telegram.Message{File: &telegram.File{Type: telegram.Photo, URL: "https://example.com/a.jpg"}, Text: "Look"}, "sendPhoto", func(d map[string]any) bool {
			return d["photo"] == "https://example.com/a.jpg" && d["caption"] == "Look"
		}},
		{telegram.Message{File: &telegram.File{Type: telegram.VideoNote, FileID: "AgAD"}}, "sendVideoNote", func(d map[string]any) bool {
			return d["video_note"] == "AgAD"
		}},
		{telegram.Message{Location: &telegram.Location{Latitude: 40.4093, Longitude: 49.8671, LivePeriod: 600}}, "sendLocation", func(d map[string]any) bool {
			return d["latitude"] == 40.4093 && d["longitude"] == 49.8671 && d["live_period"] == float64(600)
		}},
		{telegram.Message{Venue: &telegram.Venue{Latitude: 0, Longitude: 0, Title: "Null Island", Address: "Atlantic Ocean"}}, "sendVenue", func(d map[string]any) bool {
			return d["latitude"] == float64(0) && d["title"] == "Null Island"
		}},
		{telegram.Message{Contact: &telegram.Contact{PhoneNumber: "+994501234567", FirstName: "Orhan"}}, "sendContact", func(d map[string]any) bool {
			return d["phone_number"] == "+994501234567" && d["first_name"] == "Orhan"
		}},
		{telegram.Message{Poll: &telegram.Poll{Question: "2+2?", Options: []string{"3", "4"}, Quiz: true, CorrectOption: 1, IsAnonymous: &yes}}, "sendPoll", func(d map[string]any) bool {
			options := d["options"].([]any)
			return d["type"] == "quiz" && d["correct_option_id"] == float64(1) && d["is_anonymous"] == false &&
				len(options) == 2 && options[1].(map[string]any)["text"] == "4"
		}},
		{telegram.Message{Dice: "🎯", DisableNotification: true, MessageThreadID: 7}, "sendDice", func(d map[string]any) bool {
			return d["emoji"] == "🎯" && d["disable_notification"] == true && d["message_thread_id"] == float64(7)
		}},
		{telegram.Message{Text: "Choose", Keyboard: []telegram.KeyboardButton{{Text: "Share phone", RequestContact: true}}, Extra: map[string]any{"message_effect_id": "5104841245755180586"}}, "sendMessage", func(d map[string]any) bool {
			markup := d["reply_markup"].(map[string]any)
			return markup["one_time_keyboard"] == true && d["message_effect_id"] == "5104841245755180586"
		}},
	} {
		client := newApp(t)
		bot := fakeBot(client)

		if _, err := telegram.Send(client.Context(), "42", c.message); err != nil {
			t.Errorf("%s: %v", c.method, err)
			continue
		}
		bot.AssertSent(func(req *httpclienttest.Request) bool {
			return method(req) == c.method && req.Data()["chat_id"] == "42" && c.check(req.Data())
		})
	}
}

func TestAMediaGroupUploadsItsLocalFiles(t *testing.T) {
	client := newApp(t)
	bot := httpclienttest.New(client).Respond("api.telegram.org/*", httpclienttest.JSON(map[string]any{
		"ok": true, "result": []map[string]any{{"message_id": 1}, {"message_id": 2}},
	}))

	messages, err := telegram.Send(client.Context(), "42", telegram.Message{MediaGroup: []telegram.Media{
		{File: telegram.File{Type: telegram.Photo, URL: "https://example.com/a.jpg"}, Caption: "Before"},
		{File: telegram.File{Type: telegram.Photo, Contents: []byte("jpeg"), Filename: "after.jpg"}},
	}, Extra: map[string]any{"message_effect_id": "5104841245755180586"}})
	if err != nil || len(messages) != 2 {
		t.Fatalf("sent %v, %v", messages, err)
	}

	bot.AssertSent(func(req *httpclienttest.Request) bool {
		media := req.Data()["media"].(string)
		return method(req) == "sendMediaGroup" && req.HasFile("file2", "after.jpg") &&
			strings.Contains(media, `"media":"attach://file2"`) && strings.Contains(media, `"caption":"Before"`) &&
			req.Data()["message_effect_id"] == "5104841245755180586"
	})
}

func TestAnUnknownBotFailsPermanently(t *testing.T) {
	client := newApp(t)
	bot := fakeBot(client)

	_, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi", Bot: "news"})

	var permanent interface{ Permanent() bool }
	if err == nil || !strings.Contains(err.Error(), `"news"`) || !errors.As(err, &permanent) || !permanent.Permanent() {
		t.Errorf("the error is %v", err)
	}
	bot.AssertNothingSent()
}

func TestToReplacesTheChat(t *testing.T) {
	client := newApp(t)
	bot := fakeBot(client)

	if err := notification.Send(client.Context(), Note{telegram.Message{Text: "Hi", To: "@acme_news"}}, &User{ChatID: "42"}); err != nil {
		t.Fatal(err)
	}

	bot.AssertSent(func(req *httpclienttest.Request) bool { return req.Data()["chat_id"] == "@acme_news" })
}

func TestWithoutATokenNothingIsSent(t *testing.T) {
	client := newApp(t, func(cfg *telegram.Config) { cfg.Token = "" })
	bot := fakeBot(client)

	_, err := telegram.Send(client.Context(), "42", telegram.Message{Text: "Hi"})
	if err == nil || !strings.Contains(err.Error(), "TELEGRAM_BOT_TOKEN") {
		t.Errorf("the error is %v", err)
	}
	bot.AssertNothingSent()
}

func TestUpdatesFindTheChatOfAUser(t *testing.T) {
	client := newApp(t)
	bot := httpclienttest.New(client).Respond("api.telegram.org/*", httpclienttest.JSON(map[string]any{
		"ok": true,
		"result": []map[string]any{{
			"update_id": 100,
			"message": map[string]any{
				"message_id": 1, "date": 1764000000, "text": "/start abc",
				"from": map[string]any{"id": 42, "is_bot": false, "first_name": "Taylor"},
				"chat": map[string]any{"id": 42, "type": "private", "first_name": "Taylor"},
			},
		}},
	}))

	updates, err := telegram.Updates(client.Context(), 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(updates) != 1 || updates[0].Message.Chat.ID != 42 || updates[0].Message.Text != "/start abc" {
		t.Errorf("the updates are %+v", updates)
	}
	bot.AssertSent(func(req *httpclienttest.Request) bool {
		_, narrowed := req.Data()["allowed_updates"]
		return method(req) == "getUpdates" && req.Data()["limit"] == float64(10) && !narrowed
	})
}

func TestEscaping(t *testing.T) {
	if got := telegram.EscapeMarkdownV2("Hi, john_doe! 1+1=2."); got != `Hi, john\_doe\! 1\+1\=2\.` {
		t.Errorf("MarkdownV2: %s", got)
	}
	if got := telegram.EscapeMarkdown("john_doe *bold*"); got != `john\_doe \*bold\*` {
		t.Errorf("Markdown: %s", got)
	}
	if got := telegram.EscapeHTML(`<b>&</b>`); got != "&lt;b&gt;&amp;&lt;/b&gt;" {
		t.Errorf("HTML: %s", got)
	}
}
