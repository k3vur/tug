package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k3vur/tug/internal/docker"
)

func (m Model) openLogs(c *docker.ContainerInfo) (tea.Model, tea.Cmd) {
	// Cancel any existing log stream
	if m.logCancel != nil {
		m.logCancel()
	}
	m.logLines = nil
	m.logContainerID = c.ID
	m.logOffset = 0
	m.logFollow = true
	m.screen = ScreenLogs

	// Clear stale search state from any previous log session
	m.logSearching = false
	m.logSearchText = ""
	m.logSearchInput.SetValue("")
	m.logSearchMatches = nil
	m.logSearchIdx = -1

	ctx, cancel := context.WithCancel(context.Background())
	m.logCancel = cancel
	m.logCtxVal = ctx
	m.logCh = startLogStream(m.client, c.ID, ctx)

	return m, streamLogsCmd(m.client, c.ID, ctx, m.logCh)
}

func (m Model) openShell(c *docker.ContainerInfo) (tea.Model, tea.Cmd) {
	cmd := m.client.ExecShell(context.Background(), c.ID)
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return ContainerActionMsg{Action: "shell", ContainerID: c.ID, Name: c.Name, Err: err}
		}
		return ContainerActionMsg{Action: "shell", ContainerID: c.ID, Name: c.Name}
	})
}

// Utility functions

func formatBytes(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.0fM", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0fK", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%dB", b)
	}
}

// stripTimestamp removes a leading ISO 8601 / RFC 3339 timestamp from a log
// line. Docker log timestamps have the form "2006-01-02T15:04:05.999999999Z ".
// If no recognisable timestamp prefix is found, the line is returned as-is.
func stripTimestamp(line string) string {
	// Minimum RFC3339 is "2006-01-02T15:04:05Z " = 21 chars
	if len(line) < 21 {
		return line
	}
	// Quick sanity: check for "YYYY-" prefix and 'T' at position 10
	if line[4] != '-' || line[10] != 'T' {
		return line
	}
	// Find the first space after the timestamp. The timestamp ends before the
	// space. Docker timestamps always have at least one space separator.
	idx := strings.IndexByte(line, ' ')
	if idx < 19 { // minimum RFC3339 without space is 20 chars
		return line
	}
	// Verify the candidate looks like a timestamp by checking for trailing 'Z'
	// or '+'/'-' offset indicator near the end of the prefix.
	last := line[idx-1]
	if last != 'Z' && last != '0' && last != '9' &&
		!strings.ContainsAny(line[idx-6:idx], "+-Z") {
		return line
	}
	return line[idx+1:]
}

func formatDuration(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		days := int(d.Hours() / 24)
		return fmt.Sprintf("%dd", days)
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
