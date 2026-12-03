package telegram

import (
	"context"
	"html"
	"strings"
)

// Update is an incoming update from getUpdates. Only messages are decoded;
// use [Call] for other kinds.
type Update struct {
	UpdateID int64            `json:"update_id"`
	Message  *IncomingMessage `json:"message,omitzero"`
}

// IncomingMessage is a message a user sent the bot.
type IncomingMessage struct {
	MessageID int64  `json:"message_id"`
	From      *User  `json:"from,omitzero"`
	Chat      Chat   `json:"chat"`
	Date      int64  `json:"date"`
	Text      string `json:"text,omitzero"`
}

// Chat is a private chat, group, supergroup or channel.
type Chat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title,omitzero"`
	Username  string `json:"username,omitzero"`
	FirstName string `json:"first_name,omitzero"`
	LastName  string `json:"last_name,omitzero"`
}

// User is a Telegram user or bot.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitzero"`
	Username  string `json:"username,omitzero"`
}

// Updates returns the bot's pending updates, oldest first, starting at
// offset. Use it to find the chat ID of a user who wrote to the bot, as in
// a /start link. Passing the last UpdateID plus one as offset confirms the
// earlier updates. It fails while the bot has a webhook.
//
// It leaves out allowed_updates, which Telegram would keep for the bot's
// later requests, so updates that aren't messages come with a nil Message.
func Updates(ctx context.Context, offset int64, limit int) ([]Update, error) {
	params := map[string]any{}
	if offset != 0 {
		params["offset"] = offset
	}
	if limit > 0 {
		params["limit"] = limit
	}

	return Call[[]Update](ctx, "getUpdates", params)
}

// EscapeMarkdownV2 escapes the characters MarkdownV2 reserves, so text such
// as a user's name shows as it is.
func EscapeMarkdownV2(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\_*[]()~`+"`"+`>#+-=|{}.!`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}

	return b.String()
}

// EscapeMarkdown escapes the characters legacy Markdown reserves.
func EscapeMarkdown(s string) string {
	return strings.NewReplacer("_", `\_`, "*", `\*`, "`", "\\`", "[", `\[`).Replace(s)
}

// EscapeHTML escapes text for the HTML parse mode.
func EscapeHTML(s string) string {
	return html.EscapeString(s)
}
