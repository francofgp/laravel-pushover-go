# Contributing

Please open an issue before a substantial change. Include tests for observable behavior and update the README when
the public API changes.

This package is a port: the PHP package's parameters, values, order and messages define its contract. A deliberate
difference goes to the README's "Differences from the PHP package" and to `parity.toml` as `diverged`, and a new
ability of the PHP package gets an `[[ability]]` in `parity.toml` with the test that covers it.

Before a pull request, run:

```shell
gofmt -w .
go vet ./...
go mod tidy -diff
go test -race ./...
```

CI also runs the tests on Windows and macOS, staticcheck, govulncheck, a coverage floor of 90%, typos, zizmor and
actionlint, and `compat/run.sh`, which regenerates `compat/fixtures` with the PHP package and fails if they changed.
To add a case, add it to `compat/cases.json` and run `compat/run.sh` with PHP 8.3+ (with the `exif` extension) and
Composer: it writes the new fixture and fails until you commit it. `compat_test.go` replays every fixture. The cases are the Rust port's
([laravel-pushover-rust](https://github.com/francofgp/laravel-pushover-rust)) with the images in `testdata/`: add a
new case to both. CI also checks the module archive with `go -C scripts/check-module-archive run .`. A nightly workflow runs govulncheck,
the tests against Laravel for Go's development branch (`0.x`), and 500 random cases (`compat/fuzz.py`, seeded with the
date) through the PHP package and the port. Read [AGENTS.md](AGENTS.md) for the package's conventions.
