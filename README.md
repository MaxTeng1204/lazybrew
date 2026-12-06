# Lazybrew

Find packages, check licenses, and run Homebrew from one macOS terminal view.

![Searching for ripgrep, viewing package details, and opening keyboard help in Lazybrew](docs/demo.gif)

## Run it

```sh
go run .
```

Run from the repo checkout with Go 1.26+, `brew` on your `PATH`, and a 44×14 or larger terminal. For a permanent install, run `go install .` and add Go’s bin directory to your `PATH`.

## Try it

1. **Find a package.** Press **Ctrl+F** to search Homebrew, or **/** to filter the current list.
2. **Check Details.** Select a row with **↑/↓**. See its version, homepage, license, and dependencies when available. Press **Enter** for Homebrew’s full info.
3. **Run an action.** Press **i** to install or **u** to upgrade. Review the command, then press **y** to confirm or **Esc** to cancel.

Use **Tab** to move between Installed, Outdated, Discover, Services, Taps, and Maintenance. Press **?** to open the shortcut popup, **Esc** to close it, and **q** to quit from the main view.

**The command log stays below Details.** Press **o** to focus it, scroll with **PgUp/PgDn**, and press **Esc** to return to browsing. Use **Ctrl+C** to interrupt a running command.

Maintenance can export, check, or install a Brewfile. Homebrew executes Brewfiles as Ruby, so use files you trust.

## Develop

`main.go` starts the app. `pkg/gui` contains the terminal UI and interactive
command handling; `pkg/commands` contains Homebrew reads and parsing. Tests live
alongside their packages.

```sh
go test -race ./...
go vet ./...
```

See [AGENTS.md](AGENTS.md) for repo conventions and macOS build commands.
