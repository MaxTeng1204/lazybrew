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

type action struct {
	key, label string
	args       []string
	confirm    bool
	input      inputKind
}

func inspect(key, label string, args ...string) action {
	return action{key: key, label: label, args: args}
}

func change(key, label string, args ...string) action {
	return action{key: key, label: label, args: args, confirm: true}
}

func prompt(a action, kind inputKind) action {
	a.input = kind
	return a
}

var maintenanceActions = []action{
	change("m", "Update Homebrew and taps", "update"),
	inspect("v", "Preview all upgrades", "upgrade", "--dry-run"),
	change("U", "Upgrade all packages", "upgrade"),
	inspect("", "Check Homebrew health", "doctor"),
	inspect("", "Show Homebrew configuration", "config"),
	inspect("", "Find missing dependencies", "missing"),
	inspect("", "List leaf formulae", "leaves"),
	inspect("", "Preview cleanup", "cleanup", "--dry-run"),
	change("", "Clean old versions and downloads", "cleanup"),
	inspect("", "Preview unused dependency removal", "autoremove", "--dry-run"),
	change("", "Remove unused dependencies", "autoremove"),
	prompt(change("", "Export a Brewfile", "bundle", "dump"), fileInput),
	prompt(change("", "Check a Brewfile", "bundle", "check"), fileInput),
	prompt(change("", "Install from a Brewfile", "bundle", "install"), fileInput),
}

func (m model) actions() []action {
	row, selected := m.selected()
	switch m.page {
	case maintenancePage:
		if selected {
			index := slices.IndexFunc(maintenanceActions, func(a action) bool { return a.label == row.name })
			return []action{maintenanceActions[index]}
		}
	case tapsPage:
		actions := []action{prompt(change("n", "Add tap", "tap"), tapInput)}
		if selected {
			actions = append([]action{
				inspect("enter", "Tap information", "tap-info", row.name),
				change("d", "Remove tap", "untap", row.name),
			}, actions...)
		}
		return actions
	case servicesPage:
		if selected {
			return []action{
				inspect("enter", "Service information", "services", "info", row.name),
				change("s", "Start service at login", "services", "start", row.name),
				change("x", "Stop service", "services", "stop", row.name),
				change("r", "Restart service", "services", "restart", row.name),
				change("", "Run until logout", "services", "run", row.name),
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
				prompt(change("", "Install formula by name", "install", "--formula"), packageInput),
				prompt(change("", "Install cask by name", "install", "--cask"), packageInput),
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
		inspect("enter", "Package information", "info", flag, row.name),
		inspect("D", "Dependency tree", "deps", "--tree", flag, row.name),
	}
	if row.kind == formula {
		actions = append(actions, inspect("w", "Installed dependents", "uses", "--installed", "--formula", row.name))
	}
	if !row.installed {
		return append(actions, change("i", "Install package", "install", flag, row.name))
	}
	if row.pinned {
		actions = append(actions, change("p", "Unpin package", "unpin", flag, row.name))
	} else {
		actions = append(actions,
			change("u", "Upgrade package", "upgrade", flag, row.name),
			change("p", "Pin package", "pin", flag, row.name),
		)
	}
	actions = append(actions,
		change("r", "Reinstall package", "reinstall", flag, row.name),
		change("d", "Uninstall package", "uninstall", flag, row.name),
	)
	if row.kind == formula {
		actions = append(actions,
			change("", "Link formula", "link", flag, row.name),
			change("", "Unlink formula", "unlink", flag, row.name),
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
		m.mode = confirmMode
	default:
		return m.inspect(a)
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
