package gui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func press(m model, keys ...string) model {
	for _, key := range keys {
		switch key {
		case "enter":
			m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEnter})
		case "esc":
			m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		case "down":
			m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown})
		default:
			m = updateModel(m, tea.KeyPressMsg{Code: rune(key[0]), Text: key})
		}
	}
	return m
}

func names(m model) []string {
	var result []string
	for _, row := range m.visible {
		result = append(result, row.Name)
	}
	return result
}

// sortModel lists, in name order: alpha (formula), beta (cask), delta (formula), gamma (cask), zed (formula).
func sortModel(t *testing.T) model {
	t.Helper()
	m := newTestModel("/unused/brew")
	m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "alpha", Kind: commands.Formula, Installed: true},
		{Name: "beta", Kind: commands.Cask, Installed: true},
		{Name: "delta", Kind: commands.Formula, Installed: true},
		{Name: "gamma", Kind: commands.Cask, Installed: true},
		{Name: "zed", Kind: commands.Formula, Installed: true},
	}})
	// These tests exercise every option, so they start from the name order, not the real default.
	m.sorts[installedPage] = sortSpec{}
	m = updateModel(m, installCountsLoaded{counts: commands.InstallCounts{
		"Formula/alpha": 50, "Cask/beta": 900, "Formula/delta": 10, "Cask/gamma": 300,
	}})
	return updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{
		"Formula/alpha": 100, "Cask/beta": 5000, "Formula/delta": 20, "Cask/gamma": 700,
	}})
}

func TestSortOptionsOrderThePackageList(t *testing.T) {
	for _, test := range []struct {
		name string
		keys []string
		want []string
	}{
		{"default is by name", nil, []string{"alpha", "beta", "delta", "gamma", "zed"}},
		{"name reversed by choosing it again", []string{"S", "1"}, []string{"zed", "gamma", "delta", "beta", "alpha"}},
		{"formulae first", []string{"S", "2"}, []string{"alpha", "delta", "zed", "beta", "gamma"}},
		{"casks first", []string{"S", "3"}, []string{"beta", "gamma", "alpha", "delta", "zed"}},
		{"most installs first", []string{"S", "4"}, []string{"beta", "gamma", "alpha", "delta", "zed"}},
		{"fewest installs first", []string{"S", "4", "S", "4"}, []string{"zed", "delta", "alpha", "gamma", "beta"}},
		{"largest first, unknown last", []string{"S", "5"}, []string{"beta", "gamma", "alpha", "delta", "zed"}},
		{"smallest first, unknown still last", []string{"S", "5", "S", "5"}, []string{"delta", "alpha", "gamma", "beta", "zed"}},
		{"keyboard cursor and Enter", []string{"S", "j", "j", "j", "enter"}, []string{"beta", "gamma", "alpha", "delta", "zed"}},
	} {
		m := press(sortModel(t), test.keys...)
		if got := names(m); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
		if m.mode != browseMode && len(test.keys) > 0 {
			t.Errorf("%s: choosing an option should close the popup", test.name)
		}
	}
}

func TestSortJumpsToTheTop(t *testing.T) {
	m := sortModel(t)
	m = press(m, "j", "j") // delta
	m = press(m, "S", "4")
	if row, _ := m.selected(); row.Name != "beta" || m.table.Cursor() != 0 || m.listOffset != 0 {
		t.Fatalf("sorting should select the first row, got %q at %d (offset %d)", row.Name, m.table.Cursor(), m.listOffset)
	}
	// Reversing, and a list scrolled far down, jump too.
	var rows []commands.Entry
	for i := range 60 {
		rows = append(rows, commands.Entry{Name: fmt.Sprintf("package-%02d", i), Kind: commands.Formula, Installed: true})
	}
	m = updateModel(m, pageLoaded{page: installedPage, request: m.pages[installedPage].request, rows: rows})
	for range 50 {
		m = press(m, "down")
	}
	if m.listOffset == 0 {
		t.Fatal("the list should be scrolled before sorting")
	}
	m = press(m, "S", "4", "S", "4")
	if row, _ := m.selected(); m.table.Cursor() != 0 || m.listOffset != 0 || row.Name != "package-00" {
		t.Fatalf("reversing should also jump to the top, got %q at %d (offset %d)", row.Name, m.table.Cursor(), m.listOffset)
	}
}

func TestLateSortDataKeepsTheSelection(t *testing.T) {
	m := sortModel(t)
	m = press(m, "S", "5", "j", "j") // sorted by size; the cursor moves to alpha
	row, _ := m.selected()
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{"Formula/alpha": 1, "Cask/beta": 5000}})
	if after, _ := m.selected(); after.Name != row.Name {
		t.Fatalf("data arriving later moved the selection from %q to %q", row.Name, after.Name)
	}
}

func TestSortPopupOpensOnlyOnPackageLists(t *testing.T) {
	m := sortModel(t)
	for _, p := range []page{servicesPage, tapsPage, maintenancePage} {
		m.switchPage(p)
		if m = press(m, "S"); m.mode != browseMode {
			t.Errorf("S should do nothing on %s", pageNames[p])
		}
	}
	for _, p := range []page{installedPage, outdatedPage, discoverPage} {
		m.switchPage(p)
		if m = press(m, "S"); m.mode != sortingMode {
			t.Fatalf("S should open the sort popup on %s", pageNames[p])
		}
		m = press(m, "esc")
	}
}

func TestSortPopupClosesWithoutChangingTheOrder(t *testing.T) {
	for _, key := range []string{"esc", "q", "S"} {
		m := press(sortModel(t), "S", "j", "j")
		before := names(m)
		m = press(m, key)
		if m.mode != browseMode || m.sorts[installedPage] != (sortSpec{}) || !slices.Equal(names(m), before) {
			t.Errorf("%q should close the popup and keep the order", key)
		}
	}
}

func TestDefaultSorts(t *testing.T) {
	m := newTestModel("/unused/brew")
	for page, want := range map[page]sortKey{
		installedPage: sortUpdated, outdatedPage: sortUpdated, discoverPage: sortInstalls,
		servicesPage: sortName, tapsPage: sortName, maintenancePage: sortName,
	} {
		if got := m.sorts[page].key; got != want || m.sorts[page].reverse {
			t.Errorf("%s defaults to sort %d, want %d", pageNames[page], got, want)
		}
	}
}

func TestInstalledListShowsTheMostRecentlyUpdatedFirstByDefault(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "alpha", Kind: commands.Formula, Installed: true},
		{Name: "beta", Kind: commands.Cask, Installed: true},
		{Name: "delta", Kind: commands.Formula, Installed: true},
		{Name: "gamma", Kind: commands.Cask, Installed: true},
	}})
	if got := names(m); !slices.Equal(got, []string{"alpha", "beta", "delta", "gamma"}) {
		t.Fatalf("before the dates load the rows stay in name order, got %v", got)
	}
	m = updateModel(m, installedTimesLoaded{request: m.sizesRequest, times: map[string]int64{
		"Formula/alpha": 100, "Cask/beta": 400, "Formula/delta": 300,
	}})
	if got := names(m); !slices.Equal(got, []string{"beta", "delta", "alpha", "gamma"}) {
		t.Fatalf("newest first with undated packages last, got %v", got)
	}
	if row, _ := m.selected(); row.Name != "beta" || m.table.Cursor() != 0 {
		t.Fatalf("an untouched list should open on its newest row, selected %q at %d", row.Name, m.table.Cursor())
	}
}

func TestLateDatesKeepTheSelectionOfAListYouMoved(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "alpha", Kind: commands.Formula, Installed: true},
		{Name: "beta", Kind: commands.Cask, Installed: true},
		{Name: "delta", Kind: commands.Formula, Installed: true},
	}})
	m = press(m, "j")
	m = updateModel(m, installedTimesLoaded{request: m.sizesRequest, times: map[string]int64{"Formula/alpha": 100, "Cask/beta": 200, "Formula/delta": 300}})
	if row, _ := m.selected(); row.Name != "beta" {
		t.Fatalf("the selected package should not change under the cursor, got %q", row.Name)
	}
}

func TestSortIsPerPageAndDiscoverRanksByInstallsByDefault(t *testing.T) {
	m := sortModel(t)
	m = press(m, "S", "5")
	if m.sorts[installedPage].key != sortSize || m.sorts[discoverPage].key != sortInstalls {
		t.Fatalf("sorting Installed changed another page: %+v", m.sorts)
	}
}

func TestSortFollowsLateInstallCountsAndSizes(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "alpha", Kind: commands.Formula, Installed: true},
		{Name: "beta", Kind: commands.Formula, Installed: true},
	}})
	m = press(m, "S", "5")
	if got := names(m); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("unmeasured packages keep their order: %v", got)
	}
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{"Formula/beta": 10}})
	if got := names(m); !slices.Equal(got, []string{"beta", "alpha"}) {
		t.Fatalf("measured sizes should reorder the list: %v", got)
	}
	m = press(m, "S", "4")
	m = updateModel(m, installCountsLoaded{counts: commands.InstallCounts{"Formula/alpha": 5}})
	if got := names(m); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("loaded counts should reorder the list: %v", got)
	}
}

func TestSortPopupLayoutAndBackground(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {70, 18}, {80, 24}, {132, 35}} {
		m := sortModel(t)
		m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		background := strings.Split(ansi.Strip(m.render()), "\n")
		m = press(m, "S")
		screen := m.render()
		if w, h := lipgloss.Size(screen); w != size[0] || h != size[1] {
			t.Fatalf("sort popup at %dx%d rendered %dx%d", size[0], size[1], w, h)
		}
		width, height := m.sortPopupSize()
		x, y := (size[0]-width)/2, (size[1]-height)/2
		lines := strings.Split(ansi.Strip(screen), "\n")
		if ansi.Cut(lines[y], x, x+1) != "╭" || ansi.Cut(lines[y+height-1], x+width-1, x+width) != "╯" {
			t.Fatalf("sort popup is not centered at %dx%d:\n%s", size[0], size[1], screen)
		}
		body := strings.Join(lines[y:y+height], "\n")
		for _, want := range []string{"Sort installed", "1 ● Name, A–Z", "Formulae first", "Casks first", "Installs, most first", "Size, largest first", "Esc/q/S close"} {
			if !strings.Contains(body, want) {
				t.Errorf("sort popup at %dx%d is missing %q:\n%s", size[0], size[1], want, body)
			}
		}
		for i, line := range lines {
			if i < y || i >= y+height {
				if strings.TrimRight(line, " ") != strings.TrimRight(background[i], " ") {
					t.Fatalf("sort popup changed background row %d at %dx%d", i, size[0], size[1])
				}
			}
		}
	}
}

func TestSortPopupMarksTheActiveOptionAndDirection(t *testing.T) {
	m := press(sortModel(t), "S", "5", "S", "5", "S")
	screen := ansi.Strip(m.render())
	if !strings.Contains(screen, "5 ● Size, smallest first") || strings.Contains(screen, "1 ● ") {
		t.Fatalf("the active option and its direction should show:\n%s", screen)
	}
	if m.sortCursor != int(sortSize) {
		t.Fatalf("the cursor should start on the active option, got %d", m.sortCursor)
	}
}

func TestSortPopupClicks(t *testing.T) {
	m := press(sortModel(t), "S")
	width, height := m.sortPopupSize()
	x, y := (m.width-width)/2, (m.height-height)/2
	inside := updateModel(m, tea.MouseClickMsg{X: x + 3, Y: y + 1 + int(sortInstalls), Button: tea.MouseLeft})
	if inside.mode != browseMode || inside.sorts[installedPage].key != sortInstalls {
		t.Fatal("clicking an option should apply it")
	}
	outside := updateModel(m, tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if outside.mode != browseMode || outside.sorts[installedPage] != (sortSpec{}) {
		t.Fatal("clicking outside should close the popup unchanged")
	}
	hint := updateModel(m, tea.MouseClickMsg{X: x + 3, Y: y + height - 2, Button: tea.MouseLeft})
	if hint.mode != sortingMode {
		t.Fatal("clicking the hint line should leave the popup open")
	}
	wheeled := updateModel(m, tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	if wheeled.mode != sortingMode || wheeled.listOffset != m.listOffset {
		t.Fatal("the wheel should not scroll the list behind the popup")
	}
}

func TestSortKeyIsInTheFooterAndHelp(t *testing.T) {
	m := sortModel(t)
	if footer := strings.Join(m.footer(), "\n"); !strings.Contains(ansi.Strip(footer), "S sort") {
		t.Fatalf("package lists should advertise S in the footer: %q", footer)
	}
	m.switchPage(servicesPage)
	if footer := strings.Join(m.footer(), "\n"); strings.Contains(ansi.Strip(footer), "S sort") {
		t.Fatal("services cannot be sorted")
	}
	if !strings.Contains(sortModel(t).keyboardHelp(), "Sort packages") {
		t.Fatal("help should list the sort key")
	}
	for _, size := range [][2]int{{44, 14}, {80, 24}} {
		m := updateModel(sortModel(t), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if w, h := lipgloss.Size(m.render()); w != size[0] || h != size[1] {
			t.Errorf("browse view at %dx%d rendered %dx%d", size[0], size[1], w, h)
		}
	}
}

func TestSortByUpdateDate(t *testing.T) {
	m := sortModel(t)
	m = updateModel(m, installedTimesLoaded{request: m.sizesRequest, times: map[string]int64{
		"Formula/alpha": 300, "Cask/beta": 100, "Formula/delta": 500, "Cask/gamma": 200,
	}})
	for _, test := range []struct {
		name string
		keys []string
		want []string
	}{
		{"newest first, unknown last", []string{"S", "6"}, []string{"delta", "alpha", "gamma", "beta", "zed"}},
		{"oldest first, unknown still last", []string{"S", "6", "S", "6"}, []string{"beta", "gamma", "alpha", "delta", "zed"}},
	} {
		if got := names(press(m, test.keys...)); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
	}
	m.visible[0].Description = ""
	if _, details := m.summary(60); !strings.Contains(squash(details), "Updated 1970-01-01") {
		t.Errorf("Details should show the update date:\n%s", details)
	}
}
