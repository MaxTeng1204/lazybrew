package gui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

func TestInstalledFormulaShowsReasonAndDependentsShortcut(t *testing.T) {
	brew := fakeBrew(t, `
case "$*" in
  'info --json=v2 --installed')
    printf '%s\n' '{"formulae":[{"name":"zstd","installed":[{"version":"1.5.7","installed_on_request":false}]}]}' ;;
  *) exit 2 ;;
esac
`)
	m := newTestModel(brew)
	m = updateModel(m, readPage(context.Background(), brew, installedPage, 0, "")())
	_, summary := m.summary(54)
	if !strings.Contains(squash(summary), "Reason Installed as a dependency") || !strings.Contains(summary, "D  Show installed dependents") {
		t.Fatalf("missing install reason or shortcut in Details: %q", summary)
	}
	for _, label := range []string{"Dependency tree", "Show installed dependents"} {
		if !strings.Contains(m.keyboardHelp(), label) {
			t.Errorf("keyboard help is missing %q", label)
		}
	}
	for _, tt := range []struct {
		key  rune
		want string
	}{
		{'d', "brew deps --tree --formula zstd"},
		{'D', "brew uses --installed zstd"},
	} {
		next, cmd := m.Update(tea.KeyPressMsg{Code: tt.key, Text: string(tt.key)})
		if got := commands.ShowCommand(next.(model).pending.args); cmd == nil || got != tt.want {
			t.Errorf("key %c ran %q, want %q", tt.key, got, tt.want)
		}
	}
}
