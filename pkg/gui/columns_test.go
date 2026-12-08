package gui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func installedModel(t *testing.T, width, height int) model {
	t.Helper()
	m := newTestModel("/unused/brew")
	m = updateModel(m, tea.WindowSizeMsg{Width: width, Height: height})
	return updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "git", Kind: commands.Formula, Version: "2.54", Installed: true},
		{Name: "acme/tools/editor", Kind: commands.Cask, Version: "1.0", Installed: true, Pinned: true},
	}})
}

func TestListTakesTwoThirdsOfAWideScreen(t *testing.T) {
	for _, width := range []int{76, 90, 120, 200} {
		m := installedModel(t, width, 30)
		if l := m.layout(len(m.footer())); l.left != width*2/3 || l.left+l.right != width {
			t.Errorf("width %d: list %d and details %d should split 2/3 and 1/3", width, l.left, l.right)
		}
	}
	// A short narrow terminal keeps the old split so Details stays readable.
	m := installedModel(t, minTerminalWidth, minTerminalHeight)
	if l := m.layout(len(m.footer())); l.wide && l.right < 22 {
		t.Errorf("details pane shrank to %d columns at the minimum size", l.right)
	}
}

func TestPackageListShowsIconVersionInstallsAndSize(t *testing.T) {
	m := installedModel(t, 120, 30)
	m.installCounts = commands.InstallCounts{"Formula/git": 1_234_567}
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{"Formula/git": 2048}})
	screen := ansi.Strip(m.render())
	for _, want := range []string{"Package", "Version", "Installs", "Size", "\uf487 git", "2.54", "1.2M", "2.0 MiB", "\uf108 acme/tools/editor", "• 1.0"} {
		if !strings.Contains(screen, want) {
			t.Errorf("list is missing %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "Type") {
		t.Error("the Type column should be gone")
	}
	if !strings.Contains(screen, "N/A") {
		t.Error("a package whose size could not be read should say N/A")
	}
}

func TestSizeColumnStates(t *testing.T) {
	m := installedModel(t, 120, 30)
	git, editor := m.visible[0], m.visible[1]
	if got := m.cell(sizeColumn, git); got != " …" {
		t.Fatalf("a package still being measured should show a placeholder, got %q", got)
	}
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{"Formula/git": 512}})
	if got := m.cell(sizeColumn, git); got != " 512 KiB" {
		t.Errorf("measured size = %q", got)
	}
	if got := m.cell(sizeColumn, editor); got != " N/A" {
		t.Errorf("a package missing from the measurement = %q, want N/A", got)
	}
	if got := m.cell(sizeColumn, commands.Entry{Name: "wget", Kind: commands.Formula}); got != " N/A" {
		t.Errorf("a package that is not installed = %q, want N/A", got)
	}
	tapped := commands.Entry{Name: "acme/tools/wget", Kind: commands.Formula, Installed: true}
	m.sizes["Formula/wget"] = 1024
	if got := m.cell(sizeColumn, tapped); got != " 1.0 MiB" {
		t.Errorf("a tap formula should be found by its directory name, got %q", got)
	}
	stale := m.sizesRequest
	m.loadSizes()
	m = updateModel(m, installedSizesLoaded{request: stale, sizes: map[string]uint64{"Formula/git": 1}})
	if !m.sizesLoading || m.sizes["Formula/git"] == 1 {
		t.Error("a replaced measurement must not overwrite newer state")
	}
}

func TestUnitsLineUpWhateverTheDigits(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, tea.WindowSizeMsg{Width: 160, Height: 30})
	rows := []commands.Entry{
		{Name: "a", Kind: commands.Formula, Installed: true},
		{Name: "b", Kind: commands.Formula, Installed: true},
		{Name: "c", Kind: commands.Formula, Installed: true},
		{Name: "d", Kind: commands.Formula, Installed: true},
		{Name: "e", Kind: commands.Formula, Installed: true},
	}
	m = updateModel(m, pageLoaded{page: installedPage, rows: rows})
	m.installCounts = commands.InstallCounts{"Formula/a": 7, "Formula/b": 999, "Formula/c": 1234, "Formula/d": 45678, "Formula/e": 12_345_678}
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{
		"Formula/a": 8, "Formula/b": 812, "Formula/c": 12_345, "Formula/d": 1_500_000, "Formula/e": 123_456,
	}})
	columns := m.listColumns()
	for j, column := range columns {
		if column.kind != installsColumn && column.kind != sizeColumn {
			continue
		}
		header := m.table.Columns()[j].Title
		if ansi.StringWidth(header) != column.width || !strings.HasSuffix(header, strings.TrimSpace(header)) {
			t.Errorf("header %q should fill its %d-wide column", header, column.width)
		}
		for _, row := range m.tableRows(m.visible) {
			cell := row[j]
			if ansi.StringWidth(cell) != column.width {
				t.Errorf("%q is not as wide as its column (%d)", cell, column.width)
			}
			if column.kind == sizeColumn && !strings.HasSuffix(cell, "iB") {
				t.Errorf("size %q should end in its unit so units line up", cell)
			}
			if column.kind == installsColumn {
				if last := cell[len(cell)-1]; !strings.ContainsRune("kM ", rune(last)) {
					t.Errorf("installs %q should end in a unit or the empty unit slot", cell)
				}
			}
		}
	}
	// On screen, every size unit ends in the same terminal column.
	ends := map[int]bool{}
	for line := range strings.Lines(ansi.Strip(m.render())) {
		if strings.Contains(line, "\uf487") {
			end := strings.Index(line, "iB") + 2
			ends[ansi.StringWidth(line[:end])] = true
		}
	}
	if len(ends) != 1 {
		t.Errorf("size units should end in one column, got columns %v", ends)
	}
}

func TestNarrowListDropsColumnsBeforeTheName(t *testing.T) {
	for _, width := range []int{44, 60, 80, 100, 160} {
		m := installedModel(t, width, 30)
		columns := m.listColumns()
		total := 0
		for _, column := range columns {
			total += column.width
		}
		if columns[0].kind != nameColumn || total != m.table.Width() || (len(columns) > 1 && columns[0].width < minNameWidth) {
			t.Errorf("width %d: columns %+v do not fit list width %d", width, columns, m.table.Width())
		}
		for _, row := range m.tableRows(m.visible) {
			if len(row) != len(columns) {
				t.Errorf("width %d: row has %d cells for %d columns", width, len(row), len(columns))
			}
		}
	}
	if got := len(installedModel(t, 160, 30).listColumns()); got != 5 {
		t.Errorf("a wide list should show every column, got %d", got)
	}
}

func TestResizeRebuildsRowsForTheNewColumns(t *testing.T) {
	m := installedModel(t, 160, 30)
	m = updateModel(m, tea.WindowSizeMsg{Width: 60, Height: 30})
	for _, row := range m.tableRows(m.visible) {
		if len(row) != len(m.listColumns()) {
			t.Fatalf("a resize left %d cells for %d columns", len(row), len(m.listColumns()))
		}
	}
}

func TestDetailsDoNotRepeatListColumns(t *testing.T) {
	m := installedModel(t, 120, 30)
	m.installCounts = commands.InstallCounts{"Formula/git": 5000}
	m.sizes = map[string]uint64{"Formula/git": 2048}
	_, details := m.summary(60)
	for _, repeated := range []string{"installs (30 days)", "Installed size", "5.0k"} {
		if strings.Contains(details, repeated) {
			t.Errorf("Details repeats the list: %q in\n%s", repeated, details)
		}
	}
}

func TestOtherPagesKeepIconsWithoutTheExtraColumns(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	m.switchPage(servicesPage)
	m = updateModel(m, pageLoaded{page: servicesPage, request: m.pages[servicesPage].request, rows: []commands.Entry{{Name: "redis", Kind: "Service", Status: "started"}}})
	screen := ansi.Strip(m.render())
	if !strings.Contains(screen, "\uf013 redis") || !strings.Contains(screen, "started") || strings.Contains(screen, "Version") {
		t.Errorf("services list is wrong:\n%s", screen)
	}
}

// squash collapses runs of whitespace so tests do not depend on label padding.
func squash(s string) string { return strings.Join(strings.Fields(ansi.Strip(s)), " ") }

func TestDetailsShowDescriptionFirstAndAlignFields(t *testing.T) {
	m := installedModel(t, 120, 30)
	m.visible[m.table.Cursor()].Description = "Distributed VCS"
	_, details := m.summary(60)
	lines := strings.Split(ansi.Strip(details), "\n")
	if len(lines) < 4 || lines[0] != "git" || lines[1] != "Distributed VCS" || lines[2] != "" {
		t.Fatalf("name, description and a blank line should come first:\n%s", details)
	}
	var starts []int
	for _, line := range lines[3:] {
		if label, value, ok := strings.Cut(line, "  "); ok && label != "" && !strings.HasPrefix(label, "D") {
			starts = append(starts, len(label)+len(value)-len(strings.TrimLeft(value, " ")))
		}
	}
	for _, s := range starts {
		if s != starts[0] {
			t.Fatalf("field values should start in one column:\n%s", details)
		}
	}
}

func TestCommandLogShowsInventoryBeforeAnyCommand(t *testing.T) {
	m := installedModel(t, 120, 30)
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{"Formula/git": 2048, "Cask/editor": 1 << 20}})
	got := m.inventorySummary()
	if want := "1 Formula installed taking 2.0 MiB\n1 Cask installed taking 1.0 GiB"; got != want {
		t.Fatalf("inventory summary = %q, want %q", got, want)
	}
	m.pages[installedPage].rows[0].Details = &commands.PackageDetails{InstallReason: "Installed as a dependency"}
	if got := m.inventorySummary(); !strings.HasPrefix(got, "1 Formula (incl. 1 deps) installed") {
		t.Errorf("dependencies should be counted: %q", got)
	}
	if got := newTestModel("/unused/brew").inventorySummary(); got != "No commands run yet." {
		t.Errorf("before the inventory loads the log should say so, got %q", got)
	}
}

func TestUpdatedColumnSitsBetweenPackageAndVersionOnInstalledAndOutdated(t *testing.T) {
	m := installedModel(t, 140, 30)
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, times: map[string]int64{"Formula/git": 1_700_000_000}})
	var kinds []columnKind
	for _, column := range m.listColumns() {
		kinds = append(kinds, column.kind)
	}
	if want := []columnKind{nameColumn, updatedColumn, versionColumn, installsColumn, sizeColumn}; !slices.Equal(kinds, want) {
		t.Fatalf("installed columns = %v, want %v", kinds, want)
	}
	screen := ansi.Strip(m.render())
	if !strings.Contains(screen, "Updated") || !strings.Contains(screen, time.Unix(1_700_000_000, 0).Format("2006-01-02")) {
		t.Errorf("the date should be listed:\n%s", screen)
	}
	if strings.Index(screen, "Updated") > strings.Index(screen, "Version") {
		t.Error("Updated should come before Version")
	}
	if !strings.Contains(screen, "N/A") {
		t.Error("a package without a receipt should say N/A")
	}

	m.page = outdatedPage
	if !slices.ContainsFunc(m.listColumns(), func(c listColumn) bool { return c.kind == updatedColumn }) {
		t.Error("Outdated should show the Updated column")
	}
	m.page = discoverPage
	if slices.ContainsFunc(m.listColumns(), func(c listColumn) bool { return c.kind == updatedColumn }) {
		t.Error("Discover lists packages that are not installed, so it has no Updated column")
	}
}
