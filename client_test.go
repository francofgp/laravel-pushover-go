package pushover_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	pushover "github.com/francofgp/laravel-pushover-go"
)

func assertFields(t *testing.T, got post, want ...pushover.Param) {
	t.Helper()
	if got.URL != pushover.APIURL {
		t.Errorf("the request went to %s, want %s", got.URL, pushover.APIURL)
	}
	if !slices.Equal(got.Fields, want) {
		t.Errorf("fields =\n%v\nwant\n%v", got.Fields, want)
	}
}

func TestItCanSendARequestToPushover(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.JSON(map[string]any{"status": 1}))

	res, err := pushover.NewClient("new-application-token-12345678").Send(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != http.StatusOK {
		t.Errorf("Send returned status %d", res.Status)
	}
	assertFields(t, posts.only(), pushover.Param{Name: "token", Value: "new-application-token-12345678"})
}

func TestItCanSendARequestWithAnOverriddenToken(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client)

	if _, err := pushover.NewClient("new-application-token-12345678").Send(client.Context(), pushover.Param{Name: "token", Value: "dynamic-application-token-1234"}); err != nil {
		t.Fatal(err)
	}
	assertFields(t, posts.only(), pushover.Param{Name: "token", Value: "dynamic-application-token-1234"})
}

func TestItCanAcceptParametersForASendRequest(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client)

	if _, err := pushover.NewClient("new-application-token-12345678").Send(client.Context(), pushover.Param{Name: "content", Value: "content of message"}); err != nil {
		t.Fatal(err)
	}
	assertFields(t, posts.only(),
		pushover.Param{Name: "token", Value: "new-application-token-12345678"},
		pushover.Param{Name: "content", Value: "content of message"},
	)
}

func TestAParameterGivenTwiceKeepsItsFirstPlace(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client)

	_, err := pushover.NewClient("token").Send(client.Context(),
		pushover.Param{Name: "message", Value: "first"},
		pushover.Param{Name: "title", Value: "title"},
		pushover.Param{Name: "message", Value: "second"},
		pushover.Param{Name: "empty", Value: ""},
	)
	if err != nil {
		t.Fatal(err)
	}
	assertFields(t, posts.only(),
		pushover.Param{Name: "token", Value: "token"},
		pushover.Param{Name: "message", Value: "second"},
		pushover.Param{Name: "title", Value: "title"},
		pushover.Param{Name: "empty", Value: ""},
	)
}

func TestItThrowsAnExceptionWhenPushoverReturnsAnErrorWithInvalidJSON(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.Text("not json").WithStatus(400))

	_, err := pushover.NewClient("token").Send(client.Context())
	rejected, ok := errors.AsType[*pushover.RejectedError](err)
	if !ok {
		t.Fatalf("Send returned %v, want a *RejectedError", err)
	}
	if err.Error() != "Pushover responded with an error (400)" || rejected.Status != 400 || rejected.Errors != nil {
		t.Errorf("Send returned %q with status %d and errors %v", err, rejected.Status, rejected.Errors)
	}
	if rejected.Response == nil || string(rejected.Response.Body) != "not json" {
		t.Errorf("the error doesn't keep Pushover's answer")
	}
}

func TestItThrowsAnExceptionWhenPushoverReturnsAnErrorWithValidJSON(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.JSON(map[string]any{"errors": []any{"error_message_1", "error_message_2"}}).WithStatus(400))

	_, err := pushover.NewClient("token").Send(client.Context())
	want := "Pushover responded with an error (400): error_message_1, error_message_2"
	if err == nil || err.Error() != want {
		t.Errorf("Send returned %v, want %q", err, want)
	}
}

func TestItListsErrorsThatArentTextAsJSON(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.Text(`{"errors":["text",7,{"a":1}],"status":0}`).WithStatus(400))

	_, err := pushover.NewClient("token").Send(client.Context())
	want := `Pushover responded with an error (400): text, 7, {"a":1}`
	if err == nil || err.Error() != want {
		t.Errorf("Send returned %v, want %q", err, want)
	}
}

func TestOnlyAPermanentStatusStopsTheRetries(t *testing.T) {
	for status, permanent := range map[int]bool{400: true, 401: true, 404: true, 408: false, 409: false, 429: false, 500: false, 503: false} {
		client, _ := newApp(t)
		httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.Status(status))

		_, err := pushover.NewClient("token").Send(client.Context())
		rejected, ok := errors.AsType[*pushover.RejectedError](err)
		if !ok {
			t.Fatalf("a %d answer returned %v, want a *RejectedError", status, err)
		}
		if rejected.Permanent() != permanent {
			t.Errorf("a %d answer is permanent: %t, want %t", status, rejected.Permanent(), permanent)
		}
		if want := "Pushover responded with an error (" + strconv.Itoa(status) + ")"; err.Error() != want {
			t.Errorf("a %d answer reads %q, want %q", status, err, want)
		}
	}
}

func TestItThrowsAnExceptionWhenPushoverReturnsNothing(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.FailedConnection())

	_, err := pushover.NewClient("token").Send(client.Context())
	if _, ok := errors.AsType[*pushover.CommunicationError](err); !ok {
		t.Fatalf("Send returned %v, want a *CommunicationError", err)
	}
	if !strings.HasPrefix(err.Error(), "The communication with Pushover failed because `0 - httpclient: ") || !strings.HasSuffix(err.Error(), "`") {
		t.Errorf("the error reads %q", err)
	}
	if permanent, ok := errors.AsType[interface {
		error
		Permanent() bool
	}](err); ok && permanent.Permanent() {
		t.Error("a failed connection is permanent: a queued notification wouldn't try again")
	}
}

func TestItThrowsAnExceptionWhenAnUnknownCommunicationErrorOccurred(t *testing.T) {
	unknown := errors.New("something unexpected")
	client, _ := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		customize := options.HTTP
		options.HTTP = func(c *httpclient.Client) *httpclient.Client {
			return customize(c).BeforeSending(func(*http.Request) error { return unknown })
		}
	}))
	httpclienttest.New(client)

	_, err := pushover.NewClient("token").Send(client.Context())
	if _, ok := errors.AsType[*pushover.CommunicationError](err); !ok {
		t.Fatalf("Send returned %v, want a *CommunicationError", err)
	}
	if want := "The communication with Pushover failed because `0 - something unexpected`"; err.Error() != want {
		t.Errorf("the error reads %q, want %q", err, want)
	}
	if !errors.Is(err, unknown) {
		t.Errorf("the error doesn't wrap the cause: %v", err)
	}
}

func TestTheClientHidesItsToken(t *testing.T) {
	c := pushover.NewClient("secret-application-token")
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if got := fmt.Sprintf(format, c); strings.Contains(got, "secret") {
			t.Errorf("%s prints the token: %s", format, got)
		}
	}
}

// sendImage sends a message with image and returns the request.
func sendImage(t *testing.T, client *laraveltest.Client, posts *posts, image string) post {
	t.Helper()
	_, err := pushover.NewClient("token").Send(client.Context(),
		pushover.Param{Name: "message", Value: "With an image"},
		pushover.Param{Name: "image", Value: image},
		pushover.Param{Name: "sound", Value: "boing"},
	)
	if err != nil {
		t.Fatal(err)
	}
	sent := posts.only()
	if _, ok := sent.field("image"); ok {
		t.Error("the image is sent as a field")
	}
	assertFields(t, sent,
		pushover.Param{Name: "token", Value: "token"},
		pushover.Param{Name: "message", Value: "With an image"},
		pushover.Param{Name: "sound", Value: "boing"},
	)

	return sent
}

func assertPixel(t *testing.T, sent post, name string) {
	t.Helper()
	pixel, err := os.ReadFile("testdata/pixel.png")
	if err != nil {
		t.Fatal(err)
	}
	if len(sent.Files) != 1 {
		t.Fatalf("%d files were attached, want 1", len(sent.Files))
	}
	got := sent.Files[0]
	if got.Field != "attachment" || got.Name != name || got.ContentType != "image/png" || !bytes.Equal(got.Contents, pixel) {
		t.Errorf("attached %s %q as %s (%d bytes), want attachment %q as image/png (%d bytes)", got.Field, got.Name, got.ContentType, len(got.Contents), name, len(pixel))
	}
}

func assertNoFile(t *testing.T, sent post) {
	t.Helper()
	if len(sent.Files) != 0 {
		t.Errorf("%d files were attached, want none", len(sent.Files))
	}
}

func TestItAttachesALocalImage(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	assertPixel(t, sendImage(t, client, posts, "testdata/pixel.png"), "pixel.png")
}

func TestItAttachesAnImageFromAnAbsolutePath(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))
	path, err := filepath.Abs("testdata/pixel.png")
	if err != nil {
		t.Fatal(err)
	}

	assertPixel(t, sendImage(t, client, posts, path), "pixel.png")
}

func TestARelativePathIsReadFromTheBasePath(t *testing.T) {
	base := t.TempDir()
	pixel, err := os.ReadFile("testdata/pixel.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "images", "dot.png"), pixel, 0o644); err != nil {
		t.Fatal(err)
	}
	client, posts := newApp(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	assertPixel(t, sendImage(t, client, posts, "images/dot.png"), "dot.png")
}

func TestItAttachesAnImageFromAURL(t *testing.T) {
	pixel, err := os.ReadFile("testdata/pixel.png")
	if err != nil {
		t.Fatal(err)
	}
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().
		Respond("api.pushover.net/*", httpclienttest.Status(200)).
		Respond("example.com/images/*", httpclienttest.Status(200).WithBody(pixel))

	assertPixel(t, sendImage(t, client, posts, "https://example.com/images/logo.png?size=2"), "logo.png?size=2")
}

func TestItSendsWithoutTheImageWhenItIsNotAnImage(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().
		Respond("api.pushover.net/*", httpclienttest.Status(200)).
		Respond("example.com/*", httpclienttest.Text("<html></html>"))

	assertNoFile(t, sendImage(t, client, posts, "testdata/not-an-image.txt"))
	posts.reset()
	assertNoFile(t, sendImage(t, client, posts, "https://example.com/page.html"))
}

// largePNG returns a file that starts like a PNG and is size bytes long.
func largePNG(size int) []byte {
	return append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, size-8)...)
}

func TestItSendsWithoutTheImageWhenTheFileIsTooLarge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.png")
	if err := os.WriteFile(path, largePNG(pushover.ImageSizeLimit+1), 0o644); err != nil {
		t.Fatal(err)
	}
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	assertNoFile(t, sendImage(t, client, posts, path))
}

func TestItAttachesAnImageOfExactlyTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "limit.png")
	if err := os.WriteFile(path, largePNG(pushover.ImageSizeLimit), 0o644); err != nil {
		t.Fatal(err)
	}
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	if sent := sendImage(t, client, posts, path); len(sent.Files) != 1 || len(sent.Files[0].Contents) != pushover.ImageSizeLimit {
		t.Errorf("an image of %d bytes wasn't attached whole", pushover.ImageSizeLimit)
	}
}

func TestItSendsWithoutTheImageWhenTheDownloadIsTooLarge(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().
		Respond("api.pushover.net/*", httpclienttest.Status(200)).
		Respond("example.com/*", httpclienttest.Status(200).WithBody(largePNG(pushover.ImageSizeLimit+1)))

	assertNoFile(t, sendImage(t, client, posts, "https://example.com/large.png"))
}

func TestItSendsWithoutTheImageWhenTheDownloadAnnouncesALargeFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(pushover.ImageSizeLimit+1))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(largePNG(64))
	}))
	defer server.Close()
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().
		Respond("api.pushover.net/*", httpclienttest.Status(200)).
		AllowStrayRequests(server.URL + "/*")

	started := time.Now()
	assertNoFile(t, sendImage(t, client, posts, server.URL+"/large.png"))
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("the send waited %s for a body it didn't need", elapsed)
	}
}

func TestItSendsWithoutTheImageWhenItCannotBeDownloaded(t *testing.T) {
	for _, answer := range []httpclienttest.Answer{httpclienttest.Status(404).WithBody([]byte("\x89PNG\r\n\x1a\n")), httpclienttest.FailedConnection()} {
		client, posts := newApp(t)
		httpclienttest.New(client).PreventStrayRequests().
			Respond("api.pushover.net/*", httpclienttest.Status(200)).
			Respond("example.com/*", answer)

		assertNoFile(t, sendImage(t, client, posts, "https://example.com/missing.png"))
	}
}

func TestItSendsWithoutTheImageWhenThePathDoesNotExist(t *testing.T) {
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	assertNoFile(t, sendImage(t, client, posts, "testdata/missing.png"))
	posts.reset()
	assertNoFile(t, sendImage(t, client, posts, "testdata"))
}

func TestItOnlyDownloadsHTTPAndHTTPSURLs(t *testing.T) {
	path, err := filepath.Abs("testdata/pixel.png")
	if err != nil {
		t.Fatal(err)
	}
	client, posts := newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	for _, image := range []string{"file://" + filepath.ToSlash(path), "ftp://example.com/pixel.png", "data:image/png;base64,iVBORw0KGgo="} {
		posts.reset()
		assertNoFile(t, sendImage(t, client, posts, image))
	}
}

func TestARequestTheFakeDoesntAnswerFailsTheSend(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).PreventStrayRequests()

	_, err := pushover.NewClient("token").Send(client.Context())
	if !errors.Is(err, httpclient.ErrNotFaked) {
		t.Errorf("Send returned %v, want httpclient.ErrNotFaked", err)
	}
	if _, ok := errors.AsType[*pushover.CommunicationError](err); ok {
		t.Error("an unfaked request is a *CommunicationError, which the channel reports as sent")
	}

	client, _ = newApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))
	_, err = pushover.NewClient("token").Send(client.Context(), pushover.Param{Name: "image", Value: "https://example.com/pixel.png"})
	if !errors.Is(err, httpclient.ErrNotFaked) {
		t.Errorf("an unfaked image download returned %v, want httpclient.ErrNotFaked", err)
	}
}

func TestAnErrorAnswerIsARejectionWhenTheApplicationsClientFailsOnIt(t *testing.T) {
	client, _ := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		customize := options.HTTP
		options.HTTP = func(c *httpclient.Client) *httpclient.Client { return customize(c).EnsureSuccessful() }
	}))
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.JSON(map[string]any{"errors": []string{"invalid"}}).WithStatus(400))

	_, err := pushover.NewClient("token").Send(client.Context())
	rejected, ok := errors.AsType[*pushover.RejectedError](err)
	if !ok || rejected.Status != 400 || err.Error() != "Pushover responded with an error (400): invalid" {
		t.Errorf("Send returned %v, want a *RejectedError", err)
	}
}

func TestAnImageOfZeroIsSkippedLikeInPHP(t *testing.T) {
	base := t.TempDir()
	pixel, err := os.ReadFile("testdata/pixel.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "0"), pixel, 0o644); err != nil {
		t.Fatal(err)
	}
	client, posts := newApp(t, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	assertNoFile(t, sendImage(t, client, posts, "0"))
}

func TestARejectionIsTracedByItsStatus(t *testing.T) {
	client, _ := newApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.JSON(map[string]any{"errors": []string{"invalid"}}).WithStatus(400))

	_, err := pushover.NewClient("token").Send(client.Context())
	rejected, ok := errors.AsType[*pushover.RejectedError](err)
	if !ok {
		t.Fatalf("Send returned %v", err)
	}
	if errorType, description := rejected.TraceSummary(); errorType != "400" || description != "Pushover rejected the message with HTTP 400" {
		t.Errorf("TraceSummary() = %q, %q", errorType, description)
	}
}
