package pushover

import (
	"encoding/json/v2"
	"fmt"
	"strconv"
	"time"
)

// Message is a Pushover notification, the PHP package's PushoverMessage.
// Its fields are PHP's public properties, and a field left at its zero value
// is one PHP leaves null, which Pushover receives empty:
//
//	pushover.Message{
//		Content:  "The invoice has been paid.",
//		Title:    "Invoice paid",
//		Priority: pushover.PriorityHigh,
//		URL:      "https://example.com/invoices",
//		URLTitle: "Go to your invoices",
//	}
//
// Durations are sent in whole seconds, so one shorter than a second isn't
// sent. Laravel calls [Message.Validate] before it sends or queues a message.
//
// Put the Message itself in [go.laravel.com/notification.Messages] Channels, not a
// *Message: Laravel picks the channel by the message's type. A queued message
// is stored as JSON, which can't hold invalid UTF-8: queueing such a message
// fails, while sending it right away doesn't.
type Message struct {
	// Content is the message text (https://pushover.net/api#messages).
	Content string
	// Format sends Content as plain text, HTML or in a monospace font.
	Format Format
	// Title is the message title. Pushover uses the application's name
	// without one.
	Title string
	// Time is the time shown for the message, instead of the time Pushover
	// receives it (https://pushover.net/api#timestamp).
	Time time.Time
	// URL is a supplementary URL shown with the message, and URLTitle its
	// title (https://pushover.net/api#urls).
	URL, URLTitle string
	// Sound is the name of the notification sound
	// (https://pushover.net/api#sounds).
	Sound string
	// Image is the path or URL of an image to attach. A relative path is
	// read from the application's base path, and only http and https URLs
	// are downloaded. The message is sent without the image when it can't
	// be read, is larger than ImageSizeLimit or isn't an image.
	//
	// Your server reads the file or downloads the URL, following redirects,
	// as PHP does: don't build Image from input you don't trust, or a user
	// could attach your server's files or internal URLs to the message.
	Image string
	// Priority is the message priority (https://pushover.net/api#priority).
	// PriorityEmergency needs Retry and Expire.
	Priority Priority
	// Retry is how often an emergency message is repeated until the user
	// acknowledges it, and Expire how long it keeps being repeated.
	Retry, Expire time.Duration
	// Callback is a public URL that Pushover calls when the user acknowledges
	// an emergency message.
	Callback string
	// TTL is how long the message lives on the devices before it's deleted
	// (https://pushover.net/api#ttl). Pushover ignores it for emergency
	// messages.
	TTL time.Duration
}

// Validate reports [ErrEmergencyRequiresRetryAndExpire] when the message has
// PriorityEmergency without Retry or Expire, as PHP's priority() throws
// EmergencyNotificationRequiresRetryAndExpire.
func (m Message) Validate() error {
	if m.Priority == PriorityEmergency && (seconds(m.Retry) == 0 || seconds(m.Expire) == 0) {
		return ErrEmergencyRequiresRetryAndExpire
	}

	return nil
}

// params returns the message's parameters as PHP's toArray() lists them.
func (m Message) params() []Param {
	flag := func(format Format) string {
		if m.Format == format {
			return "1"
		}
		return "0"
	}
	timestamp := ""
	if !m.Time.IsZero() {
		timestamp = strconv.FormatInt(m.Time.Unix(), 10)
	}
	priority := ""
	if m.Priority != 0 {
		priority = strconv.Itoa(m.Priority.number())
	}

	return []Param{
		{"message", m.Content},
		{"title", m.Title},
		{"timestamp", timestamp},
		{"priority", priority},
		{"url", m.URL},
		{"url_title", m.URLTitle},
		{"sound", m.Sound},
		{"image", m.Image},
		{"retry", secondsParam(m.Retry)},
		{"expire", secondsParam(m.Expire)},
		{"html", flag(FormatHTML)},
		{"monospace", flag(FormatMonospace)},
		{"callback", m.Callback},
		{"ttl", secondsParam(m.TTL)},
	}
}

func seconds(d time.Duration) int64 {
	return int64(d / time.Second)
}

func secondsParam(d time.Duration) string {
	if s := seconds(d); s != 0 {
		return strconv.FormatInt(s, 10)
	}

	return ""
}

// storedMessage is how a queued message is stored: with the keys of PHP's
// toArray(), the priority as PHP's number and durations in seconds.
type storedMessage struct {
	Message   string `json:"message,omitzero"`
	Title     string `json:"title,omitzero"`
	Timestamp *int64 `json:"timestamp,omitzero"`
	Priority  *int   `json:"priority,omitzero"`
	URL       string `json:"url,omitzero"`
	URLTitle  string `json:"url_title,omitzero"`
	Sound     string `json:"sound,omitzero"`
	Image     string `json:"image,omitzero"`
	Retry     int64  `json:"retry,omitzero"`
	Expire    int64  `json:"expire,omitzero"`
	HTML      int    `json:"html,omitzero"`
	Monospace int    `json:"monospace,omitzero"`
	Callback  string `json:"callback,omitzero"`
	TTL       int64  `json:"ttl,omitzero"`
}

// MarshalJSON stores the message for a queued notification.
func (m Message) MarshalJSON() ([]byte, error) {
	s := storedMessage{
		Message: m.Content, Title: m.Title, URL: m.URL, URLTitle: m.URLTitle, Sound: m.Sound, Image: m.Image,
		Retry: seconds(m.Retry), Expire: seconds(m.Expire), Callback: m.Callback, TTL: seconds(m.TTL),
	}
	if !m.Time.IsZero() {
		timestamp := m.Time.Unix()
		s.Timestamp = &timestamp
	}
	if m.Priority != 0 {
		priority := m.Priority.number()
		s.Priority = &priority
	}
	switch m.Format {
	case FormatHTML:
		s.HTML = 1
	case FormatMonospace:
		s.Monospace = 1
	}

	return json.Marshal(s)
}

// UnmarshalJSON loads a message that [Message.MarshalJSON] stored.
func (m *Message) UnmarshalJSON(data []byte) error {
	var s storedMessage
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	*m = Message{
		Content: s.Message, Title: s.Title, URL: s.URL, URLTitle: s.URLTitle, Sound: s.Sound, Image: s.Image,
		Retry: time.Duration(s.Retry) * time.Second, Expire: time.Duration(s.Expire) * time.Second,
		Callback: s.Callback, TTL: time.Duration(s.TTL) * time.Second,
	}
	if s.Timestamp != nil {
		m.Time = time.Unix(*s.Timestamp, 0)
	}
	if s.Priority != nil {
		m.Priority = Priority(*s.Priority + int(PriorityNormal))
	}
	switch {
	case s.HTML != 0:
		m.Format = FormatHTML
	case s.Monospace != 0:
		m.Format = FormatMonospace
	}

	return nil
}

// Format is how Pushover shows a message's text.
type Format int

const (
	// FormatPlain sends the text as it is, the default.
	FormatPlain Format = iota
	// FormatHTML sends the text as HTML (https://pushover.net/api#html).
	FormatHTML
	// FormatMonospace shows the text in a monospace font.
	FormatMonospace
)

// String returns the format's name, such as "html".
func (f Format) String() string {
	switch f {
	case FormatPlain:
		return "plain"
	case FormatHTML:
		return "html"
	case FormatMonospace:
		return "monospace"
	}

	return fmt.Sprintf("Format(%d)", int(f))
}

// Priority is a message's priority (https://pushover.net/api#priority). The
// zero Priority leaves it unset, which Pushover treats as PriorityNormal.
type Priority int

// The priorities, PHP's LOWEST_PRIORITY to EMERGENCY_PRIORITY (-2 to 2).
const (
	// PriorityLowest sends the message without a notification.
	PriorityLowest Priority = iota + 1
	// PriorityLow sends the message without a sound or vibration.
	PriorityLow
	// PriorityNormal sends the message with the user's sound and vibration.
	PriorityNormal
	// PriorityHigh sends the message outside the user's quiet hours too.
	PriorityHigh
	// PriorityEmergency repeats the message every Retry until the user
	// acknowledges it or Expire passes.
	PriorityEmergency
)

// number returns the priority's number in Pushover's API and PHP's constants.
func (p Priority) number() int {
	return int(p) - int(PriorityNormal)
}

// String returns the priority's name, such as "high".
func (p Priority) String() string {
	switch p {
	case 0:
		return "unset"
	case PriorityLowest:
		return "lowest"
	case PriorityLow:
		return "low"
	case PriorityNormal:
		return "normal"
	case PriorityHigh:
		return "high"
	case PriorityEmergency:
		return "emergency"
	}

	return fmt.Sprintf("Priority(%d)", int(p))
}
