package main

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type inputKind int

const (
	noInput inputKind = iota
	filterInput
	searchInput
	packageInput
	tapInput
	fileInput
)

type shortcut struct {
	key, hint string
}

func (s shortcut) keyLabel() string {
	switch s.key {
	case "enter":
		return "Enter"
	case "delete":
		return "Del"
	default:
		return s.key
	}
}

type action struct {
	shortcut
	label   string
	args    []string
	confirm bool
	input   inputKind
}

func inspect(key, hint, label string, args ...string) action {
	return action{shortcut: shortcut{key, hint}, label: label, args: args}
}

func change(key, hint, label string, args ...string) action {
	a := inspect(key, hint, label, args...)
	a.confirm = true
	return a
}

func prompt(a action, kind inputKind) action {
	a.input = kind
	return a
}

var maintenanceActions = []action{
	change("m", "update", "Update Homebrew and taps", "update"),
	inspect("v", "preview", "Preview all upgrades", "upgrade", "--dry-run"),
	change("U", "upgrade all", "Upgrade all packages", "upgrade"),
	inspect("", "", "Check Homebrew health", "doctor"),
	inspect("", "", "Show Homebrew configuration", "config"),
	inspect("", "", "Find missing dependencies", "missing"),
	inspect("", "", "List leaf formulae", "leaves"),
	inspect("", "", "Preview cleanup", "cleanup", "--dry-run"),
	change("", "", "Clean old versions and downloads", "cleanup"),
	inspect("", "", "Preview unused dependency removal", "autoremove", "--dry-run"),
	change("", "", "Remove unused dependencies", "autoremove"),
	prompt(change("", "", "Export a Brewfile", "bundle", "dump"), fileInput),
	prompt(change("", "", "Check a Brewfile", "bundle", "check"), fileInput),
	prompt(change("", "", "Install from a Brewfile", "bundle", "install"), fileInput),
}

func (m model) actions() []action {
	row, selected := m.selected()
	switch m.page {
	case maintenancePage:
		if selected {
			index := slices.IndexFunc(maintenanceActions, func(a action) bool { return a.label == row.name })
			chosen := maintenanceActions[index]
			chosen.shortcut = shortcut{"enter", "open"}
			return append([]action{chosen}, maintenanceActions[:3]...)
		}
		return maintenanceActions[:3]
	case tapsPage:
		actions := []action{prompt(change("n", "add tap", "Add tap", "tap"), tapInput)}
		if selected {
			actions = append([]action{
				inspect("enter", "info", "Tap information", "tap-info", row.name),
				change("delete", "remove", "Remove tap", "untap", row.name),
			}, actions...)
		}
		return actions
	case servicesPage:
		if selected {
			return []action{
				inspect("enter", "info", "Service information", "services", "info", row.name),
				change("s", "start", "Start service at login", "services", "start", row.name),
				change("x", "stop", "Stop service", "services", "stop", row.name),
				change("r", "restart", "Restart service", "services", "restart", row.name),
				change("t", "run", "Run until logout", "services", "run", row.name),
			}
		}
	default:
		var actions []action
		if selected && (m.page != outdatedPage || row.kind != cask || m.installedInventoryReady()) {
			actions = packageActions(row)
		}
		switch m.page {
		case discoverPage:
			actions = append(actions,
				prompt(change("I", "install formula", "Install formula by name", "install", "--formula"), packageInput),
				prompt(change("C", "install cask", "Install cask by name", "install", "--cask"), packageInput),
			)
		case outdatedPage:
			actions = append(actions, maintenanceActions[0:3]...)
		}
		return actions
	}
	return nil
}

func packageActions(row entry) []action {
	flag := "--" + strings.ToLower(row.kind)
	actions := []action{
		inspect("enter", "info", "Package information", "info", flag, row.name),
		inspect("d", "deps", "Dependency tree", "deps", "--tree", flag, row.name),
	}
	if row.kind == formula {
		actions = append(actions, inspect("D", "dependents", "Installed dependents", "uses", "--installed", "--formula", row.name))
	}
	if !row.installed {
		return append(actions, change("i", "install", "Install package", "install", flag, row.name))
	}
	if row.pinned {
		actions = append(actions, change("p", "unpin", "Unpin package", "unpin", flag, row.name))
	} else {
		actions = append(actions,
			change("u", "upgrade", "Upgrade package", "upgrade", flag, row.name),
			change("p", "pin", "Pin package", "pin", flag, row.name),
		)
	}
	actions = append(actions,
		change("R", "reinstall", "Reinstall package", "reinstall", flag, row.name),
		change("delete", "uninstall", "Uninstall package", "uninstall", flag, row.name),
	)
	if row.kind == formula {
		actions = append(actions,
			change("L", "link", "Link formula", "link", flag, row.name),
			change("X", "unlink", "Unlink formula", "unlink", flag, row.name),
		)
	}
	return actions
}

func (m *model) choose(a action) tea.Cmd {
	m.pending = a
	switch {
	case a.input != noInput:
		return m.openInput(a.input)
	case a.confirm:
		body := showCommand(a.args)
		if len(a.args) > 1 && a.args[0] == "bundle" && a.args[1] != "dump" {
			body += "\n\nOnly use a trusted Brewfile. Homebrew executes it as Ruby."
		}
		m.showOutput(a.label, body)
		m.commandPane = true
		m.mode = confirmMode
	default:
		return m.runCommand(a)
	}
	return nil
}

func (m *model) openInput(kind inputKind) tea.Cmd {
	m.mode, m.inputKind, m.inputError = inputMode, kind, ""
	m.input.SetValue("")
	switch kind {
	case filterInput:
		m.previousFilter = m.pages[m.page].filter
		m.input.SetValue(m.previousFilter)
		m.input.Placeholder = "Name, type, status, or version"
	case searchInput:
		m.input.SetValue(m.pages[discoverPage].query)
		m.input.Placeholder = "Package name or /regex/"
	case packageInput:
		m.input.Placeholder = "name or owner/tap/name"
	case tapInput:
		m.input.Placeholder = "owner/tap"
	case fileInput:
		m.input.Placeholder = "Brewfile"
	}
	m.input.CursorEnd()
	return m.input.Focus()
}

func (m *model) submitInput() tea.Cmd {
	value := strings.TrimSpace(m.input.Value())
	switch m.inputKind {
	case filterInput:
		m.closeInput()
		return nil
	case searchInput:
		if value == "" {
			m.inputError = "Enter a package name or pattern."
			return nil
		}
		state := &m.pages[discoverPage]
		state.query, state.filter = value, ""
		state.rows, state.err = nil, nil
		m.closeInput()
		m.syncTable(false)
		return m.load(discoverPage)
	case packageInput:
		if !validIdentifier(value, 1, 3) {
			m.inputError = "Enter a package name or owner/tap/name."
			return nil
		}
	case tapInput:
		if !validIdentifier(value, 2) {
			m.inputError = "Enter a tap as owner/tap."
			return nil
		}
	case fileInput:
		if plainOutput(value) != value || strings.Contains(value, "\n") {
			m.inputError = "Enter a file path without control characters."
			return nil
		}
		if value == "" {
			value = "Brewfile"
		}
		if value == "-" {
			m.inputError = "Enter a file path."
			return nil
		}
		value = "--file=" + value
	}
	a := m.pending
	a.input = noInput
	a.args = append(slices.Clone(a.args), value)
	m.closeInput()
	return m.choose(a)
}

func (m *model) closeInput() {
	m.input.Blur()
	m.mode = browseMode
}
