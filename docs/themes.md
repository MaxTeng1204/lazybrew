# Lazybrew theme colors

Press **T** and move with **↑/↓** to preview a theme. The seven swatches show
focus, shortcut keys, labels, the app title, success, warnings and errors, in
that order. **Enter** saves the preview and **Esc** restores the previous theme.

Lazybrew keeps the terminal background and normal text. It uses the dark
palette until the terminal reports a light background. The selected row and
active tab share a bold foreground and a dedicated fill. Status text and
symbols stay visible even when the terminal has limited color support.

## Palette sources and choices

| Theme | How Lazybrew uses the upstream colors |
| --- | --- |
| [Terminal](https://github.com/xtermjs/xterm.js/blob/master/src/browser/services/ThemeService.ts) | The default uses ANSI blue for focus, magenta for shortcuts, cyan for labels and yellow for the title. Reverse video swaps the terminal’s own foreground and background for selection. |
| [Tokyo Night](https://github.com/folke/tokyonight.nvim/blob/main/lua/tokyonight/colors/init.lua) | Night and Day pair blue focus with magenta keys, cyan labels and orange titles. Selection blends 40% of the theme’s deep blue into its reference background, following the Visual highlight. |
| [Catppuccin](https://github.com/catppuccin/catppuccin/blob/main/docs/style-guide.md) | Mocha and Latte pair mauve focus with peach titles, blue keys and teal labels. A solid mauve selection works in terminals without translucent fills. Green, yellow and red retain their status meanings. |
| [Nord](https://github.com/nordtheme/nord/blob/develop/src/nord.css) | Frost supplies cyan focus, teal keys and blue labels. Aurora supplies green, yellow and red status colors. Dark selection uses Snow Storm text on Polar Night Nord2. Light mode uses a deeper Frost fill. |
| [Gruvbox](https://github.com/morhetz/gruvbox/blob/master/colors/gruvbox.vim) | Bright accents on dark and faded accents on light keep the warm yellow title, purple keys and aqua labels distinct. The selected row combines the normal `fg1` text with the Visual `bg3` fill. |
| [Dracula](https://github.com/dracula/dracula-theme#color-palette-oss) | Dracula and Alucard use purple focus, pink keys, cyan labels and orange warnings. Selection uses each palette’s foreground and selection colors, including Dracula’s slate `#44475a`. |
| [Kanagawa](https://github.com/rebelot/kanagawa.nvim/blob/master/lua/kanagawa/themes.lua) | Wave and Lotus use blue focus, violet keys and teal labels. Wave uses Spring Green for success and Ronin Yellow for warnings. Selection uses Wave Blue or Lotus Violet from the Visual highlight. |
| [Rosé Pine](https://github.com/rose-pine/neovim/blob/main/lua/rose-pine/config.lua) | Main and Dawn pair iris and pine with rose titles and foam labels. Leaf means success, gold means warning and love means error. Selection uses text on [highlight med](https://github.com/rose-pine/neovim/blob/main/lua/rose-pine/palette.lua). |

The [palette definitions](../pkg/gui/theme.go) adjust some upstream shades for
small terminal text. The target is 4.5:1 contrast against each theme’s reference
background and within each selection pair. Your terminal profile controls the
actual canvas and ANSI colors.
