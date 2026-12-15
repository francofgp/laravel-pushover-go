<div align="center">

# Pushover for Laravel for Go

**Send [Pushover](https://pushover.net) notifications from [Laravel for Go](https://go.laravel.com).**<br>
A direct port of [`laravel-notification-channels/pushover`](https://github.com/laravel-notification-channels/pushover) 6.0.0.

[![CI](https://img.shields.io/github/actions/workflow/status/francofgp/laravel-pushover-go/ci.yml?branch=main&label=CI&logo=githubactions&logoColor=white)](https://github.com/francofgp/laravel-pushover-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/francofgp/laravel-pushover-go.svg)](https://pkg.go.dev/github.com/francofgp/laravel-pushover-go)
[![Laravel for Go 0.3](https://img.shields.io/badge/Laravel%20for%20Go-0.3-FF2D20?logo=laravel&logoColor=white)](https://go.laravel.com)
[![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](#compatibility)
<br>
[![PHP parity](https://img.shields.io/badge/PHP%20parity-32%20abilities%20%C2%B7%2021%20fixtures-777BB4?logo=php&logoColor=white)](parity.toml)
[![Package port directory](https://img.shields.io/badge/package--port-ported-2ea44f)](https://package-port.laravel.cloud/?q=pushover)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/francofgp/laravel-pushover-go/badge)](https://scorecard.dev/viewer/?uri=github.com/francofgp/laravel-pushover-go)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE.md)

</div>

---

```go
func (n InvoicePaid) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{pushover.Message{
			Content:  "The invoice has been paid.",
			Title:    "Invoice paid",
			Priority: pushover.PriorityHigh,
			URL:      "https://example.com/invoices",
			URLTitle: "Go to your invoices",
		}},
	}, nil
}
```

## Why this package

- **Same behavior as the PHP package.** The same parameters, in the same order and with the same values, sent as
  `multipart/form-data` like PHP sends them, and the same error messages. CI regenerates 21
  [fixtures](compat/cases.json) with the PHP package and checks the port against them;
  [`parity.toml`](parity.toml) lists every ability of the PHP package with the test that covers it.
- **Feels like Laravel for Go.** A `notification.Channel`, a `PushoverRoute` method on the notifiable, a message
  struct like the framework's own, and a package that reads `PUSHOVER_TOKEN`.
- **Every Pushover feature.** HTML and monospace text, titles, URLs, sounds, priorities with emergency retries,
  callbacks, time to live, devices, group keys, per-user application tokens and image attachments.
- **Safe on the queue.** Queued notifications retry server errors and give up on refusals, wrong keys and a
  missing token; an emergency message without its retry and expiry times fails before anything is sent or queued.
  As in PHP, a failed connection is reported with an event instead of being retried.
- **Tested on real devices.** Sent to Android from the PHP package and from this package, side by side.

## Contents

- [Installation](#installation)
- [Usage](#usage) · [Receivers](#receivers) · [Message fields](#message-fields) · [Priorities](#priorities) · [Images](#images)
- [Errors and failures](#errors-and-failures) · [Testing](#testing) · [The API client](#the-api-client)
- [Moving from PHP](#moving-from-php) · [Differences from the PHP package](#differences-from-the-php-package)
- [Compatibility](#compatibility) · [Contributing](#contributing) · [Credits](#credits)

## Installation

```shell
go get github.com/francofgp/laravel-pushover-go
```

Install the package in `bootstrap/app.go` (the channel needs it, so don't add `pushover.Channel` to
`NotificationChannels` on its own):

```go
import pushover "github.com/francofgp/laravel-pushover-go"

func Options() laravel.Options {
	return laravel.Options{
		// ...
		Packages: []laravel.Package{pushover.New()},
	}
}
```

[Register an application](https://pushover.net/apps/build) on Pushover and put its API token in `.env`:

```ini
PUSHOVER_TOKEN=azGDORePK8gMaC0QOYAMyEEuzJnyUi
```

## Usage

**1. Build the message** in your notification's `Messages` method:

```go
package notifications

import (
	"go.laravel.com/notification"

	pushover "github.com/francofgp/laravel-pushover-go"

	"app/models"
)

type InvoicePaid struct{}

func (n InvoicePaid) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{pushover.Message{
			Content:  "The invoice has been paid.",
			Title:    "Invoice paid",
			Sound:    "incoming",
			Priority: pushover.PriorityLow,
			URL:      "http://example.com/invoices",
			URLTitle: "Go to your invoices",
		}},
	}, nil
}
```

**2. Tell Laravel where the notifiable receives it.** Usually a `User` with a `pushover_key` column. Add it with
`laravel make:migration add_pushover_key_to_users_table`:

```go
func addPushoverKeyToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("pushover_key").Default("")
	})
}
```

Then add the field and the route to the model:

```go
// models/user.go
type User struct {
	// ...
	PushoverKey string `json:"-"`
}

func (u User) PushoverRoute() pushover.Receiver {
	return pushover.Key(u.PushoverKey)
}
```

A key given to `Key` must be 30 characters long, as Pushover's keys are. An empty key or `"0"` returns the zero
`Receiver`, which skips Pushover for that user.

**3. Send or queue it:**

```go
err := notification.Queue(r, notifications.InvoicePaid{}, models.CurrentUser(r)) // or &user
```

The recipient's type is the one `Messages` takes, here `*models.User`. `Queue` sends from a queue worker, so run
`laravel queue:work`, or call `notification.Send` to send right away.

To notify someone who isn't a model, give a notification a `Messages(notification.Routes)` method and send it to
`notification.Routes{"pushover": pushover.Key(key)}`.

### Receivers

```go
// Specific devices
pushover.UserKey("pushover-key").ToDevice("iphone").ToDevice("desktop")
pushover.UserKey("pushover-key").ToDevices("iphone", "desktop")

// The user's own application token instead of PUSHOVER_TOKEN
pushover.UserKey("pushover-key").Token("app-token")

// A delivery group
pushover.GroupKey("pushover-group-key")
```

Each method returns a changed copy. `ToDevices` puts its devices before the ones already added, as PHP's
`toDevice` does with an array. `UserKey` and `GroupKey` don't check the key's length, as in PHP.

### Message fields

| Field | Description |
| --- | --- |
| `Content` | The message text. |
| `Format` | `FormatPlain` (the default), [`FormatHTML`](https://pushover.net/api#html) or `FormatMonospace`. |
| `Title` | The message title. |
| `Time` | The time shown for the message, a `time.Time`. |
| `URL`, `URLTitle` | A [supplementary URL](https://pushover.net/api#urls) and its title. |
| `Sound` | The [notification sound](https://pushover.net/api#sounds). |
| `Image` | A path or URL of an image to attach. See [Images](#images). |
| `Priority` | A [`Priority`](#priorities). |
| `Retry`, `Expire` | How often an emergency message repeats until acknowledged, and for how long. |
| `Callback` | A public URL Pushover calls when the user acknowledges an emergency message. |
| `TTL` | The [time to live](https://pushover.net/api#ttl). Pushover ignores it for emergency messages. |

A field left empty is sent empty, as PHP sends `null`, and Pushover ignores it; an empty `Image` isn't sent.
`Retry`, `Expire` and `TTL` are `time.Duration` values, sent in whole seconds. A queued message is stored as JSON,
which can't hold invalid UTF-8: queueing such a message fails, while sending it right away doesn't.

### Priorities

```go
high := pushover.Message{Content: "Disk almost full", Priority: pushover.PriorityHigh}
emergency := pushover.Message{Content: "Server down", Priority: pushover.PriorityEmergency, Retry: time.Minute, Expire: time.Hour}
```

`PriorityLowest`, `PriorityLow`, `PriorityNormal`, `PriorityHigh` and `PriorityEmergency` are Pushover's -2 to 2.
The zero `Priority` leaves it unset. `PriorityEmergency` needs `Retry` and `Expire`: without them, sending or
queueing fails with `ErrEmergencyRequiresRetryAndExpire` before anything is sent.

### Images

`Image` takes a path, read from the application's base path when it's relative, or an `http`/`https` URL. When
the image can't be read, is larger than 2.5 MB or isn't an image, the message is sent without it, as in PHP.

Your server reads the file or downloads the URL, following redirects, as PHP does: don't build `Image` from input
you don't trust, or a user could attach your server's files or internal URLs to the message. A download stops at
2.5 MB or after 30 seconds.

### Errors and failures

| What happens | Result |
| --- | --- |
| Pushover answers 4xx or 5xx | The send fails with a `*pushover.RejectedError`, listing Pushover's `Errors`. A queued notification gives up on a 4xx (other than 408, 409 and 429) and retries a 5xx. |
| Pushover can't be reached | The channel dispatches `pushover.NotificationFailed` instead of failing, as PHP dispatches `NotificationFailed`. A queued notification isn't retried: a listener can queue it again. |
| No `PUSHOVER_TOKEN` and no receiver token | The send fails with `pushover.ErrMissingToken` before calling Pushover, and isn't retried. |
| A key given to `Key` that isn't 30 characters long | The send fails with `pushover.ErrWrongKeyLength` before calling Pushover, and isn't retried. |

Listen for it in `listeners/listeners.go`:

```go
var All = []laravel.Listener{
	laravel.Listen(func(ctx context.Context, e pushover.NotificationFailed) error {
		slog.WarnContext(ctx, "Pushover message failed", "receiver", e.Receiver, "error", e.Err)
		return nil
	}),
}
```

<details>
<summary>More about failures</summary>

- As in PHP, if a failure listener returns an error, the send fails with it, and a queued notification is retried.
- `Receiver` and the event redact the receiver's token in `%v`, `%#v` and as slog values, so log `e.Receiver` or
  the event. Don't log a `Receiver` as JSON: that's what queued notifications store, token included.
- When you send it, Laravel for Go wraps the error with the notification and the channel, as in
  `notification: notifications.InvoicePaid on pushover: Pushover responded with an error (400): …`; an invalid message
  reads `…: the pushover message: …`, and a queue worker logs the error itself. Use `errors.Is` and `errors.As` to
  tell them apart.
- Inside a database transaction, the listener runs once the transaction commits, so its error doesn't fail the
  send, and a rollback drops the event.

</details>

### Testing

`notificationtest` records the message instead of sending it:

```go
sent := notificationtest.New(client)

// ...

sent.AssertSentTo(user, func(paid notificationtest.Sent[notifications.InvoicePaid]) bool {
	message, ok := paid.Message[pushover.Message]()
	return ok && message.Title == "Invoice paid"
})
```

To check the request itself, fake Pushover's API with `httpclienttest`:
`httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.JSON(map[string]any{"status": 1}))`.

### The API client

`Client` is what the channel uses (PHP's `Pushover`). Call it to send parameters of your own:

```go
_, err := pushover.NewClient(token).Send(ctx,
	pushover.Param{Name: "user", Value: userKey},
	pushover.Param{Name: "message", Value: "Backup finished"},
)
```

## Moving from PHP

| PHP | Go |
| --- | --- |
| `'pushover' => ['token' => env('…')]` in `config/services.php` | `PUSHOVER_TOKEN`, read by `pushover.New()` |
| `via()` returns `[PushoverChannel::class]` and `toPushover()` builds the message | `Messages` puts a `pushover.Message` in `Channels` |
| `routeNotificationForPushover()` returns a key or a `PushoverReceiver` | `PushoverRoute()` returns `pushover.Key(key)` or a `pushover.Receiver` |
| `PushoverMessage::create('…')->title('…')->lowPriority()` | `pushover.Message{Content: "…", Title: "…", Priority: pushover.PriorityLow}` |
| `new PushoverMessage('…')`, `->content('…')` | `Content: "…"` |
| `->plain()`, `->html()`, `->monospace()` | `Format: pushover.FormatPlain` (the zero value), `pushover.FormatHTML`, `pushover.FormatMonospace` |
| `->lowestPriority()`, `->lowPriority()`, `->normalPriority()`, `->highPriority()` | `Priority: pushover.PriorityLowest`, `PriorityLow`, `PriorityNormal`, `PriorityHigh` |
| `->emergencyPriority(60, 600)`, `->priority(PushoverMessage::EMERGENCY_PRIORITY, 60, 600)` | `Priority: pushover.PriorityEmergency, Retry: time.Minute, Expire: 10 * time.Minute` |
| `->time(123456789)`, `->time($carbon)` | `Time: time.Unix(123456789, 0)`, `Time: t` |
| `->url('…')`, `->url('…', '…')`, `->sound('…')`, `->image('…')`, `->callback('…')`, `->ttl(3600)` | `URL: "…"`, `URL: "…", URLTitle: "…"`, `Sound: "…"`, `Image: "…"`, `Callback: "…"`, `TTL: time.Hour` |
| `PushoverReceiver::withUserKey('…')->toDevice(['…'])->withApplicationToken('…')` | `pushover.UserKey("…").ToDevices("…").Token("…")` |
| `PushoverReceiver::withGroupKey('…')->toDevice('…')` | `pushover.GroupKey("…").ToDevice("…")` |
| `Pushover` (the API client) | `pushover.Client` |
| `CouldNotSendNotification` | `*pushover.RejectedError` (Pushover's error answer) or `pushover.ErrWrongKeyLength` |
| `ServiceCommunicationError` | `*pushover.CommunicationError` |
| `EmergencyNotificationRequiresRetryAndExpire` | `pushover.ErrEmergencyRequiresRetryAndExpire` |
| `TypeError` without `services.pushover.token` | `pushover.ErrMissingToken` |
| `NotificationFailed` listener | `pushover.NotificationFailed` listener |
| `Notification::route('pushover', $key)` | `notification.Routes{"pushover": pushover.Key(key)}` |

## Differences from the PHP package

<details>
<summary>Every deliberate difference, also listed in <code>parity.toml</code> as <code>diverged</code></summary>

- **Failure event.** Laravel for Go has no `NotificationFailed` event, so the channel dispatches its own
  `pushover.NotificationFailed`, with the receiver, the message and the error.
- **Errors don't name the notifiable.** A Laravel for Go channel receives the route and the message, not the
  notifiable, so `… for notifiable 'App\Models\User' with id '1': …` reads `Pushover responded with an error (400): …`,
  and a wrong key gets the message PHP gives an anonymous notifiable.
- **Retries.** Laravel for Go can tell the queue that an error is final, so a queued notification isn't retried
  after a 4xx (other than 408, 409 and 429), a wrong key or a missing token. PHP's queue retries them.
- **A message struct.** `pushover.Message` is a struct whose fields are PHP's public properties, as Laravel for Go's
  own messages are, instead of a builder. `Format` and `Priority` types take the integer constants' place, and the
  shortcuts (`lowPriority()`, `html()`…) are their values.
- **Emergency check.** PHP throws `EmergencyNotificationRequiresRetryAndExpire` from `priority()`;
  `Message.Validate` returns `ErrEmergencyRequiresRetryAndExpire`, with the same message, and Laravel calls it before
  it sends or queues anything. So it comes before the key check: a message that has both problems fails with the
  emergency error, where PHP reports the key.
- **Durations.** `Retry`, `Expire` and `TTL` are `time.Duration` values, sent in whole seconds, and one under a
  second isn't sent. So PHP's `ttl(0)` and an emergency priority with a retry or expiry of `0`, which PHP sends as
  `0`, have no counterpart: the emergency fails `Validate`.
- **Names.** The channel is `pushover.Channel` (PHP's `PushoverChannel`), the client `pushover.Client` (PHP's
  `Pushover`) and the receiver `pushover.Receiver`, with `Key` for a key given as a string, `UserKey`, `GroupKey`,
  `ToDevice`, `ToDevices` (PHP's array) and `Token` (PHP's `withApplicationToken`).
- **Errors.** `*RejectedError` for Pushover's error answers, `ErrWrongKeyLength` for a wrong key (both PHP's
  `CouldNotSendNotification`), and `*CommunicationError` for PHP's `ServiceCommunicationError`, with PHP's messages.
  When an error answer's `errors` isn't a list, PHP throws a `TypeError`; the port returns a `*RejectedError`
  without them, and lists an error that isn't text as JSON. `*CommunicationError` always reads `0 - …`, the code
  PHP's connection errors have.
- **Token.** PHP reads `services.pushover.token` and fails with a `TypeError` when it's missing, even if the receiver
  has a token. The port reads `PUSHOVER_TOKEN`, accepts a receiver's token alone, and fails with `ErrMissingToken`
  when there's neither.
- **Images.** PHP reads a relative path from the working directory and uses `exif_imagetype`; the port reads it from
  the application's base path and detects the same types from the file's first bytes, except WBMP and XBM. PHP
  downloads a URL three times; the port downloads it once, streamed and abandoned past 2.5 MB. Only `http` and
  `https` URLs work: PHP's `file_get_contents` also reads `file:`, `data:` and `ftp:` URLs.
- **No discovery or published config.** The application lists `pushover.New()` in `bootstrap/app.go`, and can
  change the settings with `pushover.New(func(cfg *pushover.Config) { … })`.

</details>

## Compatibility

| laravel-pushover-go | Laravel for Go | Go | PHP package |
| --- | --- | --- | --- |
| 0.1 | 0.3 | 1.27 or later | 6.0.0 |

The package follows Laravel for Go's releases: a nightly job tests it against the framework's development branch.
See the [changelog](CHANGELOG.md) for what changed. There's also a [Rust port](https://github.com/francofgp/laravel-pushover-rust)
for Laravel for Rust.

## Contributing

Pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for the checks to run and how the PHP fixtures
work. Report vulnerabilities privately, as [SECURITY.md](SECURITY.md) explains.

## Credits

- [Casper Boone](https://github.com/casperboone), [Kevin Woblick](https://github.com/kovah) and the
  [contributors](https://github.com/laravel-notification-channels/pushover/graphs/contributors) of the PHP package
- [Franco Giuliano Pértile](https://github.com/francofgp), the Go port

This is a community port, not affiliated with the Laravel Notification Channels organization.

## License

The MIT License (MIT). See [LICENSE.md](LICENSE.md).
