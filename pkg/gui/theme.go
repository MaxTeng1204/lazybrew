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
	themeTerminal themeID = iota
	themeTokyoNight
	themeCatppuccin
	themeNord
	themeGruvbox
	themeDracula
	themeKanagawa
	themeRosePine
	themeCount
)

type palette struct {
	accent, title, border, key, info color.Color
	success, warning, failure        color.Color
	selected                         lipgloss.Style
}

func (p palette) highlight() lipgloss.Style {
	return heading.Foreground(p.accent)
}

func (p palette) shortcut() lipgloss.Style {
	return heading.Foreground(p.key)
}

type themeColors struct {
	accent, title, border, key, info string
	success, warning, failure        string
	selectedFg, selectedBg           string
}

type themeSpec struct {
	id, name    string
	dark, light themeColors
}

var themeSpecs = [themeCount]themeSpec{
	themeTerminal: {
		id: "terminal", name: "Terminal",
		dark: themeColors{
			accent: "4", title: "3", border: "8",
			key: "13", info: "6",
			success: "2", warning: "11", failure: "9",
		},
		light: themeColors{
			accent: "4", title: "3", border: "8",
			key: "5", info: "6",
			success: "2", warning: "3", failure: "1",
		},
	},
	themeTokyoNight: {
		id: "tokyo-night", name: "Tokyo Night",
		dark: themeColors{
			accent: "#7aa2f7", title: "#ff9e64", border: "#858ebc",
			key: "#bb9af7", info: "#0db9d7",
			success: "#9ece6a", warning: "#e0af68", failure: "#f7768e",
			selectedFg: "#c0caf5", selectedBg: "#283457",
		},
		light: themeColors{
			accent: "#2059b1", title: "#993f05", border: "#515a7d",
			key: "#7933c0", info: "#006578",
			success: "#48612f", warning: "#735718", failure: "#a92e30",
			selectedFg: "#28478d", selectedBg: "#b7c1e3",
		},
	},
	themeCatppuccin: {
		id: "catppuccin", name: "Catppuccin",
		dark: themeColors{
			accent: "#cba6f7", title: "#fab387", border: "#9399b2",
			key: "#89b4fa", info: "#94e2d5",
			success: "#a6e3a1", warning: "#f9e2af", failure: "#f38ba8",
			selectedFg: "#11111b", selectedBg: "#cba6f7",
		},
		light: themeColors{
			accent: "#8839ef", title: "#a54208", border: "#5c5f77",
			key: "#1558d7", info: "#106c72",
			success: "#286e1b", warning: "#855900", failure: "#d20f39",
			selectedFg: "#eff1f5", selectedBg: "#8839ef",
		},
	},
	themeNord: {
		id: "nord", name: "Nord",
		dark: themeColors{
			accent: "#88c0d0", title: "#eceff4", border: "#a0acc0",
			key: "#8fbcbb", info: "#81a1c1",
			success: "#a3be8c", warning: "#ebcb8b", failure: "#df878f",
			selectedFg: "#d8dee9", selectedBg: "#434c5e",
		},
		light: themeColors{
			accent: "#286c83", title: "#2e3440", border: "#596579",
			key: "#2f6d5f", info: "#45678f",
			success: "#48652f", warning: "#7c5d28", failure: "#a23f4b",
			selectedFg: "#eceff4", selectedBg: "#45678f",
		},
	},
	themeGruvbox: {
		id: "gruvbox", name: "Gruvbox",
		dark: themeColors{
			accent: "#83a598", title: "#fabd2f", border: "#a89984",
			key: "#d3869b", info: "#8ec07c",
			success: "#b8bb26", warning: "#fe8019", failure: "#fb694f",
			selectedFg: "#ebdbb2", selectedBg: "#665c54",
		},
		light: themeColors{
			accent: "#076678", title: "#8a5c10", border: "#665c54",
			key: "#8f3f71", info: "#3c6b4c",
			success: "#69650c", warning: "#af3a03", failure: "#9d0006",
			selectedFg: "#3c3836", selectedBg: "#bdae93",
		},
	},
	themeDracula: {
		id: "dracula", name: "Dracula",
		dark: themeColors{
			accent: "#bd93f9", title: "#f1fa8c", border: "#8292c4",
			key: "#ff79c6", info: "#8be9fd",
			success: "#50fa7b", warning: "#ffb86c", failure: "#ff6e6e",
			selectedFg: "#f8f8f2", selectedBg: "#44475a",
		},
		light: themeColors{
			accent: "#644ac9", title: "#846e15", border: "#6c664b",
			key: "#a3144d", info: "#036a96",
			success: "#14710a", warning: "#a34d14", failure: "#cb3a2a",
			selectedFg: "#1f1f1f", selectedBg: "#cfcfde",
		},
	},
	themeKanagawa: {
		id: "kanagawa", name: "Kanagawa",
		dark: themeColors{
			accent: "#7e9cd8", title: "#e6c384", border: "#939287",
			key: "#b8b4d0", info: "#7aa89f",
			success: "#98bb6c", warning: "#ff9e3b", failure: "#ff5d62",
			selectedFg: "#dcd7ba", selectedBg: "#223249",
		},
		light: themeColors{
			accent: "#455f8d", title: "#6a602e", border: "#545464",
			key: "#624c83", info: "#38666a",
			success: "#48652f", warning: "#984800", failure: "#b02d3f",
			selectedFg: "#43436c", selectedBg: "#c9cbd1",
		},
	},
	themeRosePine: {
		id: "rose-pine", name: "Rosé Pine",
		dark: themeColors{
			accent: "#c4a7e7", title: "#ebbcba", border: "#908caa",
			key: "#5099b7", info: "#9ccfd8",
			success: "#95b1ac", warning: "#f6c177", failure: "#eb6f92",
			selectedFg: "#e0def4", selectedBg: "#403d52",
		},
		light: themeColors{
			accent: "#286983", title: "#99534f", border: "#69657d",
			key: "#75608f", info: "#3d7075",
			success: "#456c62", warning: "#8d5c16", failure: "#9b506d",
			selectedFg: "#464261", selectedBg: "#dfdad9",
		},
	},
}

func themePalette(id themeID, background tea.BackgroundColorMsg) palette {
	if id < 0 || id >= themeCount {
		id = themeTerminal
	}
	spec := &themeSpecs[id]
	c := &spec.dark
	if background.Color != nil && !background.IsDark() {
		c = &spec.light
	}
	selected := heading.Reverse(true)
	if id != themeTerminal {
		selected = heading.Foreground(lipgloss.Color(c.selectedFg)).Background(lipgloss.Color(c.selectedBg))
	}
	return palette{
		accent: lipgloss.Color(c.accent), title: lipgloss.Color(c.title), border: lipgloss.Color(c.border),
		key: lipgloss.Color(c.key), info: lipgloss.Color(c.info),
		success: lipgloss.Color(c.success), warning: lipgloss.Color(c.warning), failure: lipgloss.Color(c.failure),
		selected: selected,
	}
}

func parseThemeID(name string) (themeID, bool) {
	name = strings.TrimSpace(strings.ToLower(name))
	for id := range themeSpecs {
		if themeSpecs[id].id == name {
			return themeID(id), true
		}
	}
	return themeTerminal, false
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
		return themeTerminal, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return themeTerminal, false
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
		swatches := [...]color.Color{p.accent, p.key, p.info, p.title, p.success, p.warning, p.failure}
		label := fmt.Sprintf("%d %s %s", id+1, marker, themeSpecs[id].name)
		labelWidth := inner - len(swatches)
		label = ansi.Truncate(label, labelWidth-1, "…")
		line := label + strings.Repeat(" ", labelWidth-ansi.StringWidth(label))
		if int(id) == m.themeCursor {
			line = m.theme.selected.Render(line)
		}
		for _, swatch := range swatches {
			line += lipgloss.NewStyle().Foreground(swatch).Render("■")
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", m.theme.shortcut().Render("Enter")+" apply · "+m.theme.shortcut().Render("Esc/q/T")+" cancel")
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
