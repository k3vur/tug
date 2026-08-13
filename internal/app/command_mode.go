package app

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// knownCommands is the list of command-mode commands for auto-complete.
var knownCommands = []string{"quit", "q", "filter", "sort", "all"}

func (m Model) handleCommandKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.commandMode = false
		m.commandInput.SetValue("")
		m.commandInput.Blur()
		return m, nil
	case "enter":
		m.commandMode = false
		cmdText := m.commandInput.Value()
		m.commandInput.SetValue("")
		m.commandInput.Blur()
		return m.executeCommand(cmdText)
	case "tab":
		val := m.commandInput.Value()
		completed := commandAutoComplete(val)
		if completed != val {
			m.commandInput.SetValue(completed)
			m.commandInput.CursorEnd()
		}
		return m, nil
	default:
		var cmd tea.Cmd
		m.commandInput, cmd = m.commandInput.Update(msg)
		return m, cmd
	}
}

func (m Model) executeCommand(cmdText string) (tea.Model, tea.Cmd) {
	parts := strings.Fields(strings.TrimSpace(cmdText))
	if len(parts) == 0 {
		return m, nil
	}

	command := strings.ToLower(parts[0])

	switch command {
	case "q", "quit":
		return m, tea.Quit

	case "filter":
		text := ""
		if len(parts) > 1 {
			text = strings.Join(parts[1:], " ")
		}
		m.filterText = text
		m.filterInput.SetValue(text)
		m.applyFilter()
		m.sortContainers()
		if m.cursor >= len(m.filtered) {
			m.cursor = max(0, len(m.filtered)-1)
		}
		return m, nil

	case "sort":
		if len(parts) < 2 {
			m.notification = "Usage: sort <column> (name, image, status, cpu, mem, uptime)"
			m.notificationLvl = "error"
			return m, clearNotificationAfter(3 * time.Second)
		}
		col := strings.ToLower(parts[1])
		field, ok := parseSortColumn(col)
		if !ok {
			m.notification = fmt.Sprintf("Unknown sort column %q. Use: name, image, status, cpu, mem, uptime", col)
			m.notificationLvl = "error"
			return m, clearNotificationAfter(3 * time.Second)
		}
		m.toggleSort(field)
		return m, nil

	case "all":
		m.showStopped = !m.showStopped
		return m, fetchContainers(m.client, m.showStopped)

	default:
		m.notification = fmt.Sprintf("Unknown command: %q", command)
		m.notificationLvl = "error"
		return m, clearNotificationAfter(3 * time.Second)
	}
}

// parseSortColumn maps a column name to a SortField.
func parseSortColumn(col string) (SortField, bool) {
	switch col {
	case "name":
		return SortName, true
	case "image":
		return SortImage, true
	case "status":
		return SortStatus, true
	case "cpu":
		return SortCPU, true
	case "mem", "memory":
		return SortMem, true
	case "uptime":
		return SortUptime, true
	default:
		return SortName, false
	}
}

// commandAutoComplete completes a partial command from the known list.
func commandAutoComplete(partial string) string {
	if partial == "" {
		return partial
	}

	// Check if we're completing the first word or a subcommand argument
	parts := strings.Fields(partial)
	if len(parts) > 1 {
		// Auto-complete sort column names
		if strings.ToLower(parts[0]) == "sort" {
			prefix := strings.ToLower(parts[1])
			sortCols := []string{"name", "image", "status", "cpu", "mem", "uptime"}
			for _, col := range sortCols {
				if strings.HasPrefix(col, prefix) && col != prefix {
					return parts[0] + " " + col
				}
			}
		}
		return partial
	}

	lower := strings.ToLower(partial)
	for _, cmd := range knownCommands {
		if strings.HasPrefix(cmd, lower) && cmd != lower {
			return cmd
		}
	}
	return partial
}
