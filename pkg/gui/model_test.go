package gui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func updateModel(m model, msg tea.Msg) model {
	updated, _ := m.Update(msg)
	return updated.(model)
}

func TestCommandsRequireConfirmation(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
	key := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	m = next.(model)
	if cmd != nil || m.mode != confirmMode || commands.ShowCommand(m.pending.args) != "brew uninstall --formula git" {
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
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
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
	m := newTestModel("/unused/brew")
	m.switchPage(discoverPage)
	m.pages[discoverPage].query = "old"
	m.load(discoverPage)
	first := m.pages[discoverPage].request
	m.pages[discoverPage].query = "new"
	m.load(discoverPage)
	second := m.pages[discoverPage].request
	m = updateModel(m, pageLoaded{page: discoverPage, request: second, rows: []commands.Entry{{Name: "new", Kind: commands.Cask}}})
	m = updateModel(m, pageLoaded{page: discoverPage, request: first, rows: []commands.Entry{{Name: "old", Kind: commands.Formula}}})
	if row, ok := m.selected(); !ok || row.Name != "new" {
		t.Fatalf("stale search replaced the current inventory: %+v", row)
	}
}

func TestLayoutFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {70, 18}, {80, 24}, {132, 35}} {
		m := newTestModel("/unused/brew")
		m.resize(size[0], size[1])
		m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{
			Name: "internationalization", Kind: commands.Formula, Description: strings.Repeat("Development library. ", 25),
			Installed: true, Pinned: true,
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
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "first-package", Kind: commands.Formula, Installed: true},
		{Name: "selected-package", Kind: commands.Formula, Installed: true},
	}})
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown})
	m = updateModel(m, tea.WindowSizeMsg{Width: minTerminalWidth, Height: minTerminalHeight})
	if _, list := m.listView(); !strings.Contains(list, "selected-package") {
		t.Fatalf("the selected row should remain visible after resizing: %q", list)
	}
}

func TestVimNavigation(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "first", Kind: commands.Formula, Installed: true},
		{Name: "second", Kind: commands.Formula, Installed: true},
		{Name: "last", Kind: commands.Formula, Installed: true},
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
		if row, ok := m.selected(); !ok || row.Name != step.row {
			t.Fatalf("after %q selected %q, want %q", step.keys, row.Name, step.row)
		}
	}
	if m.page != installedPage || m.mode != browseMode {
		t.Fatalf("h and l move between panes, not tabs: page %v, mode %v", m.page, m.mode)
	}
}

func TestContextualShortcutsRunDirectly(t *testing.T) {
	for _, test := range []struct {
		page     page
		row      commands.Entry
		key      tea.KeyPressMsg
		hint     string
		command  string
		wantMode mode
		inFooter bool
	}{
		{outdatedPage, commands.Entry{Name: "git", Kind: commands.Formula, Installed: true}, tea.KeyPressMsg{Code: 'X', Text: "X"}, "unlink", "brew unlink --formula git", confirmMode, false},
		{discoverPage, commands.Entry{}, tea.KeyPressMsg{Code: 'C', Text: "C"}, "install cask", "brew install --cask", inputMode, false},
		{servicesPage, commands.Entry{Name: "redis"}, tea.KeyPressMsg{Code: 't', Text: "t"}, "run", "brew services run redis", confirmMode, true},
		{tapsPage, commands.Entry{}, tea.KeyPressMsg{Code: 'n', Text: "n"}, "add tap", "brew tap", inputMode, true},
		{tapsPage, commands.Entry{Name: "owner/tap"}, tea.KeyPressMsg{Code: tea.KeyDelete}, "remove", "brew untap owner/tap", confirmMode, true},
		{installedPage, commands.Entry{Name: "git", Kind: commands.Formula, Installed: true}, tea.KeyPressMsg{Code: tea.KeyDelete}, "uninstall", "brew uninstall --formula git", confirmMode, true},
		{installedPage, commands.Entry{Name: "git", Kind: commands.Formula, Installed: true}, tea.KeyPressMsg{Code: 'd', Text: "d"}, "deps", "brew deps --tree --formula git", outputMode, false},
		{installedPage, commands.Entry{Name: "git", Kind: commands.Formula, Installed: true}, tea.KeyPressMsg{Code: 'D', Text: "D"}, "dependents", "brew uses --installed git", outputMode, false},
		{installedPage, commands.Entry{Name: "git", Kind: commands.Formula, Installed: true}, tea.KeyPressMsg{Code: 'R', Text: "R"}, "reinstall", "brew reinstall --formula git", confirmMode, false},
		{maintenancePage, commands.Entry{Name: "Update Homebrew and taps"}, tea.KeyPressMsg{Code: tea.KeyEnter}, "open", "brew update", confirmMode, true},
	} {
		m := newTestModel("/unused/brew")
		m.resize(minTerminalWidth, minTerminalHeight)
		m.switchPage(test.page)
		if test.row.Name != "" {
			m = updateModel(m, pageLoaded{page: test.page, request: m.pages[test.page].request, rows: []commands.Entry{test.row}})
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
		if m.mode != helpMode || !strings.Contains(m.output.GetContent(), "  "+label+" ") {
			t.Errorf("%s help omitted %s", pageNames[test.page], label)
		}
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		m = updateModel(m, test.key)
		if m.mode != test.wantMode || commands.ShowCommand(m.pending.args) != test.command || m.running != (test.wantMode == outputMode) {
			t.Errorf("%q did not open the expected command: %v", test.key.String(), m.pending)
		}
	}
}

func TestFilterAndSearchKeysAreConsistentAcrossTabs(t *testing.T) {
	for p := installedPage; p < pageCount; p++ {
		m := newTestModel("/unused/brew")
		m.switchPage(p)
		placeholder := "/ Filter this tab"
		if p <= discoverPage {
			placeholder = "/ Search packages"
		}
		if top := ansi.Strip(m.render()); !strings.Contains(top, placeholder) {
			t.Errorf("search bar is missing on %s: %q", pageNames[p], top)
		}
		m.pages[p].filter = "existing filter"
		m = updateModel(m, tea.KeyPressMsg{Code: '/', Text: "/"})
		if p == discoverPage {
			if !m.searchFocused() {
				t.Error("/ should search Discover")
			}
			m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
			continue
		}
		if m.page != p || m.mode != inputMode || m.inputKind != filterInput || m.input.Value() != "existing filter" {
			t.Errorf("/ should filter %s", pageNames[p])
		}
		m.input.SetValue("new filter")
		m.applyFilter()
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		if m.pages[p].filter != "" {
			t.Errorf("Escape should clear the filter on %s", pageNames[p])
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

func TestSearchBarCentersPromptAndHidesHintOnFocus(t *testing.T) {
	for _, size := range []struct{ width, height, searchRows int }{{44, 14, 1}, {80, 18, 3}, {100, 24, 3}} {
		m := newTestModel("/unused/brew")
		m.resize(size.width, size.height)
		if width, height := lipgloss.Size(m.searchBar()); height != size.searchRows || (height > 1 && width != size.width) {
			t.Fatalf("at %dx%d the search bar rendered %dx%d", size.width, size.height, width, height)
		}
		center := 2 + size.searchRows/2
		idle := strings.Split(m.render(), "\n")[center]
		muted := lipgloss.NewStyle().Foreground(m.theme.border).Faint(m.theme.border == nil).Render("Search packages")
		if !strings.Contains(ansi.Strip(idle), "/ Search packages") || !strings.Contains(idle, muted) {
			t.Errorf("at height %d the center row should show a muted hint: %q", size.height, idle)
		}
		m = click(m, size.width-2, center)
		focused := ansi.Strip(strings.Split(m.render(), "\n")[center])
		if !m.searchFocused() || !strings.Contains(focused, "/") || strings.Contains(focused, "Search packages") {
			t.Errorf("at height %d focusing should keep the slash centered and hide the hint: %q", size.height, focused)
		}
	}
}

func TestSearchBarClickEditAndClear(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {100, 24}} {
		m := newTestModel("/unused/brew")
		width, height := size[0], size[1]
		m.resize(width, height)
		m.switchPage(discoverPage)
		m.pages[discoverPage].query = "ripgrep"
		m = click(m, 2, 2)
		if m.page != discoverPage || !m.searchFocused() || m.input.Value() != "ripgrep" {
			t.Fatal("clicking the search bar should focus the existing query")
		}
		m = updateModel(m, tea.KeyPressMsg{Code: 'a', Text: "a"})
		screen := m.render()
		if top := ansi.Strip(screen); !strings.Contains(top, "ripgrepa") {
			t.Fatalf("search edits should appear in the top bar: %q", top)
		}
		m = updateModel(m, tea.PasteMsg{Content: strings.Repeat("界", width)})
		if w, h := lipgloss.Size(m.render()); w != width || h != height {
			t.Fatalf("long search at width %d rendered %dx%d", width, w, h)
		}
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		if top := ansi.Strip(m.render()); m.mode != browseMode || m.pages[discoverPage].query != "" || !strings.Contains(top, "Search packages") {
			t.Fatalf("Escape should clear the query and return to the list: %q", top)
		}
	}
}

func TestReloadKey(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	m = next.(model)
	if cmd == nil || m.mode != browseMode || !m.pages[installedPage].loading || m.running {
		t.Fatal("Ctrl+R should reload without starting a package command")
	}
}

func TestFooterGroupsActionsAndNavigation(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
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
		m := newTestModel("/unused/brew")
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

func TestInstalledFilterUsesSearchPane(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {100, 30}} {
		m := newTestModel("/unused/brew")
		m.resize(size[0], size[1])
		m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
			{Name: "git", Kind: commands.Formula, Installed: true},
			{Name: "wget", Kind: commands.Formula, Installed: true},
		}})
		m = updateModel(m, tea.KeyPressMsg{Code: '/', Text: "/"})
		m = updateModel(m, tea.KeyPressMsg{Code: 'g', Text: "g"})
		screen := ansi.Strip(m.render())
		if !m.searchFocused() || m.inputKind != filterInput || !strings.Contains(screen, "/ g") || !strings.Contains(screen, "Details") {
			t.Fatalf("filter should remain in the search pane with Details visible:\n%s", screen)
		}
		if len(m.visible) != 2 {
			t.Fatalf("expected both packages to match g, got %d", len(m.visible))
		}
		m = updateModel(m, tea.KeyPressMsg{Code: 'i', Text: "i"})
		if len(m.visible) != 1 || m.visible[0].Name != "git" {
			t.Fatal("filter should update installed rows while typing")
		}
		m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		if len(m.visible) != 2 || m.pages[installedPage].filter != "" {
			t.Fatal("Escape should restore the previous filter")
		}
	}
}

func TestRefreshAfterCommandScopesInvalidation(t *testing.T) {
	setup := func() model {
		m := newTestModel("/unused/brew")
		for _, p := range []page{installedPage, outdatedPage, discoverPage, servicesPage, tapsPage} {
			m.pages[p] = pageState{loaded: true, request: uint64(p + 1), rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}}
		}
		m.discoverCache = []discoverResult{{query: "git", rows: []commands.Entry{{Name: "git", Kind: commands.Formula}}}}
		m.syncTable(false)
		return m
	}

	// Services commands only reload Services.
	m := setup()
	m.page = servicesPage
	m.refreshAfterCommand("services", "restart", "redis")
	if !m.pages[installedPage].loaded || !m.pages[outdatedPage].loaded || len(m.discoverCache) != 1 {
		t.Fatal("services command should not invalidate unrelated tabs or discoverCache")
	}
	if !m.pages[servicesPage].loading {
		t.Fatal("services command should reload servicesPage")
	}

	// Tap/untap invalidates Taps and Discover, not Installed.
	m = setup()
	m.page = tapsPage
	m.refreshAfterCommand("tap", "owner/tap")
	if !m.pages[installedPage].loaded || !m.pages[servicesPage].loaded {
		t.Fatal("tap command should not invalidate Installed or Services")
	}
	if !m.pages[tapsPage].loading || len(m.discoverCache) != 0 {
		t.Fatal("tap command should reload Taps and clear discoverCache")
	}

	// Pin/unpin reloads Installed without re-measuring disk sizes.
	m = setup()
	m.page = installedPage
	m.refreshAfterCommand("pin", "--formula", "git")
	if !m.pages[installedPage].loading || m.pages[outdatedPage].loaded || !m.pages[servicesPage].loaded || len(m.discoverCache) != 1 {
		t.Fatal("pin should only invalidate Installed and Outdated")
	}
	sizesBefore := m.sizesRequest
	m = updateModel(m, pageLoaded{page: installedPage, request: m.pages[installedPage].request, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true, Pinned: true}}})
	if m.sizesRequest != sizesBefore {
		t.Fatal("pin should not re-run disk size measurement")
	}

	// Update invalidates Outdated, Discover, Taps and discoverCache, not Installed.
	m = setup()
	m.page = outdatedPage
	m.refreshAfterCommand("update")
	if !m.pages[installedPage].loaded || !m.pages[servicesPage].loaded {
		t.Fatal("update should not invalidate Installed or Services")
	}
	if !m.pages[outdatedPage].loading || len(m.discoverCache) != 0 {
		t.Fatal("update should reload Outdated and clear discoverCache")
	}

	// Bundle dump and check do not modify Homebrew inventory.
	for _, sub := range []string{"dump", "check"} {
		m = setup()
		if cmd := m.refreshAfterCommand("bundle", sub, "--file=Brewfile"); cmd != nil {
			t.Fatalf("bundle %s should not trigger a reload", sub)
		}
		if !m.pages[installedPage].loaded || len(m.discoverCache) != 1 {
			t.Fatalf("bundle %s should leave loaded state intact", sub)
		}
	}
}

func TestLoadSizesReusesCachedBrewRoots(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.brewRoots = commands.BrewRoots{Cellar: "/tmp/cellar", Caskroom: "/tmp/caskroom"}
	m.brewRootsLoaded = true
	if cmd := m.loadSizes(); cmd == nil {
		t.Fatal("expected size measurement commands")
	}
	if !m.sizesLoading || !m.timesLoading {
		t.Fatal("loading flags should be set")
	}

	// When roots are not cached yet, brewRootsLoaded transitions into measurement and caches roots.
	m = newTestModel("/unused/brew")
	m.loadSizes()
	next, cmd := m.Update(brewRootsLoaded{request: m.sizesRequest, roots: commands.BrewRoots{Cellar: "/c", Caskroom: "/k"}})
	m = next.(model)
	if !m.brewRootsLoaded || m.brewRoots.Cellar != "/c" || m.brewRoots.Caskroom != "/k" || cmd == nil {
		t.Fatalf("brewRootsLoaded should cache roots and start measurements: %+v", m.brewRoots)
	}
}

func TestMetadataArrivalReordersOnlyWhenSortedByField(t *testing.T) {
	rows := []commands.Entry{
		{Name: "alpha", Kind: commands.Formula, Installed: true},
		{Name: "beta", Kind: commands.Formula, Installed: true},
	}
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: rows})

	// Under default name sort, arriving metadata updates displayed cells without changing row order.
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{"Formula/alpha": 10, "Formula/beta": 5000}})
	m = updateModel(m, installedTimesLoaded{request: m.sizesRequest, times: map[string]int64{"Formula/alpha": 100, "Formula/beta": 200}})
	m = updateModel(m, installCountsLoaded{counts: commands.InstallCounts{"Formula/alpha": 1, "Formula/beta": 900}})
	if m.visible[0].Name != "alpha" || m.visible[1].Name != "beta" {
		t.Fatalf("name sort order changed unexpectedly: %+v", m.visible)
	}
	if !strings.Contains(m.cell(sizeColumn, m.visible[1]), "MiB") || !strings.Contains(m.cell(installsColumn, m.visible[1]), "900") {
		t.Fatalf("cells should reflect newly arrived metadata: size=%q installs=%q", m.cell(sizeColumn, m.visible[1]), m.cell(installsColumn, m.visible[1]))
	}

	// Under size sort, newly arrived sizes reorder the list immediately.
	m.chooseSort(sortSize)
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{"Formula/alpha": 9000, "Formula/beta": 10}})
	if m.visible[0].Name != "alpha" {
		t.Fatalf("size sort did not reorder on installedSizesLoaded: %+v", m.visible)
	}

	// Under updated sort, newly arrived times reorder the list immediately.
	m.chooseSort(sortUpdated)
	m = updateModel(m, installedTimesLoaded{request: m.sizesRequest, times: map[string]int64{"Formula/alpha": 100, "Formula/beta": 500}})
	if m.visible[0].Name != "beta" {
		t.Fatalf("updated sort did not reorder on installedTimesLoaded: %+v", m.visible)
	}
}

func TestSyncTableFilterMatchesCaseInsensitiveAndMultiWord(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "git", Kind: commands.Formula, Version: "2.55", Description: "Distributed VCS", Installed: true},
		{Name: "übertool", Kind: commands.Cask, Version: "1.0", Description: "Café manager", Installed: true},
	}})

	for _, test := range []struct {
		filter string
		want   []string
	}{
		{"GIT", []string{"git"}},
		{"vcs", []string{"git"}},
		{"git formula", []string{"git"}},
		{"café", []string{"übertool"}},
		{"ÜBER", []string{"übertool"}},
		{"nomatch", nil},
	} {
		m.pages[installedPage].filter = test.filter
		m.syncTable(false)
		if len(m.visible) != len(test.want) {
			t.Errorf("filter %q matched %d rows, want %d", test.filter, len(m.visible), len(test.want))
			continue
		}
		for i, name := range test.want {
			if m.visible[i].Name != name {
				t.Errorf("filter %q row %d = %q, want %q", test.filter, i, m.visible[i].Name, name)
			}
		}
	}
}

func TestRenderCachesStayConsistentAcrossStateChanges(t *testing.T) {
	m := goldenModel(t, 120, 30)
	check := func(step string) {
		t.Helper()
		if got, want := strings.Join(m.cachedFooter(), "\n"), strings.Join(m.footer(), "\n"); got != want {
			t.Errorf("%s: cachedFooter drifted from footer", step)
		}
		if got, want := m.cachedEmptyLog(), m.emptyLog(); got != want {
			t.Errorf("%s: cachedEmptyLog drifted from emptyLog", step)
		}
		width := m.layout(len(m.footer())).right - 4
		gotTitle, gotBody, _ := m.renderedSummary(width)
		wantTitle, wantBody := m.summary(width)
		if gotTitle != wantTitle || gotBody != wantBody {
			t.Errorf("%s: renderedSummary drifted from summary", step)
		}
	}

	check("initial")
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown})
	check("after KeyDown")
	m = updateModel(m, tea.WindowSizeMsg{Width: 90, Height: 22})
	check("after resize")
	m = updateModel(m, tea.BackgroundColorMsg{})
	check("after theme change")
	m = updateModel(m, installedTimesLoaded{request: m.sizesRequest, times: map[string]int64{"Formula/git": 1_710_000_000, "Formula/ripgrep": 1_720_000_000}})
	check("after installedTimesLoaded")
	m = updateModel(m, tea.KeyPressMsg{Code: 'l', Text: "l"})
	check("after focusDetails")
}
