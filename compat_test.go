package pushover_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/eventtest"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/notification"

	pushover "github.com/francofgp/laravel-pushover-go"
)

// The fixtures in compat/fixtures hold what the PHP package sends, throws and
// dispatches for each case in compat/cases.json. compat/run.sh regenerates
// them with the PHP package, and this test sends the same cases through the
// port.

// call is a PHP method call: its name and arguments.
type call []any

func (c call) method() string { return c[0].(string) }

func (c call) str(i int) string { return c[i+1].(string) }

func (c call) int(i int) int64 { return int64(c[i+1].(float64)) }

func (c call) args() int { return len(c) - 1 }

type fixture struct {
	Name     string         `json:"name"`
	Message  []call         `json:"message"`
	Route    jsontext.Value `json:"route"`
	Response jsontext.Value `json:"response"`
	Request  *struct {
		Method string     `json:"method"`
		URL    string     `json:"url"`
		Fields [][]string `json:"fields"`
		Files  []struct {
			Name        string `json:"name"`
			Filename    string `json:"filename"`
			ContentType string `json:"content_type"`
			Size        int    `json:"size"`
			SHA256      string `json:"sha256"`
		} `json:"files"`
	} `json:"request"`
	Error *struct {
		Class   string `json:"class"`
		Message string `json:"message"`
	} `json:"error"`
	Events []struct {
		Class   string   `json:"class"`
		Channel string   `json:"channel"`
		Data    []string `json:"data"`
	} `json:"events"`
}

// message builds the message the PHP calls build.
func message(t *testing.T, calls []call) pushover.Message {
	t.Helper()
	var m pushover.Message
	seconds := func(n int64) time.Duration { return time.Duration(n) * time.Second }
	for _, c := range calls {
		switch c.method() {
		case "__construct", "create", "content":
			m.Content = c.str(0)
		case "plain":
			m.Format = pushover.FormatPlain
		case "html":
			m.Format = pushover.FormatHTML
		case "monospace":
			m.Format = pushover.FormatMonospace
		case "title":
			m.Title = c.str(0)
		case "time":
			m.Time = time.Unix(c.int(0), 0)
		case "url":
			m.URL, m.URLTitle = c.str(0), ""
			if c.args() > 1 {
				m.URLTitle = c.str(1)
			}
		case "sound":
			m.Sound = c.str(0)
		case "image":
			m.Image = c.str(0)
		case "priority":
			m.Priority, m.Retry, m.Expire = pushover.Priority(c.int(0))+pushover.PriorityNormal, 0, 0
			if c.args() > 1 {
				m.Retry = seconds(c.int(1))
			}
			if c.args() > 2 {
				m.Expire = seconds(c.int(2))
			}
		case "lowestPriority":
			m.Priority, m.Retry, m.Expire = pushover.PriorityLowest, 0, 0
		case "lowPriority":
			m.Priority, m.Retry, m.Expire = pushover.PriorityLow, 0, 0
		case "normalPriority":
			m.Priority, m.Retry, m.Expire = pushover.PriorityNormal, 0, 0
		case "highPriority":
			m.Priority, m.Retry, m.Expire = pushover.PriorityHigh, 0, 0
		case "emergencyPriority":
			m.Priority, m.Retry, m.Expire = pushover.PriorityEmergency, seconds(c.int(0)), seconds(c.int(1))
		case "callback":
			m.Callback = c.str(0)
		case "ttl":
			m.TTL = seconds(c.int(0))
		default:
			t.Fatalf("the case calls PushoverMessage::%s, which the test doesn't know", c.method())
		}
	}

	return m
}

// route builds the route: a key given as a string, or the PHP calls that
// build a PushoverReceiver.
func route(t *testing.T, raw jsontext.Value) pushover.Receiver {
	t.Helper()
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		return pushover.Key(plain)
	}
	var calls []call
	if err := json.Unmarshal(raw, &calls); err != nil {
		t.Fatal(err)
	}
	var r pushover.Receiver
	for _, c := range calls {
		switch c.method() {
		case "withUserKey":
			r = pushover.UserKey(c.str(0))
		case "withGroupKey":
			r = pushover.GroupKey(c.str(0))
		case "toDevice":
			if devices, ok := c[1].([]any); ok {
				list := make([]string, len(devices))
				for i, device := range devices {
					list[i] = device.(string)
				}
				r = r.ToDevices(list...)
			} else {
				r = r.ToDevice(c.str(0))
			}
		case "withApplicationToken":
			r = r.Token(c.str(0))
		default:
			t.Fatalf("the case calls PushoverReceiver::%s, which the test doesn't know", c.method())
		}
	}

	return r
}

// answer is Pushover's answer in the case.
func answer(t *testing.T, raw jsontext.Value) httpclienttest.Answer {
	t.Helper()
	var failure string
	if json.Unmarshal(raw, &failure) == nil && failure == "connection_failure" {
		return httpclienttest.FailedConnection()
	}
	var response *struct {
		Status int    `json:"status"`
		Body   string `json:"body"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	if response == nil {
		return httpclienttest.Text(`{"status":1,"request":"647d2300-702c-4b38-8b2f-d56326ae460b"}`).WithHeader("Content-Type", "application/json")
	}

	return httpclienttest.Text(response.Body).WithStatus(response.Status).WithHeader("Content-Type", "application/json")
}

// notifiableInMessage is the part of PHP's messages that names the
// notifiable, which a Laravel for Go channel doesn't see.
var notifiableInMessage = regexp.MustCompile(` for notifiable '[^']*' with id '[^']*'`)

func TestTheNotifiableIsRemovedFromPHPMessages(t *testing.T) {
	for php, want := range map[string]string{
		"Pushover responded with an error (400) for notifiable 'App\\Models\\User' with id '1': invalid":                  "Pushover responded with an error (400): invalid",
		"Pushover key has wrong length for notifiable 'CompatNotifiable' with id '1'. It needs to be 30 characters long.": "Pushover key has wrong length. It needs to be 30 characters long.",
	} {
		if got := notifiableInMessage.ReplaceAllString(php, ""); got != want {
			t.Errorf("%q becomes %q, want %q", php, got, want)
		}
	}
}

// innermost returns the error at the end of err's chain, the package's own.
func innermost(err error) error {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err
		}
		err = next
	}
}

// phpClass returns the PHP exception class that err stands for.
func phpClass(err error) string {
	switch {
	case errors.Is(err, pushover.ErrEmergencyRequiresRetryAndExpire):
		return "EmergencyNotificationRequiresRetryAndExpire"
	case errors.Is(err, pushover.ErrWrongKeyLength):
		return "CouldNotSendNotification"
	}
	if _, ok := errors.AsType[*pushover.RejectedError](err); ok {
		return "CouldNotSendNotification"
	}
	if _, ok := errors.AsType[*pushover.CommunicationError](err); ok {
		return "ServiceCommunicationError"
	}

	return fmt.Sprintf("%T", err)
}

func TestEveryPHPFixtureMatches(t *testing.T) {
	var cases []struct {
		Name string `json:"name"`
	}
	data, err := os.ReadFile("compat/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob("compat/fixtures/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != len(cases) || len(cases) == 0 {
		t.Fatalf("%d fixtures for %d cases: run compat/run.sh", len(paths), len(cases))
	}

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("compat", "fixtures", c.Name+".json"))
			if err != nil {
				t.Fatalf("the case has no fixture: run compat/run.sh: %v", err)
			}
			var f fixture
			if err := json.Unmarshal(data, &f); err != nil {
				t.Fatal(err)
			}
			client, posts := newApp(t)
			httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", answer(t, f.Response))
			events := eventtest.New(client)

			err = notification.Send(client.Context(), alert{message(t, f.Message)}, user{route(t, f.Route)})

			switch {
			case f.Error == nil && err != nil:
				t.Errorf("Send returned %v, and PHP didn't throw", err)
			case f.Error != nil && err == nil:
				t.Errorf("Send returned nil, and PHP threw %s: %s", f.Error.Class, f.Error.Message)
			case f.Error != nil:
				if got, want := innermost(err).Error(), notifiableInMessage.ReplaceAllString(f.Error.Message, ""); got != want {
					t.Errorf("the error reads\n%q\nPHP's (without the notifiable)\n%q", got, want)
				}
				if got := phpClass(err); got != f.Error.Class {
					t.Errorf("the error stands for %s, PHP threw %s", got, f.Error.Class)
				}
			}

			sent := posts.all()
			if f.Request == nil {
				if len(sent) != 0 {
					t.Errorf("sent %d requests, and PHP sent none", len(sent))
				}
			} else {
				if len(sent) != 1 {
					t.Fatalf("sent %d requests, and PHP sent one", len(sent))
				}
				if sent[0].URL != f.Request.URL || f.Request.Method != "POST" {
					t.Errorf("sent to %s, PHP sent %s to %s", sent[0].URL, f.Request.Method, f.Request.URL)
				}
				var fields [][]string
				for _, field := range sent[0].Fields {
					fields = append(fields, []string{field.Name, field.Value})
				}
				if !slices.EqualFunc(fields, f.Request.Fields, slices.Equal) {
					t.Errorf("sent the fields\n%v\nPHP sent\n%v", fields, f.Request.Fields)
				}
				if len(sent[0].Files) != len(f.Request.Files) {
					t.Fatalf("attached %d files, PHP attached %d", len(sent[0].Files), len(f.Request.Files))
				}
				for i, want := range f.Request.Files {
					got := sent[0].Files[i]
					sum := sha256.Sum256(got.Contents)
					if got.Field != want.Name || got.Name != want.Filename || got.ContentType != want.ContentType || len(got.Contents) != want.Size || hex.EncodeToString(sum[:]) != want.SHA256 {
						t.Errorf("attached %s %q (%s, %d bytes), PHP attached %s %q (%s, %d bytes)", got.Field, got.Name, got.ContentType, len(got.Contents), want.Name, want.Filename, want.ContentType, want.Size)
					}
				}
			}

			dispatched := events.Dispatched[pushover.NotificationFailed]()
			if len(dispatched) != len(f.Events) {
				t.Fatalf("dispatched %d NotificationFailed events, PHP dispatched %d", len(dispatched), len(f.Events))
			}
			for i, want := range f.Events {
				// PHP words the cause as cURL does and the port as Go's
				// HTTP client does: compare up to the cause.
				if want.Class != "NotificationFailed" || want.Channel != "pushover" || len(want.Data) != 1 {
					t.Fatalf("PHP dispatched %s on %s with %v: the test only knows NotificationFailed on pushover with one message", want.Class, want.Channel, want.Data)
				}
				prefix, _, _ := strings.Cut(want.Data[0], " - ")
				if got := dispatched[i].Err.Error(); !strings.HasPrefix(got, prefix+" - ") {
					t.Errorf("the event's error reads %q, PHP's %q", got, want.Data[0])
				}
				if dispatched[i].Receiver != route(t, f.Route) || dispatched[i].Message != message(t, f.Message) {
					t.Errorf("the event holds %v and %+v, not the case's receiver and message", dispatched[i].Receiver, dispatched[i].Message)
				}
			}
		})
	}
}
