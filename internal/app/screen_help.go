package app

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/k3vur/tug/internal/ui"
)

type helpEntry struct {
	key  string
	desc string
}

type helpSection struct {
	title   string
	entries []helpEntry
}

var helpLeft = []helpSection{
	{"NAVIGATION", []helpEntry{
		{"j/k, Up/Down", "Move cursor"},
		{"g/G, Home/End", "Jump top/bottom"},
		{"Ctrl-d/u", "Page down/up"},
		{"Enter", "Inspect"},
	}},
	{"FILTERING & SORTING", []helpEntry{
		{"/", "Filter"},
		{"1-6", "Sort by column"},
		{":", "Command mode"},
	}},
	{"GENERAL", []helpEntry{
		{"?", "This help"},
		{"q, Ctrl-c", "Quit"},
		{"Esc", "Back / Cancel"},
	}},
}

var helpRight = []helpSection{
	{"ACTIONS", []helpEntry{
		{"l", "View logs"},
		{"s", "Shell into"},
		{"x", "Stop"},
		{"r", "Restart"},
		{"d", "Delete"},
		{"p", "Pause toggle"},
	}},
	{"DISPLAY", []helpEntry{
		{"a", "Toggle all"},
		{"i", "Toggle IDs"},
	}},
	{"LOG VIEWER", []helpEntry{
		{"f", "Follow"},
		{"w", "Wrap lines"},
		{"t", "Timestamps"},
		{"/", "Search"},
		{"n/N", "Next/prev match"},
		{"j/k", "Scroll"},
		{"g/G", "Top/bottom"},
		{"Ctrl-d/u", "Page down/up"},
	}},
	{"INSPECT", []helpEntry{
		{"j/k", "Scroll"},
		{"g/G", "Top/bottom"},
		{"Ctrl-s", "Toggle secrets"},
		{"l/s/x/r", "Logs/shell/stop/restart"},
	}},
}

const helpKeyWidth = 16

// maxHelpOffset is a safety cap for the help scroll offset.
const maxHelpOffset = 500

// renderHelpSection renders one help section as lines fitted to width.
func renderHelpSection(s helpSection, width int) []string {
	keyW := min(helpKeyWidth, max(6, width/2))
	lines := []string{ui.TableHeaderStyle.Render("  " + s.title)}
	for _, e := range s.entries {
		key := "  " + e.key
		keyWidth := lipgloss.Width(key)
		if keyWidth >= keyW {
			// Key takes the line; description goes on the next line(s).
			lines = append(lines, ui.ShortcutKeyStyle.Render(key))
			for _, w := range wrapToWidth(e.desc, max(4, width-4)) {
				lines = append(lines, "    "+ui.ShortcutDescStyle.Render(w))
			}
			continue
		}
		wrapped := wrapToWidth(e.desc, max(4, width-keyW-1))
		lines = append(lines, ui.ShortcutKeyStyle.Render(key)+
			strings.Repeat(" ", keyW-keyWidth)+" "+ui.ShortcutDescStyle.Render(wrapped[0]))
		for _, w := range wrapped[1:] {
			lines = append(lines, strings.Repeat(" ", keyW+1)+ui.ShortcutDescStyle.Render(w))
		}
	}
	return lines
}

func (m Model) viewHelp() string {
	viewH := max(1, m.height-2)

	var lines []string
	if m.width >= 70 && !m.compact() {
		colWidth := max(30, m.width/2-2)
		left := renderHelpSections(helpLeft, colWidth)
		right := renderHelpSections(helpRight, colWidth)
		joined := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(colWidth).Render(strings.Join(left, "\n")),
			lipgloss.NewStyle().Width(colWidth).Render(strings.Join(right, "\n")),
		)
		lines = strings.Split(joined, "\n")
	} else {
		lines = renderHelpSections(helpLeft, m.width)
		for _, s := range helpRight {
			lines = append(lines, "")
			lines = append(lines, renderHelpSection(s, m.width)...)
		}
	}

	offset := min(max(0, m.helpOffset), max(0, len(lines)-viewH))

	var b strings.Builder
	b.WriteString(clipToWidth(ui.OverlayHeaderStyle.Render("HELP"), m.width))
	b.WriteString("\n")
	end := min(offset+viewH, len(lines))
	for i := offset; i < end; i++ {
		b.WriteString(clipToWidth(lines[i], m.width))
		b.WriteString("\n")
	}
	for i := end - offset; i < viewH; i++ {
		b.WriteString("\n")
	}

	footer := ui.FooterKeyStyle.Render("j/k") + ui.FooterDescStyle.Render(" scroll  ") +
		ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" close  ") +
		ui.FooterKeyStyle.Render("q") + ui.FooterDescStyle.Render(" quit")
	if scrollInfo := formatScrollPosition(offset, len(lines), viewH); scrollInfo != "" {
		footer = ui.FooterDescStyle.Render(scrollInfo) + "  " + footer
	}
	b.WriteString(m.renderFooterLine(footer))
	return b.String()
}

// renderHelpSections renders consecutive sections separated by a blank line.
func renderHelpSections(sections []helpSection, width int) []string {
	var lines []string
	for i, s := range sections {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, renderHelpSection(s, width)...)
	}
	return lines
}
