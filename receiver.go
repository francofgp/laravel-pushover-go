package pushover

import (
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"strings"
)

// Receiver is where a notifiable receives Pushover messages: a user or group
// key, optionally with devices and an application token of its own. It is the
// PHP package's PushoverReceiver.
//
// Build one with [Key], [UserKey] or [GroupKey]. Its methods return a changed
// copy, and the zero Receiver skips the channel for the notifiable:
//
//	func (u *User) PushoverRoute() pushover.Receiver {
//		return pushover.Key(u.PushoverKey)
//	}
//
//	pushover.UserKey(key).ToDevice("iphone").Token(appToken)
//
// An on-demand notification takes a Receiver too, not a string:
//
//	notification.Routes{"pushover": pushover.Key(key)}
//
// [Receiver.String] redacts the token.
type Receiver struct {
	key string
	// devices holds each device after a NUL, so the Receiver stays
	// comparable and keeps an empty device name.
	devices string
	token   string
	kind    receiverKind
}

type receiverKind uint8

const (
	_ receiverKind = iota
	// plainKey is a key that PHP gets as a string route: it must be 30
	// characters long.
	plainKey
	// builtKey is a key that PHP gets as a PushoverReceiver.
	builtKey
)

// Key returns a receiver for a user or group key, as PHP sends a route given
// as a string: the key must be 30 bytes long, Pushover's length, or the send
// fails with [ErrWrongKeyLength]. An empty key or "0", which PHP takes as
// false, returns the zero Receiver, which skips Pushover for the notifiable.
func Key(key string) Receiver {
	if key == "" || key == "0" {
		return Receiver{}
	}

	return Receiver{key: key, kind: plainKey}
}

// UserKey returns a receiver for a user key, PHP's
// PushoverReceiver::withUserKey. Its length isn't checked.
func UserKey(key string) Receiver {
	return Receiver{key: key, kind: builtKey}
}

// GroupKey returns a receiver for a delivery group key, PHP's
// PushoverReceiver::withGroupKey. Pushover treats it as a user key.
func GroupKey(key string) Receiver {
	return UserKey(key)
}

// ToDevice returns a copy of r that also sends to device, after the devices
// r already has. Devices are sent joined with commas, as in PHP, so a name
// with a comma counts as two devices, and so does one with a NUL character.
func (r Receiver) ToDevice(device string) Receiver {
	r.devices += "\x00" + device

	return r
}

// ToDevices returns a copy of r that also sends to devices, which go before
// the devices r already has, as an array given to PHP's toDevice does:
//
//	pushover.UserKey(key).ToDevice("macbook").ToDevices("iphone", "desktop") // iphone,desktop,macbook
func (r Receiver) ToDevices(devices ...string) Receiver {
	var added strings.Builder
	for _, device := range devices {
		added.WriteString("\x00" + device)
	}
	r.devices = added.String() + r.devices

	return r
}

// Token returns a copy of r that sends with token, an application token of
// the receiver's own, instead of PUSHOVER_TOKEN. PHP's withApplicationToken.
// An empty token or "0", which PHP takes as false, isn't sent.
func (r Receiver) Token(token string) Receiver {
	r.token = token

	return r
}

// Key returns the user or group key.
func (r Receiver) Key() string {
	return r.key
}

// Devices returns the devices the message goes to, or nil for all of the
// user's devices.
func (r Receiver) Devices() []string {
	if r.devices == "" {
		return nil
	}

	return strings.Split(r.devices[1:], "\x00")
}

// String describes r for logs, with its token redacted.
func (r Receiver) String() string {
	s := r.key
	if devices := r.Devices(); devices != nil {
		s += " on " + strings.Join(devices, ",")
	}
	if r.applicationToken() != "" {
		s += " with token [redacted]"
	}

	return s
}

// GoString describes r for %#v, with its token redacted.
func (r Receiver) GoString() string {
	return fmt.Sprintf("pushover.Receiver(%q)", r.String())
}

// LogValue logs r as [Receiver.String] does, with its token redacted, also
// with a JSON handler, which would otherwise log the JSON a queued
// notification stores.
func (r Receiver) LogValue() slog.Value {
	return slog.StringValue(r.String())
}

// applicationToken returns the token sent with the message, which PHP
// leaves out when it's falsy.
func (r Receiver) applicationToken() string {
	if r.token == "0" {
		return ""
	}

	return r.token
}

// params returns the receiver's parameters as PHP's toArray() lists them.
func (r Receiver) params() []Param {
	params := []Param{{"user", r.key}}
	if devices := r.Devices(); devices != nil {
		params = append(params, Param{"device", strings.Join(devices, ",")})
	}
	if token := r.applicationToken(); token != "" {
		params = append(params, Param{"token", token})
	}

	return params
}

// storedReceiver is how a queued notification stores a receiver.
type storedReceiver struct {
	Key      string   `json:"key"`
	Devices  []string `json:"devices,omitzero"`
	Token    string   `json:"token,omitzero"`
	PlainKey bool     `json:"plain_key,omitzero"`
}

// MarshalJSON stores the receiver for a queued notification. The payload
// holds the token, and Laravel encrypts it with the application key.
func (r Receiver) MarshalJSON() ([]byte, error) {
	return json.Marshal(storedReceiver{Key: r.key, Devices: r.Devices(), Token: r.token, PlainKey: r.kind == plainKey})
}

// UnmarshalJSON loads a receiver that [Receiver.MarshalJSON] stored.
func (r *Receiver) UnmarshalJSON(data []byte) error {
	var s storedReceiver
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	*r = Receiver{key: s.Key, token: s.Token, kind: builtKey}
	if s.PlainKey {
		r.kind = plainKey
	}
	if s.Devices != nil {
		*r = r.ToDevices(s.Devices...)
	}

	return nil
}
