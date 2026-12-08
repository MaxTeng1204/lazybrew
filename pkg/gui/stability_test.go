package gui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

func TestSecondCtrlCForcesStopOfCommandThatIgnoresInterrupt(t *testing.T) {
	previous := forceStopDelay
	forceStopDelay = 100 * time.Millisecond
	t.Cleanup(func() { forceStopDelay = previous })
	m := newTestModel(fakeBrew(t, "trap '' INT; printf ready; exec sleep 30"))
	cmd := m.runCommand(inspect("", "", "Test command", "config"))
	m = startTestCommand(t, m, cmd)
	session := m.command
	for !strings.Contains(m.commandLog, "ready") {
		m = updateModel(m, nextCommandEvent(t, session))
	}
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	m = updateModel(m, ctrlC)
	if !m.running || !m.interrupted || !strings.Contains(m.notice, "Ctrl+C again") {
		t.Fatalf("the first Ctrl+C should only interrupt and say how to force a stop: %q", m.notice)
	}
	m = updateModel(m, ctrlC)
	for m.running {
		m = updateModel(m, nextCommandEvent(t, session))
	}
	if !strings.Contains(m.notice, "Failed") {
		t.Fatalf("the second Ctrl+C should end a command that ignores SIGINT: %q", m.notice)
	}
}

func TestFormulaSizeWaitsForSelectionToRest(t *testing.T) {
	m := newTestModel("/unused/brew")
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
		{Name: "git", Kind: commands.Formula, Installed: true},
		{Name: "wget", Kind: commands.Formula, Installed: true},
	}})
	row, _ := m.selected()
	if m.sizeDue != "git" || len(m.formulaSizesPending) != 0 {
		t.Fatal("selecting a formula should schedule a lookup, not start brew")
	}
	m.sizeDue = "" // Update already scheduled the timer; schedule it again to capture it.
	tick := m.loadFormulaSize(row, true)
	if tick == nil || len(m.formulaSizesPending) != 0 {
		t.Fatal("selecting a formula should schedule a lookup, not start brew")
	}
	if m.loadFormulaSize(row, true) != nil {
		t.Fatal("one selection should schedule one lookup")
	}
	due, ok := tick().(formulaSizeDue)
	if !ok || due.name != "git" {
		t.Fatalf("unexpected timer message: %+v", due)
	}

	// The cursor moved on before the timer fired: no brew process for the skipped row.
	m.table.SetCursor(1)
	m = updateModel(m, due)
	if m.formulaSizesPending["git"] {
		t.Fatal("a row the cursor left should not be measured")
	}

	m.table.SetCursor(0)
	if cmd := m.startFormulaSize(row); cmd == nil || !m.formulaSizesPending["git"] {
		t.Fatal("a selection that rests should start the lookup")
	}
	if m.startFormulaSize(row) != nil {
		t.Fatal("a lookup already running should not start twice")
	}
}

func TestNewDiscoverSearchCancelsTheOldOne(t *testing.T) {
	m := newTestModel(fakeBrew(t, "exec sleep 30"))
	m.page = discoverPage
	first := m.load(discoverPage)
	t.Cleanup(m.cancelSearch)
	result := make(chan pageLoaded, 1)
	go func() { result <- first().(pageLoaded) }()
	m.load(discoverPage)
	select {
	case msg := <-result:
		if msg.err == nil {
			t.Fatal("a replaced search should end with an error, not rows")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the replaced Discover search kept running")
	}
}

func TestAnalyticsFailureIsShownAndRetriedWithCtrlR(t *testing.T) {
	m := NewModel("/unused/brew")
	m = updateModel(m, installCountsLoaded{err: errors.New("offline")})
	if line := bootLine(t, m, "Load install analytics"); !strings.Contains(line, "Failed") {
		t.Fatalf("analytics step = %q", line)
	}
	m.boot.active = false
	m.page = discoverPage
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}); cmd == nil {
		t.Fatal("Ctrl+R should reload Discover")
	}
	if !m.countsFailed {
		t.Fatal("a failed download should be remembered so Ctrl+R can retry it")
	}
	m = updateModel(m, installCountsLoaded{counts: commands.InstallCounts{"Formula/git": 1}})
	if m.countsFailed || m.installCounts["Formula/git"] != 1 {
		t.Fatal("a successful retry should clear the failure and keep the counts")
	}
}

func TestLargeCommandLogRefreshIsThrottled(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.running = true
	m.pending = inspect("", "", "Test command", "info")
	m.command = &commandSession{events: make(chan tea.Msg, 1)}
	m.commandLog = strings.Repeat("filler\n", logThrottleSize/7+1)

	m = updateModel(m, commandOutput("first\n"))
	if !strings.Contains(m.logView.GetContent(), "first") {
		t.Fatal("the first output after a quiet period should show at once")
	}
	m = updateModel(m, commandOutput("second\n"))
	if strings.Contains(m.logView.GetContent(), "second") || !m.logFlushing {
		t.Fatal("a large log should hold back a refresh that follows another immediately")
	}
	m = updateModel(m, commandOutput("third\n"))
	m = updateModel(m, commandLogDue{})
	if content := m.logView.GetContent(); !strings.Contains(content, "second") || !strings.Contains(content, "third") || m.logFlushing {
		t.Fatal("the delayed refresh should show everything received so far")
	}

	m = updateModel(m, commandOutput("last\n"))
	m = updateModel(m, commandFinished{args: m.pending.args})
	if content := m.logView.GetContent(); !strings.Contains(content, "last") || !strings.Contains(content, "Completed") {
		t.Fatal("finishing should flush held-back output before the result line")
	}
}
