package gui

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

// factKind is one kind of fun fact; each session shows a single randomly chosen kind.
type factKind int

const (
	factBiggest factKind = iota
	factOldest
	factRecent
	factPopularity
	factDependencies
	factKindCount
)

func randomFactKind() factKind { return factKind(rand.IntN(int(factKindCount))) }

// fact is a line or two about the user's own packages. target, when set, is the package Enter jumps to.
type fact struct {
	text   string
	target commands.Entry
}

// funFact works out this session's fact from what is already loaded; it is false while the data it needs is missing.
func (m model) funFact() (fact, bool) {
	if !m.installedInventoryReady() {
		return fact{}, false
	}
	rows := m.pages[installedPage].rows
	switch m.fact {
	case factBiggest:
		var best commands.Entry
		var bestKB, total uint64
		for _, row := range rows {
			if kb, ok := m.installedSize(row); ok {
				total += kb
				if kb > bestKB {
					best, bestKB = row, kb
				}
			}
		}
		if total == 0 {
			return fact{}, false
		}
		return fact{fmt.Sprintf("Biggest: %s · %s (%d%%)", best.Name, commands.FormatSize(bestKB), bestKB*100/total), best}, true
	case factOldest:
		var oldest commands.Entry
		var first int64
		for _, row := range rows {
			if seconds, ok := m.installedTime(row); ok && (first == 0 || seconds < first) {
				oldest, first = row, seconds
			}
		}
		if first == 0 {
			return fact{}, false
		}
		return fact{fmt.Sprintf("Oldest: %s, since %s", oldest.Name, time.Unix(first, 0).Format("2006-01-02")), oldest}, true
	case factRecent:
		if len(m.updated) == 0 {
			return fact{}, false
		}
		since := time.Now().AddDate(0, 0, -30).Unix()
		count := 0
		for _, row := range rows {
			if seconds, ok := m.installedTime(row); ok && seconds >= since {
				count++
			}
		}
		noun := "packages"
		if count == 1 {
			noun = "package"
		}
		return fact{text: fmt.Sprintf("%d %s installed or updated in 30 days", count, noun)}, true
	case factPopularity:
		var most, rarest commands.Entry
		var high, low uint64
		counted := 0
		for _, row := range rows {
			if count, ok := m.installCounts[row.Kind+"/"+row.Name]; ok {
				counted++
				if count > high || most.Name == "" {
					most, high = row, count
				}
				if count < low || rarest.Name == "" {
					rarest, low = row, count
				}
			}
		}
		if counted < 2 {
			return fact{}, false
		}
		text := fmt.Sprintf("Top: %s (%s/30d)\nRarest: %s (%s/30d)", most.Name, commands.FormatInstallCount(high), rarest.Name, commands.FormatInstallCount(low))
		return fact{text, rarest}, true
	default:
		formulae, deps := 0, 0
		for _, row := range rows {
			if row.Kind == commands.Formula {
				formulae++
				if row.Details != nil && row.Details.InstallReason == "Installed as a dependency" {
					deps++
				}
			}
		}
		if formulae == 0 {
			return fact{}, false
		}
		return fact{text: fmt.Sprintf("%d%% of formulae are deps (%d/%d)", deps*100/formulae, deps, formulae)}, true
	}
}

type emptyLogKey struct {
	installedReady   bool
	installedRequest uint64
	installedCount   int
	sizesRequest     uint64
	sizesCount       int
	updatedCount     int
	countsCount      int
	fact             factKind
}

type emptyLogCache struct {
	valid  bool
	key    emptyLogKey
	text   string
	target commands.Entry
	hasTgt bool
}

func (m model) currentEmptyLogKey() emptyLogKey {
	return emptyLogKey{
		installedReady:   m.installedInventoryReady(),
		installedRequest: m.pages[installedPage].request,
		installedCount:   len(m.pages[installedPage].rows),
		sizesRequest:     m.sizesRequest,
		sizesCount:       len(m.sizes),
		updatedCount:     len(m.updated),
		countsCount:      len(m.installCounts),
		fact:             m.fact,
	}
}

func (m *model) refreshEmptyLogCache() {
	key := m.currentEmptyLogKey()
	if m.emptyLogCache.valid && m.emptyLogCache.key == key {
		return
	}
	f, ok := m.funFact()
	text := m.inventorySummary()
	if ok {
		text += "\n\n★ " + strings.ReplaceAll(f.text, "\n", "\n  ")
	}
	m.emptyLogCache = emptyLogCache{
		valid:  true,
		key:    key,
		text:   text,
		target: f.target,
		hasTgt: ok && f.target.Name != "",
	}
}

func (m model) cachedEmptyLog() string {
	if m.emptyLogCache.valid && m.emptyLogCache.key == m.currentEmptyLogKey() {
		return m.emptyLogCache.text
	}
	return m.emptyLog()
}

func (m model) cachedFactTarget() (commands.Entry, bool) {
	if m.emptyLogCache.valid && m.emptyLogCache.key == m.currentEmptyLogKey() {
		return m.emptyLogCache.target, m.emptyLogCache.hasTgt
	}
	return m.factTarget()
}

// emptyLog is what the Command log shows before any command has run: the inventory, then the session's fun fact.
func (m model) emptyLog() string {
	log := m.inventorySummary()
	if f, ok := m.funFact(); ok {
		log += "\n\n★ " + strings.ReplaceAll(f.text, "\n", "\n  ")
	}
	return log
}

// factTarget is the package the fun fact points at, if any.
func (m model) factTarget() (commands.Entry, bool) {
	f, ok := m.funFact()
	return f.target, ok && f.target.Name != ""
}

// jumpToFact opens the fact's package in the Installed list.
func (m *model) jumpToFact() {
	target, ok := m.factTarget()
	if !ok {
		return
	}
	m.switchPage(installedPage)
	m.mode = browseMode
	m.pages[installedPage].filter = "" // A filter could be hiding it.
	m.syncTable(false)
	if i := slices.IndexFunc(m.visible, func(row commands.Entry) bool { return sameEntry(row, target) }); i >= 0 {
		m.table.SetCursor(i)
		m.keepSelectionVisible()
	}
}
