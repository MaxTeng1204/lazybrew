package gui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// runCmds runs a command and feeds every message it produces back into the model, including batches.
func runCmds(m model, cmd tea.Cmd) model {
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			m = runCmds(m, c)
		}
	case nil:
	default:
		updated, next := m.Update(msg)
		m = runCmds(updated.(model), next)
	}
	return m
}

// A finished upgrade must drop the package from Outdated, whichever tab it was started from.
func TestUpgradeRemovesThePackageFromOutdated(t *testing.T) {
	for _, start := range []page{outdatedPage, installedPage} {
		t.Run(pageNames[start], func(t *testing.T) {
			state := filepath.Join(t.TempDir(), "outdated")
			if err := os.WriteFile(state, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			brew := fakeBrew(t, fmt.Sprintf(`
case "$1" in
outdated) if [ -f '%[1]s' ]; then echo '{"formulae":[{"name":"git","installed_versions":["2.54"],"current_version":"2.55"}],"casks":[]}'; else echo '{"formulae":[],"casks":[]}'; fi;;
info) echo '{"formulae":[{"name":"git","installed":[{"version":"2.55"}]}],"casks":[]}';;
upgrade) echo upgrading; rm -f '%[1]s';;
*) echo '[]';;
esac`, state))
			m := newTestModel(brew)
			m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 30})
			m = runCmds(m, m.load(installedPage))
			m.switchPage(outdatedPage)
			m = runCmds(m, readPage(context.Background(), brew, outdatedPage, m.pages[outdatedPage].request, ""))
			m.switchPage(start)
			if got := names(m); !slices.Equal(got, []string{"git"}) {
				t.Fatalf("setup: %v", got)
			}

			updated, cmd := m.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
			m = startTestCommand(t, updated.(model), cmd)
			for range 100 {
				msg := nextCommandEvent(t, m.command)
				updated, next := m.Update(msg)
				m = updated.(model)
				if _, done := msg.(commandFinished); done {
					m = runCmds(m, next)
					break
				}
			}
			if m.running || m.mode != browseMode {
				t.Fatalf("the upgrade should have finished with focus on the list: running %v, mode %v", m.running, m.mode)
			}
			m = runCmds(m, m.switchPage(outdatedPage))
			if got := names(m); len(got) != 0 {
				t.Fatalf("Outdated still lists %v after the upgrade", got)
			}
		})
	}
}
