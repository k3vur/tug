package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/k3vur/tug/internal/ui"
)

func (m Model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "enter":
		action := m.confirm
		m.confirm = nil
		needSpinner := len(m.pendingActions) == 0
		actionLabels := map[string]string{"stop": "stopping", "delete": "deleting"}
		m.pendingActions[action.ContainerID] = actionLabels[action.Action]
		var cmds []tea.Cmd
		switch action.Action {
		case "stop":
			cmds = append(cmds, stopContainer(m.client, action.ContainerID, action.Name))
		case "delete":
			cmds = append(cmds, removeContainer(m.client, action.ContainerID, action.Name))
		}
		if needSpinner {
			cmds = append(cmds, spinnerTick())
		}
		return m, tea.Batch(cmds...)
	case "n", "esc":
		m.confirm = nil
	}
	return m, nil
}

func (m Model) handleShellErrKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", "esc":
		m.shellErr = nil
	}
	return m, nil
}

func (m Model) overlayConfirm(bg string) string {
	action := titleCase(m.confirm.Action)
	inner := max(4, m.width-6) // dialog border (2) + horizontal padding (4)
	lines := wrapToWidth(ui.DialogTitleStyle.Render(
		fmt.Sprintf("%s container %q?", action, m.confirm.Name)), inner)
	lines = append(lines, "")
	lines = append(lines, ui.FooterKeyStyle.Render("[Y]")+"es    "+ui.FooterKeyStyle.Render("[N]")+"o")

	dialog := clipToWidth(ui.DialogStyle.Render(strings.Join(lines, "\n")), m.width)
	return overlayCenter(bg, dialog, m.width)
}

func (m Model) overlayShellErr(bg string) string {
	name := m.shellErr.ContainerName
	inner := max(4, m.width-6) // dialog border (2) + horizontal padding (4)

	lines := wrapToWidth(ui.DialogTitleStyle.Render(fmt.Sprintf("Cannot open shell in %q", name)), inner)
	lines = append(lines, "")
	lines = append(lines, wrapToWidth("No shell found. Tried /bin/bash, /bin/sh, /bin/ash.", inner)...)
	lines = append(lines, "")
	lines = append(lines, wrapToWidth("This container may use a distroless or scratch base image with no shell.", inner)...)
	if m.shellErr.Err != nil {
		lines = append(lines, "")
		lines = append(lines, wrapToWidth(ui.ErrorStyle.Render("Error: "+m.shellErr.Err.Error()), inner)...)
	}
	lines = append(lines, "", ui.FooterKeyStyle.Render("[OK]"))

	dialog := clipToWidth(ui.DialogStyle.Render(strings.Join(lines, "\n")), m.width)
	return overlayCenter(bg, dialog, m.width)
}

// overlayCenter centers dialog over the background content.
func overlayCenter(bg, dialog string, width int) string {
	lines := strings.Split(bg, "\n")
	dLines := strings.Split(dialog, "\n")
	startRow := max(0, (len(lines)-len(dLines))/2)

	for i, dl := range dLines {
		row := startRow + i
		if row < len(lines) {
			pad := max(0, (width-lipgloss.Width(dl))/2)
			lines[row] = strings.Repeat(" ", pad) + dl
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewTooSmall() string {
	msg := fmt.Sprintf("Terminal too small: need %dx%d, have %dx%d", emergencyMinWidth, emergencyMinHeight, m.width, m.height)
	return fitBox(msg, m.width, m.height)
}

func (m Model) viewDisconnected() string {
	if m.permissionDenied {
		return m.viewPermissionDenied()
	}

	msg := "Cannot connect to the Docker daemon.\n\n"
	msg += "Is Docker (or Rancher Desktop) running?\n\n"
	if m.connErr != nil {
		msg += ui.ErrorStyle.Render(fmt.Sprintf("Error: %s", m.connErr)) + "\n\n"
	}
	msg += ui.WarnStyle.Render("Retrying every 5 seconds...") + "\n"
	msg += ui.FooterDescStyle.Render("Press q to quit.")

	return fitBox(msg, m.width, m.height)
}

func (m Model) viewPermissionDenied() string {
	msg := ui.ErrorStyle.Render("Permission denied") + "\n\n"
	msg += "Cannot access the Docker socket. Try running with sudo or adding your user to the \"docker\" group.\n\n"
	if m.connErr != nil {
		msg += ui.ErrorStyle.Render(fmt.Sprintf("Error: %s", m.connErr)) + "\n\n"
	}
	msg += ui.FooterDescStyle.Render("Press q to quit.")

	return fitBox(msg, m.width, m.height)
}
