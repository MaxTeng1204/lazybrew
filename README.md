# Brewdeck

Brewdeck is a keyboard-driven terminal UI for Homebrew on macOS, with a lazygit-inspired list and details layout. It uses Go, Bubble Tea, Bubbles, and Lip Gloss.

## Run

Install Homebrew and Go 1.26 or newer. Run the app from a checkout of this repository.

```sh
go run .
```

Use `go install .` to install `brewdeck` in your Go binary directory. Brewdeck uses the Homebrew installation selected by your `PATH`.

## Manage Homebrew

| Tab | What you can do |
| --- | --- |
| **1 Installed** | Browse formulae and casks, inspect versions and dependencies, upgrade, reinstall, uninstall, pin, unpin, and link or unlink formulae. |
| **2 Outdated** | Review installed and available versions, update Homebrew and taps, preview upgrades, and upgrade individual packages or all eligible packages. |
| **3 Discover** | Search formulae and casks by name or `/regex/`. Inspect and install a result, or enter a package name directly, including `owner/tap/name`. |
| **4 Services** | Inspect status and start, stop, restart, or run Homebrew services in your user session. |
| **5 Taps** | See configured taps, inspect them, add an `owner/tap`, or remove a tap. |
| **6 Maintenance** | Run diagnostics, show configuration, find missing dependencies, list leaf formulae, preview and run cleanup or autoremove, and export, check, or install a Brewfile. |

Use **1–6** or **Tab** to switch tabs, **↑/↓** or **j/k** to move, **Enter** for details, and **a** for available actions. Use **S** to search the catalog, **/** to filter the current list or search in Discover, **F** to filter search results, and **R** to reload. Press **?** for the full key map and **q** to quit.

Commands that change state show their arguments and wait for **y**. Homebrew runs them in the original terminal so its progress and prompts stay available. Press **Esc** to cancel. Services use the current user's launch agents. Upgrades follow Homebrew's default eligibility rules, including how Homebrew treats pinned packages and self-updating casks.

Brewfile actions accept a relative or absolute file path. The default is `Brewfile` in the working directory. Export fails if the destination already exists. Check and install execute the Brewfile as Ruby, so use a file you trust.

## Develop

```sh
go test ./...
go vet ./...
go build .
```

Tests use a fake `brew` executable. CI verifies the code and builds binaries for Apple Silicon and Intel. Use branches such as `feat/package-search` and Conventional Commits such as `feat: add package search`.
