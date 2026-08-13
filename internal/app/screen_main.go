package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/k3vur/tug/internal/ui"
)

type column struct {
	name  string
	width int
}

// isCompactHeader returns true when the terminal is too narrow or short for
// the full multi-panel header. Compact mode uses a single-line header instead.
func (m Model) isCompactHeader() bool {
	return m.width < 80 || m.height < 20
}

// headerHeight returns the number of lines consumed by the header area.
// In compact mode it returns 2 (single-line header + title bar).
// In full mode it returns 8 (6-line header area + 1 blank + 1 title bar).
func (m Model) headerHeight() int {
	if m.isCompactHeader() {
		return 2
	}
	return 8
}

func (m Model) viewMain() string {
	var b strings.Builder

	compact := m.isCompactHeader()

	if compact {
		b.WriteString(m.renderHeader())
		b.WriteString("\n")
	} else {
		b.WriteString(m.renderHeaderArea())
		b.WriteString("\n")
	}
	b.WriteString(m.renderTitleBar())
	b.WriteString("\n")

	colHeader := m.renderColumnHeader()
	b.WriteString(colHeader)
	b.WriteString("\n")

	tableH := m.tableHeight()
	startIdx := 0
	if m.cursor >= tableH {
		startIdx = m.cursor - tableH + 1
	}

	if len(m.filtered) == 0 {
		var msg string
		if m.showStopped {
			msg = ui.FooterDescStyle.Render("No containers found.") + "\n\n" +
				ui.FooterDescStyle.Render("Is Docker running?")
		} else {
			msg = ui.FooterDescStyle.Render("No running containers.") + "\n\n" +
				ui.FooterKeyStyle.Render("a") + ui.FooterDescStyle.Render(" to show all containers")
		}
		emptyStyle := lipgloss.NewStyle().
			Width(m.width).
			Height(tableH).
			Align(lipgloss.Center, lipgloss.Center)
		b.WriteString(emptyStyle.Render(msg))
	} else {
		rendered := 0
		for i := startIdx; i < len(m.filtered) && rendered < tableH; i++ {
			row := m.renderRow(i, i == m.cursor)
			b.WriteString(row)
			b.WriteString("\n")
			rendered++
		}
		for rendered < tableH {
			b.WriteString("\n")
			rendered++
		}
	}

	if m.shellErr != nil {
		return m.overlayShellErr(b.String())
	}

	if m.confirm != nil {
		return m.overlayConfirm(b.String())
	}

	switch {
	case m.filtering:
		b.WriteString(m.filterInput.View())
	case m.commandMode:
		b.WriteString(m.commandInput.View())
	default:
		b.WriteString(m.renderFooter())
	}

	return b.String()
}

func (m Model) runningCount() int {
	n := 0
	for _, c := range m.containers {
		if c.State == "running" {
			n++
		}
	}
	return n
}

func (m Model) renderInfoPanel() string {
	running := m.runningCount()

	apiVersion := "-"
	if m.client != nil {
		apiVersion = m.client.APIVersion
	}
	if apiVersion == "" {
		apiVersion = "-"
	}

	lines := []string{
		ui.InfoLabelStyle.Render("Context: ") + ui.InfoHighlightStyle.Render(m.contextName),
		ui.InfoLabelStyle.Render("Containers: ") + ui.InfoValueStyle.Render(fmt.Sprintf("%d/%d", running, len(m.containers))),
		ui.InfoLabelStyle.Render("API: ") + ui.InfoValueStyle.Render(apiVersion),
	}

	return strings.Join(lines, "\n")
}

// renderShortcutsPanel renders the keyboard shortcut reference grid.
// NOTE: Keep in sync with DefaultKeyMap() in keymap.go and viewHelp() in screen_help.go.
func (m Model) renderShortcutsPanel() string {
	const shortcutColWidth = 16 // visual width of left shortcut column

	type shortcut struct {
		key  string
		desc string
	}

	col1 := []shortcut{
		{"l", "Logs"},
		{"s", "Shell"},
		{"x", "Stop"},
		{"r", "Restart"},
		{"p", "Pause"},
	}
	col2 := []shortcut{
		{"a", "Toggle All"},
		{"i", "Toggle IDs"},
		{"/", "Filter"},
		{"d", "Delete"},
		{"?", "Help"},
		{"q", "Quit"},
	}

	maxRows := max(len(col1), len(col2))
	lines := make([]string, maxRows)
	for i := 0; i < maxRows; i++ {
		var left, right string
		if i < len(col1) {
			left = ui.ShortcutKeyStyle.Render(fmt.Sprintf("<%s>", col1[i].key)) +
				ui.ShortcutDescStyle.Render(" "+col1[i].desc)
		}
		if i < len(col2) {
			right = ui.ShortcutKeyStyle.Render(fmt.Sprintf("<%s>", col2[i].key)) +
				ui.ShortcutDescStyle.Render(" "+col2[i].desc)
		}

		leftWidth := lipgloss.Width(left)
		if leftWidth < shortcutColWidth {
			left += strings.Repeat(" ", shortcutColWidth-leftWidth)
		}

		lines[i] = left + "  " + right
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderLogo() string {
	logo := " _____  _   _  ___ \n" +
		"|_   _|| | | |/ __|\n" +
		"  | |  | |_| | (_ |\n" +
		"  |_|   \\___/ \\___| "
	return ui.LogoStyle.Render(logo)
}

func (m Model) renderHeaderArea() string {
	info := m.renderInfoPanel()
	shortcuts := m.renderShortcutsPanel()

	// Pad info panel to 6 lines to match shortcuts height
	infoLines := strings.Split(info, "\n")
	for len(infoLines) < 6 {
		infoLines = append(infoLines, "")
	}
	info = strings.Join(infoLines, "\n")

	// Pad shortcuts panel to 6 lines
	scLines := strings.Split(shortcuts, "\n")
	for len(scLines) < 6 {
		scLines = append(scLines, "")
	}
	shortcuts = strings.Join(scLines, "\n")

	if m.width >= 100 {
		logo := m.renderLogo()
		// Pad logo to 6 lines
		logoLines := strings.Split(logo, "\n")
		for len(logoLines) < 6 {
			logoLines = append(logoLines, "")
		}
		logo = strings.Join(logoLines, "\n")

		return lipgloss.JoinHorizontal(lipgloss.Top,
			" "+info+"  ",
			shortcuts+"  ",
			logo,
		)
	}

	return lipgloss.JoinHorizontal(lipgloss.Top,
		" "+info+"  ",
		shortcuts,
	)
}

func (m Model) renderTitleBar() string {
	ctx := m.contextName

	var titleText string
	if m.filterText != "" && !m.filtering {
		titleText = fmt.Sprintf(" Containers (%s) [%d/%d ~%s]",
			ctx, len(m.filtered), len(m.containers), m.filterText)
	} else {
		titleText = fmt.Sprintf(" Containers (%s) [%d]", ctx, len(m.filtered))
	}

	title := ui.TitleBarStyle.Render(titleText)
	titleWidth := lipgloss.Width(title)

	ruleWidth := max(0, m.width-titleWidth-1)
	rule := ui.TitleBarRuleStyle.Render(" " + strings.Repeat("─", ruleWidth))

	return title + rule
}

func (m Model) renderHeader() string {
	title := ui.HeaderStyle.Render("TUG")
	ctx := ui.HeaderContextStyle.Render("ctx: " + m.contextName)

	count := ui.HeaderCountStyle.Render(fmt.Sprintf("Containers: %d running", m.runningCount()))

	if m.notification != "" {
		var notifStyle lipgloss.Style
		switch m.notificationLvl {
		case "success":
			notifStyle = ui.NotifSuccessStyle
		case "error":
			notifStyle = ui.NotifErrorStyle
		default:
			notifStyle = ui.NotifInfoStyle
		}
		count = notifStyle.Render(m.notification)
	}

	spaces1 := max(1, (m.width/2)-lipgloss.Width(title)-lipgloss.Width(ctx)/2)
	spaces2 := max(1, m.width-lipgloss.Width(title)-spaces1-lipgloss.Width(ctx)-lipgloss.Width(count))
	return title + strings.Repeat(" ", spaces1) + ctx + strings.Repeat(" ", spaces2) + count
}

func (m Model) renderColumnHeader() string {
	cols := m.visibleColumns()
	return ui.TableHeaderStyle.Render(m.formatRow(cols, nil, nil))
}

func (m Model) visibleColumns() []column {
	w := m.width
	cols := []column{
		{"NAME", 0},
		{"IMAGE", 0},
		{"STATUS", 12},
	}

	fixedWidth := 12
	if w >= 80 {
		cols = append(cols, column{"UPTIME", 10})
		fixedWidth += 10
	}
	if w >= 100 {
		cols = append(cols, column{"PORTS", 18})
		fixedWidth += 18
	}
	if w >= 120 {
		cols = append(cols, column{"CPU", 7})
		cols = append(cols, column{"MEM", 13})
		fixedWidth += 20
	}
	if m.showID {
		cols = append(cols, column{"ID", 13})
		fixedWidth += 13
	}

	sortNames := []string{"NAME", "IMAGE", "STATUS", "CPU", "MEM", "UPTIME"}
	activeSortName := ""
	if int(m.sortField) < len(sortNames) {
		activeSortName = sortNames[m.sortField]
	}
	for i := range cols {
		if cols[i].name == activeSortName {
			if m.sortAsc {
				cols[i].name += " ^"
			} else {
				cols[i].name += " v"
			}
		}
	}

	overhead := 2 + len(cols) - 1 // cursor prefix + column separators
	flexSpace := max(10, w-fixedWidth-overhead)
	for i := range cols {
		if cols[i].width == 0 {
			cols[i].width = flexSpace / 2
		}
	}

	return cols
}

// isContainerAlive returns true for containers that are actively running or
// transitioning (paused, restarting). These containers have meaningful stats.
func isContainerAlive(state string) bool {
	return state == "running" || state == "paused" || state == "restarting"
}

func (m Model) renderRow(idx int, selected bool) string {
	c := &m.filtered[idx]
	cols := m.visibleColumns()
	stats := m.statsCache[c.ID]
	alive := isContainerAlive(c.State)

	values := make(map[string]string)
	values["NAME"] = c.Name
	values["IMAGE"] = c.Image
	values["STATUS"] = c.State
	values["PORTS"] = c.Ports
	values["ID"] = c.ShortID

	// Show stats and uptime only for alive containers
	if alive {
		values["CPU"] = fmt.Sprintf("%.1f%%", stats.CPUPercent)
		values["MEM"] = formatBytes(stats.MemUsage)
		if !c.Started.IsZero() {
			values["UPTIME"] = formatDuration(time.Since(c.Started))
		} else {
			values["UPTIME"] = formatDuration(time.Since(c.Created))
		}
	} else {
		values["CPU"] = "--"
		values["MEM"] = "--"
		values["UPTIME"] = "--"
	}

	styledValues := make(map[string]string)
	for k, v := range values {
		switch k {
		case "STATUS":
			styledValues[k] = ui.StatusStyle(c.State).Render(v)
		case "CPU":
			if alive {
				styledValues[k] = ui.ResourceStyle(stats.CPUPercent).Render(v)
			} else {
				styledValues[k] = ui.DimTextStyle.Render(v)
			}
		case "MEM":
			if alive {
				styledValues[k] = ui.ResourceStyle(stats.MemPercent).Render(v)
			} else {
				styledValues[k] = ui.DimTextStyle.Render(v)
			}
		default:
			if !alive && !selected {
				styledValues[k] = ui.DimRowStyle.Render(v)
			} else {
				styledValues[k] = v
			}
		}
	}

	cursor := "  "
	if selected {
		cursor = ui.CursorStyle.Render("> ")
	}

	row := m.formatRow(cols, values, styledValues)
	if selected {
		row = ui.SelectedRowStyle.Render(row)
	}

	return cursor + row
}

func (m Model) formatRow(cols []column, values, styledValues map[string]string) string {
	var parts []string
	for _, col := range cols {
		name := col.name
		if idx := strings.Index(name, " ^"); idx != -1 {
			name = name[:idx]
		}
		if idx := strings.Index(name, " v"); idx != -1 {
			name = name[:idx]
		}

		var text string
		switch {
		case values == nil:
			text = col.name
		case styledValues != nil && styledValues[name] != "":
			rawVal := values[name]
			rawLen := len(rawVal)
			if rawLen > col.width && col.width > 1 {
				text = rawVal[:col.width-1] + "…"
			} else {
				text = styledValues[name]
				if rawLen < col.width {
					text += strings.Repeat(" ", col.width-rawLen)
				}
			}
			parts = append(parts, text)
			continue
		default:
			text = values[name]
		}

		if len(text) > col.width && col.width > 1 {
			text = text[:col.width-1] + "…"
		}
		text += strings.Repeat(" ", max(0, col.width-len(text)))
		parts = append(parts, text)
	}
	return strings.Join(parts, " ")
}

func (m Model) renderFooter() string {
	var left string
	if sel := m.selectedContainer(); sel != nil {
		left = ui.FooterKeyStyle.Render("<" + sel.Name + ">")
		if len(m.filtered) > 1 {
			left += " " + ui.FooterDescStyle.Render(fmt.Sprintf("[%d/%d]", m.cursor+1, len(m.filtered)))
		}
	}

	var right string
	if m.notification != "" {
		var notifStyle lipgloss.Style
		switch m.notificationLvl {
		case "success":
			notifStyle = ui.NotifSuccessStyle
		case "error":
			notifStyle = ui.NotifErrorStyle
		default:
			notifStyle = ui.NotifInfoStyle
		}
		right = notifStyle.Render(m.notification)
	} else if m.filterText != "" && !m.filtering {
		right = ui.FooterKeyStyle.Render("Filter: ") +
			ui.FilterInputStyle.Render(m.filterText) +
			"  " + ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" clear")
	}

	// Show contextual key hints when no notification or filter is active
	if right == "" {
		right = ui.FooterKeyStyle.Render("l") + ui.FooterDescStyle.Render(" logs") + "  " +
			ui.FooterKeyStyle.Render("s") + ui.FooterDescStyle.Render(" shell") + "  " +
			ui.FooterKeyStyle.Render("Enter") + ui.FooterDescStyle.Render(" inspect") + "  " +
			ui.FooterKeyStyle.Render("?") + ui.FooterDescStyle.Render(" help")
	}

	if !m.showStopped {
		if right != "" {
			right += "  "
		}
		right += ui.WarnStyle.Render("[RUNNING]")
	}

	leftWidth := lipgloss.Width(left)
	rightWidth := lipgloss.Width(right)
	spacing := max(1, m.width-leftWidth-rightWidth-2)

	return ui.FooterStyle.Render(left + strings.Repeat(" ", spacing) + right)
}
