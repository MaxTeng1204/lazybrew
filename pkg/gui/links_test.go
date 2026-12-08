package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

// runCmd runs a command and feeds its message back, like the Bubble Tea runtime.
func runCmd(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command")
	}
	return updateModel(m, cmd())
}

func linkModel(t *testing.T, brew string) (model, string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "opened")
	m := newTestModel(brew)
	m.opener = fakeBrew(t, fmt.Sprintf(`printf '%%s\n' "$@" >> '%s'`, log))
	m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "git", Kind: commands.Formula, Installed: true, Details: &commands.PackageDetails{Homepage: "https://git-scm.com"}},
		{Name: "acme/tools/editor", Kind: commands.Cask, Installed: true},
	}})
	return m, log
}

func opened(t *testing.T, log string) string {
	t.Helper()
	got, _ := os.ReadFile(log)
	return string(got)
}

func TestHOpensTheHomepage(t *testing.T) {
	m, log := linkModel(t, "/unused/brew")
	m = runCmd(t, m, m.openHomepage())
	if got := opened(t, log); got != "--\nhttps://git-scm.com\n" {
		t.Fatalf("opened %q", got)
	}
	if !strings.Contains(m.notice, "Opened https://git-scm.com") {
		t.Errorf("notice = %q", m.notice)
	}
}

func TestHReadsTheHomepageWhenTheListHasNotLoadedIt(t *testing.T) {
	brew := fakeBrew(t, `echo '{"formulae":[],"casks":[{"token":"editor","homepage":"https://editor.example.org","version":"1"}]}'`)
	m, log := linkModel(t, brew)
	m.table.SetCursor(1)
	m = runCmd(t, m, m.openHomepage())
	if got := opened(t, log); got != "--\nhttps://editor.example.org\n" {
		t.Fatalf("opened %q, notice %q", got, m.notice)
	}
}

func TestHSaysWhenThereIsNoHomepageAndRefusesUnsafeOnes(t *testing.T) {
	brew := fakeBrew(t, `echo '{"formulae":[],"casks":[]}'`)
	m, log := linkModel(t, brew)
	m.table.SetCursor(1)
	m = runCmd(t, m, m.openHomepage())
	if !strings.Contains(m.notice, "no homepage") || opened(t, log) != "" {
		t.Fatalf("notice = %q, opened %q", m.notice, opened(t, log))
	}

	m.visible[0].Details.Homepage = "javascript:alert(1)"
	m.table.SetCursor(0)
	m = runCmd(t, m, m.openHomepage())
	if !strings.Contains(m.notice, "Could not open") || opened(t, log) != "" {
		t.Fatalf("an unsafe homepage must not be opened: notice %q, opened %q", m.notice, opened(t, log))
	}
}

func TestBOpensTheFormulaPage(t *testing.T) {
	m, log := linkModel(t, "/unused/brew")
	m = runCmd(t, m, m.openFormulaPage())
	if got := opened(t, log); got != "--\nhttps://formulae.brew.sh/formula/git\n" {
		t.Fatalf("opened %q", got)
	}
	m.table.SetCursor(1)
	m = runCmd(t, m, m.openFormulaPage())
	if !strings.HasSuffix(opened(t, log), "https://github.com/acme/homebrew-tools\n") {
		t.Fatalf("a tap package should open its tap repository, opened %q", opened(t, log))
	}
}

func TestHAndBNeedAPackage(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.switchPage(tapsPage)
	m = updateModel(m, pageLoaded{page: tapsPage, request: m.pages[tapsPage].request, rows: []commands.Entry{{Name: "acme/tools", Kind: "Tap"}}})
	for _, key := range []string{"H", "B"} {
		m.notice = ""
		if cmd := m.browseKey(tea.KeyPressMsg{Code: rune(key[0]), Text: key}); cmd != nil || !strings.Contains(m.notice, "Select a formula or cask") {
			t.Errorf("%s on a tap should only explain itself, notice %q", key, m.notice)
		}
	}
}

func TestHAndBAreInTheHelp(t *testing.T) {
	help := newTestModel("/unused/brew").keyboardHelp()
	for _, want := range []string{"homepage", "formulae.brew.sh"} {
		if !strings.Contains(help, want) {
			t.Errorf("help is missing %q", want)
		}
	}
}
