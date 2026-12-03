package telegram

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

// Limits the Bot API documents.
const (
	// MaxTextLength is the longest text message, in UTF-16 code units as
	// Telegram counts them. Set Chunk to send longer text as several
	// messages.
	MaxTextLength = 4096
	// MaxCaptionLength is the longest caption of a file.
	MaxCaptionLength = 1024
)

// ParseMode is how Telegram formats a message's text.
type ParseMode string

// The parse modes. Without one, Telegram shows the text as it is, which is
// the safe choice for text that users wrote: Markdown fails on an unescaped
// _ or *, as in many usernames.
const (
	MarkdownV2 ParseMode = "MarkdownV2"
	HTML       ParseMode = "HTML"
	// Markdown is Telegram's legacy Markdown, the Laravel package's default.
	Markdown ParseMode = "Markdown"
)

// Message is a Telegram notification. It is a text message unless one of
// File, MediaGroup, Location, Venue, Contact, Poll or Dice is set, and then
// Text is the file's caption.
type Message struct {
	Text      string    `json:"text,omitzero"`
	ParseMode ParseMode `json:"parse_mode,omitzero"`
	// Chunk sends text longer than MaxTextLength as several messages,
	// split at line breaks or spaces. The buttons go with the last one.
	Chunk bool `json:"chunk,omitzero"`
	// DisableLinkPreview hides the preview of the first link in the text.
	DisableLinkPreview bool `json:"disable_link_preview,omitzero"`

	File       *File     `json:"file,omitzero"`
	MediaGroup []Media   `json:"media_group,omitzero"`
	Location   *Location `json:"location,omitzero"`
	Venue      *Venue    `json:"venue,omitzero"`
	Contact    *Contact  `json:"contact,omitzero"`
	Poll       *Poll     `json:"poll,omitzero"`
	// Dice is an animated emoji with a random value: 🎲, 🎯, 🏀, ⚽, 🎳
	// or 🎰.
	Dice string `json:"dice,omitzero"`

	// Buttons is an inline keyboard under the message, Columns buttons in
	// a row (two when zero).
	Buttons []Button `json:"buttons,omitzero"`
	// Keyboard replaces the user's keyboard with these buttons until they
	// press one.
	Keyboard []KeyboardButton `json:"keyboard,omitzero"`
	Columns  int              `json:"columns,omitzero"`
	// ForceReply opens a reply to the message in the user's app.
	ForceReply bool `json:"force_reply,omitzero"`

	DisableNotification  bool   `json:"disable_notification,omitzero"`
	ProtectContent       bool   `json:"protect_content,omitzero"`
	MessageThreadID      int64  `json:"message_thread_id,omitzero"`
	BusinessConnectionID string `json:"business_connection_id,omitzero"`

	// To sends the message to this chat instead of the notifiable's.
	To string `json:"to,omitzero"`
	// Bot sends the message from another bot than TELEGRAM_BOT_TOKEN: the
	// one Config.Bots names so. A queued message stores the name, never the
	// token.
	Bot string `json:"bot,omitzero"`
	// Extra holds Bot API parameters that the fields don't cover, such as
	// "message_effect_id". They replace parameters of the same name.
	Extra map[string]any `json:"extra,omitzero"`
}

// Button is a button of an inline keyboard. It has a URL to open, data to
// send to your bot's callback query, or a Web App to open.
type Button struct {
	Text         string `json:"text"`
	URL          string `json:"url,omitzero"`
	CallbackData string `json:"callback_data,omitzero"`
	WebApp       string `json:"web_app,omitzero"`
}

// KeyboardButton is a button of the keyboard that replaces the user's. It
// sends its text, or the user's phone number or location.
type KeyboardButton struct {
	Text            string `json:"text"`
	RequestContact  bool   `json:"request_contact,omitzero"`
	RequestLocation bool   `json:"request_location,omitzero"`
}

// FileType is the kind of file, which decides how Telegram shows it.
type FileType string

// The file types.
const (
	Document  FileType = "document"
	Photo     FileType = "photo"
	Audio     FileType = "audio"
	Video     FileType = "video"
	Animation FileType = "animation"
	Voice     FileType = "voice"
	VideoNote FileType = "video_note"
	Sticker   FileType = "sticker"
)

// File is a file to send, from exactly one source: a URL that Telegram
// downloads, the FileID of a file Telegram already has, a Path on disk, or
// Contents in memory with a Filename.
//
// A queued notification reads Path on the queue worker, and stores Contents
// in the job, so prefer a URL or a FileID for large files.
type File struct {
	Type     FileType `json:"type,omitzero"`
	URL      string   `json:"url,omitzero"`
	FileID   string   `json:"file_id,omitzero"`
	Path     string   `json:"path,omitzero"`
	Contents []byte   `json:"contents,omitzero"`
	Filename string   `json:"filename,omitzero"`
}

// Media is a photo, video, audio file or document of a media group.
type Media struct {
	File
	Caption   string    `json:"caption,omitzero"`
	ParseMode ParseMode `json:"parse_mode,omitzero"`
}

// Location is a point on the map, or a live location that the bot updates
// for LivePeriod seconds.
type Location struct {
	Latitude             float64 `json:"latitude"`
	Longitude            float64 `json:"longitude"`
	HorizontalAccuracy   float64 `json:"horizontal_accuracy,omitzero"`
	LivePeriod           int     `json:"live_period,omitzero"`
	Heading              int     `json:"heading,omitzero"`
	ProximityAlertRadius int     `json:"proximity_alert_radius,omitzero"`
}

// Venue is a place with a name and an address.
type Venue struct {
	Latitude        float64 `json:"latitude"`
	Longitude       float64 `json:"longitude"`
	Title           string  `json:"title"`
	Address         string  `json:"address"`
	FoursquareID    string  `json:"foursquare_id,omitzero"`
	FoursquareType  string  `json:"foursquare_type,omitzero"`
	GooglePlaceID   string  `json:"google_place_id,omitzero"`
	GooglePlaceType string  `json:"google_place_type,omitzero"`
}

// Contact is a phone contact.
type Contact struct {
	PhoneNumber string `json:"phone_number"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name,omitzero"`
	VCard       string `json:"vcard,omitzero"`
}

// Poll is a poll, or a quiz with one correct answer.
type Poll struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	// IsAnonymous hides who voted. Nil means Telegram's default, anonymous.
	IsAnonymous           *bool `json:"is_anonymous,omitzero"`
	AllowsMultipleAnswers bool  `json:"allows_multiple_answers,omitzero"`
	// Quiz makes the poll a quiz whose answer is Options[CorrectOption].
	Quiz          bool `json:"quiz,omitzero"`
	CorrectOption int  `json:"correct_option,omitzero"`
	// Explanation is shown after a wrong answer to a quiz.
	Explanation string `json:"explanation,omitzero"`
	// OpenPeriod closes the poll this many seconds after it is sent, 5 to
	// 600. CloseDate closes it at a time instead.
	OpenPeriod int       `json:"open_period,omitzero"`
	CloseDate  time.Time `json:"close_date,omitzero"`
}

var diceEmoji = []string{"🎲", "🎯", "🏀", "⚽", "🎳", "🎰"}

// kind is the Bot API method that sends the message.
func (m Message) kind() (string, error) {
	var kinds []string
	for name, set := range map[string]bool{
		"sendFile":       m.File != nil,
		"sendMediaGroup": len(m.MediaGroup) > 0,
		"sendLocation":   m.Location != nil,
		"sendVenue":      m.Venue != nil,
		"sendContact":    m.Contact != nil,
		"sendPoll":       m.Poll != nil,
		"sendDice":       m.Dice != "",
	} {
		if set {
			kinds = append(kinds, name)
		}
	}

	switch len(kinds) {
	case 0:
		return "sendMessage", nil
	case 1:
		return kinds[0], nil
	}

	slices.Sort(kinds)

	return "", fmt.Errorf("telegram: a message is one kind of message, but this one sets the fields of %s", strings.Join(kinds, " and "))
}

// Validate checks the message against the Bot API's limits, so a message
// Telegram would refuse fails where it is built, not on the queue worker.
func (m Message) Validate() error {
	kind, err := m.kind()
	if err != nil {
		return err
	}

	if err := checkParseMode(m.ParseMode); err != nil {
		return err
	}
	if err := m.checkMarkup(kind); err != nil {
		return err
	}

	switch kind {
	case "sendMessage":
		switch length := textLength(m.Text); {
		case strings.TrimSpace(m.Text) == "":
			return errors.New("telegram: the message has no Text")
		case m.Chunk && m.ParseMode != "":
			return errors.New("telegram: a chunk could cut a formatted entity in two, so Chunk works only without a ParseMode")
		case length > MaxTextLength && !m.Chunk && m.ParseMode == "":
			return fmt.Errorf("telegram: the text is %d characters, but a message holds at most %d; set Chunk to send it as several messages", length, MaxTextLength)
		}

		return nil
	case "sendFile":
		return m.checkFile()
	case "sendMediaGroup":
		if m.Text != "" {
			return errors.New("telegram: a media group has no Text; give each Media its own Caption")
		}

		return checkMediaGroup(m.MediaGroup)
	}

	if m.Text != "" {
		return fmt.Errorf("telegram: %s has no caption, so the message can't have Text", kind)
	}

	switch kind {
	case "sendLocation":
		return m.Location.check()
	case "sendVenue":
		return m.Venue.check()
	case "sendContact":
		if m.Contact.PhoneNumber == "" || m.Contact.FirstName == "" {
			return errors.New("telegram: a contact needs a PhoneNumber and a FirstName")
		}
	case "sendPoll":
		return m.Poll.check()
	case "sendDice":
		if !slices.Contains(diceEmoji, m.Dice) {
			return fmt.Errorf("telegram: Dice is %q, but it must be one of %s", m.Dice, strings.Join(diceEmoji, " "))
		}
	}

	return nil
}

func (m Message) checkMarkup(kind string) error {
	if len(m.Buttons) > 0 && len(m.Keyboard) > 0 {
		return errors.New("telegram: a message has inline Buttons or a reply Keyboard, not both")
	}
	if m.Columns < 0 {
		return errors.New("telegram: Columns can't be negative")
	}
	if kind == "sendMediaGroup" && (len(m.Buttons) > 0 || len(m.Keyboard) > 0 || m.ForceReply) {
		return errors.New("telegram: a media group can't have buttons, a keyboard or a forced reply")
	}

	for _, b := range m.Buttons {
		actions := 0
		for _, set := range []bool{b.URL != "", b.CallbackData != "", b.WebApp != ""} {
			if set {
				actions++
			}
		}
		switch {
		case b.Text == "":
			return errors.New("telegram: every button needs Text")
		case actions != 1:
			return fmt.Errorf("telegram: the button %q needs exactly one of URL, CallbackData and WebApp", b.Text)
		case len(b.CallbackData) > 64:
			return fmt.Errorf("telegram: the button %q has %d bytes of CallbackData, but it holds at most 64", b.Text, len(b.CallbackData))
		}
	}

	for _, b := range m.Keyboard {
		if b.Text == "" {
			return errors.New("telegram: every keyboard button needs Text")
		}
	}

	return nil
}

func (m Message) checkFile() error {
	f := m.File
	if err := f.check(); err != nil {
		return err
	}

	switch f.fileType() {
	case Document, Photo, Audio, Video, Animation, Voice:
	case VideoNote, Sticker:
		if m.Text != "" {
			return fmt.Errorf("telegram: a %s has no caption, so the message can't have Text", f.fileType())
		}
	default:
		return fmt.Errorf("telegram: the file's Type is %q, which Telegram doesn't send", f.Type)
	}

	if length := textLength(m.Text); length > MaxCaptionLength {
		return fmt.Errorf("telegram: the caption is %d characters, but it holds at most %d", length, MaxCaptionLength)
	}

	return nil
}

func (f *File) fileType() FileType {
	if f.Type == "" {
		return Document
	}

	return f.Type
}

func (f *File) check() error {
	sources := 0
	for _, set := range []bool{f.URL != "", f.FileID != "", f.Path != "", f.Contents != nil} {
		if set {
			sources++
		}
	}
	if sources != 1 {
		return errors.New("telegram: a file needs exactly one of URL, FileID, Path and Contents")
	}
	if f.Contents != nil && f.Filename == "" {
		return errors.New("telegram: a file sent from Contents needs a Filename")
	}

	return nil
}

func (f *File) local() bool {
	return f.Path != "" || f.Contents != nil
}

func checkMediaGroup(group []Media) error {
	if len(group) < 2 || len(group) > 10 {
		return fmt.Errorf("telegram: a media group holds 2 to 10 files, but this one has %d", len(group))
	}

	types := map[FileType]bool{}
	for i, media := range group {
		if err := media.check(); err != nil {
			return fmt.Errorf("telegram: file %d of the media group: %w", i+1, err)
		}
		if err := checkParseMode(media.ParseMode); err != nil {
			return err
		}

		t := media.fileType()
		if t != Photo && t != Video && t != Audio && t != Document {
			return fmt.Errorf("telegram: a media group holds photos, videos, audio files and documents, but file %d is a %s", i+1, t)
		}
		if length := textLength(media.Caption); length > MaxCaptionLength {
			return fmt.Errorf("telegram: the caption of file %d is %d characters, but it holds at most %d", i+1, length, MaxCaptionLength)
		}
		types[t] = true
	}

	if (types[Audio] || types[Document]) && len(types) > 1 {
		return errors.New("telegram: a media group of audio files or documents can't mix in other types")
	}

	return nil
}

func (l *Location) check() error {
	if err := checkPoint(l.Latitude, l.Longitude); err != nil {
		return err
	}

	switch {
	case l.HorizontalAccuracy < 0 || l.HorizontalAccuracy > 1500:
		return errors.New("telegram: HorizontalAccuracy is 0 to 1500 meters")
	case l.LivePeriod != 0 && l.LivePeriod != 0x7FFFFFFF && (l.LivePeriod < 60 || l.LivePeriod > 86400):
		return errors.New("telegram: LivePeriod is 60 to 86400 seconds, or 0x7FFFFFFF for a location that stays live")
	case l.Heading < 0 || l.Heading > 360:
		return errors.New("telegram: Heading is 1 to 360 degrees")
	case l.ProximityAlertRadius < 0 || l.ProximityAlertRadius > 100000:
		return errors.New("telegram: ProximityAlertRadius is 1 to 100000 meters")
	}

	return nil
}

func (v *Venue) check() error {
	if err := checkPoint(v.Latitude, v.Longitude); err != nil {
		return err
	}
	if v.Title == "" || v.Address == "" {
		return errors.New("telegram: a venue needs a Title and an Address")
	}

	return nil
}

func checkPoint(latitude, longitude float64) error {
	if latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
		return fmt.Errorf("telegram: %v, %v is not a point on the map", latitude, longitude)
	}

	return nil
}

func (p *Poll) check() error {
	if length := textLength(p.Question); length < 1 || length > 300 {
		return errors.New("telegram: a poll's Question is 1 to 300 characters")
	}
	if len(p.Options) < 2 || len(p.Options) > 12 {
		return fmt.Errorf("telegram: a poll has 2 to 12 Options, but this one has %d", len(p.Options))
	}
	for _, option := range p.Options {
		if length := textLength(option); length < 1 || length > 100 {
			return fmt.Errorf("telegram: the poll option %q is not 1 to 100 characters", option)
		}
	}

	switch {
	case p.Quiz && (p.CorrectOption < 0 || p.CorrectOption >= len(p.Options)):
		return fmt.Errorf("telegram: the quiz's CorrectOption is %d, but it has %d Options", p.CorrectOption, len(p.Options))
	case p.Quiz && p.AllowsMultipleAnswers:
		return errors.New("telegram: a quiz has one correct answer, so it can't allow multiple answers")
	case !p.Quiz && (p.CorrectOption != 0 || p.Explanation != ""):
		return errors.New("telegram: only a quiz has a CorrectOption and an Explanation")
	case textLength(p.Explanation) > 200:
		return errors.New("telegram: a quiz's Explanation holds at most 200 characters")
	case p.OpenPeriod != 0 && (p.OpenPeriod < 5 || p.OpenPeriod > 600):
		return errors.New("telegram: a poll's OpenPeriod is 5 to 600 seconds")
	case p.OpenPeriod != 0 && !p.CloseDate.IsZero():
		return errors.New("telegram: a poll closes after an OpenPeriod or at a CloseDate, not both")
	}

	return nil
}

func checkParseMode(mode ParseMode) error {
	switch mode {
	case "", MarkdownV2, HTML, Markdown:
		return nil
	}

	return fmt.Errorf("telegram: the parse mode is %q, but it must be MarkdownV2, HTML or Markdown", mode)
}

// textLength is the length of s as Telegram counts it, in UTF-16 code units,
// so an emoji outside the Basic Multilingual Plane counts twice.
func textLength(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}

	return n
}

// chunks splits text into parts of at most limit UTF-16 code units, at the
// last line break or space of each part when there is one.
func chunks(text string, limit int) []string {
	var parts []string
	for textLength(text) > limit {
		// end is the byte offset where the part would end at the limit.
		end, n := 0, 0
		for i, r := range text {
			if n+utf16.RuneLen(r) > limit {
				end = i
				break
			}
			n += utf16.RuneLen(r)
		}

		part := text[:end]
		if cut := strings.LastIndexAny(part, "\n "); cut > 0 {
			parts = append(parts, part[:cut])
			text = text[cut+1:]

			continue
		}
		parts = append(parts, part)
		text = text[end:]
	}

	return append(parts, text)
}
