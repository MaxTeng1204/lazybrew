package gui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

const (
	minTerminalWidth  = 44
	minTerminalHeight = 14
	appHeading        = " LAZYBREW "
)

var heading = lipgloss.NewStyle().Bold(true)

const helpText = `Navigate

  Tab / Shift+Tab      Next or previous tab
  1–6                  Switch tabs from any pane
  ←/→, h/l             Move focus between the list, Details, and command log
  ↑/↓, j/k              Move or scroll
  PgUp / PgDn          Move a page
  Ctrl+u / Ctrl+d      Move half a page
  Home / End, gg / G    Jump to start or end
  Enter                Inspect a row or open a Maintenance command
  d                    Show the package dependency tree
  D                    Show installed dependents of a formula
  Left click           Focus search, switch tabs, select rows, or focus a pane
  Mouse wheel          Scroll the list, details, or command output under the pointer
  Ctrl+O               Focus Details
  o                    Focus the command log (Enter jumps to its fun fact's package)
  /                    Search Discover or filter the current list
  S                    Sort packages by name, type, installs, size, or update date
  T                    Choose a color theme
  H                    Open the selected package’s homepage
  B                    Open the selected package’s page on formulae.brew.sh
  Ctrl+F               Focus the Homebrew search bar from any tab
  Enter / Tab          Return to the list while searching
  Esc                  Clear the search or filter while editing
  Ctrl+R               Reload the current listing
  ?                    Open or close keyboard help
  e                    Read a listing error
  Esc, q               Leave command output
  q, Ctrl+C            Quit from the main view

The footer shows common actions; this help includes every action for the selection.
Use y to confirm a command or Esc to cancel.
The list shows Version (• pinned, ✓ installed in Discover), 30-day Installs and disk
Size (N/A when it cannot be read). Narrow panes drop Installs, then Size, then Version.
Commands run below Details. Type responses and press Enter to send them.
While running, Ctrl+C interrupts (press it again to force a stop) and PgUp/PgDn or
Home/End scroll the output.
Esc returns to browsing after completion.`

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

func (p palette) tableStyles() table.Styles {
	return table.Styles{
		Header:   heading.Foreground(p.info),
		Cell:     lipgloss.NewStyle(),
		Selected: p.selected,
	}
}

type layout struct {
	left, right, listHeight, detailHeight int
	commandHeight, top                    int
	wide                                  bool
}

func (m model) layout(footerRows int) layout {
	height := max(minTerminalHeight, m.height) - 3 - footerRows - m.searchHeight()
	width := max(minTerminalWidth, m.width)
	showList := m.mode == browseMode || m.mode == helpMode || m.mode == sortingMode || m.mode == themeMode || m.mode == confirmMode || m.commandFocused() || m.searchFocused()
	l := layout{left: width, right: width, detailHeight: height, top: 2 + m.searchHeight()}
	// Three stacked panes need space for borders, titles, and content.
	if width >= 76 || (showList && height < 13) {
		l.wide = true
		l.left = max(22, width*45/100)
		if width >= 76 {
			// The list carries the most information, so it gets two thirds of a normal-width screen.
			l.left = width * 2 / 3
		}
		l.right = width - l.left
		l.listHeight = height
	} else if showList {
		l.listHeight = max(5, (height+1)/3)
		l.detailHeight -= l.listHeight
	}
	l.commandHeight = l.detailHeight / 2
	l.detailHeight -= l.commandHeight
	return l
}

func (l layout) detailTop() int {
	if l.wide {
		return l.top
	}
	return l.top + l.listHeight
}

func (m *model) resize(width, height int) {
	m.width, m.height = width, height
	layout := m.layout(len(m.cachedFooter()))
	listWidth := layout.left - 4
	m.table.SetWidth(listWidth)
	columns := m.listColumns()
	tableColumns := make([]table.Column, len(columns))
	for i, column := range columns {
		tableColumns[i] = table.Column{Title: column.align(column.title), Width: column.width}
	}
	m.table.SetColumns(tableColumns)
	m.table.SetHeight(max(2, layout.listHeight-2))
	m.table.SetCursor(m.table.Cursor())
	m.keepSelectionVisible()
	if m.searchFocused() {
		m.input.SetWidth(width - 4 - len(m.input.Prompt))
	} else {
		m.input.SetWidth(layout.right - 7)
	}
	outputHeight := layout.detailHeight
	m.output.SetWidth(layout.right - 4)
	if m.mode == confirmMode {
		outputHeight = layout.commandHeight
	}
	m.output.SetHeight(outputHeight - 2)
	if m.mode == helpMode {
		width, height := m.helpSize()
		m.output.SetWidth(width - 4)
		m.output.SetHeight(height - 4)
	}
	follow := m.running && m.logView.AtBottom()
	m.logView.SetWidth(layout.right - 4)
	m.logView.SetHeight(layout.commandHeight - 2)
	if follow {
		m.logView.GotoBottom()
	}
	if m.command != nil {
		if err := m.command.resize(m.logView.Width(), m.logView.Height()); err != nil {
			m.notice = commands.PlainOutput(fmt.Sprintf("Could not resize command terminal: %v", err))
		}
	}
}

type columnKind int

const (
	nameColumn columnKind = iota
	statusColumn
	versionColumn
	installsColumn
	sizeColumn
	updatedColumn
)

type listColumn struct {
	kind  columnKind
	title string
	width int
}

// minNameWidth is the room the name keeps before an optional column is dropped.
const minNameWidth = 16

// listColumns depends only on the page and the list width, so rows built from it always match the header.
func (m model) listColumns() []listColumn {
	width := m.table.Width()
	title := "  Package"
	switch m.page {
	case servicesPage:
		if width >= 24 {
			return []listColumn{{nameColumn, "  Service", width - 10}, {statusColumn, " Status", 10}}
		}
		title = "  Service"
	case tapsPage:
		title = "  Tap"
	case maintenancePage:
		title = "  Command"
	default:
		// Kept in priority order (Version, Updated, Size, Installs); a narrow pane drops the last ones first.
		// Updated needs an install receipt, so it only appears for installed packages.
		optional := []listColumn{{versionColumn, " Version", 12}}
		if m.page == installedPage || m.page == outdatedPage {
			optional = append(optional, listColumn{updatedColumn, " Updated", 16}) // Wider than its text so the date sits further left, clear of Version.
		}
		optional = append(optional, listColumn{sizeColumn, " Size", 11}, listColumn{installsColumn, " Installs (30d)", 15})
		kept := map[columnKind]listColumn{}
		used := 0
		for _, column := range optional {
			if width-used-column.width >= minNameWidth {
				kept[column.kind] = column
				used += column.width
			}
		}
		columns := []listColumn{{nameColumn, title, width - used}}
		for _, kind := range []columnKind{updatedColumn, versionColumn, installsColumn, sizeColumn} {
			if column, ok := kept[kind]; ok {
				columns = append(columns, column)
			}
		}
		return columns
	}
	return []listColumn{{nameColumn, title, width}}
}

// align right-aligns number columns so their units line up whatever the digits.
func (c listColumn) align(text string) string {
	if c.kind != installsColumn && c.kind != sizeColumn {
		return text
	}
	text = strings.TrimPrefix(text, " ")
	return " " + strings.Repeat(" ", max(0, c.width-1-ansi.StringWidth(text))) + text
}

// tableRows builds the cells for the given rows under the current columns.
func (m model) tableRows(visible []commands.Entry) []table.Row {
	columns := m.listColumns()
	rows := make([]table.Row, len(visible))
	for i, row := range visible {
		cells := make(table.Row, len(columns))
		for j, column := range columns {
			cells[j] = column.align(m.cell(column.kind, row))
			// A nested color reset would break the selected row's background.
			if i+m.listOffset == m.table.Cursor() {
				continue
			}
			switch {
			case column.kind == versionColumn && row.Pinned:
				cells[j] = heading.Foreground(m.theme.warning).Render(cells[j])
			case column.kind == versionColumn && m.page == discoverPage && row.Installed,
				column.kind == statusColumn && row.Status == "started":
				cells[j] = heading.Foreground(m.theme.success).Render(cells[j])
			case column.kind == statusColumn && row.Status == "error":
				cells[j] = heading.Foreground(m.theme.failure).Render(cells[j])
			}
		}
		rows[i] = cells
	}
	return rows
}

// Nerd Font glyphs: package, desktop, gear, repository, wrench.
func listIcon(row commands.Entry) string {
	switch row.Kind {
	case commands.Formula:
		return "\uf487"
	case commands.Cask:
		return "\uf108"
	case "Service":
		return "\uf013"
	case "Tap":
		return "\uf401"
	}
	return "\uf0ad"
}

func (m model) cell(kind columnKind, row commands.Entry) string {
	switch kind {
	case nameColumn:
		return listIcon(row) + " " + row.Name
	case statusColumn:
		return " " + row.Status
	case versionColumn:
		version := cmp.Or(row.Version, row.Latest, "-")
		switch {
		case row.Pinned:
			version = "• " + version
		case m.page == discoverPage && row.Installed:
			version = "✓ " + version
		}
		return " " + version
	case updatedColumn:
		if seconds, ok := m.installedTime(row); ok {
			return " " + time.Unix(seconds, 0).Format("2006-01-02")
		} else if m.timesLoading && row.Installed {
			return " …"
		}
		return " N/A"
	case installsColumn:
		text := "-"
		if count, ok := m.installCounts[row.Kind+"/"+row.Name]; ok {
			text = commands.FormatInstallCount(count)
		}
		if last := text[len(text)-1]; last >= '0' && last <= '9' || last == '-' {
			text += " " // Keep the slot after the number where k and M appear.
		}
		return " " + text
	}
	// The size of a package that is not installed cannot be measured.
	if kb, ok := m.installedSize(row); ok {
		return " " + commands.FormatSize(kb)
	} else if m.sizesLoading && row.Installed {
		return " …"
	}
	return " N/A"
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
			tab = m.theme.selected.Render("[" + tab + "]")
		} else {
			tab = " " + tab + " "
		}
		tabs = append(tabs, tab)
	}
	return tabs
}

func (m model) searchHeight() int {
	if m.height < 18 {
		return 1
	}
	return 3
}

func (m model) searchBar() string {
	title, placeholder := "Filter", "Filter this tab"
	value := m.pages[m.page].filter
	if m.page <= discoverPage {
		placeholder = "Search packages"
	}
	if m.page == discoverPage {
		title = "Search"
		value = m.pages[m.page].query
	}
	field := "/ " + value
	if m.searchFocused() {
		field = m.input.View()
	} else if value == "" {
		hint := lipgloss.NewStyle().Foreground(m.theme.border).Faint(m.theme.border == nil)
		field += hint.Render(placeholder)
	}
	height := m.searchHeight()
	if height == 1 {
		if m.searchFocused() {
			field = lipgloss.NewStyle().Underline(true).Render(field)
		}
		return ansi.Truncate(field, m.width, "…")
	}
	return m.panel(title, field, m.width, height, m.searchFocused())
}

func (m model) render() string {
	if !m.fitsTerminal() {
		sizeHint := fmt.Sprintf("Resize to %d×%d", minTerminalWidth, minTerminalHeight)
		message := sizeHint + " · q quit"
		if m.running {
			message = "Ctrl+C stop · " + sizeHint
		}
		return ansi.Truncate(message, m.width, "…")
	}
	if m.boot.active {
		return m.bootView()
	}
	if m.mode == helpMode {
		width, height := m.helpSize()
		title := fmt.Sprintf("Keybindings · %s · %d%%", pageNames[m.page], int(m.output.ScrollPercent()*100))
		help := m.panel(title, m.output.View()+"\n\n"+m.theme.shortcut().Render("↑/↓")+" scroll · "+m.theme.shortcut().Render("Esc/q/?")+" close", width, height, true)
		return m.overlay(m.scrollbar(help, viewportScroll(m.output)), width, height)
	}
	if m.mode == sortingMode {
		width, height := m.sortPopupSize()
		return m.overlay(m.sortPopup(), width, height)
	}
	if m.mode == themeMode {
		width, height := m.themePopupSize()
		return m.overlay(m.themePopup(), width, height)
	}
	footer := m.cachedFooter()
	layout := m.layout(len(footer))
	top := heading.Foreground(m.theme.title).Render(appHeading)

	detailTitle, detail, detailScroll := m.detailView(layout, layout.detailHeight)
	detailFocused := m.mode != browseMode && m.mode != confirmMode && !m.commandFocused() && !m.searchFocused()
	right := m.scrollbar(m.panel(detailTitle, detail, layout.right, layout.detailHeight, detailFocused), detailScroll)
	title, log := "Command log", ""
	var logScroll scroll
	switch {
	case m.mode == confirmMode:
		title += " · " + m.outputTitle
		log, logScroll = heading.Foreground(m.theme.warning).Render(m.output.View()), viewportScroll(m.output)
	case m.logTitle != "":
		title += " · " + m.logTitle
		log, logScroll = m.logView.View(), viewportScroll(m.logView)
	default:
		log = m.cachedEmptyLog()
	}
	if m.running {
		title += " · Running"
	}
	log = m.scrollbar(m.panel(title, log, layout.right, layout.commandHeight, m.mode == confirmMode || m.commandFocused()), logScroll)
	body := right + "\n" + log
	if layout.listHeight > 0 {
		listTitle, list := m.listView()
		left := m.scrollbar(m.panel(listTitle, list, layout.left, layout.listHeight, m.mode == browseMode),
			scroll{total: len(m.visible), offset: m.listOffset, visible: m.table.Height(), header: 1})
		if layout.wide {
			body = lipgloss.JoinHorizontal(lipgloss.Top, left, body)
		} else {
			body = left + "\n" + body
		}
	}

	notice := m.notice
	if m.searchFocused() && m.inputError != "" {
		notice = heading.Foreground(m.theme.failure).Render(m.inputError)
	} else if err := m.pages[m.page].err; err != nil {
		notice = heading.Foreground(m.theme.failure).Render("Homebrew reported an error · e details · Ctrl+R retry")
	} else if m.pages[m.page].loading {
		notice = "Loading " + strings.ToLower(pageNames[m.page]) + "…  " + notice
	}
	screen := []string{top, strings.Join(m.tabs(), ""), m.searchBar(), body, " " + ansi.Truncate(notice, m.width-1, "…")}
	return strings.Join(append(screen, footer...), "\n")
}

// overlay centers a popup over the browse view.
func (m model) overlay(popup string, width, height int) string {
	background := m
	background.mode = browseMode
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(background.render()),
		lipgloss.NewLayer(popup).X((m.width-width)/2).Y((m.height-height)/2).Z(1),
	).Render()
}

type footerKey struct {
	mode           mode
	inputKind      inputKind
	page           page
	width, height  int
	running        bool
	commandPane    bool
	emptyLogTitle  bool
	hasFactTarget  bool
	hasPageErr     bool
	installedReady bool
	selected       bool
	rowKind        string
	rowInstalled   bool
	rowPinned      bool
	themeVersion   uint64
}

type footerCache struct {
	valid bool
	key   footerKey
	lines []string
}

func (m model) currentFooterKey() footerKey {
	row, selected := m.selected()
	hasFactTarget := false
	if m.mode == outputMode && !m.running && m.commandFocused() && m.logTitle == "" {
		_, hasFactTarget = m.cachedFactTarget()
	}
	return footerKey{
		mode:           m.mode,
		inputKind:      m.inputKind,
		page:           m.page,
		width:          m.width,
		height:         m.height,
		running:        m.running,
		commandPane:    m.commandPane,
		emptyLogTitle:  m.logTitle == "",
		hasFactTarget:  hasFactTarget,
		hasPageErr:     m.pages[m.page].err != nil,
		installedReady: m.installedInventoryReady(),
		selected:       selected,
		rowKind:        row.Kind,
		rowInstalled:   row.Installed,
		rowPinned:      row.Pinned,
		themeVersion:   m.themeVersion,
	}
}

func (m *model) refreshFooterCache() {
	key := m.currentFooterKey()
	if m.footerCache.valid && m.footerCache.key == key {
		return
	}
	m.footerCache = footerCache{valid: true, key: key, lines: m.footer()}
}

func (m model) cachedFooter() []string {
	if m.footerCache.valid && m.footerCache.key == m.currentFooterKey() {
		return m.footerCache.lines
	}
	return m.footer()
}

func (m model) footer() []string {
	var keys []shortcut
	var groups [][]shortcut
	switch m.mode {
	case inputMode:
		keys = []shortcut{{"Enter", "apply"}, {"Esc", "cancel"}}
		if m.searchFocused() {
			keys = []shortcut{{"Enter/Tab", "browse"}, {"Esc", "clear"}}
		}
	case sortingMode:
		keys = []shortcut{{"↑/↓", "move"}, {"Enter", "apply"}, {"Esc", "close"}}
	case themeMode:
		keys = []shortcut{{"↑/↓", "preview"}, {"Enter", "apply"}, {"Esc", "cancel"}}
	case confirmMode:
		keys = []shortcut{{"y", "confirm"}, {"n/Esc", "cancel"}, {"↑/↓", "scroll"}}
	case outputMode:
		if m.running {
			keys = []shortcut{{"Enter", "send"}, {"Ctrl+C", "stop"}, {"PgUp/Dn", "scroll"}}
		} else {
			keys = []shortcut{{"↑/↓", "scroll"}, {"PgUp/Dn", "page"}, {"h/l", "pane"}, {"Esc", "back"}}
			if m.commandFocused() && m.logTitle == "" {
				if _, jump := m.cachedFactTarget(); jump {
					keys = []shortcut{{"Enter", "jump to package"}, {"h", "back"}, {"Esc", "close"}}
				}
			}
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
		hint := "filter"
		if m.page == discoverPage {
			hint = "search"
		}
		keys = []shortcut{{"Tab", "tabs"}, {"↑/↓", "move"}, {"l", "details"}, {"/", hint}}
		if m.sortable() {
			keys = append(keys, shortcut{"S", "sort"})
		}
		keys = append(keys, shortcut{"T", "theme"})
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
			line += m.theme.shortcut().Render(key) + " " + binding.hint
			used += size
		}
		lines = append(lines, line)
	}
	// Reserve three rows per pane: two borders and one content line.
	maxRows := max(minTerminalHeight, m.height) - 3 - m.searchHeight() - 2*3
	if len(lines) > maxRows {
		return append(lines[:maxRows-1], " "+m.theme.shortcut().Render("Tab")+" tabs  "+m.theme.shortcut().Render("↑/↓")+" move  "+m.theme.shortcut().Render("?")+" help  "+m.theme.shortcut().Render("q")+" quit")
	}
	return lines
}

func (m model) panel(title, body string, width, height int, active bool) string {
	color := m.theme.border
	if active {
		color = m.theme.accent
	}
	border := lipgloss.RoundedBorder()
	title = ansi.Truncate(title, width-6, "…")
	label := heading.Foreground(color).Render(title)
	edge := lipgloss.NewStyle().Foreground(color)
	top := edge.Render(border.TopLeft+border.Top) + " " + label + " " +
		edge.Render(strings.Repeat(border.Top, width-5-ansi.StringWidth(title))+border.TopRight)
	lines := strings.SplitN(body, "\n", height)
	lines = lines[:min(len(lines), height-2)]
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width-4, "…")
	}
	panel := lipgloss.NewStyle().Width(width).Height(height).Padding(0, 1).
		Border(border).BorderForeground(color).Render(strings.Join(lines, "\n"))
	_, rest, _ := strings.Cut(panel, "\n")
	return top + "\n" + rest
}

func (m model) listView() (string, string) {
	state := m.pages[m.page]
	title := fmt.Sprintf("%s · %d", pageNames[m.page], len(m.visible))
	if state.popular && state.query == "" {
		title += " popular"
	}
	if state.filter != "" {
		title += " / " + state.filter
	} else if m.page == discoverPage && state.query != "" {
		title += " / " + state.query
	}
	switch {
	case len(m.visible) > 0:
		view := m.table
		end := min(len(m.visible), m.listOffset+m.table.Height())
		view.SetRows(m.tableRows(m.visible[m.listOffset:end]))
		view.SetCursor(m.table.Cursor() - m.listOffset)
		return title, view.View()
	case state.loading:
		return title, "Loading…"
	case state.err != nil:
		return title, "Press e for error details."
	case m.page == discoverPage && state.query == "":
		return title, "No catalog search yet."
	case state.filter != "":
		return title, "No rows match the filter."
	case m.page == outdatedPage:
		return title, "No outdated packages."
	default:
		return title, "No entries."
	}
}

type summaryKey struct {
	themeVersion uint64
	selected     bool
	row          commands.Entry
	width        int
	page         page
	updated      int64
	hasTime      bool
	invReady     bool
}

type summaryCache struct {
	valid bool
	key   summaryKey
	title string
	body  string
	lines int
}

func (m model) currentSummaryKey(width int) summaryKey {
	row, selected := m.selected()
	var updated int64
	var hasTime bool
	if selected {
		updated, hasTime = m.installedTime(row)
	}
	return summaryKey{
		themeVersion: m.themeVersion,
		selected:     selected,
		row:          row,
		width:        width,
		page:         m.page,
		updated:      updated,
		hasTime:      hasTime,
		invReady:     m.installedInventoryReady(),
	}
}

func (m *model) refreshSummaryCache(width int) {
	key := m.currentSummaryKey(width)
	if m.summaryCache.valid && m.summaryCache.key == key {
		return
	}
	title, body := m.summary(width)
	m.summaryCache = summaryCache{
		valid: true,
		key:   key,
		title: title,
		body:  body,
		lines: strings.Count(body, "\n") + 1,
	}
}

func (m model) renderedSummary(width int) (title, body string, lines int) {
	if m.summaryCache.valid && m.summaryCache.key == m.currentSummaryKey(width) {
		return m.summaryCache.title, m.summaryCache.body, m.summaryCache.lines
	}
	title, body = m.summary(width)
	return title, body, strings.Count(body, "\n") + 1
}

func skipLines(s string, offset int) string {
	for offset > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			return ""
		}
		s = s[i+1:]
		offset--
	}
	return s
}

func (m model) detailView(l layout, height int) (string, string, scroll) {
	width := l.right - 4
	switch {
	case m.mode == browseMode || m.mode == confirmMode || m.commandFocused() || m.searchFocused():
		title, body, lines := m.renderedSummary(width)
		offset := detailScrollOffset(m.detailOffset, lines, height)
		return title, skipLines(body, offset), scroll{total: lines, offset: offset, visible: height - 2}
	case m.mode == inputMode:
		var title string
		switch m.inputKind {
		case filterInput:
			title = "Filter " + strings.ToLower(pageNames[m.page])
		default:
			title = m.pending.label
		}
		return title, m.input.View() + "\n" + heading.Foreground(m.theme.failure).Render(lipgloss.Wrap(m.inputError, width, "")), scroll{}
	default:
		return fmt.Sprintf("%s · %d%%", m.outputTitle, int(m.output.ScrollPercent()*100)), m.output.View(), viewportScroll(m.output)
	}
}

func (m model) summary(width int) (string, string) {
	row, ok := m.selected()
	if !ok {
		return "Details", ""
	}
	lines := []string{m.theme.highlight().Render(row.Name)}
	if row.Description != "" {
		lines = append(lines, row.Description)
	}
	var fields [][2]string
	if row.Kind != "" {
		status := row.Kind
		if row.Pinned {
			status += " · pinned"
		} else if row.Installed {
			status += " · installed"
		}
		if row.Status != "" {
			status += " · " + row.Status
		}
		fields = append(fields, [2]string{"Kind", status})
	}
	if row.Kind == commands.Formula && row.Installed && row.Details != nil {
		fields = append(fields, [2]string{"Reason", row.Details.InstallReason})
	}
	fields = append(fields, [2]string{"Installed", row.Version}, [2]string{"Available", row.Latest})
	if seconds, ok := m.installedTime(row); ok {
		fields = append(fields, [2]string{"Updated", time.Unix(seconds, 0).Format("2006-01-02")})
	}
	details := row.Details
	if details != nil {
		fields = append(fields,
			[2]string{"License", details.License},
			[2]string{"Homepage", details.Homepage},
			[2]string{"Tap", details.Tap},
			[2]string{"Depends on", strings.Join(slices.Concat(details.Dependencies, details.DependsOn.Formula, details.DependsOn.Cask), ", ")},
			[2]string{"Build deps", strings.Join(details.BuildDependencies, ", ")},
		)
	}
	n, labelWidth := 0, 0
	for _, f := range fields {
		f[1] = strings.TrimSpace(commands.PlainOutput(f[1]))
		if f[1] == "" {
			continue
		}
		fields[n] = f
		n++
		labelWidth = max(labelWidth, len(f[0]))
	}
	fields = fields[:n]
	if len(fields) > 0 {
		lines = append(lines, "")
	}
	labelStyle := lipgloss.NewStyle().Foreground(m.theme.info)
	for _, f := range fields {
		// Continuation lines hang under the value, not under the label.
		value := lipgloss.Wrap(f[1], max(width-labelWidth-2, 8), "")
		value = strings.ReplaceAll(value, "\n", "\n"+strings.Repeat(" ", labelWidth+2))
		if f[0] == "Installed" {
			value = lipgloss.NewStyle().Foreground(m.theme.success).Render(value)
		}
		pad := strings.Repeat(" ", labelWidth+2-len(f[0]))
		lines = append(lines, labelStyle.Render(f[0])+pad+value)
	}
	if row.Kind == commands.Formula && row.Installed {
		lines = append(lines, "", "D  "+installedDependentsLabel)
	}
	if details != nil {
		if details.Unavailable {
			lines = append(lines, "", heading.Foreground(m.theme.warning).Render("Package metadata unavailable · Enter for brew info"))
		}
		if caveats := strings.TrimSpace(commands.PlainOutput(details.Caveats)); caveats != "" {
			lines = append(lines, "", heading.Foreground(m.theme.warning).Render("Notes"), caveats)
		}
	} else if m.page == discoverPage && !row.Installed {
		lines = append(lines, "", "Loading package metadata…")
	}
	if m.page == outdatedPage && row.Kind == commands.Cask && !m.installedInventoryReady() {
		lines = append(lines, "", "Reload the installed inventory to manage this cask.")
	}
	return "Details", lipgloss.Wrap(strings.Join(lines, "\n"), width, "")
}

// inventorySummary fills the command log before any command has run.
func (m model) inventorySummary() string {
	state := m.pages[installedPage]
	if !m.installedInventoryReady() {
		return "No commands run yet."
	}
	var parts []string
	for _, kind := range []string{commands.Formula, commands.Cask} {
		var count, deps int
		var kb uint64
		var measured bool
		for _, row := range state.rows {
			if row.Kind != kind {
				continue
			}
			count++
			if row.Details != nil && row.Details.InstallReason == "Installed as a dependency" {
				deps++
			}
			if size, ok := m.installedSize(row); ok {
				kb, measured = kb+size, true
			}
		}
		if kind == commands.Formula {
			text := fmt.Sprintf("%d Formula", count)
			if count != 1 {
				text = fmt.Sprintf("%d Formulae", count)
			}
			if deps > 0 {
				text += fmt.Sprintf(" (incl. %d deps)", deps)
			}
			parts = append(parts, text+" installed")
		} else {
			noun := "Casks"
			if count == 1 {
				noun = "Cask"
			}
			parts = append(parts, fmt.Sprintf("%d %s installed", count, noun))
		}
		if measured {
			parts[len(parts)-1] += " taking " + commands.FormatSize(kb)
		}
	}
	return strings.Join(parts, "\n")
}

// scroll describes how much of a pane's content is on screen.
type scroll struct {
	total, offset, visible int
	header                 int // border rows under the title that stay fixed, such as a table header
}

func viewportScroll(v viewport.Model) scroll {
	return scroll{total: v.TotalLineCount(), offset: v.YOffset(), visible: v.VisibleLineCount()}
}

// scrollbar draws a rail and thumb over the right border of a rendered panel when its content does not fit.
func (m model) scrollbar(panel string, s scroll) string {
	lines := strings.Split(panel, "\n")
	track := len(lines) - 2 - s.header
	if s.visible <= 0 || s.total <= s.visible || track < 1 {
		return panel
	}
	size := min(track, max(1, track*s.visible/s.total))
	start := (track - size) * min(max(s.offset, 0), s.total-s.visible) / (s.total - s.visible)
	thumb := m.theme.highlight().Render("█")
	rail := lipgloss.NewStyle().Foreground(m.theme.border).Faint(m.theme.border == nil).Render("░")
	for i := range track {
		line := lines[1+s.header+i]
		cell := rail
		if i >= start && i < start+size {
			cell = thumb
		}
		lines[1+s.header+i] = ansi.Truncate(line, ansi.StringWidth(line)-1, "") + cell
	}
	return strings.Join(lines, "\n")
}
