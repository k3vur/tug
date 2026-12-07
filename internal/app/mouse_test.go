package app

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k3vur/tug/internal/docker"
)

func mousePress(x, y int, button tea.MouseButton) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: button}
}

func applyMouse(t *testing.T, m Model, msg tea.MouseMsg) (Model, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(msg)
	got, ok := updated.(Model)
	if !ok {
		t.Fatalf("Update returned %T, want app.Model", updated)
	}
	return got, cmd
}

// manyModel builds a connected wide model with n running containers named
// c00..cNN so sorting by name keeps the generated order.
func manyModel(width, height, n int) Model {
	m := NewModel(nil)
	m.width = width
	m.height = height
	m.connected = true
	m.contextName = "home-lab"
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("id%02d", i)
		m.containers = append(m.containers, docker.ContainerInfo{
			ID: id, ShortID: id, Name: fmt.Sprintf("c%02d", i),
			Image: "img:latest", State: "running",
		})
	}
	m.applyFilter()
	m.sortContainers()
	return m
}

func assertInspect(t *testing.T, m Model, wantID string, wantCursor int) {
	t.Helper()
	if m.cursor != wantCursor {
		t.Errorf("cursor = %d, want %d", m.cursor, wantCursor)
	}
	if m.screen != ScreenInspect {
		t.Fatalf("screen = %v, want ScreenInspect", m.screen)
	}
	if m.inspectContainer == nil {
		t.Fatalf("inspectContainer is nil")
	}
	if m.inspectContainer.ID != wantID {
		t.Errorf("inspected %q, want %q", m.inspectContainer.ID, wantID)
	}
	if m.inspectOffset != 0 || m.inspectData != nil || m.inspectShowSecret {
		t.Errorf("inspect state not reset: offset=%d data=%v secret=%v",
			m.inspectOffset, m.inspectData, m.inspectShowSecret)
	}
}

func assertNoActivation(t *testing.T, before, after Model, cmd tea.Cmd) {
	t.Helper()
	if cmd != nil {
		t.Errorf("no-op click returned a command")
	}
	if after.screen != before.screen {
		t.Errorf("screen changed from %v to %v", before.screen, after.screen)
	}
	if after.cursor != before.cursor {
		t.Errorf("cursor changed from %d to %d", before.cursor, after.cursor)
	}
	if after.inspectContainer != nil {
		t.Errorf("inspectContainer set to %v", after.inspectContainer)
	}
}

func TestMouseWideActivation(t *testing.T) {
	// width 100, height 12: rows start at y=3, tableHeight = 8.
	m := compactModel(100, 12)
	// sorted by name: postgres-db, web-server, worker
	got, cmd := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonLeft))

	assertInspect(t, got, "ccc333", 2)
	if cmd == nil {
		t.Fatalf("inspect fetch command is nil")
	}
}

func TestMouseWideActivationFirstRow(t *testing.T) {
	m := compactModel(100, 12)
	m.cursor = 2
	got, cmd := applyMouse(t, m, mousePress(2, 3, tea.MouseButtonLeft))

	assertInspect(t, got, "bbb222", 0)
	if cmd == nil {
		t.Fatalf("inspect fetch command is nil")
	}
}

func TestMouseCompactActivation(t *testing.T) {
	// width 40, height 12: one header line, cards at y=1-2, 3-4, 5-6.
	for _, y := range []int{3, 4} {
		t.Run(fmt.Sprintf("y=%d", y), func(t *testing.T) {
			m := compactModel(40, 12)
			got, cmd := applyMouse(t, m, mousePress(2, y, tea.MouseButtonLeft))

			// sorted by name: postgres-db, web-server, worker
			assertInspect(t, got, "aaa111", 1)
			if cmd == nil {
				t.Fatalf("inspect fetch command is nil")
			}
		})
	}
}

func TestMouseWideScrolledList(t *testing.T) {
	m := manyModel(100, 12, 12)
	m.cursor = 9
	start := m.listStartIndex()
	if start != 2 {
		t.Fatalf("listStartIndex = %d, want 2", start)
	}

	got, cmd := applyMouse(t, m, mousePress(2, 3, tea.MouseButtonLeft))
	assertInspect(t, got, "id02", start)
	if cmd == nil {
		t.Fatalf("inspect fetch command is nil")
	}
}

func TestMouseCompactScrolledList(t *testing.T) {
	m := manyModel(40, 12, 8)
	m.cursor = 6
	start := m.listStartIndex()
	if start != 2 {
		t.Fatalf("listStartIndex = %d, want 2", start)
	}

	for y, want := range map[int]int{1: 2, 2: 2, 9: 6, 10: 6} {
		got, cmd := applyMouse(t, m, mousePress(2, y, tea.MouseButtonLeft))
		assertInspect(t, got, fmt.Sprintf("id%02d", want), want)
		if cmd == nil {
			t.Fatalf("y=%d: inspect fetch command is nil", y)
		}
	}
}

func TestMouseUsesFilteredOrder(t *testing.T) {
	m := compactModel(100, 12)
	// Highest CPU first: worker, web-server, postgres-db
	m.toggleSort(SortCPU)
	m.toggleSort(SortCPU) // toggle again to descend
	if m.sortAsc || m.filtered[0].ID != "ccc333" {
		t.Fatalf("fixture order = %q, want descending with ccc333 first", m.filtered[0].ID)
	}

	got, cmd := applyMouse(t, m, mousePress(2, 4, tea.MouseButtonLeft))
	assertInspect(t, got, "aaa111", 1)
	if cmd == nil {
		t.Fatalf("inspect fetch command is nil")
	}
}

func TestMouseFilteredList(t *testing.T) {
	m := compactModel(100, 12)
	m.filterText = "work"
	m.applyFilter()
	m.sortContainers()
	if len(m.filtered) != 1 || m.filtered[0].ID != "ccc333" {
		t.Fatalf("filtered = %v, want only ccc333", m.filtered)
	}

	got, cmd := applyMouse(t, m, mousePress(2, 3, tea.MouseButtonLeft))
	assertInspect(t, got, "ccc333", 0)
	if cmd == nil {
		t.Fatalf("inspect fetch command is nil")
	}
}

func TestMouseStatusSeparator(t *testing.T) {
	m := compactModel(100, 12)
	m.sortField = SortStatus
	m.sortAsc = false
	m.sortContainers()
	// running first (web-server, worker), then exited (postgres-db)
	want := []string{"aaa111", "ccc333", "bbb222"}
	for i, id := range want {
		if m.filtered[i].ID != id {
			t.Fatalf("filtered[%d] = %q, want %q", i, m.filtered[i].ID, id)
		}
	}

	// Rows: y=3 web-server, y=4 worker, y=5 separator, y=6 postgres-db.
	before := m
	got, cmd := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonLeft))
	assertNoActivation(t, before, got, cmd)

	got, cmd = applyMouse(t, m, mousePress(2, 6, tea.MouseButtonLeft))
	assertInspect(t, got, "bbb222", 2)
	if cmd == nil {
		t.Fatalf("inspect fetch command is nil")
	}
}

func TestMouseNoOpRegionsWide(t *testing.T) {
	tests := []struct {
		name string
		x, y int
	}{
		{"header", 2, 0},
		{"title bar", 2, 1},
		{"column header", 2, 2},
		{"footer", 2, 11},
		{"blank padding", 2, 6},
		{"negative x", -1, 3},
		{"negative y", 2, -1},
		{"x at width", 100, 3},
		{"y at height", 2, 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := compactModel(100, 12)
			before := m
			got, cmd := applyMouse(t, m, mousePress(tt.x, tt.y, tea.MouseButtonLeft))
			assertNoActivation(t, before, got, cmd)
		})
	}
}

func TestMouseNoOpRegionsCompact(t *testing.T) {
	tests := []struct {
		name string
		x, y int
	}{
		{"header", 2, 0},
		{"footer", 2, 11},
		{"blank padding", 2, 7},
		{"x at width", 40, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := compactModel(40, 12)
			before := m
			got, cmd := applyMouse(t, m, mousePress(tt.x, tt.y, tea.MouseButtonLeft))
			assertNoActivation(t, before, got, cmd)
		})
	}
}

func TestMouseNoOpEmptyList(t *testing.T) {
	for _, width := range []int{40, 100} {
		t.Run(fmt.Sprintf("width=%d", width), func(t *testing.T) {
			m := compactModel(width, 12)
			m.containers = nil
			m.filtered = nil
			m.cursor = 0
			before := m
			got, cmd := applyMouse(t, m, mousePress(2, 3, tea.MouseButtonLeft))
			assertNoActivation(t, before, got, cmd)
		})
	}
}

func TestMouseOtherEventsIgnored(t *testing.T) {
	tests := []struct {
		name string
		msg  tea.MouseMsg
	}{
		{"release", tea.MouseMsg{X: 2, Y: 5, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft}},
		{"motion", tea.MouseMsg{X: 2, Y: 5, Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft}},
		{"right press", mousePress(2, 5, tea.MouseButtonRight)},
		{"middle press", mousePress(2, 5, tea.MouseButtonMiddle)},
		{"wheel left", mousePress(2, 5, tea.MouseButtonWheelLeft)},
		{"wheel right", mousePress(2, 5, tea.MouseButtonWheelRight)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := compactModel(100, 12)
			before := m
			got, cmd := applyMouse(t, m, tt.msg)
			assertNoActivation(t, before, got, cmd)
		})
	}
}

func TestMouseHorizontalWheelOutsideLogsInert(t *testing.T) {
	screens := []struct {
		name   string
		screen Screen
	}{
		{"main", ScreenMain},
		{"inspect", ScreenInspect},
		{"help", ScreenHelp},
	}
	for _, tt := range screens {
		t.Run(tt.name, func(t *testing.T) {
			m := compactModel(100, 12)
			m.screen = tt.screen
			before := m
			for _, button := range []tea.MouseButton{tea.MouseButtonWheelLeft, tea.MouseButtonWheelRight} {
				got, cmd := applyMouse(t, m, mousePress(2, 5, button))
				if cmd != nil || got.screen != before.screen || got.cursor != before.cursor {
					t.Errorf("horizontal wheel on %s screen was not inert", tt.name)
				}
			}
		})
	}
}

func TestMouseLogHorizontalWheel(t *testing.T) {
	tests := []struct {
		name   string
		button tea.MouseButton
		shift  bool
		want   tea.KeyType
	}{
		{"wheel left", tea.MouseButtonWheelLeft, false, tea.KeyLeft},
		{"wheel right", tea.MouseButtonWheelRight, false, tea.KeyRight},
		{"shift wheel up", tea.MouseButtonWheelUp, true, tea.KeyLeft},
		{"shift wheel down", tea.MouseButtonWheelDown, true, tea.KeyRight},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := logPanModel(60)
			event := tea.MouseMsg{
				X: 2, Y: 5,
				Action: tea.MouseActionPress,
				Button: tt.button,
				Shift:  tt.shift,
			}
			got, _ := applyMouse(t, m, event)
			wantModel, _ := m.handleKey(tea.KeyMsg{Type: tt.want})
			wantM := wantModel.(Model)
			if got.logHorizontalOffset != wantM.logHorizontalOffset {
				t.Errorf("wheel offset = %d, key offset = %d",
					got.logHorizontalOffset, wantM.logHorizontalOffset)
			}
		})
	}

	t.Run("unshifted vertical stays vertical", func(t *testing.T) {
		m := logPanModel(60)
		before := m
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		if got.logHorizontalOffset != before.logHorizontalOffset {
			t.Errorf("unshifted wheel down changed horizontal offset")
		}
		if got.logFollow != false {
			t.Errorf("wheel down should disable follow")
		}
	})

	t.Run("no event changes both axes", func(t *testing.T) {
		for _, event := range []tea.MouseMsg{
			mousePress(2, 5, tea.MouseButtonWheelLeft),
			mousePress(2, 5, tea.MouseButtonWheelRight),
			{X: 2, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp, Shift: true},
			{X: 2, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, Shift: true},
		} {
			m := logPanModel(60)
			got, _ := applyMouse(t, m, event)
			if got.logOffset != m.logOffset || got.logFollow != m.logFollow {
				t.Errorf("event %s changed vertical state: offset %d->%d follow %v->%v",
					event, m.logOffset, got.logOffset, m.logFollow, got.logFollow)
			}
		}
	})
}

func TestMouseWheelNavigation(t *testing.T) {
	t.Run("wide middle", func(t *testing.T) {
		m := compactModel(100, 12)
		m.cursor = 1
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		if got.cursor != 2 || got.screen != ScreenMain {
			t.Fatalf("wheel down: cursor=%d screen=%v, want 2/Main", got.cursor, got.screen)
		}
		got, _ = applyMouse(t, got, mousePress(2, 5, tea.MouseButtonWheelUp))
		if got.cursor != 1 {
			t.Fatalf("wheel up: cursor=%d, want 1", got.cursor)
		}
	})

	t.Run("wide clamps", func(t *testing.T) {
		m := compactModel(100, 12)
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelUp))
		if got.cursor != 0 {
			t.Fatalf("wheel up at top: cursor=%d, want 0", got.cursor)
		}
		got, _ = applyMouse(t, got, mousePress(2, 5, tea.MouseButtonWheelDown))
		got, _ = applyMouse(t, got, mousePress(2, 5, tea.MouseButtonWheelDown))
		got, _ = applyMouse(t, got, mousePress(2, 5, tea.MouseButtonWheelDown))
		if got.cursor != 2 {
			t.Fatalf("wheel down at bottom: cursor=%d, want 2", got.cursor)
		}
	})

	t.Run("compact per card", func(t *testing.T) {
		m := compactModel(40, 12)
		got, _ := applyMouse(t, m, mousePress(2, 3, tea.MouseButtonWheelDown))
		if got.cursor != 1 || got.screen != ScreenMain {
			t.Fatalf("compact wheel: cursor=%d screen=%v, want 1/Main", got.cursor, got.screen)
		}
		got, _ = applyMouse(t, got, mousePress(2, 3, tea.MouseButtonWheelDown))
		got, _ = applyMouse(t, got, mousePress(2, 3, tea.MouseButtonWheelDown))
		if got.cursor != 2 {
			t.Fatalf("compact wheel clamp: cursor=%d, want 2", got.cursor)
		}
	})

	t.Run("many containers scroll", func(t *testing.T) {
		m := manyModel(100, 12, 12)
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		want, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
		if got.cursor != want.(Model).cursor {
			t.Fatalf("wheel cursor=%d, keyboard cursor=%d", got.cursor, want.(Model).cursor)
		}
	})
}

func TestMouseIgnoredWhenFocusOwned(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*Model)
	}{
		{"filtering", func(m *Model) { m.filtering = true }},
		{"command mode", func(m *Model) { m.commandMode = true }},
		{"confirm dialog", func(m *Model) { m.confirm = &ConfirmAction{Action: "stop", ContainerID: "aaa111"} }},
		{"shell error", func(m *Model) { m.shellErr = &ShellErrInfo{ContainerName: "web-server"} }},
		{"log search", func(m *Model) { m.logSearching = true }},
		{"disconnected", func(m *Model) { m.connected = false }},
		{"inspect screen", func(m *Model) { m.screen = ScreenInspect }},
		{"help screen", func(m *Model) { m.screen = ScreenHelp }},
		{"too small", func(m *Model) { m.width = 20 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := compactModel(100, 12)
			tt.setup(&m)
			before := m
			got, cmd := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonLeft))
			assertNoActivation(t, before, got, cmd)
			got, cmd = applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
			assertNoActivation(t, before, got, cmd)
		})
	}
}

func TestMouseNonMainScreensLeftClickInert(t *testing.T) {
	screens := []struct {
		name   string
		screen Screen
		state  func(*Model)
	}{
		{"logs", ScreenLogs, func(m *Model) { m.logLines = []string{"one", "two"} }},
		{"inspect", ScreenInspect, func(m *Model) { m.inspectContainer = &m.containers[0] }},
		{"help", ScreenHelp, nil},
	}
	for _, tt := range screens {
		t.Run(tt.name, func(t *testing.T) {
			m := compactModel(100, 12)
			m.screen = tt.screen
			if tt.state != nil {
				tt.state(&m)
			}
			before := m
			got, cmd := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonLeft))
			if cmd != nil || got.screen != before.screen || got.cursor != before.cursor {
				t.Errorf("left click on %s screen was not inert", tt.name)
			}
		})
	}
}

func logScreenModel() Model {
	m := compactModel(100, 12)
	m.screen = ScreenLogs
	for i := 0; i < 20; i++ {
		m.logLines = append(m.logLines, fmt.Sprintf("line %02d", i))
	}
	m.logFollow = true
	m.logOffset = 20 - m.logViewHeight()
	return m
}

func TestMouseLogWheel(t *testing.T) {
	t.Run("follow to manual", func(t *testing.T) {
		m := logScreenModel()
		if !m.logFollow {
			t.Fatalf("fixture must start in follow mode")
		}
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelUp))
		want, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyUp})
		wm := want.(Model)
		if got.logOffset != wm.logOffset {
			t.Errorf("wheel logOffset = %d, key = %d", got.logOffset, wm.logOffset)
		}
		if got.logFollow != false {
			t.Errorf("wheel did not disable follow mode")
		}
	})

	t.Run("top clamp", func(t *testing.T) {
		m := logScreenModel()
		m.logFollow = false
		m.logOffset = 0
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelUp))
		if got.logOffset != 0 {
			t.Errorf("wheel up at top: logOffset = %d, want 0", got.logOffset)
		}
	})

	t.Run("bottom clamp", func(t *testing.T) {
		m := logScreenModel()
		m.logFollow = false
		maxOff := len(m.logLines) - m.logViewHeight()
		m.logOffset = maxOff
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		if got.logOffset != maxOff {
			t.Errorf("wheel down at bottom: logOffset = %d, want %d", got.logOffset, maxOff)
		}
	})

	t.Run("down from follow", func(t *testing.T) {
		m := logScreenModel()
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		if got.logOffset != m.logOffset || got.logFollow != false {
			t.Errorf("wheel down changed state: offset %d->%d follow %v->%v",
				m.logOffset, got.logOffset, m.logFollow, got.logFollow)
		}
	})
}

func inspectScreenModel() Model {
	m := compactModel(100, 12)
	m.screen = ScreenInspect
	m.inspectContainer = &m.filtered[0]
	return m
}

func TestMouseInspectWheel(t *testing.T) {
	t.Run("down", func(t *testing.T) {
		m := inspectScreenModel()
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		if got.inspectOffset != 1 {
			t.Errorf("wheel down: inspectOffset = %d, want 1", got.inspectOffset)
		}
		if got.screen != ScreenInspect {
			t.Errorf("screen changed to %v", got.screen)
		}
	})

	t.Run("top clamp", func(t *testing.T) {
		m := inspectScreenModel()
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelUp))
		if got.inspectOffset != 0 {
			t.Errorf("wheel up at top: inspectOffset = %d, want 0", got.inspectOffset)
		}
	})

	t.Run("matches key at cap", func(t *testing.T) {
		m := inspectScreenModel()
		m.inspectOffset = maxInspectOffset
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		want, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
		if got.inspectOffset != want.(Model).inspectOffset {
			t.Errorf("wheel inspectOffset = %d, key = %d", got.inspectOffset, want.(Model).inspectOffset)
		}
	})
}

func TestMouseHelpWheel(t *testing.T) {
	t.Run("down", func(t *testing.T) {
		m := compactModel(100, 12)
		m.screen = ScreenHelp
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		if got.helpOffset != 1 {
			t.Errorf("wheel down: helpOffset = %d, want 1", got.helpOffset)
		}
		if got.screen != ScreenHelp {
			t.Errorf("screen changed to %v", got.screen)
		}
	})

	t.Run("top clamp", func(t *testing.T) {
		m := compactModel(100, 12)
		m.screen = ScreenHelp
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelUp))
		if got.helpOffset != 0 {
			t.Errorf("wheel up at top: helpOffset = %d, want 0", got.helpOffset)
		}
	})

	t.Run("matches key", func(t *testing.T) {
		m := compactModel(100, 12)
		m.screen = ScreenHelp
		m.helpOffset = 3
		got, _ := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelDown))
		want, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
		if got.helpOffset != want.(Model).helpOffset {
			t.Errorf("wheel helpOffset = %d, key = %d", got.helpOffset, want.(Model).helpOffset)
		}
	})
}

func TestMouseLogSearchBlocksWheel(t *testing.T) {
	m := logScreenModel()
	m.logSearching = true
	before := m
	got, cmd := applyMouse(t, m, mousePress(2, 5, tea.MouseButtonWheelUp))
	if cmd != nil || got.logOffset != before.logOffset || got.logFollow != before.logFollow {
		t.Errorf("log search input did not swallow wheel event")
	}
}
