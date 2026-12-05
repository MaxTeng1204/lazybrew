package main

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func click(m model, x, y int) model {
	return updateModel(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestClickTabs(t *testing.T) {
	for _, width := range []int{44, 80, 132} {
		m := newModel("/unused/brew")
		m.resize(width, 24)
		if m.View().MouseMode != tea.MouseModeCellMotion {
			t.Fatal("the view must request mouse events")
		}
		for p := installedPage; p < pageCount; p++ {
			x := 0
			for _, tab := range m.tabs()[:p] {
				x += ansi.StringWidth(tab)
			}
			m = click(m, x+2, 1)
			if m.page != p || m.mode != browseMode {
				t.Fatalf("clicking %s at width %d selected %s", pageNames[p], width, pageNames[m.page])
			}
		}
	}
}

func TestClickRowsAfterScrollingAndResizing(t *testing.T) {
	m := newModel("/unused/brew")
	var rows []entry
	for i := range 50 {
		rows = append(rows, entry{name: fmt.Sprintf("package-%02d", i), kind: formula})
	}
	m = updateModel(m, pageLoaded{page: installedPage, rows: rows})
	for _, size := range [][2]int{{80, 24}, {44, 14}, {70, 24}, {132, 35}} {
		m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, key := range []tea.KeyPressMsg{{Code: tea.KeyHome}, {Code: tea.KeyPgDown}, {Code: tea.KeyEnd}, {Code: tea.KeyUp}} {
			m = updateModel(m, key)
			before := m.table.View()
			lines := strings.Split(ansi.Strip(before), "\n")[1:]
			for y, line := range lines {
				want := strings.Fields(line)[0]
				next := click(m, 2, 5+y)
				if row, ok := next.selected(); !ok || row.name != want {
					t.Fatalf("at %dx%d clicking row %d selected %q, want %q", size[0], size[1], y, row.name, want)
				}
			}
			if m.table.View() != before {
				t.Fatal("hit testing mutated the original table")
			}
		}
	}
}

func TestClickPaneNavigationAndCancellation(t *testing.T) {
	m := newModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{
		{name: "first", kind: formula}, {name: "second", kind: formula},
	}})
	m = click(m, 2, 6)
	m = click(m, m.layout(len(m.footer())).left+2, 4)
	if m.mode != outputMode || !strings.Contains(m.output.GetContent(), "second") {
		t.Fatal("clicking Details should focus the selected package details")
	}
	m = click(m, 2, 5)
	if row, _ := m.selected(); m.mode != browseMode || row.name != "first" {
		t.Fatal("clicking the list should return to browsing and select the clicked row")
	}
	m.openInput(filterInput)
	m.input.SetValue("second")
	m.applyFilter()
	m = click(m, 2, 5)
	if row, _ := m.selected(); m.mode != browseMode || m.input.Focused() || m.pages[m.page].filter != "" || row.name != "second" {
		t.Fatal("clicking the filtered list should cancel input and retain the clicked package")
	}
	m.choose(change("delete", "uninstall", "Uninstall", "uninstall", "second"))
	m = click(m, 2, 3)
	if m.mode != browseMode || m.running {
		t.Fatal("clicking the list should cancel confirmation without executing a command")
	}
}

func TestClickIgnoresInactiveAreasAndRunningCommands(t *testing.T) {
	m := newModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{{name: "first"}, {name: "second"}}})
	for _, msg := range []tea.Msg{
		tea.MouseClickMsg{X: 2, Y: 6, Button: tea.MouseRight},
		tea.MouseReleaseMsg{X: 2, Y: 6, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 2, Y: 6, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 2, Y: 0, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 2, Y: 7, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 2, Y: 23, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: -1, Y: 6, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 80, Y: 6, Button: tea.MouseLeft},
	} {
		m = updateModel(m, msg)
		if m.table.Cursor() != 0 || m.page != installedPage || m.mode != browseMode {
			t.Fatalf("unexpected navigation from %T: %+v", msg, msg)
		}
	}
	m.running, m.mode, m.commandPane = true, outputMode, true
	m = click(m, 2, 6)
	m = click(m, 17, 1)
	if m.mode != outputMode || !m.running || m.page != installedPage || m.table.Cursor() != 0 {
		t.Fatal("clicking must leave a running command active")
	}
	m.running = false
	m.resize(43, 14)
	m = click(m, 17, 1)
	if m.page != installedPage || m.mode != outputMode {
		t.Fatal("clicks should be ignored while the resize message is visible")
	}
}

func TestClickCompactAndCommandPanes(t *testing.T) {
	for _, width := range []int{44, 80} {
		m := newModel("/unused/brew")
		m.resize(width, 24)
		m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{{name: "first"}, {name: "second"}}})
		layout := m.layout(len(m.footer()))
		x, y := layout.left+2, 4
		if !layout.wide {
			x, y = 2, 2+layout.listHeight
		}
		m = click(m, x, y)
		if m.mode != outputMode {
			t.Fatalf("Details click did not focus output at width %d", width)
		}
		if !layout.wide {
			m = click(m, 2, 5)
			if m.mode != outputMode {
				t.Fatal("clicking output must not target the hidden list")
			}
		}
		m.commandPane = true
		m.resize(width, 24)
		layout = m.layout(len(m.footer()))
		commandY := 2 + layout.listHeight
		if !layout.wide {
			commandY += layout.detailHeight
		}
		m = click(m, 2, commandY+1)
		if m.mode != outputMode {
			t.Fatal("clicking the command pane must keep output focused")
		}
		m = click(m, 2, 5)
		if m.mode != browseMode {
			t.Fatal("clicking the visible list must leave completed command output")
		}
	}
}
