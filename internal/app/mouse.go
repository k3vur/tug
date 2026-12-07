package app

import tea "github.com/charmbracelet/bubbletea"

// handleMouse routes mouse input: on the main list, left press activates a
// row/card exactly like Enter and the wheel moves like Up/Down; on logs,
// inspect and help the wheel scrolls like Up/Down. Left clicks elsewhere are
// inert.
func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Modals, inputs and disconnected views own the keyboard; mouse must not
	// bypass them.
	if !m.connected || m.confirm != nil || m.shellErr != nil ||
		m.filtering || m.commandMode || m.logSearching ||
		m.width < emergencyMinWidth || m.height < emergencyMinHeight {
		return m, nil
	}
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}

	switch m.screen {
	case ScreenMain:
		switch msg.Button {
		case tea.MouseButtonLeft:
			if idx, ok := m.containerIndexAt(msg.X, msg.Y); ok {
				m.cursor = idx
				return m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
			}
		case tea.MouseButtonWheelUp:
			return m.handleKey(tea.KeyMsg{Type: tea.KeyUp})
		case tea.MouseButtonWheelDown:
			return m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
		}
	case ScreenLogs:
		switch msg.Button {
		case tea.MouseButtonWheelLeft:
			return m.handleKey(tea.KeyMsg{Type: tea.KeyLeft})
		case tea.MouseButtonWheelRight:
			return m.handleKey(tea.KeyMsg{Type: tea.KeyRight})
		case tea.MouseButtonWheelUp:
			// Shifted wheel pans horizontally; check before vertical routing
			if msg.Shift {
				return m.handleKey(tea.KeyMsg{Type: tea.KeyLeft})
			}
			return m.handleKey(tea.KeyMsg{Type: tea.KeyUp})
		case tea.MouseButtonWheelDown:
			if msg.Shift {
				return m.handleKey(tea.KeyMsg{Type: tea.KeyRight})
			}
			return m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
		}
	case ScreenInspect, ScreenHelp:
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			return m.handleKey(tea.KeyMsg{Type: tea.KeyUp})
		case tea.MouseButtonWheelDown:
			return m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
		}
	}

	return m, nil
}

// listStartIndex returns the index of the first container drawn in the list
// viewport. The renderer and the hit-test must agree, so both use this.
func (m Model) listStartIndex() int {
	if m.compact() {
		return max(0, m.cursor-m.listCapacity()+1)
	}
	if m.cursor >= m.tableHeight() {
		return m.cursor - m.tableHeight() + 1
	}
	return 0
}

// containerIndexAt maps a zero-based terminal cell to an index in m.filtered.
// Blank padding, chrome and rows that are not containers report false.
func (m Model) containerIndexAt(x, y int) (int, bool) {
	if x < 0 || x >= m.width || y < 0 || y >= m.height || len(m.filtered) == 0 {
		return 0, false
	}

	start := m.listStartIndex()

	if m.compact() {
		// One header line, then two physical lines per card.
		if y < 1 {
			return 0, false
		}
		offset := (y - 1) / 2
		idx := start + offset
		if offset >= m.listCapacity() || idx >= len(m.filtered) {
			return 0, false
		}
		return idx, true
	}

	// Header, title bar and column header occupy rows 0-2.
	if y < 3 {
		return 0, false
	}

	rendered := 0
	prevAlive := start == 0 || isContainerAlive(m.filtered[start].State)
	for i := start; i < len(m.filtered) && rendered < m.tableHeight(); i++ {
		alive := isContainerAlive(m.filtered[i].State)
		if prevAlive && !alive && m.sortField == SortStatus && rendered > 0 {
			if y-3 == rendered {
				return 0, false // separator line, no container
			}
			rendered++
			if rendered >= m.tableHeight() {
				break
			}
		}
		prevAlive = alive
		if y-3 == rendered {
			return i, true
		}
		rendered++
	}

	return 0, false
}
