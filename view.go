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

  h/l, 1–6, Tab        Switch tabs
  j/k, ↑/↓             Move or scroll
  Ctrl+u / Ctrl+d      Move half a page
  gg / G               Jump to start or end
  Enter                Inspect a row or open a Maintenance command
  /                    Filter the list or search Discover
  S                    Search the Homebrew catalog from any tab
  F                    Filter the current list, including search results
  R                    Reload the current listing
  e                    Read a listing error
  h, Esc, q            Leave command output
  q, Ctrl+C            Quit from the main view

The footer shows the shortcuts for the current tab and selection.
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

func (m model) layout(footerRows int) layout {
	height := max(minTerminalHeight, m.height) - 3 - footerRows
	width := max(minTerminalWidth, m.width)
	if width >= 76 {
		left := width * 45 / 100
		return layout{left, width - left, height, height, true}
	}
	if height < 9 {
		return layout{width, width, height, 0, false}
	}
	list := (height + 1) / 2
	return layout{width, width, list, height - list, false}
}

func (m *model) resize(width, height int) {
	m.width, m.height = width, height
	layout := m.layout(len(m.footer()))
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
	footer := m.footer()
	layout := m.layout(len(footer))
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

	var body string
	if layout.wide || m.mode == browseMode {
		listTitle, list := m.listView()
		body = panel(listTitle, list, layout.left, layout.listHeight, m.mode == browseMode)
	}
	detailHeight := layout.detailHeight
	if !layout.wide && m.mode != browseMode {
		detailHeight += layout.listHeight
	}
	if detailHeight > 0 {
		detailTitle, detail := m.detailView(layout.right - 4)
		right := panel(detailTitle, detail, layout.right, detailHeight, m.mode != browseMode)
		switch {
		case layout.wide:
			body = lipgloss.JoinHorizontal(lipgloss.Top, body, right)
		case body == "":
			body = right
		default:
			body += "\n" + right
		}
	}

	notice := m.notice
	if err := m.pages[m.page].err; err != nil {
		notice = "Homebrew reported an error · e details · R retry"
	} else if m.pages[m.page].loading {
		notice = "Loading " + strings.ToLower(pageNames[m.page]) + "…  " + notice
	}
	screen := []string{top, strings.Join(tabs, ""), body, " " + ansi.Truncate(notice, m.width-1, "…")}
	return strings.Join(append(screen, footer...), "\n")
}

func (m model) footer() []string {
	var keys []shortcut
	switch m.mode {
	case inputMode:
		keys = []shortcut{{"Enter", "apply"}, {"Esc", "cancel"}}
	case confirmMode:
		keys = []shortcut{{"y", "run"}, {"n/Esc", "cancel"}, {"j/k", "scroll"}, {"gg/G", "ends"}}
	case outputMode:
		keys = []shortcut{{"j/k", "scroll"}, {"Ctrl+u/d", "page"}, {"gg/G", "ends"}, {"h/Esc", "back"}}
	default:
		for _, action := range m.actions() {
			keys = append(keys, action.shortcut)
		}
		keys = append(keys, shortcut{"h/l", "tabs"}, shortcut{"j/k", "move"}, shortcut{"gg/G", "ends"},
			shortcut{"Ctrl+u/d", "page"})
		if m.page == discoverPage {
			keys = append(keys, shortcut{"/", "search"}, shortcut{"F", "filter"})
		} else {
			keys = append(keys, shortcut{"/", "filter"}, shortcut{"S", "search"})
		}
		if m.page != maintenancePage {
			keys = append(keys, shortcut{"R", "reload"})
		}
		if m.pages[m.page].err != nil {
			keys = append(keys, shortcut{"e", "error"})
		}
		keys = append(keys, shortcut{"?", "help"}, shortcut{"q", "quit"})
	}

	width := max(minTerminalWidth, m.width)
	var lines []string
	line, used := " ", 1
	for _, binding := range keys {
		if binding.key == "enter" {
			binding.key = "Enter"
		}
		size := len(binding.key) + 1 + len(binding.hint)
		switch {
		case used+2+size > width && used > 1:
			lines = append(lines, line)
			line, used = " ", 1
		case used > 1:
			line += "  "
			used += 2
		}
		line += hi.Render(binding.key) + " " + binding.hint
		used += size
	}
	return append(lines, line)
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
		return title, "Search the Homebrew catalog."
	case state.filter != "":
		return title, "No rows match the filter."
	case m.page == outdatedPage:
		return title, "No outdated packages."
	default:
		return title, "No entries."
	}
}

func (m model) detailView(width int) (string, string) {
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
	default:
		return m.summary(width)
	}
}

func (m model) summary(width int) (string, string) {
	row, ok := m.selected()
	if !ok {
		return "Details", ""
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
	if m.page == outdatedPage && row.kind == cask && !m.installedInventoryReady() {
		lines = append(lines, "", "Reload the installed inventory to manage this cask.")
	}
	return "Details", lipgloss.Wrap(strings.Join(lines, "\n"), width, "")
}
