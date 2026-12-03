package telegram

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/httpclient"
	"go.laravel.com/notification"
)

// Notifiable receives Telegram messages in a chat: a user's chat with the
// bot, a group or a channel. The chat ID is a number, or @username for a
// public channel. Return "" to skip Telegram for the notifiable.
type Notifiable interface {
	TelegramChatID() string
}

// Channel sends Telegram messages. Its name, "telegram", is stored in queued
// jobs and is the key of on-demand routes:
//
//	notification.Routes{"telegram": "-1001234567890"}
var Channel = notification.NewChannel("telegram", Notifiable.TelegramChatID, send)

// SentMessage is the part of a sent message that Send returns.
type SentMessage struct {
	MessageID int64 `json:"message_id"`
	Chat      Chat  `json:"chat"`
}

func send(ctx context.Context, chatID string, m Message) error {
	_, err := Send(ctx, chatID, m)

	return err
}

// Send sends m to a chat right away, outside a notification, and returns
// what Telegram stored: one message, or several for chunked text and media
// groups. Their IDs let you edit or delete them later with [Call].
func Send(ctx context.Context, chatID string, m Message) ([]SentMessage, error) {
	if err := m.Validate(); err != nil {
		return nil, permanent(err)
	}

	t := from(ctx)
	token := t.cfg.Token
	if m.Bot != "" {
		var ok bool
		if token, ok = t.cfg.Bots[m.Bot]; !ok {
			return nil, permanent(fmt.Errorf("telegram: there is no bot named %q in Config.Bots", m.Bot))
		}
	}
	if m.To != "" {
		chatID = m.To
	}

	kind, _ := m.kind()
	params := m.params(chatID)

	one := func(method string, build func(c *httpclient.Client) *httpclient.Client) ([]SentMessage, error) {
		sent, err := post[SentMessage](ctx, t, token, method, build)
		if err != nil {
			return nil, err
		}

		return []SentMessage{sent}, nil
	}

	switch kind {
	case "sendMessage":
		return sendText(ctx, t, token, m, params)
	case "sendFile":
		return one(fileMethod(m.File.fileType()), m.fileRequest(params))
	case "sendMediaGroup":
		maps.Copy(params, m.Extra)

		return post[[]SentMessage](ctx, t, token, "sendMediaGroup", mediaGroupRequest(m.MediaGroup, params))
	case "sendLocation":
		addJSON(params, m.Location)
	case "sendVenue":
		addJSON(params, m.Venue)
	case "sendContact":
		addJSON(params, m.Contact)
	case "sendPoll":
		m.Poll.addParams(params)
	case "sendDice":
		params["emoji"] = m.Dice
	}
	maps.Copy(params, m.Extra)

	return one(kind, jsonBody(params))
}

// sendText sends a text message, or several when it is chunked.
func sendText(ctx context.Context, t *Telegram, token string, m Message, params map[string]any) ([]SentMessage, error) {
	if m.ParseMode != "" {
		params["parse_mode"] = string(m.ParseMode)
	}
	if m.DisableLinkPreview {
		params["link_preview_options"] = map[string]any{"is_disabled": true}
	}
	maps.Copy(params, m.Extra)

	parts := []string{m.Text}
	if m.Chunk {
		parts = chunks(m.Text, MaxTextLength)
	}

	markup, hasMarkup := params["reply_markup"]
	var sent []SentMessage
	for i, part := range parts {
		p := maps.Clone(params)
		p["text"] = part
		// The buttons belong under the last part.
		if hasMarkup && i < len(parts)-1 {
			delete(p, "reply_markup")
		} else if hasMarkup {
			p["reply_markup"] = markup
		}

		message, err := post[SentMessage](ctx, t, token, "sendMessage", jsonBody(p))
		if err != nil {
			return sent, err
		}
		sent = append(sent, message)
	}

	return sent, nil
}

// params are the parameters every kind of message shares.
func (m Message) params(chatID string) map[string]any {
	p := map[string]any{"chat_id": chatID}
	if m.DisableNotification {
		p["disable_notification"] = true
	}
	if m.ProtectContent {
		p["protect_content"] = true
	}
	if m.MessageThreadID != 0 {
		p["message_thread_id"] = m.MessageThreadID
	}
	if m.BusinessConnectionID != "" {
		p["business_connection_id"] = m.BusinessConnectionID
	}
	if markup := m.replyMarkup(); markup != nil {
		p["reply_markup"] = markup
	}

	return p
}

// replyMarkup is the inline keyboard, reply keyboard or forced reply.
func (m Message) replyMarkup() map[string]any {
	columns := m.Columns
	if columns == 0 {
		columns = 2
	}

	var markup map[string]any
	switch {
	case len(m.Buttons) > 0:
		buttons := make([]map[string]any, len(m.Buttons))
		for i, b := range m.Buttons {
			button := map[string]any{"text": b.Text}
			switch {
			case b.URL != "":
				button["url"] = b.URL
			case b.CallbackData != "":
				button["callback_data"] = b.CallbackData
			case b.WebApp != "":
				button["web_app"] = map[string]string{"url": b.WebApp}
			}
			buttons[i] = button
		}
		markup = map[string]any{"inline_keyboard": slices2D(buttons, columns)}
	case len(m.Keyboard) > 0:
		markup = map[string]any{
			"keyboard":          slices2D(m.Keyboard, columns),
			"one_time_keyboard": true,
			"resize_keyboard":   true,
		}
	}

	if m.ForceReply {
		if markup == nil {
			markup = map[string]any{}
		}
		markup["force_reply"] = true
	}

	return markup
}

// slices2D splits items into rows of columns items.
func slices2D[T any](items []T, columns int) [][]T {
	var rows [][]T
	for len(items) > columns {
		rows = append(rows, items[:columns])
		items = items[columns:]
	}

	return append(rows, items)
}

// fileMethod is the method that sends a file of type t, like sendVideoNote.
func fileMethod(t FileType) string {
	var b strings.Builder
	b.WriteString("send")
	for word := range strings.SplitSeq(string(t), "_") {
		b.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}

	return b.String()
}

func (m Message) fileRequest(params map[string]any) func(c *httpclient.Client) *httpclient.Client {
	f := m.File
	field := string(f.fileType())

	if m.Text != "" {
		params["caption"] = m.Text
		if m.ParseMode != "" {
			params["parse_mode"] = string(m.ParseMode)
		}
	}
	maps.Copy(params, m.Extra)

	if !f.local() {
		params[field] = cmpOr(f.URL, f.FileID)

		return jsonBody(params)
	}

	return func(c *httpclient.Client) *httpclient.Client {
		return c.Attach(field, f.attachment()).Form(form(params))
	}
}

// mediaGroupRequest sends the group as JSON, or as a multipart form whose
// files the media list refers to as attach://file1, attach://file2...
func mediaGroupRequest(group []Media, params map[string]any) func(c *httpclient.Client) *httpclient.Client {
	media := make([]map[string]any, len(group))
	attachments := map[string]httpclient.Attachment{}
	for i, item := range group {
		entry := map[string]any{"type": string(item.fileType())}
		if item.local() {
			name := "file" + strconv.Itoa(i+1)
			attachments[name] = item.attachment()
			entry["media"] = "attach://" + name
		} else {
			entry["media"] = cmpOr(item.URL, item.FileID)
		}
		if item.Caption != "" {
			entry["caption"] = item.Caption
		}
		if item.ParseMode != "" {
			entry["parse_mode"] = string(item.ParseMode)
		}
		media[i] = entry
	}
	params["media"] = media

	if len(attachments) == 0 {
		return jsonBody(params)
	}

	return func(c *httpclient.Client) *httpclient.Client {
		for name, attachment := range attachments {
			c = c.Attach(name, attachment)
		}

		return c.Form(form(params))
	}
}

func (f *File) attachment() httpclient.Attachment {
	if f.Path != "" {
		attachment := httpclient.AttachFile(f.Path)
		if f.Filename != "" {
			attachment = attachment.As(f.Filename)
		}

		return attachment
	}

	return httpclient.AttachData(f.Contents, f.Filename)
}

func (p *Poll) addParams(params map[string]any) {
	options := make([]map[string]string, len(p.Options))
	for i, option := range p.Options {
		options[i] = map[string]string{"text": option}
	}

	params["question"] = p.Question
	params["options"] = options
	if p.IsAnonymous != nil {
		params["is_anonymous"] = *p.IsAnonymous
	}
	if p.AllowsMultipleAnswers {
		params["allows_multiple_answers"] = true
	}
	if p.Quiz {
		params["type"] = "quiz"
		params["correct_option_id"] = p.CorrectOption
	}
	if p.Explanation != "" {
		params["explanation"] = p.Explanation
	}
	if p.OpenPeriod != 0 {
		params["open_period"] = p.OpenPeriod
	}
	if !p.CloseDate.IsZero() {
		params["close_date"] = p.CloseDate.Unix()
	}
}

// addJSON adds the fields of v, by their JSON names, to params.
func addJSON(params map[string]any, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("telegram: %T doesn't encode: %v", v, err))
	}

	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		panic(fmt.Sprintf("telegram: %T doesn't decode: %v", v, err))
	}
	maps.Copy(params, fields)
}

func jsonBody(params map[string]any) func(c *httpclient.Client) *httpclient.Client {
	return func(c *httpclient.Client) *httpclient.Client {
		return c.JSON(params)
	}
}

// form encodes params as form fields: strings as they are and anything else
// as JSON, as the Bot API reads multipart requests.
func form(params map[string]any) url.Values {
	values := url.Values{}
	for name, value := range params {
		switch v := value.(type) {
		case string:
			values.Set(name, v)
		default:
			data, err := json.Marshal(v)
			if err != nil {
				panic(fmt.Sprintf("telegram: the %s parameter doesn't encode: %v", name, err))
			}
			values.Set(name, string(data))
		}
	}

	return values
}

func cmpOr(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}
