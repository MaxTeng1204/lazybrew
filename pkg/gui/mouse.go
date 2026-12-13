package gui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func (m *model) handleClick(msg tea.MouseClickMsg) tea.Cmd {
	if m.mode == sortingMode && msg.Button == tea.MouseLeft && m.fitsTerminal() {
		m.clickSort(msg)
		return nil
	}
	if m.mode == themeMode && msg.Button == tea.MouseLeft && m.fitsTerminal() {
		return m.clickTheme(msg)
	}
	if msg.Button != tea.MouseLeft || m.running || m.mode == helpMode || !m.fitsTerminal() ||
		msg.X < 0 || msg.X >= m.width || msg.Y < 0 || msg.Y >= m.height {
		return nil
	}
	layout := m.layout(len(m.cachedFooter()))
	if msg.Y >= 2 && msg.Y < layout.top && m.mode == browseMode {
		m.gPending = false
		return m.focusSearchBar()
	}
	if msg.Y == 1 {
		x := 0
		for p, tab := range m.tabs() {
			x += ansi.StringWidth(tab)
			if msg.X < x {
				if m.searchFocused() {
					m.closeInput()
				} else {
					m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
				}
				return m.switchPage(page(p))
			}
		}
		return nil
	}

	if msg.X < layout.left && msg.Y >= layout.top && msg.Y < layout.top+layout.listHeight {
		firstListRow := layout.top + 2
		row := -1
		if msg.X >= 2 && msg.X < layout.left-2 && msg.Y >= firstListRow && msg.Y < layout.top-1+layout.listHeight {
			row = m.listOffset + msg.Y - firstListRow
		}
		var clicked commands.Entry
		if row >= 0 && row < len(m.visible) {
			clicked = m.visible[row]
		}
		if m.searchFocused() {
			m.closeInput()
		} else {
			m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
		}
		if clicked.Name != "" {
			row = slices.IndexFunc(m.visible, func(row commands.Entry) bool { return sameEntry(row, clicked) })
			if row >= 0 {
				m.table.SetCursor(row)
			}
		}
		return nil
	}
	top := layout.detailTop()
	if (!layout.wide || msg.X >= layout.left) && msg.Y >= top {
		switch {
		case msg.Y < top+layout.detailHeight && (m.mode == browseMode || m.commandFocused()):
			m.focusDetails()
		case msg.Y >= top+layout.detailHeight && msg.Y < top+layout.detailHeight+layout.commandHeight &&
			(m.mode == browseMode || m.focusedDetails()):
			m.focusCommandLog()
		default:
			return nil
		}
		m.gPending = false
	}
	return nil
}

func (m *model) handleWheel(msg tea.MouseWheelMsg, l layout) {
	if !m.fitsTerminal() || m.mode == sortingMode || m.mode == themeMode || msg.X < 0 || msg.X >= m.width {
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
	if m.mode == helpMode {
		width, height := m.helpSize()
		x, y := (m.width-width)/2, (m.height-height)/2
		if msg.X >= x && msg.X < x+width && msg.Y >= y && msg.Y < y+height {
			m.output.SetYOffset(m.output.YOffset() + delta)
		}
		return
	}

	top, height := l.detailTop(), l.detailHeight
	commandTop := top + height
	inRightPane := !l.wide || msg.X >= l.left
	inDetails := inRightPane && msg.Y >= top && msg.Y < commandTop
	inCommand := inRightPane && msg.Y >= commandTop && msg.Y < commandTop+l.commandHeight
	switch {
	case inCommand && m.mode != confirmMode:
		m.logView.SetYOffset(m.logView.YOffset() + delta)
	case inCommand || (inDetails && m.mode == outputMode && !m.commandFocused()):
		m.output.SetYOffset(m.output.YOffset() + delta)
	case inDetails && (m.mode == browseMode || m.mode == confirmMode || m.commandFocused()):
		_, _, lines := m.renderedSummary(l.right - 4)
		offset := detailScrollOffset(m.detailOffset, lines, height)
		m.detailOffset = detailScrollOffset(offset+delta, lines, height)
	case m.mode == browseMode && msg.X < l.left && msg.Y >= l.top && msg.Y < l.top+l.listHeight && len(m.visible) > 0:
		m.gPending = false
		height := m.table.Height()
		m.listOffset = min(max(0, m.listOffset+delta), max(0, len(m.visible)-height))
		cursor := min(max(m.table.Cursor(), m.listOffset), m.listOffset+height-1)
		m.table.SetCursor(cursor)
	}
}

func detailScrollOffset(offset, lines, height int) int {
	return min(max(0, offset), max(0, lines-(height-2)))
}
