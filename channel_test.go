package pushover_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/eventtest"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"

	pushover "github.com/francofgp/laravel-pushover-go"
)

func TestItCanSendAMessageToPushover(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	if err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(key)}); err != nil {
		t.Fatal(err)
	}
	sent := posts.only()
	if got, _ := sent.field("user"); got != key {
		t.Errorf("user = %q, want %q", got, key)
	}
	if got, _ := sent.field("token"); got != globalToken {
		t.Errorf("token = %q, want %q", got, globalToken)
	}
}

func TestItCanSendAMessageToPushoverUsingAPushoverReceiver(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	if err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.UserKey(key).ToDevice("iphone").ToDevice("desktop")}); err != nil {
		t.Fatal(err)
	}
	sent := posts.only()
	if got, _ := sent.field("user"); got != key {
		t.Errorf("user = %q, want %q", got, key)
	}
	if got, _ := sent.field("device"); got != "iphone,desktop" {
		t.Errorf("device = %q, want iphone,desktop", got)
	}
}

func TestItFiresANotificationFailedEventWhenTheCommunicationWithPushoverFailed(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.FailedConnection())
	events := eventtest.New(client)
	receiver := pushover.Key(key)
	message := pushover.Message{Content: "text", Title: "title"}

	if err := notification.Send(client.Context(), alert{message}, user{receiver}); err != nil {
		t.Fatalf("Send returned %v, want nil: the failure is reported by the event", err)
	}
	events.AssertDispatchedTimes[pushover.NotificationFailed](1)
	events.AssertDispatched(func(e pushover.NotificationFailed) bool {
		_, communication := errors.AsType[*pushover.CommunicationError](e.Err)
		return e.Receiver == receiver && e.Message == message && communication &&
			strings.HasPrefix(e.Err.Error(), "The communication with Pushover failed because `0 - ")
	})
}

func TestAFailingListenerFailsTheSend(t *testing.T) {
	failed := errors.New("the listener failed")
	client, _ := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Listeners = append(options.Listeners, laravel.Listen(func(context.Context, pushover.NotificationFailed) error { return failed }))
	}))
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.FailedConnection())

	err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(key)})
	if !errors.Is(err, failed) {
		t.Errorf("Send returned %v, want the listener's error", err)
	}
}

func TestItDoesNotSendAMessageWhenNotifiableDoesNotHaveARoute(t *testing.T) {
	for _, receiver := range []pushover.Receiver{{}, pushover.Key(""), pushover.Key("0")} {
		client, _ := newApp(t)
		http := httpclienttest.New(client)

		if err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{receiver}); err != nil {
			t.Fatal(err)
		}
		http.AssertNothingSent()
	}
}

func TestAPlainKeyMustBe30BytesLong(t *testing.T) {
	for _, plain := range []string{"too-short", key + "x", strings.Repeat("é", 30)} {
		client, _ := newApp(t)
		http := httpclienttest.New(client)

		err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(plain)})
		if !errors.Is(err, pushover.ErrWrongKeyLength) {
			t.Errorf("a key of %d bytes returned %v, want ErrWrongKeyLength", len(plain), err)
		}
		if err != nil && !strings.HasSuffix(err.Error(), "Pushover key has wrong length. It needs to be 30 characters long.") {
			t.Errorf("the error reads %q", err)
		}
		http.AssertNothingSent()
	}
}

func TestTheLengthCountsBytesLikeStrlen(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.Status(200))

	if err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(strings.Repeat("é", 15))}); err != nil {
		t.Fatal(err)
	}
	posts.only()
}

func TestAReceiverBuiltWithAConstructorSkipsTheLengthCheck(t *testing.T) {
	for _, receiver := range []pushover.Receiver{pushover.UserKey("short"), pushover.GroupKey("short"), pushover.UserKey("")} {
		client, posts := newApp(t)
		httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.Status(200))

		if err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{receiver}); err != nil {
			t.Fatal(err)
		}
		if got, _ := posts.only().field("user"); got != receiver.Key() {
			t.Errorf("user = %q, want %q", got, receiver.Key())
		}
	}
}

func TestAnErrorResponseFailsTheSend(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.JSON(map[string]any{"errors": []string{"user identifier is invalid"}, "status": 0}).WithStatus(400))
	events := eventtest.New(client)

	err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(key)})
	if rejected, ok := errors.AsType[*pushover.RejectedError](err); !ok || rejected.Status != 400 || !rejected.Permanent() {
		t.Fatalf("Send returned %v, want a permanent *RejectedError", err)
	}
	if !strings.HasSuffix(err.Error(), "Pushover responded with an error (400): user identifier is invalid") {
		t.Errorf("the error reads %q", err)
	}
	events.AssertNotDispatched[pushover.NotificationFailed]()
}

func TestWithoutATokenTheSendFailsBeforeCallingPushover(t *testing.T) {
	client, _ := newApp(t, laraveltest.Env(map[string]string{"PUSHOVER_TOKEN": ""}))
	http := httpclienttest.New(client)

	err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(key).Token("0")})
	if !errors.Is(err, pushover.ErrMissingToken) {
		t.Errorf("Send returned %v, want ErrMissingToken", err)
	}
	http.AssertNothingSent()
}

func TestTheReceiverTokenIsEnoughWithoutAConfiguredOne(t *testing.T) {
	client, posts := newApp(t, laraveltest.Env(map[string]string{"PUSHOVER_TOKEN": ""}))
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.Status(200))

	if err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(key).Token("receiver-token")}); err != nil {
		t.Fatal(err)
	}
	sent := posts.only()
	if sent.Fields[0] != (pushover.Param{Name: "token", Value: "receiver-token"}) {
		t.Errorf("the first field is %v, want the receiver's token", sent.Fields[0])
	}
}

func TestAnEmergencyMessageWithoutRetryAndExpireFailsBeforeSending(t *testing.T) {
	client, _ := newApp(t)
	http := httpclienttest.New(client)

	err := notification.Send(client.Context(), alert{pushover.Message{Content: "text", Priority: pushover.PriorityEmergency, Retry: time.Minute}}, user{pushover.Key(key)})
	if !errors.Is(err, pushover.ErrEmergencyRequiresRetryAndExpire) {
		t.Errorf("Send returned %v, want ErrEmergencyRequiresRetryAndExpire", err)
	}
	http.AssertNothingSent()
}

func TestTheNotificationFakeRecordsTheMessage(t *testing.T) {
	client, _ := newApp(t)
	notifications := notificationtest.New(client)
	someone := user{pushover.Key(key)}

	if err := notification.Send(client.Context(), alert{pushover.Message{Content: "text", Title: "Invoice paid"}}, someone); err != nil {
		t.Fatal(err)
	}
	notifications.AssertSentTo(someone, func(sent notificationtest.Sent[alert]) bool {
		message, ok := sent.Message[pushover.Message]()
		return ok && message.Title == "Invoice paid"
	})
}

// onDemand is a notification for notification.Routes.
type onDemand struct{}

func (onDemand) Messages(notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{pushover.Message{Content: "Deploy finished"}}}, nil
}

func TestAnOnDemandNotificationTakesAReceiver(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.Status(200))

	if err := notification.Send(client.Context(), onDemand{}, notification.Routes{"pushover": pushover.Key(key)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := posts.only().field("message"); got != "Deploy finished" {
		t.Errorf("message = %q", got)
	}

	err := notification.Send(client.Context(), onDemand{}, notification.Routes{"pushover": pushover.Key("too-short")})
	if err == nil || !strings.HasSuffix(err.Error(), ": Pushover key has wrong length. It needs to be 30 characters long.") {
		t.Errorf("Send returned %v, want PHP's message for an anonymous notifiable", err)
	}
}

func TestARequestTheFakeDoesntAnswerFailsTheNotification(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).PreventStrayRequests()
	events := eventtest.New(client)

	if err := notification.Send(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(key)}); err == nil {
		t.Error("Send returned nil for a request the fake didn't answer")
	}
	events.AssertNotDispatched[pushover.NotificationFailed]()
}

func TestTheFailureEventHidesTheReceiverTokenInLogs(t *testing.T) {
	e := pushover.NotificationFailed{
		Receiver: pushover.UserKey(key).Token("secret-receiver-token"),
		Message:  pushover.Message{Content: "text"},
		Err:      &pushover.CommunicationError{Err: errors.New("no route to host")},
	}
	for _, handler := range []func(w io.Writer) slog.Handler{
		func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) },
		func(w io.Writer) slog.Handler { return slog.NewTextHandler(w, nil) },
	} {
		var logged bytes.Buffer
		slog.New(handler(&logged)).Info("failed", "event", e)
		got := logged.String()
		if strings.Contains(got, "secret") || !strings.Contains(got, "[redacted]") || !strings.Contains(got, "no route to host") || !strings.Contains(got, "text") {
			t.Errorf("slog logs %s", got)
		}
	}
	if got := fmt.Sprintf("%#v", e.Receiver); strings.Contains(got, "secret") {
		t.Errorf("%%#v prints the token: %s", got)
	}
}

// Laravel validates the message before the channel checks the key, while PHP
// checks the key before it builds the message.
func TestAnInvalidEmergencyFailsBeforeTheKeyCheck(t *testing.T) {
	client, _ := newApp(t)
	http := httpclienttest.New(client)

	err := notification.Send(client.Context(), alert{pushover.Message{Content: "text", Priority: pushover.PriorityEmergency}}, user{pushover.Key("too-short")})
	if !errors.Is(err, pushover.ErrEmergencyRequiresRetryAndExpire) || errors.Is(err, pushover.ErrWrongKeyLength) {
		t.Errorf("Send returned %v, want ErrEmergencyRequiresRetryAndExpire", err)
	}
	http.AssertNothingSent()
}
