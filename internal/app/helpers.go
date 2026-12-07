package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/k3vur/tug/internal/docker"
)

// spinnerFrames contains the braille dot animation frames.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// spinnerTick returns a command that sends a SpinnerTickMsg after 80ms.
func spinnerTick() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(_ time.Time) tea.Msg {
		return SpinnerTickMsg{}
	})
}

func (m Model) openLogs(c *docker.ContainerInfo) (tea.Model, tea.Cmd) {
	// Cancel any existing log stream
	if m.logCancel != nil {
		m.logCancel()
	}
	m.logLines = nil
	m.logContainerID = c.ID
	m.logOffset = 0
	m.logHorizontalOffset = 0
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

// Layout helpers

// truncateToWidth truncates plain text to fit within maxWidth display columns,
// appending "…" if truncated. Uses rune iteration for correct multi-byte handling.
func truncateToWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > maxWidth-1 { // leave room for "…"
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteString("…")
	return b.String()
}

// cropToWidth returns the display cells of s starting at cell `start`, up to
// maxWidth cells. A rune straddling the window start is included, shifting
// the window left so no partial rune is ever shown.
func cropToWidth(s string, start, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	i := 0
	skipped := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		rw := lipgloss.Width(string(r))
		if skipped+rw > start {
			break // rune straddles the window start
		}
		skipped += rw
		i += size
	}
	var b strings.Builder
	w := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		rw := lipgloss.Width(string(r))
		if w+rw > maxWidth {
			break
		}
		b.WriteRune(r)
		w += rw
		i += size
	}
	return b.String()
}

// logHorizontalMax derives the maximum useful horizontal pan offset from the
// loaded log content (after the active timestamp transformation) and the
// terminal width.
func (m Model) logHorizontalMax() int {
	widest := m.width
	for _, line := range m.logLines {
		if !m.logShowTimestamps {
			line = stripTimestamp(line)
		} else {
			line = humanizeTimestamp(line)
		}
		if w := lipgloss.Width(line); w > widest {
			widest = w
		}
	}
	return max(0, widest-m.width)
}

// panHorizontal pans the log viewport by delta display cells, clamped to the
// content-derived maximum. Only actual movement disables wrapping.
func (m *Model) panHorizontal(delta int) {
	next := max(0, min(m.logHorizontalOffset+delta, m.logHorizontalMax()))
	if next != m.logHorizontalOffset {
		m.logHorizontalOffset = next
		m.logWrap = false
	}
}

// padToWidth fits plain text to exactly w display cells.
func padToWidth(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = truncateToWidth(s, w)
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

// clipToWidth truncates rendered (possibly styled) content to w display cells.
func clipToWidth(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(s)
}

// wrapToWidth word-wraps rendered content to w display cells without padding.
func wrapToWidth(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	lines := strings.Split(lipgloss.NewStyle().Width(w).Render(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

// fitBox centers content in a width×height box, wrapping to width.
func fitBox(content string, width, height int) string {
	lines := wrapToWidth(content, max(1, width-1))
	if len(lines) > height {
		lines = lines[:height]
	}
	return lipgloss.NewStyle().
		Width(width).Height(height).MaxWidth(width).
		Align(lipgloss.Center, lipgloss.Center).
		Render(strings.Join(lines, "\n"))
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

// humanizeTimestamp replaces a leading RFC 3339 timestamp in a log line with
// a human-readable local time format. Lines without timestamps are returned
// unchanged.
func humanizeTimestamp(line string) string {
	if len(line) < 21 || line[4] != '-' || line[10] != 'T' {
		return line
	}
	idx := strings.IndexByte(line, ' ')
	if idx < 19 {
		return line
	}
	tsStr := line[:idx]
	t, err := time.Parse(time.RFC3339Nano, tsStr)
	if err != nil {
		// Try without nano
		t, err = time.Parse(time.RFC3339, tsStr)
		if err != nil {
			return line
		}
	}
	t = t.Local()
	now := time.Now()
	var formatted string
	switch {
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		formatted = t.Format("15:04:05")
	case t.Year() == now.Year():
		formatted = t.Format("Jan 02 15:04:05")
	default:
		formatted = t.Format("2006-01-02 15:04:05")
	}
	return formatted + " " + line[idx+1:]
}

// detectLogLevel returns a log level string by scanning for common level
// keywords in a log line. Returns "error", "warn", "debug", or "".
// isWordChar returns true if c is a letter, digit, or hyphen (for hyphenated words).
func isWordChar(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}

// isLevelWord checks if the keyword at position idx in s is delimited by
// non-word characters (or is at the start/end of the string).
func isLevelWord(s string, idx, length int) bool {
	if idx > 0 && isWordChar(s[idx-1]) {
		return false
	}
	end := idx + length
	if end < len(s) && isWordChar(s[end]) {
		return false
	}
	return true
}

// containsWord checks if keyword appears as a standalone word in s.
func containsWord(s, keyword string) bool {
	offset := 0
	for {
		idx := strings.Index(s[offset:], keyword)
		if idx == -1 {
			return false
		}
		if isLevelWord(s, offset+idx, len(keyword)) {
			return true
		}
		offset += idx + len(keyword)
	}
}

func detectLogLevel(line string) string {
	// Strip timestamp for level detection
	stripped := stripTimestamp(line)
	upper := strings.ToUpper(stripped)

	// Check first 80 chars for performance (level is typically near the start)
	if len(upper) > 80 {
		upper = upper[:80]
	}

	switch {
	case containsWord(upper, "ERROR") ||
		containsWord(upper, "FATAL") ||
		containsWord(upper, "PANIC"):
		return "error"
	case containsWord(upper, "WARN") ||
		containsWord(upper, "WARNING"):
		return "warn"
	case containsWord(upper, "DEBUG") ||
		containsWord(upper, "TRACE"):
		return "debug"
	default:
		return ""
	}
}

// formatScrollPosition returns a "[current/total]" string for scroll indicators.
// Returns "" when all content fits in the viewport.
func formatScrollPosition(offset, totalLines, viewHeight int) string {
	if totalLines <= viewHeight {
		return ""
	}
	currentLine := offset + viewHeight
	if currentLine > totalLines {
		currentLine = totalLines
	}
	return fmt.Sprintf("[%d/%d]", currentLine, totalLines)
}
