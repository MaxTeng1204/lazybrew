package gui

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func TestTerminalThemes(t *testing.T) {
	for _, theme := range []struct {
		name       string
		background color.Color
		accent     string
		border     string
	}{
		{name: "unknown"},
		{name: "light", background: color.White, accent: "24", border: "240"},
		{name: "dark", background: color.Black, accent: "80", border: "248"},
	} {
		for _, size := range [][2]int{{44, 14}, {100, 30}} {
			t.Run(fmt.Sprintf("%s/%dx%d", theme.name, size[0], size[1]), func(t *testing.T) {
				m := newTestModel("/unused/brew")
				m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
					{Name: "first", Kind: commands.Formula, Installed: true},
					{Name: "git", Kind: commands.Formula, Installed: true},
				}})
				m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown})
				m = updateModel(m, tea.BackgroundColorMsg{Color: theme.background})
				checkSize := func(screen string) {
					t.Helper()
					if w, h := lipgloss.Size(screen); w != size[0] || h != size[1] {
						t.Fatalf("theme rendered %dx%d, expected %dx%d", w, h, size[0], size[1])
					}
				}
				screen := m.render()
				checkSize(screen)
				if row, _ := m.selected(); row.Name != "git" {
					t.Fatalf("theme change moved the selection to %q", row.Name)
				}
				cursor := m.theme.selected
				if !strings.Contains(screen, strings.TrimSuffix(cursor.Render(listIcon(commands.Entry{Kind: commands.Formula})+" git"), "\x1b[m")) {
					t.Fatalf("selected row missing its style: %q", screen)
				}
				if theme.background == nil {
					if !cursor.GetReverse() || m.theme.accent != nil || m.theme.border != nil {
						t.Fatal("unknown terminal background should use its default colors and reverse the selected row")
					}
				} else if m.theme.accent != lipgloss.Color(theme.accent) || m.theme.border != lipgloss.Color(theme.border) ||
					!cursor.GetUnderline() || cursor.GetBackground() != m.theme.accent {
					t.Fatal("expected the matching palette and an underlined selection")
				}

				layout := m.layout(len(m.footer()))
				m = click(m, layout.left+2, layout.detailTop()+2)
				screen = m.render()
				checkSize(screen)
				title := fmt.Sprintf("Details · %d%%", int(m.output.ScrollPercent()*100))
				if !m.focusedDetails() ||
					!strings.Contains(screen, heading.Foreground(m.theme.accent).Underline(true).UnderlineSpaces(true).Render(title)) {
					t.Fatalf("focused Details should have an underlined title in the active color: %q", screen)
				}
				m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
				if m.mode != browseMode {
					t.Fatal("Escape should return focus to the list")
				}

				m = updateModel(m, tea.KeyPressMsg{Code: '?', Text: "?"})
				screen = m.render()
				checkSize(screen)
				if plain := ansi.Strip(screen); !strings.Contains(plain, "Keybindings") || !strings.Contains(plain, "Esc/q/? close") {
					t.Fatal("help is missing its title or close hint")
				}
				m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})

				m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDelete})
				screen = m.render()
				checkSize(screen)
				if plain := ansi.Strip(screen); m.mode != confirmMode ||
					!strings.Contains(plain, "brew uninstall") || !strings.Contains(plain, "y confirm") ||
					!strings.Contains(plain, "n/Esc cancel") {
					t.Fatalf("confirmation missing its preview or controls: %s", plain)
				}
				next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
				m = next.(model)
				if m.mode != browseMode || m.running || cmd != nil {
					t.Fatal("Escape should cancel without running the command")
				}
			})
		}
	}
}

func TestPaneBorderTitleKeepsContentAndCorners(t *testing.T) {
	m := newTestModel("/unused/brew")
	for _, title := range []string{"Discover", "Discover / 界界界界界界界界"} {
		screen := ansi.Strip(m.panel(title, "First row\nLast row", 22, 4, true))
		lines := strings.Split(screen, "\n")
		if w, h := lipgloss.Size(screen); w != 22 || h != 4 {
			t.Fatalf("panel rendered %dx%d: %q", w, h, screen)
		}
		if !strings.HasPrefix(lines[0], "╭─ Discover") || !strings.HasSuffix(lines[0], "─╮") {
			t.Fatalf("title should sit between the top corners: %q", lines[0])
		}
		if !strings.Contains(lines[1], "First row") || !strings.Contains(lines[2], "Last row") {
			t.Fatalf("both rows should fit below the top border: %q", screen)
		}
	}
}
