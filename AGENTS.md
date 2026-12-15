# AGENTS.md · laravel-pushover-go

Port of `laravel-notification-channels/pushover` (PHP) to Laravel for Go (`go.laravel.com`). See `README.md`.
PHP original, for reference: `../pushover-php` (tag 6.0.0; its `tests/` describe what the package does). The same
package for Laravel for Rust: `../pushover-rust`. Research, plan and evidence: `../Workbench/projects/laravel-go/2026-12-pushover/`.

## Commands

- `gofmt -w .` · `go vet ./...` · `go mod tidy -diff` · `go test -race ./...` before committing. CI runs them on Linux,
  Windows and macOS, plus staticcheck, govulncheck, `go -C scripts/check-module-archive run .`, a 90% coverage floor,
  typos, zizmor, actionlint and the PHP fixtures check (`compat/run.sh`, needs PHP 8.3+ with `exif`, and Composer).
  `.github/workflows/nightly.yml` tests against go.laravel.com@0.x (the framework's development branch) every night.
- Actions are pinned by commit SHA with the version in a comment; Dependabot updates them and `go.laravel.com`.
- Go 1.27: `GOTOOLCHAIN=auto` downloads it when the installed Go is older. `-race` needs cgo (CI has it).
- New dependencies: exact need only, a version published at least 7 days ago (security fixes excepted).

## Structure

- `pushover.go`: package doc, `Config`, `Package`, `New`, `From`, `Register` (PHP's `PushoverServiceProvider`).
- `channel.go`: `Notifiable`, `Channel` (`notification.NewChannel("pushover", ...)`, PHP's `PushoverChannel`) and the
  `NotificationFailed` event. Its `send` mirrors PHP's `PushoverChannel::send`.
- `client.go`: `Client` (PHP's `Pushover`), `Param`, the multipart body. `image.go`: the image attachment.
- `message.go`, `receiver.go`: `Message` (with `Format` and `Priority`) and `Receiver`. Their JSON (`storedMessage`,
  `storedReceiver`) is what queued notifications store: keep its shape, pinned by tests.
- `errors.go`: `RejectedError`, `CommunicationError` and the `Err*` sentinels (`permanentError`: not retried).
- Tests: `message_test.go`, `receiver_test.go` and `image_test.go` are internal; the rest are `package pushover_test`,
  one file per PHP test class plus `queue_test.go` and `compat_test.go`. `helpers_test.go` builds the test application
  and records each request's multipart body in order.
- `compat/`: `cases.json` (the Rust port's, with images in `testdata/`), the PHP generator of `compat/fixtures/*.json`
  and `run.sh`. Don't edit the fixtures by hand: regenerate them.

## Rules

- Parity with the PHP package is the point: same parameters, values, order and messages. A deliberate difference goes
  to the README ("Differences from the PHP package") and to `parity.toml` as `diverged`.
- New behavior of a PHP ability gets a test, and its `[[ability]]` in `parity.toml` lists that test.
- Keep the channel name `"pushover"` and the stored JSON: queued jobs look the channel up by name and decode that JSON.
- Keep `go.laravel.com` on its latest release (Dependabot): the package-port directory ranks ports that fall two
  framework releases behind lower.
- Releases are consecutive patch tags (`v0.1.1`, `v0.1.2`, ...) with a `CHANGELOG.md` entry; `release.yml` creates the
  GitHub release. Never move or delete a published tag. Pushing and tagging only when the maintainer asks.
