package gui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func click(m model, x, y int) model {
	return updateModel(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestClickTabs(t *testing.T) {
	for _, width := range []int{44, 80, 132} {
		m := newTestModel("/unused/brew")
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
	m := newTestModel("/unused/brew")
	var rows []commands.Entry
	for i := range 50 {
		rows = append(rows, commands.Entry{Name: fmt.Sprintf("package-%02d", i), Kind: commands.Formula})
	}
	m = updateModel(m, pageLoaded{page: installedPage, rows: rows})
	for _, size := range [][2]int{{80, 24}, {44, 14}, {70, 24}, {132, 35}} {
		m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, key := range []tea.KeyPressMsg{{Code: tea.KeyHome}, {Code: tea.KeyPgDown}, {Code: tea.KeyEnd}, {Code: tea.KeyUp}} {
			m = updateModel(m, key)
			_, before := m.listView()
			lines := strings.Split(ansi.Strip(before), "\n")[1:]
			for y := range lines {
				want := rows[m.listOffset+y].Name
				next := click(m, 2, m.layout(len(m.footer())).top+2+y)
				if row, ok := next.selected(); !ok || row.Name != want {
					t.Fatalf("at %dx%d clicking row %d selected %q, want %q", size[0], size[1], y, row.Name, want)
				}
			}
			if _, after := m.listView(); after != before {
				t.Fatal("hit testing mutated the original table")
			}
		}
	}
}

func TestClickPaneNavigationAndCancellation(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "first", Kind: commands.Formula}, {Name: "second", Kind: commands.Formula},
	}})
	m = click(m, 2, m.layout(len(m.footer())).top+3)
	m = click(m, m.layout(len(m.footer())).left+2, m.layout(len(m.footer())).detailTop()+1)
	if m.mode != outputMode || !strings.Contains(m.output.GetContent(), "second") {
		t.Fatal("clicking Details should focus the selected package details")
	}
	m = click(m, 2, m.layout(len(m.footer())).top+2)
	if row, _ := m.selected(); m.mode != browseMode || row.Name != "first" {
		t.Fatal("clicking the list should return to browsing and select the clicked row")
	}
	m.openInput(filterInput)
	m.input.SetValue("second")
	m.applyFilter()
	m = click(m, 2, m.layout(len(m.footer())).top+2)
	if row, _ := m.selected(); m.mode != browseMode || m.input.Focused() || m.pages[m.page].filter != "second" || row.Name != "second" {
		t.Fatal("clicking the filtered list should keep the filter and select the clicked package")
	}
	m.choose(change("delete", "uninstall", "Uninstall", "uninstall", "second"))
	m = click(m, 2, m.layout(len(m.footer())).top+1)
	if m.mode != browseMode || m.running {
		t.Fatal("clicking the list should cancel confirmation without executing a command")
	}
}

func TestClickIgnoresInactiveAreasAndRunningCommands(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "first"}, {Name: "second"}}})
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
	m = click(m, 2, m.layout(len(m.footer())).top+3)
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
		m := newTestModel("/unused/brew")
		m.resize(width, 24)
		m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "first"}, {Name: "second"}}})
		layout := m.layout(len(m.footer()))
		x, y := layout.left+2, layout.detailTop()+1
		if !layout.wide {
			x, y = 2, layout.detailTop()
		}
		m = click(m, x, y)
		if m.mode != outputMode {
			t.Fatalf("Details click did not focus output at width %d", width)
		}
		if !layout.wide {
			m = click(m, 2, m.layout(len(m.footer())).top+3)
			if m.mode != outputMode {
				t.Fatal("clicking output must not target the hidden list")
			}
		}
		m.runCommand(inspect("", "", "Package info", "info", "first"))
		m = updateModel(m, commandFinished{args: []string{"info", "first"}})
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		layout = m.layout(len(m.footer()))
		top, height := layout.detailTop(), layout.detailHeight
		commandX := 2
		if layout.wide {
			commandX += layout.left
		}
		m = click(m, commandX, top+height+1)
		if !m.commandFocused() {
			t.Fatal("clicking the command pane must focus the completed log")
		}
		m = click(m, 2, m.layout(len(m.footer())).top+3)
		if m.mode != browseMode {
			t.Fatal("clicking the visible list must leave completed command output")
		}
	}
}

func TestWheelScrollsPaneUnderPointer(t *testing.T) {
	for _, width := range []int{44, 80} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m := newTestModel("/unused/brew")
			m.resize(width, 24)
			var rows []commands.Entry
			for i := range 50 {
				rows = append(rows, commands.Entry{Name: fmt.Sprintf("package-%02d", i), Description: "first line\n" + strings.Repeat("description\n", 30)})
			}
			m = updateModel(m, pageLoaded{page: installedPage, rows: rows})
			wheel := func(button tea.MouseButton, x, y int) {
				m = updateModel(m, tea.MouseWheelMsg{X: x, Y: y, Button: button})
			}
			l := m.layout(len(m.footer()))
			x, y := l.left+2, l.detailTop()+1
			if !l.wide {
				x, y = 2, l.detailTop()
			}
			if !strings.Contains(m.render(), "first line") {
				t.Fatal("the top of Details should be visible before scrolling")
			}
			wheel(tea.MouseWheelDown, x, y)
			if m.mode != browseMode || m.table.Cursor() != 0 || strings.Contains(m.render(), "first line") {
				t.Fatal("wheel over Details should scroll the summary in place")
			}
			wheel(tea.MouseWheelUp, x, y)
			if !strings.Contains(m.render(), "first line") {
				t.Fatal("wheel up should return Details to the top")
			}
			wheel(tea.MouseWheelDown, x, y)
			m.output.MouseWheelDelta = 1
			wheel(tea.MouseWheelDown, 2, m.layout(len(m.footer())).top+2)
			if m.listOffset == 0 || m.table.Cursor() != m.listOffset || m.detailOffset != 0 {
				t.Fatal("scrolling a row at the top edge should keep it visible and reset Details")
			}
			cursor := m.table.Cursor()
			wheel(tea.MouseWheelUp, 2, m.layout(len(m.footer())).top+2)
			if m.listOffset != 0 || m.table.Cursor() != cursor {
				t.Fatal("wheel up should scroll the pane back without changing the visible selection")
			}
			m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyHome})

			m.showOutput("Help", strings.Repeat("line\n", 40))
			m.resize(width, 24)
			wheel(tea.MouseWheelDown, x, m.layout(len(m.footer())).detailTop()+1)
			if m.mode != outputMode || m.output.AtTop() || m.table.Cursor() != 0 {
				t.Fatal("wheel over expanded output should scroll it, including over a hidden list")
			}

			m.runCommand(inspect("", "", "Package info", "info", "first"))
			m.resize(width, 24)
			m.logView.SetContent(strings.Repeat("line\n", 40))
			m.logView.GotoBottom()
			l = m.layout(len(m.footer()))
			top, height := l.detailTop(), l.detailHeight
			commandTop := top + height
			commandX := 2
			if l.wide {
				commandX += l.left
				wheel(tea.MouseWheelUp, 2, commandTop+2)
			}
			wheel(tea.MouseWheelUp, 2, m.layout(len(m.footer())).top+2)
			wheel(tea.MouseWheelUp, commandX, commandTop+l.commandHeight)
			if !m.logView.AtBottom() || m.table.Cursor() != 0 {
				t.Fatal("wheel over the list or status line should leave the running command alone")
			}
			wheel(tea.MouseWheelUp, commandX, commandTop+2)
			if !m.running || m.logView.AtBottom() {
				t.Fatal("wheel over a live command should scroll its output")
			}
			wheel(tea.MouseWheelDown, commandX, commandTop+2)
			if !m.logView.AtBottom() {
				t.Fatal("wheel down should return live output to the bottom")
			}
		})
	}
}

func TestWheelKeepsSelectionUntilPaneEdge(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {44, 24}, {80, 24}, {132, 35}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			m := newTestModel("/unused/brew")
			m.resize(size[0], size[1])
			m.output.MouseWheelDelta = 1
			var rows []commands.Entry
			for i := range 50 {
				rows = append(rows, commands.Entry{Name: fmt.Sprintf("package-%02d", i), Description: strings.Repeat("details\n", 30)})
			}
			m = updateModel(m, pageLoaded{page: installedPage, rows: rows})
			height := m.table.Height()
			middle := height / 2
			for range middle {
				m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown})
			}
			wheel := func(button tea.MouseButton) {
				m = updateModel(m, tea.MouseWheelMsg{X: 2, Y: m.layout(len(m.footer())).top + 2, Button: button})
			}
			m.detailOffset = 4
			for offset := 1; offset <= middle; offset++ {
				wheel(tea.MouseWheelDown)
				if m.listOffset != offset || m.table.Cursor() != middle || m.detailOffset != 4 {
					t.Fatalf("offset %d: pane should scroll while selection and Details stay put: offset=%d cursor=%d details=%d", offset, m.listOffset, m.table.Cursor(), m.detailOffset)
				}
				_, body := m.listView()
				first := strings.Fields(strings.Split(ansi.Strip(body), "\n")[1])[1]
				if first != rows[offset].Name {
					t.Fatalf("pane begins with %q, want %q", first, rows[offset].Name)
				}
			}
			wheel(tea.MouseWheelDown)
			if m.listOffset != middle+1 || m.table.Cursor() != middle+1 || m.detailOffset != 0 {
				t.Fatal("continued scrolling at the top edge should advance the selection")
			}
			m = click(m, 2, m.layout(len(m.footer())).top+2+height-1)
			if m.table.Cursor() != m.listOffset+height-1 {
				t.Fatal("clicks must select the displayed row after wheel scrolling")
			}
			wheel(tea.MouseWheelUp)
			if m.table.Cursor() != m.listOffset+height-1 {
				t.Fatal("scrolling up at the bottom edge should move the selection back")
			}

			m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEnd})
			if m.listOffset != len(rows)-height {
				t.Fatal("keyboard navigation should reveal the selected row")
			}
			m = click(m, 2, m.layout(len(m.footer())).top+2+middle)
			cursor := m.table.Cursor()
			for range height - middle - 1 {
				wheel(tea.MouseWheelUp)
				if m.table.Cursor() != cursor {
					t.Fatal("scrolling up should preserve the selection until the bottom edge")
				}
			}
			wheel(tea.MouseWheelUp)
			if m.table.Cursor() != cursor-1 {
				t.Fatal("continued scrolling past the bottom edge should move the selection")
			}
			for range len(rows) {
				wheel(tea.MouseWheelDown)
			}
			cursor = m.table.Cursor()
			wheel(tea.MouseWheelDown)
			if m.listOffset != len(rows)-height || m.table.Cursor() != cursor {
				t.Fatal("scrolling at the end of the list should stop without moving the selection")
			}
			for range len(rows) {
				wheel(tea.MouseWheelUp)
			}
			cursor = m.table.Cursor()
			wheel(tea.MouseWheelUp)
			if m.listOffset != 0 || m.table.Cursor() != cursor {
				t.Fatal("scrolling at the start of the list should stop without moving the selection")
			}
		})
	}
}

func TestListScrollClampsAfterFilteringAndResizing(t *testing.T) {
	m := newTestModel("/unused/brew")
	var rows []commands.Entry
	for i := range 50 {
		rows = append(rows, commands.Entry{Name: fmt.Sprintf("package-%02d", i)})
	}
	m = updateModel(m, pageLoaded{page: installedPage, rows: rows})
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEnd})
	m = updateModel(m, tea.WindowSizeMsg{Width: 44, Height: 14})
	if m.table.Cursor() < m.listOffset || m.table.Cursor() >= m.listOffset+m.table.Height() {
		t.Fatal("resizing must keep the selection visible")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: '/', Text: "/"})
	m = updateModel(m, tea.PasteMsg{Content: "package-49"})
	if m.listOffset != 0 || len(m.visible) != 1 {
		t.Fatal("filtering should clamp the scroll position to the remaining rows")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updateModel(m, tea.MouseWheelMsg{X: 2, Y: 5, Button: tea.MouseWheelDown})
	if m.listOffset != 0 || m.table.Cursor() != 0 {
		t.Fatal("a list that fits in the pane should not scroll or change selection")
	}
	m.openInput(filterInput)
	m.input.SetValue("missing-package")
	m.applyFilter()
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updateModel(m, tea.MouseWheelMsg{X: 2, Y: 5, Button: tea.MouseWheelDown})
	if m.listOffset != 0 || len(m.visible) != 0 {
		t.Fatal("an empty list should keep its scroll position at zero")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: '6', Text: "6"})
	if m.listOffset != 0 || m.table.Cursor() != 0 {
		t.Fatal("switching tabs should reset the list scroll position")
	}
}

func TestClickSwitchesBetweenRightPanes(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {70, 24}, {100, 30}} {
		m := newTestModel("/unused/brew")
		m.resize(size[0], size[1])
		m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula}}})
		m.logTitle = "Package information"
		m.logView.SetContent("previous output")
		m.focusCommandLog()
		m.resize(m.width, m.height)
		for _, wantLog := range []bool{false, true} {
			l := m.layout(len(m.footer()))
			x, y := 2, l.detailTop()
			if l.wide {
				x += l.left
			}
			if wantLog {
				y += l.detailHeight
			}
			m = click(m, x, y)
			if wantLog && !m.commandFocused() || !wantLog && !m.focusedDetails() {
				t.Fatalf("at %v clicking the right pane did not switch focus", size)
			}
			if m.logView.GetContent() != "previous output" {
				t.Fatal("switching focus should preserve the completed log")
			}
		}
	}
}
