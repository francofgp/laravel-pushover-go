package pushover

import (
	"context"
	"errors"
	"log/slog"

	"go.laravel.com/event"
	"go.laravel.com/notification"
)

// Notifiable receives Pushover messages at a [Receiver]. Returning the zero
// Receiver skips Pushover for the notifiable, as a falsy route does in PHP.
type Notifiable interface {
	PushoverRoute() Receiver
}

// Channel delivers [Message] values to each notifiable's
// [Notifiable.PushoverRoute]. It is the PHP package's PushoverChannel, and
// [Package] registers it as "pushover".
//
// When Pushover can't be reached, Channel dispatches [NotificationFailed]
// instead of failing, as PHP dispatches NotificationFailed.
//
// Channel reads its settings from the installed [Package]: install
// pushover.New() rather than adding Channel to [go.laravel.com.Options]
// NotificationChannels, since sending through Channel without the Package
// panics.
var Channel = notification.NewChannel("pushover", Notifiable.PushoverRoute, send)

// NotificationFailed reports a message that couldn't be sent because the
// request to Pushover failed without an answer, such as when the host can't be
// reached. [Channel] dispatches it in place of PHP's NotificationFailed, which
// Laravel for Go doesn't have:
//
//	laravel.Listen(func(ctx context.Context, e pushover.NotificationFailed) error {
//		slog.WarnContext(ctx, "Pushover message failed", "receiver", e.Receiver, "error", e.Err)
//		return nil
//	})
//
// Register the listener in the application's listeners, such as
// listeners.All in bootstrap/app.go. A listener that returns an error fails
// the send, and a queued notification is then retried; otherwise a queued
// notification isn't retried after a failed connection, as in PHP. Inside a
// database transaction, the listener runs once the transaction commits.
//
// Log the event itself or its Receiver: both redact the receiver's token as
// slog values. The Receiver's JSON, which queued notifications store, holds
// the token.
type NotificationFailed struct {
	// Receiver is who the message was for.
	Receiver Receiver
	// Message is the message that wasn't sent.
	Message Message
	// Err is a *CommunicationError, with the message PHP gives the event.
	Err error
}

// LogValue logs the event with the receiver's token redacted.
func (e NotificationFailed) LogValue() slog.Value {
	attrs := []slog.Attr{slog.Any("receiver", e.Receiver), slog.Any("message", e.Message)}
	if e.Err != nil {
		attrs = append(attrs, slog.String("error", e.Err.Error()))
	}

	return slog.GroupValue(attrs...)
}

// send sends message to receiver as PHP's PushoverChannel::send does.
func send(ctx context.Context, receiver Receiver, message Message) error {
	if receiver.kind == plainKey && len(receiver.key) != 30 {
		return ErrWrongKeyLength
	}
	if err := message.Validate(); err != nil {
		return err
	}
	token := From(ctx).Config().Token
	if token == "" && receiver.applicationToken() == "" {
		return ErrMissingToken
	}

	_, err := NewClient(token).Send(ctx, append(message.params(), receiver.params()...)...)
	if communication, ok := errors.AsType[*CommunicationError](err); ok {
		return event.Dispatch(ctx, NotificationFailed{Receiver: receiver, Message: message, Err: communication})
	}

	return err
}
