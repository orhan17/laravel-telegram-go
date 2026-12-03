# Telegram notifications for Laravel Go

A port of [laravel-notification-channels/telegram](https://github.com/laravel-notification-channels/telegram) to [Laravel Go](https://laravel.com/go): send your notifications through a Telegram bot.

- Text with inline buttons or a reply keyboard, chunked when it's longer than Telegram allows
- Files (photos, documents, audio, video, animations, voice and video notes, stickers) from a URL, a file ID, a path or memory, and media groups
- Locations, venues, contacts, polls and quizzes, and dice
- `telegram.Call` for any other Bot API method, and `telegram.Updates` to find a user's chat
- The bot token never appears in logs, traces or errors

> **Status:** early release (`v0.x`). The API may change before `v1.0.0`; breaking changes will be listed in the release notes.

## Installation

```shell
go get github.com/orhan17/laravel-telegram-go
```

List the package in `bootstrap/app.go`:

```go
import telegram "github.com/orhan17/laravel-telegram-go"

Packages: []laravel.Package{telegram.New()},
```

Create a bot with [@BotFather](https://t.me/BotFather) and set its token:

```env
TELEGRAM_BOT_TOKEN=123456789:AAH...
```

## Sending notifications

Give your notifiable a `TelegramChatID` method that returns the chat to send to, or `""` to skip Telegram for it:

```go
// models/user.go
func (u User) TelegramChatID() string {
	if u.TelegramChat == nil {
		return ""
	}

	return strconv.FormatInt(*u.TelegramChat, 10)
}
```

Then add a `telegram.Message` to your notification's channels:

```go
func (n InvoicePaid) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Mail: mails.InvoicePaidEmail{Name: user.Name, InvoiceID: n.Invoice.ID},
		Channels: []any{
			telegram.Message{
				Text: fmt.Sprintf("Invoice #%d is paid. Thanks, %s!", n.Invoice.ID, user.Name),
				Buttons: []telegram.Button{
					{Text: "View invoice", URL: n.InvoiceURL},
					{Text: "Download PDF", CallbackData: fmt.Sprintf("invoice-pdf:%d", n.Invoice.ID)},
				},
			},
		},
	}, nil
}
```

Send or queue it as usual. To post to a group or channel that isn't one of your models, send on demand: `notification.Routes{"telegram": "@acme_news"}`. Outside notifications, `telegram.Send(ctx, chatID, message)` sends right away and returns the sent messages' IDs.

### Formatting

Without a `ParseMode`, Telegram shows the text as it is. That's the safe default for text your users wrote: with Markdown, a name like `john_doe` makes Telegram refuse the message. To format, set `ParseMode` to `telegram.MarkdownV2` or `telegram.HTML`, and escape what users wrote with `telegram.EscapeMarkdownV2` or `telegram.EscapeHTML`:

```go
telegram.Message{
	Text:      "*Invoice paid* by " + telegram.EscapeMarkdownV2(user.Name),
	ParseMode: telegram.MarkdownV2,
}
```

### Long text

A message holds 4096 characters. Set `Chunk` to send longer text as several messages, split at line breaks or spaces, with the buttons under the last one.

`Chunk` works only on plain text: a split could cut a bold word or a link in two, so a message with a `ParseMode` and `Chunk` fails. Formatted text is checked by Telegram, which counts its characters after removing the markup.

### Buttons and keyboards

- `Buttons` is an inline keyboard under the message. Each button has a `URL`, `CallbackData` for your bot, or a `WebApp` to open. `Columns` sets how many go in a row (two by default).
- `Keyboard` replaces the user's keyboard until they press a button, which can share their phone number or location.
- `ForceReply` opens a reply to the message.

## Other kinds of messages

Set one of these fields instead of plain text. For files, `Text` is the caption.

```go
// A file from a URL, a file ID Telegram gave you, a path, or memory.
telegram.Message{Text: "Your report", File: &telegram.File{Type: telegram.Document, Path: "storage/app/reports/q3.pdf"}}
telegram.Message{File: &telegram.File{Type: telegram.Photo, URL: "https://example.com/chart.png"}}
telegram.Message{File: &telegram.File{Contents: csv, Filename: "export.csv"}}

// An album of 2 to 10 photos and videos, or of documents, or of audio files.
telegram.Message{MediaGroup: []telegram.Media{
	{File: telegram.File{Type: telegram.Photo, URL: before}, Caption: "Before"},
	{File: telegram.File{Type: telegram.Photo, URL: after}, Caption: "After"},
}}

telegram.Message{Location: &telegram.Location{Latitude: 40.4093, Longitude: 49.8671}}
telegram.Message{Venue: &telegram.Venue{Latitude: 40.4093, Longitude: 49.8671, Title: "Office", Address: "Nizami St 1"}}
telegram.Message{Contact: &telegram.Contact{PhoneNumber: "+994501234567", FirstName: "Support"}}
telegram.Message{Poll: &telegram.Poll{Question: "Lunch?", Options: []string{"Pizza", "Plov"}}}
telegram.Message{Poll: &telegram.Poll{Question: "2 + 2?", Options: []string{"3", "4"}, Quiz: true, CorrectOption: 1}}
telegram.Message{Dice: "🎯"}
```

A queued notification reads a `Path` on the queue worker and stores `Contents` in the job, so prefer a URL or a file ID for large files.

Every message also takes `DisableNotification`, `ProtectContent`, `MessageThreadID` (a forum topic), `BusinessConnectionID`, `To` to send to another chat than the notifiable's, `Bot` to send from another bot, and `Extra` for any Bot API parameter the fields don't cover.

`Bot` is a name from `Config.Bots`, never a token, so a queued message doesn't write a token into your queue:

```go
telegram.New(func(cfg *telegram.Config) {
	cfg.Bots = map[string]string{"news": os.Getenv("TELEGRAM_NEWS_BOT_TOKEN")}
})

telegram.Message{Text: "Hi", Bot: "news"}
```

A message is checked when the notification is built, against Telegram's limits (text and caption length, poll options, media group types and so on), so a message Telegram would refuse fails in the code that sends it, not on the queue worker.

## Finding a user's chat

A bot can only write to users who started a chat with it. A common way to connect an account is a link with a one-time code, `https://t.me/your_bot?start=CODE`. When the user opens it and presses Start, your bot receives `/start CODE`. Read it with a webhook, or with `telegram.Updates`:

```go
updates, err := telegram.Updates(ctx, offset, 100)
for _, update := range updates {
	if update.Message != nil && strings.HasPrefix(update.Message.Text, "/start ") {
		// Find the user by the code and store update.Message.Chat.ID.
	}
}
```

`Updates` doesn't send `allowed_updates`, since Telegram would keep that choice for the bot's later requests too, so the updates also hold the ones without a `Message`.

## Any other Bot API method

`telegram.Call` calls any method and decodes its result, for example to edit or delete a message you sent:

```go
_, err := telegram.Call[bool](ctx, "deleteMessage", map[string]any{"chat_id": chatID, "message_id": sent[0].MessageID})
```

## Failures

A failed request returns a `*telegram.Error` with Telegram's code and description:

- A `403` means the user blocked the bot or deleted their account. `err.Blocked()` tells you, so you may stop sending to them. Like other `4xx` errors, it is permanent: a queued notification doesn't retry it.
- When Telegram answers `429 Too Many Requests` and asks to wait up to a minute (`MaxRetryAfter`), the client waits once and tries again. A longer wait fails the send, and a queued notification retries later.
- When a group becomes a supergroup, its ID changes, and `err.MigrateToChatID` holds the new one.

A retry of a chunked message or a media group sends again the parts that went through.

### The token stays out of logs

The Bot API takes the token in the URL path, and Laravel's HTTP client logs URLs at the `debug` level, adds them to traces, and names them in errors. So the package sends each request to `/bot/{method}` and adds the token only on its way out to Telegram. Your logs and traces show `https://api.telegram.org/bot/sendMessage`, and so do the errors and the `AfterResponse` hooks of your application's `HTTP` options.

When those options make the client fail on unsuccessful answers, with `EnsureSuccessful` or `Retry`, the package still returns a `*telegram.Error`.

## Testing

Fake the notifications to check that your code sent one:

```go
sent := notificationtest.New(client)

// ...

sent.AssertSentTo(&user, func(paid notificationtest.Sent[notifications.InvoicePaid]) bool {
	message, ok := paid.Message[telegram.Message]()

	return ok && strings.Contains(message.Text, "Invoice #7")
})
```

To test the Bot API requests themselves, fake them with `httpclienttest.New(client).Respond("api.telegram.org/*", ...)`.

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | | The bot's token from @BotFather |
| `TELEGRAM_API_BASE_URL` | `https://api.telegram.org` | Another Bot API server, such as a local one for large files |

`telegram.New` takes functions that change the `telegram.Config` read from these variables, including `MaxRetryAfter`.

## Differences from the Laravel package

- **Parse mode:** no parse mode by default; the Laravel package uses legacy Markdown.
- **Not ported yet:** rich messages and drafts, Blade views for text, `sendWhen`, `onError` callbacks and the `NotificationFailed` event. Use Go code in `Messages` and the returned `*telegram.Error` instead.
- **Another bot:** a message names a bot from `Config.Bots` instead of carrying its token, as `->token()` does, so queued jobs hold no tokens.
- **Transport:** requests use their own connection pool built from Go's default transport, which honors `HTTPS_PROXY`, rather than a transport set in your application's `HTTP` options.

## Contributing

Pull requests are welcome. If you use the package and miss something from the Laravel package, such as one of the features under "Not ported yet", or find a bug, open an issue or send a pull request. Please add a test for the change and run `go test -race ./...` before sending it.

## License

MIT. See [LICENSE.md](LICENSE.md).
