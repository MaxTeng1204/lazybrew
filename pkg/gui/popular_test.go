package gui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

var popularCounts = commands.InstallCounts{"Formula/git": 900, "Formula/glibc": 800, "Formula/wget": 50, "Cask/editor": 400}

const popularInfoBrew = `
case "$*" in
  'info --json=v2 --formula -- git glibc wget')
    printf '%s\n' '{"formulae":[{"name":"git","desc":"Version control","versions":{"stable":"2.55"}},{"name":"glibc","requirements":[{"name":"linux"}]},{"name":"wget","desc":"Downloader","versions":{"stable":"1.25"}}]}';;
  'info --json=v2 --cask -- editor')
    printf '%s\n' '{"casks":[{"token":"editor","desc":"A text editor","version":"2.0"}]}';;
  search*) printf '%s\n' 'searched';;
  *) echo "unexpected: $*" >&2; exit 2;;
esac`

// openPopular opens Discover with analytics ready and returns the model holding the popular list.
func openPopular(t *testing.T, brew string) (model, tea.Cmd) {
	t.Helper()
	m := newTestModel(brew)
	m.installCounts = popularCounts
	load := m.switchPage(discoverPage)
	if load == nil {
		t.Fatal("opening Discover should load the popular list")
	}
	next, enrich := m.Update(load())
	return next.(model), enrich
}

func TestDiscoverStartsFromPopularPackagesWithoutRunningBrew(t *testing.T) {
	// Any attempt to run brew fails: the list must come from the analytics alone.
	m, enrich := openPopular(t, "/missing/brew")
	if got := names(m); !slices.Equal(got, []string{"git", "glibc", "editor", "wget"}) {
		t.Fatalf("popular list should be ranked by installs: %v", got)
	}
	state := m.pages[discoverPage]
	if !state.popular || !state.loading || enrich == nil {
		t.Fatalf("the list should stay loading until descriptions arrive: %+v", state)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Discover · 4 popular") {
		t.Fatalf("the title should say the list is popular packages:\n%s", ansi.Strip(m.render()))
	}
	row, _ := m.selected()
	if m.needsPackageDetails(row) {
		t.Fatal("no per-row lookup should start while the batch lookup is running")
	}
	// A failing batch lookup leaves the plain list and lets per-row lookups take over.
	m = updateModel(m, enrich())
	if m.pages[discoverPage].loading || len(m.visible) != 4 {
		t.Fatal("a failed lookup should keep the rows and stop loading")
	}
	if row, _ = m.selected(); !m.needsPackageDetails(row) {
		t.Fatal("per-row lookups should resume after the batch lookup fails")
	}
}

func TestPopularListGainsDescriptionsAndDropsLinuxOnlyFormulae(t *testing.T) {
	m, enrich := openPopular(t, fakeBrew(t, popularInfoBrew))
	m = updateModel(m, enrich())
	if got := names(m); !slices.Equal(got, []string{"git", "editor", "wget"}) {
		t.Fatalf("Linux-only formulae should disappear once known: %v", got)
	}
	if row, _ := m.selected(); row.Name != "git" || row.Description != "Version control" || row.Details == nil || m.needsPackageDetails(row) {
		t.Fatalf("rows should arrive with their details: %+v", row)
	}
	if m.pages[discoverPage].loading || !m.pages[discoverPage].popular {
		t.Fatal("the list should be done loading and still be the popular list")
	}
	if got := m.cell(versionColumn, m.visible[1]); !strings.Contains(got, "2.0") {
		t.Fatalf("the Version column should show the available version, got %q", got)
	}
}

func TestPopularListIsCachedAndRestoredWithoutBrew(t *testing.T) {
	m, enrich := openPopular(t, fakeBrew(t, popularInfoBrew))
	m = updateModel(m, enrich())
	m.mode = browseMode
	if cmd := submitDiscoverSearch(&m, "wget"); cmd == nil || m.pages[discoverPage].popular {
		t.Fatal("a search should leave the popular list")
	}
	if cmd := submitDiscoverSearch(&m, ""); cmd != nil {
		t.Fatal("clearing the search should restore the popular list from the cache")
	}
	if got := names(m); !slices.Equal(got, []string{"git", "editor", "wget"}) || !m.pages[discoverPage].popular || m.pages[discoverPage].loading {
		t.Fatalf("restored list = %v, state %+v", got, m.pages[discoverPage])
	}
}

func TestStalePopularLookupIsIgnored(t *testing.T) {
	m, enrich := openPopular(t, fakeBrew(t, popularInfoBrew))
	late := enrich() // Started for the popular list...
	m.openInput(searchInput)
	m.input.SetValue("wget") // ...then the user starts a search.
	m.liveDiscoverSearch()
	m = updateModel(m, late)
	if len(m.visible) != 0 || m.pages[discoverPage].popular || !m.pages[discoverPage].loading {
		t.Fatalf("an old lookup changed the new search: %v, %+v", names(m), m.pages[discoverPage])
	}
}

func TestDiscoverWaitsForAnalyticsThenLoadsThePopularList(t *testing.T) {
	m := newTestModel("/missing/brew")
	m.countsLoaded = false // The analytics download is still running.
	if cmd := m.switchPage(discoverPage); cmd != nil {
		t.Fatal("nothing should run while waiting for analytics")
	}
	if state := m.pages[discoverPage]; !state.loading || !state.waiting {
		t.Fatalf("Discover should show it is loading: %+v", state)
	}
	next, load := m.Update(installCountsLoaded{counts: popularCounts})
	m = next.(model)
	if load == nil || m.pages[discoverPage].waiting {
		t.Fatal("arriving analytics should resume the load")
	}
	m = updateModel(m, load())
	if !m.pages[discoverPage].popular || len(m.visible) != 4 {
		t.Fatalf("popular list missing after analytics arrived: %v", names(m))
	}
}

func TestDiscoverFallsBackToTheCatalogWhenAnalyticsFail(t *testing.T) {
	brew := fakeBrew(t, popularInfoBrew)
	m := newTestModel(brew)
	m.countsLoaded = false
	m.switchPage(discoverPage)
	next, load := m.Update(installCountsLoaded{err: assertError("offline")})
	m = updateModel(next.(model), load())
	if state := m.pages[discoverPage]; state.popular || state.loading || len(m.visible) == 0 {
		t.Fatalf("without analytics Discover should list the catalog like before: %+v", state)
	}
}

type assertError string

func (e assertError) Error() string { return string(e) }

func TestReloadOnThePopularListDownloadsAnalyticsAgain(t *testing.T) {
	m, enrich := openPopular(t, fakeBrew(t, popularInfoBrew))
	m = updateModel(m, enrich())
	next, reload := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	m = next.(model)
	if reload == nil || !m.pages[discoverPage].waiting || !m.pages[discoverPage].loading {
		t.Fatal("Ctrl+R should reload the analytics behind the list")
	}
	next, load := m.Update(installCountsLoaded{counts: commands.InstallCounts{"Formula/ripgrep": 7}})
	m = updateModel(next.(model), load())
	if got := names(m); !slices.Equal(got, []string{"ripgrep"}) {
		t.Fatalf("the reloaded list should use the new analytics: %v", got)
	}
}

func TestSortingWorksOnThePopularList(t *testing.T) {
	m, enrich := openPopular(t, fakeBrew(t, popularInfoBrew))
	m = updateModel(m, enrich())
	m = press(m, "S", "3") // Casks first
	if got := names(m); !slices.Equal(got, []string{"editor", "git", "wget"}) {
		t.Fatalf("casks first = %v", got)
	}
}
