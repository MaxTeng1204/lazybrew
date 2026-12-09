package gui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

// newTestModel skips the startup screen for tests of the main UI.
func newTestModel(brew string) model {
	m := NewModel(brew)
	m.boot.active = false
	m.countsLoaded = true // Analytics are done and empty, so an empty Discover search lists the catalog.
	return m
}

func bootLine(t *testing.T, m model, name string) string {
	t.Helper()
	for line := range strings.Lines(ansi.Strip(m.render())) {
		if strings.Contains(line, name) {
			return line
		}
	}
	t.Fatalf("startup screen is missing %q:\n%s", name, ansi.Strip(m.render()))
	return ""
}

func TestStartupScreenShowsStepProgress(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: minTerminalWidth, Height: minTerminalHeight}, {Width: 80, Height: 16}, {Width: 120, Height: 40}} {
		m := updateModel(NewModel("/unused/brew"), size)
		if !m.boot.active {
			t.Fatal("startup screen is not shown at boot")
		}
		if got := len(strings.Split(m.render(), "\n")); got > size.Height {
			t.Errorf("%dx%d startup screen has %d rows", size.Width, size.Height, got)
		}
		for line := range strings.Lines(ansi.Strip(m.render())) {
			if w := ansi.StringWidth(strings.TrimRight(line, "\n")); w > size.Width {
				t.Errorf("%dx%d startup row is %d columns wide", size.Width, size.Height, w)
			}
		}
		if line := bootLine(t, m, "Locate Homebrew"); !strings.Contains(line, "Completed") {
			t.Errorf("Homebrew step = %q", line)
		}
		for _, name := range bootStepNames[bootTheme:] {
			if line := bootLine(t, m, name); !strings.HasSuffix(strings.TrimSpace(line), "...") {
				t.Errorf("%s step = %q", name, line)
			}
		}
		bootLine(t, m, "Loading...")
		if size.Width >= ansi.StringWidth(bootArt[0])+2 {
			bootLine(t, m, "/_____/_/  |_/____//_/_____/_/ |_/_____/  |__/|__/")
		} else {
			bootLine(t, m, "LAZYBREW")
		}

		m = updateModel(m, tea.BackgroundColorMsg{})
		if !m.boot.active {
			t.Fatal("startup screen dismissed before installed packages finished")
		}
		if line := bootLine(t, m, "Detect terminal colors"); !strings.Contains(line, "[2/3]") || !strings.Contains(line, "Completed") {
			t.Errorf("theme step = %q", line)
		}

		// Analytics load in the background without blocking startup, and the startup screen dismisses immediately once installed finishes.
		m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
		if m.boot.active || !strings.Contains(m.render(), "git") {
			t.Fatalf("startup screen was not replaced immediately by the main view:\n%s", ansi.Strip(m.render()))
		}
	}
}

func TestStartupScreenMarksFailuresAndThemeTimeout(t *testing.T) {
	m := NewModel("/unused/brew")
	m = updateModel(m, bootThemeExpired{})
	if line := bootLine(t, m, "Detect terminal colors"); !strings.Contains(line, "Completed") {
		t.Errorf("theme step = %q", line)
	}
	m = NewModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, err: errors.New("brew failed")})
	if line := bootLine(t, m, "Read installed packages"); !strings.Contains(line, "Failed") {
		t.Errorf("installed step = %q", line)
	}
	m = updateModel(m, bootThemeExpired{})
	if m.boot.active {
		t.Fatal("startup screen should close once all required steps finish, even on failure")
	}
	// A stale installed read must not complete the step.
	m = NewModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, request: 99})
	if m.boot.steps[bootInstalled] != bootLoading {
		t.Error("stale installed read completed the startup step")
	}
}

func TestStartupSpinnerStopsAfterStartup(t *testing.T) {
	m := NewModel("/unused/brew")
	tick := m.boot.spinner.Tick()
	if _, cmd := m.Update(tick); cmd == nil {
		t.Fatal("spinner does not animate on the startup screen")
	}
	m.boot.active = false
	if _, cmd := m.Update(tick); cmd != nil {
		t.Fatal("spinner keeps ticking after the startup screen closes")
	}
}

func TestStartupScreenKeys(t *testing.T) {
	m := NewModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
	m = updateModel(m, tea.KeyPressMsg{Code: 'i', Text: "i"})
	if !m.boot.active || m.mode != browseMode {
		t.Fatal("startup screen passed a key to the main view")
	}
	m = updateModel(m, tea.MouseClickMsg{Button: tea.MouseLeft, X: 2, Y: 2})
	if m.mode != browseMode {
		t.Fatal("startup screen passed a click to the main view")
	}
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"}); cmd == nil {
		t.Error("q does not quit from the startup screen")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.boot.active {
		t.Fatal("Esc did not skip the startup screen")
	}
	// Completing remaining steps after skipping keeps the main view active.
	m = updateModel(m, tea.BackgroundColorMsg{})
	if m.boot.active {
		t.Fatal("startup screen returned")
	}
}
