# Lazybrew

What’s installed? What’s outdated? Why is this package even here? That’s a few
`brew` commands before you’ve changed a thing.

![Searching for ripgrep, viewing package details, and opening keyboard help in Lazybrew](docs/demo.gif)

## Run it

The idea is to give Homebrew the same keyboard-first workflow as
[lazygit](https://github.com/jesseduffield/lazygit#elevator-pitch).

**Lazybrew** puts formulae and casks beside their details in your macOS
terminal. Pick a package, review the exact install or upgrade command, and
watch it run in the same view.

![Lazybrew selects zstd, shows it was installed as a dependency, and lists libarchive and rsync after pressing D.](docs/demo/installed-dependents.gif)

## Quick start

Install the tagged release with Go:

```sh
go install github.com/MaxTeng1204/lazybrew@v0.1.0
```

From a source checkout, use `go run .` or `go install .`.

You’ll need macOS, Go 1.26+, `brew` on your `PATH`, and a terminal at least
44 columns by 14 rows. For an installed build, put Go’s bin directory on your
`PATH` and run `lazybrew`.

On launch, a startup screen shows the Lazybrew logo, a numbered list of steps,
and a **Loading** spinner while it reads your installed packages and install
analytics. Each step is marked **Completed** as it finishes. It opens
the main view when every step finishes; press **Esc** or **Enter** to skip.

Press **/** or click the field above the list to filter the current tab.
On Discover, the same field searches the Homebrew catalog as you type.
The muted hint disappears when you focus the field.
Press **Ctrl+F** from any tab to go straight to catalog search. Press **Enter**
or **Tab** to return to the list, or **Esc** to clear the field while editing.
Try searching for `ripgrep`. Select a result and press
**Enter** again for Homebrew’s full package info. Use **Tab**, **Shift+Tab** or **1**–**6** to switch views
and **?** to see available shortcuts. **h**/**l** (or **←**/**→**) move focus between
the list, Details and the Command log, and **1**–**6** switch views from any
pane; panes that hold more than fits show a
scrollbar on their right border. The focused pane has an underlined title
in its border. On an installed formula, **d** shows its dependency tree and
**D** shows its installed dependents. Press **Ctrl+O** to focus and scroll
Details, then **Esc** to return. You can also click between Details and the
completed Command log. Details lead with the description, then align the
other fields in labelled rows. Until you run a command, the Command log shows
how many formulae (including dependencies) and casks are installed and the
disk space they take. If a running command is hidden after resizing,
**Ctrl+C** can still interrupt it. Press **Ctrl+C** a second time to force-stop
a command that ignores the interrupt.

Press **S** on Installed, Outdated or Discover to open the sort popup. Choose
**Name**, **Formulae first**, **Casks first**, **Installs**, **Size** or
**Updated** with **↑/↓** and **Enter**, the keys **1**–**6**, or a click.
Choosing the active name, installs, size or updated option again reverses it.
**Updated** uses the date Homebrew last installed or upgraded the package, which
Details also shows. The list jumps to the top whenever you apply a sort.
Packages without a measured size or update date stay at the bottom of that
sort. Each tab keeps its own order; Discover
starts with most installs first and the others with name.

Use only trusted Brewfiles in Maintenance. Homebrew executes them as Ruby.

## Develop

Run `go test -race ./...` and `go vet ./...`. See [AGENTS.md](AGENTS.md) for repo
conventions and macOS build commands.
The demo uses sample Homebrew data. See the [recording script](docs/demo/record.py) to replay it.

The package list takes two thirds of the screen and shows an icon, **Version**,
**Installs** (Homebrew’s 30-day installation counts) and **Size** for each
package. Installed and Outdated also show **Updated**, the date Homebrew last
installed or upgraded the package, between the name and Version. The icons are [Nerd Font](https://www.nerdfonts.com/) glyphs, so use a
Nerd Font in your terminal. Size is the disk usage of all installed versions of
a formula, and of a cask’s app; it reads **N/A** for packages that are not
installed or cannot be measured. On narrow panes the list drops Installs, then
Size, then Updated, then Version to keep names readable. If the analytics
download fails, the startup step shows **Failed** and **Ctrl+R** on Discover
retries it.

Discover opens on the 200 most installed formulae and 200 most installed casks,
ranked by installs, without running a Homebrew search. Descriptions fill in a
moment later and Linux-only formulae drop out. Type to search the whole catalog.
Without analytics, Discover lists the whole catalog instead, which takes a few
seconds.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for how to run the checks, update the golden
screens, and run the opt-in tests against a real Homebrew. Branches are named like
`feat/package-search` and commits follow
[Conventional Commits](https://www.conventionalcommits.org/).
