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

func (m Model) viewMain() string {
	var b strings.Builder

	header := m.renderHeader()
	b.WriteString(header)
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
		emptyMsg := "\n\n"
		if m.showStopped {
			emptyMsg += "       No containers found.\n"
		} else {
			emptyMsg += "       No running containers.\n"
			emptyMsg += "       Press 'a' to show stopped containers.\n"
		}
		b.WriteString(ui.FooterDescStyle.Render(emptyMsg))
		for i := 0; i < tableH-4; i++ {
			b.WriteString("\n")
		}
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

func (m Model) renderHeader() string {
	title := ui.HeaderStyle.Render("DOCKER TUI")
	ctx := ui.HeaderContextStyle.Render("ctx: " + m.contextName)

	running := 0
	for _, c := range m.containers {
		if c.State == "running" {
			running++
		}
	}
	count := ui.HeaderCountStyle.Render(fmt.Sprintf("Containers: %d running", running))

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

	flexSpace := max(10, w-fixedWidth-4)
	for i := range cols {
		if cols[i].width == 0 {
			cols[i].width = flexSpace / 2
		}
	}

	return cols
}

func (m Model) renderRow(idx int, selected bool) string {
	c := &m.filtered[idx]
	cols := m.visibleColumns()
	stats := m.statsCache[c.ID]

	values := make(map[string]string)
	values["NAME"] = c.Name
	values["IMAGE"] = c.Image
	values["STATUS"] = c.State
	values["PORTS"] = c.Ports
	values["CPU"] = fmt.Sprintf("%.1f%%", stats.CPUPercent)
	values["MEM"] = formatBytes(stats.MemUsage)
	values["UPTIME"] = formatDuration(time.Since(c.Created))
	values["ID"] = c.ShortID

	styledValues := make(map[string]string)
	for k, v := range values {
		switch k {
		case "STATUS":
			styledValues[k] = ui.StatusStyle(c.State).Render(v)
		case "CPU":
			styledValues[k] = ui.ResourceStyle(stats.CPUPercent).Render(v)
		case "MEM":
			styledValues[k] = ui.ResourceStyle(stats.MemPercent).Render(v)
		default:
			styledValues[k] = v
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
			text = styledValues[name]
			rawLen := len(values[name])
			if rawLen < col.width {
				text += strings.Repeat(" ", col.width-rawLen)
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
	if m.filterText != "" && !m.filtering {
		return ui.FooterStyle.Render(
			ui.FooterKeyStyle.Render(fmt.Sprintf("Filter (showing %d of %d): ", len(m.filtered), len(m.containers))) +
				ui.FilterInputStyle.Render(m.filterText) +
				"  " + ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" clear"),
		)
	}

	hints := []struct{ key, desc string }{
		{"l", "Logs"},
		{"s", "Shell"},
		{"x", "Stop"},
		{"r", "Restart"},
		{"d", "Delete"},
		{"/", "Filter"},
		{"?", "Help"},
	}

	var parts []string
	for _, h := range hints {
		parts = append(parts, ui.FooterKeyStyle.Render("<"+h.key+">")+ui.FooterDescStyle.Render(h.desc))
	}

	all := strings.Join(parts, " ")
	if m.showStopped {
		all += "  " + ui.WarnStyle.Render("[ALL]")
	}
	return ui.FooterStyle.Render(all)
}
