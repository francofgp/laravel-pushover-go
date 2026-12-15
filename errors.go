package pushover

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/httpclient"
)

var (
	// ErrWrongKeyLength reports that a key given to Key isn't 30 bytes long,
	// as PHP's CouldNotSendNotification::pushoverKeyHasWrongLength does for a
	// route given as a string. A queued notification isn't retried.
	ErrWrongKeyLength error = permanentError("Pushover key has wrong length. It needs to be 30 characters long.")
	// ErrMissingToken reports that neither PUSHOVER_TOKEN nor the receiver
	// has an application token. A queued notification isn't retried.
	ErrMissingToken error = permanentError("Pushover has no application token: set PUSHOVER_TOKEN, or give the receiver one with Token.")
	// ErrEmergencyRequiresRetryAndExpire reports a message with
	// PriorityEmergency but without Retry or Expire, PHP's
	// EmergencyNotificationRequiresRetryAndExpire.
	ErrEmergencyRequiresRetryAndExpire error = permanentError("Priority set to emergency, but no retry or expire time supplied.")
)

// permanentError is an error that sending again can't fix, so a queued
// notification that fails with it isn't retried.
type permanentError string

func (e permanentError) Error() string { return string(e) }

// Permanent reports true: retrying can't succeed.
func (permanentError) Permanent() bool { return true }

// RejectedError reports that Pushover answered with an error status, PHP's
// CouldNotSendNotification::serviceRespondedWithAnError. Its message lists
// Pushover's errors:
//
//	Pushover responded with an error (400): user identifier is not a valid user, group, or subscribed user key
//
// A queued notification isn't retried after a permanent status (see
// [RejectedError.Permanent]).
type RejectedError struct {
	// Status is the HTTP status Pushover answered with.
	Status int
	// Errors lists the errors in Pushover's answer, or is nil when the answer
	// has none.
	Errors []string
	// Response is Pushover's answer.
	Response *httpclient.Response
}

// rejected returns the error for Pushover's failed answer res.
func rejected(res *httpclient.Response) *RejectedError {
	e := &RejectedError{Status: res.Status, Response: res}
	var body struct {
		Errors []jsontext.Value `json:"errors"`
	}
	if json.Unmarshal(res.Body, &body) == nil && body.Errors != nil {
		e.Errors = make([]string, 0, len(body.Errors))
		for _, value := range body.Errors {
			var text string
			if json.Unmarshal(value, &text) != nil {
				text = string(value)
			}
			e.Errors = append(e.Errors, text)
		}
	}

	return e
}

func (e *RejectedError) Error() string {
	message := fmt.Sprintf("Pushover responded with an error (%d)", e.Status)
	if e.Errors != nil {
		message += ": " + strings.Join(e.Errors, ", ")
	}

	return message
}

// TraceSummary describes the rejection to tracing by its status, as the
// framework's SMS and mail errors do.
func (e *RejectedError) TraceSummary() (string, string) {
	return strconv.Itoa(e.Status), fmt.Sprintf("Pushover rejected the message with HTTP %d", e.Status)
}

// Permanent reports whether sending again can't succeed: for a 4xx status
// other than 408, 409 and 429, as [httpclient.PermanentStatus] decides.
func (e *RejectedError) Permanent() bool {
	return httpclient.PermanentStatus(e.Status)
}

// CommunicationError reports that the request to Pushover failed without an
// answer, such as when the host can't be reached: PHP's
// ServiceCommunicationError. [Channel] dispatches [NotificationFailed]
// instead of returning it, as PHP dispatches NotificationFailed.
type CommunicationError struct {
	// Err is the HTTP client's error, usually a *httpclient.ConnectionError.
	Err error
}

func (e *CommunicationError) Error() string {
	return fmt.Sprintf("The communication with Pushover failed because `0 - %s`", e.Err)
}

// Unwrap returns the HTTP client's error.
func (e *CommunicationError) Unwrap() error {
	return e.Err
}
