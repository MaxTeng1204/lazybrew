package gui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

func fakeBrew(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "brew")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHomebrewListings(t *testing.T) {
	brew := fakeBrew(t, `
case "$*" in
  'info --json=v2 --installed')
    printf '%s\n' '{"formulae":[{"name":"git","full_name":"git","revision":2,"versions":{"stable":"2.55"},"installed":[{"version":"2.54"}],"pinned":true,"license":"GPL-2.0-only","tap":"homebrew/core","dependencies":["pcre2"],"build_dependencies":["gettext"],"caveats":"Restart the shell."}],"casks":[{"token":"editor","full_token":"acme/tools/editor","installed":"1.0,12","version":"2.0,20","homepage":"https://github.com/acme/editor","depends_on":{"formula":["git"],"cask":["runtime"]}}]}';;
  'outdated --json=v2')
    printf '%s\n' '{"formulae":[],"casks":[{"name":"editor","installed_versions":["1.0,12"],"current_version":"2.0,20"}]}';;
  'services list --json')
    printf '%s\n' '[{"name":"redis","status":"started","user":"demo","exit_code":1}]';;
  tap) printf '%s\n' 'acme/tools';;
  *) exit 2;;
esac
`)
	m := NewModel(brew)
	m = updateModel(m, readPage(brew, installedPage, 0, "")())
	m = updateModel(m, m.switchPage(outdatedPage)())
	outdated, found := m.selected()
	if !found || outdated.Name != "acme/tools/editor" || outdated.Latest != "2.0,20" {
		t.Fatalf("outdated cask should keep the installed tap identity: %+v", outdated)
	}
	_, summary := m.summary(80)
	if !strings.Contains(summary, "https://github.com/acme/editor") || !strings.Contains(summary, "Dependencies  git, runtime") {
		t.Fatalf("Outdated should show installed cask metadata:\n%s", summary)
	}
	m = updateModel(m, m.switchPage(servicesPage)())
	service, found := m.selected()
	if !found || service.Status != "started" || !strings.Contains(service.Description, "Last exit code  1") {
		t.Fatalf("service data was lost: %+v", service)
	}
	m = updateModel(m, m.switchPage(tapsPage)())
	tap, found := m.selected()
	if !found || tap.Name != "acme/tools" {
		t.Fatalf("tap missing: %+v", tap)
	}
	m.switchPage(installedPage)
	git := m.visible[1]
	if !git.Pinned || git.Latest != "2.55_2" || git.Version != "2.54" {
		t.Fatalf("formula pin or version data was lost: %+v", git)
	}
	m.table.SetCursor(1)
	_, summary = m.summary(80)
	for _, want := range []string{"License  GPL-2.0-only", "Tap  homebrew/core", "Dependencies  pcre2", "Build dependencies  gettext", "Restart the shell."} {
		if !strings.Contains(summary, want) {
			t.Errorf("formula details missing %q:\n%s", want, summary)
		}
	}
}

func TestDiscoverLoadsDetailsForSelectedPackage(t *testing.T) {
	brew := fakeBrew(t, `
case "$*" in
  'info --json=v2 --formula -- acme/tools/new')
    printf '%s\n' '{"formulae":[{"name":"new","desc":"A new tool","license":"MIT","versions":{"stable":"1.2"}}]}';;
  *) exit 2;;
esac
`)
	m := NewModel(brew)
	m.switchPage(discoverPage)
	m.pages[discoverPage].query = "new"
	updated, tick := m.Update(pageLoaded{page: discoverPage, rows: []commands.Entry{{Name: "acme/tools/new", Kind: commands.Formula}}})
	m = updated.(model)
	if tick == nil || !m.detailsPending {
		t.Fatal("Discover should queue metadata for the selected package")
	}
	m = click(m, m.layout(len(m.footer())).left+2, 4)
	updated, fetch := m.Update(tick())
	m = updated.(model)
	if fetch == nil {
		t.Fatal("Discover should load metadata while Details is focused")
	}
	result := fetch()
	m = updateModel(m, result)
	for _, want := range []string{"A new tool", "License  MIT", "Available  1.2"} {
		if !strings.Contains(m.output.GetContent(), want) {
			t.Errorf("focused Details missing %q:\n%s", want, m.output.GetContent())
		}
	}
	m.load(discoverPage)
	m = updateModel(m, pageLoaded{page: discoverPage, request: m.pages[discoverPage].request, rows: []commands.Entry{{Name: "acme/tools/new", Kind: commands.Formula}}})
	m = updateModel(m, result)
	if row, _ := m.selected(); row.Details != nil {
		t.Fatal("a result from an earlier search must not populate the current selection")
	}
}

func TestTypedInstallAndBrewfileArguments(t *testing.T) {
	m := NewModel("/unused/brew")
	m.switchPage(discoverPage)
	m.choose(m.actions()[0])
	m.input.SetValue("--force")
	if cmd := m.submitInput(); cmd != nil || m.mode != inputMode || m.inputError == "" {
		t.Fatal("an option passed as a package name should be rejected")
	}
	m.input.SetValue("acme/tools/editor")
	m.submitInput()
	if m.mode != confirmMode || !slices.Equal(m.pending.args, []string{"install", "--formula", "acme/tools/editor"}) {
		t.Fatalf("install did not require confirmation with typed arguments: %v", m.pending.args)
	}
	m.switchPage(maintenancePage)
	m.pages[maintenancePage].filter = "install from"
	m.syncTable(false)
	m.choose(m.actions()[0])
	m.input.SetValue("/tmp/share/my Brewfile")
	m.submitInput()
	if m.mode != confirmMode || !slices.Equal(m.pending.args, []string{"bundle", "install", "--file=/tmp/share/my Brewfile"}) {
		t.Fatalf("Brewfile path must stay in one argument: %v", m.pending.args)
	}
}

func TestQualifiedDiscoveryKeepsTapAndMatchesInstalledCore(t *testing.T) {
	brew := fakeBrew(t, `
case "$*" in
  'search --formula -- homebrew/core/python' | 'search --formula -- acme/tools/python')
    printf '%s\n' 'python@3.14';;
  'search --cask -- Homebrew/homebrew-cask/bruno')
    printf '%s\n' 'bruno';;
  *)
    printf '%s\n' 'Error: No formulae or casks found for this query.' >&2
    exit 1;;
esac
`)
	m := NewModel(brew)
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "python@3.14", Kind: commands.Formula, Installed: true},
		{Name: "bruno", Kind: commands.Cask, Installed: true},
	}})
	m.switchPage(discoverPage)
	for _, test := range []struct {
		query     string
		installed bool
	}{
		{query: "homebrew/core/python", installed: true},
		{query: "Homebrew/homebrew-cask/bruno", installed: true},
		{query: "acme/tools/python", installed: false},
	} {
		m.pages[discoverPage].query = test.query
		m = updateModel(m, m.load(discoverPage)())
		row, selected := m.selected()
		actions := m.actions()
		if !selected || row.Name != test.query || row.Installed != test.installed {
			t.Fatalf("incorrect row for %s: %+v", test.query, row)
		}
		if !slices.Contains(actions[0].args, test.query) {
			t.Fatalf("package info lost the explicit tap: %v", actions[0].args)
		}
	}
}
