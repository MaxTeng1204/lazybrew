package gui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

func TestCommandRefreshRestoresSelectedIdentity(t *testing.T) {
	m := newTestModel("unused")
	first := commands.Entry{Name: "alpha", Kind: commands.Formula}
	formula := commands.Entry{Name: "tool", Kind: commands.Formula}
	cask := commands.Entry{Name: "tool", Kind: commands.Cask}
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{first, formula, cask}})
	m.table.SetCursor(2)
	m.pending.confirm = true
	m = updateModel(m, commandFinished{})
	if _, ok := m.selected(); ok {
		t.Fatal("stale rows should be unavailable while reloading")
	}
	cask.Pinned = true
	m = updateModel(m, pageLoaded{page: installedPage, request: m.pages[installedPage].request, rows: []commands.Entry{first, cask, formula}})
	if got, _ := m.selected(); got != cask {
		t.Fatalf("wanted the refreshed cask, got %+v", got)
	}
}

func TestOutdatedSelectionSurvivesBothLoadOrders(t *testing.T) {
	first := commands.Entry{Name: "alpha", Kind: commands.Formula}
	short := commands.Entry{Name: "tool", Kind: commands.Cask}
	qualified := commands.Entry{Name: "org/tap/tool", Kind: commands.Cask}
	for _, order := range [][]page{{outdatedPage, installedPage}, {installedPage, outdatedPage}} {
		m := updateModel(newTestModel("unused"), pageLoaded{page: installedPage, rows: []commands.Entry{qualified}})
		m.switchPage(outdatedPage)
		m = updateModel(m, pageLoaded{page: outdatedPage, request: m.pages[outdatedPage].request, rows: []commands.Entry{first, short}})
		m.table.SetCursor(1)
		m.refreshAfterCommand()
		for _, p := range order {
			rows := []commands.Entry{qualified}
			if p == outdatedPage {
				rows = []commands.Entry{first, short}
			}
			m = updateModel(m, pageLoaded{page: p, request: m.pages[p].request, rows: rows})
		}
		if got, _ := m.selected(); got.Name != qualified.Name {
			t.Fatalf("load order %v selected %+v", order, got)
		}
	}
}

func TestFocusedDetailsFollowReload(t *testing.T) {
	m := newTestModel("unused")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "alpha", Description: "Old description"}}})
	reload := m.refresh()
	m = updateModel(m, tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if reload == nil || !m.focusedDetails() {
		t.Fatal("Ctrl+O should focus Details during a reload")
	}
	m = updateModel(m, pageLoaded{page: installedPage, request: m.pages[installedPage].request, rows: []commands.Entry{{Name: "beta", Description: "Replacement"}}})
	content := m.output.GetContent()
	if !strings.Contains(content, "Replacement") || strings.Contains(content, "Old description") {
		t.Fatalf("stale focused Details: %q", content)
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.mode != browseMode {
		t.Fatal("Escape should restore browsing")
	}
}

func TestDiscoverCancelsObsoleteLookup(t *testing.T) {
	brew := fakeBrew(t, `
case "$*" in
  *slow) touch "$0.started"; exec sleep 10;;
  *) printf '%s\n' '{"formulae":[{"desc":"Selected result"}]}';;
esac`)
	m := newTestModel(brew)
	m.switchPage(discoverPage)
	rows := []commands.Entry{{Name: "slow", Kind: commands.Formula}, {Name: "fast", Kind: commands.Formula}}
	next, fetch := m.Update(pageLoaded{page: discoverPage, request: m.pages[discoverPage].request, rows: rows})
	m = next.(model)
	old := make(chan tea.Msg, 1)
	go func() { old <- fetch() }()
	deadline := time.Now().Add(4 * time.Second)
	for {
		if _, err := os.Stat(brew + ".started"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("slow metadata lookup did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	next, replacement := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = next.(model)
	if replacement == nil {
		t.Fatal("new selection should immediately schedule its own lookup")
	}
	select {
	case result := <-old:
		m = updateModel(m, result)
	case <-time.After(3 * time.Second):
		t.Fatal("obsolete Homebrew lookup kept running")
	}
	if m.pages[discoverPage].rows[0].Details != nil {
		t.Fatal("canceled result was cached")
	}
	m = updateModel(m, replacement())
	row, _ := m.selected()
	if row.Description != "Selected result" {
		t.Fatalf("missing current details: %+v", row)
	}
}
