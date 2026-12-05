package main

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	minTerminalWidth  = 44
	minTerminalHeight = 14
)

var (
	accent   = lipgloss.Color("37")
	gold     = lipgloss.Color("178")
	border   = lipgloss.Color("244")
	heading  = lipgloss.NewStyle().Bold(true)
	hi       = heading.Foreground(accent)
	selected = heading.Foreground(lipgloss.Color("231")).Background(lipgloss.Color("23"))
)

const helpText = `Navigate

  1–6, Tab, Shift+Tab   Switch tabs
  ↑/k, ↓/j              Move
  PgUp/PgDn, g/G        Page or jump in lists
  Enter                 Inspect selection or run a tool
  a                     Open available actions
  R                     Reload the current listing
  e                     Read a listing error
  /                     Filter a list or search Discover
  F                     Filter any list, including search results
  S                     Search the Homebrew catalog
  Esc                   Close the current view
  q, Ctrl+C             Quit from the main view

Package actions

  i   Install          u   Upgrade        d   Uninstall
  r   Reinstall        p   Pin/unpin      D   Dependencies
  w   Installed dependents (formulae)

Service and tap actions

  s   Start            x   Stop          r   Restart
  n   Add tap          d   Remove tap

Outdated and Maintenance

  m   Update Homebrew and taps
  U   Upgrade all       v   Preview upgrades

Use y to confirm a command or Esc to cancel.`

func tableStyles() table.Styles {
	return table.Styles{
		Header:   hi,
		Cell:     lipgloss.NewStyle(),
		Selected: selected,
	}
}

type layout struct {
	left, right, listHeight, detailHeight int
	wide                                  bool
}

func (m model) layout() layout {
	height := max(minTerminalHeight, m.height) - 4
	width := max(minTerminalWidth, m.width)
	if width >= 76 {
		left := width * 45 / 100
		return layout{left, width - left, height, height, true}
	}
	list := (height + 1) / 2
	return layout{width, width, list, height - list, false}
}

func (m *model) resize(width, height int) {
	m.width, m.height = width, height
	layout := m.layout()
	listWidth := layout.left - 4
	first := "Package"
	second := "Type"
	switch m.page {
	case servicesPage:
		first, second = "Service", "Status"
	case tapsPage:
		first, second = "Tap", ""
	case maintenancePage:
		first, second = "Command", ""
	}
	var columns []table.Column
	if second == "" {
		columns = []table.Column{{Title: first, Width: listWidth}}
	} else {
		secondWidth := 10
		columns = []table.Column{{Title: first, Width: listWidth - secondWidth}, {Title: " " + second, Width: secondWidth}}
	}
	m.table.SetColumns(columns)
	m.table.SetWidth(listWidth)
	m.table.SetHeight(max(2, layout.listHeight-3))
	m.table.SetCursor(m.table.Cursor())
	m.input.SetWidth(layout.right - 7)
	detailHeight := layout.detailHeight
	if !layout.wide {
		detailHeight += layout.listHeight
	}
	m.output.SetWidth(layout.right - 4)
	m.output.SetHeight(detailHeight - 3)
}

func (m model) tableRow(row entry) table.Row {
	switch m.page {
	case servicesPage:
		return table.Row{row.name, " " + row.status}
	case tapsPage, maintenancePage:
		return table.Row{row.name}
	default:
		kind := row.kind
		if row.pinned {
			kind += " •"
		} else if m.page == discoverPage && row.installed {
			kind += " ✓"
		}
		return table.Row{row.name, " " + kind}
	}
}

func (m model) View() tea.View {
	screen := tea.NewView(m.render())
	screen.AltScreen = true
	return screen
}

func (m model) fitsTerminal() bool {
	return m.width >= minTerminalWidth && m.height >= minTerminalHeight
}

func (m model) render() string {
	if !m.fitsTerminal() {
		message := fmt.Sprintf("Resize to %d×%d · q quit", minTerminalWidth, minTerminalHeight)
		return ansi.Truncate(message, m.width, "…")
	}
	layout := m.layout()
	top := heading.Foreground(gold).Render(" BREWDECK ") + " Homebrew package manager"
	labels := pageNames
	if m.width < 76 {
		labels = shortPageNames
	}
	var tabs []string
	for i, label := range labels {
		tab := fmt.Sprintf("%d %s", i+1, label)
		if page(i) == m.page {
			tab = selected.Render("[" + tab + "]")
		} else {
			tab = " " + tab + " "
		}
		tabs = append(tabs, tab)
	}

	listTitle, list := m.listView()
	detailHeight := layout.detailHeight
	if !layout.wide && m.mode != browseMode {
		detailHeight += layout.listHeight
	}
	detailTitle, detail := m.detailView(layout.right-4, detailHeight-3)
	right := panel(detailTitle, detail, layout.right, detailHeight, m.mode != browseMode)
	left := panel(listTitle, list, layout.left, layout.listHeight, m.mode == browseMode)

	body := right
	switch {
	case layout.wide:
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	case m.mode == browseMode:
		body = left + "\n" + right
	}

	notice := m.notice
	if err := m.pages[m.page].err; err != nil {
		notice = "Homebrew reported an error · e details · R retry"
	} else if m.pages[m.page].loading {
		notice = "Loading " + strings.ToLower(pageNames[m.page]) + "…  " + notice
	}
	keys := "a actions  S search  R reload  ? help  q quit"
	if m.width < 48 {
		keys = "a actions  S search  ? help  q quit"
	}
	switch m.mode {
	case inputMode:
		keys = "Enter apply  Esc cancel"
	case actionMode:
		keys = "↑/↓ select  Enter choose  Esc back"
	case confirmMode:
		keys = "y run  n/Esc cancel  ↑/↓ scroll"
	case outputMode:
		keys = "↑/↓ scroll  PgUp/PgDn page  Esc back"
	}
	return strings.Join([]string{top, strings.Join(tabs, ""), body, " " + ansi.Truncate(notice, m.width-1, "…"), " " + hi.Render(ansi.Truncate(keys, m.width-1, "…"))}, "\n")
}

func panel(title, body string, width, height int, active bool) string {
	color := border
	if active {
		color = accent
	}
	heading := heading.Foreground(color).Render(ansi.Truncate(title, width-4, "…"))
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width-4, "…")
	}
	lines = lines[:min(len(lines), height-3)]
	return lipgloss.NewStyle().Width(width).Height(height).Padding(0, 1).
		Border(lipgloss.RoundedBorder()).BorderForeground(color).Render(heading + "\n" + strings.Join(lines, "\n"))
}

func (m model) listView() (string, string) {
	state := m.pages[m.page]
	title := fmt.Sprintf("%s · %d", pageNames[m.page], len(m.visible))
	if state.filter != "" {
		title += " / " + state.filter
	} else if m.page == discoverPage && state.query != "" {
		title += " / " + state.query
	}
	switch {
	case len(m.visible) > 0:
		return title, m.table.View()
	case state.loading:
		return title, "Loading…"
	case state.err != nil:
		return title, "Press e for error details."
	case m.page == discoverPage && state.query == "":
		return title, "Press / to search."
	case state.filter != "":
		return title, "No rows match the filter."
	case m.page == outdatedPage:
		return title, "No outdated packages."
	default:
		return title, "No entries."
	}
}

func (m model) detailView(width, height int) (string, string) {
	switch m.mode {
	case outputMode, confirmMode:
		return fmt.Sprintf("%s · %d%%", m.outputTitle, int(m.output.ScrollPercent()*100)), m.output.View()
	case inputMode:
		var title string
		switch m.inputKind {
		case filterInput:
			title = "Filter " + strings.ToLower(pageNames[m.page])
		case searchInput:
			title = "Search formulae and casks"
		default:
			title = m.pending.label
		}
		return title, m.input.View() + "\n" + lipgloss.Wrap(m.inputError, width, "")
	case actionMode:
		start := max(0, m.menuCursor-height+1)
		var lines []string
		for i := start; i < min(len(m.menu), start+height); i++ {
			a := m.menu[i]
			label := "  " + a.label
			if a.key != "" {
				label += "  [" + a.key + "]"
			}
			if i == m.menuCursor {
				label = selected.Render("› " + label[2:])
			}
			lines = append(lines, label)
		}
		return fmt.Sprintf("Actions · %d/%d", m.menuCursor+1, len(m.menu)), strings.Join(lines, "\n")
	default:
		return m.summary(width)
	}
}

func (m model) summary(width int) (string, string) {
	row, ok := m.selected()
	if !ok {
		switch m.page {
		case discoverPage:
			return "Discover", lipgloss.Wrap("Search for a formula or cask with /. Use a to install by name.", width, "")
		case tapsPage:
			return "Taps", "Press n to add a tap."
		case outdatedPage:
			return "Updates", lipgloss.Wrap("Press a for Homebrew update and upgrade commands.", width, "")
		default:
			return "Details", ""
		}
	}
	lines := []string{heading.Render(row.name)}
	if row.kind != "" {
		status := row.kind
		if row.pinned {
			status += " · pinned"
		} else if row.installed {
			status += " · installed"
		}
		if row.status != "" {
			status += " · " + row.status
		}
		lines = append(lines, status)
	}
	if row.version != "" {
		lines = append(lines, "Installed  "+row.version)
	}
	if row.latest != "" {
		lines = append(lines, "Available  "+row.latest)
	}
	if row.description != "" {
		lines = append(lines, row.description)
	}
	lines = append(lines, "")
	if m.page == maintenancePage {
		lines = append(lines, "Enter choose command")
	} else if m.page == outdatedPage && row.kind == cask && !m.installedInventoryReady() {
		lines = append(lines, "R reload installed inventory to enable cask actions.")
	} else {
		lines = append(lines, "Enter details  ·  a actions")
	}
	return "Details", lipgloss.Wrap(strings.Join(lines, "\n"), width, "")
}
