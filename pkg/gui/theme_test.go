package gui

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
	"github.com/charmbracelet/x/ansi"
)

func TestThemesAndLightDarkAdaptation(t *testing.T) {
	for id := range themeCount {
		spec := &themeSpecs[id]
		for _, tc := range []struct {
			name       string
			background color.Color
			want       themeColors
		}{
			{"unknown", nil, spec.dark},
			{"dark", color.Black, spec.dark},
			{"light", color.White, spec.light},
		} {
			for _, size := range [][2]int{{44, 14}, {100, 30}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", spec.id, tc.name, size[0], size[1]), func(t *testing.T) {
					m := newTestModel("/unused/brew")
					m.applyTheme(id)
					m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
					m = updateModel(m, pageLoaded{page: installedPage, rows: []commands.Entry{
						{Name: "first", Kind: commands.Formula, Installed: true},
						{Name: "git", Kind: commands.Formula, Installed: true},
					}})
					m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown})
					m = updateModel(m, tea.BackgroundColorMsg{Color: tc.background})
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
					if cursor.GetUnderline() {
						t.Fatal("selected row should not be underlined")
					}
					want := tc.want
					if m.theme.accent != lipgloss.Color(want.accent) || m.theme.border != lipgloss.Color(want.border) || m.theme.title != lipgloss.Color(want.title) {
						t.Fatal("wrong accent, border or title for this background")
					}
					if id == themeTerminal {
						if !cursor.GetBold() || !cursor.GetReverse() || cursor.GetForeground() != (lipgloss.NoColor{}) || cursor.GetBackground() != (lipgloss.NoColor{}) {
							t.Fatal("terminal theme should select the row with bold reverse and default colors")
						}
					} else if cursor.GetForeground() != lipgloss.Color(want.selectedFg) || cursor.GetBackground() != lipgloss.Color(want.selectedBg) {
						t.Fatal("selected row should use the theme selection colors")
					}
					if !strings.Contains(screen, strings.TrimSuffix(cursor.Render(listIcon(commands.Entry{Kind: commands.Formula})+" git"), "\x1b[m")) {
						t.Fatalf("selected row missing its style: %q", screen)
					}

					layout := m.layout(len(m.cachedFooter()))
					m = click(m, layout.left+2, layout.detailTop()+2)
					screen = m.render()
					checkSize(screen)
					title := fmt.Sprintf("Details · %d%%", int(m.output.ScrollPercent()*100))
					if !m.focusedDetails() || !strings.Contains(screen, heading.Foreground(m.theme.accent).Render(title)) {
						t.Fatalf("focused Details should render its title in the theme accent: %q", screen)
					}
					m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
					if m.mode != browseMode {
						t.Fatal("Escape should return focus to the list")
					}
				})
			}
		}
	}
}

func TestThemeColorsFollowPreviewAndFocusedDetails(t *testing.T) {
	m := goldenModel(t, 120, 30)
	m = press(m, "T", "down")
	_, body, _ := m.renderedSummary(m.layout(len(m.cachedFooter())).right - 4)
	if !strings.Contains(body, lipgloss.NewStyle().Foreground(lipgloss.Color("#0db9d7")).Render("Kind")) {
		t.Fatalf("preview should recolor cached labels with Tokyo Night cyan: %q", body)
	}
	m = press(m, "esc", "T", "6")
	screen := m.render()
	for _, sample := range []string{
		heading.Foreground(lipgloss.Color("#ff79c6")).Render("Tab"),
		lipgloss.NewStyle().Foreground(lipgloss.Color("#50fa7b")).Render("2.54"),
	} {
		if !strings.Contains(screen, sample) {
			t.Errorf("missing Dracula style %q", sample)
		}
	}
	m = press(m, "l", "down")
	offset := m.output.YOffset()
	m = updateModel(m, tea.BackgroundColorMsg{Color: color.White})
	if offset == 0 || m.output.YOffset() != offset || !strings.Contains(m.output.GetContent(), lipgloss.NewStyle().Foreground(lipgloss.Color("#036a96")).Render("Kind")) {
		t.Fatal("focused Details should switch to Alucard labels and keep its scroll position")
	}
}

func TestThemeStatusColorsRespectSelection(t *testing.T) {
	m := goldenModel(t, 120, 30)
	m.applyTheme(themeNord)
	m.page = servicesPage
	rows := []commands.Entry{{Status: "started"}, {Status: "error"}, {Status: "started"}}
	m.listOffset = 1
	m.table.SetCursor(1)
	cells := m.tableRows(rows[1:])
	if cells[0][1] != " error" || cells[1][1] != heading.Foreground(lipgloss.Color("#a3be8c")).Render(" started") {
		t.Fatalf("selected row must keep its own style and started should use Nord green: %q", cells)
	}
	m.table.SetCursor(2)
	if got := m.tableRows(rows[1:])[0][1]; got != heading.Foreground(m.theme.failure).Render(" error") {
		t.Fatalf("unselected error missing failure color: %q", got)
	}
}

func TestThemePickerPreviewApplyAndCancel(t *testing.T) {
	m := goldenModel(t, 100, 24)
	if m.themeID != themeTerminal {
		t.Fatalf("default theme = %v, want Terminal", m.themeID)
	}

	m = updateModel(m, tea.KeyPressMsg{Code: 'T', Text: "T"})
	if m.mode != themeMode || m.themeCursor != 0 {
		t.Fatalf("T should open the theme picker on the active theme: mode=%v cursor=%d", m.mode, m.themeCursor)
	}
	screen := m.render()
	if w, h := lipgloss.Size(screen); w != 100 || h != 24 {
		t.Fatalf("theme picker rendered %dx%d, want 100x24", w, h)
	}
	plain := ansi.Strip(screen)
	if !strings.Contains(plain, "1 ● Terminal") || !strings.Contains(plain, "2   Tokyo Night") || !strings.Contains(plain, "3   Catppuccin") {
		t.Fatalf("theme picker missing expected presets:\n%s", plain)
	}

	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if m.themeID != themeTokyoNight {
		t.Fatalf("moving in the picker should live-preview Tokyo Night, got %v", m.themeID)
	}
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.mode != browseMode || m.themeID != themeTerminal {
		t.Fatalf("Esc should cancel and restore previous theme: mode=%v theme=%v", m.mode, m.themeID)
	}

	m = updateModel(m, tea.KeyPressMsg{Code: 'T', Text: "T"})
	next, cmd := m.Update(tea.KeyPressMsg{Code: '3', Text: "3"})
	m = next.(model)
	if m.mode != browseMode || m.themeID != themeCatppuccin || cmd == nil || !strings.Contains(m.notice, "Catppuccin") {
		t.Fatalf("picking 3 should apply Catppuccin and schedule save: mode=%v theme=%v notice=%q", m.mode, m.themeID, m.notice)
	}

	// Click outside cancels; click on row applies.
	m = updateModel(m, tea.KeyPressMsg{Code: 'T', Text: "T"})
	m = updateModel(m, tea.KeyPressMsg{Code: tea.KeyDown}) // preview Nord
	m = click(m, 0, 0)                                     // outside popup
	if m.mode != browseMode || m.themeID != themeCatppuccin {
		t.Fatalf("clicking outside should cancel and restore Catppuccin: mode=%v theme=%v", m.mode, m.themeID)
	}

	m = updateModel(m, tea.KeyPressMsg{Code: 'T', Text: "T"})
	width, height := m.themePopupSize()
	x, y := (m.width-width)/2, (m.height-height)/2
	m = click(m, x+3, y+1+int(themeGruvbox))
	if m.mode != browseMode || m.themeID != themeGruvbox {
		t.Fatalf("clicking Gruvbox row should apply it: mode=%v theme=%v", m.mode, m.themeID)
	}
}

func TestThemePickerAtMinimumSize(t *testing.T) {
	m := press(goldenModel(t, minTerminalWidth, minTerminalHeight), "T")
	screen := ansi.Strip(m.render())
	if w, h := lipgloss.Size(screen); w != minTerminalWidth || h != minTerminalHeight {
		t.Fatalf("theme picker rendered %dx%d at minimum size", w, h)
	}
	for _, spec := range themeSpecs {
		if !strings.Contains(screen, spec.name) {
			t.Errorf("%s missing from picker:\n%s", spec.name, screen)
		}
	}
	m = press(m, "8")
	if m.mode != browseMode || m.themeID != themeRosePine {
		t.Fatalf("8 should select Rosé Pine, got mode=%v theme=%v", m.mode, m.themeID)
	}
}

func TestThemePersistenceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lazybrew", "theme")
	for _, missing := range []string{"", path} {
		if id, ok := loadThemeFrom(missing); id != themeTerminal || ok {
			t.Fatalf("missing theme config returned %v, %v; want Terminal, false", id, ok)
		}
	}
	for want := range themeCount {
		saveThemeTo(path, want)
		if id, ok := loadThemeFrom(path); !ok || id != want {
			t.Fatalf("round-trip got %v, %v; want %s", id, ok, themeSpecs[want].name)
		}
	}
	if err := os.WriteFile(path, []byte("unknown-theme\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if id, ok := loadThemeFrom(path); id != themeTerminal || ok {
		t.Fatalf("unknown theme name returned %v, %v; want Terminal, false", id, ok)
	}

	m := newTestModel("/unused/brew")
	m = updateModel(m, savedThemeLoaded{id: themeCatppuccin, ok: true})
	if m.themeID != themeCatppuccin {
		t.Fatalf("savedThemeLoaded did not apply Catppuccin: %v", m.themeID)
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
