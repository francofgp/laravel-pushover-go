package pushover

import (
	"encoding/json/v2"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"
)

// param returns the value message sends for the parameter named name.
func param(t *testing.T, params []Param, name string) string {
	t.Helper()
	for _, p := range params {
		if p.Name == name {
			return p.Value
		}
	}
	t.Fatalf("no %s parameter in %v", name, params)

	return ""
}

func assertParam(t *testing.T, message Message, name, want string) {
	t.Helper()
	if got := param(t, message.params(), name); got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

func TestItCanAcceptAMessageWhenConstructingAMessage(t *testing.T) {
	assertParam(t, Message{Content: "message text"}, "message", "message text")
}

func TestItCanSetContent(t *testing.T) {
	message := Message{Content: "first"}
	message.Content = "message text"

	assertParam(t, message, "message", "message text")
}

func TestItCanSetTheMessageFormatToPlain(t *testing.T) {
	message := Message{Format: FormatPlain}

	assertParam(t, message, "html", "0")
	assertParam(t, message, "monospace", "0")
}

func TestItCanSetTheMessageFormatToHTML(t *testing.T) {
	message := Message{Format: FormatHTML}

	assertParam(t, message, "html", "1")
	assertParam(t, message, "monospace", "0")
}

func TestItCanSetTheMessageFormatToMonospace(t *testing.T) {
	message := Message{Format: FormatMonospace}

	assertParam(t, message, "html", "0")
	assertParam(t, message, "monospace", "1")
}

func TestItCanSetATitle(t *testing.T) {
	assertParam(t, Message{Title: "message title"}, "title", "message title")
}

func TestItCanSetATime(t *testing.T) {
	assertParam(t, Message{Time: time.Unix(123456789, 0)}, "timestamp", "123456789")
}

func TestItCanSetATimeFromATimeValue(t *testing.T) {
	now := time.Now()

	assertParam(t, Message{Time: now}, "timestamp", strconv.FormatInt(now.Unix(), 10))
}

func TestItCanSetAnURL(t *testing.T) {
	message := Message{URL: "http://example.com"}

	assertParam(t, message, "url", "http://example.com")
	assertParam(t, message, "url_title", "")
}

func TestItCanSetAnURLWithATitle(t *testing.T) {
	message := Message{URL: "http://example.com", URLTitle: "Go to example website"}

	assertParam(t, message, "url", "http://example.com")
	assertParam(t, message, "url_title", "Go to example website")
}

func TestItCanSetASound(t *testing.T) {
	assertParam(t, Message{Sound: "boing"}, "sound", "boing")
}

func TestItCanSetAPriority(t *testing.T) {
	assertParam(t, Message{Priority: PriorityNormal}, "priority", "0")
}

func TestItCanSetAPriorityWithRetryAndExpire(t *testing.T) {
	message := Message{Priority: PriorityEmergency, Retry: 60 * time.Second, Expire: 600 * time.Second}

	assertParam(t, message, "priority", "2")
	assertParam(t, message, "retry", "60")
	assertParam(t, message, "expire", "600")
	if err := message.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestItCannotSetPriorityToEmergencyWhenNotProvidingARetryAndExpiryTime(t *testing.T) {
	for _, message := range []Message{
		{Priority: PriorityEmergency},
		{Priority: PriorityEmergency, Retry: time.Minute},
		{Priority: PriorityEmergency, Expire: time.Minute},
		{Priority: PriorityEmergency, Retry: time.Minute, Expire: 500 * time.Millisecond},
	} {
		err := message.Validate()
		if !errors.Is(err, ErrEmergencyRequiresRetryAndExpire) {
			t.Errorf("Validate() of %+v = %v, want ErrEmergencyRequiresRetryAndExpire", message, err)
		}
		if err != nil && err.Error() != "Priority set to emergency, but no retry or expire time supplied." {
			t.Errorf("the error reads %q, not PHP's message", err)
		}
	}
}

func TestItCanSetThePriorityToTheLowest(t *testing.T) {
	assertParam(t, Message{Priority: PriorityLowest}, "priority", "-2")
}

func TestItCanSetThePriorityToLow(t *testing.T) {
	assertParam(t, Message{Priority: PriorityLow}, "priority", "-1")
}

func TestItCanSetThePriorityToNormal(t *testing.T) {
	assertParam(t, Message{Priority: PriorityNormal}, "priority", "0")
}

func TestItCanSetThePriorityToHigh(t *testing.T) {
	assertParam(t, Message{Priority: PriorityHigh}, "priority", "1")
}

func TestItCanSetThePriorityToEmergency(t *testing.T) {
	assertParam(t, Message{Priority: PriorityEmergency, Retry: time.Minute, Expire: time.Hour}, "priority", "2")
}

func TestItCanSetTheCallbackURL(t *testing.T) {
	callback := "https://example.com/acknowledged"

	assertParam(t, Message{Callback: callback}, "callback", callback)
}

func TestItCanSetTheTTL(t *testing.T) {
	assertParam(t, Message{TTL: time.Hour}, "ttl", "3600")
}

func TestParamsListEveryParameterInThePHPOrder(t *testing.T) {
	var names []string
	for _, p := range (Message{}).params() {
		names = append(names, p.Name)
	}
	want := []string{"message", "title", "timestamp", "priority", "url", "url_title", "sound", "image", "retry", "expire", "html", "monospace", "callback", "ttl"}
	if !slices.Equal(names, want) {
		t.Errorf("params = %v, want %v", names, want)
	}
	for _, p := range (Message{}).params() {
		if want := map[string]string{"html": "0", "monospace": "0"}[p.Name]; p.Value != want {
			t.Errorf("an empty message sends %s = %q, want %q, as PHP sends null", p.Name, p.Value, want)
		}
	}
}

func TestDurationsAreSentInWholeSeconds(t *testing.T) {
	message := Message{Retry: 90*time.Second + 500*time.Millisecond, Expire: 500 * time.Millisecond, TTL: -time.Minute}

	assertParam(t, message, "retry", "90")
	assertParam(t, message, "expire", "")
	assertParam(t, message, "ttl", "-60")
}

func TestThePrioritiesAndFormatsHaveNames(t *testing.T) {
	for p, want := range map[Priority]string{0: "unset", PriorityLowest: "lowest", PriorityLow: "low", PriorityNormal: "normal", PriorityHigh: "high", PriorityEmergency: "emergency", 9: "Priority(9)"} {
		if got := p.String(); got != want {
			t.Errorf("Priority(%d).String() = %q, want %q", int(p), got, want)
		}
	}
	for f, want := range map[Format]string{FormatPlain: "plain", FormatHTML: "html", FormatMonospace: "monospace", 7: "Format(7)"} {
		if got := f.String(); got != want {
			t.Errorf("Format(%d).String() = %q, want %q", int(f), got, want)
		}
	}
}

// The JSON a queued notification stores must keep this shape, so jobs queued
// by one version are sent by the next.
func TestTheQueuedMessageKeepsItsJSONShape(t *testing.T) {
	message := Message{
		Content: "Message text", Format: FormatHTML, Title: "Title", Time: time.Unix(123456789, 0),
		URL: "https://example.com", URLTitle: "Example", Sound: "boing", Image: "images/pixel.png",
		Priority: PriorityEmergency, Retry: time.Minute, Expire: time.Hour, Callback: "https://example.com/ack", TTL: 2 * time.Hour,
	}
	data, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"message":"Message text","title":"Title","timestamp":123456789,"priority":2,"url":"https://example.com","url_title":"Example","sound":"boing","image":"images/pixel.png","retry":60,"expire":3600,"html":1,"callback":"https://example.com/ack","ttl":7200}`
	if string(data) != want {
		t.Errorf("the message is stored as\n%s\nwant\n%s", data, want)
	}

	var loaded Message
	if err := json.Unmarshal([]byte(want), &loaded); err != nil {
		t.Fatal(err)
	}
	if !loaded.Time.Equal(message.Time) {
		t.Errorf("Time = %v, want %v", loaded.Time, message.Time)
	}
	loaded.Time = message.Time
	if loaded != message {
		t.Errorf("the stored message loads as %+v, want %+v", loaded, message)
	}
}

func TestAQueuedMessageKeepsANormalPriorityAndAMonospaceFormat(t *testing.T) {
	for _, message := range []Message{{Priority: PriorityNormal, Format: FormatMonospace}, {Priority: PriorityLowest}, {}, {Time: time.Unix(0, 0)}} {
		data, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		var loaded Message
		if err := json.Unmarshal(data, &loaded); err != nil {
			t.Fatal(err)
		}
		if loaded.Priority != message.Priority || loaded.Format != message.Format || loaded.Time.IsZero() != message.Time.IsZero() {
			t.Errorf("%+v is stored as %s and loads as %+v", message, data, loaded)
		}
	}
	if data, _ := json.Marshal(Message{}); string(data) != "{}" {
		t.Errorf("an empty message is stored as %s, want {}", data)
	}
}

func TestAQueuedMessageWithUnknownOrMissingFieldsStillLoads(t *testing.T) {
	var loaded Message
	if err := json.Unmarshal([]byte(`{"message":"text","added_later":true}`), &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded != (Message{Content: "text"}) {
		t.Errorf("loaded %+v", loaded)
	}
}
