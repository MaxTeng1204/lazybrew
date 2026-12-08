package gui

import (
	"cmp"
	"fmt"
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
	sortKeyCount
)

// sortSpec is one page's order. reverse flips the default direction of name, installs and size.
type sortSpec struct {
	key     sortKey
	reverse bool
}

func (k sortKey) reversible() bool {
	return k == sortName || k == sortInstalls || k == sortSize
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
	kb, ok := m.sizes[row.Kind+"/"+row.Name[strings.LastIndex(row.Name, "/")+1:]]
	return kb, ok && row.Installed
}

// compareRows orders two rows for the page's sort. Rows that tie keep their loaded order, which is by name.
func (m model) compareRows(spec sortSpec) func(a, b commands.Entry) int {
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
		return func(a, b commands.Entry) int {
			return cmp.Compare(btoi(a.Kind != first), btoi(b.Kind != first))
		}
	case sortInstalls:
		return func(a, b commands.Entry) int {
			return flip(cmp.Compare(m.installCount(b), m.installCount(a)))
		}
	case sortSize:
		return func(a, b commands.Entry) int {
			sizeA, knownA := m.installedSize(a)
			sizeB, knownB := m.installedSize(b)
			if knownA != knownB {
				return btoi(!knownA) - btoi(!knownB) // Unknown sizes stay at the bottom either way.
			}
			return flip(cmp.Compare(sizeB, sizeA))
		}
	}
	return func(a, b commands.Entry) int {
		return flip(cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Kind, b.Kind)))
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
