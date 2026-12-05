package main

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *model) handleClick(msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft || m.running || !m.fitsTerminal() ||
		msg.X < 0 || msg.X >= m.width || msg.Y < 0 || msg.Y >= m.height {
		return nil
	}
	if msg.Y == 1 {
		x := 0
		for p, tab := range m.tabs() {
			x += ansi.StringWidth(tab)
			if msg.X < x {
				m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
				return m.switchPage(page(p))
			}
		}
		return nil
	}

	layout := m.layout(len(m.footer()))
	listVisible := layout.wide || m.mode == browseMode || layout.commandHeight > 0
	if listVisible && msg.X < layout.left && msg.Y >= 2 && msg.Y < 2+layout.listHeight {
		row := -1
		if msg.X >= 2 && msg.X < layout.left-2 && msg.Y >= 5 && msg.Y < 1+layout.listHeight {
			row = m.clickedRow(msg.Y - 5)
		}
		var clicked entry
		if row >= 0 && row < len(m.visible) {
			clicked = m.visible[row]
		}
		m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
		if clicked.name != "" {
			row = slices.IndexFunc(m.visible, func(row entry) bool { return sameEntry(row, clicked) })
			if row >= 0 {
				delta := row - m.table.Cursor()
				if delta < 0 {
					m.table.MoveUp(-delta)
				} else {
					m.table.MoveDown(delta)
				}
			}
		}
		return nil
	}
	if m.mode == browseMode && layout.detailHeight > 0 {
		inDetails := layout.wide && msg.X >= layout.left && msg.Y >= 2 && msg.Y < 2+layout.detailHeight
		if !layout.wide {
			inDetails = msg.Y >= 2+layout.listHeight && msg.Y < 2+layout.listHeight+layout.detailHeight
		}
		if inDetails {
			title, body := m.summary(layout.right - 4)
			m.showOutput(title, body)
			m.gPending = false
		}
	}
	return nil
}

func (m model) clickedRow(y int) int {
	// Bubbles does not expose the scroll offset; locate the cursor in a copy.
	probe := m.table
	styles := tableStyles()
	styles.Selected = lipgloss.NewStyle().Transform(func(row string) string { return "\x00" + row })
	probe.SetStyles(styles)
	for i, line := range strings.Split(probe.View(), "\n")[1:] {
		if strings.Contains(line, "\x00") {
			return m.table.Cursor() + y - i
		}
	}
	return -1
}
