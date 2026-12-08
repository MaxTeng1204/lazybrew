package gui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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
	spinner           spinner.Model
}

type bootThemeExpired struct{}
type bootFinished struct{}

func newBootState() bootState {
	b := bootState{active: true, spinner: spinner.New(spinner.WithSpinner(spinner.Dot))}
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

// Each letter is five cells wide on five rows.
var logoGlyphs = map[rune][5]string{
	'L': {"█    ", "█    ", "█    ", "█    ", "█████"},
	'A': {" ███ ", "█   █", "█████", "█   █", "█   █"},
	'Z': {"█████", "   █ ", "  █  ", " █   ", "█████"},
	'Y': {"█   █", " █ █ ", "  █  ", "  █  ", "  █  "},
	'B': {"████ ", "█   █", "████ ", "█   █", "████ "},
	'R': {"████ ", "█   █", "████ ", "█  █ ", "█   █"},
	'E': {"█████", "█    ", "████ ", "█    ", "█████"},
	'W': {"█   █", "█   █", "█ █ █", "██ ██", "█   █"},
}

func bootLogo() []string {
	var rows [5]string
	for i, letter := range "LAZYBREW" {
		for row := range rows {
			if i > 0 {
				rows[row] += " "
			}
			rows[row] += logoGlyphs[letter][row]
		}
	}
	return rows[:]
}

func (m model) bootView() string {
	logo := m.theme.highlight()
	done := m.boot.completed()
	var steps []string
	for step, name := range bootStepNames {
		line := fmt.Sprintf("[%d/%d] %s...", step+1, bootStepCount, name)
		switch m.boot.steps[step] {
		case bootCompleted:
			line += logo.Render("Completed")
		case bootFailed:
			line += heading.Render("Failed")
		}
		steps = append(steps, line)
	}
	spin := m.boot.spinner
	spin.Style = logo
	status := spin.View() + "Loading..." // Dot frames end with a space.
	if done == int(bootStepCount) {
		status = logo.Render("✓") + " Completed"
	}
	hint := lipgloss.NewStyle().Foreground(m.theme.border).Faint(m.theme.border == nil).Render("Esc skip · q quit")

	title := []string{heading.Foreground(m.theme.gold).Render(strings.TrimSpace(appHeading))}
	if art := bootLogo(); ansi.StringWidth(art[0])+2 <= m.width && len(art)+len(steps)+7 <= m.height {
		title = art
		for i, row := range title {
			title[i] = logo.Render(row)
		}
	}
	lines := append([]string{""}, title...)
	lines = append(lines, "")
	lines = append(lines, steps...)
	lines = append(lines, "", status, "", hint)
	for i, line := range lines {
		lines[i] = ansi.Truncate(" "+line, m.width, "…")
	}
	return strings.Join(lines, "\n")
}
