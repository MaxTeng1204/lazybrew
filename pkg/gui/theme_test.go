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
		name                             string
		id                               themeID
		background                       color.Color
		accent, gold, border, selectedFg string
	}{
		{"terminal-default", themeTerminal, nil, "4", "3", "8", ""},
		{"terminal-dark", themeTerminal, color.Black, "4", "3", "8", ""},
		{"terminal-light", themeTerminal, color.White, "4", "3", "8", ""},
		{"tokyo-night-unknown-background", themeTokyoNight, nil, "#7aa2f7", "#e0af68", "#858ebc", "#1a1b26"},
		{"tokyo-night-dark", themeTokyoNight, color.Black, "#7aa2f7", "#e0af68", "#858ebc", "#1a1b26"},
		{"tokyo-night-light", themeTokyoNight, color.White, "#3456aa", "#7b5b2b", "#535c81", "#e1e2e7"},
		{"catppuccin-dark", themeCatppuccin, color.Black, "#cba6f7", "#f9e2af", "#6c7086", "#11111b"},
		{"catppuccin-light", themeCatppuccin, color.White, "#8839ef", "#df8e1d", "#9ca0b0", "#eff1f5"},
		{"nord-dark", themeNord, color.Black, "#88c0d0", "#ebcb8b", "#a0acc0", "#2e3440"},
		{"nord-light", themeNord, color.White, "#45678f", "#7c5d28", "#596579", "#eceff4"},
		{"gruvbox-dark", themeGruvbox, color.Black, "#8ec07c", "#fabd2f", "#a89984", "#282828"},
		{"gruvbox-light", themeGruvbox, color.White, "#076678", "#8f3f00", "#665c54", "#fbf1c7"},
		{"dracula-dark", themeDracula, color.Black, "#bd93f9", "#f1fa8c", "#8292c4", "#282a36"},
		{"dracula-light", themeDracula, color.White, "#644ac9", "#846e15", "#6c664b", "#fffbeb"},
		{"kanagawa-dark", themeKanagawa, color.Black, "#7e9cd8", "#e6c384", "#938aa9", "#1f1f28"},
		{"kanagawa-light", themeKanagawa, color.White, "#4d699b", "#79643f", "#545464", "#f2ecbc"},
		{"rose-pine-dark", themeRosePine, color.Black, "#c4a7e7", "#f6c177", "#908caa", "#191724"},
		{"rose-pine-light", themeRosePine, color.White, "#286983", "#a25269", "#575279", "#faf4ed"},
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
				if m.theme.gold != lipgloss.Color(tc.gold) {
					t.Errorf("gold accent = %v, want %s", m.theme.gold, tc.gold)
				}
				if tc.selectedFg != "" && cursor.GetForeground() != lipgloss.Color(tc.selectedFg) {
					t.Errorf("selected row foreground = %v, want %s", cursor.GetForeground(), tc.selectedFg)
				}
				if tc.id == themeTerminal {
					if !cursor.GetBold() || !cursor.GetReverse() || cursor.GetForeground() != (lipgloss.NoColor{}) || cursor.GetBackground() != (lipgloss.NoColor{}) {
						t.Fatal("terminal theme should select the row with bold reverse and default colors")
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
