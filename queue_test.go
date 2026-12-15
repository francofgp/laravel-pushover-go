package pushover_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/eventtest"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/queue"

	pushover "github.com/francofgp/laravel-pushover-go"
)

// newQueueApp builds a test application whose queued jobs wait in the
// database queue, in an in-memory SQLite database, until the test runs the
// worker.
func newQueueApp(t *testing.T, with ...laraveltest.Option) (*laraveltest.Client, *posts) {
	t.Helper()

	return newApp(t, append([]laraveltest.Option{
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.Drivers = []db.Driver{sqlite.Driver}
			options.Migrations = []db.Migration{{Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables}}
		}),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
		laraveltest.Queue("database"),
	}, with...)...)
}

// work runs the worker until the queue has no job ready.
func work(client *laraveltest.Client) {
	client.Command("queue:work --stop-when-empty").AssertSuccessful()
}

func TestAQueuedNotificationIsSentByTheWorker(t *testing.T) {
	client, posts := newQueueApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	err := notification.Queue(client.Context(), alert{pushover.Message{Content: "Backup finished", Priority: pushover.PriorityHigh}}, user{pushover.Key(key).ToDevice("iphone")})
	if err != nil {
		t.Fatal(err)
	}
	if sent := posts.all(); len(sent) != 0 {
		t.Fatal("Queue sent the message at once")
	}
	client.AssertDatabaseCount("jobs", 1)

	work(client)

	sent := posts.only()
	for name, want := range map[string]string{"token": globalToken, "message": "Backup finished", "priority": "1", "user": key, "device": "iphone"} {
		if got, _ := sent.field(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	client.AssertDatabaseCount("jobs", 0)
	client.AssertDatabaseCount("failed_jobs", 0)
}

func TestAQueuedNotificationAttachesItsImageOnTheWorker(t *testing.T) {
	client, posts := newQueueApp(t)
	httpclienttest.New(client).PreventStrayRequests().Respond("api.pushover.net/*", httpclienttest.Status(200))

	if err := notification.Queue(client.Context(), alert{pushover.Message{Content: "With an image", Image: "testdata/pixel.png"}}, user{pushover.Key(key)}); err != nil {
		t.Fatal(err)
	}
	work(client)

	assertPixel(t, posts.only(), "pixel.png")
}

func TestTheQueuedJobHidesTheMessageAndTheToken(t *testing.T) {
	client, _ := newQueueApp(t)

	err := notification.Queue(client.Context(), alert{pushover.Message{Content: "secret message"}}, user{pushover.Key(key).Token("secret-receiver-token")})
	if err != nil {
		t.Fatal(err)
	}
	type job struct{ Payload string }
	jobs, err := db.Table("jobs").Get[job](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs {
		for _, secret := range []string{"secret message", "secret-receiver-token", key} {
			if strings.Contains(j.Payload, secret) {
				t.Errorf("the job holds %q in plain text: %s", secret, j.Payload)
			}
		}
	}
}

func TestARefusalFailsTheJobWithoutRetrying(t *testing.T) {
	client, _ := newQueueApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.JSON(map[string]any{"errors": []string{"user identifier is invalid"}}).WithStatus(400))

	if err := notification.Queue(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(key)}); err != nil {
		t.Fatal(err)
	}
	work(client)

	client.AssertDatabaseCount("jobs", 0)
	client.AssertDatabaseCount("failed_jobs", 1)
}

func TestAServerErrorIsRetriedLater(t *testing.T) {
	client, _ := newQueueApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.Status(500))

	if err := notification.Queue(client.Context(), alert{pushover.Message{Content: "text"}}, user{pushover.Key(key)}); err != nil {
		t.Fatal(err)
	}
	work(client)

	client.AssertDatabaseCount("jobs", 1)
	client.AssertDatabaseCount("failed_jobs", 0)
}

func TestAWrongKeyOrAMissingTokenFailsTheJobWithoutRetrying(t *testing.T) {
	for name, receiver := range map[string]pushover.Receiver{"wrong key": pushover.Key("too-short"), "missing token": pushover.Key(key)} {
		t.Run(name, func(t *testing.T) {
			client, _ := newQueueApp(t, laraveltest.Env(map[string]string{"PUSHOVER_TOKEN": ""}))
			http := httpclienttest.New(client)

			if err := notification.Queue(client.Context(), alert{pushover.Message{Content: "text"}}, user{receiver}); err != nil {
				t.Fatal(err)
			}
			work(client)

			http.AssertNothingSent()
			client.AssertDatabaseCount("jobs", 0)
			client.AssertDatabaseCount("failed_jobs", 1)
		})
	}
}

func TestAQueuedNotificationReportsAFailedConnectionWithTheEvent(t *testing.T) {
	client, _ := newQueueApp(t)
	httpclienttest.New(client).Respond("api.pushover.net/*", httpclienttest.FailedConnection())
	events := eventtest.New(client)
	receiver := pushover.UserKey(key).ToDevice("iphone").Token("receiver-token")

	if err := notification.Queue(client.Context(), alert{pushover.Message{Content: "text"}}, user{receiver}); err != nil {
		t.Fatal(err)
	}
	work(client)

	events.AssertDispatched(func(e pushover.NotificationFailed) bool {
		return e.Receiver == receiver && e.Message.Content == "text"
	})
	client.AssertDatabaseCount("jobs", 0)
	client.AssertDatabaseCount("failed_jobs", 0)
}

func TestAQueuedEmergencyWithoutItsTimesFailsWhenItsQueued(t *testing.T) {
	client, _ := newQueueApp(t)

	err := notification.Queue(client.Context(), alert{pushover.Message{Content: "text", Priority: pushover.PriorityEmergency}}, user{pushover.Key(key)})
	if err == nil || !strings.HasSuffix(err.Error(), "Priority set to emergency, but no retry or expire time supplied.") {
		t.Errorf("Queue returned %v", err)
	}
	client.AssertDatabaseCount("jobs", 0)
}
