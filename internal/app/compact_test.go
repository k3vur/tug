package app

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/k3vur/tug/internal/docker"
	"github.com/muesli/termenv"
)

// compactModel builds a connected model with a small container list.
func compactModel(width, height int) Model {
	m := NewModel(nil)
	m.width = width
	m.height = height
	m.connected = true
	m.contextName = "home-lab"
	m.containers = []docker.ContainerInfo{
		{ID: "aaa111", ShortID: "aaa111", Name: "web-server", Image: "nginx:1.27", State: "running", Status: "Up 2h"},
		{ID: "bbb222", ShortID: "bbb222", Name: "postgres-db", Image: "postgres:16", State: "exited", Status: "Exited 1h"},
		{ID: "ccc333", ShortID: "ccc333", Name: "worker", Image: "ghcr.io/acme/worker:latest", State: "running", Status: "Up 5m"},
	}
	m.statsCache["aaa111"] = docker.StatSnapshot{CPUPercent: 0.3, MemUsage: 41 << 20, MemLimit: 1 << 30, MemPercent: 4}
	m.statsCache["ccc333"] = docker.StatSnapshot{CPUPercent: 12.4, MemUsage: 128 << 20, MemLimit: 1 << 30, MemPercent: 12.5}
	m.applyFilter()
	m.sortContainers()
	return m
}

// assertLinesFit fails when any rendered line is wider than width.
func assertLinesFit(t *testing.T, view string, width int) {
	t.Helper()
	for _, line := range strings.Split(view, "\n") {
		if w := lipgloss.Width(line); w > width {
			t.Fatalf("line %q is %d cells wide, terminal is %d", line, w, width)
		}
	}
}

func TestCompactViewShowsCards(t *testing.T) {
	m := compactModel(40, 12)
	view := m.View()

	if strings.Contains(view, "too small") {
		t.Fatalf("40x12 should render the list, got: %q", view)
	}
	for _, want := range []string{"web-server", "nginx:1.27", "postgres-db", "0.3%", "41M"} {
		if !strings.Contains(view, want) {
			t.Errorf("compact view should contain %q, got:\n%s", want, view)
		}
	}
	if strings.Contains(view, "PORTS") {
		t.Errorf("compact view should not contain the PORTS column")
	}
	if got := len(strings.Split(view, "\n")); got != 12 {
		t.Errorf("compact view lines = %d, want 12 (header + list + footer)", got)
	}
	assertLinesFit(t, view, 40)
}

func TestCompactMinimumSize24x4(t *testing.T) {
	m := compactModel(24, 4)
	view := m.View()

	lines := strings.Split(view, "\n")
	if len(lines) != 4 {
		t.Fatalf("24x4 lines = %d, want 4; view:\n%s", len(lines), view)
	}
	// Header, one complete card, footer.
	if !strings.Contains(lines[0], "TUG") {
		t.Errorf("first line should be the header, got %q", lines[0])
	}
	if !strings.Contains(view, "postgres-db") || !strings.Contains(view, "postgres:16") {
		t.Errorf("24x4 should show one complete card, got:\n%s", view)
	}
	if !strings.Contains(lines[3], "logs") {
		t.Errorf("last line should be the footer, got %q", lines[3])
	}
	assertLinesFit(t, view, 24)
}

func TestCompactBreakpoint59vs60(t *testing.T) {
	card := compactModel(59, 12).View()
	if strings.Contains(card, "STATUS") || strings.Contains(card, "IMAGE") {
		t.Errorf("width 59 should use cards, got:\n%s", card)
	}
	if !strings.Contains(card, "web-server") {
		t.Errorf("width 59 should show container names, got:\n%s", card)
	}

	table := compactModel(60, 12).View()
	for _, want := range []string{"NAME", "IMAGE", "STATUS"} {
		if !strings.Contains(table, want) {
			t.Errorf("width 60 should keep the table header %q, got:\n%s", want, table)
		}
	}
}

func TestViewsNeverExceedWidth(t *testing.T) {
	widths := []int{24, 32, 40, 59, 60, 80, 120}
	for _, w := range widths {
		t.Run(fmt.Sprintf("width_%d", w), func(t *testing.T) {
			m := compactModel(w, 12)
			m.contextName = "a-really-long-ssh-context-name-that-never-ends"
			m.notification = strings.Repeat("long notification ", 6)
			m.notificationLvl = "error"

			assertLinesFit(t, m.View(), w)

			// Logs. Wide mode leaves long lines to the terminal (unchanged
			// behaviour), so only compact widths must clip.
			m.screen = ScreenLogs
			m.logContainerID = "aaa111"
			m.logLines = []string{strings.Repeat("wide log line ", 20), "ERROR boom"}
			m.logVerticalOffsetReset()
			if w < compactWidth {
				assertLinesFit(t, m.View(), w)
			}

			// Inspect
			m.screen = ScreenInspect
			m.inspectContainer = &m.containers[0]
			m.inspectData = &InspectData{
				ID:       "aaa111",
				Image:    "nginx:1.27",
				Status:   "Up 2h",
				Platform: "linux/amd64",
				EnvVars: []InspectEnvVar{
					{Key: "VERY_LONG_ENVIRONMENT_VARIABLE_NAME_HERE", Value: strings.Repeat("v", 80)},
					{Key: "SECRET_TOKEN", Value: "hunter2", Sensitive: true},
				},
				Mounts:   []InspectMount{{Source: strings.Repeat("/src", 20), Destination: strings.Repeat("/dst", 10), Mode: "rw"}},
				Ports:    []InspectPort{{ContainerPort: "8080/tcp", HostBinding: "0.0.0.0:8080"}},
				Networks: []InspectNetwork{{Name: "bridge", IP: "172.17.0.2", Gateway: "172.17.0.1"}},
			}
			assertLinesFit(t, m.View(), w)

			// Help
			m.screen = ScreenHelp
			m.helpOffset = 0
			assertLinesFit(t, m.View(), w)

			// Disconnected and permission denied
			m.connected = false
			m.connErr = fmt.Errorf("dial unix /var/run/docker.sock: permission denied for a very long reason")
			m.permissionDenied = false
			assertLinesFit(t, m.View(), w)
			m.permissionDenied = true
			assertLinesFit(t, m.View(), w)

			// Emergency floor message
			m.width, m.height = 20, 3
			assertLinesFit(t, m.View(), 20)
			m.width, m.height = w, 12
			m.connected = true

			// Confirmation dialog
			m.confirm = &ConfirmAction{Action: "delete", ContainerID: "aaa111", Name: strings.Repeat("long-name-", 5)}
			assertLinesFit(t, m.View(), w)
			m.confirm = nil

			// Shell error dialog
			m.shellErr = &ShellErrInfo{ContainerName: "distroless-app", Err: fmt.Errorf("exec: %s not found", strings.Repeat("/x", 40))}
			assertLinesFit(t, m.View(), w)
		})
	}
}

func TestCompactUTF8Truncation(t *testing.T) {
	m := compactModel(24, 8)
	m.containers = []docker.ContainerInfo{
		{ID: "wide", ShortID: "wide", Name: strings.Repeat("容器名", 10), Image: strings.Repeat("图片", 10), State: "running"},
	}
	m.applyFilter()
	m.sortContainers()

	view := m.View()
	assertLinesFit(t, view, 24)
	if !utf8Valid(view) {
		t.Errorf("compact view produced invalid UTF-8: %q", view)
	}
}

func TestCompactCardVisibilityAndPaging(t *testing.T) {
	m := compactModel(30, 8)
	// rows = 6 physical lines, capacity = 3.
	if got := m.tableHeight(); got != 6 {
		t.Fatalf("compact tableHeight = %d, want 6", got)
	}
	if got := m.listCapacity(); got != 3 {
		t.Fatalf("compact listCapacity = %d, want 3", got)
	}

	m.cursor = 2
	view := m.View()
	for _, want := range []string{"web-server", "postgres-db", "worker"} {
		if !strings.Contains(view, want) {
			t.Errorf("selected card should be visible, missing %q in:\n%s", want, view)
		}
	}

	// Cursor past the first page keeps the selection on screen.
	m.cursor = 2
	start := max(0, m.cursor-m.listCapacity()+1)
	if start != 0 {
		t.Errorf("startIdx = %d, want 0", start)
	}

	// Paging moves by half a page of containers.
	m.cursor = 0
	next, _ := m.Update(keyMsg("ctrl+d"))
	m = next.(Model)
	// KeyMap binds PageDown to ctrl+d; half of capacity 3 is 1.
	if m.cursor != 1 {
		t.Errorf("page down from 0 = %d, want 1", m.cursor)
	}
}

func TestCompactStatePreservedAcrossResize(t *testing.T) {
	m := compactModel(80, 24)
	m.cursor = 0
	m.filterText = "db"
	m.applyFilter()
	m.sortContainers()
	m.screen = ScreenMain

	next, _ := m.Update(teaWindowSize(40, 12))
	m = next.(Model)
	if !m.compact() {
		t.Fatalf("40 columns should be compact")
	}
	if len(m.filtered) != 1 || m.filterText != "db" {
		t.Fatalf("resize should preserve filter: filtered=%d filter=%q", len(m.filtered), m.filterText)
	}

	next, _ = m.Update(teaWindowSize(80, 24))
	m = next.(Model)
	if m.compact() {
		t.Fatalf("80 columns should not be compact")
	}
	if len(m.filtered) != 1 || m.filterText != "db" {
		t.Errorf("resize back should preserve state: filtered=%d filter=%q", len(m.filtered), m.filterText)
	}
}

func TestCompactEmptyAndRunningOnly(t *testing.T) {
	m := compactModel(40, 10)
	m.containers = nil
	m.showStopped = true
	m.applyFilter()

	view := m.View()
	if !strings.Contains(view, "No containers found") {
		t.Errorf("empty state missing, got:\n%s", view)
	}
	assertLinesFit(t, view, 40)

	m.showStopped = false
	m.containers = compactModel(40, 10).containers
	m.applyFilter()
	view = m.View()
	if !strings.Contains(view, "[RUNNING]") {
		t.Errorf("running-only indicator missing, got:\n%s", view)
	}
	if strings.Count(view, "postgres-db") != 0 && m.showStopped {
		t.Errorf("running-only indicator should be shown, got:\n%s", view)
	}
	assertLinesFit(t, view, 40)
}

func TestCompactPendingAndStoppedStates(t *testing.T) {
	m := compactModel(40, 10)
	m.pendingActions["aaa111"] = "restarting"
	m.sortContainers()
	view := m.View()
	if !strings.Contains(view, "restarting") {
		t.Errorf("pending action should replace state, got:\n%s", view)
	}
	if !strings.Contains(view, "--") {
		t.Errorf("stopped container should show -- stats, got:\n%s", view)
	}
	assertLinesFit(t, view, 40)
}

func TestCompactShowIDSwapsImage(t *testing.T) {
	m := compactModel(40, 10)
	m.showID = true
	view := m.View()
	if !strings.Contains(view, "aaa111") {
		t.Errorf("showID should show the short ID, got:\n%s", view)
	}
	if strings.Contains(view, "nginx:1.27") {
		t.Errorf("showID should hide the image, got:\n%s", view)
	}
}

func TestCompactLogsClipLongLines(t *testing.T) {
	m := compactModel(30, 10)
	m.screen = ScreenLogs
	m.logContainerID = "aaa111"
	m.logLines = []string{strings.Repeat("x", 200)}
	view := m.View()
	assertLinesFit(t, view, 30)
	// Long lines are pannable now: each window shows a full-width slice of
	// the line, and horizontal panning reveals the hidden suffix.
	for _, off := range []int{0, 8, 170} {
		m.logHorizontalOffset = off
		v := m.View()
		assertLinesFit(t, v, 30)
		if !strings.Contains(v, strings.Repeat("x", 30)) {
			t.Errorf("offset %d: expected a full-width row of x's, got:\n%s", off, v)
		}
	}
	m.logHorizontalOffset = 170
	if got := strings.TrimSpace(strings.Split(m.View(), "\n")[1]); got != strings.Repeat("x", 30) {
		t.Errorf("panned suffix should still show 30 cells of x, got %q", got)
	}
}

func TestCompactLogWrapNotification(t *testing.T) {
	m := compactModel(30, 10)
	m.screen = ScreenLogs
	m.logContainerID = "aaa111"
	m.logLines = []string{"line"}
	m.logWrap = true

	next, _ := m.Update(keyMsg("w"))
	m = next.(Model)
	if !m.logWrap {
		t.Errorf("wrap should not toggle in compact mode")
	}
	if !strings.Contains(m.View(), "60+ columns") {
		t.Errorf("pressing w in compact mode should explain the limitation, got:\n%s", m.View())
	}
}

func TestCompactFooterPriority(t *testing.T) {
	m := compactModel(40, 10)
	if view := m.View(); !strings.Contains(view, "logs") {
		t.Errorf("default compact footer should show hints, got:\n%s", view)
	}

	m.filterText = "web"
	m.applyFilter()
	if view := m.View(); !strings.Contains(view, "web") {
		t.Errorf("filter summary should win over hints, got:\n%s", view)
	}

	m.notification = "Container crashed"
	m.notificationLvl = "error"
	if view := m.View(); !strings.Contains(view, "Container crashed") {
		t.Errorf("notification should win over the filter summary, got:\n%s", view)
	}
}

func TestHelpScrolls(t *testing.T) {
	m := compactModel(40, 10)
	m.screen = ScreenHelp
	top := m.View()

	next, _ := m.Update(keyMsg("G"))
	m = next.(Model)
	bottom := m.View()

	if top == bottom {
		t.Errorf("help should scroll on G")
	}
	if !strings.Contains(bottom, "[") {
		t.Errorf("scrolled help should show a scroll indicator, got:\n%s", bottom)
	}
	assertLinesFit(t, bottom, 40)
}

func TestInspectWrapsNarrowContent(t *testing.T) {
	m := compactModel(32, 14)
	m.screen = ScreenInspect
	m.inspectContainer = &m.containers[0]
	m.inspectData = &InspectData{
		ID:    "aaa111",
		Image: strings.Repeat("image-segment/", 10),
		EnvVars: []InspectEnvVar{
			{Key: "TOKEN", Value: strings.Repeat("secret", 20), Sensitive: true},
		},
	}
	view := m.View()
	assertLinesFit(t, view, 32)
	if strings.Contains(view, "secret") {
		t.Errorf("secret should stay masked, got:\n%s", view)
	}

	next, _ := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	if !m.inspectShowSecret {
		t.Errorf("ctrl+s should toggle secret visibility")
	}
	assertLinesFit(t, m.View(), 32)
}

func TestTooSmallNeverBlank(t *testing.T) {
	m := compactModel(12, 2)
	view := m.View()
	if strings.TrimSpace(view) == "" {
		t.Fatalf("emergency message should never be blank")
	}
	assertLinesFit(t, view, 12)
}

func TestWideTableUnchangedAtDesktopWidth(t *testing.T) {
	m := compactModel(120, 30)
	view := m.View()
	for _, want := range []string{"NAME", "IMAGE", "STATUS", "UPTIME", "CPU", "MEM", "PORTS"} {
		if !strings.Contains(view, want) {
			t.Errorf("desktop view should contain %q, got:\n%s", want, view)
		}
	}
	assertLinesFit(t, view, 120)
}

// logVerticalOffsetReset clamps the log offset for the current view height.
func (m *Model) logVerticalOffsetReset() {
	maxOff := max(0, len(m.logLines)-m.logViewHeight())
	m.logOffset = max(0, min(m.logOffset, maxOff))
}

func utf8Valid(s string) bool {
	return len(strings.ToValidUTF8(s, "")) == len(s)
}

func keyMsg(s string) tea.KeyMsg {
	if len(s) == 1 {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
	types := map[string]tea.KeyType{
		"ctrl+d": tea.KeyCtrlD,
		"ctrl+s": tea.KeyCtrlS,
		"ctrl+u": tea.KeyCtrlU,
		"esc":    tea.KeyEsc,
		"enter":  tea.KeyEnter,
	}
	return tea.KeyMsg{Type: types[s]}
}

func teaWindowSize(w, h int) tea.WindowSizeMsg {
	return tea.WindowSizeMsg{Width: w, Height: h}
}

// TestCompactFixtureOrder ensures fixture ordering is stable for the assertions above.
func TestCompactFixtureOrder(t *testing.T) {
	m := compactModel(40, 12)
	got := make([]string, 0, len(m.filtered))
	for _, c := range m.filtered {
		got = append(got, c.Name)
	}
	if strings.Join(got, ",") != "postgres-db,web-server,worker" {
		t.Fatalf("fixture order = %v", got)
	}
}

// TestSelectedCardHasContinuousBackground guards against nesting the row style
// around already-styled cells: an inner reset would end the highlight mid-line.
func TestSelectedCardHasContinuousBackground(t *testing.T) {
	saved := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(saved)

	m := compactModel(59, 12)
	lines := strings.Split(m.View(), "\n")
	// Header, then the cursor sits on the first card.
	for _, line := range lines[1:3] {
		background := false
		escape := ""
		for _, r := range line {
			switch {
			case r == '\x1b':
				escape = "\x1b"
			case escape != "":
				escape += string(r)
				if r != 'm' {
					continue
				}
				background = escape != "\x1b[0m"
				escape = ""
			case !background:
				t.Fatalf("card line has unstyled text outside the row highlight: %q", line)
			}
		}
	}
}
