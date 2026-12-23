package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/yjt0907/Folio/internal/fs"
	"github.com/yjt0907/Folio/internal/theme"
)

// renderPanel draws a lazygit-style rounded panel with the title embedded directly
// into the top border line. Every line is strictly clamped to prevent CJK/ANSI drift.
func renderPanel(title, rightHint, body string, width, height int, focused bool, th theme.Theme) string {
	if width < 6 || height < 3 {
		return ""
	}
	innerW := width - 2
	innerH := height - 2

	borderColor := th.BorderInactive
	titleColor := th.Subtle
	if focused {
		borderColor = th.Accent
		titleColor = th.Accent
	}

	bStyle := lipgloss.NewStyle().Foreground(borderColor)
	tStyle := lipgloss.NewStyle().Foreground(titleColor).Bold(focused)
	hStyle := lipgloss.NewStyle().Foreground(th.Muted)

	// Top border: ╭─ Title ────────── rightHint ─╮
	leftLabel := " " + title + " "
	rightLabel := ""
	if rightHint != "" {
		rightLabel = " " + rightHint + " "
	}

	// Ensure labels fit inside innerW
	maxLeft := innerW - 2 - lipgloss.Width(rightLabel)
	if maxLeft < 4 {
		rightLabel = ""
		maxLeft = innerW - 2
	}
	if lipgloss.Width(leftLabel) > maxLeft {
		leftLabel = " " + truncatePlain(title, maxLeft-2) + " "
	}

	dashCount := innerW - 1 - lipgloss.Width(leftLabel) - lipgloss.Width(rightLabel)
	if dashCount < 0 {
		dashCount = 0
	}
	topLine := bStyle.Render("╭─") +
		tStyle.Render(leftLabel) +
		bStyle.Render(strings.Repeat("─", dashCount))
	if rightLabel != "" {
		topLine += hStyle.Render(rightLabel)
	}
	topLine += bStyle.Render("╮")

	// Body lines
	rawLines := strings.Split(body, "\n")
	lines := make([]string, 0, height)
	lines = append(lines, topLine)

	vert := bStyle.Render("│")
	for i := 0; i < innerH; i++ {
		var content string
		if i < len(rawLines) {
			content = clampLine(rawLines[i], innerW)
		} else {
			content = strings.Repeat(" ", innerW)
		}
		lines = append(lines, vert+content+vert)
	}

	bottomLine := bStyle.Render("╰" + strings.Repeat("─", innerW) + "╯")
	lines = append(lines, bottomLine)
	return strings.Join(lines, "\n")
}

// clampLine truncates an ANSI-styled line to exact visual width and right-pads with spaces.
func clampLine(line string, width int) string {
	if width <= 0 {
		return ""
	}
	// Strip carriage returns or tabs that could distort column alignment.
	line = strings.ReplaceAll(line, "\r", "")
	line = strings.ReplaceAll(line, "\t", "  ")
	w := lipgloss.Width(line)
	if w > width {
		line = ansi.Truncate(line, width, "…")
		w = lipgloss.Width(line)
	}
	if w < width {
		line += strings.Repeat(" ", width-w)
	}
	return line
}

// truncatePlain truncates plain text to max visual width with an ellipsis.
func truncatePlain(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	var b strings.Builder
	cur := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if cur+rw > maxW-1 {
			break
		}
		b.WriteRune(r)
		cur += rw
	}
	b.WriteRune('…')
	return b.String()
}

// truncatePathMiddle shortens long paths from the middle so drive and leaf folder remain visible.
func truncatePathMiddle(p string, maxW int) string {
	if maxW <= 0 || lipgloss.Width(p) <= maxW {
		return p
	}
	if maxW < 8 {
		return truncatePlain(p, maxW)
	}
	runes := []rune(p)
	headMax := (maxW - 1) / 3
	tailMax := maxW - 1 - headMax

	var head []rune
	hw := 0
	for _, r := range runes {
		rw := lipgloss.Width(string(r))
		if hw+rw > headMax {
			break
		}
		head = append(head, r)
		hw += rw
	}

	var tail []rune
	tw := 0
	for i := len(runes) - 1; i >= len(head); i-- {
		rw := lipgloss.Width(string(runes[i]))
		if tw+rw > tailMax {
			break
		}
		tail = append([]rune{runes[i]}, tail...)
		tw += rw
	}
	return string(head) + "…" + string(tail)
}

func entryIcon(e fs.Entry, iconMode string) string {
	if iconMode == "nerd" {
		switch e.Kind {
		case fs.KindDir:
			return "\uf07b"
		case fs.KindShortcut:
			return "\uf481"
		case fs.KindBrokenShortcut:
			return "\uf127"
		case fs.KindMarkdown:
			return "\uf48a"
		case fs.KindPDF:
			return "\uf1c1"
		case fs.KindOffice:
			return "\uf1c2"
		case fs.KindArchive:
			return "\uf410"
		case fs.KindImage:
			return "\uf1c5"
		case fs.KindExecutable:
			return "\uf489"
		case fs.KindCode:
			return "\uf121"
		default:
			return "\uf15b"
		}
	}
	// Pure single-width Unicode geometric glyphs — guaranteed zero misalignment in Windows Terminal & Termux.
	switch e.Kind {
	case fs.KindDir:
		return "▸"
	case fs.KindShortcut:
		return "↗"
	case fs.KindBrokenShortcut:
		return "×"
	case fs.KindMarkdown:
		return "§"
	case fs.KindPDF:
		return "▤"
	case fs.KindOffice:
		return "▥"
	case fs.KindArchive:
		return "◈"
	case fs.KindImage:
		return "◇"
	case fs.KindExecutable:
		return "*"
	case fs.KindCode:
		return "·"
	default:
		return "·"
	}
}

func entryColor(e fs.Entry, th theme.Theme) lipgloss.Color {
	switch e.Kind {
	case fs.KindDir:
		return th.Dir
	case fs.KindShortcut:
		return th.Shortcut
	case fs.KindBrokenShortcut:
		return th.Broken
	case fs.KindExecutable:
		return th.Executable
	case fs.KindArchive:
		return th.Archive
	case fs.KindMarkdown, fs.KindPDF, fs.KindOffice:
		return th.Secondary
	default:
		return th.Text
	}
}

func sortLabel(sortBy string, asc bool) string {
	arrow := "↑"
	if !asc {
		arrow = "↓"
	}
	switch sortBy {
	case "modified":
		return "时间" + arrow
	case "size":
		return "大小" + arrow
	case "type":
		return "类型" + arrow
	default:
		return "名称" + arrow
	}
}

func nextSort(cur string) string {
	switch cur {
	case "name":
		return "modified"
	case "modified":
		return "size"
	case "size":
		return "type"
	default:
		return "name"
	}
}

// wrapContentLines normalizes line endings/tabs and soft-wraps lines wider than
// width so viewport line counts, scroll offsets, and visible rows match exactly.
func wrapContentLines(text string, width int) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "")
	text = strings.ReplaceAll(text, "\t", "  ")
	if width < 8 {
		return text
	}
	rawLines := strings.Split(text, "\n")
	out := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		if lipgloss.Width(line) <= width {
			out = append(out, line)
			continue
		}
		wrapped := ansi.Wrap(line, width, "")
		out = append(out, strings.Split(wrapped, "\n")...)
	}
	return strings.Join(out, "\n")
}
