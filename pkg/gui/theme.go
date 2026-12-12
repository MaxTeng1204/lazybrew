package gui

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type themeID int

const (
	themeTokyoNight themeID = iota
	themeCatppuccin
	themeNord
	themeGruvbox
	themeTerminal
	themeCount
)

type palette struct {
	accent, gold, border color.Color
	selected             lipgloss.Style
}

func (p palette) highlight() lipgloss.Style {
	return heading.Foreground(p.accent)
}

type themeSpec struct {
	id   string
	name string
	// light is used only when the terminal explicitly reports a light background.
	dark, light func() palette
}

func makePalette(accent, gold, border, selectedFg string) palette {
	a := lipgloss.Color(accent)
	return palette{
		accent:   a,
		gold:     lipgloss.Color(gold),
		border:   lipgloss.Color(border),
		selected: heading.Foreground(lipgloss.Color(selectedFg)).Background(a),
	}
}

var themeSpecs = [themeCount]themeSpec{
	themeTokyoNight: {
		id:    "tokyo-night",
		name:  "Tokyo Night",
		dark:  func() palette { return makePalette("#7aa2f7", "#e0af68", "#565f89", "#1a1b26") },
		light: func() palette { return makePalette("#2e7de9", "#8c6c3e", "#8990b3", "#e1e2e7") },
	},
	themeCatppuccin: {
		id:    "catppuccin",
		name:  "Catppuccin",
		dark:  func() palette { return makePalette("#cba6f7", "#f9e2af", "#6c7086", "#11111b") },
		light: func() palette { return makePalette("#8839ef", "#df8e1d", "#9ca0b0", "#eff1f5") },
	},
	themeNord: {
		id:    "nord",
		name:  "Nord",
		dark:  func() palette { return makePalette("#88c0d0", "#ebcb8b", "#4c566a", "#2e3440") },
		light: func() palette { return makePalette("#5e81ac", "#a37b2c", "#8893a6", "#eceff4") },
	},
	themeGruvbox: {
		id:    "gruvbox",
		name:  "Gruvbox",
		dark:  func() palette { return makePalette("#83a598", "#fabd2f", "#665c54", "#282828") },
		light: func() palette { return makePalette("#076678", "#b57614", "#928374", "#fbf1c7") },
	},
	themeTerminal: {
		id:   "terminal",
		name: "Terminal",
		dark: func() palette {
			return palette{
				accent:   lipgloss.Color("4"),
				gold:     lipgloss.Color("3"),
				border:   lipgloss.Color("8"),
				selected: heading.Reverse(true),
			}
		},
		light: func() palette {
			return palette{
				accent:   lipgloss.Color("4"),
				gold:     lipgloss.Color("3"),
				border:   lipgloss.Color("8"),
				selected: heading.Reverse(true),
			}
		},
	},
}

func themePalette(id themeID, background tea.BackgroundColorMsg) palette {
	if id < 0 || id >= themeCount {
		id = themeTokyoNight
	}
	spec := themeSpecs[id]
	if background.Color != nil && !background.IsDark() {
		return spec.light()
	}
	return spec.dark()
}

func parseThemeID(name string) (themeID, bool) {
	name = strings.TrimSpace(strings.ToLower(name))
	for id, spec := range themeSpecs {
		if spec.id == name {
			return themeID(id), true
		}
	}
	return themeTokyoNight, false
}

type savedThemeLoaded struct {
	id themeID
	ok bool
}

func themeConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "lazybrew", "theme")
}

func loadThemeFrom(path string) (themeID, bool) {
	if path == "" {
		return themeTokyoNight, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return themeTokyoNight, false
	}
	return parseThemeID(string(raw))
}

func saveThemeTo(path string, id themeID) {
	if path == "" || id < 0 || id >= themeCount {
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "theme-*.tmp")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	if _, err := tmp.WriteString(themeSpecs[id].id + "\n"); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
	}
}

func loadSavedTheme() tea.Msg {
	id, ok := loadThemeFrom(themeConfigPath())
	return savedThemeLoaded{id: id, ok: ok}
}

func saveThemeCmd(id themeID) tea.Cmd {
	path := themeConfigPath()
	return func() tea.Msg {
		saveThemeTo(path, id)
		return nil
	}
}

func (m *model) applyTheme(id themeID) {
	m.themeID = id
	m.theme = themePalette(id, m.terminalBg)
	m.themeVersion++
	m.table.SetStyles(m.theme.tableStyles())
	input := m.input.Styles()
	input.Focused.Prompt = m.theme.highlight()
	input.Focused.Placeholder = lipgloss.NewStyle().Foreground(m.theme.border)
	input.Cursor.Color = m.theme.accent
	m.input.SetStyles(input)
}

func (m *model) openTheme() {
	m.mode = themeMode
	m.themeBefore = m.themeID
	m.themeCursor = int(m.themeID)
}

func (m *model) cancelTheme() {
	m.applyTheme(m.themeBefore)
	m.mode = browseMode
}

func (m *model) chooseTheme(id themeID) tea.Cmd {
	m.applyTheme(id)
	m.mode = browseMode
	m.notice = "Theme: " + themeSpecs[id].name
	return saveThemeCmd(id)
}

func (m *model) themeKeyPress(key string) tea.Cmd {
	switch key {
	case "esc", "q", "T":
		m.cancelTheme()
	case "up", "k":
		m.themeCursor = max(0, m.themeCursor-1)
		m.applyTheme(themeID(m.themeCursor))
	case "down", "j":
		m.themeCursor = min(int(themeCount)-1, m.themeCursor+1)
		m.applyTheme(themeID(m.themeCursor))
	case "enter":
		return m.chooseTheme(themeID(m.themeCursor))
	default:
		if len(key) == 1 && key[0] >= '1' && key[0] < '1'+byte(themeCount) {
			return m.chooseTheme(themeID(key[0] - '1'))
		}
	}
	return nil
}

func (m model) themePopupSize() (width, height int) {
	// Options, a blank line, a hint line and two borders.
	return min(40, m.width-4), int(themeCount) + 4
}

func (m model) themePopup() string {
	width, height := m.themePopupSize()
	inner := width - 4
	lines := make([]string, 0, height)
	for id := range themeCount {
		marker := " "
		if id == m.themeBefore {
			marker = "●"
		}
		p := themePalette(id, m.terminalBg)
		swatch := lipgloss.NewStyle().Foreground(p.accent).Render("■") +
			lipgloss.NewStyle().Foreground(p.gold).Render("■")
		label := fmt.Sprintf("%d %s %s", id+1, marker, themeSpecs[id].name)
		label = ansi.Truncate(label, max(1, inner-3), "…")
		pad := max(1, inner-ansi.StringWidth(label)-2)
		if int(id) == m.themeCursor {
			line := label + strings.Repeat(" ", pad) + "  "
			line = m.theme.selected.Render(ansi.Truncate(line, max(0, inner-2), "")) + swatch
			lines = append(lines, line)
		} else {
			lines = append(lines, label+strings.Repeat(" ", pad)+swatch)
		}
	}
	lines = append(lines, "", m.theme.highlight().Render("Enter")+" apply · "+m.theme.highlight().Render("Esc/q/T")+" cancel")
	return m.panel("Theme", strings.Join(lines, "\n"), width, height, true)
}

// clickTheme selects the option under the pointer; a click outside the popup cancels and restores the previous theme.
func (m *model) clickTheme(msg tea.MouseClickMsg) tea.Cmd {
	width, height := m.themePopupSize()
	x, y := (m.width-width)/2, (m.height-height)/2
	if msg.X < x || msg.X >= x+width || msg.Y < y || msg.Y >= y+height {
		m.cancelTheme()
		return nil
	}
	if option := msg.Y - y - 1; option >= 0 && option < int(themeCount) {
		return m.chooseTheme(themeID(option))
	}
	return nil
}
