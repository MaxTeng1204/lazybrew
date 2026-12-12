package gui

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

var update = flag.Bool("update", false, "rewrite the golden screens in testdata")

// goldenModel is a small, fixed inventory with every column filled in.
func goldenModel(t *testing.T, width, height int) model {
	t.Helper()
	// Dates are shown in local time; pin it so the screens do not depend on the machine.
	previous := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = previous })

	m := newTestModel("/unused/brew")
	m.fact = factBiggest // The real one is random per session.
	m = updateModel(m, tea.WindowSizeMsg{Width: width, Height: height})
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "git", Kind: commands.Formula, Version: "2.54", Latest: "2.55", Installed: true, Pinned: true,
			Description: "Distributed revision control system",
			Details:     &commands.PackageDetails{License: "GPL-2.0-only", Homepage: "https://git-scm.com", Tap: "homebrew/core", Dependencies: []string{"pcre2"}, InstallReason: "Installed by request"}},
		{Name: "ripgrep", Kind: commands.Formula, Version: "14.1.1", Latest: "14.1.1", Installed: true,
			Description: "Search tool like grep and The Silver Searcher",
			Details:     &commands.PackageDetails{License: "Unlicense", Tap: "homebrew/core", InstallReason: "Installed as a dependency"}},
		{Name: "rectangle", Kind: commands.Cask, Version: "0.80", Latest: "0.81", Installed: true,
			Description: "Move and resize windows using keyboard shortcuts"},
	}})
	m = updateModel(m, installCountsLoaded{counts: commands.InstallCounts{
		"Formula/git": 1_234_567, "Formula/ripgrep": 98_765, "Cask/rectangle": 12_345,
	}})
	m = updateModel(m, installedTimesLoaded{request: m.sizesRequest, times: map[string]int64{
		"Formula/git": 1_700_000_000, "Formula/ripgrep": 1_690_000_000,
	}})
	return updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: map[string]uint64{
		"Formula/git": 51_200, "Formula/ripgrep": 6_144, "Cask/rectangle": 12_288,
	}})
}

func TestGoldenScreens(t *testing.T) {
	for _, test := range []struct {
		name          string
		width, height int
		setup         func(model) model
	}{
		{"installed-120x30", 120, 30, func(m model) model { return m }},
		{"installed-76x20", 76, 20, func(m model) model { return m }},
		{"installed-minimum-44x14", minTerminalWidth, minTerminalHeight, func(m model) model { return m }},
		{"details-focused-100x24", 100, 24, func(m model) model { return press(m, "l") }},
		{"sort-popup-100x24", 100, 24, func(m model) model { return press(m, "S") }},
		{"theme-popup-100x24", 100, 24, func(m model) model { return press(m, "T") }},
		{"help-100x30", 100, 30, func(m model) model { return press(m, "?") }},
		{"outdated-100x24", 100, 24, func(m model) model {
			m = m.withPage(t, outdatedPage)
			return updateModel(m, pageLoaded{page: outdatedPage, request: m.pages[outdatedPage].request, rows: []commands.Entry{
				{Name: "git", Kind: commands.Formula, Version: "2.54", Latest: "2.55", Installed: true, Pinned: true},
			}})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			screen := ansi.Strip(test.setup(goldenModel(t, test.width, test.height)).render())
			lines := strings.Split(screen, "\n")
			for i, line := range lines {
				lines[i] = strings.TrimRight(line, " ")
			}
			got := strings.Join(lines, "\n") + "\n"
			path := filepath.Join("testdata", test.name+".golden")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v; run go test ./pkg/gui -run TestGoldenScreens -update to create it", err)
			}
			if got != string(want) {
				t.Errorf("screen changed; if that is intended run go test ./pkg/gui -run TestGoldenScreens -update and review the diff\n--- want\n%s\n--- got\n%s", want, got)
			}
		})
	}
}

// withPage switches tabs for a test without running the commands the switch schedules.
func (m model) withPage(t *testing.T, p page) model {
	t.Helper()
	m.switchPage(p)
	return m
}
