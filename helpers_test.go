package pushover_test

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	pushover "github.com/francofgp/laravel-pushover-go"
)

// globalToken is the PUSHOVER_TOKEN of the test application, the token of
// PHP's IntegrationTest and of the compat fixtures.
const globalToken = "global-application-token"

// key is a user key of the 30 characters Pushover's keys have.
const key = "pushover-key-30characters-long"

// newApp builds a test application with the package installed and
// PUSHOVER_TOKEN set to globalToken. The returned posts records the body of
// each request the application sends, in order.
func newApp(t testing.TB, with ...laraveltest.Option) (*laraveltest.Client, *posts) {
	t.Helper()

	sent := &posts{t: t}
	with = append([]laraveltest.Option{laraveltest.Env(map[string]string{"PUSHOVER_TOKEN": globalToken})}, with...)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pushover.New()},
		HTTP: func(client *httpclient.Client) *httpclient.Client {
			return client.BeforeSending(sent.record)
		},
	}, with...)

	return client, sent
}

// posts records the multipart bodies of the requests an application sends.
type posts struct {
	t    testing.TB
	mu   sync.Mutex
	list []post
}

// post is a request's multipart form: its fields and files, in order.
type post struct {
	URL    string
	Fields []pushover.Param
	Files  []file
}

type file struct {
	Field, Name, ContentType string
	Contents                 []byte
}

func (p *posts) record(req *http.Request) error {
	if req.Method != http.MethodPost {
		return nil
	}
	sent := post{URL: req.URL.String()}
	mediaType, params, _ := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if mediaType != "multipart/form-data" || req.GetBody == nil {
		p.t.Errorf("%s was sent as %q, not as multipart/form-data", req.URL, mediaType)
		return nil
	}
	body, err := req.GetBody()
	if err != nil {
		return err
	}
	defer body.Close()
	form := multipart.NewReader(body, params["boundary"])
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		contents, err := io.ReadAll(part)
		if err != nil {
			return err
		}
		if part.FileName() == "" {
			sent.Fields = append(sent.Fields, pushover.Param{Name: part.FormName(), Value: string(contents)})
			continue
		}
		sent.Files = append(sent.Files, file{Field: part.FormName(), Name: part.FileName(), ContentType: part.Header.Get("Content-Type"), Contents: bytes.Clone(contents)})
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = append(p.list, sent)

	return nil
}

// all returns the requests sent so far.
func (p *posts) all() []post {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]post(nil), p.list...)
}

// only returns the only request sent, failing the test if there's another
// number of them.
func (p *posts) only() post {
	p.t.Helper()
	all := p.all()
	if len(all) != 1 {
		p.t.Fatalf("%d requests were sent, want 1: %+v", len(all), all)
	}

	return all[0]
}

// field returns the value of the field named name.
func (p post) field(name string) (string, bool) {
	for _, field := range p.Fields {
		if field.Name == name {
			return field.Value, true
		}
	}

	return "", false
}

// user is a notifiable with a Pushover route.
type user struct {
	route pushover.Receiver
}

func (u user) PushoverRoute() pushover.Receiver { return u.route }

// alert is a notification with a Pushover message.
type alert struct {
	message pushover.Message
}

func (n alert) Messages(user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.message}}, nil
}

// fields returns the multipart fields PHP's IntegrationTest expects, with
// token as the token and the rest as the integration message sends them.
func integrationFields(token, html string) []pushover.Param {
	return []pushover.Param{
		{Name: "token", Value: token},
		{Name: "message", Value: map[string]string{"0": "Message text", "1": "Message <b>text</b>"}[html]},
		{Name: "title", Value: "Message title"},
		{Name: "timestamp", Value: "123456789"},
		{Name: "priority", Value: "2"},
		{Name: "url", Value: "http://example.com"},
		{Name: "url_title", Value: "Example Website"},
		{Name: "sound", Value: "boing"},
		{Name: "retry", Value: "60"},
		{Name: "expire", Value: "600"},
		{Name: "html", Value: html},
		{Name: "monospace", Value: "0"},
		{Name: "callback", Value: ""},
		{Name: "ttl", Value: ""},
		{Name: "user", Value: key},
		{Name: "device", Value: "iphone,desktop"},
	}
}

// reset forgets the requests sent so far.
func (p *posts) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = nil
}
