package telegram

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

// Call calls any Bot API method with params, encoded as JSON, and decodes the
// method's result into T. Use it for methods that notifications don't cover:
//
//	me, err := telegram.Call[telegram.User](ctx, "getMe", nil)
//	_, err = telegram.Call[bool](ctx, "deleteMessage", map[string]any{"chat_id": chatID, "message_id": id})
func Call[T any](ctx context.Context, method string, params any) (T, error) {
	t := from(ctx)

	return post[T](ctx, t, t.cfg.Token, method, func(c *httpclient.Client) *httpclient.Client {
		if params == nil {
			return c
		}

		return c.JSON(params)
	})
}

// tokenKey carries the bot token of one request to tokenTransport.
type tokenKey struct{}

// post sends a Bot API request that build fills in, and decodes its result.
//
// The Bot API takes the token in the URL path, which the HTTP client writes to
// debug logs, traces and error messages. So the request goes to /bot/{method}
// and tokenTransport adds the token to a copy of the request on its way out.
func post[T any](ctx context.Context, t *Telegram, token, method string, build func(c *httpclient.Client) *httpclient.Client) (T, error) {
	var zero T
	if token == "" {
		return zero, permanent(errors.New("telegram: TELEGRAM_BOT_TOKEN is not set"))
	}

	ctx = context.WithValue(ctx, tokenKey{}, token)
	endpoint := t.cfg.BaseURL + "/bot/" + method

	for attempt := 1; ; attempt++ {
		res, err := build(httpclient.Transport(t.transport)).Post(ctx, endpoint)
		// An application whose HTTP client ensures success gets the Bot
		// API's answer as a StatusError. Read it the same way.
		if status, ok := errors.AsType[*httpclient.StatusError](err); ok && status.Response != nil {
			res, err = status.Response, nil
		}
		if err != nil {
			return zero, err
		}

		result, failure := decode(method, res)
		if failure == nil {
			var out T
			if err := json.Unmarshal(result, &out); err != nil {
				return zero, fmt.Errorf("telegram: the %s result doesn't decode: %w", method, err)
			}

			return out, nil
		}

		// Telegram asks to wait when the bot sends too fast. Wait once,
		// if it isn't long, and leave longer waits to the queue.
		wait := time.Duration(failure.RetryAfter) * time.Second
		if failure.Code != http.StatusTooManyRequests || attempt > 1 || wait <= 0 || wait > t.cfg.MaxRetryAfter {
			return zero, failure
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
}

// decode returns the result of a Bot API response, or the error it reports.
func decode(method string, res *httpclient.Response) (jsontext.Value, *Error) {
	var answer struct {
		OK          bool           `json:"ok"`
		Result      jsontext.Value `json:"result"`
		ErrorCode   int            `json:"error_code"`
		Description string         `json:"description"`
		Parameters  struct {
			RetryAfter      int   `json:"retry_after"`
			MigrateToChatID int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		if res.Successful() {
			return nil, &Error{Method: method, Code: res.Status, Description: "the response is not JSON"}
		}

		return nil, &Error{Method: method, Code: res.Status, Description: http.StatusText(res.Status)}
	}

	if answer.OK && res.Successful() {
		return answer.Result, nil
	}

	return nil, &Error{
		Method:          method,
		Code:            cmp.Or(answer.ErrorCode, res.Status),
		Description:     answer.Description,
		RetryAfter:      answer.Parameters.RetryAfter,
		MigrateToChatID: answer.Parameters.MigrateToChatID,
	}
}

// Error is an error the Bot API reported.
type Error struct {
	Method      string
	Code        int
	Description string
	// RetryAfter is how many seconds Telegram asked to wait, after a 429.
	RetryAfter int
	// MigrateToChatID is the new ID of a group that became a supergroup.
	MigrateToChatID int64
}

func (e *Error) Error() string {
	return fmt.Sprintf("telegram: %s failed with %d: %s", e.Method, e.Code, e.Description)
}

// Permanent reports whether sending again can't help, such as when the user
// blocked the bot (403) or the chat doesn't exist (400). A queued
// notification then stops retrying.
func (e *Error) Permanent() bool {
	return httpclient.PermanentStatus(e.Code)
}

// Blocked reports whether the user blocked the bot or deleted their account,
// so you may stop notifying them.
func (e *Error) Blocked() bool {
	return e.Code == http.StatusForbidden
}

type permanentError struct{ error }

func (e permanentError) Unwrap() error   { return e.error }
func (e permanentError) Permanent() bool { return true }

func permanent(err error) error {
	return permanentError{err}
}

// tokenTransport puts the bot token into the path of a copy of each request,
// so the URL that the HTTP client logs and traces never holds it. The
// response points back at the request without the token, since the HTTP
// client reports its URL in errors and hands it to AfterResponse hooks.
type tokenTransport struct {
	next http.RoundTripper
}

func (t tokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	token, _ := req.Context().Value(tokenKey{}).(string)
	if token == "" {
		return t.next.RoundTrip(req)
	}

	out := req
	if strings.Contains(req.URL.Path, "/bot/") {
		out = req.Clone(req.Context())
		out.URL.Path = strings.Replace(out.URL.Path, "/bot/", "/bot"+token+"/", 1)
		out.URL.RawPath = ""
	}

	res, err := t.next.RoundTrip(out)
	if res != nil {
		res.Request = withoutToken(req, token)
	}
	if err != nil {
		return res, redactedError{err, token}
	}

	return res, nil
}

// withoutToken returns req, or a copy of it without the token when a
// redirect put the token into its path.
func withoutToken(req *http.Request, token string) *http.Request {
	if !strings.Contains(req.URL.Path, token) {
		return req
	}
	out := req.Clone(req.Context())
	out.URL.Path = strings.ReplaceAll(out.URL.Path, "/bot"+token+"/", "/bot/")
	out.URL.Path = strings.ReplaceAll(out.URL.Path, token, "")
	out.URL.RawPath = ""

	return out
}

// redactedError is a transport error whose text leaves the token out.
type redactedError struct {
	err   error
	token string
}

func (e redactedError) Error() string { return strings.ReplaceAll(e.err.Error(), e.token, "<token>") }
func (e redactedError) Unwrap() error { return e.err }
