package app

import tea "charm.land/bubbletea/v2"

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

	mouse := msg.Mouse()
	_, click := msg.(tea.MouseClickMsg)
	_, wheel := msg.(tea.MouseWheelMsg)
	if !click && !wheel {
		return m, nil
	}

	switch m.screen {
	case ScreenMain:
		if click && mouse.Button == tea.MouseLeft {
			if idx, ok := m.containerIndexAt(mouse.X, mouse.Y); ok {
				m.cursor = idx
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
			}
			return m, nil
		}
		if wheel {
			switch mouse.Button {
			case tea.MouseWheelUp:
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyUp})
			case tea.MouseWheelDown:
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyDown})
			}
		}
	case ScreenLogs:
		if wheel {
			switch mouse.Button {
			case tea.MouseWheelLeft:
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyLeft})
			case tea.MouseWheelRight:
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyRight})
			case tea.MouseWheelUp:
				// Shifted wheel pans horizontally; check before vertical routing
				if mouse.Mod.Contains(tea.ModShift) {
					return m.handleKey(tea.KeyPressMsg{Code: tea.KeyLeft})
				}
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyUp})
			case tea.MouseWheelDown:
				if mouse.Mod.Contains(tea.ModShift) {
					return m.handleKey(tea.KeyPressMsg{Code: tea.KeyRight})
				}
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyDown})
			}
		}
	case ScreenInspect, ScreenHelp:
		if wheel {
			switch mouse.Button {
			case tea.MouseWheelUp:
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyUp})
			case tea.MouseWheelDown:
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyDown})
			}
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
