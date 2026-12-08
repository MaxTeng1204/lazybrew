package gui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type bootStep int

const (
	bootHomebrew bootStep = iota
	bootTheme
	bootInstalled
	bootAnalytics
	bootStepCount
)

var bootStepNames = [...]string{"Locate Homebrew", "Detect terminal colors", "Read installed packages", "Load install analytics"}

type bootStatus int

const (
	bootLoading bootStatus = iota
	bootCompleted
	bootFailed
)

const (
	// Some terminals never answer the background color query.
	bootThemeTimeout = time.Second
	// Keep the finished checklist visible long enough to read.
	bootCompletedHold = 500 * time.Millisecond
)

type bootState struct {
	active, finishing bool
	steps             [bootStepCount]bootStatus
}

type bootThemeExpired struct{}
type bootFinished struct{}

func newBootState() bootState {
	b := bootState{active: true}
	// main locates brew before the UI starts.
	b.steps[bootHomebrew] = bootCompleted
	return b
}

func (b *bootState) complete(step bootStep, err error) {
	if b.steps[step] != bootLoading {
		return
	}
	b.steps[step] = bootCompleted
	if err != nil {
		b.steps[step] = bootFailed
	}
}

func (b bootState) completed() int {
	count := 0
	for _, status := range b.steps {
		if status != bootLoading {
			count++
		}
	}
	return count
}

// advance schedules dismissal once every step has finished.
func (b *bootState) advance() tea.Cmd {
	if !b.active || b.finishing || b.completed() < int(bootStepCount) {
		return nil
	}
	b.finishing = true
	return tea.Tick(bootCompletedHold, func(time.Time) tea.Msg { return bootFinished{} })
}

func (m *model) bootKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "ctrl+c", "q":
		return tea.Quit
	case "esc", "enter":
		m.boot.active = false
	}
	return nil
}

func (m model) bootView() string {
	status := func(s bootStatus) string {
		switch s {
		case bootCompleted:
			return m.theme.highlight().Render("Completed")
		case bootFailed:
			return heading.Render("Failed")
		default:
			return lipgloss.NewStyle().Foreground(m.theme.gold).Render("Loading…")
		}
	}
	done := m.boot.completed()
	summary := fmt.Sprintf("Loading %d/%d", done, bootStepCount)
	hint := "Esc skip · q quit"
	if done == int(bootStepCount) {
		summary, hint = "Completed", "Starting…"
	}
	lines := []string{heading.Render(summary), ""}
	for step, name := range bootStepNames {
		lines = append(lines, fmt.Sprintf("%-25s %s", name, status(m.boot.steps[step])))
	}
	lines = append(lines, "", lipgloss.NewStyle().Foreground(m.theme.border).Render(hint))
	width := min(48, m.width)
	panel := m.panel(strings.TrimSpace(appHeading), strings.Join(lines, "\n"), width, len(lines)+2, true)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, panel)
}
