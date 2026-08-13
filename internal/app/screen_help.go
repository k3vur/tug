package app

import (
	"fmt"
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

func renderHelpSection(s helpSection) string {
	var b strings.Builder
	b.WriteString(ui.TableHeaderStyle.Render("  "+s.title) + "\n")
	for _, e := range s.entries {
		key := ui.ShortcutKeyStyle.Render("  " + e.key)
		keyWidth := lipgloss.Width(key)
		pad := ""
		if keyWidth < helpKeyWidth {
			pad = strings.Repeat(" ", helpKeyWidth-keyWidth)
		}
		fmt.Fprintf(&b, "%s%s %s\n", key, pad, ui.ShortcutDescStyle.Render(e.desc))
	}
	return b.String()
}

func (m Model) viewHelp() string {
	var b strings.Builder

	b.WriteString(ui.OverlayHeaderStyle.Render("HELP"))
	b.WriteString("\n")
	b.WriteString(ui.TitleBarRuleStyle.Render(strings.Repeat("─", m.width)))
	b.WriteString("\n")

	// Build left and right columns
	var leftCol, rightCol strings.Builder
	for i, s := range helpLeft {
		if i > 0 {
			leftCol.WriteString("\n")
		}
		leftCol.WriteString(renderHelpSection(s))
	}
	for i, s := range helpRight {
		if i > 0 {
			rightCol.WriteString("\n")
		}
		rightCol.WriteString(renderHelpSection(s))
	}

	// Join side by side or stacked depending on width
	colWidth := max(30, m.width/2-2)
	leftStyle := lipgloss.NewStyle().Width(colWidth)
	rightStyle := lipgloss.NewStyle().Width(colWidth)

	if m.width >= 70 {
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top,
			leftStyle.Render(leftCol.String()),
			rightStyle.Render(rightCol.String()),
		))
	} else {
		// Narrow: stack vertically
		b.WriteString(leftCol.String())
		b.WriteString("\n")
		b.WriteString(rightCol.String())
	}

	// Fill remaining space
	content := b.String()
	contentLines := strings.Count(content, "\n")
	for i := contentLines; i < m.height-1; i++ {
		b.WriteString("\n")
	}

	footer := ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" close") + "  " +
		ui.FooterKeyStyle.Render("q") + ui.FooterDescStyle.Render(" quit")
	b.WriteString(ui.FooterStyle.Render(footer))
	return b.String()
}
