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
	for _, tc := range []struct {
		name       string
		id         themeID
		background color.Color
		accent     string
		border     string
		gold       string
		selectedFg string
		reverse    bool
	}{
		{name: "tokyo-night-unknown-background", id: themeTokyoNight, accent: "#7aa2f7", border: "#858ebc"},
		{name: "tokyo-night-dark", id: themeTokyoNight, background: lipgloss.Color("#1a1b26"), accent: "#7aa2f7", border: "#858ebc", gold: "#e0af68", selectedFg: "#1a1b26"},
		{name: "tokyo-night-light", id: themeTokyoNight, background: lipgloss.Color("#e1e2e7"), accent: "#3456aa", border: "#535c81", gold: "#7b5b2b", selectedFg: "#e1e2e7"},
		{name: "catppuccin-mocha", id: themeCatppuccin, background: color.Black, accent: "#cba6f7", border: "#6c7086"},
		{name: "catppuccin-latte", id: themeCatppuccin, background: color.White, accent: "#8839ef", border: "#9ca0b0"},
		{name: "nord-dark", id: themeNord, background: lipgloss.Color("#2e3440"), accent: "#88c0d0", gold: "#ebcb8b", border: "#a0acc0", selectedFg: "#2e3440"},
		{name: "nord-light", id: themeNord, background: lipgloss.Color("#eceff4"), accent: "#45678f", gold: "#7c5d28", border: "#596579", selectedFg: "#eceff4"},
		{name: "gruvbox-dark", id: themeGruvbox, background: lipgloss.Color("#282828"), accent: "#8ec07c", border: "#a89984", gold: "#fabd2f", selectedFg: "#282828"},
		{name: "gruvbox-light", id: themeGruvbox, background: lipgloss.Color("#fbf1c7"), accent: "#076678", border: "#665c54", gold: "#8f3f00", selectedFg: "#fbf1c7"},
		{name: "terminal-default", id: themeTerminal, accent: "4", border: "8", reverse: true},
		{name: "terminal-dark", id: themeTerminal, background: color.Black, accent: "4", border: "8", reverse: true},
		{name: "terminal-light", id: themeTerminal, background: color.White, accent: "4", border: "8", reverse: true},
		{name: "dracula-dark", id: themeDracula, background: lipgloss.Color("#282a36"), accent: "#bd93f9", border: "#8292c4", selectedFg: "#282a36"},
		{name: "dracula-light", id: themeDracula, background: lipgloss.Color("#fffbeb"), accent: "#644ac9", border: "#6c664b", selectedFg: "#fffbeb"},
		{name: "kanagawa-dark", id: themeKanagawa, background: color.Black, accent: "#7e9cd8", border: "#938aa9", gold: "#e6c384", selectedFg: "#1f1f28"},
		{name: "kanagawa-light", id: themeKanagawa, background: color.White, accent: "#4d699b", border: "#545464", gold: "#836f4a", selectedFg: "#f2ecbc"},
		{name: "rose-pine-dark", id: themeRosePine, background: color.Black, accent: "#c4a7e7", border: "#908caa", selectedFg: "#191724"},
		{name: "rose-pine-dawn", id: themeRosePine, background: color.White, accent: "#286983", border: "#575279", selectedFg: "#faf4ed"},
	} {
		for _, size := range [][2]int{{44, 14}, {100, 30}} {
			t.Run(fmt.Sprintf("%s/%dx%d", tc.name, size[0], size[1]), func(t *testing.T) {
				m := newTestModel("/unused/brew")
				m.applyTheme(tc.id)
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
				if m.theme.accent != lipgloss.Color(tc.accent) || m.theme.border != lipgloss.Color(tc.border) {
					t.Fatalf("palette mismatch: got accent=%v border=%v", m.theme.accent, m.theme.border)
				}
				if tc.gold != "" && m.theme.gold != lipgloss.Color(tc.gold) {
					t.Errorf("gold accent = %v, want %s", m.theme.gold, tc.gold)
				}
				if tc.selectedFg != "" && cursor.GetForeground() != lipgloss.Color(tc.selectedFg) {
					t.Errorf("selected row foreground = %v, want %s", cursor.GetForeground(), tc.selectedFg)
				}
				if tc.reverse {
					if !cursor.GetBold() || !cursor.GetReverse() || cursor.GetForeground() != (lipgloss.NoColor{}) || cursor.GetBackground() != (lipgloss.NoColor{}) {
						t.Fatal("terminal theme should select the row with bold reverse and default colors")
					}
					if m.theme.gold != lipgloss.Color("3") {
						t.Fatalf("terminal theme gold = %v, want ANSI yellow", m.theme.gold)
					}
				} else if cursor.GetBackground() != m.theme.accent {
					t.Fatal("selected row should use the theme accent as background")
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
	m = click(m, x+3, y+5)
	if m.mode != browseMode || m.themeID != themeGruvbox {
		t.Fatalf("clicking Gruvbox row should apply it: mode=%v theme=%v", m.mode, m.themeID)
	}
}

func TestThemePersistenceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lazybrew", "theme")
	for _, missing := range []string{"", path} {
		if id, ok := loadThemeFrom(missing); id != themeTerminal || ok {
			t.Fatalf("missing theme config returned %v, %v; want Terminal, false", id, ok)
		}
	}
	saveThemeTo(path, themeCatppuccin)
	if id, ok := loadThemeFrom(path); !ok || id != themeCatppuccin {
		t.Fatalf("round-trip got %v, %v; want Catppuccin", id, ok)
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
