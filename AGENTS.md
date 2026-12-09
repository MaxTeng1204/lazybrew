# AGENTS.md

Guidance for AI coding agents working on this repository. Adapted from
[lazygit's AGENTS.md](https://github.com/jesseduffield/lazygit/blob/master/AGENTS.md).

## Project overview

Lazybrew is a keyboard-driven terminal UI for Homebrew on macOS, with a
lazygit-inspired list and details layout. It uses Go 1.26 or newer, Bubble Tea v2,
Bubbles v2, Lip Gloss v2, and a pseudo-terminal for interactive Homebrew commands.

The layout follows lazygit and lazydocker's small root entry point and
responsibility-based packages:

- `main.go` — startup, platform checks, and locating `brew`.
- `pkg/commands/homebrew.go` — Homebrew reads, data types, parsing, identifier
  validation, command display, and output sanitization.
- `pkg/commands/homebrew_test.go` — Homebrew unit tests using a fake `brew`.
- `pkg/gui/model.go` — Bubble Tea `Init`, `Update`, page state, navigation,
  and refreshes; `NewModel` constructs the UI for the root entry point.
- `pkg/gui/sort.go` — per-tab sort order, its comparators, and the sort popup.
- `pkg/gui/boot.go` — startup screen steps, their status, and rendering.
- `pkg/gui/view.go` — `View`, layout, rendering, footer, and keyboard help.
- `pkg/gui/mouse.go` — click handling, wheel scrolling, and pane focus.
- `pkg/gui/actions.go` — contextual actions, confirmation, and input handling.
- `pkg/gui/command.go` — interactive command execution, PTY messages, input,
  and resizing; this stays with the UI because it produces Bubble Tea events.
- `pkg/gui/*_test.go` — UI and command integration tests using a fake `brew`.
- `pkg/gui/golden_test.go` and `pkg/gui/testdata/` — rendered screens compared to golden files.
- `pkg/commands/real_homebrew_test.go` — opt-in read-only tests against a real Homebrew.
- `CONTRIBUTING.md`, `.github/` — contributor guide, PR template, Dependabot and the nightly real-Homebrew workflow.
- `.github/workflows/ci.yml` — verification and macOS builds.

Dependencies flow from `main` to `gui` to `commands`. Keep Homebrew reads
independent of the UI; `commands` must not import `gui` or Bubble Tea. Reuse
existing helpers and components before adding packages, dependencies, or
abstractions.

## Common commands

Run commands from the repository root. This project uses Go directly; there is
no `justfile` or Makefile.

- `go run .` — run the TUI; requires macOS, Homebrew on `PATH`, and a terminal
  at least 44 columns by 14 rows.
- `go install .` — install the binary into the Go binary directory.
- `go fmt ./...` — format Go code. Run before committing Go changes.
- `go build .` — build the binary. It does not compile `_test.go` files, so also
  run tests when changing types, interfaces, or helpers used by tests.
- `go test ./...` — run all tests.
- `go test ./... -run '^TestName$'` — run a focused test.
- `go test -race ./...` — run all tests with the race detector, as CI does.
- `go vet ./...` — run static checks.
- `GOOS=darwin GOARCH=arm64 go build -o /tmp/lazybrew-arm64 .` — build for
  Apple Silicon, as CI does.
- `GOOS=darwin GOARCH=amd64 go build -o /tmp/lazybrew-amd64 .` — build for
  Intel Macs, as CI does.

For Go changes, run formatting, vet, race tests, and both macOS builds before
handing off. Report checks that could not run and why. Documentation-only
changes do not need a Go test run.

## Prefer gopls MCP tools for Go symbol questions

When gopls MCP tools are available, prefer them for type-aware questions about
Go code: symbol references, fuzzy symbol searches, and package APIs.

Use `rg` for strings, comments, config keys, non-Go files, and other textual
searches. If gopls tools are unavailable, fall back to `rg` silently; do not
install or start a server just for the task.

## Don't read results immediately after a refresh

`load`, `refresh`, and `refreshAfterCommand` schedule Homebrew reads through
`tea.Cmd`. The new rows arrive later as `pageLoaded` messages and are applied
by `Update`; calling a refresh does not synchronously populate the inventory.

Preserve the request IDs in `pageState` and `pageLoaded`. They prevent an old
search or refresh from overwriting newer results. Apply logic that needs fresh
rows when the matching message is handled.

## Keep live search results tied to the current query

The shared search field filters the current list locally outside Discover.
Discover searches the Homebrew catalog as users type. On a query change,
advance the request ID before waiting for the debounce timer, clear the old
rows, and sync the table. Enter and Tab return focus to the list, so old
results must stop accepting package actions as soon as the query changes.

An empty Discover search lists the most installed packages from the analytics
(`commands.PopularEntries`) instead of running `brew search`, then enriches them
with one `brew info` call per kind (`commands.EnrichEntries`). The first load
keeps `loading` set until `popularEnriched` arrives, so per-row lookups stay
off; the ignored-if-stale request ID applies to it too. Without analytics it
falls back to the full catalog search, and `pageState.waiting` parks the load
until `installCountsLoaded`.

Table cells are built for the visible window in `listView`; `syncTable` only
sets placeholder rows so the table knows the row count. Sort keys are looked up
once per row in `sortList`, not per comparison.

Discover cache hits can update rows synchronously. Keep the cache bounded and
store only successful results. Clone row slices when filling or reading the
cache because selected package details can update displayed rows. Ctrl+R
bypasses the cache, and Homebrew changes invalidate it.

## Keep model changes in the Bubble Tea event loop

Do Homebrew I/O in commands or workers and send results back as messages.
Workers must not mutate the model, table, or viewports directly. Capture the
inputs a command needs before starting it; clone argument slices when they
could otherwise share mutable state.

`View` renders state; keep subprocess execution and state changes out of it.
Do not add runtime goroutine identity or UI-thread detection.

## Fix data races when you find them

Do not leave a known data race unaddressed. If you discover one during another
task, explain it and where the fix belongs. Fix small, connected races in the
same change; flag unrelated work clearly so it can be reviewed separately.

A mutex hidden behind one type's API is fine when shared state needs it.
Prefer the existing message and channel flow for model updates.

## Preserve Homebrew command safety

Use `exec.Command` or `exec.CommandContext` with argument slices, as the
existing helpers do. `commands.ShowCommand` formats commands for display; it
is not an execution mechanism.

Validate package and tap names with `commands.ValidIdentifier`. Preserve
qualified `owner/tap/name` identities and explicit formula/cask flags. Search
queries remain a single argument after `--`; Brewfile paths remain a single
`--file=...` argument.

Use `change` for actions that modify Homebrew state. Show the full command
and wait for confirmation before execution. The one exception is `u`, which
upgrades a single package straight away through `direct`; its command still
shows in the Command log and Ctrl+C stops it. Do not extend `direct` to other
actions without the maintainer's say-so. Preserve cancellation, visible
confirmation on small terminals, and the Brewfile trust warning: Homebrew
executes Brewfiles as Ruby, including for `bundle check`. Keep export from
overwriting an existing Brewfile.

Retain read timeouts, stderr and exit errors, partial results, terminal output
sanitization through `commands.PlainOutput`, and inventory refreshes after
changes. Preserve interactive input, Ctrl+C interruption, PTY resizing and
cleanup, and the latest 256 KiB command output limit.

## Test conventions

Use the standard `testing` package and the existing `t.Fatal`, `t.Fatalf`, and
`t.Errorf` style. Do not add an assertion dependency for a few tests.

Use the package's `fakeBrew(t, body)` from `homebrew_test.go` for subprocess
tests; it creates an executable in `t.TempDir()`. Tests must not modify the
developer's Homebrew installation or services. In `pkg/gui`, use `NewModel`
and `updateModel` for state tests, and `startTestCommand` and `nextCommandEvent`
for interactive command tests.
`updateModel` discards returned commands; explicitly execute and feed back
messages when a test needs asynchronous results.

Screens that change on purpose need their golden files regenerated with
`go test ./pkg/gui -run TestGoldenScreens -update` and the diff reviewed. Real
Homebrew tests only run with `LAZYBREW_REAL_BREW=1` and must stay read-only.

Add a focused regression test for changed behavior. Command and concurrency
tests must pass under the race detector. Keep temporary files isolated and
use cleanup and bounded waits for subprocesses.

For UI changes, check the minimum 44-by-14 layout and larger terminals,
selection visibility, scrolling, pane focus, and confirmation/cancellation.
Keep keyboard access and help consistent with mouse behavior.
When changing the search pane, use the same pane height and content offset for
rendering and mouse hit testing. Check the compact single row, the full-width
bordered pane, and clicks near the right edge.

## Keep documentation and shortcuts in sync

Update `README.md` when user-visible behavior, commands, or shortcuts change.
Keep action definitions in `pkg/gui/actions.go`, key handling in
`pkg/gui/model.go`, help and footer text in `pkg/gui/view.go`, mouse handling
in `pkg/gui/mouse.go`, and relevant tests consistent. Documentation is
maintained directly; there are no generated keybinding cheatsheets or
translation files.

Use branch names such as `feat/package-search` and Conventional Commits such
as `feat: add package search`, following the README.
After completing and verifying a feature or fix, commit the finished changes
and push them to the branch's configured remote without waiting for a separate
request.

## Code Review Rules

Post a short, written assessment on every PR review. Cover correctness,
readability, and test coverage. For each actionable finding, give the file and
line, explain when the issue occurs, and describe its impact. When there are no
actionable findings, say so and briefly name the areas you checked.

Prioritize Lazybrew regressions that affect users:

- Keep Homebrew command arguments, package identity, and confirmation intact.
- Check that asynchronous results respect the current request and that command
  output, cancellation, and inventory refresh still work.
- For changed behavior, check that a focused regression test covers the failure
  it is meant to prevent.

## Keep searches scoped to the project

Start searches in the working tree. Do not scan the host filesystem from `/`.
Dependencies are Go modules declared in `go.mod` and `go.sum`, not vendored
packages. If dependency internals are needed, read the specific module source
or upstream documentation.

## Bubble Tea is a dependency

The TUI stack comes from `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`,
and `charm.land/lipgloss/v2`. Follow their v2 APIs and the existing code.
UI behavior in this project belongs in the model, view, and mouse handlers;
there is no in-tree gocui fork.
