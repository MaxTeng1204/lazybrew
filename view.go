package main

import (
	"fmt"
	"slices"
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

  Tab / Shift+Tab      Next or previous tab
  ←/→, h/l, 1–6         Switch tabs
  ↑/↓, j/k              Move or scroll
  PgUp / PgDn          Move a page
  Ctrl+u / Ctrl+d      Move half a page
  Home / End, gg / G    Jump to start or end
  Enter                Inspect a row or open a Maintenance command
  Left click           Switch tabs, select rows, or focus a pane
  Mouse wheel          Scroll the list, details, or command output under the pointer
  /                    Filter the current list on any tab
  Ctrl+F               Search the Homebrew catalog from any tab
  Ctrl+R               Reload the current listing
  ?                    Open or close keyboard help
  e                    Read a listing error
  Esc, h, q            Leave command output
  q, Ctrl+C            Quit from the main view

The footer shows common actions; this help includes every action for the selection.
Use y to confirm a command or Esc to cancel.
Commands run below Details. Type responses and press Enter to send them.
While running, Ctrl+C interrupts and PgUp/PgDn or Home/End scroll the output.
Esc closes the pane after completion.`

func (m model) keyboardHelp() string {
	lines := []string{pageNames[m.page] + " actions", ""}
	for _, a := range m.actions() {
		lines = append(lines, fmt.Sprintf("  %-20s %s", a.keyLabel(), a.label))
	}
	return strings.Join(lines, "\n") + "\n\n" + helpText
}

func (m model) helpSize() (width, height int) {
	return min(80, max(minTerminalWidth, m.width)-4), min(32, max(minTerminalHeight, m.height)-2)
}

func tableStyles() table.Styles {
	return table.Styles{
		Header:   hi,
		Cell:     lipgloss.NewStyle(),
		Selected: selected,
	}
}

type layout struct {
	left, right, listHeight, detailHeight int
	commandHeight                         int
	wide                                  bool
}

func (m model) layout(footerRows int) layout {
	height := max(minTerminalHeight, m.height) - 3 - footerRows
	width := max(minTerminalWidth, m.width)
	command := m.commandPane && (m.mode == outputMode || m.mode == confirmMode)
	l := layout{left: width, right: width, listHeight: height}
	if width >= 76 {
		l.wide = true
		l.left = width * 45 / 100
		l.right = width - l.left
		l.detailHeight = height
	} else if command {
		l.listHeight = max(5, (height+1)/3)
		l.detailHeight = height - l.listHeight
	} else if height >= 9 {
		l.listHeight = (height + 1) / 2
		l.detailHeight = height - l.listHeight
	}
	if command {
		l.commandHeight = l.detailHeight / 2
		if l.detailHeight < 8 {
			// Each pane needs four rows to display a title and one line of content.
			l.commandHeight = l.detailHeight
		}
		l.detailHeight -= l.commandHeight
	}
	return l
}

func (l layout) showsList(mode mode) bool {
	return l.wide || mode == browseMode || l.commandHeight > 0
}

func (l layout) detailBounds(mode mode) (top, height int) {
	if l.wide {
		return 2, l.detailHeight
	}
	if !l.showsList(mode) {
		return 2, l.listHeight + l.detailHeight
	}
	return 2 + l.listHeight, l.detailHeight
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
	m.keepSelectionVisible()
	m.input.SetWidth(layout.right - 7)
	_, outputHeight := layout.detailBounds(outputMode)
	m.output.SetWidth(layout.right - 4)
	if layout.commandHeight > 0 {
		outputHeight = layout.commandHeight
	}
	m.output.SetHeight(outputHeight - 3)
	if m.mode == helpMode {
		width, height := m.helpSize()
		m.output.SetWidth(width - 4)
		m.output.SetHeight(height - 5)
	}
	if m.command != nil {
		if err := m.command.resize(m.output.Width(), m.output.Height()); err != nil {
			m.notice = plainOutput(fmt.Sprintf("Could not resize command terminal: %v", err))
		}
	}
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
	screen.MouseMode = tea.MouseModeCellMotion
	return screen
}

func (m model) fitsTerminal() bool {
	return m.width >= minTerminalWidth && m.height >= minTerminalHeight
}

func (m model) tabs() []string {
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
	return tabs
}

func (m model) render() string {
	if !m.fitsTerminal() {
		message := fmt.Sprintf("Resize to %d×%d · q quit", minTerminalWidth, minTerminalHeight)
		return ansi.Truncate(message, m.width, "…")
	}
	if m.mode == helpMode {
		background := m
		background.mode = browseMode
		width, height := m.helpSize()
		title := fmt.Sprintf("Keybindings · %s · %d%%", pageNames[m.page], int(m.output.ScrollPercent()*100))
		popup := panel(title, m.output.View()+"\n\n"+hi.Render("↑/↓")+" scroll · "+hi.Render("Esc/q/?")+" close", width, height, true)
		return lipgloss.NewCompositor(
			lipgloss.NewLayer(background.render()),
			lipgloss.NewLayer(popup).X((m.width-width)/2).Y((m.height-height)/2).Z(1),
		).Render()
	}
	footer := m.footer()
	layout := m.layout(len(footer))
	top := heading.Foreground(gold).Render(" BREWDECK ") + " Homebrew package manager"

	var body string
	if layout.showsList(m.mode) {
		listTitle, list := m.listView()
		body = panel(listTitle, list, layout.left, layout.listHeight, m.mode == browseMode)
	}
	_, detailHeight := layout.detailBounds(m.mode)
	var right string
	if detailHeight > 0 {
		detailTitle, detail := m.detailView(layout, detailHeight)
		right = panel(detailTitle, detail, layout.right, detailHeight, m.mode != browseMode && layout.commandHeight == 0)
	}
	if layout.commandHeight > 0 {
		title := "Command · " + m.outputTitle
		if m.running {
			title += " · Running"
		}
		command := panel(title, m.output.View(), layout.right, layout.commandHeight, true)
		if right != "" {
			right += "\n"
		}
		right += command
	}
	switch {
	case right == "":
	case layout.wide:
		body = lipgloss.JoinHorizontal(lipgloss.Top, body, right)
	case body == "":
		body = right
	default:
		body += "\n" + right
	}

	notice := m.notice
	if err := m.pages[m.page].err; err != nil {
		notice = "Homebrew reported an error · e details · Ctrl+R retry"
	} else if m.pages[m.page].loading {
		notice = "Loading " + strings.ToLower(pageNames[m.page]) + "…  " + notice
	}
	screen := []string{top, strings.Join(m.tabs(), ""), body, " " + ansi.Truncate(notice, m.width-1, "…")}
	return strings.Join(append(screen, footer...), "\n")
}

func (m model) footer() []string {
	var keys []shortcut
	var groups [][]shortcut
	switch m.mode {
	case inputMode:
		keys = []shortcut{{"Enter", "apply"}, {"Esc", "cancel"}}
	case confirmMode:
		keys = []shortcut{{"y", "run"}, {"n/Esc", "cancel"}, {"↑/↓", "scroll"}}
	case outputMode:
		if m.running {
			keys = []shortcut{{"Enter", "send"}, {"Ctrl+C", "stop"}, {"PgUp/Dn", "scroll"}}
		} else {
			keys = []shortcut{{"↑/↓", "scroll"}, {"PgUp/Dn", "page"}, {"Esc", "back"}}
		}
	default:
		for _, action := range m.actions() {
			if m.page == maintenancePage && action.key != "enter" {
				continue
			}
			switch action.key {
			case "d", "D", "R", "L", "X", "I", "C", "m", "v":
				continue
			}
			keys = append(keys, action.shortcut)
		}
		if len(keys) > 0 {
			groups = append(groups, keys)
		}
		keys = []shortcut{{"Tab", "tabs"}, {"↑/↓", "move"}, {"/", "filter"}, {"Ctrl+F", "search"}}
		if m.page != maintenancePage {
			keys = append(keys, shortcut{"Ctrl+R", "reload"})
		}
		if m.pages[m.page].err != nil {
			keys = append(keys, shortcut{"e", "error"})
		}
		keys = append(keys, shortcut{"?", "help"}, shortcut{"q", "quit"})
	}
	groups = append(groups, keys)

	width := max(minTerminalWidth, m.width)
	var lines []string
	for _, group := range groups {
		line, used := " ", 1
		for _, binding := range group {
			key := binding.keyLabel()
			size := ansi.StringWidth(key + " " + binding.hint)
			switch {
			case used+2+size > width && used > 1:
				lines = append(lines, line)
				line, used = " ", 1
			case used > 1:
				line += "  "
				used += 2
			}
			line += hi.Render(key) + " " + binding.hint
			used += size
		}
		lines = append(lines, line)
	}
	return lines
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
		view := m.table
		end := min(len(m.visible), m.listOffset+m.table.Height())
		view.SetRows(m.table.Rows()[m.listOffset:end])
		view.SetCursor(m.table.Cursor() - m.listOffset)
		return title, view.View()
	case state.loading:
		return title, "Loading…"
	case state.err != nil:
		return title, "Press e for error details."
	case m.page == discoverPage && state.query == "":
		return title, "Ctrl+F to search the catalog."
	case state.filter != "":
		return title, "No rows match the filter."
	case m.page == outdatedPage:
		return title, "No outdated packages."
	default:
		return title, "No entries."
	}
}

func (m model) detailView(l layout, height int) (string, string) {
	width := l.right - 4
	switch {
	case l.commandHeight > 0 || m.mode == browseMode:
		title, body := m.summary(width)
		lines := strings.Split(body, "\n")
		offset := detailScrollOffset(m.detailOffset, len(lines), height)
		return title, strings.Join(lines[offset:], "\n")
	case m.mode == inputMode:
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
		return fmt.Sprintf("%s · %d%%", m.outputTitle, int(m.output.ScrollPercent()*100)), m.output.View()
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
	if details := row.details; details != nil {
		if details.unavailable {
			lines = append(lines, "Package metadata unavailable · Enter for brew info")
		}
		for _, field := range []struct{ label, value string }{
			{"License", details.License},
			{"Homepage", details.Homepage},
			{"Tap", details.Tap},
			{"Dependencies", strings.Join(slices.Concat(details.Dependencies, details.DependsOn.Formula, details.DependsOn.Cask), ", ")},
			{"Build dependencies", strings.Join(details.BuildDependencies, ", ")},
		} {
			if value := strings.TrimSpace(plainOutput(field.value)); value != "" {
				lines = append(lines, field.label+"  "+value)
			}
		}
		if caveats := strings.TrimSpace(plainOutput(details.Caveats)); caveats != "" {
			lines = append(lines, "", "Notes", caveats)
		}
	} else if m.page == discoverPage && !row.installed {
		lines = append(lines, "Loading package metadata…")
	}
	if m.page == outdatedPage && row.kind == cask && !m.installedInventoryReady() {
		lines = append(lines, "", "Reload the installed inventory to manage this cask.")
	}
	return "Details", lipgloss.Wrap(strings.Join(lines, "\n"), width, "")
}
