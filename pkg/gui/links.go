package gui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

var errNoHomepage = errors.New("no homepage")

// selectedPackage is the highlighted formula or cask; other rows have no web page.
func (m *model) selectedPackage() (commands.Entry, bool) {
	row, ok := m.selected()
	if ok && (row.Kind == commands.Formula || row.Kind == commands.Cask) {
		return row, true
	}
	m.notice = "Select a formula or cask first."
	return commands.Entry{}, false
}

// openFormulaPage opens the package's Homebrew page (B).
func (m *model) openFormulaPage() tea.Cmd {
	row, ok := m.selectedPackage()
	if !ok {
		return nil
	}
	link, ok := commands.FormulaPageURL(row)
	if !ok {
		m.notice = "No Homebrew page for this package."
		return nil
	}
	m.notice = "Opening " + link + "…"
	opener := m.opener
	return func() tea.Msg {
		return linkOpened{url: link, err: commands.OpenURL(context.Background(), opener, link)}
	}
}

// openHomepage opens the package's own homepage (H), reading it from Homebrew when the list has not loaded it.
func (m *model) openHomepage() tea.Cmd {
	row, ok := m.selectedPackage()
	if !ok {
		return nil
	}
	var link string
	if row.Details != nil {
		link = row.Details.Homepage
	}
	m.notice = "Opening homepage…"
	brew, opener := m.brew, m.opener
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if link == "" {
			if details, _ := commands.ReadPackageDetailsContext(ctx, brew, row); details != nil {
				link = details.Homepage
			}
		}
		if link == "" {
			return linkOpened{err: errNoHomepage}
		}
		return linkOpened{url: link, err: commands.OpenURL(ctx, opener, link)}
	}
}
