package gui

import (
	"strings"
	"testing"
	"time"
)

func TestFunFactKinds(t *testing.T) {
	for _, test := range []struct {
		kind   factKind
		text   string
		target string
	}{
		{factBiggest, "Biggest: git · 50.0 MiB (73%)", "git"},
		{factOldest, "Oldest: ripgrep, since 2023-07-22", "ripgrep"},
		{factRecent, "0 packages installed or updated in 30 days", ""},
		{factPopularity, "Top: git (1.2M/30d)\nRarest: rectangle (12.3k/30d)", "rectangle"},
		{factDependencies, "50% of formulae are deps (1/2)", ""},
	} {
		m := goldenModel(t, 120, 30)
		m.fact = test.kind
		got, ok := m.funFact()
		if !ok || got.text != test.text || got.target.Name != test.target {
			t.Errorf("fact %d = %q (target %q), %v; want %q (target %q)", test.kind, got.text, got.target.Name, ok, test.text, test.target)
		}
	}
}

func TestRecentFactCountsTheLastThirtyDays(t *testing.T) {
	m := goldenModel(t, 120, 30)
	m.fact = factRecent
	m.updated["Formula/git"] = time.Now().Add(-24 * time.Hour).Unix()
	if got, _ := m.funFact(); got.text != "1 package installed or updated in 30 days" {
		t.Fatalf("got %q", got.text)
	}
}

func TestFunFactNeedsItsData(t *testing.T) {
	m := newTestModel("/unused/brew")
	for kind := range factKindCount {
		m.fact = kind
		if _, ok := m.funFact(); ok {
			t.Errorf("fact %d should wait for the installed list", kind)
		}
	}
	if strings.Contains(m.emptyLog(), "★") {
		t.Error("no fact should show before the inventory loads")
	}
	m = goldenModel(t, 120, 30)
	m.fact = factBiggest
	m.sizes = nil
	if _, ok := m.funFact(); ok {
		t.Error("a size fact needs the sizes")
	}
}

func TestEachSessionPicksOneRandomFact(t *testing.T) {
	seen := map[factKind]bool{}
	for range 400 {
		kind := randomFactKind()
		if kind < 0 || kind >= factKindCount {
			t.Fatalf("fact kind %d is out of range", kind)
		}
		seen[kind] = true
	}
	if len(seen) != int(factKindCount) {
		t.Errorf("only %d of %d fact kinds ever came up", len(seen), factKindCount)
	}
	m := goldenModel(t, 120, 30)
	if strings.Count(m.emptyLog(), "★") != 1 {
		t.Errorf("the log should show exactly one fact:\n%s", m.emptyLog())
	}
}

func TestEnterOnTheFactJumpsToItsPackage(t *testing.T) {
	m := goldenModel(t, 120, 30)
	m.fact = factPopularity
	m = press(m, "3") // Leave Installed so the jump has to come back.
	m.pages[installedPage].filter = "git"
	m = press(m, "l", "l")
	if !m.commandFocused() {
		t.Fatal("a fact with a package should let you focus the log")
	}
	if footer := strings.Join(m.footer(), " "); !strings.Contains(footer, "jump") {
		t.Errorf("the footer should offer the jump: %q", footer)
	}
	m = press(m, "enter")
	if row, _ := m.selected(); m.page != installedPage || m.mode != browseMode || row.Name != "rectangle" {
		t.Fatalf("jump landed on page %v, mode %v, %q", m.page, m.mode, row.Name)
	}
	if m.pages[installedPage].filter != "" {
		t.Error("a filter that hides the package should be cleared")
	}
}

func TestFactWithoutAPackageDoesNotTakeFocus(t *testing.T) {
	m := goldenModel(t, 120, 30)
	m.fact = factDependencies
	m = press(m, "l", "l")
	if m.commandFocused() {
		t.Fatal("there is nothing to browse in the log")
	}
	m = press(m, "enter")
	if m.page != installedPage {
		t.Fatal("Enter must not do anything without a target")
	}
}
