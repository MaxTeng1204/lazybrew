package gui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func TestHAndLMovePaneFocusNotTabs(t *testing.T) {
	m := installedModel(t, 120, 30)
	m.logTitle = "Update"
	m.logView.SetContent("done")

	m = press(m, "l")
	if !m.focusedDetails() || m.page != installedPage {
		t.Fatalf("l should focus Details on the same tab: mode %v page %v", m.mode, m.page)
	}
	m = press(m, "l")
	if !m.commandFocused() {
		t.Fatal("l from Details should focus the command log")
	}
	m = press(m, "l")
	if !m.commandFocused() {
		t.Fatal("l from the last pane should stay put")
	}
	m = press(m, "h")
	if !m.focusedDetails() {
		t.Fatal("h from the command log should focus Details")
	}
	m = press(m, "h")
	if m.mode != browseMode || m.page != installedPage {
		t.Fatalf("h from Details should return to the list: mode %v page %v", m.mode, m.page)
	}
	m = press(m, "h")
	if m.mode != browseMode || m.page != installedPage {
		t.Fatal("h from the list should do nothing")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.page != outdatedPage {
		t.Fatal("Tab should still switch tabs")
	}
}

func TestLWithoutCommandLogStaysInDetails(t *testing.T) {
	m := press(installedModel(t, 120, 30), "l", "l")
	if !m.focusedDetails() {
		t.Fatalf("an empty command log has nothing to focus: mode %v", m.mode)
	}
}

func TestScrollbarAppearsOnlyWhenContentOverflows(t *testing.T) {
	m := installedModel(t, 120, 30)
	if strings.Contains(m.render(), "█") {
		t.Fatal("no pane overflows, so there should be no scrollbar")
	}
	var rows []commands.Entry
	for i := range 100 {
		rows = append(rows, commands.Entry{Name: fmt.Sprintf("pkg%03d", i), Kind: commands.Formula, Installed: true})
	}
	m = updateModel(m, pageLoaded{page: installedPage, request: m.pages[installedPage].request, rows: rows})
	if !strings.Contains(m.render(), "█") {
		t.Fatal("a long list should show a scrollbar")
	}
	thumb := func(m model) int {
		for i, line := range strings.Split(ansi.Strip(m.render()), "\n") {
			if r := []rune(line); len(r) > 78 && strings.Contains(string(r[:80]), "█") {
				return i
			}
		}
		return -1
	}
	top := thumb(m)
	m = press(m, "G")
	if bottom := thumb(m); top < 0 || bottom <= top {
		t.Fatalf("the thumb should move down with the cursor: top %d, bottom %d", top, bottom)
	}
}

func TestScrollbarFollowsCommandLog(t *testing.T) {
	m := installedModel(t, 120, 30)
	m.logTitle = "Update"
	m.logView.SetContent(strings.Repeat("line\n", 100))
	if !strings.Contains(m.scrollbar(strings.Repeat("│x│\n", 6)+"│x│", viewportScroll(m.logView)), "█") {
		t.Fatal("a long command log should draw a thumb")
	}
}

func TestTabNumbersWorkFromEveryPane(t *testing.T) {
	for _, keys := range [][]string{{}, {"l"}, {"l", "l"}} {
		m := installedModel(t, 120, 30)
		m.logTitle = "Update"
		m.logView.SetContent("done")
		m = press(m, keys...)
		m = press(m, "3")
		if m.page != discoverPage || m.mode != browseMode {
			t.Errorf("after %v, 3 should switch to Discover and focus its list: page %v mode %v", keys, m.page, m.mode)
		}
	}
}

func TestJAndKScrollTheFocusedPane(t *testing.T) {
	m := installedModel(t, 120, 30)
	m.logTitle = "Update"
	m.logView.SetContent(strings.Repeat("line\n", 100))
	m = press(m, "l", "l")
	if !m.commandFocused() {
		t.Fatal("the command log should be focused")
	}
	if m = press(m, "j"); !m.commandFocused() || m.logView.YOffset() == 0 {
		t.Fatalf("j should scroll the command log, offset %d", m.logView.YOffset())
	}
	if m = press(m, "k"); m.logView.YOffset() != 0 {
		t.Fatalf("k should scroll back up, offset %d", m.logView.YOffset())
	}
}
