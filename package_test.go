package pushover_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	pushover "github.com/francofgp/laravel-pushover-go"
)

func TestThePackageReadsTheTokenFromTheEnvironment(t *testing.T) {
	client, _ := newApp(t, laraveltest.Env(map[string]string{"PUSHOVER_TOKEN": "test-token"}))

	cfg := pushover.From(client.Context()).Config()
	if cfg.Token != "test-token" {
		t.Errorf("Token = %q, want test-token", cfg.Token)
	}
	for _, format := range []string{"%v", "%+v", "%s"} {
		if got := fmt.Sprintf(format, cfg); strings.Contains(got, "test-token") {
			t.Errorf("%s prints the token: %s", format, got)
		}
	}
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("config", "pushover", cfg)
	if strings.Contains(logged.String(), "test-token") {
		t.Errorf("slog logs the token: %s", logged.String())
	}
}

func TestTheApplicationCanChangeTheToken(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pushover.New(func(cfg *pushover.Config) { cfg.Token = "changed-token" })},
	}, laraveltest.Env(map[string]string{"PUSHOVER_TOKEN": "test-token"}))

	if got := pushover.From(client.Context()).Config().Token; got != "changed-token" {
		t.Errorf("Token = %q, want changed-token", got)
	}
}

func TestTheApplicationStartsWithoutAToken(t *testing.T) {
	client, _ := newApp(t, laraveltest.Env(map[string]string{"PUSHOVER_TOKEN": ""}))

	if got := pushover.From(client.Context()).Config().Token; got != "" {
		t.Errorf("Token = %q, want none", got)
	}
}

func TestThePackageCanBeRegisteredAgain(t *testing.T) {
	p := pushover.New()
	if _, err := laravel.Migrations(laravel.Options{Packages: []laravel.Package{p}}); err != nil {
		t.Fatal(err)
	}
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{p}})
}

func TestTheChannelIsNamedPushover(t *testing.T) {
	if got := pushover.Channel.Name(); got != "pushover" {
		t.Errorf("Channel.Name() = %q: queued notifications look the channel up by name", got)
	}
}
