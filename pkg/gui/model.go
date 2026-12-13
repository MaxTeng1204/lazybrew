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
	// popular marks the analytics-based start list; waiting means Discover is parked until analytics arrive.
	popular, waiting bool
	err              error
}

type mode int

const (
	browseMode mode = iota
	inputMode
	confirmMode
	outputMode
	helpMode
	sortingMode
	themeMode
)

const discoverCacheLimit = 8

// popularPerKind is how many formulae and casks the empty Discover search lists.
const popularPerKind = 200

type discoverResult struct {
	query   string
	rows    []commands.Entry
	popular bool
}

// popularEnriched carries the descriptions fetched for the popular list.
type popularEnriched struct {
	request uint64
	rows    []commands.Entry
	err     error
}

type installCountsLoaded struct {
	counts commands.InstallCounts
	err    error
}
type installedSizesLoaded struct {
	request uint64
	sizes   map[string]uint64
}

// installedTimesLoaded arrives before the sizes because reading receipts is far cheaper than measuring disks.
type installedTimesLoaded struct {
	request uint64
	times   map[string]int64
}

type brewRootsLoaded struct {
	request uint64
	roots   commands.BrewRoots
}

type discoverSearchDue struct{ request uint64 }

type pageLoaded struct {
	page    page
	request uint64
	rows    []commands.Entry
	popular bool
	err     error
}

type detailsRequest struct {
	row     commands.Entry
	catalog uint64
	cancel  context.CancelFunc
}

// linkOpened reports the result of H and B.
type linkOpened struct {
	url string
	err error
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
	logThrottleSize    = 4 * 1024
	logRefreshInterval = 100 * time.Millisecond
)

type commandFinished struct {
	args []string
	err  error
}

type model struct {
	theme                 palette
	themeID               themeID
	themeBefore           themeID
	themeCursor           int
	terminalBg            tea.BackgroundColorMsg
	themeVersion          uint64
	boot                  bootState
	brew                  string
	opener                string   // opens links; open on macOS
	fact                  factKind // this session's fun fact
	width, height         int
	page                  page
	pages                 [pageCount]pageState
	discoverCache         []discoverResult
	installCounts         commands.InstallCounts
	sizes                 map[string]uint64
	updated               map[string]int64
	sizesLoading          bool
	timesLoading          bool
	sizesRequest          uint64
	sizesCancel           context.CancelFunc
	brewRoots             commands.BrewRoots
	brewRootsLoaded       bool
	skipNextSizes         bool
	countsFailed          bool
	countsLoaded          bool
	searchCancel          context.CancelFunc
	interrupted           bool
	visible               []commands.Entry
	table                 table.Model
	input                 textinput.Model
	output                viewport.Model
	logView               viewport.Model
	sorts                 [pageCount]sortSpec
	sortCursor            int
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
	commandLog            []byte
	logHeader             string
	logDirty, logFlushing bool
	logRefreshed          time.Time
	logCleaner            commandLogCleaner
	summaryCache          summaryCache
	emptyLogCache         emptyLogCache
	footerCache           footerCache
}

func NewModel(brew string) model {
	m := model{
		brew: brew, opener: "open", fact: randomFactKind(), width: 80, height: 24,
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
	// Discover has always ranked by popularity.
	m.sorts[discoverPage] = sortSpec{key: sortInstalls}
	// Init can start this request without mutating its copy of the model.
	m.pages[installedPage].loading = true
	m.boot = newBootState()
	m.resize(80, 24)
	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, loadSavedTheme, m.boot.spinner.Tick, tea.Tick(bootThemeTimeout, func(time.Time) tea.Msg { return bootThemeExpired{} }), readPage(context.Background(), m.brew, installedPage, 0, ""), loadInstallCounts)
}

func loadInstallCounts() tea.Msg {
	counts, err := commands.ReadInstallCounts(context.Background())
	return installCountsLoaded{counts, err}
}

func reloadInstallCounts() tea.Msg {
	counts, err := commands.ReadInstallCountsFresh(context.Background())
	return installCountsLoaded{counts, err}
}

func (m *model) setTheme(background tea.BackgroundColorMsg) {
	m.terminalBg = background
	m.applyTheme(m.themeID)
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
	state.request, state.loading, state.waiting, state.popular = m.sequence, true, false, false
	ctx := context.Background()
	if p == discoverPage {
		m.cancelSearch()
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		m.searchCancel = cancel
		if state.query == "" {
			switch {
			case len(m.installCounts) > 0:
				// An empty search starts from the most installed packages instead of listing the whole catalog.
				counts, request := m.installCounts, state.request
				return func() tea.Msg {
					return pageLoaded{page: p, request: request, rows: commands.PopularEntries(counts, popularPerKind), popular: true}
				}
			case !m.countsLoaded:
				// The analytics download is still running; installCountsLoaded resumes this load.
				state.waiting = true
				return nil
			}
		}
	}
	return readPage(ctx, m.brew, p, state.request, state.query)
}

// enrichPopular fetches descriptions for the popular list in the background.
func (m *model) enrichPopular() tea.Cmd {
	state := &m.pages[discoverPage]
	rows, request, brew := slices.Clone(state.rows), state.request, m.brew
	m.cancelSearch()
	ctx, cancel := context.WithCancel(context.Background())
	m.searchCancel = cancel
	return func() tea.Msg {
		enriched, err := commands.EnrichEntries(ctx, brew, rows)
		return popularEnriched{request, enriched, err}
	}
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
			state.request, state.loaded, state.loading, state.waiting, state.popular = m.sequence, true, false, false, result.popular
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
		state := &m.pages[discoverPage]
		m.forgetDiscoverResult(state.query)
		if state.query == "" {
			// The start list comes from the analytics, so reloading it means downloading them again.
			m.cancelSearch()
			m.sequence++
			state.request, state.loading, state.waiting = m.sequence, true, true
			return reloadInstallCounts
		}
		if m.countsFailed {
			// Ctrl+R is also the retry for a failed analytics download.
			return tea.Batch(m.load(discoverPage), reloadInstallCounts)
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

func affectedPages(args []string) (pages []page, clearDiscover, refreshSizes bool) {
	if len(args) > 0 {
		switch args[0] {
		case "services":
			return []page{servicesPage}, false, false
		case "tap", "untap":
			return []page{tapsPage, discoverPage}, true, false
		case "pin", "unpin":
			return []page{installedPage, outdatedPage}, false, false
		case "update":
			return []page{outdatedPage, discoverPage, tapsPage}, true, false
		case "bundle":
			if len(args) > 1 && (args[1] == "dump" || args[1] == "check") {
				return nil, false, false
			}
		}
	}
	return []page{installedPage, outdatedPage, discoverPage, servicesPage, tapsPage}, true, true
}

func (m *model) refreshAfterCommand(args ...string) tea.Cmd {
	pages, clearDiscover, refreshSizes := affectedPages(args)
	if len(pages) == 0 && !clearDiscover {
		return nil
	}
	selected, _ := m.selected()
	if clearDiscover {
		m.discoverCache = nil
		m.cancelSearch()
	}
	var invalidatesCurrent, invalidatesInstalled bool
	for _, p := range pages {
		m.sequence++
		state := &m.pages[p]
		*state = pageState{filter: state.filter, query: state.query, request: m.sequence}
		if m.page == p {
			state.restoreSelection = selected
			invalidatesCurrent = true
		}
		if p == installedPage {
			invalidatesInstalled = true
		}
	}
	if invalidatesInstalled {
		m.skipNextSizes = !refreshSizes
	}
	if invalidatesCurrent {
		m.syncTable(true)
	}
	var cmds []tea.Cmd
	if invalidatesInstalled {
		cmds = append(cmds, m.load(installedPage))
	}
	if invalidatesCurrent && m.page != installedPage {
		cmds = append(cmds, m.load(m.page))
	}
	return tea.Batch(cmds...)
}

func (m model) selected() (commands.Entry, bool) {
	position := m.table.Cursor()
	if position >= 0 && position < len(m.visible) {
		return m.visible[position], true
	}
	return commands.Entry{}, false
}

type entryKey struct{ kind, name string }

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func containsFold(s, lowerNeedle string) bool {
	if len(s) == 0 {
		return lowerNeedle == ""
	}
	if lowerNeedle == "" {
		return true
	}
	if !isASCII(s) || !isASCII(lowerNeedle) {
		return strings.Contains(strings.ToLower(s), lowerNeedle)
	}
	if len(s) < len(lowerNeedle) {
		return false
	}
	first := lowerNeedle[0]
	limit := len(s) - len(lowerNeedle)
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != first {
			continue
		}
		match := true
		for j := 1; j < len(lowerNeedle); j++ {
			b := s[i+j]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if b != lowerNeedle[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func matchesFilter(row commands.Entry, filter string, hasSpace bool) bool {
	if containsFold(row.Name, filter) || containsFold(row.Kind, filter) ||
		containsFold(row.Version, filter) || containsFold(row.Latest, filter) ||
		containsFold(row.Status, filter) || containsFold(row.Description, filter) {
		return true
	}
	if !hasSpace {
		return false
	}
	fields := strings.Join([]string{row.Name, row.Kind, row.Version, row.Latest, row.Status, row.Description}, " ")
	return strings.Contains(strings.ToLower(fields), filter)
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
	var installed map[entryKey]commands.Entry
	if m.page == discoverPage || m.page == outdatedPage {
		rows := m.pages[installedPage].rows
		size := len(rows)
		if m.page == outdatedPage {
			size *= 2
		}
		installed = make(map[entryKey]commands.Entry, size)
		for _, row := range rows {
			installed[entryKey{row.Kind, row.Name}] = row
			if row.Kind == commands.Cask && m.page == outdatedPage {
				token := row.Name[strings.LastIndex(row.Name, "/")+1:]
				installed[entryKey{row.Kind, token}] = row
			}
		}
	}
	catalog := state.rows
	items := make([]listItem, 0, len(catalog))
	filter := strings.ToLower(state.filter)
	filterHasSpace := strings.Contains(filter, " ")
	for _, row := range catalog {
		lookupName := row.Name
		if row.InventoryName != "" {
			lookupName = row.InventoryName
		}
		if match, found := installed[entryKey{row.Kind, lookupName}]; found {
			if m.page == discoverPage {
				match.Name = row.Name
				row = match
			} else {
				row.InventoryName = row.Name
				row.Name, row.Description, row.Details = match.Name, match.Description, match.Details
			}
		}
		if filter != "" && !matchesFilter(row, filter, filterHasSpace) {
			continue
		}
		matches := sameEntry(current, row)
		if m.page == outdatedPage && row.Kind == current.Kind && row.Kind == commands.Cask {
			matches = matches || lookupName == current.InventoryName || lookupName == current.Name
		}
		items = append(items, listItem{row: row, selected: keepSelection && selected && matches})
	}
	// readPage already orders rows by name, which is the default sort.
	if spec := m.sorts[m.page]; m.sortable() && spec != (sortSpec{}) {
		m.sortList(items, spec)
	}
	m.visible = m.visible[:0]
	cursor := 0
	for i, item := range items {
		m.visible = append(m.visible, item.row)
		if item.selected {
			cursor = i
		}
	}
	// Cells are built for the visible window when rendering; the table only needs the row count.
	m.table.SetRows(make([]table.Row, len(m.visible)))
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
	title, body, _ := m.renderedSummary(m.output.Width())
	m.showOutput(title, body)
}

func (m model) focusedDetails() bool {
	return m.mode == outputMode && !m.commandPane && m.outputTitle == "Details"
}

func (m model) commandFocused() bool {
	return m.mode == outputMode && m.commandPane
}

func (m *model) focusCommandLog() {
	_, hasFact := m.cachedFactTarget()
	if m.logTitle != "" || hasFact {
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
	m.commandLog = m.commandLog[:0]
	m.logHeader = commands.ShowCommand(a.args)
	m.logDirty, m.logRefreshed = false, time.Time{}
	m.logCleaner = commandLogCleaner{}
	m.logTitle = a.label
	m.logView.SetContent(m.logHeader)
	m.logView.GotoBottom()
	m.mode, m.commandPane = outputMode, true
	m.running, m.interrupted = true, false
	m.notice = "Running " + m.logHeader + "…"
	layout := m.layout(len(m.cachedFooter()))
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
	header := m.logHeader
	if header == "" {
		header = commands.ShowCommand(m.pending.args)
	}
	var content strings.Builder
	content.Grow(len(header) + 2 + len(m.commandLog))
	content.WriteString(header)
	content.WriteString("\n\n")
	content.Write(m.commandLog)
	m.logView.SetContent(content.String())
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
	previousTheme := m.themeVersion
	footerRows := len(m.cachedFooter())
	previousLayout := m.layout(footerRows)
	previousPage := m.page
	previousEntry, _ := m.selected()
	previousWidth := m.output.Width()
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.setTheme(msg)
		m.boot.complete(bootTheme, nil)
	case savedThemeLoaded:
		if msg.ok && m.mode != themeMode {
			m.applyTheme(msg.id)
		}
	case bootThemeExpired:
		m.boot.complete(bootTheme, nil)
	case spinner.TickMsg:
		// Stop the animation once the startup screen closes.
		if m.boot.active {
			m.boot.spinner, cmd = m.boot.spinner.Update(msg)
		}
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case brewRootsLoaded:
		if msg.request == m.sizesRequest {
			if msg.roots.Cellar == "" && msg.roots.Caskroom == "" {
				m.sizesLoading, m.timesLoading = false, false
				break
			}
			m.brewRoots = msg.roots
			m.brewRootsLoaded = msg.roots.Cellar != "" && msg.roots.Caskroom != ""
			if m.sizesCancel != nil {
				m.sizesCancel()
			}
			var ctx context.Context
			ctx, m.sizesCancel = context.WithCancel(context.Background())
			cmd = m.measureSizes(ctx, msg.request, msg.roots)
		}
	case installedSizesLoaded:
		if msg.request == m.sizesRequest {
			m.sizes, m.sizesLoading = msg.sizes, false
			if m.sortable() && m.sorts[m.page].key == sortSize {
				m.syncTable(true)
			}
		}
	case installedTimesLoaded:
		if msg.request == m.sizesRequest {
			m.updated, m.timesLoading = msg.times, false
			if m.sortable() && m.sorts[m.page].key == sortUpdated {
				m.syncTable(true)
			}
			if m.focusedDetails() {
				_, body := m.summary(m.output.Width())
				m.output.SetContent(body)
			}
		}
	case installCountsLoaded:
		m.countsFailed, m.countsLoaded = msg.err != nil, true
		if len(msg.counts) > 0 || m.installCounts == nil {
			m.installCounts = msg.counts
		}
		if state := &m.pages[discoverPage]; state.waiting {
			state.waiting = false
			if state.query == "" {
				cmd = m.load(discoverPage)
			}
		}
		if m.sortable() && m.sorts[m.page].key == sortInstalls {
			m.syncTable(true)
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
				skipSizes := m.skipNextSizes
				m.skipNextSizes = false
				if msg.err == nil && !skipSizes {
					cmd = m.loadSizes()
				}
			}
			if msg.page == discoverPage && msg.err == nil && !msg.popular {
				m.forgetDiscoverResult(state.query)
				if len(m.discoverCache) == discoverCacheLimit {
					m.discoverCache = slices.Delete(m.discoverCache, 0, 1)
				}
				m.discoverCache = append(m.discoverCache, discoverResult{state.query, slices.Clone(msg.rows), false})
			}
			state.rows, state.err, state.loaded, state.loading, state.popular = msg.rows, msg.err, true, false, msg.popular
			if msg.popular && msg.err == nil {
				// Keep the list in its loading state until the descriptions arrive, so no per-row lookups start.
				state.loading = true
				cmd = m.enrichPopular()
			}
			if m.page == msg.page || (msg.page == installedPage && (m.page == discoverPage || m.page == outdatedPage)) {
				m.syncTable(true)
			}
		}
	case popularEnriched:
		if state := &m.pages[discoverPage]; msg.request == state.request {
			state.loading = false
			if msg.err == nil {
				state.rows = msg.rows
				m.forgetDiscoverResult("")
				if len(m.discoverCache) == discoverCacheLimit {
					m.discoverCache = slices.Delete(m.discoverCache, 0, 1)
				}
				m.discoverCache = append(m.discoverCache, discoverResult{"", slices.Clone(msg.rows), true})
				m.syncTable(true)
			}
		}
	case linkOpened:
		switch {
		case errors.Is(msg.err, errNoHomepage):
			m.notice = "This package lists no homepage."
		case msg.err != nil:
			m.notice = commands.PlainOutput(fmt.Sprintf("Could not open %s: %v", msg.url, msg.err))
		default:
			m.notice = "Opened " + commands.PlainOutput(msg.url)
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
		before := len(m.commandLog)
		m.commandLog = m.logCleaner.appendClean(m.commandLog, string(msg))
		if len(m.commandLog) == before {
			break
		}
		// shortcut: retain the latest 256 KiB, add disk-backed history if full build logs are needed.
		if len(m.commandLog) > commandLogLimit {
			start := len(m.commandLog) - commandLogLimit
			for !utf8.RuneStart(m.commandLog[start]) {
				start++
			}
			n := copy(m.commandLog, m.commandLog[start:])
			m.commandLog = m.commandLog[:n]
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
			cmd = m.refreshAfterCommand(msg.args...)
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
	m.refreshEmptyLogCache()
	m.refreshFooterCache()
	newFooterRows := len(m.cachedFooter())
	currentLayout := m.layout(newFooterRows)
	if previousMode != m.mode || footerRows != newFooterRows || previousLayout != currentLayout {
		m.resize(m.width, m.height)
		m.refreshFooterCache()
		currentLayout = m.layout(len(m.cachedFooter()))
	}
	m.keepSelectionVisible()
	row, selected := m.selected()
	if m.focusedDetails() && (previousEntry != row || previousWidth != m.output.Width() || previousTheme != m.themeVersion) {
		_, body, _ := m.renderedSummary(m.output.Width())
		m.output.SetContent(body)
		if !sameEntry(previousEntry, row) {
			m.output.GotoTop()
		}
	}
	m.boot.advance()
	if !m.boot.active && (m.mode == browseMode || m.mode == confirmMode || m.commandFocused() || m.searchFocused()) {
		m.refreshSummaryCache(currentLayout.right - 4)
	}
	cmd = tea.Batch(cmd, m.loadSelectedDetails(row, selected))
	return m, cmd
}

// loadSizes measures every installed package in one background pass; a newer pass replaces an older one.
func (m *model) loadSizes() tea.Cmd {
	if m.sizesCancel != nil {
		m.sizesCancel()
	}
	var ctx context.Context
	ctx, m.sizesCancel = context.WithCancel(context.Background())
	m.sizesRequest++
	m.sizesLoading, m.timesLoading = true, true
	request := m.sizesRequest
	if m.brewRootsLoaded {
		return m.measureSizes(ctx, request, m.brewRoots)
	}
	brew := m.brew
	return func() tea.Msg {
		roots, _ := commands.ReadBrewRoots(ctx, brew)
		return brewRootsLoaded{request: request, roots: roots}
	}
}

func (m *model) measureSizes(ctx context.Context, request uint64, roots commands.BrewRoots) tea.Cmd {
	return tea.Batch(
		func() tea.Msg {
			times, _ := commands.InstalledTimesAt(roots)
			return installedTimesLoaded{request: request, times: times}
		},
		func() tea.Msg {
			sizes, _ := commands.InstalledSizesAt(ctx, roots)
			return installedSizesLoaded{request: request, sizes: sizes}
		},
	)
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
	case sortingMode:
		m.sortKeyPress(key)
	case themeMode:
		return m.themeKeyPress(key)
	case outputMode, helpMode:
		output := m.activeOutput()
		switch key {
		case "esc", "q":
			m.mode = browseMode
		case "h", "left":
			if m.commandFocused() && m.mode != helpMode {
				m.focusDetails()
			} else {
				m.mode = browseMode
			}
		case "l", "right":
			if m.focusedDetails() {
				m.focusCommandLog()
			}
		case "enter":
			if m.mode == outputMode && m.commandFocused() && m.logTitle == "" {
				m.jumpToFact()
			}
		case "?":
			if m.mode == helpMode {
				m.mode = browseMode
			}
		case "home":
			output.GotoTop()
		case "G", "end":
			output.GotoBottom()
		default:
			// The tab numbers work from every pane, not just the list.
			if m.mode == outputMode && len(key) == 1 && key[0] >= '1' && key[0] <= '6' {
				m.mode = browseMode
				return m.switchPage(page(key[0] - '1'))
			}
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
	m.cancelSearch()
	m.sequence++
	state.query, state.request, state.loading, state.err = query, m.sequence, true, nil
	state.rows, state.waiting, state.popular = nil, false, false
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
	case "tab":
		return m.switchPage((m.page + 1) % pageCount)
	case "shift+tab":
		return m.switchPage((m.page + pageCount - 1) % pageCount)
	case "l", "right":
		m.focusDetails()
	case "?":
		m.showOutput("Keyboard help", m.keyboardHelp())
		m.mode = helpMode
	case "ctrl+o":
		m.focusDetails()
	case "o":
		m.focusCommandLog()
	case "S":
		m.openSort()
	case "T":
		m.openTheme()
	case "H":
		return m.openHomepage()
	case "B":
		return m.openFormulaPage()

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
	case "up", "down", "k", "j", "pgup", "pgdown", "b", "f", "ctrl+u", "ctrl+d", "home", "end", "G":
		var cmd tea.Cmd
		m.table, cmd = m.table.Update(msg)
		return cmd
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
