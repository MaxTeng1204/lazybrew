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
	if layout.showsList(m.mode) && msg.X < layout.left && msg.Y >= 2 && msg.Y < 2+layout.listHeight {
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
	top, height := layout.detailBounds(m.mode)
	if m.mode == browseMode && (!layout.wide || msg.X >= layout.left) && msg.Y >= top && msg.Y < top+height {
		title, body := m.summary(layout.right - 4)
		m.showOutput(title, body)
		m.gPending = false
	}
	return nil
}

func (m *model) handleWheel(msg tea.MouseWheelMsg, l layout) {
	if !m.fitsTerminal() || msg.X < 0 || msg.X >= m.width {
		return
	}
	delta := m.output.MouseWheelDelta
	switch msg.Button {
	case tea.MouseWheelUp:
		delta = -delta
	case tea.MouseWheelDown:
	default:
		return
	}

	top, height := l.detailBounds(m.mode)
	commandTop := top + height
	inDetails := (!l.wide || msg.X >= l.left) && msg.Y >= top && msg.Y < commandTop
	inCommand := msg.Y >= commandTop && msg.Y < commandTop+l.commandHeight
	switch {
	case inCommand || (inDetails && l.commandHeight == 0 && m.mode == outputMode):
		m.output.SetYOffset(m.output.YOffset() + delta)
	case inDetails && (m.mode == browseMode || l.commandHeight > 0):
		_, body := m.summary(l.right - 4)
		lines := strings.Count(body, "\n") + 1
		offset := detailScrollOffset(m.detailOffset, lines, height)
		m.detailOffset = detailScrollOffset(offset+delta, lines, height)
	case m.mode == browseMode && msg.X < l.left && msg.Y >= 2 && msg.Y < 2+l.listHeight && len(m.visible) > 0:
		m.gPending = false
		if delta < 0 {
			m.table.MoveUp(-delta)
		} else {
			m.table.MoveDown(delta)
		}
	}
}

func detailScrollOffset(offset, lines, height int) int {
	return min(max(0, offset), max(0, lines-(height-3)))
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
