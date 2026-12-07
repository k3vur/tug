package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/k3vur/tug/internal/docker"
	"github.com/k3vur/tug/internal/ui"
)

type column struct {
	name  string
	width int
}

// headerHeight returns the number of lines consumed by the header area
// (header line + title bar).
func (m Model) headerHeight() int {
	return 2
}

func (m Model) viewMain() string {
	if m.compact() {
		return m.viewMainCompact()
	}

	var b strings.Builder

	b.WriteString(m.renderHeader())
	b.WriteString("\n")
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
		prevAlive := startIdx == 0 || isContainerAlive(m.filtered[startIdx].State)
		for i := startIdx; i < len(m.filtered) && rendered < tableH; i++ {
			alive := isContainerAlive(m.filtered[i].State)
			// Insert separator between alive and non-alive groups when sorted by status
			if prevAlive && !alive && m.sortField == SortStatus && rendered > 0 {
				sep := "  " + ui.TitleBarRuleStyle.Render(strings.Repeat("─", max(0, m.width-2)))
				b.WriteString(sep)
				b.WriteString("\n")
				rendered++
				if rendered >= tableH {
					break
				}
			}
			prevAlive = alive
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

// viewMainCompact renders the two-line card list used on narrow terminals.
func (m Model) viewMainCompact() string {
	var b strings.Builder

	b.WriteString(m.renderCompactHeader())
	b.WriteString("\n")

	rows := m.tableHeight()
	startIdx := max(0, m.cursor-m.listCapacity()+1)
	used := 0

	if len(m.filtered) == 0 {
		msg := "No containers found."
		if !m.showStopped {
			msg = "No running containers. a: show all"
		}
		b.WriteString(clipToWidth(ui.FooterDescStyle.Render(msg), m.width))
		b.WriteString("\n")
		used = 1
	} else {
		for i := startIdx; i < len(m.filtered) && used < rows-1; i++ {
			b.WriteString(m.renderCompactCard(i, i == m.cursor))
			b.WriteString("\n")
			used += 2 // exactly two physical lines per card
		}
	}
	for ; used < rows; used++ {
		b.WriteString("\n")
	}

	if m.shellErr != nil {
		return m.overlayShellErr(b.String())
	}
	if m.confirm != nil {
		return m.overlayConfirm(b.String())
	}

	switch {
	case m.filtering:
		b.WriteString(clipToWidth(m.filterInput.View(), m.width))
	case m.commandMode:
		b.WriteString(clipToWidth(m.commandInput.View(), m.width))
	default:
		b.WriteString(m.renderCompactFooter())
	}
	return b.String()
}

func (m Model) renderCompactHeader() string {
	title := ui.HeaderStyle.Render("TUG")
	counts := ui.HeaderCountStyle.Render(fmt.Sprintf("%d/%d", m.runningCount(), len(m.containers)))
	avail := m.width - lipgloss.Width(title) - lipgloss.Width(counts) - 2
	if avail < 1 {
		return clipToWidth(title+" "+counts, m.width)
	}
	ctx := ui.HeaderContextStyle.Render(padToWidth(m.contextName, avail))
	return clipToWidth(title+" "+ctx+" "+counts, m.width)
}

func (m Model) renderCompactFooter() string {
	var content string
	switch {
	case m.notification != "":
		content = ui.NotifStyle(m.notificationLvl).Render(m.notification)
	case m.filterText != "":
		content = ui.FooterKeyStyle.Render("~") + ui.FilterInputStyle.Render(m.filterText) +
			"  " + ui.FooterKeyStyle.Render("esc") + ui.FooterDescStyle.Render(" clear")
	case !m.showStopped:
		content = ui.WarnStyle.Render("[RUNNING]")
	default:
		if m.width < 30 {
			content = ui.FooterKeyStyle.Render("l") + ui.FooterDescStyle.Render(" logs  ") +
				ui.FooterKeyStyle.Render("?") + ui.FooterDescStyle.Render(" help")
			break
		}
		content = ui.FooterKeyStyle.Render("l") + ui.FooterDescStyle.Render(" logs  ") +
			ui.FooterKeyStyle.Render("enter") + ui.FooterDescStyle.Render(" info  ") +
			ui.FooterKeyStyle.Render("?") + ui.FooterDescStyle.Render(" help")
	}
	return m.renderFooterLine(content)
}

// renderFooterLine renders content as the single footer line, clipped to the
// terminal width.
func (m Model) renderFooterLine(content string) string {
	return ui.FooterStyle.Render(clipToWidth(content, max(0, m.width-2)))
}

// renderCompactCard renders one container as exactly two lines: name and state
// on top, image and resources below. The row background is composed into every
// segment rather than wrapped around them, so the highlight stays one block.
func (m Model) renderCompactCard(idx int, selected bool) string {
	values, styles, _ := m.rowValues(&m.filtered[idx], selected)

	base := lipgloss.NewStyle()
	switch {
	case selected:
		base = ui.SelectedRowStyle
	case idx%2 == 1:
		base = ui.AltRowStyle
	}
	cell := func(key, text string) string {
		return styles[key].Inherit(base).Render(text)
	}

	status := values["STATUS"]
	statusWidth := lipgloss.Width(status)
	nameWidth := m.width - 2 - statusWidth - 1
	if statusWidth > 0 && nameWidth < 3 {
		status, statusWidth = "", 0
		nameWidth = m.width - 2
	}

	cursor := base.Render("  ")
	if selected {
		cursor = ui.CursorStyle.Inherit(base).Render("> ")
	}
	line1 := cursor + cell("NAME", padToWidth(values["NAME"], nameWidth))
	if statusWidth > 0 {
		line1 += base.Render(" ") + cell("STATUS", status)
	}

	imageKey := "IMAGE"
	if m.showID {
		imageKey = "ID"
	}
	line2 := base.Render("  ")
	rightWidth := lipgloss.Width(values["CPU"]) + 1 + lipgloss.Width(values["MEM"])
	if imageWidth := m.width - 2 - rightWidth - 1; imageWidth > 0 {
		line2 += cell(imageKey, padToWidth(values[imageKey], imageWidth)) +
			base.Render(" ") + cell("CPU", values["CPU"]) +
			base.Render(" ") + cell("MEM", values["MEM"])
	} else {
		line2 += cell(imageKey, padToWidth(values[imageKey], m.width-2))
	}

	return clipToWidth(line1, m.width) + "\n" + clipToWidth(line2, m.width)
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

	return clipToWidth(title+rule, m.width)
}

func (m Model) renderHeader() string {
	title := ui.HeaderStyle.Render("TUG")
	ctx := ui.HeaderContextStyle.Render("ctx: " + m.contextName)

	count := ui.HeaderCountStyle.Render(fmt.Sprintf("Containers: %d running", m.runningCount()))

	if m.notification != "" {
		count = ui.NotifStyle(m.notificationLvl).Render(m.notification)
	}

	spaces1 := max(1, (m.width/2)-lipgloss.Width(title)-lipgloss.Width(ctx)/2)
	spaces2 := max(1, m.width-lipgloss.Width(title)-spaces1-lipgloss.Width(ctx)-lipgloss.Width(count))
	return clipToWidth(title+strings.Repeat(" ", spaces1)+ctx+strings.Repeat(" ", spaces2)+count, m.width)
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
	values, styles, _ := m.rowValues(c, selected)

	styledValues := make(map[string]string, len(styles))
	for k, st := range styles {
		styledValues[k] = st.Render(values[k])
	}

	cursor := "  "
	if selected {
		cursor = ui.CursorStyle.Render("> ")
	}

	row := m.formatRow(cols, values, styledValues)
	switch {
	case selected:
		row = ui.SelectedRowStyle.Render(row)
	case idx%2 == 1:
		row = ui.AltRowStyle.Render(row)
	}

	return cursor + row
}

// rowValues computes the plain values and per-cell styles for one container
// row. It is the single source of truth for pending, alive and stats rendering.
func (m Model) rowValues(c *docker.ContainerInfo, selected bool) (values map[string]string, styles map[string]lipgloss.Style, alive bool) {
	stats := m.statsCache[c.ID]
	alive = isContainerAlive(c.State)

	// Check for pending action on this container
	pendingAction := m.pendingActions[c.ID]

	values = make(map[string]string)
	values["NAME"] = c.Name
	values["IMAGE"] = c.Image
	if pendingAction != "" {
		values["STATUS"] = spinnerFrames[m.spinnerFrame%len(spinnerFrames)] + " " + pendingAction
	} else {
		values["STATUS"] = c.State
	}
	values["PORTS"] = c.Ports
	values["ID"] = c.ShortID

	// Show stats and uptime only for alive containers
	if alive {
		values["CPU"] = fmt.Sprintf("%.1f%%", stats.CPUPercent)
		values["MEM"] = formatBytes(stats.MemUsage)
		values["UPTIME"] = formatDuration(time.Since(c.Created))
	} else {
		values["CPU"] = "--"
		values["MEM"] = "--"
		values["UPTIME"] = "--"
	}

	textStyle := lipgloss.NewStyle()
	if !alive && !selected {
		textStyle = ui.DimRowStyle
	}
	styles = map[string]lipgloss.Style{
		"NAME":   textStyle,
		"IMAGE":  textStyle,
		"PORTS":  textStyle,
		"ID":     textStyle,
		"UPTIME": textStyle,
	}
	if pendingAction != "" {
		styles["STATUS"] = ui.WarnStyle
	} else {
		styles["STATUS"] = ui.StatusStyle(c.State)
	}
	if alive {
		styles["CPU"] = ui.ResourceStyle(stats.CPUPercent)
		styles["MEM"] = ui.ResourceStyle(stats.MemPercent)
	} else {
		styles["CPU"] = ui.DimTextStyle
		styles["MEM"] = ui.DimTextStyle
	}

	return values, styles, alive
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
			rawWidth := lipgloss.Width(rawVal)
			if rawWidth > col.width && col.width > 1 {
				text = truncateToWidth(rawVal, col.width)
			} else {
				text = styledValues[name]
				if rawWidth < col.width {
					text += strings.Repeat(" ", col.width-rawWidth)
				}
			}
			parts = append(parts, text)
			continue
		default:
			text = values[name]
		}

		textWidth := lipgloss.Width(text)
		if textWidth > col.width && col.width > 1 {
			text = truncateToWidth(text, col.width)
			textWidth = lipgloss.Width(text)
		}
		text += strings.Repeat(" ", max(0, col.width-textWidth))
		parts = append(parts, text)
	}
	return strings.Join(parts, " ")
}

func (m Model) renderFooter() string {
	var left string
	if sel := m.selectedContainer(); sel != nil {
		if len(m.filtered) > 1 {
			left = ui.FooterDescStyle.Render(fmt.Sprintf("[%d/%d]", m.cursor+1, len(m.filtered))) + " "
		}
		left += ui.FooterKeyStyle.Render("<" + sel.Name + ">")
	}

	var right string
	if m.notification != "" {
		right = ui.NotifStyle(m.notificationLvl).Render(m.notification)
	} else if m.filterText != "" && !m.filtering {
		right = ui.FooterKeyStyle.Render("Filter: ") +
			ui.FilterInputStyle.Render(m.filterText) +
			"  " + ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" clear")
	}

	// Show contextual key hints when no notification or filter is active
	if right == "" {
		actionHint := ui.FooterKeyStyle.Render("x") + ui.FooterDescStyle.Render(" stop")
		if sel := m.selectedContainer(); sel != nil && !isContainerAlive(sel.State) {
			actionHint = ui.FooterKeyStyle.Render("r") + ui.FooterDescStyle.Render(" restart")
		}
		right = actionHint + "  " +
			ui.FooterKeyStyle.Render("l") + ui.FooterDescStyle.Render(" logs") + "  " +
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
	inner := max(0, m.width-2)
	if leftWidth+rightWidth > inner {
		left = ""
		leftWidth = 0
	}
	line := left + strings.Repeat(" ", max(0, inner-leftWidth-rightWidth)) + right

	return m.renderFooterLine(line)
}
