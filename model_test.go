package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func updateModel(m model, msg tea.Msg) model {
	updated, _ := m.Update(msg)
	return updated.(model)
}

func TestCommandsRequireConfirmation(t *testing.T) {
	m := newModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{{name: "git", kind: formula, installed: true}}})
	key := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	m = next.(model)
	if cmd != nil || m.mode != confirmMode || showCommand(m.pending.args) != "brew uninstall --formula git" {
		t.Fatal("uninstall should show the exact command and wait for confirmation")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.mode != browseMode || m.running {
		t.Fatal("Escape should cancel without starting Homebrew")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDelete})
	next, cmd = m.Update(key('y'))
	if cmd == nil || !next.(model).running {
		t.Fatal("y should start the confirmed command")
	}
}

func TestHiddenConfirmationBlocksCommands(t *testing.T) {
	m := newModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{{name: "git", kind: formula, installed: true}}})
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDelete})
	m = updateModel(m, tea.WindowSizeMsg{Width: minTerminalWidth - 1, Height: minTerminalHeight})
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = next.(model)
	if cmd != nil || m.running || m.mode != confirmMode {
		t.Fatal("a command should wait for visible confirmation")
	}

	_, cmd = m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd == nil {
		t.Fatal("q should quit while the resize message is visible")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q should emit a quit message")
	}
}

func TestOutOfOrderSearchResults(t *testing.T) {
	m := newModel("/unused/brew")
	m.switchPage(discoverPage)
	m.pages[discoverPage].query = "old"
	m.load(discoverPage)
	first := m.pages[discoverPage].request
	m.pages[discoverPage].query = "new"
	m.load(discoverPage)
	second := m.pages[discoverPage].request
	m = updateModel(m, pageLoaded{page: discoverPage, request: second, rows: []entry{{name: "new", kind: cask}}})
	m = updateModel(m, pageLoaded{page: discoverPage, request: first, rows: []entry{{name: "old", kind: formula}}})
	if row, ok := m.selected(); !ok || row.name != "new" {
		t.Fatalf("stale search replaced the current inventory: %+v", row)
	}
}

func TestLayoutFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {70, 18}, {80, 24}, {132, 35}} {
		m := newModel("/unused/brew")
		m.resize(size[0], size[1])
		m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{{
			name: "internationalization", kind: formula, description: strings.Repeat("Development library. ", 25),
			installed: true, pinned: true,
		}}})
		for _, mode := range []mode{browseMode, inputMode, confirmMode, outputMode} {
			m.showOutput("Long command output", strings.Repeat("Some output from Homebrew.\n", 30))
			m.mode = mode
			screen := m.render()
			if w, h := lipgloss.Size(screen); w != size[0] || h != size[1] {
				t.Errorf("mode %d at %dx%d rendered %dx%d:\n%s", mode, size[0], size[1], w, h, screen)
			}
		}
	}
}

func TestResizingKeepsSelectedRowVisible(t *testing.T) {
	m := newModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{
		{name: "first-package", kind: formula, installed: true},
		{name: "selected-package", kind: formula, installed: true},
	}})
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown})
	m = updateModel(m, tea.WindowSizeMsg{Width: minTerminalWidth, Height: minTerminalHeight})
	if !strings.Contains(m.table.View(), "selected-package") {
		t.Fatalf("the selected row should remain visible after resizing: %q", m.table.View())
	}
}

func TestVimNavigation(t *testing.T) {
	m := newModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{
		{name: "first", kind: formula, installed: true},
		{name: "second", kind: formula, installed: true},
		{name: "last", kind: formula, installed: true},
	}})
	for _, step := range []struct {
		keys string
		row  string
	}{
		{"j", "second"},
		{"G", "last"},
		{"g", "last"},
		{"g", "first"},
		{"jk", "first"},
		{"lh", "first"},
	} {
		for _, r := range step.keys {
			m = updateModel(m, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		if row, ok := m.selected(); !ok || row.name != step.row {
			t.Fatalf("after %q selected %q, want %q", step.keys, row.name, step.row)
		}
	}
	m = updateModel(m, tea.KeyPressMsg{Code: 'h', Text: "h"})
	if m.page != maintenancePage {
		t.Fatal("h should wrap to the previous tab")
	}
}

func TestContextualShortcutsRunDirectly(t *testing.T) {
	for _, test := range []struct {
		page     page
		row      entry
		key      tea.KeyPressMsg
		hint     string
		command  string
		wantMode mode
		inFooter bool
	}{
		{outdatedPage, entry{name: "git", kind: formula, installed: true}, tea.KeyPressMsg{Code: 'X', Text: "X"}, "unlink", "brew unlink --formula git", confirmMode, false},
		{discoverPage, entry{}, tea.KeyPressMsg{Code: 'C', Text: "C"}, "install cask", "brew install --cask", inputMode, false},
		{servicesPage, entry{name: "redis"}, tea.KeyPressMsg{Code: 't', Text: "t"}, "run", "brew services run redis", confirmMode, true},
		{tapsPage, entry{}, tea.KeyPressMsg{Code: 'n', Text: "n"}, "add tap", "brew tap", inputMode, true},
		{tapsPage, entry{name: "owner/tap"}, tea.KeyPressMsg{Code: tea.KeyDelete}, "remove", "brew untap owner/tap", confirmMode, true},
		{installedPage, entry{name: "git", kind: formula, installed: true}, tea.KeyPressMsg{Code: tea.KeyDelete}, "uninstall", "brew uninstall --formula git", confirmMode, true},
		{installedPage, entry{name: "git", kind: formula, installed: true}, tea.KeyPressMsg{Code: 'd', Text: "d"}, "deps", "brew deps --tree --formula git", outputMode, false},
		{installedPage, entry{name: "git", kind: formula, installed: true}, tea.KeyPressMsg{Code: 'D', Text: "D"}, "dependents", "brew uses --installed --formula git", outputMode, false},
		{installedPage, entry{name: "git", kind: formula, installed: true}, tea.KeyPressMsg{Code: 'R', Text: "R"}, "reinstall", "brew reinstall --formula git", confirmMode, false},
		{maintenancePage, entry{name: "Update Homebrew and taps"}, tea.KeyPressMsg{Code: tea.KeyEnter}, "open", "brew update", confirmMode, true},
	} {
		m := newModel("/unused/brew")
		m.resize(minTerminalWidth, minTerminalHeight)
		m.switchPage(test.page)
		if test.row.name != "" {
			m = updateModel(m, pageLoaded{page: test.page, request: m.pages[test.page].request, rows: []entry{test.row}})
		}
		screen := m.render()
		if w, h := lipgloss.Size(screen); w != minTerminalWidth || h != minTerminalHeight {
			t.Errorf("%s rendered %dx%d in the minimum terminal", pageNames[test.page], w, h)
		}
		footer := ansi.Strip(strings.Join(m.footer(), "\n"))
		label := (shortcut{key: test.key.String()}).keyLabel()
		if strings.Contains(footer, label+" "+test.hint) != test.inFooter || !strings.Contains(footer, "q quit") {
			t.Errorf("%s footer has the wrong shortcuts: %s", pageNames[test.page], footer)
		}
		m = updateModel(m, tea.KeyPressMsg{Code: '?', Text: "?"})
		if m.mode != outputMode || !strings.Contains(m.output.GetContent(), "  "+label+" ") {
			t.Errorf("%s help omitted %s", pageNames[test.page], label)
		}
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		m = updateModel(m, test.key)
		command := showCommand(m.pending.args)
		if test.wantMode == outputMode {
			command = strings.SplitN(m.output.GetContent(), "\n", 2)[0]
		}
		if m.mode != test.wantMode || command != test.command || m.running {
			t.Errorf("%q did not open the expected command: %v", test.key.String(), m.pending)
		}
	}
}

func TestFilterAndSearchKeysAreConsistentAcrossTabs(t *testing.T) {
	for p := installedPage; p < pageCount; p++ {
		m := newModel("/unused/brew")
		m.switchPage(p)
		m.pages[p].filter = "existing filter"
		m = updateModel(m, tea.KeyPressMsg{Code: '/', Text: "/"})
		if m.page != p || m.mode != inputMode || m.inputKind != filterInput || m.input.Value() != "existing filter" {
			t.Errorf("/ should filter %s", pageNames[p])
		}
		m.input.SetValue("new filter")
		m.applyFilter()
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		if m.pages[p].filter != "existing filter" {
			t.Errorf("Escape should restore the filter on %s", pageNames[p])
		}
		m = updateModel(m, tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
		if m.page != discoverPage || m.mode != inputMode || m.inputKind != searchInput {
			t.Errorf("Ctrl+F should search the catalog from %s", pageNames[p])
		}
		m = updateModel(m, tea.KeyPressMsg{Code: 'r', Text: "r"})
		if m.mode != inputMode || m.input.Value() != "r" || m.running {
			t.Fatal("typing in search should not trigger an action")
		}
	}
}

func TestReloadKey(t *testing.T) {
	m := newModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{{name: "git", kind: formula, installed: true}}})
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	m = next.(model)
	if cmd == nil || m.mode != browseMode || !m.pages[installedPage].loading || m.running {
		t.Fatal("Ctrl+R should reload without starting a package command")
	}
}

func TestFooterGroupsActionsAndNavigation(t *testing.T) {
	m := newModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{{name: "git", kind: formula, installed: true}}})
	footer := m.footer()
	if len(footer) > 3 || !strings.Contains(ansi.Strip(footer[0]), "Del uninstall") {
		t.Fatalf("common actions should fit on one row at 80 columns: %v", footer)
	}
	if strings.Contains(ansi.Strip(footer[0]), "tabs") || !strings.Contains(ansi.Strip(footer[1]), "Tab tabs") {
		t.Fatal("navigation should start on its own row")
	}
}

func TestHomeAndEndInOutput(t *testing.T) {
	for _, mode := range []mode{outputMode, confirmMode} {
		m := newModel("/unused/brew")
		m.showOutput("Output", strings.Repeat("Some output.\n", 50))
		m.mode = mode
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEnd})
		if !m.output.AtBottom() || m.mode != mode || m.running {
			t.Fatalf("End should scroll to the bottom in mode %d", mode)
		}
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyHome})
		if !m.output.AtTop() || m.mode != mode || m.running {
			t.Fatalf("Home should scroll to the top in mode %d", mode)
		}
	}
}
