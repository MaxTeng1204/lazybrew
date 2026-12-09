package gui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

func nextCommandEvent(t *testing.T, session *commandSession) tea.Msg {
	t.Helper()
	select {
	case msg := <-session.events:
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for command output")
		return nil
	}
}

func startTestCommand(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	msg := cmd()
	started, ok := msg.(commandStarted)
	if !ok {
		t.Fatalf("command failed to start: %+v", msg)
	}
	t.Cleanup(func() {
		started.session.terminal.Write([]byte{3})
		go func() {
			for range started.session.events {
			}
		}()
		started.session.terminal.Close()
	})
	return updateModel(m, msg)
}

func TestCommandPaneStreamsOutputAndAcceptsHiddenInput(t *testing.T) {
	brew := fakeBrew(t, `
stty -echo
printf 'working...\nPassword: '
IFS= read -r response
if [ "$response" != 'secret' ]; then exit 3; fi
printf '\naccepted\n'
printf 'test failure\n' >&2
exit 7
`)
	m := newTestModel(brew)
	m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
	m = updateModel(m, tea.KeyPressMsg{Code: 'R', Text: "R"})
	if m.mode != confirmMode || !strings.Contains(m.output.GetContent(), "brew reinstall --formula git") {
		t.Fatal("the command should appear in the pane before confirmation")
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = startTestCommand(t, next.(model), cmd)
	session := m.command
	for !strings.Contains(string(m.commandLog), "Password: ") {
		m = updateModel(m, nextCommandEvent(t, session))
	}
	if !m.running || !strings.Contains(m.logView.GetContent(), "working...") {
		t.Fatal("output should be visible before the command finishes")
	}
	m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	size, err := pty.GetsizeFull(session.terminal)
	if err != nil || int(size.Cols) != m.logView.Width() || int(size.Rows) != m.logView.Height() {
		t.Fatalf("the terminal should follow the pane size: %+v, %v", size, err)
	}
	m = updateModel(m, tea.PasteMsg{Content: "secret"})
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	for m.running {
		m = updateModel(m, nextCommandEvent(t, session))
	}
	body := m.logView.GetContent()
	if !strings.Contains(body, "accepted") || !strings.Contains(body, "test failure") || !strings.Contains(body, "exit status 7") || strings.Contains(body, "secret") {
		t.Fatalf("output or hidden input was mishandled: %q", body)
	}
	if m.mode != outputMode || !m.commandPane || !m.pages[installedPage].loading {
		t.Fatal("keep the result visible and refresh inventory after a state-changing command")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.mode != browseMode || !strings.Contains(m.render(), "Command log") || m.logView.GetContent() != body {
		t.Fatal("Escape should return to browsing with the completed log visible")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: '?', Text: "?"})
	if !strings.Contains(m.output.GetContent(), "Navigate") || m.logView.GetContent() != body {
		t.Fatal("opening keyboard help should retain the completed log")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updateModel(m, tea.KeyPressMsg{Code: 'o', Text: "o"})
	if !m.commandFocused() || m.logView.GetContent() != body {
		t.Fatal("o should refocus the completed log")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updateModel(m, pageLoaded{page: installedPage, request: m.pages[installedPage].request, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
	m = updateModel(m, tea.KeyPressMsg{Code: 'R', Text: "R"})
	if m.mode != confirmMode {
		t.Fatal("the next command should still show a confirmation preview")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.logView.GetContent() != body {
		t.Fatal("cancelling another command should retain the completed log")
	}
}

func TestCommandInterrupt(t *testing.T) {
	brew := fakeBrew(t, `
printf 'ready\n'
read -r response
`)
	m := newTestModel(brew)
	cmd := m.runCommand(inspect("", "", "Test command", "info"))
	m = startTestCommand(t, m, cmd)
	session := m.command
	for !strings.Contains(string(m.commandLog), "ready") {
		m = updateModel(m, nextCommandEvent(t, session))
	}
	m = updateModel(m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	for m.running {
		m = updateModel(m, nextCommandEvent(t, session))
	}
	if !strings.Contains(m.notice, "Failed") || m.mode != outputMode {
		t.Fatal("Ctrl+C should interrupt the child and keep Lazybrew open")
	}
}

func TestCommandStartFailure(t *testing.T) {
	m := newTestModel("/missing/brew")
	cmd := m.runCommand(inspect("", "", "Information", "info"))
	m = updateModel(m, cmd())
	if m.running || m.mode != outputMode || !strings.Contains(m.logView.GetContent(), "Failed") {
		t.Fatal("a start failure should be shown without leaving the pane stuck running")
	}
}

func TestCommandOutputPreservesScrollAndStripsSplitEscapes(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.runCommand(inspect("", "", "Test output", "info"))
	m.resize(m.width, m.height)
	m.command = &commandSession{events: make(chan tea.Msg)}
	m = updateModel(m, commandOutput(strings.Repeat("line\n", 50)+"\x1b[31"))
	m = updateModel(m, commandOutput("mcolored output\x1b[0m"))
	if strings.Contains(m.logView.GetContent(), "\x1b") || !strings.Contains(m.logView.GetContent(), "colored output") {
		t.Fatal("escape sequences split across reads must be stripped")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyHome})
	m = updateModel(m, commandOutput("\nmore output\n"))
	if !m.logView.AtTop() {
		t.Fatal("new output should not jump away from the user's scroll position")
	}
	m = updateModel(m, commandFinished{args: []string{"info"}})
	if !m.logView.AtTop() {
		t.Fatal("completion should preserve the user's scroll position")
	}
}

func TestCommandPaneFitsBelowDetails(t *testing.T) {
	for _, size := range [][2]int{{44, 14}, {44, 24}, {70, 18}, {76, 14}, {80, 24}, {132, 35}} {
		for _, mode := range []mode{browseMode, inputMode, confirmMode, outputMode} {
			m := newTestModel("/unused/brew")
			m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{{Name: "git", Kind: commands.Formula, Installed: true}}})
			m.choose(change("R", "reinstall", "Reinstall package", "reinstall", "--formula", "owner/tap/package-with-a-long-name"))
			m.mode = mode
			if mode == outputMode {
				m.runCommand(inspect("", "", "Package information", "info", "git"))
			}
			m.resize(size[0], size[1])
			screen := m.render()
			if w, h := lipgloss.Size(screen); w != size[0] || h != size[1] {
				t.Errorf("command pane at %dx%d rendered %dx%d:\n%s", size[0], size[1], w, h, screen)
			}
			layout := m.layout(len(m.footer()))
			detailTop, detailHeight := layout.detailTop(), layout.detailHeight
			paneX := 0
			if layout.wide {
				paneX = layout.left
				if layout.listHeight != detailHeight+layout.commandHeight {
					t.Errorf("list should span both panes at %dx%d", size[0], size[1])
				}
			}
			lines := strings.Split(ansi.Strip(screen), "\n")
			if detailHeight-layout.commandHeight != (detailHeight+layout.commandHeight)%2 ||
				(mode != inputMode && ansi.Cut(lines[detailTop], paneX+3, paneX+10) != "Details") {
				t.Errorf("Details and the command log should split the available height at %dx%d in mode %d", size[0], size[1], mode)
			}
			if ansi.Cut(lines[detailTop+detailHeight], paneX+3, paneX+14) != "Command log" ||
				m.logView.Width() != layout.right-4 || m.logView.Height() != layout.commandHeight-2 {
				t.Errorf("command output should fit below Details at %dx%d", size[0], size[1])
			}
		}
	}
}

func TestMinimumTerminalShowsCommandLog(t *testing.T) {
	for _, p := range []page{outdatedPage, servicesPage} {
		m := newTestModel("/unused/brew")
		m.resize(minTerminalWidth, minTerminalHeight)
		m.switchPage(p)
		m = updateModel(m, pageLoaded{page: p, request: m.pages[p].request, rows: []commands.Entry{{Name: "redis", Kind: commands.Formula, Installed: true}}})
		m.logTitle = "Completed"
		m.logView.SetContent("Last line")
		screen := ansi.Strip(m.render())
		if w, h := lipgloss.Size(screen); w != minTerminalWidth || h != minTerminalHeight || !strings.Contains(screen, "Last line") {
			t.Fatalf("%s hid log output at %dx%d:\n%s", pageNames[p], w, h, screen)
		}
	}
}

func TestWrappedCommandFollowsFirstPrompt(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.resize(minTerminalWidth, minTerminalHeight)
	m.choose(change("", "", "Check Brewfile", "bundle", "check", "--file="+strings.Repeat("directory/", 10)+"Brewfile"))
	m = updateModel(m, tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = updateModel(m, commandOutput("Password: "))
	if !strings.Contains(m.logView.View(), "Password:") {
		t.Fatalf("the prompt should be visible after a wrapped command: %q", m.logView.View())
	}
}

func TestInterruptBeforeCommandStarts(t *testing.T) {
	m := newTestModel(fakeBrew(t, "exit 0"))
	start := m.runCommand(change("p", "pin", "Pin package", "pin", "demo"))
	m = updateModel(m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	finished, ok := start().(commandFinished)
	if !ok || !errors.Is(finished.err, context.Canceled) {
		t.Fatalf("expected cancellation before launch: %+v", finished)
	}
	m = updateModel(m, finished)
	if m.running {
		t.Fatal("cancelled command still running")
	}
}

func TestInterruptDuringStartupHandoff(t *testing.T) {
	m := newTestModel(fakeBrew(t, "printf ready; exec sleep 4"))
	start := m.runCommand(inspect("", "", "test", "config"))
	started := start().(commandStarted)
	if msg := nextCommandEvent(t, started.session); msg != commandOutput("ready") {
		t.Fatalf("missing readiness prompt: %v", msg)
	}
	m = updateModel(m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = updateModel(m, started)
	for m.running {
		m = updateModel(m, nextCommandEvent(t, started.session))
	}
	if !strings.Contains(m.notice, "Failed") {
		t.Fatalf("interrupt lost before session handoff: %s", m.notice)
	}
}

func TestInterruptWhilePasteIsBlocked(t *testing.T) {
	m := newTestModel(fakeBrew(t, "stty raw -echo; printf ready; exec sleep 4"))
	cmd := m.runCommand(inspect("", "", "test", "config"))
	m = startTestCommand(t, m, cmd)
	session := m.command
	for !strings.Contains(string(m.commandLog), "ready") {
		m = updateModel(m, nextCommandEvent(t, session))
	}
	start := time.Now()
	m = updateModel(m, tea.PasteMsg{Content: strings.Repeat("x", 1024*1024)})
	if time.Since(start) > time.Second {
		t.Fatal("paste blocked the event loop")
	}
	m = updateModel(m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	for m.running {
		m = updateModel(m, nextCommandEvent(t, session))
	}
	if !strings.Contains(m.notice, "Failed") {
		t.Fatalf("interrupt was blocked behind paste: %s", m.notice)
	}
}

func TestCommandBatchesOutputBeforeCompletion(t *testing.T) {
	s := &commandSession{events: make(chan tea.Msg, 4)}
	s.events <- commandOutput("hello")
	s.events <- commandOutput(" world")
	s.events <- commandFinished{}
	if got := s.read()(); got != commandOutput("hello world") {
		t.Fatalf("final output missing: %q", got)
	}
	if _, ok := s.read()().(commandFinished); !ok {
		t.Fatal("missing completion")
	}
	s.events <- commandOutput("Password: ")
	prompt := make(chan tea.Msg, 1)
	go func() { prompt <- s.read()() }()
	select {
	case got := <-prompt:
		if got != commandOutput("Password: ") {
			t.Fatalf("prompt: %v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("interactive prompt was not flushed")
	}
}

func TestHiddenRunningCommandAcceptsOnlyInterrupt(t *testing.T) {
	m := newTestModel("/unused/brew")
	start := m.runCommand(inspect("", "", "Test command", "info"))
	m = updateModel(m, tea.WindowSizeMsg{Width: minTerminalWidth - 1, Height: minTerminalHeight})
	if screen := m.render(); !strings.Contains(screen, "Ctrl+C stop") || strings.Contains(screen, "q quit") {
		t.Fatalf("wrong resize instruction for a running command: %q", screen)
	}
	for _, msg := range []tea.Msg{
		tea.KeyPressMsg{Code: 'q', Text: "q"},
		tea.KeyPressMsg{Code: tea.KeyEnter},
		tea.PasteMsg{Content: "text"},
	} {
		next, cmd := m.Update(msg)
		m = next.(model)
		if cmd != nil || len(m.commandInput) != 0 {
			t.Fatalf("hidden command accepted input from %T", msg)
		}
	}
	m = updateModel(m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if msg, ok := start().(commandFinished); !ok || !errors.Is(msg.err, context.Canceled) {
		t.Fatalf("hidden command should still be interruptible: %+v", msg)
	}
}

func TestCommandInput(t *testing.T) {
	cases := []struct {
		name string
		key  tea.KeyPressMsg
		want string
	}{
		{"text", tea.KeyPressMsg{Code: 'é', Text: "é"}, "é"},
		{"enter", tea.KeyPressMsg{Code: tea.KeyEnter}, "\r"},
		{"backspace", tea.KeyPressMsg{Code: tea.KeyBackspace}, "\x7f"},
		{"left", tea.KeyPressMsg{Code: tea.KeyLeft}, "\x1b[D"},
		{"control", tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, "\x04"},
		{"alt printable", tea.KeyPressMsg{Code: 'b', Mod: tea.ModAlt}, "\x1bb"},
		{"alt shifted", tea.KeyPressMsg{Code: 'f', ShiftedCode: 'F', Mod: tea.ModAlt | tea.ModShift}, "\x1bF"},
		{"alt special", tea.KeyPressMsg{Code: tea.KeyF1, Mod: tea.ModAlt}, ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := commandInput(tt.key); got != tt.want {
				t.Fatalf("input = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCommandLogTrimsCleanUTF8(t *testing.T) {
	m := newTestModel("/unused/brew")
	m.runCommand(inspect("", "", "Test output", "info"))
	m.command = &commandSession{}
	m = updateModel(m, commandOutput("🍺"[:2]))
	m = updateModel(m, commandOutput("🍺"[2:]+"\r"))
	m = updateModel(m, commandOutput("\nnext\x1b]0;"))
	m = updateModel(m, commandOutput("title\x1b\\\tend"))
	if string(m.commandLog) != "🍺\nnext end" {
		t.Fatalf("split terminal output was damaged: %q", m.commandLog)
	}
	body := strings.Repeat(strings.Repeat("x", 63)+"\n", commandLogLimit/64)
	body = body[:commandLogLimit-2]
	m = updateModel(m, commandOutput("🍺"+body+"\x1b[32m"))
	m = updateModel(m, commandOutput("y\x1b[0m"))
	if len(m.commandLog) > commandLogLimit || string(m.commandLog) != body+"y" {
		t.Fatalf("trimmed log contains a partial rune or ANSI sequence: length=%d", len(m.commandLog))
	}
}
