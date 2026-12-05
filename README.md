# Brewdeck

Brewdeck is a keyboard-driven terminal UI for Homebrew on macOS, with a lazygit-inspired list and details layout. It uses Go, Bubble Tea, Bubbles, and Lip Gloss.

## Run

Install Homebrew and Go 1.26 or newer. Make sure `brew` is on your `PATH` and your terminal is at least 44 columns by 14 rows. Run the app from a checkout of this repository.

```sh
go run .
```

Use `go install .` to install `brewdeck` in your Go binary directory. Add that directory to your `PATH` to run `brewdeck` from any directory. Go uses `GOBIN` when set and the `bin` directory of the first `GOPATH` entry otherwise.

## Manage Homebrew

| Tab | What you can do |
| --- | --- |
| **1 Installed** | Browse formulae and casks, inspect versions and dependencies, upgrade, reinstall, uninstall, pin, unpin, and link or unlink formulae. |
| **2 Outdated** | Review installed and available versions, update Homebrew and taps, preview upgrades, and upgrade individual packages or all eligible packages. |
| **3 Discover** | Search formulae and casks by name or `/regex/`. Inspect and install a result, or enter a package name directly, including `owner/tap/name`. |
| **4 Services** | Inspect status and start, stop, restart, or run Homebrew services in your user session. |
| **5 Taps** | See configured taps, inspect them, add an `owner/tap`, or remove a tap. |
| **6 Maintenance** | Run diagnostics, show configuration, find missing dependencies, list leaf formulae, preview and run cleanup or autoremove, and export, check, or install a Brewfile. |

Use **Tab/Shift+Tab** or **←/→** to switch tabs and **↑/↓** to move through a list. Use **1–6** to jump directly to a tab, **Home/End** to jump to the first or last row, and **PgUp/PgDn** to move a page. Vim shortcuts **h/l**, **j/k**, **gg/G**, and **Ctrl+u/Ctrl+d** also work.

Left-click a tab to switch pages, a list row to select it, or the Details pane to focus it for keyboard scrolling. Clicking the list returns to browsing and cancels any open input or confirmation. Clicks are ignored while a command runs.

Scroll over the list to move the pane while browsing. The selected row stays selected until it reaches the pane's edge; continued scrolling then moves the selection to keep it visible. Scroll over Details or the command pane to read more, including while a command is running.

Package Details shows the project homepage, formula license, tap, dependencies, and Homebrew notes when available. Discover loads this information for the selected package after a short pause. A missing license means Homebrew supplied no license information for that package.

Press **Enter** to inspect a selection or open a Maintenance command. Use **/** to filter the current list on any tab, **Ctrl+F** to search the catalog, and **Ctrl+R** to reload. The footer separates common actions from navigation. Press **?** for a centered popup with all shortcuts available for the current selection. Scroll with **↑/↓**, **PgUp/PgDn**, or the mouse wheel, and close help with **Esc**, **q**, or **?**. Press **q** from the main view to quit.

For packages, use **i** to install, **u** to upgrade, **p** to pin or unpin, and **Del** to uninstall. Secondary shortcuts include **d** for dependencies, **D** for dependents, **R** to reinstall, and **L/X** to link or unlink formulae. **Del** also removes a selected tap. On a Mac keyboard, use **Fn+Delete** for **Del**.

Action shortcuts show the full command in a pane below Details. The panes share the available height when both fit. Commands that change state wait for **y**, and **Esc** cancels confirmation. Live output stays in the pane; type responses to prompts and press **Enter** to send them. **Ctrl+C** interrupts the command, and **PgUp/PgDn** or **Home/End** scroll the output. After completion, **Esc** closes the pane. The pane retains the latest 256 KiB of output. Services use the current user's launch agents. Upgrades follow Homebrew's default eligibility rules, including how Homebrew treats pinned packages and self-updating casks.

Brewfile actions accept a relative or absolute file path. The default is `Brewfile` in the working directory. Export fails if the destination already exists. Check and install execute the Brewfile as Ruby, so use a file you trust.

## Develop

```sh
go test ./...
go vet ./...
go build .
```

Tests use a fake `brew` executable. CI verifies the code and builds binaries for Apple Silicon and Intel. Use branches such as `feat/package-search` and Conventional Commits such as `feat: add package search`.
