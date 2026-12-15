package pushover_test

import (
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/notification"

	pushover "github.com/francofgp/laravel-pushover-go"
)

// integrationMessage is the message of PHP's IntegrationTest.
func integrationMessage(content string, format pushover.Format) pushover.Message {
	return pushover.Message{
		Content:  content,
		Format:   format,
		Title:    "Message title",
		Priority: pushover.PriorityEmergency,
		Retry:    60 * time.Second,
		Expire:   600 * time.Second,
		Time:     time.Unix(123456789, 0),
		Sound:    "boing",
		URL:      "http://example.com",
		URLTitle: "Example Website",
	}
}

func TestItCanSendAPushoverNotificationWithAGlobalToken(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))
	receiver := pushover.UserKey(key).ToDevice("iphone").ToDevice("desktop")

	if err := notification.Send(client.Context(), alert{integrationMessage("Message text", pushover.FormatPlain)}, user{receiver}); err != nil {
		t.Fatal(err)
	}
	assertFields(t, posts.only(), integrationFields(globalToken, "0")...)
}

func TestItCanSendAPushoverNotificationWithAnOverriddenToken(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))
	receiver := pushover.UserKey(key).ToDevice("iphone").ToDevice("desktop").Token("overridden-application-token")

	if err := notification.Send(client.Context(), alert{integrationMessage("Message <b>text</b>", pushover.FormatHTML)}, user{receiver}); err != nil {
		t.Fatal(err)
	}
	assertFields(t, posts.only(), integrationFields("overridden-application-token", "1")...)
}
