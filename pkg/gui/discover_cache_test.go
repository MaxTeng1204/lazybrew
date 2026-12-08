package gui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

func submitDiscoverSearch(m *model, query string) tea.Cmd {
	m.openInput(searchInput)
	m.input.SetValue(query)
	return m.submitInput()
}

func runDiscoverSearch(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a fresh Discover search")
	}
	return updateModel(m, cmd())
}

func discoverSearchCount(t *testing.T, brew string) int {
	t.Helper()
	output, err := os.ReadFile(brew + ".searches")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(output), "\n")
}

func TestDiscoverCacheHitAndRefresh(t *testing.T) {
	brew := fakeBrew(t, `
[ "$1" = search ] && [ "$3" = -- ] && [ "$#" -eq 4 ] || exit 2
printf '%s\n' "$4" >> "$0.searches"
printf '%s\n' "${4##*/}"
`)
	m := newTestModel(brew)
	m.switchPage(discoverPage)
	const query = "Homebrew/homebrew-cask/ripgrep"
	cmd := submitDiscoverSearch(&m, query)
	m = runDiscoverSearch(t, m, cmd)
	m.pages[discoverPage].rows[0].Description = "Loaded into the displayed rows only"

	cmd = submitDiscoverSearch(&m, "wget")
	m = runDiscoverSearch(t, m, cmd)
	if cmd := submitDiscoverSearch(&m, query); cmd != nil {
		t.Fatal("a repeat search should restore results without a search command")
	}
	if got := discoverSearchCount(t, brew); got != 4 {
		t.Fatalf("expected two initial searches with two calls each, got %d calls", got)
	}
	rows := m.pages[discoverPage].rows
	if len(rows) != 2 || rows[0].Kind != commands.Cask || rows[1].Kind != commands.Formula {
		t.Fatalf("cached results lost formula/cask identity: %+v", rows)
	}
	if rows[0].Name != query || rows[1].Name != query || rows[0].InventoryName != "ripgrep" || rows[0].Description != "" {
		t.Fatalf("cache should preserve qualified names and keep a separate result snapshot: %+v", rows)
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	m = runDiscoverSearch(t, updated.(model), cmd)
	if got := discoverSearchCount(t, brew); got != 6 {
		t.Fatalf("Ctrl+R should run both searches again, got %d total calls", got)
	}
	if cmd := submitDiscoverSearch(&m, query); cmd != nil {
		t.Fatal("successful refresh should replace the cached result")
	}
}

func TestDiscoverCacheRetriesPartialFailures(t *testing.T) {
	brew := fakeBrew(t, `
[ "$1" = search ] || exit 2
printf '%s\n' "$4" >> "$0.searches"
if [ "$2" = --cask ] && [ ! -f "$0.ready" ]; then
	printf '%s\n' 'API timeout' >&2
	exit 1
fi
printf '%s\n' "$4"
`)
	m := newTestModel(brew)
	m.switchPage(discoverPage)
	cmd := submitDiscoverSearch(&m, "ripgrep")
	m = runDiscoverSearch(t, m, cmd)
	if state := m.pages[discoverPage]; state.err == nil || len(state.rows) != 1 {
		t.Fatalf("expected formula rows and cask error: %+v", state)
	}
	if err := os.WriteFile(brew+".ready", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd = submitDiscoverSearch(&m, "ripgrep")
	m = runDiscoverSearch(t, m, cmd)
	if state := m.pages[discoverPage]; state.err != nil || len(state.rows) != 2 {
		t.Fatalf("retry should restore the full results: %+v", state)
	}
	if got := discoverSearchCount(t, brew); got != 4 {
		t.Fatalf("partial failures should rerun both searches, got %d total calls", got)
	}
}

func TestDiscoverCacheIgnoresSupersededResults(t *testing.T) {
	brew := fakeBrew(t, `
[ "$1" = search ] || exit 2
printf '%s\n' "$4"
`)
	m := newTestModel(brew)
	m.switchPage(discoverPage)
	cmd := submitDiscoverSearch(&m, "ripgrep")
	m = runDiscoverSearch(t, m, cmd)
	pending := submitDiscoverSearch(&m, "wget")
	if cmd := submitDiscoverSearch(&m, "ripgrep"); cmd != nil {
		t.Fatal("cached search should return immediately, even with a search pending")
	}
	m = runDiscoverSearch(t, m, pending)
	if row, ok := m.selected(); !ok || row.Name != "ripgrep" {
		t.Fatalf("an older search replaced the cached result: %+v", row)
	}
}

func TestDiscoverCacheInvalidatesAfterChange(t *testing.T) {
	brew := fakeBrew(t, `
[ "$1" = search ] || exit 2
printf '%s\n' "$4" >> "$0.searches"
printf '%s\n' "$4"
`)
	m := newTestModel(brew)
	m.switchPage(discoverPage)
	cmd := submitDiscoverSearch(&m, "ripgrep")
	m = runDiscoverSearch(t, m, cmd)
	pending := submitDiscoverSearch(&m, "wget")
	m.switchPage(installedPage)
	m.pending = change("m", "update", "Update Homebrew", "update")
	m = updateModel(m, commandFinished{args: m.pending.args})
	m = runDiscoverSearch(t, m, pending)
	m.switchPage(discoverPage)
	if got := len(m.discoverCache); got != 0 {
		t.Fatalf("results cached before or after the change survived invalidation: %d", got)
	}
	for _, query := range []string{"ripgrep", "wget"} {
		cmd := submitDiscoverSearch(&m, query)
		m = runDiscoverSearch(t, m, cmd)
	}
	// The wget search in flight during the change is cancelled before brew starts, so only
	// the initial ripgrep search and the two fresh searches run, two calls each.
	if got := discoverSearchCount(t, brew); got != 6 {
		t.Fatalf("both queries should be fetched again, got %d total calls", got)
	}
}

func TestDiscoverCacheBound(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.switchPage(discoverPage)
	for i := range discoverCacheLimit + 1 {
		submitDiscoverSearch(&m, fmt.Sprint(i))
		m = updateModel(m, pageLoaded{page: discoverPage, request: m.pages[discoverPage].request})
	}
	if len(m.discoverCache) != discoverCacheLimit || submitDiscoverSearch(&m, "0") == nil {
		t.Fatal("the oldest Discover result should be evicted when the cache is full")
	}
}

func TestDiscoverHidesPreviousResultsWhileSearching(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.switchPage(discoverPage)
	m.pages[discoverPage].query = "git"
	m = updateModel(m, pageLoaded{
		page: discoverPage, request: m.pages[discoverPage].request,
		rows: []commands.Entry{{Name: "git", Kind: commands.Formula}},
	})
	m.openSearch()
	m.input.SetValue("")
	m = updateModel(m, tea.PasteMsg{Content: "wget"})
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyTab})
	m = updateModel(m, tea.KeyPressMsg{Code: 'i', Text: "i"})
	if m.mode != browseMode || len(m.visible) != 0 || !m.pages[discoverPage].loading {
		t.Fatal("Tab should return to browsing without leaving the previous results actionable")
	}
}

func TestDiscoverLoadsCatalogAndSearchesWhileTyping(t *testing.T) {
	brew := fakeBrew(t, `
[ "$1" = search ] || exit 2
if [ "$4" = "/.*/" ]; then
  printf '%s\n' git wget
else
  printf '%s\n' "$4"
fi
`)
	m := newTestModel(brew)
	initial := m.switchPage(discoverPage)
	m = runDiscoverSearch(t, m, initial)
	if len(m.visible) != 4 {
		t.Fatalf("initial catalog has %d entries, want 4", len(m.visible))
	}
	m.openInput(searchInput)
	next, first := m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	m = next.(model)
	next, second := m.Update(tea.KeyPressMsg{Code: 'i', Text: "i"})
	m = next.(model)
	if first == nil || second == nil {
		t.Fatal("typing should schedule a search")
	}
	next, stale := m.Update(first())
	m = next.(model)
	if stale != nil {
		t.Fatal("an older scheduled search should not launch")
	}
	next, _ = m.Update(second())
	m = next.(model)
	if m.pages[discoverPage].query != "gi" || !m.pages[discoverPage].loading {
		t.Fatal("latest input should determine the search")
	}
}

func TestDiscoverRanksByInstallCount(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.page = discoverPage
	m.pages[discoverPage].loaded = true
	m.pages[discoverPage].rows = []commands.Entry{
		{Name: "alpha", Kind: commands.Formula},
		{Name: "beta", Kind: commands.Formula},
		{Name: "beta", Kind: commands.Cask},
		{Name: "unknown", Kind: commands.Formula},
	}
	m.syncTable(false)
	m = updateModel(m, installCountsLoaded{counts: commands.InstallCounts{
		"Formula/alpha": 2,
		"Formula/beta":  10,
		"Cask/beta":     5,
	}})
	if m.visible[0].Name != "beta" || m.visible[0].Kind != commands.Formula ||
		m.visible[1].Name != "beta" || m.visible[1].Kind != commands.Cask ||
		m.visible[2].Name != "alpha" || m.visible[3].Name != "unknown" {
		t.Fatalf("unexpected popularity order: %+v", m.visible)
	}
	m.table.SetCursor(0)
	_, details := m.summary(100)
	if !strings.Contains(details, "10 installs (30 days)") {
		t.Fatal("package details should show the matching count")
	}
}
