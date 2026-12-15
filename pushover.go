// Package pushover sends Pushover notifications (https://pushover.net) from
// Laravel for Go. It is a port of laravel-notification-channels/pushover 6.0.0.
//
// Install the package in bootstrap/app.go and put the application token in
// PUSHOVER_TOKEN:
//
//	Packages: []laravel.Package{pushover.New()},
//
// A notifiable says where it receives messages with a PushoverRoute method,
// and a notification adds a [Message] to its channels:
//
//	func (u *User) PushoverRoute() pushover.Receiver {
//		return pushover.Key(u.PushoverKey)
//	}
//
//	func (n InvoicePaid) Messages(user *models.User) (notification.Messages, error) {
//		return notification.Messages{
//			Channels: []any{pushover.Message{Content: "The invoice has been paid.", Title: "Invoice paid"}},
//		}, nil
//	}
package pushover

import (
	"context"
	"log/slog"

	laravel "go.laravel.com"
)

// Config is the package's settings, PHP's services.pushover.
type Config struct {
	// Token is the application token messages are sent with, unless the
	// receiver has its own. PUSHOVER_TOKEN sets it.
	Token string
}

// String describes the settings with the token redacted.
func (c Config) String() string {
	if c.Token == "" {
		return "{Token: }"
	}

	return "{Token: [redacted]}"
}

// Package installs the Pushover notification channel in an application, as
// PHP's PushoverServiceProvider does. Create one with [New].
type Package struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: configure}
}

// From returns the Package that ctx's application installed. It panics if the
// application didn't install it.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}

// Register installs [Channel] and reads PUSHOVER_TOKEN. The application starts
// without a token, since a receiver can bring its own.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := Config{Token: app.Env().String("PUSHOVER_TOKEN", "")}
	for _, change := range p.configure {
		change(&cfg)
	}
	p.cfg = cfg

	app.Services(p)
	app.NotificationChannels(Channel)

	return nil
}

var _ laravel.Package = (*Package)(nil)

// Config returns the package's settings.
func (p *Package) Config() Config {
	return p.cfg
}

// LogValue logs the settings with the token redacted.
func (c Config) LogValue() slog.Value {
	return slog.StringValue(c.String())
}
