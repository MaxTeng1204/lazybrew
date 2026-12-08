package gui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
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
	restoreSelection commands.Entry
	rows             []commands.Entry
	filter, query    string
	request          uint64
	loaded, loading  bool
	err              error
}

type mode int

const (
	browseMode mode = iota
	inputMode
	confirmMode
	outputMode
	helpMode
)

const discoverCacheLimit = 8

type discoverResult struct {
	query string
	rows  []commands.Entry
}

type installCountsLoaded struct {
	counts commands.InstallCounts
	err    error
}
type formulaSizeLoaded struct {
	name, size string
	generation uint64
}

// formulaSizeDue fires after the selection rests on a formula, so scrolling does not start a brew process per row.
type formulaSizeDue struct {
	name       string
	generation uint64
}

const formulaSizeDelay = 250 * time.Millisecond

type discoverSearchDue struct{ request uint64 }

type pageLoaded struct {
	page    page
	request uint64
	rows    []commands.Entry
	err     error
}

type detailsRequest struct {
	row     commands.Entry
	catalog uint64
	cancel  context.CancelFunc
}

type packageDetailsLoaded struct {
	request *detailsRequest
	details *commands.PackageDetails
	latest  string
}

// commandLogDue flushes output held back while a large log was refreshed recently.
type commandLogDue struct{}

const (
	// Past this size, re-measuring the whole log costs milliseconds per refresh.
	logThrottleSize    = 32 * 1024
	logRefreshInterval = 100 * time.Millisecond
)

type commandFinished struct {
	args []string
	err  error
}

type model struct {
	theme                 palette
	boot                  bootState
	brew                  string
	width, height         int
	page                  page
	pages                 [pageCount]pageState
	discoverCache         []discoverResult
	installCounts         commands.InstallCounts
	formulaSizes          map[string]string
	formulaSizesPending   map[string]bool
	formulaSizeGeneration uint64
	sizeDue               string
	countsFailed          bool
	searchCancel          context.CancelFunc
	interrupted           bool
	visible               []commands.Entry
	table                 table.Model
	input                 textinput.Model
	output                viewport.Model
	logView               viewport.Model
	listOffset            int
	detailOffset          int
	detailsRequest        *detailsRequest
	mode                  mode
	inputKind             inputKind
	inputError            string
	pending               action
	gPending              bool
	outputTitle           string
	logTitle              string
	sequence              uint64
	notice                string
	running               bool
	commandPane           bool
	command               *commandSession
	cancelCommand         context.CancelFunc
	commandInput          chan string
	commandLog            string
	logDirty, logFlushing bool
	logRefreshed          time.Time
	logCleaner            commandLogCleaner
}

func NewModel(brew string) model {
	m := model{
		brew: brew, width: 80, height: 24,
		table: table.New(table.WithFocused(true)),
		input: textinput.New(), output: viewport.New(), logView: viewport.New(),
	}
	m.table.KeyMap.HalfPageUp.SetKeys("ctrl+u")
	m.table.KeyMap.HalfPageDown.SetKeys("ctrl+d")
	m.output.SoftWrap = true
	m.logView.SoftWrap = true
	m.input.CharLimit = 1024
	m.input.Prompt = "› "
	m.setTheme(tea.BackgroundColorMsg{})
	for _, a := range maintenanceActions {
		m.pages[maintenancePage].rows = append(m.pages[maintenancePage].rows, commands.Entry{Name: a.label})
	}
	m.pages[maintenancePage].loaded = true
	// Init can start this request without mutating its copy of the model.
	m.pages[installedPage].loading = true
	m.boot = newBootState()
	m.resize(80, 24)
	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.boot.spinner.Tick, tea.Tick(bootThemeTimeout, func(time.Time) tea.Msg { return bootThemeExpired{} }), readPage(context.Background(), m.brew, installedPage, 0, ""), loadInstallCounts)
}

func loadInstallCounts() tea.Msg {
	counts, err := commands.ReadInstallCounts(context.Background())
	return installCountsLoaded{counts, err}
}

func (m *model) setTheme(background tea.BackgroundColorMsg) {
	m.theme = terminalPalette(background)
	m.table.SetStyles(m.theme.tableStyles())
	input := m.input.Styles()
	input.Focused.Prompt = m.theme.highlight()
	input.Focused.Placeholder = lipgloss.NewStyle().Foreground(m.theme.border)
	input.Cursor.Color = m.theme.accent
	m.input.SetStyles(input)
}

func readPage(ctx context.Context, brew string, p page, request uint64, query string) tea.Cmd {
	return func() tea.Msg {
		msg := pageLoaded{page: p, request: request}
		switch p {
		case installedPage:
			msg.rows, msg.err = commands.InstalledEntries(brew)
		case outdatedPage:
			msg.rows, msg.err = commands.OutdatedEntries(brew)
		case discoverPage:
			msg.rows, msg.err = commands.SearchEntries(ctx, brew, query)
		case servicesPage:
			msg.rows, msg.err = commands.ServiceEntries(brew)
		case tapsPage:
			msg.rows, msg.err = commands.TapEntries(brew)
		}
		for i := range msg.rows {
			row := &msg.rows[i]
			row.Version = commands.PlainOutput(row.Version)
			row.Latest = commands.PlainOutput(row.Latest)
			row.Status = commands.PlainOutput(row.Status)
			row.Description = commands.PlainOutput(row.Description)
		}
		slices.SortFunc(msg.rows, func(a, b commands.Entry) int {
			if order := strings.Compare(a.Name, b.Name); order != 0 {
				return order
			}
			return strings.Compare(a.Kind, b.Kind)
		})
		msg.rows = slices.CompactFunc(msg.rows, sameEntry)
		return msg
	}
}

func sameEntry(a, b commands.Entry) bool {
	return a.Name == b.Name && a.Kind == b.Kind
}

func (m *model) load(p page) tea.Cmd {
	state := &m.pages[p]
	if p == maintenancePage {
		return nil
	}
	m.sequence++
	state.request, state.loading = m.sequence, true
	ctx := context.Background()
	if p == discoverPage {
		m.cancelSearch()
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		m.searchCancel = cancel
	}
	return readPage(ctx, m.brew, p, state.request, state.query)
}

// cancelSearch stops the in-flight catalog search once a newer request replaces it.
func (m *model) cancelSearch() {
	if m.searchCancel != nil {
		m.searchCancel()
		m.searchCancel = nil
	}
}

func (m *model) searchDiscover() tea.Cmd {
	state := &m.pages[discoverPage]
	for _, result := range m.discoverCache {
		if result.query == state.query {
			m.cancelSearch()
			m.sequence++
			state.request, state.loaded, state.loading = m.sequence, true, false
			// Loading package details edits the displayed rows in place.
			state.rows = slices.Clone(result.rows)
			m.syncTable(false)
			return nil
		}
	}
	return m.load(discoverPage)
}

func (m *model) forgetDiscoverResult(query string) {
	m.discoverCache = slices.DeleteFunc(m.discoverCache, func(result discoverResult) bool {
		return result.query == query
	})
}

func (m *model) switchPage(p page) tea.Cmd {
	if m.page != p {
		m.page, m.mode = p, browseMode
		m.syncTable(false)
		m.resize(m.width, m.height)
	}
	state := m.pages[p]
	if !state.loading && !state.loaded {
		return m.load(p)
	}
	return nil
}

func (m *model) refresh() tea.Cmd {
	if m.page == discoverPage {
		m.forgetDiscoverResult(m.pages[discoverPage].query)
		if m.countsFailed {
			// Ctrl+R is also the retry for a failed analytics download.
			return tea.Batch(m.load(discoverPage), loadInstallCounts)
		}
		return m.load(discoverPage)
	}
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
	selected, _ := m.selected()
	m.discoverCache = nil
	m.formulaSizes = nil
	m.formulaSizesPending = nil
	m.formulaSizeGeneration++
	m.cancelSearch()
	for _, p := range []page{installedPage, outdatedPage, discoverPage, servicesPage, tapsPage} {
		m.sequence++
		state := &m.pages[p]
		*state = pageState{filter: state.filter, query: state.query, request: m.sequence}
		if m.page == p {
			state.restoreSelection = selected
		}
	}
	m.syncTable(true)
	if m.page == installedPage || m.page == maintenancePage {
		return m.load(installedPage)
	}
	return tea.Batch(m.load(installedPage), m.load(m.page))
}

func (m model) selected() (commands.Entry, bool) {
	position := m.table.Cursor()
	if position >= 0 && position < len(m.visible) {
		return m.visible[position], true
	}
	return commands.Entry{}, false
}

func (m *model) syncTable(keepSelection bool) {
	current, selected := m.selected()
	state := &m.pages[m.page]
	if !selected && keepSelection && state.restoreSelection.Name != "" {
		current, selected = state.restoreSelection, true
	}
	if state.loaded {
		state.restoreSelection = commands.Entry{}
	}
	var installed map[string]commands.Entry
	if m.page == discoverPage || m.page == outdatedPage {
		installed = make(map[string]commands.Entry)
		for _, row := range m.pages[installedPage].rows {
			installed[row.Kind+"/"+row.Name] = row
			if row.Kind == commands.Cask && m.page == outdatedPage {
				token := row.Name[strings.LastIndex(row.Name, "/")+1:]
				installed[row.Kind+"/"+token] = row
			}
		}
	}
	catalog := state.rows
	if m.page == discoverPage && len(m.installCounts) > 0 {
		catalog = slices.Clone(state.rows)
		slices.SortStableFunc(catalog, func(a, b commands.Entry) int {
			aCount := m.installCounts[a.Kind+"/"+a.Name]
			bCount := m.installCounts[b.Kind+"/"+b.Name]
			if aCount > bCount {
				return -1
			}
			if aCount < bCount {
				return 1
			}
			return 0
		})
	}
	var rows []table.Row
	m.visible = m.visible[:0]
	cursor := 0
	filter := strings.ToLower(state.filter)
	for _, row := range catalog {
		lookupName := row.Name
		if row.InventoryName != "" {
			lookupName = row.InventoryName
		}
		if match, found := installed[row.Kind+"/"+lookupName]; found {
			if m.page == discoverPage {
				match.Name = row.Name
				row = match
			} else {
				row.InventoryName = row.Name
				row.Name, row.Description, row.Details = match.Name, match.Description, match.Details
			}
		}
		fields := strings.Join([]string{row.Name, row.Kind, row.Version, row.Latest, row.Status, row.Description}, " ")
		if !strings.Contains(strings.ToLower(fields), filter) {
			continue
		}
		matches := sameEntry(current, row)
		if m.page == outdatedPage && row.Kind == current.Kind && row.Kind == commands.Cask {
			matches = matches || lookupName == current.InventoryName || lookupName == current.Name
		}
		if keepSelection && selected && matches {
			cursor = len(rows)
		}
		m.visible = append(m.visible, row)
		rows = append(rows, m.tableRow(row))
	}
	m.table.SetRows(rows)
	m.table.SetCursor(cursor)
	m.keepSelectionVisible()
}

func (m *model) keepSelectionVisible() {
	height := m.table.Height()
	cursor := max(0, m.table.Cursor())
	m.listOffset = min(max(0, m.listOffset), max(0, len(m.visible)-height))
	m.listOffset = min(m.listOffset, cursor)
	m.listOffset = max(m.listOffset, cursor-height+1)
}

func (m model) needsPackageDetails(row commands.Entry) bool {
	return m.page == discoverPage && (m.mode == browseMode || m.focusedDetails()) && !m.pages[discoverPage].loading &&
		(row.Kind == commands.Formula || row.Kind == commands.Cask) && !row.Installed && row.Details == nil
}

func (m *model) focusDetails() {
	m.showOutput(m.summary(m.output.Width()))
}

func (m model) focusedDetails() bool {
	return m.mode == outputMode && !m.commandPane && m.outputTitle == "Details"
}

func (m model) commandFocused() bool {
	return m.mode == outputMode && m.commandPane
}

func (m *model) focusCommandLog() {
	if m.logTitle != "" {
		m.mode, m.commandPane = outputMode, true
	}
}

func (m *model) activeOutput() *viewport.Model {
	if m.commandFocused() {
		return &m.logView
	}
	return &m.output
}

func (m *model) showOutput(title, body string) {
	m.commandPane = false
	m.mode, m.outputTitle = outputMode, title
	m.output.SetContent(body)
	m.output.GotoTop()
}

func (m *model) runCommand(a action) tea.Cmd {
	m.pending = a
	m.commandLog, m.logDirty, m.logRefreshed = "", false, time.Time{}
	m.logCleaner = commandLogCleaner{}
	m.logTitle = a.label
	m.logView.SetContent(commands.ShowCommand(a.args))
	m.logView.GotoBottom()
	m.mode, m.commandPane = outputMode, true
	m.running, m.interrupted = true, false
	m.notice = "Running " + commands.ShowCommand(a.args) + "…"
	layout := m.layout(len(m.footer()))
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelCommand = cancel
	m.commandInput = make(chan string, 64)
	return startCommand(ctx, m.commandInput, m.brew, slices.Clone(a.args), layout.right-4, layout.commandHeight-2)
}

func (m *model) flushCommandLog() {
	if !m.logDirty {
		return
	}
	follow := m.logView.AtBottom()
	m.logView.SetContent(commands.ShowCommand(m.pending.args) + "\n\n" + m.commandLog)
	if follow {
		m.logView.GotoBottom()
	}
	m.logDirty, m.logRefreshed = false, time.Now()
}

func (m *model) writeCommand(input string) {
	if input == "" {
		return
	}
	select {
	case m.commandInput <- input:
	default:
		m.notice = "Command input is full. Wait for Homebrew, then retry."
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	previousMode := m.mode
	footerRows := len(m.footer())
	previousLayout := m.layout(footerRows)
	previousPage := m.page
	previousEntry, _ := m.selected()
	previousWidth := m.output.Width()
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.setTheme(msg)
		m.boot.complete(bootTheme, nil)
	case bootThemeExpired:
		m.boot.complete(bootTheme, nil)
	case bootFinished:
		m.boot.active = false
	case spinner.TickMsg:
		// Stop the animation once the startup screen closes.
		if m.boot.active {
			m.boot.spinner, cmd = m.boot.spinner.Update(msg)
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case formulaSizeLoaded:
		if msg.generation != m.formulaSizeGeneration {
			break
		}
		delete(m.formulaSizesPending, msg.name)
		if m.formulaSizes == nil {
			m.formulaSizes = make(map[string]string)
		}
		m.formulaSizes[msg.name] = msg.size
		if m.focusedDetails() {
			_, body := m.summary(m.output.Width())
			m.output.SetContent(body)
		}
	case installCountsLoaded:
		m.boot.complete(bootAnalytics, msg.err)
		m.countsFailed = msg.err != nil
		if len(msg.counts) > 0 || m.installCounts == nil {
			m.installCounts = msg.counts
		}
		if m.focusedDetails() {
			_, body := m.summary(m.output.Width())
			m.output.SetContent(body)
		}
		if m.page == discoverPage {
			m.syncTable(true)
		}
	case formulaSizeDue:
		if row, selected := m.selected(); selected && msg.generation == m.formulaSizeGeneration && row.Name == msg.name {
			cmd = m.startFormulaSize(row)
		}
		if m.sizeDue == msg.name {
			m.sizeDue = ""
		}
	case discoverSearchDue:
		if m.pages[discoverPage].request == msg.request {
			cmd = m.searchDiscover()
		}
	case pageLoaded:
		state := &m.pages[msg.page]
		if state.request == msg.request {
			if msg.page == installedPage {
				m.boot.complete(bootInstalled, msg.err)
			}
			if msg.page == discoverPage && msg.err == nil {
				m.forgetDiscoverResult(state.query)
				if len(m.discoverCache) == discoverCacheLimit {
					m.discoverCache = slices.Delete(m.discoverCache, 0, 1)
				}
				m.discoverCache = append(m.discoverCache, discoverResult{state.query, slices.Clone(msg.rows)})
			}
			state.rows, state.err, state.loaded, state.loading = msg.rows, msg.err, true, false
			if m.page == msg.page || (msg.page == installedPage && (m.page == discoverPage || m.page == outdatedPage)) {
				m.syncTable(true)
			}
		}
	case packageDetailsLoaded:
		state := &m.pages[discoverPage]
		if msg.request == m.detailsRequest && msg.request.catalog == state.request {
			if i := slices.IndexFunc(state.rows, func(row commands.Entry) bool { return sameEntry(row, msg.request.row) }); i >= 0 {
				row := &state.rows[i]
				row.Details, row.Description, row.Latest = msg.details, commands.PlainOutput(msg.details.Desc), commands.PlainOutput(msg.latest)
				m.syncTable(true)
			}
		}
	case commandStarted:
		m.command = msg.session
		m.resize(m.width, m.height)
		cmd = m.command.read()
	case commandInputError:
		m.notice = commands.PlainOutput(fmt.Sprintf("Could not send input: %v", msg.err))
		cmd = m.command.read()
	case commandOutput:
		cmd = m.command.read()
		output := m.logCleaner.clean(string(msg))
		if output == "" {
			break
		}
		m.commandLog += output
		// shortcut: retain the latest 256 KiB, add disk-backed history if full build logs are needed.
		if len(m.commandLog) > commandLogLimit {
			start := len(m.commandLog) - commandLogLimit
			for !utf8.RuneStart(m.commandLog[start]) {
				start++
			}
			m.commandLog = m.commandLog[start:]
		}
		m.logDirty = true
		if len(m.commandLog) <= logThrottleSize || time.Since(m.logRefreshed) >= logRefreshInterval {
			m.flushCommandLog()
		} else if !m.logFlushing {
			m.logFlushing = true
			cmd = tea.Batch(cmd, tea.Tick(logRefreshInterval, func(time.Time) tea.Msg { return commandLogDue{} }))
		}
	case commandLogDue:
		m.logFlushing = false
		m.flushCommandLog()
	case commandFinished:
		m.flushCommandLog()
		follow := m.logView.AtBottom()
		m.running = false
		m.command = nil
		m.commandInput = nil
		if m.cancelCommand != nil {
			m.cancelCommand()
			m.cancelCommand = nil
		}
		m.notice = "Completed  " + commands.ShowCommand(msg.args)
		if msg.err != nil {
			m.notice = commands.PlainOutput(fmt.Sprintf("Failed  %s (%v)", commands.ShowCommand(msg.args), msg.err))
		}
		m.logView.SetContent(m.logView.GetContent() + "\n\n" + m.notice)
		if follow {
			m.logView.GotoBottom()
		}
		if m.pending.confirm {
			cmd = m.refreshAfterCommand()
		}
	case tea.PasteMsg:
		switch {
		case m.boot.active:
		case m.running && m.fitsTerminal():
			m.writeCommand(msg.Content)
		case !m.running && m.mode == inputMode:
			if m.inputKind == fileInput && !validBrewfilePath(msg.Content) {
				m.inputError = "Enter a file path without control characters."
				break
			}
			m.input, cmd = m.input.Update(msg)
			m.applyFilter()
			cmd = tea.Batch(cmd, m.liveDiscoverSearch())
		}
	case tea.KeyPressMsg:
		if m.boot.active {
			cmd = m.bootKey(msg)
		} else {
			cmd = m.handleKey(msg)
		}
	case tea.MouseClickMsg:
		if !m.boot.active {
			cmd = m.handleClick(msg)
		}
	case tea.MouseWheelMsg:
		if !m.boot.active {
			m.handleWheel(msg, previousLayout)
		}
	default:
		if m.mode == inputMode {
			m.input, cmd = m.input.Update(msg)
			m.applyFilter()
			cmd = tea.Batch(cmd, m.liveDiscoverSearch())
		}
	}
	if current, _ := m.selected(); m.page != previousPage || current != previousEntry {
		m.detailOffset = 0
	}
	if previousMode != m.mode || footerRows != len(m.footer()) || previousLayout != m.layout(len(m.footer())) {
		m.resize(m.width, m.height)
	}
	m.keepSelectionVisible()
	row, selected := m.selected()
	if m.focusedDetails() && (previousEntry != row || previousWidth != m.output.Width()) {
		_, body := m.summary(m.output.Width())
		m.output.SetContent(body)
		if !sameEntry(previousEntry, row) {
			m.output.GotoTop()
		}
	}
	cmd = tea.Batch(cmd, m.boot.advance(), m.loadSelectedDetails(row, selected), m.loadFormulaSize(row, selected))
	return m, cmd
}

func (m *model) loadFormulaSize(row commands.Entry, selected bool) tea.Cmd {
	if !selected || !m.needsFormulaSize(row) || m.sizeDue == row.Name {
		return nil
	}
	m.sizeDue = row.Name
	name, generation := row.Name, m.formulaSizeGeneration
	return tea.Tick(formulaSizeDelay, func(time.Time) tea.Msg { return formulaSizeDue{name, generation} })
}

func (m model) needsFormulaSize(row commands.Entry) bool {
	if !row.Installed || row.Kind != commands.Formula {
		return false
	}
	_, known := m.formulaSizes[row.Name]
	return !known && !m.formulaSizesPending[row.Name]
}

func (m *model) startFormulaSize(row commands.Entry) tea.Cmd {
	if !m.needsFormulaSize(row) {
		return nil
	}
	if m.formulaSizes == nil {
		m.formulaSizes = make(map[string]string)
		m.formulaSizesPending = make(map[string]bool)
	}
	m.formulaSizesPending[row.Name] = true
	brew, name, generation := m.brew, row.Name, m.formulaSizeGeneration
	return func() tea.Msg {
		size, _ := commands.InstalledFormulaSize(brew, name)
		return formulaSizeLoaded{name, size, generation}
	}
}

func (m *model) loadSelectedDetails(row commands.Entry, selected bool) tea.Cmd {
	needed := selected && m.needsPackageDetails(row)
	catalog := m.pages[discoverPage].request
	if pending := m.detailsRequest; pending != nil {
		if needed && pending.catalog == catalog && sameEntry(pending.row, row) {
			return nil
		}
		pending.cancel()
		m.detailsRequest = nil
	}
	if !needed {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	request := &detailsRequest{row: row, catalog: catalog, cancel: cancel}
	m.detailsRequest = request
	brew := m.brew
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(250 * time.Millisecond):
		}
		details, latest := commands.ReadPackageDetailsContext(ctx, brew, row)
		return packageDetailsLoaded{request, details, latest}
	}
}

func (m *model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	if m.running {
		if !m.fitsTerminal() && key != "ctrl+c" {
			return nil
		}
		switch key {
		case "ctrl+c":
			switch {
			case m.command == nil || m.interrupted:
				// A command that ignored the first Ctrl+C is killed after forceStopDelay.
				if m.cancelCommand != nil {
					m.cancelCommand()
					if m.command != nil {
						m.notice = "Stopping " + commands.ShowCommand(m.pending.args) + "…"
					}
				}
			default:
				m.interrupted = true
				if err := m.command.interrupt(); err != nil && !errors.Is(err, os.ErrClosed) {
					m.notice = commands.PlainOutput(fmt.Sprintf("Could not interrupt command: %v", err))
				} else {
					m.notice = "Interrupting " + commands.ShowCommand(m.pending.args) + "… Ctrl+C again to force stop"
				}
			}
		case "pgup", "pgdown", "home", "end":
			if key == "home" {
				m.logView.GotoTop()
			} else if key == "end" {
				m.logView.GotoBottom()
			} else {
				m.logView, _ = m.logView.Update(msg)
			}
		default:
			m.writeCommand(commandInput(msg))
		}
		return nil
	}
	if key == "ctrl+c" || (!m.fitsTerminal() && key == "q") {
		return tea.Quit
	}
	if !m.fitsTerminal() {
		return nil
	}
	if key == "g" && m.mode != inputMode {
		if m.gPending {
			if m.mode == browseMode {
				m.table.GotoTop()
			} else {
				m.activeOutput().GotoTop()
			}
		}
		m.gPending = !m.gPending
		return nil
	}
	m.gPending = false

	switch m.mode {
	case inputMode:
		switch key {
		case "esc":
			if m.searchFocused() {
				m.input.SetValue("")
				m.applyFilter()
				cmd := m.liveDiscoverSearch()
				m.closeInput()
				return cmd
			}
			m.closeInput()
		case "tab", "shift+tab":
			if m.searchFocused() {
				return m.submitInput()
			}
		case "enter":
			return m.submitInput()
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			m.applyFilter()
			cmd = tea.Batch(cmd, m.liveDiscoverSearch())
			return cmd
		}
	case confirmMode:
		switch key {
		case "y", "Y":
			return m.runCommand(m.pending)
		case "esc", "n", "q":
			m.mode = browseMode
		case "home":
			m.output.GotoTop()
		case "G", "end":
			m.output.GotoBottom()
		default:
			var cmd tea.Cmd
			m.output, cmd = m.output.Update(msg)
			return cmd
		}
	case outputMode, helpMode:
		output := m.activeOutput()
		switch key {
		case "esc", "h", "q":
			m.mode = browseMode
		case "?":
			if m.mode == helpMode {
				m.mode = browseMode
			}
		case "home":
			output.GotoTop()
		case "G", "end":
			output.GotoBottom()
		default:
			var cmd tea.Cmd
			*output, cmd = output.Update(msg)
			return cmd
		}
	default:
		return m.browseKey(msg)
	}
	return nil
}

func (m *model) liveDiscoverSearch() tea.Cmd {
	if m.inputKind != searchInput {
		return nil
	}
	state := &m.pages[discoverPage]
	query := strings.TrimSpace(m.input.Value())
	if state.query == query {
		return nil
	}
	m.sequence++
	state.query, state.request, state.loading, state.err = query, m.sequence, true, nil
	state.rows = nil
	m.syncTable(false)
	request := state.request
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg {
		return discoverSearchDue{request: request}
	})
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
	case "q":
		return tea.Quit
	case "l", "tab", "right":
		return m.switchPage((m.page + 1) % pageCount)
	case "h", "shift+tab", "left":
		return m.switchPage((m.page + pageCount - 1) % pageCount)
	case "?":
		m.showOutput("Keyboard help", m.keyboardHelp())
		m.mode = helpMode
	case "ctrl+o":
		m.focusDetails()
	case "o":
		m.focusCommandLog()

	case "ctrl+f":
		return m.openSearch()
	case "/":
		return m.focusSearchBar()
	case "ctrl+r":
		return m.refresh()
	case "e":
		if err := m.pages[m.page].err; err != nil {
			m.showOutput("Homebrew read failed", err.Error())
		}
	default:
		actions := m.actions()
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
