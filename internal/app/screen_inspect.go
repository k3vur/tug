package app

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k3vur/tug/internal/ui"
)

// maxInspectOffset is a safety cap for the inspect scroll offset.
// The view clamps to actual content length, but this prevents unbounded drift.
const maxInspectOffset = 500

func (m Model) handleInspectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.screen = ScreenMain
		m.inspectData = nil
		m.inspectShowSecret = false
		return m, nil
	case "j", "down":
		m.inspectOffset = min(m.inspectOffset+1, maxInspectOffset)
		return m, nil
	case "k", "up":
		if m.inspectOffset > 0 {
			m.inspectOffset--
		}
		return m, nil
	case "g", "home":
		m.inspectOffset = 0
		return m, nil
	case "G", "end":
		// Will be clamped by view
		m.inspectOffset = maxInspectOffset
		return m, nil
	case "ctrl+d":
		m.inspectOffset = min(m.inspectOffset+max(1, (m.height-2)/2), maxInspectOffset)
		return m, nil
	case "ctrl+u":
		m.inspectOffset = max(0, m.inspectOffset-max(1, (m.height-2)/2))
		return m, nil
	case "ctrl+s":
		m.inspectShowSecret = !m.inspectShowSecret
		return m, nil
	case "l":
		if m.inspectContainer != nil {
			return m.openLogs(m.inspectContainer)
		}
	case "s":
		if m.inspectContainer != nil {
			return m.openShell(m.inspectContainer)
		}
	case "x":
		if m.inspectContainer != nil && m.inspectContainer.State == "running" {
			m.confirm = &ConfirmAction{Action: "stop", ContainerID: m.inspectContainer.ID, Name: m.inspectContainer.Name}
		}
		return m, nil
	case "r":
		if m.inspectContainer != nil {
			needSpinner := len(m.pendingActions) == 0
			m.pendingActions[m.inspectContainer.ID] = "restarting"
			cmds := []tea.Cmd{restartContainer(m.client, m.inspectContainer.ID, m.inspectContainer.Name)}
			if needSpinner {
				cmds = append(cmds, spinnerTick())
			}
			return m, tea.Batch(cmds...)
		}
	}
	return m, nil
}

// inspectKV renders a label-value pair with consistent alignment, narrowing
// the label on compact screens to leave room for the value.
func (m Model) inspectKV(label, value string) string {
	labelWidth := 14
	if m.compact() {
		labelWidth = max(6, min(14, m.width/3))
	}
	return ui.InspectLabelStyle.Width(labelWidth).Render(label+":") + " " + ui.InspectValueStyle.Render(value)
}

func (m Model) viewInspect() string {
	if m.inspectContainer == nil {
		return "No container selected."
	}
	c := m.inspectContainer
	stats := m.statsCache[c.ID]
	sep := ui.TitleBarRuleStyle.Render(strings.Repeat("─", m.width))

	var lines []string
	lines = append(lines, ui.OverlayHeaderStyle.Render("INSPECT: "+c.Name))
	lines = append(lines, sep)

	if m.inspectData == nil {
		// Fallback: show basic info while loading
		lines = append(lines, m.inspectKV("ID", c.ShortID))
		lines = append(lines, m.inspectKV("Image", c.Image))
		lines = append(lines, m.inspectKV("Status", c.Status))
		lines = append(lines, m.inspectKV("State", ui.StatusStyle(c.State).Render(c.State)))
		lines = append(lines, m.inspectKV("Created", c.Created.Format(time.RFC3339)))
		lines = append(lines, "")
		lines = append(lines, ui.FooterDescStyle.Render("  Loading inspect data..."))
	} else {
		d := m.inspectData

		// Container info section
		lines = append(lines, m.inspectKV("ID", d.ID))
		lines = append(lines, m.inspectKV("Image", d.Image))
		lines = append(lines, m.inspectKV("Created", d.Created))
		lines = append(lines, m.inspectKV("Status", ui.StatusStyle(c.State).Render(d.Status)))
		lines = append(lines, m.inspectKV("Platform", d.Platform))
		lines = append(lines, m.inspectKV("Restart", d.RestartPolicy))

		// Resources section
		lines = append(lines, sep)
		lines = append(lines, ui.InspectSectionStyle.Render("  RESOURCES"))
		lines = append(lines, m.inspectKV("CPU", ui.ResourceStyle(stats.CPUPercent).Render(fmt.Sprintf("%.1f%%", stats.CPUPercent))))
		memStr := fmt.Sprintf("%s / %s (%s)",
			formatBytes(stats.MemUsage), formatBytes(stats.MemLimit),
			ui.ResourceStyle(stats.MemPercent).Render(fmt.Sprintf("%.1f%%", stats.MemPercent)))
		lines = append(lines, m.inspectKV("Memory", memStr))
		lines = append(lines, m.inspectKV("PIDs", fmt.Sprintf("%d", stats.PIDs)))

		// Network section
		if len(d.Networks) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.InspectSectionStyle.Render("  NETWORK"))
			for _, net := range d.Networks {
				gw := ""
				if net.Gateway != "" {
					gw = ui.FooterDescStyle.Render("  gw: " + net.Gateway)
				}
				lines = append(lines, m.inspectKV(net.Name, ui.InfoHighlightStyle.Render(net.IP)+gw))
			}
		}

		// Ports section
		if len(d.Ports) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.InspectSectionStyle.Render("  PORTS"))
			for _, p := range d.Ports {
				lines = append(lines, m.inspectKV(p.ContainerPort, p.HostBinding))
			}
		}

		// Mounts section
		if len(d.Mounts) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.InspectSectionStyle.Render("  MOUNTS"))
			for _, mount := range d.Mounts {
				mode := ui.FooterDescStyle.Render(" (" + mount.Mode + ")")
				lines = append(lines, "  "+ui.FooterDescStyle.Render(mount.Source)+" -> "+ui.InspectValueStyle.Render(mount.Destination)+mode)
			}
		}

		// Environment section
		if len(d.EnvVars) > 0 {
			lines = append(lines, sep)
			secretHint := ""
			if !m.inspectShowSecret {
				secretHint = ui.FooterDescStyle.Render("  (Ctrl-s to reveal)")
			} else {
				secretHint = ui.WarnStyle.Render("  (secrets visible)")
			}
			lines = append(lines, ui.InspectSectionStyle.Render("  ENVIRONMENT")+secretHint)
			for _, env := range d.EnvVars {
				val := env.Value
				if env.Sensitive && !m.inspectShowSecret {
					val = ui.DimTextStyle.Render("*****")
				}
				lines = append(lines, "  "+ui.FooterDescStyle.Render(env.Key+"=")+(val))
			}
		}

		// Compose section
		if c.ComposeProject != "" {
			lines = append(lines, sep)
			lines = append(lines, ui.InspectSectionStyle.Render("  COMPOSE"))
			lines = append(lines, m.inspectKV("Project", c.ComposeProject))
			lines = append(lines, m.inspectKV("Service", c.ComposeService))
		}
	}

	lines = append(lines, "")

	// Wrap to terminal width so narrow screens stay readable, then scroll.
	wrapped := make([]string, 0, len(lines))
	for _, ln := range lines {
		wrapped = append(wrapped, wrapToWidth(ln, m.width)...)
	}
	lines = wrapped

	viewH := m.height - 2
	maxOff := max(0, len(lines)-viewH)
	offset := min(m.inspectOffset, maxOff)
	start := offset
	end := min(start+viewH, len(lines))

	var b strings.Builder
	for i := start; i < end; i++ {
		b.WriteString(lines[i])
		b.WriteString("\n")
	}
	for i := end - start; i < viewH; i++ {
		b.WriteString("\n")
	}

	// Scroll position
	scrollInfo := formatScrollPosition(offset, len(lines), viewH)
	var footer string
	if m.compact() {
		footer = ui.FooterKeyStyle.Render("j/k") + ui.FooterDescStyle.Render(" scroll  ") +
			ui.FooterKeyStyle.Render("l") + ui.FooterDescStyle.Render(" logs  ") +
			ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" back")
	} else {
		footer = ui.FooterKeyStyle.Render("l") + ui.FooterDescStyle.Render(" logs") + "  " +
			ui.FooterKeyStyle.Render("s") + ui.FooterDescStyle.Render(" shell") + "  " +
			ui.FooterKeyStyle.Render("x") + ui.FooterDescStyle.Render(" stop") + "  " +
			ui.FooterKeyStyle.Render("r") + ui.FooterDescStyle.Render(" restart") + "  " +
			ui.FooterKeyStyle.Render("Ctrl-s") + ui.FooterDescStyle.Render(" secrets") + "  " +
			ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" back")
	}
	if scrollInfo != "" {
		footer = ui.FooterDescStyle.Render(scrollInfo) + "  " + footer
	}
	b.WriteString(m.renderFooterLine(footer))

	return b.String()
}
