package main

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

type page int

const (
	installedPage page = iota
	outdatedPage
	discoverPage
	servicesPage
	tapsPage
	maintenancePage
	pageCount
)

var pageNames = [...]string{"Installed", "Outdated", "Discover", "Services", "Taps", "Maintenance"}
var shortPageNames = [...]string{"Pkg", "Old", "Find", "Svc", "Tap", "Tool"}

type pageState struct {
	rows            []entry
	filter, query   string
	request         uint64
	loaded, loading bool
	err             error
}

type mode int

const (
	browseMode mode = iota
	inputMode
	actionMode
	confirmMode
	outputMode
)

type pageLoaded struct {
	page    page
	request uint64
	rows    []entry
	err     error
}

type outputLoaded struct {
	request uint64
	body    string
}

type commandFinished struct {
	args []string
	err  error
}

type model struct {
	brew                    string
	width, height           int
	page                    page
	pages                   [pageCount]pageState
	visible                 []entry
	table                   table.Model
	input                   textinput.Model
	output                  viewport.Model
	mode                    mode
	inputKind               inputKind
	previousFilter          string
	inputError              string
	pending                 action
	menu                    []action
	menuCursor              int
	outputTitle             string
	outputRequest, sequence uint64
	notice                  string
	running                 bool
}

func newModel(brew string) model {
	m := model{
		brew: brew, width: 80, height: 24,
		table: table.New(table.WithFocused(true), table.WithStyles(tableStyles())),
		input: textinput.New(), output: viewport.New(),
	}
	m.output.SoftWrap = true
	m.input.CharLimit = 1024
	m.input.Prompt = "› "
	for _, a := range maintenanceActions {
		m.pages[maintenancePage].rows = append(m.pages[maintenancePage].rows, entry{name: a.label})
	}
	m.pages[maintenancePage].loaded = true
	// Init can start this request without mutating its copy of the model.
	m.pages[installedPage].loading = true
	m.resize(80, 24)
	return m
}

func (m model) Init() tea.Cmd {
	return readPage(m.brew, installedPage, 0, "")
}

func readPage(brew string, p page, request uint64, query string) tea.Cmd {
	return func() tea.Msg {
		msg := pageLoaded{page: p, request: request}
		switch p {
		case installedPage:
			msg.rows, msg.err = installedEntries(brew)
		case outdatedPage:
			msg.rows, msg.err = outdatedEntries(brew)
		case discoverPage:
			msg.rows, msg.err = searchEntries(brew, query)
		case servicesPage:
			msg.rows, msg.err = serviceEntries(brew)
		case tapsPage:
			msg.rows, msg.err = tapEntries(brew)
		}
		for i := range msg.rows {
			row := &msg.rows[i]
			row.version = plainOutput(row.version)
			row.latest = plainOutput(row.latest)
			row.status = plainOutput(row.status)
			row.description = plainOutput(row.description)
		}
		slices.SortFunc(msg.rows, func(a, b entry) int {
			if order := strings.Compare(a.name, b.name); order != 0 {
				return order
			}
			return strings.Compare(a.kind, b.kind)
		})
		msg.rows = slices.CompactFunc(msg.rows, sameEntry)
		return msg
	}
}

func sameEntry(a, b entry) bool {
	return a.name == b.name && a.kind == b.kind
}

func (m *model) load(p page) tea.Cmd {
	state := &m.pages[p]
	if p == maintenancePage || (p == discoverPage && state.query == "") {
		return nil
	}
	m.sequence++
	state.request, state.loading = m.sequence, true
	return readPage(m.brew, p, state.request, state.query)
}

func (m *model) switchPage(p page) tea.Cmd {
	if m.page != p {
		m.page, m.mode = p, browseMode
		m.resize(m.width, m.height)
		m.syncTable(false)
	}
	state := m.pages[p]
	if !state.loading && !state.loaded {
		return m.load(p)
	}
	return nil
}

func (m *model) refresh() tea.Cmd {
	if m.pages[m.page].loading {
		return nil
	}
	if m.page == outdatedPage && !m.installedInventoryReady() && !m.pages[installedPage].loading {
		return tea.Batch(m.load(installedPage), m.load(outdatedPage))
	}
	return m.load(m.page)
}

func (m model) installedInventoryReady() bool {
	state := m.pages[installedPage]
	return state.loaded && state.err == nil
}

func (m *model) refreshAfterCommand() tea.Cmd {
	for _, p := range []page{installedPage, outdatedPage, servicesPage, tapsPage} {
		m.sequence++
		state := &m.pages[p]
		*state = pageState{filter: state.filter, request: m.sequence}
	}
	m.syncTable(true)
	if m.page == installedPage || m.page == discoverPage || m.page == maintenancePage {
		return m.load(installedPage)
	}
	return tea.Batch(m.load(installedPage), m.load(m.page))
}

func (m model) selected() (entry, bool) {
	position := m.table.Cursor()
	if position >= 0 && position < len(m.visible) {
		return m.visible[position], true
	}
	return entry{}, false
}

func (m *model) syncTable(keepSelection bool) {
	current, selected := m.selected()
	state := m.pages[m.page]
	var installed map[string]entry
	if m.page == discoverPage || m.page == outdatedPage {
		installed = make(map[string]entry)
		for _, row := range m.pages[installedPage].rows {
			installed[row.kind+"/"+row.name] = row
			if row.kind == cask && m.page == outdatedPage {
				token := row.name[strings.LastIndex(row.name, "/")+1:]
				installed[row.kind+"/"+token] = row
			}
		}
	}
	var rows []table.Row
	m.visible = m.visible[:0]
	cursor := 0
	filter := strings.ToLower(state.filter)
	for _, row := range state.rows {
		lookupName := row.name
		if row.inventoryName != "" {
			lookupName = row.inventoryName
		}
		if match, found := installed[row.kind+"/"+lookupName]; found {
			if m.page == discoverPage {
				match.name = row.name
				row = match
			} else {
				row.name, row.description = match.name, match.description
			}
		}
		fields := strings.Join([]string{row.name, row.kind, row.version, row.latest, row.status, row.description}, " ")
		if !strings.Contains(strings.ToLower(fields), filter) {
			continue
		}
		if keepSelection && selected && sameEntry(current, row) {
			cursor = len(rows)
		}
		m.visible = append(m.visible, row)
		rows = append(rows, m.tableRow(row))
	}
	m.table.SetRows(rows)
	m.table.SetCursor(cursor)
}

func (m *model) showOutput(title, body string) {
	m.outputRequest = 0
	m.mode, m.outputTitle = outputMode, title
	m.output.SetContent(body)
	m.output.GotoTop()
}

func (m *model) inspect(a action) tea.Cmd {
	title := showCommand(a.args)
	m.showOutput(a.label, title+"\n\nRunning…")
	m.sequence++
	m.outputRequest = m.sequence
	request, brew := m.sequence, m.brew
	return func() tea.Msg {
		output, stderr, err := readBrew(brew, a.args...)
		parts := []string{title}
		if output != "" {
			parts = append(parts, output)
		}
		if stderr != "" {
			parts = append(parts, stderr)
		}
		if err != nil {
			parts = append(parts, err.Error())
		} else if output == "" && stderr == "" {
			parts = append(parts, "Command completed with no output.")
		}
		return outputLoaded{request, strings.Join(parts, "\n\n")}
	}
}

func (m *model) runConfirmed() tea.Cmd {
	args := m.pending.args
	m.running = true
	m.mode = browseMode
	m.notice = "Running " + showCommand(args) + "…"
	return tea.ExecProcess(exec.Command(m.brew, args...), func(err error) tea.Msg {
		return commandFinished{args: args, err: err}
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case pageLoaded:
		state := &m.pages[msg.page]
		if state.request == msg.request {
			state.rows, state.err, state.loaded, state.loading = msg.rows, msg.err, true, false
			if m.page == msg.page || (msg.page == installedPage && (m.page == discoverPage || m.page == outdatedPage)) {
				m.syncTable(true)
			}
		}
	case outputLoaded:
		if m.mode == outputMode && msg.request == m.outputRequest {
			m.output.SetContent(msg.body)
			m.output.GotoTop()
		}
	case commandFinished:
		m.running = false
		m.notice = "Completed  " + showCommand(msg.args)
		if msg.err != nil {
			m.notice = plainOutput(fmt.Sprintf("Failed  %s (%v)", showCommand(msg.args), msg.err))
		}
		cmd = m.refreshAfterCommand()
	case tea.KeyPressMsg:
		cmd = m.handleKey(msg)
	default:
		if m.mode == inputMode {
			m.input, cmd = m.input.Update(msg)
			m.applyFilter()
		}
	}
	return m, cmd
}

func (m *model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	if m.running {
		return nil
	}
	if key == "ctrl+c" || (!m.fitsTerminal() && key == "q") {
		return tea.Quit
	}
	if !m.fitsTerminal() {
		return nil
	}
	switch m.mode {
	case inputMode:
		switch key {
		case "esc":
			if m.inputKind == filterInput {
				m.pages[m.page].filter = m.previousFilter
				m.syncTable(true)
			}
			m.closeInput()
		case "enter":
			return m.submitInput()
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			m.applyFilter()
			return cmd
		}
	case actionMode:
		switch key {
		case "esc", "q":
			m.mode = browseMode
		case "up", "k":
			m.menuCursor = max(0, m.menuCursor-1)
		case "down", "j":
			m.menuCursor = min(len(m.menu)-1, m.menuCursor+1)
		case "enter":
			return m.choose(m.menu[m.menuCursor])
		}
	case confirmMode:
		switch key {
		case "y", "Y":
			return m.runConfirmed()
		case "esc", "n", "q":
			m.mode = browseMode
		default:
			var cmd tea.Cmd
			m.output, cmd = m.output.Update(msg)
			return cmd
		}
	case outputMode:
		if key == "esc" || key == "q" {
			m.mode = browseMode
		} else {
			var cmd tea.Cmd
			m.output, cmd = m.output.Update(msg)
			return cmd
		}
	default:
		return m.browseKey(msg)
	}
	return nil
}

func (m *model) applyFilter() {
	if m.inputKind == filterInput && m.pages[m.page].filter != m.input.Value() {
		m.pages[m.page].filter = m.input.Value()
		m.syncTable(true)
	}
}

func (m *model) browseKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	if len(key) == 1 && key[0] >= '1' && key[0] <= '6' {
		return m.switchPage(page(key[0] - '1'))
	}
	switch key {
	case "q", "esc":
		return tea.Quit
	case "tab", "right":
		return m.switchPage((m.page + 1) % pageCount)
	case "shift+tab", "left":
		return m.switchPage((m.page + pageCount - 1) % pageCount)
	case "?":
		m.showOutput("Keyboard help", helpText)
	case "S":
		return tea.Batch(m.switchPage(discoverPage), m.openInput(searchInput))
	case "/":
		if m.page == discoverPage {
			return m.openInput(searchInput)
		}
		return m.openInput(filterInput)
	case "F":
		return m.openInput(filterInput)
	case "R":
		return m.refresh()
	case "e":
		if err := m.pages[m.page].err; err != nil {
			m.showOutput("Homebrew read failed", err.Error())
		}
	case "a":
		if actions := m.actions(); len(actions) > 0 {
			m.mode, m.menu, m.menuCursor = actionMode, actions, 0
		}
	default:
		actions := m.actions()
		if m.page == maintenancePage {
			if key == "enter" && len(actions) == 1 {
				return m.choose(actions[0])
			}
			for _, a := range maintenanceActions[:3] {
				if a.key == key {
					return m.choose(a)
				}
			}
		}
		for _, a := range actions {
			if a.key == key {
				return m.choose(a)
			}
		}
		var cmd tea.Cmd
		m.table, cmd = m.table.Update(msg)
		return cmd
	}
	return nil
}
