package gui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

type sortKey int

const (
	sortName sortKey = iota
	sortFormulae
	sortCasks
	sortInstalls
	sortSize
	sortUpdated
	sortKeyCount
)

// sortSpec is one page's order. reverse flips the default direction of name, installs and size.
type sortSpec struct {
	key     sortKey
	reverse bool
}

func (k sortKey) reversible() bool {
	return k == sortName || k == sortInstalls || k == sortSize || k == sortUpdated
}

func sortLabel(key sortKey, reverse bool) string {
	pick := func(normal, flipped string) string {
		if reverse {
			return flipped
		}
		return normal
	}
	switch key {
	case sortName:
		return pick("Name, A–Z", "Name, Z–A")
	case sortFormulae:
		return "Formulae first"
	case sortCasks:
		return "Casks first"
	case sortInstalls:
		return pick("Installs, most first", "Installs, fewest first")
	case sortUpdated:
		return pick("Updated, newest first", "Updated, oldest first")
	}
	return pick("Size, largest first", "Size, smallest first")
}

// sortable reports whether the page lists packages, the only lists with kinds, installs and sizes.
func (m model) sortable() bool {
	return m.page == installedPage || m.page == outdatedPage || m.page == discoverPage
}

func (m *model) openSort() {
	if m.sortable() {
		m.mode, m.sortCursor = sortingMode, int(m.sorts[m.page].key)
	}
}

// chooseSort applies an option and jumps to the top of the new order; choosing the active one again reverses it.
func (m *model) chooseSort(key sortKey) {
	spec := &m.sorts[m.page]
	switch {
	case spec.key != key:
		*spec = sortSpec{key: key}
	case key.reversible():
		spec.reverse = !spec.reverse
	}
	m.mode = browseMode
	m.syncTable(false)
	m.listOffset = 0
}

func (m *model) sortKeyPress(key string) {
	switch key {
	case "esc", "q", "S":
		m.mode = browseMode
	case "up", "k":
		m.sortCursor = max(0, m.sortCursor-1)
	case "down", "j":
		m.sortCursor = min(int(sortKeyCount)-1, m.sortCursor+1)
	case "enter":
		m.chooseSort(sortKey(m.sortCursor))
	default:
		if len(key) == 1 && key[0] >= '1' && key[0] < '1'+byte(sortKeyCount) {
			m.chooseSort(sortKey(key[0] - '1'))
		}
	}
}

func (m model) installCount(row commands.Entry) uint64 {
	return m.installCounts[row.Kind+"/"+row.Name]
}

// installedSize is the measured size in KiB; it is unknown for packages that are not installed.
func (m model) installedSize(row commands.Entry) (uint64, bool) {
	kb, ok := m.sizes[dirKey(row)]
	return kb, ok && row.Installed
}

// installedTime is when the package was last installed or upgraded; it is unknown for packages that are not installed.
func (m model) installedTime(row commands.Entry) (int64, bool) {
	seconds, ok := m.updated[dirKey(row)]
	return seconds, ok && row.Installed
}

// dirKey names a package the way Homebrew's Cellar and Caskroom do, without the tap prefix.
func dirKey(row commands.Entry) string {
	return row.Kind + "/" + row.Name[strings.LastIndex(row.Name, "/")+1:]
}

// listItem is a row on its way into the table, with the sort inputs looked up once instead of per comparison.
type listItem struct {
	row          commands.Entry
	selected     bool
	count        uint64
	size         uint64
	sizeKnown    bool
	updated      int64
	updatedKnown bool
}

func (m model) sortList(items []listItem, spec sortSpec) {
	for i := range items {
		switch spec.key {
		case sortInstalls:
			items[i].count = m.installCount(items[i].row)
		case sortSize:
			items[i].size, items[i].sizeKnown = m.installedSize(items[i].row)
		case sortUpdated:
			items[i].updated, items[i].updatedKnown = m.installedTime(items[i].row)
		}
	}
	slices.SortStableFunc(items, compareItems(spec))
}

// compareItems orders two rows for the page's sort. Rows that tie keep their loaded order, which is by name.
func compareItems(spec sortSpec) func(a, b listItem) int {
	flip := func(order int) int {
		if spec.reverse {
			return -order
		}
		return order
	}
	switch spec.key {
	case sortFormulae, sortCasks:
		first := commands.Formula
		if spec.key == sortCasks {
			first = commands.Cask
		}
		return func(a, b listItem) int {
			return cmp.Compare(btoi(a.row.Kind != first), btoi(b.row.Kind != first))
		}
	case sortInstalls:
		return func(a, b listItem) int { return flip(cmp.Compare(b.count, a.count)) }
	case sortSize:
		return func(a, b listItem) int {
			if a.sizeKnown != b.sizeKnown {
				return btoi(!a.sizeKnown) - btoi(!b.sizeKnown) // Unknown sizes stay at the bottom either way.
			}
			return flip(cmp.Compare(b.size, a.size))
		}
	case sortUpdated:
		return func(a, b listItem) int {
			if a.updatedKnown != b.updatedKnown {
				return btoi(!a.updatedKnown) - btoi(!b.updatedKnown) // Unknown dates stay at the bottom either way.
			}
			return flip(cmp.Compare(b.updated, a.updated))
		}
	}
	return func(a, b listItem) int {
		return flip(cmp.Or(strings.Compare(a.row.Name, b.row.Name), strings.Compare(a.row.Kind, b.row.Kind)))
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (m model) sortPopupSize() (width, height int) {
	// Options, a blank line, a hint line and two borders.
	return min(44, m.width-4), int(sortKeyCount) + 4
}

func (m model) sortPopup() string {
	width, height := m.sortPopupSize()
	spec := m.sorts[m.page]
	inner := width - 4
	lines := make([]string, 0, height)
	for key := range sortKeyCount {
		marker := " "
		if key == spec.key {
			marker = "●"
		}
		line := fmt.Sprintf("%d %s %s", key+1, marker, sortLabel(key, key == spec.key && spec.reverse))
		line = ansi.Truncate(line, inner, "…")
		if int(key) == m.sortCursor {
			line = m.theme.selected.Render(line + strings.Repeat(" ", max(0, inner-ansi.StringWidth(line))))
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", m.theme.highlight().Render("Enter")+" apply · "+m.theme.highlight().Render("Esc/q/S")+" close")
	return m.panel("Sort "+strings.ToLower(pageNames[m.page]), strings.Join(lines, "\n"), width, height, true)
}

// clickSort selects the option under the pointer; a click outside the popup closes it.
func (m *model) clickSort(msg tea.MouseClickMsg) {
	width, height := m.sortPopupSize()
	x, y := (m.width-width)/2, (m.height-height)/2
	if msg.X < x || msg.X >= x+width || msg.Y < y || msg.Y >= y+height {
		m.mode = browseMode
		return
	}
	if option := msg.Y - y - 1; option >= 0 && option < int(sortKeyCount) {
		m.chooseSort(sortKey(option))
	}
}
