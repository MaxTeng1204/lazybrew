# Lazybrew

What’s installed? What’s outdated? Why is this package even here? That’s a few
`brew` commands before you’ve changed a thing.

![Searching for ripgrep, viewing package details, and opening keyboard help in Lazybrew](docs/demo.gif)

**Lazybrew** gives Homebrew the keyboard-first workflow of
[lazygit](https://github.com/jesseduffield/lazygit#elevator-pitch). Formulae and
casks sit beside their details in your macOS terminal. Pick a package, review the
exact command, and watch it run in the same view.

![Lazybrew selects zstd, shows it was installed as a dependency, and lists libarchive and rsync after pressing D.](docs/demo/installed-dependents.gif)

## Install

```sh
go install github.com/MaxTeng1204/lazybrew@v0.1.0
```

Then run `lazybrew` (put Go’s bin directory on your `PATH`), or `go run .` from a
checkout. You need macOS, Go 1.26+, `brew` on your `PATH`, a terminal at least
44 columns by 14 rows, and a [Nerd Font](https://www.nerdfonts.com/) for the icons.

## Keys

Press **?** in the app for every shortcut. The main ones:

| Key | Does |
| --- | --- |
| **Tab** / **Shift+Tab**, **1**–**6** | Switch tabs (**1**–**6** work from any pane) |
| **h** / **l**, **←** / **→** | Move focus between the list, Details and Command log |
| **/** | Filter the list; on Discover, search the catalog as you type |
| **Ctrl+F** | Catalog search from any tab |
| **Enter** | Package info; again for Homebrew’s full `brew info` |
| **d** / **D** | Dependency tree / installed dependents of a formula |
| **S** | Sort popup |
| **T** | Preview and choose a theme |
| **H** / **B** | Open the package’s homepage / its page on formulae.brew.sh (a tap package opens the tap’s GitHub repo) |
| **Ctrl+O** / **o** | Focus Details / Command log |
| **Ctrl+R** | Reload the current tab |
| **Ctrl+C** | Interrupt a running command; again to force-stop it |
| **Esc** | Back |

The mouse works too: click tabs, rows and panes, and scroll with the wheel.
Panes with more content than fits show a scrollbar on their right edge.

## What you see

- **List:** an icon, **Updated** (Installed and Outdated only), **Version**,
  **Installs (30d)** (Homebrew’s installs over the last 30 days) and **Size**. Anything that can’t be
  measured reads **N/A**. Narrow panes drop Installs, Size, Updated, then Version.
- **Details:** the description first, then labelled fields. Until you run a
  command, the Command log shows how many formulae and casks are installed, the
  disk space they take, and one fun fact about your packages (biggest, oldest,
  recently updated, most and least installed, or how many are dependencies). The
  fact is picked at random each time you start Lazybrew; when it names a package,
  focus the log with **o** and press **Enter** to jump to it.
- **Sort (S):** Name, Formulae first, Casks first, Installs, Size or Updated, by
  **↑/↓** and **Enter**, keys **1**–**6**, or a click. Choosing the active option
  again reverses it. The list jumps to the top, and packages without a size or
  date stay last. Each tab keeps its own order: Discover starts with most
  installs, the others with name. Updated is when Homebrew last installed or
  upgraded the package.
- **Discover:** opens on the 200 most installed formulae and casks from Homebrew’s
  analytics, with descriptions filling in a moment later. Type to search the
  whole catalog. If the analytics download fails, the startup step shows
  **Failed**, Discover lists the whole catalog (a few seconds), and **Ctrl+R**
  retries.
- **Theme (T)** defaults to Terminal, which uses your terminal’s ANSI colors
  and reverses the selected row. Dracula, Tokyo Night, Nord, Gruvbox, Kanagawa,
  Rosé Pine and Catppuccin adapt to light and dark backgrounds. Preview with
  **↑/↓**, save with **Enter**, or cancel with **Esc**. You can also click a
  theme or press its number to save it immediately. Each row previews the
  [theme colors](docs/themes.md) for focus, shortcuts, labels, the title,
  success, warnings and errors.
- **Startup:** a short checklist while it reads your packages. **Esc** or
  **Enter** skips it.

Use only trusted Brewfiles in Maintenance. Homebrew executes them as Ruby.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and [AGENTS.md](AGENTS.md). Branches are
named like `feat/package-search` and commits follow
[Conventional Commits](https://www.conventionalcommits.org/). The demo uses sample
Homebrew data; replay it with [docs/demo/record.py](docs/demo/record.py).
