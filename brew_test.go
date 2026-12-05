package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
	m := newModel(brew)
	m = updateModel(m, m.Init()())
	m = updateModel(m, m.switchPage(outdatedPage)())
	outdated, found := m.selected()
	if !found || outdated.name != "acme/tools/editor" || outdated.latest != "2.0,20" {
		t.Fatalf("outdated cask should keep the installed tap identity: %+v", outdated)
	}
	_, summary := m.summary(80)
	if !strings.Contains(summary, "https://github.com/acme/editor") || !strings.Contains(summary, "Dependencies  git, runtime") {
		t.Fatalf("Outdated should show installed cask metadata:\n%s", summary)
	}
	m = updateModel(m, m.switchPage(servicesPage)())
	service, found := m.selected()
	if !found || service.status != "started" || !strings.Contains(service.description, "Last exit code  1") {
		t.Fatalf("service data was lost: %+v", service)
	}
	m = updateModel(m, m.switchPage(tapsPage)())
	tap, found := m.selected()
	if !found || tap.name != "acme/tools" {
		t.Fatalf("tap missing: %+v", tap)
	}
	m.switchPage(installedPage)
	git := m.visible[1]
	if !git.pinned || git.latest != "2.55_2" || git.version != "2.54" {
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
	m := newModel(brew)
	m.switchPage(discoverPage)
	m.pages[discoverPage].query = "new"
	updated, tick := m.Update(pageLoaded{page: discoverPage, rows: []entry{{name: "acme/tools/new", kind: formula}}})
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
	m = updateModel(m, pageLoaded{page: discoverPage, request: m.pages[discoverPage].request, rows: []entry{{name: "acme/tools/new", kind: formula}}})
	m = updateModel(m, result)
	if row, _ := m.selected(); row.details != nil {
		t.Fatal("a result from an earlier search must not populate the current selection")
	}
}

func TestCatalogSeparatesNoResultsFromFailure(t *testing.T) {
	brew := fakeBrew(t, `
case "$*" in
  'search --formula -- acme/tools/editor') printf '%s\n' 'editor';;
  'search --cask -- acme/tools/editor')
    printf '%s\n' 'Warning: test warning' 'Error: No formulae or casks found for "editor".' >&2
    exit 1;;
  'search --formula -- --help') printf '%s\n' 'help2man';;
  'search --cask -- --help') printf '%s\n' 'network failure' >&2; exit 1;;
  *) exit 2;;
esac
`)
	rows, err := searchEntries(brew, "acme/tools/editor")
	if err != nil || len(rows) != 1 || rows[0].name != "acme/tools/editor" || rows[0].kind != formula {
		t.Fatalf("catalog result was ambiguous: %+v, %v", rows, err)
	}
	rows, err = searchEntries(brew, "--help")
	if err == nil || !strings.Contains(err.Error(), "network failure") || len(rows) != 1 {
		t.Fatalf("catalog should retain partial results and report a failure: %+v, %v", rows, err)
	}
}

func TestTypedInstallAndBrewfileArguments(t *testing.T) {
	m := newModel("/unused/brew")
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
	m := newModel(brew)
	m = updateModel(m, pageLoaded{page: installedPage, rows: []entry{
		{name: "python@3.14", kind: formula, installed: true},
		{name: "bruno", kind: cask, installed: true},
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
		if !selected || row.name != test.query || row.installed != test.installed {
			t.Fatalf("incorrect row for %s: %+v", test.query, row)
		}
		if !slices.Contains(actions[0].args, test.query) {
			t.Fatalf("package info lost the explicit tap: %v", actions[0].args)
		}
	}
}
