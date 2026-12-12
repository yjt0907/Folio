package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme defines a complete semantic color palette for Folio.
// Backgrounds intentionally stay transparent by default so Folio blends cleanly
// into Windows Terminal and Termux themes.
type Theme struct {
	ID          string
	DisplayName string
	Description string

	Accent         lipgloss.Color // focused border, active title, key hints
	Secondary      lipgloss.Color // badges, links, secondary highlights
	BorderInactive lipgloss.Color // unfocused panel borders
	Surface        lipgloss.Color // modal/header subtle background fill
	SelectionBg    lipgloss.Color // active row background
	SelectionFg    lipgloss.Color // active row foreground
	Text           lipgloss.Color // primary text
	Subtle         lipgloss.Color // secondary text (size, date, help text)
	Muted          lipgloss.Color // dimmed metadata, placeholders

	Dir        lipgloss.Color
	Shortcut   lipgloss.Color
	Broken     lipgloss.Color
	Executable lipgloss.Color
	Archive    lipgloss.Color
	NoteDot    lipgloss.Color

	Success lipgloss.Color
	Warning lipgloss.Color
	Danger  lipgloss.Color

	ChromaStyle string
}

var presets = []Theme{
	{
		ID:             "catppuccin",
		DisplayName:    "Catppuccin",
		Description:    "Mocha pastel palette, soft and easy on the eyes",
		Accent:         lipgloss.Color("#89B4FA"),
		Secondary:      lipgloss.Color("#CBA6F7"),
		BorderInactive: lipgloss.Color("#45475A"),
		Surface:        lipgloss.Color("#1E1E2E"),
		SelectionBg:    lipgloss.Color("#313244"),
		SelectionFg:    lipgloss.Color("#CDD6F4"),
		Text:           lipgloss.Color("#CDD6F4"),
		Subtle:         lipgloss.Color("#A6ADC8"),
		Muted:          lipgloss.Color("#6C7086"),
		Dir:            lipgloss.Color("#89B4FA"),
		Shortcut:       lipgloss.Color("#89DCEB"),
		Broken:         lipgloss.Color("#6C7086"),
		Executable:     lipgloss.Color("#A6E3A1"),
		Archive:        lipgloss.Color("#FAB387"),
		NoteDot:        lipgloss.Color("#F9E2AF"),
		Success:        lipgloss.Color("#A6E3A1"),
		Warning:        lipgloss.Color("#F9E2AF"),
		Danger:         lipgloss.Color("#F38BA8"),
		ChromaStyle:    "catppuccin-mocha",
	},
	{
		ID:             "tokyonight",
		DisplayName:    "Tokyo Night",
		Description:    "Crisp indigo-blue night contrast",
		Accent:         lipgloss.Color("#7AA2F7"),
		Secondary:      lipgloss.Color("#BB9AF7"),
		BorderInactive: lipgloss.Color("#3B4261"),
		Surface:        lipgloss.Color("#1A1B26"),
		SelectionBg:    lipgloss.Color("#292E42"),
		SelectionFg:    lipgloss.Color("#C0CAF5"),
		Text:           lipgloss.Color("#C0CAF5"),
		Subtle:         lipgloss.Color("#9AA5CE"),
		Muted:          lipgloss.Color("#565F89"),
		Dir:            lipgloss.Color("#7AA2F7"),
		Shortcut:       lipgloss.Color("#7DCFFF"),
		Broken:         lipgloss.Color("#565F89"),
		Executable:     lipgloss.Color("#9ECE6A"),
		Archive:        lipgloss.Color("#FF9E64"),
		NoteDot:        lipgloss.Color("#E0AF68"),
		Success:        lipgloss.Color("#9ECE6A"),
		Warning:        lipgloss.Color("#E0AF68"),
		Danger:         lipgloss.Color("#F7768E"),
		ChromaStyle:    "tokyonight-night",
	},
	{
		ID:             "dracula",
		DisplayName:    "Dracula",
		Description:    "High-contrast purple, cyan, and neon green",
		Accent:         lipgloss.Color("#BD93F9"),
		Secondary:      lipgloss.Color("#FF79C6"),
		BorderInactive: lipgloss.Color("#44475A"),
		Surface:        lipgloss.Color("#282A36"),
		SelectionBg:    lipgloss.Color("#44475A"),
		SelectionFg:    lipgloss.Color("#F8F8F2"),
		Text:           lipgloss.Color("#F8F8F2"),
		Subtle:         lipgloss.Color("#BFBFBF"),
		Muted:          lipgloss.Color("#6272A4"),
		Dir:            lipgloss.Color("#BD93F9"),
		Shortcut:       lipgloss.Color("#8BE9FD"),
		Broken:         lipgloss.Color("#6272A4"),
		Executable:     lipgloss.Color("#50FA7B"),
		Archive:        lipgloss.Color("#FFB86C"),
		NoteDot:        lipgloss.Color("#F1FA8C"),
		Success:        lipgloss.Color("#50FA7B"),
		Warning:        lipgloss.Color("#FFB86C"),
		Danger:         lipgloss.Color("#FF5555"),
		ChromaStyle:    "dracula",
	},
	{
		ID:             "nord",
		DisplayName:    "Nord",
		Description:    "Calm arctic blue-grey palette",
		Accent:         lipgloss.Color("#88C0D0"),
		Secondary:      lipgloss.Color("#81A1C1"),
		BorderInactive: lipgloss.Color("#434C5E"),
		Surface:        lipgloss.Color("#2E3440"),
		SelectionBg:    lipgloss.Color("#3B4252"),
		SelectionFg:    lipgloss.Color("#ECEFF4"),
		Text:           lipgloss.Color("#D8DEE9"),
		Subtle:         lipgloss.Color("#A5B1C2"),
		Muted:          lipgloss.Color("#616E88"),
		Dir:            lipgloss.Color("#81A1C1"),
		Shortcut:       lipgloss.Color("#88C0D0"),
		Broken:         lipgloss.Color("#616E88"),
		Executable:     lipgloss.Color("#A3BE8C"),
		Archive:        lipgloss.Color("#D08770"),
		NoteDot:        lipgloss.Color("#EBCB8B"),
		Success:        lipgloss.Color("#A3BE8C"),
		Warning:        lipgloss.Color("#EBCB8B"),
		Danger:         lipgloss.Color("#BF616A"),
		ChromaStyle:    "nord",
	},
	{
		ID:             "gruvbox",
		DisplayName:    "Gruvbox",
		Description:    "Warm retro earthy tones",
		Accent:         lipgloss.Color("#FABD2F"),
		Secondary:      lipgloss.Color("#D3869B"),
		BorderInactive: lipgloss.Color("#504945"),
		Surface:        lipgloss.Color("#282828"),
		SelectionBg:    lipgloss.Color("#3C3836"),
		SelectionFg:    lipgloss.Color("#FBF1C7"),
		Text:           lipgloss.Color("#EBDBB2"),
		Subtle:         lipgloss.Color("#BDAE93"),
		Muted:          lipgloss.Color("#928374"),
		Dir:            lipgloss.Color("#83A598"),
		Shortcut:       lipgloss.Color("#8EC07C"),
		Broken:         lipgloss.Color("#665C54"),
		Executable:     lipgloss.Color("#B8BB26"),
		Archive:        lipgloss.Color("#FE8019"),
		NoteDot:        lipgloss.Color("#FABD2F"),
		Success:        lipgloss.Color("#B8BB26"),
		Warning:        lipgloss.Color("#FABD2F"),
		Danger:         lipgloss.Color("#FB4934"),
		ChromaStyle:    "gruvbox",
	},
}

// All returns all built-in themes.
func All() []Theme {
	out := make([]Theme, len(presets))
	copy(out, presets)
	return out
}

// ByID finds a theme by case-insensitive ID or display name, falling back to Catppuccin.
func ByID(id string) Theme {
	key := strings.ToLower(strings.TrimSpace(id))
	for _, t := range presets {
		if t.ID == key || strings.ToLower(t.DisplayName) == key {
			return t
		}
	}
	return presets[0]
}

// Next cycles to the next theme after currentID.
func Next(currentID string) Theme {
	key := strings.ToLower(strings.TrimSpace(currentID))
	for i, t := range presets {
		if t.ID == key {
			return presets[(i+1)%len(presets)]
		}
	}
	return presets[0]
}
