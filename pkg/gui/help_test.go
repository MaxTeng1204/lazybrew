package gui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func TestHelpPopupCenteredAndKeepsBackground(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {70, 18}, {80, 24}, {132, 35}, {200, 60}} {
		m := newTestModel("/unused/brew")
		m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
		m.resize(size[0], size[1])
		background := strings.Split(ansi.Strip(m.render()), "\n")
		m = updateModel(m, tea.KeyPressMsg{Code: '?', Text: "?"})
		screen := m.render()
		if w, h := lipgloss.Size(screen); w != size[0] || h != size[1] {
			t.Fatalf("help at %dx%d rendered %dx%d", size[0], size[1], w, h)
		}
		width, height := min(80, size[0]-4), min(32, size[1]-2)
		x, y := (size[0]-width)/2, (size[1]-height)/2
		lines := strings.Split(ansi.Strip(screen), "\n")
		if ansi.Cut(lines[y], x, x+1) != "╭" || ansi.Cut(lines[y], x+width-1, x+width) != "╮" ||
			ansi.Cut(lines[y+height-1], x, x+1) != "╰" || ansi.Cut(lines[y+height-1], x+width-1, x+width) != "╯" {
			t.Fatalf("help border is not centered at %dx%d:\n%s", size[0], size[1], screen)
		}
		if !strings.Contains(lines[y], "Keybindings · Installed") || !strings.Contains(lines[y+height-2], "Esc/q/? close") {
			t.Fatalf("help title or close hint is missing at %dx%d", size[0], size[1])
		}
		for i, line := range lines {
			if i < y || i >= y+height {
				if strings.TrimRight(line, " ") != strings.TrimRight(background[i], " ") {
					t.Fatalf("help changed background row %d at %dx%d", i, size[0], size[1])
				}
			} else if strings.TrimRight(ansi.Cut(line, 0, x), " ") != strings.TrimRight(ansi.Cut(background[i], 0, x), " ") ||
				strings.TrimRight(ansi.Cut(line, x+width, size[0]), " ") != strings.TrimRight(ansi.Cut(background[i], x+width, size[0]), " ") {
				t.Fatalf("help changed background beside row %d at %dx%d:\nactual: %q\nbackground: %q", i, size[0], size[1], line, background[i])
			}
		}
	}
}

func TestHelpPopupBlocksActionsAndRestoresSelection(t *testing.T) {
	for _, closeKey := range []tea.KeyPressMsg{{Code: tea.KeyEscape}, {Code: 'q', Text: "q"}, {Code: '?', Text: "?"}} {
		m := newTestModel("/unused/brew")
		m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
			{Name: "git", Kind: commands.Formula, Installed: true},
			{Name: "git-lfs", Kind: commands.Formula, Installed: true},
		}})
		m.pages[installedPage].filter = "git"
		m.syncTable(false)
		m.table.SetCursor(1)
		m = updateModel(m, tea.KeyPressMsg{Code: '?', Text: "?"})
		if m.mode != helpMode || !strings.Contains(m.output.GetContent(), "Uninstall package") {
			t.Fatal("? should open help with the selected package's commands")
		}
		for _, key := range []tea.KeyPressMsg{{Code: tea.KeyTab}, {Code: tea.KeyDelete}, {Code: 'y', Text: "y"}, {Code: 'r', Mod: tea.ModCtrl}} {
			next, cmd := m.Update(key)
			m = next.(model)
			if cmd != nil || m.mode != helpMode || m.running || m.page != installedPage || m.table.Cursor() != 1 {
				t.Fatalf("%s should not act on the view behind help", key.String())
			}
		}
		for _, pos := range [][2]int{{0, 1}, {3, 5}, {60, 8}} {
			m = click(m, pos[0], pos[1])
			if m.mode != helpMode || m.page != installedPage || m.table.Cursor() != 1 {
				t.Fatal("clicks must not pass through help")
			}
		}
		next, cmd := m.Update(closeKey)
		m = next.(model)
		if cmd != nil || m.mode != browseMode || m.table.Cursor() != 1 || m.pages[installedPage].filter != "git" {
			t.Fatalf("%s should close help and restore browsing", closeKey.String())
		}
	}
}

func TestHelpPopupScrollAndResize(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.resize(44, 14)
	m = updateModel(m, tea.KeyPressMsg{Code: '?', Text: "?"})
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.output.AtTop() {
		t.Fatal("Page Down should scroll help")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEnd})
	if !m.output.AtBottom() || !strings.Contains(m.render(), "Esc returns") {
		t.Fatal("End should reveal the last help lines")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyHome})
	m = updateModel(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 0, Y: 5})
	if !m.output.AtTop() {
		t.Fatal("scrolling outside help must not change a pane")
	}
	m = updateModel(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 10, Y: 5})
	if m.output.AtTop() {
		t.Fatal("scrolling inside help should scroll its commands")
	}
	for _, size := range [][2]int{{40, 10}, {132, 35}, {44, 14}} {
		m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if m.mode != helpMode {
			t.Fatal("resizing should keep help open")
		}
		if size[0] >= minTerminalWidth {
			if w, h := lipgloss.Size(m.render()); w != size[0] || h != size[1] {
				t.Fatalf("resized help overflowed %dx%d: %dx%d", size[0], size[1], w, h)
			}
		}
	}
}
