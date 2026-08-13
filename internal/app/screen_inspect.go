package app

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k3vur/tug/internal/ui"
)

func (m Model) handleInspectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.screen = ScreenMain
		m.inspectData = nil
		m.inspectShowSecret = false
		return m, nil
	case "j", "down":
		m.inspectOffset++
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
		m.inspectOffset = 99999
		return m, nil
	case "ctrl+d":
		m.inspectOffset += max(1, (m.height-2)/2)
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
			return m, restartContainer(m.client, m.inspectContainer.ID, m.inspectContainer.Name)
		}
	}
	return m, nil
}

func (m Model) viewInspect() string {
	if m.inspectContainer == nil {
		return "No container selected."
	}
	c := m.inspectContainer
	stats := m.statsCache[c.ID]
	sep := strings.Repeat("─", m.width)

	var lines []string
	lines = append(lines, ui.OverlayHeaderStyle.Render("INSPECT: "+c.Name))
	lines = append(lines, sep)

	if m.inspectData == nil {
		// Fallback: show basic info while loading
		lines = append(lines, fmt.Sprintf("  ID:         %s", c.ShortID))
		lines = append(lines, fmt.Sprintf("  Image:      %s", c.Image))
		lines = append(lines, fmt.Sprintf("  Status:     %s", c.Status))
		lines = append(lines, fmt.Sprintf("  State:      %s", ui.StatusStyle(c.State).Render(c.State)))
		lines = append(lines, fmt.Sprintf("  Created:    %s", c.Created.Format(time.RFC3339)))
		lines = append(lines, "")
		lines = append(lines, ui.FooterDescStyle.Render("  Loading inspect data..."))
	} else {
		d := m.inspectData

		// Container info section
		lines = append(lines, fmt.Sprintf("  ID:         %s", d.ID))
		lines = append(lines, fmt.Sprintf("  Image:      %s", d.Image))
		lines = append(lines, fmt.Sprintf("  Created:    %s", d.Created))
		lines = append(lines, fmt.Sprintf("  Status:     %s", ui.StatusStyle(c.State).Render(d.Status)))
		lines = append(lines, fmt.Sprintf("  Platform:   %s", d.Platform))
		lines = append(lines, fmt.Sprintf("  Restart:    %s", d.RestartPolicy))

		// Resources section
		lines = append(lines, sep)
		lines = append(lines, ui.TableHeaderStyle.Render("  RESOURCES"))
		lines = append(lines, fmt.Sprintf("  CPU:        %s", ui.ResourceStyle(stats.CPUPercent).Render(fmt.Sprintf("%.1f%%", stats.CPUPercent))))
		lines = append(lines, fmt.Sprintf("  Memory:     %s / %s (%s)", formatBytes(stats.MemUsage), formatBytes(stats.MemLimit), ui.ResourceStyle(stats.MemPercent).Render(fmt.Sprintf("%.1f%%", stats.MemPercent))))
		lines = append(lines, fmt.Sprintf("  PIDs:       %d", stats.PIDs))

		// Network section
		if len(d.Networks) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.TableHeaderStyle.Render("  NETWORK"))
			for _, net := range d.Networks {
				gw := ""
				if net.Gateway != "" {
					gw = fmt.Sprintf("    gateway: %s", net.Gateway)
				}
				lines = append(lines, fmt.Sprintf("  %-10s %s%s", net.Name, net.IP, gw))
			}
		}

		// Ports section
		if len(d.Ports) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.TableHeaderStyle.Render("  PORTS"))
			for _, p := range d.Ports {
				lines = append(lines, fmt.Sprintf("  %s -> %s", p.ContainerPort, p.HostBinding))
			}
		}

		// Mounts section
		if len(d.Mounts) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.TableHeaderStyle.Render("  MOUNTS"))
			for _, mount := range d.Mounts {
				lines = append(lines, fmt.Sprintf("  %s -> %s (%s)", mount.Source, mount.Destination, mount.Mode))
			}
		}

		// Environment section
		if len(d.EnvVars) > 0 {
			lines = append(lines, sep)
			secretHint := ""
			if !m.inspectShowSecret {
				secretHint = ui.FooterDescStyle.Render("  (Ctrl-s to reveal secrets)")
			} else {
				secretHint = ui.WarnStyle.Render("  (secrets visible)")
			}
			lines = append(lines, ui.TableHeaderStyle.Render("  ENVIRONMENT")+secretHint)
			for _, env := range d.EnvVars {
				val := env.Value
				if env.Sensitive && !m.inspectShowSecret {
					val = "*****"
				}
				lines = append(lines, fmt.Sprintf("  %s=%s", env.Key, val))
			}
		}

		// Compose section
		if c.ComposeProject != "" {
			lines = append(lines, sep)
			lines = append(lines, ui.TableHeaderStyle.Render("  COMPOSE"))
			lines = append(lines, fmt.Sprintf("  Project:    %s", c.ComposeProject))
			lines = append(lines, fmt.Sprintf("  Service:    %s", c.ComposeService))
		}
	}

	lines = append(lines, "")

	viewH := m.height - 2
	maxOff := max(0, len(lines)-viewH)
	if m.inspectOffset > maxOff {
		m.inspectOffset = maxOff
	}
	start := m.inspectOffset
	end := min(start+viewH, len(lines))

	var b strings.Builder
	for i := start; i < end; i++ {
		b.WriteString(lines[i])
		b.WriteString("\n")
	}
	for i := end - start; i < viewH; i++ {
		b.WriteString("\n")
	}

	footer := ui.FooterKeyStyle.Render("<l>") + ui.FooterDescStyle.Render("Logs") + " " +
		ui.FooterKeyStyle.Render("<s>") + ui.FooterDescStyle.Render("Shell") + " " +
		ui.FooterKeyStyle.Render("<x>") + ui.FooterDescStyle.Render("Stop") + " " +
		ui.FooterKeyStyle.Render("<r>") + ui.FooterDescStyle.Render("Restart") + " " +
		ui.FooterKeyStyle.Render("<Ctrl-s>") + ui.FooterDescStyle.Render("Secrets") + " " +
		ui.FooterKeyStyle.Render("<Esc>") + ui.FooterDescStyle.Render("Back")
	b.WriteString(ui.FooterStyle.Render(footer))

	return b.String()
}
