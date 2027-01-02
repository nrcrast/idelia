package theme

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

func init() {
	// default: ANSI-ish colours that adapt to light and dark terminals.
	registry[DefaultName] = func(pick func(light, dark string) color.Color) Theme {
		return Theme{
			Fg:            pick("#1f2328", "#e6edf3"),
			Muted:         pick("#6e7781", "#8b949e"),
			Accent:        pick("#08765b", "#7fe5c4"),
			Border:        pick("#d0d7de", "#30363d"),
			FocusBorder:   pick("#08765b", "#7fe5c4"),
			SelectedFg:    pick("#ffffff", "#0d1117"),
			SelectedBg:    pick("#08765b", "#7fe5c4"),
			Marked:        pick("#bf8700", "#e3b341"),
			Success:       pick("#08765b", "#7fe5c4"),
			Warning:       pick("#9a6700", "#d29922"),
			Error:         pick("#cf222e", "#f85149"),
			TabActiveFg:   pick("#ffffff", "#0d1117"),
			TabActiveBg:   pick("#08765b", "#7fe5c4"),
			TabInactiveFg: pick("#6e7781", "#8b949e"),
			GradientStart: pick("#08765b", "#7fe5c4"),
			GradientEnd:   pick("#08765b", "#7fe5c4"),
		}
	}

	// nord: https://www.nordtheme.com palette.
	registry["nord"] = func(pick func(light, dark string) color.Color) Theme {
		return Theme{
			Fg:            lipgloss.Color("#D8DEE9"),
			Muted:         lipgloss.Color("#616E88"),
			Accent:        lipgloss.Color("#88C0D0"),
			Border:        lipgloss.Color("#434C5E"),
			FocusBorder:   lipgloss.Color("#88C0D0"),
			SelectedFg:    lipgloss.Color("#2E3440"),
			SelectedBg:    lipgloss.Color("#81A1C1"),
			Marked:        lipgloss.Color("#EBCB8B"),
			Success:       lipgloss.Color("#A3BE8C"),
			Warning:       lipgloss.Color("#D08770"),
			Error:         lipgloss.Color("#BF616A"),
			TabActiveFg:   lipgloss.Color("#2E3440"),
			TabActiveBg:   lipgloss.Color("#88C0D0"),
			TabInactiveFg: lipgloss.Color("#616E88"),
			GradientStart: lipgloss.Color("#88C0D0"),
			GradientEnd:   lipgloss.Color("#B48EAD"),
		}
	}

	// The themes below follow each project's published palette.
	type pal struct{ bg, fg, muted, border, accent, blue, green, yellow, orange, red, purple, cyan string }
	add := func(name string, p pal) {
		c := lipgloss.Color
		registry[name] = func(func(light, dark string) color.Color) Theme {
			return Theme{
				Fg: c(p.fg), Muted: c(p.muted), Accent: c(p.accent),
				Border: c(p.border), FocusBorder: c(p.accent),
				SelectedFg: c(p.bg), SelectedBg: c(p.blue), Marked: c(p.yellow),
				Success: c(p.green), Warning: c(p.orange), Error: c(p.red),
				TabActiveFg: c(p.bg), TabActiveBg: c(p.accent), TabInactiveFg: c(p.muted),
				GradientStart: c(p.purple), GradientEnd: c(p.cyan),
			}
		}
	}
	// https://catppuccin.com/palette (Mocha)
	add("catppuccin-mocha", pal{bg: "#1e1e2e", fg: "#cdd6f4", muted: "#7f849c", border: "#45475a", accent: "#cba6f7",
		blue: "#89b4fa", green: "#a6e3a1", yellow: "#f9e2af", orange: "#fab387", red: "#f38ba8", purple: "#cba6f7", cyan: "#89dceb"})
	// https://github.com/folke/tokyonight.nvim (night)
	add("tokyo-night", pal{bg: "#1a1b26", fg: "#c0caf5", muted: "#565f89", border: "#3b4261", accent: "#7aa2f7",
		blue: "#7aa2f7", green: "#9ece6a", yellow: "#e0af68", orange: "#ff9e64", red: "#f7768e", purple: "#bb9af7", cyan: "#7dcfff"})
	// https://github.com/morhetz/gruvbox (dark)
	add("gruvbox-dark", pal{bg: "#282828", fg: "#ebdbb2", muted: "#928374", border: "#504945", accent: "#fabd2f",
		blue: "#83a598", green: "#b8bb26", yellow: "#fabd2f", orange: "#fe8019", red: "#fb4934", purple: "#d3869b", cyan: "#8ec07c"})
	// https://draculatheme.com/contribute
	add("dracula", pal{bg: "#282a36", fg: "#f8f8f2", muted: "#6272a4", border: "#44475a", accent: "#bd93f9",
		blue: "#8be9fd", green: "#50fa7b", yellow: "#f1fa8c", orange: "#ffb86c", red: "#ff5555", purple: "#ff79c6", cyan: "#bd93f9"})
}
