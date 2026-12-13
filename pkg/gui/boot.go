package gui

import (
	"fmt"
	"slices"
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
	bootStepCount
)

var bootStepNames = [...]string{"Locate Homebrew", "Detect terminal colors", "Read installed packages"}

type bootStatus int

const (
	bootLoading bootStatus = iota
	bootCompleted
	bootFailed
)

const (
	// Some terminals never answer the background color query.
	bootThemeTimeout = time.Second
)

type bootState struct {
	active  bool
	steps   [bootStepCount]bootStatus
	spinner spinner.Model
}

type bootThemeExpired struct{}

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

// advance dismisses the startup screen as soon as every required step has finished.
func (b *bootState) advance() {
	if b.active && b.completed() >= int(bootStepCount) {
		b.active = false
	}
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

// bootArt is the startup logo; every row is padded to the same width.
var bootArt = []string{
	`    __    ___ _______  ______  ____  _______       __`,
	`   / /   /   /__  /\ \/ / __ )/ __ \/ ____/ |     / /`,
	`  / /   / /| | / /  \  / __  / /_/ / __/  | | /| / / `,
	` / /___/ ___ |/ /__ / / /_/ / _, _/ /___  | |/ |/ /  `,
	`/_____/_/  |_/____//_/_____/_/ |_/_____/  |__/|__/   `,
}

func bootLogo() []string { return slices.Clone(bootArt) }

func (m model) bootView() string {
	logo := m.theme.highlight()
	done := m.boot.completed()
	var steps []string
	for step, name := range bootStepNames {
		line := fmt.Sprintf("[%d/%d] %s...", step+1, bootStepCount, name)
		switch m.boot.steps[step] {
		case bootCompleted:
			line += heading.Foreground(m.theme.success).Render("Completed")
		case bootFailed:
			line += heading.Foreground(m.theme.failure).Render("Failed")
		}
		steps = append(steps, line)
	}
	spin := m.boot.spinner
	spin.Style = logo
	status := spin.View() + "Loading..." // Dot frames end with a space.
	if done == int(bootStepCount) {
		status = heading.Foreground(m.theme.success).Render("✓") + " Completed"
	}
	hint := lipgloss.NewStyle().Foreground(m.theme.border).Faint(m.theme.border == nil).Render("Esc skip · q quit")

	title := []string{heading.Foreground(m.theme.title).Render(strings.TrimSpace(appHeading))}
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
