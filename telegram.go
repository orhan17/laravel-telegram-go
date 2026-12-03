// Package telegram sends Laravel Go notifications through a Telegram bot. It
// is a port of laravel-notification-channels/telegram: text with buttons and
// keyboards, files, media groups, locations, venues, contacts, polls and
// dice, plus a client for any other Bot API method.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.laravel.com"
)

// DefaultBaseURL is the Bot API server. A local Bot API server, which takes
// larger files, has its own.
const DefaultBaseURL = "https://api.telegram.org"

// Config is the package's configuration. Register fills it from the
// environment, then applies the functions passed to [New].
type Config struct {
	// Token is the bot's token from @BotFather. TELEGRAM_BOT_TOKEN sets it.
	Token string
	// BaseURL is the Bot API server. TELEGRAM_API_BASE_URL sets it.
	BaseURL string
	// MaxRetryAfter is the longest wait the client accepts when Telegram
	// answers 429 Too Many Requests. It waits once and tries again; a
	// longer wait fails the send, so a queued notification retries later.
	MaxRetryAfter time.Duration
	// Bots are the tokens of other bots, by the names a Message's Bot
	// field gives.
	Bots map[string]string
}

// Telegram is the package. Install it with laravel.Options.Packages.
type Telegram struct {
	configure []func(cfg *Config)
	cfg       Config
	transport http.RoundTripper
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment.
func New(configure ...func(cfg *Config)) *Telegram {
	return &Telegram{configure: configure}
}

// Register reads the configuration and registers the telegram notification
// channel.
func (t *Telegram) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Token:         env.String("TELEGRAM_BOT_TOKEN", ""),
		BaseURL:       env.String("TELEGRAM_API_BASE_URL", DefaultBaseURL),
		MaxRetryAfter: time.Minute,
	}
	for _, configure := range t.configure {
		configure(&cfg)
	}

	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.Token != "" && !validToken(cfg.Token) {
		return errors.New("telegram: TELEGRAM_BOT_TOKEN doesn't look like a bot token, which is the bot's ID, a colon and a secret")
	}

	for name, token := range cfg.Bots {
		if !validToken(token) {
			return fmt.Errorf("telegram: the token of the bot %q in Config.Bots doesn't look like a bot token", name)
		}
	}

	t.cfg = cfg
	t.transport = tokenTransport{next: defaultTransport()}

	app.Services(t)
	app.NotificationChannels(Channel)

	return nil
}

// Config returns the configuration the package registered with.
func (t *Telegram) Config() Config {
	return t.cfg
}

var tokenPattern = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)

func validToken(token string) bool {
	return tokenPattern.MatchString(token)
}

func from(ctx context.Context) *Telegram {
	return laravel.ServicesOf[*Telegram](ctx)
}

var _ laravel.Package = (*Telegram)(nil)

// defaultTransport returns a copy of http.DefaultTransport, which a program
// may have replaced with a RoundTripper of its own.
func defaultTransport() http.RoundTripper {
	if transport, ok := http.DefaultTransport.(*http.Transport); ok {
		return transport.Clone()
	}

	return http.DefaultTransport
}
