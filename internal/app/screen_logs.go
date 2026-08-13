package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/k3vur/tug/internal/ui"
)

func (m Model) handleLogKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// If search input is active, delegate to search handler
	if m.logSearching {
		return m.handleLogSearchKey(msg)
	}

	maxOff := max(0, len(m.logLines)-m.logViewHeight())
	switch msg.String() {
	case "esc":
		if m.logSearchText != "" {
			// First esc clears search
			m.logSearchText = ""
			m.logSearchInput.SetValue("")
			m.logSearchMatches = nil
			m.logSearchIdx = -1
			return m, nil
		}
		m.screen = ScreenMain
		if m.logCancel != nil {
			m.logCancel()
			m.logCancel = nil
			m.logCtxVal = nil
			m.logCh = nil
		}
		return m, nil
	case "q":
		m.screen = ScreenMain
		m.logSearchText = ""
		m.logSearchInput.SetValue("")
		m.logSearchMatches = nil
		m.logSearchIdx = -1
		if m.logCancel != nil {
			m.logCancel()
			m.logCancel = nil
			m.logCtxVal = nil
			m.logCh = nil
		}
		return m, nil
	case "/":
		m.logSearching = true
		m.logSearchInput.SetValue(m.logSearchText)
		m.logSearchInput.Focus()
		return m, m.logSearchInput.Focus()
	case "n":
		// Next search match
		if len(m.logSearchMatches) > 0 {
			m.logSearchIdx = (m.logSearchIdx + 1) % len(m.logSearchMatches)
			m.scrollToSearchMatch()
		}
		return m, nil
	case "N":
		// Previous search match
		if len(m.logSearchMatches) > 0 {
			m.logSearchIdx--
			if m.logSearchIdx < 0 {
				m.logSearchIdx = len(m.logSearchMatches) - 1
			}
			m.scrollToSearchMatch()
		}
		return m, nil
	case "f":
		m.logFollow = !m.logFollow
		if m.logFollow {
			m.logOffset = maxOff
		}
		return m, nil
	case "w":
		m.logWrap = !m.logWrap
		return m, nil
	case "t":
		m.logShowTimestamps = !m.logShowTimestamps
		return m, nil
	case "j", "down":
		m.logFollow = false
		if m.logOffset < maxOff {
			m.logOffset++
		}
		return m, nil
	case "k", "up":
		m.logFollow = false
		if m.logOffset > 0 {
			m.logOffset--
		}
		return m, nil
	case "G", "end":
		m.logFollow = true
		m.logOffset = maxOff
		return m, nil
	case "g", "home":
		m.logFollow = false
		m.logOffset = 0
		return m, nil
	case "ctrl+d":
		m.logFollow = false
		m.logOffset = min(m.logOffset+m.logViewHeight()/2, maxOff)
		return m, nil
	case "ctrl+u":
		m.logFollow = false
		m.logOffset = max(m.logOffset-m.logViewHeight()/2, 0)
		return m, nil
	}
	return m, nil
}

func (m Model) handleLogSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.logSearching = false
		m.logSearchInput.Blur()
		return m, nil
	case "enter":
		m.logSearching = false
		m.logSearchText = m.logSearchInput.Value()
		m.logSearchInput.Blur()
		m.updateLogSearchMatches()
		// Jump to first match if any
		if len(m.logSearchMatches) > 0 {
			m.logSearchIdx = 0
			m.scrollToSearchMatch()
		}
		return m, nil
	default:
		var cmd tea.Cmd
		m.logSearchInput, cmd = m.logSearchInput.Update(msg)
		// Live search update
		m.logSearchText = m.logSearchInput.Value()
		m.updateLogSearchMatches()
		if len(m.logSearchMatches) > 0 {
			m.logSearchIdx = 0
			m.scrollToSearchMatch()
		} else {
			m.logSearchIdx = -1
		}
		return m, cmd
	}
}

func (m *Model) updateLogSearchMatches() {
	m.logSearchMatches = nil
	m.logSearchIdx = -1
	if m.logSearchText == "" {
		return
	}
	query := strings.ToLower(m.logSearchText)
	for i, line := range m.logLines {
		if strings.Contains(strings.ToLower(line), query) {
			m.logSearchMatches = append(m.logSearchMatches, i)
		}
	}
}

func (m *Model) scrollToSearchMatch() {
	if m.logSearchIdx < 0 || m.logSearchIdx >= len(m.logSearchMatches) {
		return
	}
	matchLine := m.logSearchMatches[m.logSearchIdx]
	viewH := m.logViewHeight()
	// Center the match in the viewport
	m.logOffset = max(0, matchLine-viewH/2)
	maxOff := max(0, len(m.logLines)-viewH)
	if m.logOffset > maxOff {
		m.logOffset = maxOff
	}
	m.logFollow = false
}

func (m Model) viewLogs() string {
	var b strings.Builder

	name := m.logContainerID
	if len(name) > 12 {
		name = name[:12]
	}
	for _, c := range m.containers {
		if c.ID == m.logContainerID {
			name = c.Name
			break
		}
	}

	followIndicator := ui.ErrorStyle.Render("[Follow: OFF]")
	if m.logFollow {
		followIndicator = ui.SuccessStyle.Render("[Follow: ON]")
	}

	headerText := "LOGS: " + name
	indicatorText := "[Follow: OFF]"
	headerRendered := ui.OverlayHeaderStyle.Render(headerText)
	spacing := max(1, m.width-lipgloss.Width(headerRendered)-len(indicatorText)-1)
	b.WriteString(headerRendered + strings.Repeat(" ", spacing) + followIndicator)
	b.WriteString("\n")
	b.WriteString(strings.Repeat("─", m.width))
	b.WriteString("\n")

	viewH := m.logViewHeight()

	// Clamp offset
	offset := m.logOffset
	maxOff := max(0, len(m.logLines)-viewH)
	if offset > maxOff {
		offset = maxOff
	}
	if offset < 0 {
		offset = 0
	}

	end := min(offset+viewH, len(m.logLines))

	// Build set of matching lines for fast lookup
	matchLineSet := make(map[int]bool, len(m.logSearchMatches))
	for _, idx := range m.logSearchMatches {
		matchLineSet[idx] = true
	}
	// Current match line
	currentMatchLine := -1
	if m.logSearchIdx >= 0 && m.logSearchIdx < len(m.logSearchMatches) {
		currentMatchLine = m.logSearchMatches[m.logSearchIdx]
	}

	rendered := 0
	for i := offset; i < end && rendered < viewH; i++ {
		line := m.logLines[i]
		if !m.logShowTimestamps {
			line = stripTimestamp(line)
		}
		if !m.logWrap && len(line) > m.width {
			line = line[:m.width-1] + "…"
		}
		// Highlight search matches
		if m.logSearchText != "" && matchLineSet[i] {
			line = highlightSearchMatches(line, m.logSearchText, i == currentMatchLine)
		}
		b.WriteString(line)
		b.WriteString("\n")
		rendered++
	}
	for rendered < viewH {
		b.WriteString("\n")
		rendered++
	}

	switch {
	case m.logSearching:
		searchInfo := ""
		if len(m.logSearchMatches) > 0 {
			searchInfo = ui.FooterDescStyle.Render(fmt.Sprintf(" (%d/%d)", m.logSearchIdx+1, len(m.logSearchMatches)))
		} else if m.logSearchText != "" {
			searchInfo = ui.ErrorStyle.Render(" (no matches)")
		}
		b.WriteString(m.logSearchInput.View() + searchInfo)
	case m.logSearchText != "":
		searchStatus := ui.FooterKeyStyle.Render("/") +
			ui.FilterInputStyle.Render(m.logSearchText)
		if len(m.logSearchMatches) > 0 {
			idx := m.logSearchIdx + 1
			if idx < 1 {
				idx = 1
			}
			searchStatus += ui.FooterDescStyle.Render(fmt.Sprintf(" (%d/%d)", idx, len(m.logSearchMatches)))
		}
		searchStatus += "  " + ui.FooterKeyStyle.Render("n") + ui.FooterDescStyle.Render("/") +
			ui.FooterKeyStyle.Render("N") + ui.FooterDescStyle.Render(" next/prev") +
			"  " + ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" clear")
		b.WriteString(ui.FooterStyle.Render(searchStatus))
	default:
		footer := ui.FooterKeyStyle.Render("<f>") + ui.FooterDescStyle.Render("Follow") + " " +
			ui.FooterKeyStyle.Render("<w>") + ui.FooterDescStyle.Render("Wrap") + " " +
			ui.FooterKeyStyle.Render("</>") + ui.FooterDescStyle.Render("Search") + " " +
			ui.FooterKeyStyle.Render("<t>") + ui.FooterDescStyle.Render("Timestamps") + " " +
			ui.FooterKeyStyle.Render("<Esc>") + ui.FooterDescStyle.Render("Back")
		b.WriteString(ui.FooterStyle.Render(footer))
	}

	return b.String()
}

// highlightSearchMatches highlights occurrences of query in line using yellow background.
func highlightSearchMatches(line, query string, isCurrentMatch bool) string {
	if query == "" {
		return line
	}
	lower := strings.ToLower(line)
	lowerQuery := strings.ToLower(query)

	var result strings.Builder
	lastIdx := 0
	for {
		idx := strings.Index(lower[lastIdx:], lowerQuery)
		if idx == -1 {
			result.WriteString(line[lastIdx:])
			break
		}
		idx += lastIdx
		// Write text before match
		result.WriteString(line[lastIdx:idx])
		// Write highlighted match
		matchText := line[idx : idx+len(query)]
		if isCurrentMatch {
			result.WriteString(ui.SearchCurrentMatchStyle.Render(matchText))
		} else {
			result.WriteString(ui.SearchMatchStyle.Render(matchText))
		}
		lastIdx = idx + len(query)
	}
	return result.String()
}
