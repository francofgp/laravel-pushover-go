package pushover

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/textproto"
	"strings"

	"go.laravel.com/httpclient"
)

// APIURL is where the Pushover API receives messages.
const APIURL = "https://api.pushover.net/1/messages.json"

// ImageSizeLimit is the largest image attachment the API accepts, in bytes
// (https://pushover.net/api#attachments).
const ImageSizeLimit = 2_621_440

// Param is a parameter of Pushover's messages API, such as
// {Name: "message", Value: "Backup finished"}.
type Param struct {
	Name, Value string
}

// Client sends messages to Pushover's API with an application token. It is the
// PHP package's Pushover class, which [Channel] uses. Call it to send
// parameters of your own:
//
//	_, err := pushover.NewClient(token).Send(ctx,
//		pushover.Param{Name: "user", Value: userKey},
//		pushover.Param{Name: "message", Value: "Backup finished"},
//	)
//
// It sends with the HTTP client of the application in ctx, so httpclienttest
// fakes it.
type Client struct {
	token string
}

// NewClient returns a client that sends with the application token token.
func NewClient(token string) *Client {
	return &Client{token: token}
}

// String describes the client with its token redacted.
func (c *Client) String() string {
	return "pushover.Client{token: [redacted]}"
}

// GoString describes the client for %#v with its token redacted.
func (c *Client) GoString() string {
	return c.String()
}

// Send posts params to Pushover as multipart/form-data, in order, as PHP's
// Pushover::send does. The client's token goes first, and a token parameter
// replaces it in place, as does any parameter given twice. An image parameter
// isn't sent: the image at that path or URL is attached as the attachment
// part, unless it can't be read, is larger than [ImageSizeLimit] or isn't an
// image.
//
// Send returns a [*RejectedError] when Pushover answers with a 4xx or 5xx
// status, also when the application's HTTP client is set to fail on one, and
// a [*CommunicationError] when no answer arrives. In tests, a request that
// matches no pattern of an HTTP fake with PreventStrayRequests fails with
// [httpclient.ErrNotFaked].
//
// Send panics if ctx does not carry an application scope, such as
// [context.Background].
func (c *Client) Send(ctx context.Context, params ...Param) (*httpclient.Response, error) {
	fields := []Param{{"token", c.token}}
	for _, param := range params {
		replaced := false
		for i := range fields {
			if fields[i].Name == param.Name {
				fields[i].Value, replaced = param.Value, true
				break
			}
		}
		if !replaced {
			fields = append(fields, param)
		}
	}

	body, contentType, err := c.form(ctx, fields)
	if err == nil {
		var res *httpclient.Response
		if res, err = httpclient.Body(body, contentType).Post(ctx, APIURL); err == nil {
			if res.Failed() {
				return nil, rejected(res)
			}
			return res, nil
		}
	}
	if status, ok := errors.AsType[*httpclient.StatusError](err); ok {
		return nil, rejected(status.Response)
	}
	if errors.Is(err, httpclient.ErrNotFaked) {
		return nil, err
	}

	return nil, &CommunicationError{Err: err}
}

// form builds the multipart body of fields, with the image as a file part in
// its place.
func (c *Client) form(ctx context.Context, fields []Param) ([]byte, string, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, field := range fields {
		if field.Name != "image" {
			if err := w.WriteField(field.Name, field.Value); err != nil {
				return nil, "", err
			}
			continue
		}
		image, ok, err := attachment(ctx, field.Value)
		if err != nil {
			return nil, "", err
		}
		if !ok {
			continue
		}
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="attachment"; filename="%s"`, quoteEscaper.Replace(image.name)))
		header.Set("Content-Type", image.contentType)
		part, err := w.CreatePart(header)
		if err != nil {
			return nil, "", err
		}
		if _, err := part.Write(image.contents); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}

	return body.Bytes(), w.FormDataContentType(), nil
}

// quoteEscaper escapes a file name in a part header, as Go's multipart
// writer does, and keeps a line break from starting another header.
var quoteEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "%0D", "\n", "%0A")
