# Contributing to Lazybrew

Thanks for helping. Lazybrew is a keyboard-driven terminal UI for Homebrew on macOS.
[AGENTS.md](AGENTS.md) describes the architecture and the rules the code follows;
it is written for coding agents but is the best map of the project for people too.

## Set up

You need macOS, Go 1.26 or newer and Homebrew.

```sh
go run .          # run the TUI (terminal at least 44 columns by 14 rows)
```

## Before you open a pull request

```sh
go fmt ./...
go vet ./...
go test -race ./...
GOOS=darwin GOARCH=arm64 go build -o /tmp/lazybrew-arm64 .
GOOS=darwin GOARCH=amd64 go build -o /tmp/lazybrew-amd64 .
```

CI runs the same checks on macOS and also fails on unformatted code.

## Tests

- Use the standard `testing` package. Tests never touch your Homebrew: they use a fake
  `brew` (`fakeBrew` in `pkg/commands`) and the model helpers in `pkg/gui`.
- Fix a bug or change behaviour with a focused regression test that fails without your change.
- **Golden screens.** `pkg/gui/golden_test.go` compares a few rendered screens
  (minimum size, wide, popups) to `pkg/gui/testdata/*.golden`. If you change the layout on
  purpose, run `go test ./pkg/gui -run TestGoldenScreens -update` and review the diff in your PR.
- **Real Homebrew.** `LAZYBREW_REAL_BREW=1 go test ./pkg/commands -run TestRealHomebrew -v`
  reads from your real Homebrew (read-only, auto-update off). It also runs nightly in CI so
  upstream format changes are noticed early. Do not make these run by default.

## Commits and branches

Use branch names like `feat/package-search` and
[Conventional Commits](https://www.conventionalcommits.org/) such as `feat: add package search`.
Pull requests are squash-merged.

## Safety rules worth knowing

Anything that changes Homebrew state must show the full command and wait for confirmation,
package and tap names are validated with `commands.ValidIdentifier`, and Brewfiles are only
run with an explicit trust warning. See [AGENTS.md](AGENTS.md) for the full list.
