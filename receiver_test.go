package pushover

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

func assertParams(t *testing.T, receiver Receiver, want ...Param) {
	t.Helper()
	if got := receiver.params(); !slices.Equal(got, want) {
		t.Errorf("params = %v, want %v", got, want)
	}
}

func TestItCanSetUpAReceiverWithAnUserKey(t *testing.T) {
	assertParams(t, UserKey("pushover-key"), Param{"user", "pushover-key"})
}

func TestItCanSetUpAReceiverWithAGroupKey(t *testing.T) {
	assertParams(t, GroupKey("pushover-key"), Param{"user", "pushover-key"})
}

func TestItCanSetUpAReceiverWithAnApplicationToken(t *testing.T) {
	assertParams(t, UserKey("pushover-key").Token("pushover-token"), Param{"user", "pushover-key"}, Param{"token", "pushover-token"})
}

func TestItOnlyExposesAppTokenWhenSet(t *testing.T) {
	assertParams(t, UserKey("pushover-key"), Param{"user", "pushover-key"})
	assertParams(t, GroupKey("pushover-key"), Param{"user", "pushover-key"})
}

func TestItCanAddASingleDeviceToTheReceiver(t *testing.T) {
	assertParams(t, UserKey("pushover-key").ToDevice("iphone"), Param{"user", "pushover-key"}, Param{"device", "iphone"})
}

func TestItCanAddMultipleDevicesToTheReceiver(t *testing.T) {
	receiver := UserKey("pushover-key").ToDevice("iphone").ToDevice("desktop").ToDevice("macbook")

	assertParams(t, receiver, Param{"user", "pushover-key"}, Param{"device", "iphone,desktop,macbook"})
}

func TestItCanAddAnArrayOfDevicesToTheReceiver(t *testing.T) {
	receiver := UserKey("pushover-key").ToDevices("iphone", "desktop", "macbook")

	assertParams(t, receiver, Param{"user", "pushover-key"}, Param{"device", "iphone,desktop,macbook"})
}

func TestAListOfDevicesGoesBeforeTheDevicesAlreadyAdded(t *testing.T) {
	receiver := GroupKey("pushover-key").ToDevice("macbook").ToDevices("iphone", "desktop").ToDevice("watch")

	assertParams(t, receiver, Param{"user", "pushover-key"}, Param{"device", "iphone,desktop,macbook,watch"})
	if got := receiver.Devices(); !slices.Equal(got, []string{"iphone", "desktop", "macbook", "watch"}) {
		t.Errorf("Devices() = %v", got)
	}
	assertParams(t, UserKey("pushover-key").ToDevices(), Param{"user", "pushover-key"})
}

func TestAnEmptyDeviceIsSentLikeInPHP(t *testing.T) {
	assertParams(t, UserKey("pushover-key").ToDevice(""), Param{"user", "pushover-key"}, Param{"device", ""})
	assertParams(t, UserKey("pushover-key").ToDevice("").ToDevice("iphone"), Param{"user", "pushover-key"}, Param{"device", ",iphone"})
}

func TestATokenOfZeroIsLeftOutLikeInPHP(t *testing.T) {
	assertParams(t, UserKey("pushover-key").Token("0"), Param{"user", "pushover-key"})
	assertParams(t, UserKey("pushover-key").Token(""), Param{"user", "pushover-key"})
}

func TestAnEmptyKeyOrZeroIsTheZeroReceiver(t *testing.T) {
	if Key("") != (Receiver{}) || Key("0") != (Receiver{}) {
		t.Error("Key of an empty key or 0 isn't the zero Receiver, which skips the channel")
	}
	if UserKey("") == (Receiver{}) || GroupKey("") == (Receiver{}) {
		t.Error("UserKey or GroupKey of an empty key is the zero Receiver: PHP sends it")
	}
	if Key("pushover-key") == UserKey("pushover-key") {
		t.Error("Key and UserKey return the same receiver: only Key's key is checked")
	}
}

func TestTheReceiverHidesItsTokenInLogs(t *testing.T) {
	receiver := UserKey("pushover-key").ToDevice("iphone").Token("secret-application-token")
	for _, format := range []string{"%v", "%+v", "%s"} {
		if got := fmt.Sprintf(format, receiver); got != "pushover-key on iphone with token [redacted]" {
			t.Errorf("%s prints %q", format, got)
		}
	}
	if got := fmt.Sprint(Key("pushover-key")); got != "pushover-key" {
		t.Errorf("a receiver without a token prints %q", got)
	}
	for _, handler := range []func(w io.Writer) slog.Handler{
		func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) },
		func(w io.Writer) slog.Handler { return slog.NewTextHandler(w, nil) },
	} {
		var logged bytes.Buffer
		slog.New(handler(&logged)).Info("sent", "receiver", receiver)
		if strings.Contains(logged.String(), "secret") || !strings.Contains(logged.String(), "[redacted]") {
			t.Errorf("slog logs %s", logged.String())
		}
	}
}

// The JSON a queued notification stores must keep this shape, so jobs queued
// by one version are sent by the next.
func TestTheQueuedReceiverKeepsItsJSONShape(t *testing.T) {
	for receiver, want := range map[Receiver]string{
		Key("pushover-key-30characters-long"):                          `{"key":"pushover-key-30characters-long","plain_key":true}`,
		UserKey("pushover-key").ToDevice("iphone").ToDevice("desktop"): `{"key":"pushover-key","devices":["iphone","desktop"]}`,
		UserKey("pushover-key").Token("app-token"):                     `{"key":"pushover-key","token":"app-token"}`,
		UserKey("pushover-key").ToDevice(""):                           `{"key":"pushover-key","devices":[""]}`,
	} {
		data, err := json.Marshal(receiver)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Errorf("%v is stored as %s, want %s", receiver, data, want)
		}
		var loaded Receiver
		if err := json.Unmarshal(data, &loaded); err != nil {
			t.Fatal(err)
		}
		if loaded != receiver {
			t.Errorf("%s loads as %#v, want %#v", data, loaded, receiver)
		}
	}
}
