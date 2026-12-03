package telegram

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

type recorder struct{ url string }

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.url = req.URL.String()

	return &http.Response{StatusCode: 200, Body: http.NoBody, Request: req}, nil
}

// The transport adds the token to a copy of the request, so the request the
// HTTP client logs keeps the placeholder.
func TestTokenTransportAddsTheTokenToACopy(t *testing.T) {
	next := &recorder{}
	ctx := context.WithValue(context.Background(), tokenKey{}, "123:abc")
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot/sendMessage", nil)

	if _, err := (tokenTransport{next: next}).RoundTrip(req); err != nil {
		t.Fatal(err)
	}

	if next.url != "https://api.telegram.org/bot123:abc/sendMessage" {
		t.Errorf("the request went to %s", next.url)
	}
	if req.URL.String() != "https://api.telegram.org/bot/sendMessage" {
		t.Errorf("the original request changed to %s", req.URL)
	}
}

func TestChunksCountUTF16AndBreakAtSpaces(t *testing.T) {
	// Each 😀 is two UTF-16 code units, so 3000 of them are 6000 units.
	emoji := strings.Repeat("😀", 3000)
	for _, part := range chunks(emoji, MaxTextLength) {
		if textLength(part) > MaxTextLength {
			t.Errorf("a part is %d code units", textLength(part))
		}
	}
	if got := strings.Join(chunks(emoji, MaxTextLength), ""); got != emoji {
		t.Error("splitting without spaces loses text")
	}

	parts := chunks("aaa bbb\nccc ddd", 8)
	if strings.Join(parts, "|") != "aaa bbb|ccc ddd" {
		t.Errorf("the parts are %q", parts)
	}
	if parts := chunks("short", MaxTextLength); len(parts) != 1 || parts[0] != "short" {
		t.Errorf("short text is split into %q", parts)
	}
}

func TestFileMethod(t *testing.T) {
	for typ, want := range map[FileType]string{Document: "sendDocument", VideoNote: "sendVideoNote", Animation: "sendAnimation"} {
		if got := fileMethod(typ); got != want {
			t.Errorf("%s: %s, want %s", typ, got, want)
		}
	}
}

func TestValidate(t *testing.T) {
	url := &File{URL: "https://example.com/a.jpg"}
	photo := func(n int) []Media {
		group := make([]Media, n)
		for i := range group {
			group[i] = Media{File: File{Type: Photo, URL: "https://example.com/a.jpg"}}
		}
		return group
	}
	poll := func(change func(p *Poll)) *Poll {
		p := &Poll{Question: "Lunch?", Options: []string{"Pizza", "Plov"}}
		change(p)
		return p
	}

	for _, c := range []struct {
		name    string
		message Message
		want    string
	}{
		{"text", Message{Text: "Hi"}, ""},
		{"empty", Message{Text: "  "}, "no Text"},
		{"too long", Message{Text: strings.Repeat("a", MaxTextLength+1)}, "Chunk"},
		{"long chunked", Message{Text: strings.Repeat("a", MaxTextLength+1), Chunk: true}, ""},
		{"emoji count twice", Message{Text: strings.Repeat("😀", MaxTextLength/2+1)}, "Chunk"},
		{"parse mode", Message{Text: "Hi", ParseMode: "markdown"}, "parse mode"},
		{"two kinds", Message{File: url, Dice: "🎲"}, "one kind"},
		{"file and caption", Message{File: url, Text: "Look"}, ""},
		{"long caption", Message{File: url, Text: strings.Repeat("a", MaxCaptionLength+1)}, "caption"},
		{"two sources", Message{File: &File{URL: "https://example.com", FileID: "x"}}, "exactly one"},
		{"no source", Message{File: &File{}}, "exactly one"},
		{"contents without name", Message{File: &File{Contents: []byte("x")}}, "Filename"},
		{"sticker caption", Message{File: &File{Type: Sticker, FileID: "x"}, Text: "Hi"}, "no caption"},
		{"unknown type", Message{File: &File{Type: "gif", URL: "https://example.com"}}, "Type"},
		{"group of one", Message{MediaGroup: photo(1)}, "2 to 10"},
		{"group of eleven", Message{MediaGroup: photo(11)}, "2 to 10"},
		{"group with text", Message{MediaGroup: photo(2), Text: "Hi"}, "Caption"},
		{"group with buttons", Message{MediaGroup: photo(2), Buttons: []Button{{Text: "Go", URL: "https://example.com"}}}, "buttons"},
		{"mixed documents", Message{MediaGroup: append(photo(1), Media{File: File{Type: Document, URL: "https://example.com/a.pdf"}})}, "mix"},
		{"sticker in a group", Message{MediaGroup: append(photo(1), Media{File: File{Type: Sticker, FileID: "x"}})}, "sticker"},
		{"location text", Message{Location: &Location{}, Text: "Here"}, "no caption"},
		{"latitude", Message{Location: &Location{Latitude: 91}}, "map"},
		{"live period", Message{Location: &Location{LivePeriod: 30}}, "LivePeriod"},
		{"venue", Message{Venue: &Venue{Title: "Office"}}, "Address"},
		{"contact", Message{Contact: &Contact{FirstName: "Orhan"}}, "PhoneNumber"},
		{"poll", Message{Poll: poll(func(*Poll) {})}, ""},
		{"poll of one", Message{Poll: poll(func(p *Poll) { p.Options = p.Options[:1] })}, "2 to 12"},
		{"quiz answer", Message{Poll: poll(func(p *Poll) { p.Quiz, p.CorrectOption = true, 2 })}, "CorrectOption"},
		{"quiz multiple", Message{Poll: poll(func(p *Poll) { p.Quiz, p.AllowsMultipleAnswers = true, true })}, "multiple"},
		{"poll explanation", Message{Poll: poll(func(p *Poll) { p.Explanation = "Because" })}, "only a quiz"},
		{"open and close", Message{Poll: poll(func(p *Poll) { p.OpenPeriod, p.CloseDate = 60, time.Now() })}, "not both"},
		{"dice", Message{Dice: "🍕"}, "Dice"},
		{"button action", Message{Text: "Hi", Buttons: []Button{{Text: "Go"}}}, "exactly one"},
		{"two actions", Message{Text: "Hi", Buttons: []Button{{Text: "Go", URL: "https://example.com", CallbackData: "go"}}}, "exactly one"},
		{"callback data", Message{Text: "Hi", Buttons: []Button{{Text: "Go", CallbackData: strings.Repeat("a", 65)}}}, "64"},
		{"buttons and keyboard", Message{Text: "Hi", Buttons: []Button{{Text: "Go", URL: "https://example.com"}}, Keyboard: []KeyboardButton{{Text: "Yes"}}}, "not both"},
		{"token", Message{Text: "Hi", Token: "secret"}, "Token"},
	} {
		err := c.message.Validate()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: error %v, want one about %q", c.name, err, c.want)
		}
	}
}
