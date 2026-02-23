package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/k3vur/tug/internal/docker"
	"github.com/k3vur/tug/internal/ui"
)

// Screen represents the active view.
type Screen int

const (
	ScreenMain Screen = iota
	ScreenLogs
	ScreenInspect
	ScreenHelp
)

// SortField represents the column to sort by.
type SortField int

const (
	SortName SortField = iota
	SortImage
	SortStatus
	SortCPU
	SortMem
	SortUptime
)

// ConfirmAction represents a pending destructive action.
type ConfirmAction struct {
	Action      string // "stop" or "delete"
	ContainerID string
	Name        string
}

// Model is the root application state.
type Model struct {
	client      *docker.Client
	connected   bool
	connErr     error
	contextName string

	// Container data
	containers  []docker.ContainerInfo
	filtered    []docker.ContainerInfo // containers after filtering
	statsCache  map[string]docker.StatSnapshot
	cursor      int
	showStopped bool
	showID      bool

	// Sorting
	sortField SortField
	sortAsc   bool

	// Filter
	filterInput textinput.Model
	filtering   bool
	filterText  string

	// Screen state
	screen     Screen
	prevScreen Screen

	// Log viewer state
	logLines       []string
	logContainerID string
	logFollow      bool
	logWrap        bool
	logOffset      int
	logCancel      context.CancelFunc
	logCtxVal      context.Context     // context for current log stream
	logCh          chan docker.LogLine // persistent log channel

	// Inspect state
	inspectContainer *docker.ContainerInfo
	inspectOffset    int

	// Confirm dialog
	confirm *ConfirmAction

	// Notification
	notification    string
	notificationLvl string

	// Dimensions
	width  int
	height int

	// Key bindings
	keys KeyMap

	// Event stream — persistent goroutine
	eventCh     <-chan docker.DockerEvent
	eventCancel context.CancelFunc
}

// NewModel creates a new application model.
func NewModel(client *docker.Client) Model {
	ti := textinput.New()
	ti.Prompt = "/"
	ti.PromptStyle = ui.FilterPromptStyle
	ti.TextStyle = ui.FilterInputStyle
	ti.CharLimit = 100

	return Model{
		client:      client,
		connected:   false,
		statsCache:  make(map[string]docker.StatSnapshot),
		sortField:   SortName,
		sortAsc:     true,
		logFollow:   true,
		logWrap:     true,
		filterInput: ti,
		keys:        DefaultKeyMap(),
		screen:      ScreenMain,
	}
}

// Init initializes the model.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		pingDocker(m.client),
		tea.WindowSize(),
	)
}

// Update handles all messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case ConnOKMsg:
		m.connected = true
		m.connErr = nil
		m.contextName = m.client.ContextName()

		// Start persistent event stream
		eventCh, eventCancel := startEventStream(m.client)
		m.eventCh = eventCh
		m.eventCancel = eventCancel

		return m, tea.Batch(
			fetchContainers(m.client, m.showStopped),
			tickEvery(2*time.Second),
			listenForEvent(m.eventCh),
		)

	case ConnErrMsg:
		m.connected = false
		m.connErr = msg.Err
		return m, tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
			return TickMsg(t)
		})

	case TickMsg:
		if !m.connected {
			return m, pingDocker(m.client)
		}
		cmds := []tea.Cmd{
			fetchContainers(m.client, m.showStopped),
			tickEvery(2 * time.Second),
		}
		// Fetch stats for all visible containers
		ids := make([]string, 0, len(m.filtered))
		for _, c := range m.filtered {
			ids = append(ids, c.ID)
		}
		if len(ids) > 0 {
			cmds = append(cmds, fetchAllStats(m.client, ids))
		}
		return m, tea.Batch(cmds...)

	case ContainerListMsg:
		if msg.Err != nil {
			m.connErr = msg.Err
			return m, nil
		}
		m.containers = msg.Containers
		m.applyFilter()
		m.sortContainers()
		// Keep cursor in bounds
		if m.cursor >= len(m.filtered) {
			m.cursor = max(0, len(m.filtered)-1)
		}
		// Prune stale stats cache entries
		m.pruneStatsCache()
		return m, nil

	case StatsMsg:
		if msg.Err == nil {
			m.statsCache[msg.ContainerID] = msg.Stats
		}
		return m, nil

	case StatsAllMsg:
		for id, stats := range msg.Stats {
			m.statsCache[id] = stats
		}
		return m, nil

	case LogBatchMsg:
		if msg.ContainerID == m.logContainerID && m.screen == ScreenLogs {
			for _, line := range msg.Lines {
				m.logLines = append(m.logLines, line.Line)
			}
			// Ring buffer: keep last 10000 lines
			if len(m.logLines) > 10000 {
				m.logLines = m.logLines[len(m.logLines)-10000:]
			}
			// Clamp offset after ring buffer trim
			maxOffset := max(0, len(m.logLines)-m.logViewHeight())
			if m.logFollow {
				m.logOffset = maxOffset
			} else if m.logOffset > maxOffset {
				m.logOffset = maxOffset
			}
			// Continue listening on the same channel — no new goroutine
			return m, streamLogsCmd(m.client, m.logContainerID, m.logCtx(), m.logCh)
		}
		return m, nil

	case LogErrMsg:
		return m, nil

	case DockerEventMsg:
		// Immediately refresh containers, keep listening for more events
		return m, tea.Batch(
			fetchContainers(m.client, m.showStopped),
			listenForEvent(m.eventCh),
		)

	case ContainerActionMsg:
		if msg.Err != nil {
			m.notification = fmt.Sprintf("Failed to %s %q: %s", msg.Action, msg.Name, msg.Err)
			m.notificationLvl = "error"
		} else if msg.Action != "shell" {
			m.notification = fmt.Sprintf("Container %q %sed.", msg.Name, msg.Action)
			m.notificationLvl = "success"
		}
		return m, tea.Batch(
			fetchContainers(m.client, m.showStopped),
			clearNotificationAfter(4*time.Second),
		)

	case ClearNotificationMsg:
		m.notification = ""
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

// logCtx returns the context for the current log stream, or a cancelled one if none.
func (m Model) logCtx() context.Context {
	if m.logCtxVal != nil {
		return m.logCtxVal
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C always quits from any screen
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	// Confirm dialog intercepts all keys
	if m.confirm != nil {
		return m.handleConfirmKey(msg)
	}

	// Filter input mode
	if m.filtering {
		return m.handleFilterKey(msg)
	}

	// Screen-specific keys
	switch m.screen {
	case ScreenLogs:
		return m.handleLogKey(msg)
	case ScreenInspect:
		return m.handleInspectKey(msg)
	case ScreenHelp:
		if msg.String() == "esc" || msg.String() == "?" || msg.String() == "q" {
			m.screen = m.prevScreen
			return m, nil
		}
		return m, nil
	}

	// Main screen keys
	switch {
	case matchKey(msg, m.keys.Quit):
		return m, tea.Quit

	case matchKey(msg, m.keys.Help):
		m.prevScreen = m.screen
		m.screen = ScreenHelp
		return m, nil

	case matchKey(msg, m.keys.Filter):
		m.filtering = true
		m.filterInput.Focus()
		return m, m.filterInput.Focus()

	case matchKey(msg, m.keys.Down):
		if m.cursor < len(m.filtered)-1 {
			m.cursor++
		}
		return m, nil

	case matchKey(msg, m.keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}
		return m, nil

	case matchKey(msg, m.keys.Top):
		m.cursor = 0
		return m, nil

	case matchKey(msg, m.keys.Bottom):
		m.cursor = max(0, len(m.filtered)-1)
		return m, nil

	case matchKey(msg, m.keys.PageDown):
		m.cursor = min(m.cursor+m.tableHeight()/2, max(0, len(m.filtered)-1))
		return m, nil

	case matchKey(msg, m.keys.PageUp):
		m.cursor = max(m.cursor-m.tableHeight()/2, 0)
		return m, nil

	case matchKey(msg, m.keys.Logs):
		if sel := m.selectedContainer(); sel != nil {
			return m.openLogs(sel)
		}
		return m, nil

	case matchKey(msg, m.keys.Shell):
		if sel := m.selectedContainer(); sel != nil {
			return m.openShell(sel)
		}
		return m, nil

	case matchKey(msg, m.keys.Stop):
		if sel := m.selectedContainer(); sel != nil && sel.State == "running" {
			m.confirm = &ConfirmAction{Action: "stop", ContainerID: sel.ID, Name: sel.Name}
		}
		return m, nil

	case matchKey(msg, m.keys.Restart):
		if sel := m.selectedContainer(); sel != nil {
			return m, restartContainer(m.client, sel.ID, sel.Name)
		}
		return m, nil

	case matchKey(msg, m.keys.Delete):
		if sel := m.selectedContainer(); sel != nil {
			m.confirm = &ConfirmAction{Action: "delete", ContainerID: sel.ID, Name: sel.Name}
		}
		return m, nil

	case matchKey(msg, m.keys.Pause):
		if sel := m.selectedContainer(); sel != nil {
			paused := sel.State == "paused"
			return m, pauseContainer(m.client, sel.ID, sel.Name, paused)
		}
		return m, nil

	case matchKey(msg, m.keys.ToggleAll):
		m.showStopped = !m.showStopped
		return m, fetchContainers(m.client, m.showStopped)

	case matchKey(msg, m.keys.ToggleID):
		m.showID = !m.showID
		return m, nil

	case matchKey(msg, m.keys.Inspect):
		if sel := m.selectedContainer(); sel != nil {
			m.inspectContainer = sel
			m.inspectOffset = 0
			m.screen = ScreenInspect
		}
		return m, nil

	case matchKey(msg, m.keys.Sort1):
		m.toggleSort(SortName)
		return m, nil
	case matchKey(msg, m.keys.Sort2):
		m.toggleSort(SortImage)
		return m, nil
	case matchKey(msg, m.keys.Sort3):
		m.toggleSort(SortStatus)
		return m, nil
	case matchKey(msg, m.keys.Sort4):
		m.toggleSort(SortCPU)
		return m, nil
	case matchKey(msg, m.keys.Sort5):
		m.toggleSort(SortMem)
		return m, nil
	case matchKey(msg, m.keys.Sort6):
		m.toggleSort(SortUptime)
		return m, nil

	case matchKey(msg, m.keys.Back):
		// Clear filter if active
		if m.filterText != "" {
			m.filterText = ""
			m.filterInput.SetValue("")
			m.applyFilter()
			m.sortContainers()
		}
		return m, nil
	}

	return m, nil
}

func (m Model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "enter":
		action := m.confirm
		m.confirm = nil
		switch action.Action {
		case "stop":
			return m, stopContainer(m.client, action.ContainerID, action.Name)
		case "delete":
			return m, removeContainer(m.client, action.ContainerID, action.Name)
		}
	case "n", "esc":
		m.confirm = nil
	}
	return m, nil
}

func (m Model) handleFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filtering = false
		m.filterText = ""
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.applyFilter()
		m.sortContainers()
		return m, nil
	case "enter":
		m.filtering = false
		m.filterText = m.filterInput.Value()
		m.filterInput.Blur()
		m.applyFilter()
		m.sortContainers()
		return m, nil
	default:
		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(msg)
		m.filterText = m.filterInput.Value()
		m.applyFilter()
		m.sortContainers()
		if m.cursor >= len(m.filtered) {
			m.cursor = max(0, len(m.filtered)-1)
		}
		return m, cmd
	}
}

func (m Model) handleLogKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	maxOff := max(0, len(m.logLines)-m.logViewHeight())
	switch msg.String() {
	case "esc", "q":
		m.screen = ScreenMain
		if m.logCancel != nil {
			m.logCancel()
			m.logCancel = nil
			m.logCtxVal = nil
			m.logCh = nil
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

func (m Model) handleInspectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.screen = ScreenMain
		return m, nil
	case "j", "down":
		m.inspectOffset++
		return m, nil
	case "k", "up":
		if m.inspectOffset > 0 {
			m.inspectOffset--
		}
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

func (m *Model) applyFilter() {
	// Always copy to avoid mutating m.containers when sorting
	if m.filterText == "" {
		m.filtered = make([]docker.ContainerInfo, len(m.containers))
		copy(m.filtered, m.containers)
		return
	}
	query := strings.ToLower(m.filterText)
	m.filtered = nil
	for i := range m.containers {
		c := &m.containers[i]
		if fuzzyMatch(query, strings.ToLower(c.Name)) ||
			fuzzyMatch(query, strings.ToLower(c.Image)) ||
			fuzzyMatch(query, strings.ToLower(c.ShortID)) {
			m.filtered = append(m.filtered, *c)
		}
	}
}

func (m *Model) toggleSort(field SortField) {
	if m.sortField == field {
		m.sortAsc = !m.sortAsc
	} else {
		m.sortField = field
		m.sortAsc = true
	}
	m.sortContainers()
}

func (m *Model) sortContainers() {
	if len(m.filtered) == 0 {
		return
	}
	sf := m.sortField
	asc := m.sortAsc
	cache := m.statsCache
	sort.SliceStable(m.filtered, func(i, j int) bool {
		a, b := &m.filtered[i], &m.filtered[j]
		var cmp int
		switch sf {
		case SortName:
			cmp = strings.Compare(a.Name, b.Name)
		case SortImage:
			cmp = strings.Compare(a.Image, b.Image)
		case SortStatus:
			cmp = strings.Compare(a.State, b.State)
		case SortCPU:
			sa := cache[a.ID]
			sb := cache[b.ID]
			if sa.CPUPercent < sb.CPUPercent {
				cmp = -1
			} else if sa.CPUPercent > sb.CPUPercent {
				cmp = 1
			}
		case SortMem:
			sa := cache[a.ID]
			sb := cache[b.ID]
			if sa.MemUsage < sb.MemUsage {
				cmp = -1
			} else if sa.MemUsage > sb.MemUsage {
				cmp = 1
			}
		case SortUptime:
			if a.Created.Before(b.Created) {
				cmp = -1
			} else if a.Created.After(b.Created) {
				cmp = 1
			}
		}
		if !asc {
			cmp = -cmp
		}
		return cmp < 0
	})
}

func (m *Model) pruneStatsCache() {
	ids := make(map[string]bool, len(m.containers))
	for _, c := range m.containers {
		ids[c.ID] = true
	}
	for id := range m.statsCache {
		if !ids[id] {
			delete(m.statsCache, id)
		}
	}
}

func (m Model) selectedContainer() *docker.ContainerInfo {
	if m.cursor >= 0 && m.cursor < len(m.filtered) {
		return &m.filtered[m.cursor]
	}
	return nil
}

func (m Model) tableHeight() int {
	return max(1, m.height-3)
}

func (m Model) logViewHeight() int {
	return max(1, m.height-3)
}

func matchKey(msg tea.KeyMsg, binding key.Binding) bool {
	for _, k := range binding.Keys() {
		if msg.String() == k {
			return true
		}
	}
	return false
}

func fuzzyMatch(query, target string) bool {
	qi := 0
	for ti := 0; ti < len(target) && qi < len(query); ti++ {
		if target[ti] == query[qi] {
			qi++
		}
	}
	return qi == len(query)
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// View renders the current screen.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}

	if !m.connected {
		return m.viewDisconnected()
	}

	switch m.screen {
	case ScreenLogs:
		return m.viewLogs()
	case ScreenInspect:
		return m.viewInspect()
	case ScreenHelp:
		return m.viewHelp()
	default:
		return m.viewMain()
	}
}

func (m Model) viewDisconnected() string {
	msg := "Cannot connect to the Docker daemon.\n\n"
	msg += "Is Docker (or Rancher Desktop) running?\n\n"
	if m.connErr != nil {
		msg += ui.ErrorStyle.Render(fmt.Sprintf("Error: %s", m.connErr)) + "\n\n"
	}
	msg += ui.WarnStyle.Render("Retrying every 5 seconds...") + "\n"
	msg += ui.FooterDescStyle.Render("Press q to quit.")

	style := lipgloss.NewStyle().
		Width(m.width).
		Height(m.height).
		Align(lipgloss.Center, lipgloss.Center)
	return style.Render(msg)
}

func (m Model) viewMain() string {
	var b strings.Builder

	header := m.renderHeader()
	b.WriteString(header)
	b.WriteString("\n")

	colHeader := m.renderColumnHeader()
	b.WriteString(colHeader)
	b.WriteString("\n")

	tableH := m.tableHeight()
	startIdx := 0
	if m.cursor >= tableH {
		startIdx = m.cursor - tableH + 1
	}

	if len(m.filtered) == 0 {
		emptyMsg := "\n\n"
		if m.showStopped {
			emptyMsg += "       No containers found.\n"
		} else {
			emptyMsg += "       No running containers.\n"
			emptyMsg += "       Press 'a' to show stopped containers.\n"
		}
		b.WriteString(ui.FooterDescStyle.Render(emptyMsg))
		for i := 0; i < tableH-4; i++ {
			b.WriteString("\n")
		}
	} else {
		rendered := 0
		for i := startIdx; i < len(m.filtered) && rendered < tableH; i++ {
			row := m.renderRow(i, i == m.cursor)
			b.WriteString(row)
			b.WriteString("\n")
			rendered++
		}
		for rendered < tableH {
			b.WriteString("\n")
			rendered++
		}
	}

	if m.confirm != nil {
		return m.overlayConfirm(b.String())
	}

	if m.filtering {
		b.WriteString(m.filterInput.View())
	} else {
		b.WriteString(m.renderFooter())
	}

	return b.String()
}

func (m Model) renderHeader() string {
	title := ui.HeaderStyle.Render("DOCKER TUI")
	ctx := ui.HeaderContextStyle.Render("ctx: " + m.contextName)

	running := 0
	for _, c := range m.containers {
		if c.State == "running" {
			running++
		}
	}
	count := ui.HeaderCountStyle.Render(fmt.Sprintf("Containers: %d running", running))

	if m.notification != "" {
		var notifStyle lipgloss.Style
		switch m.notificationLvl {
		case "success":
			notifStyle = ui.NotifSuccessStyle
		case "error":
			notifStyle = ui.NotifErrorStyle
		default:
			notifStyle = ui.NotifInfoStyle
		}
		count = notifStyle.Render(m.notification)
	}

	spaces1 := max(1, (m.width/2)-lipgloss.Width(title)-lipgloss.Width(ctx)/2)
	spaces2 := max(1, m.width-lipgloss.Width(title)-spaces1-lipgloss.Width(ctx)-lipgloss.Width(count))
	return title + strings.Repeat(" ", spaces1) + ctx + strings.Repeat(" ", spaces2) + count
}

func (m Model) renderColumnHeader() string {
	cols := m.visibleColumns()
	return ui.TableHeaderStyle.Render(m.formatRow(cols, nil, nil))
}

type column struct {
	name  string
	width int
}

func (m Model) visibleColumns() []column {
	w := m.width
	cols := []column{
		{"NAME", 0},
		{"IMAGE", 0},
		{"STATUS", 12},
	}

	fixedWidth := 12
	if w >= 80 {
		cols = append(cols, column{"UPTIME", 10})
		fixedWidth += 10
	}
	if w >= 100 {
		cols = append(cols, column{"PORTS", 18})
		fixedWidth += 18
	}
	if w >= 120 {
		cols = append(cols, column{"CPU", 7})
		cols = append(cols, column{"MEM", 13})
		fixedWidth += 20
	}
	if m.showID {
		cols = append(cols, column{"ID", 13})
		fixedWidth += 13
	}

	sortNames := []string{"NAME", "IMAGE", "STATUS", "CPU", "MEM", "UPTIME"}
	activeSortName := ""
	if int(m.sortField) < len(sortNames) {
		activeSortName = sortNames[m.sortField]
	}
	for i := range cols {
		if cols[i].name == activeSortName {
			if m.sortAsc {
				cols[i].name += " ^"
			} else {
				cols[i].name += " v"
			}
		}
	}

	flexSpace := max(10, w-fixedWidth-4)
	for i := range cols {
		if cols[i].width == 0 {
			cols[i].width = flexSpace / 2
		}
	}

	return cols
}

func (m Model) renderRow(idx int, selected bool) string {
	c := &m.filtered[idx]
	cols := m.visibleColumns()
	stats := m.statsCache[c.ID]

	values := make(map[string]string)
	values["NAME"] = c.Name
	values["IMAGE"] = c.Image
	values["STATUS"] = c.State
	values["PORTS"] = c.Ports
	values["CPU"] = fmt.Sprintf("%.1f%%", stats.CPUPercent)
	values["MEM"] = formatBytes(stats.MemUsage)
	values["UPTIME"] = formatDuration(time.Since(c.Created))
	values["ID"] = c.ShortID

	styledValues := make(map[string]string)
	for k, v := range values {
		switch k {
		case "STATUS":
			styledValues[k] = ui.StatusStyle(c.State).Render(v)
		case "CPU":
			styledValues[k] = ui.ResourceStyle(stats.CPUPercent).Render(v)
		case "MEM":
			styledValues[k] = ui.ResourceStyle(stats.MemPercent).Render(v)
		default:
			styledValues[k] = v
		}
	}

	cursor := "  "
	if selected {
		cursor = ui.CursorStyle.Render("> ")
	}

	row := m.formatRow(cols, values, styledValues)
	if selected {
		row = ui.SelectedRowStyle.Render(row)
	}

	return cursor + row
}

func (m Model) formatRow(cols []column, values, styledValues map[string]string) string {
	var parts []string
	for _, col := range cols {
		name := col.name
		if idx := strings.Index(name, " ^"); idx != -1 {
			name = name[:idx]
		}
		if idx := strings.Index(name, " v"); idx != -1 {
			name = name[:idx]
		}

		var text string
		switch {
		case values == nil:
			text = col.name
		case styledValues != nil && styledValues[name] != "":
			text = styledValues[name]
			rawLen := len(values[name])
			if rawLen < col.width {
				text += strings.Repeat(" ", col.width-rawLen)
			}
			parts = append(parts, text)
			continue
		default:
			text = values[name]
		}

		if len(text) > col.width && col.width > 1 {
			text = text[:col.width-1] + "…"
		}
		text += strings.Repeat(" ", max(0, col.width-len(text)))
		parts = append(parts, text)
	}
	return strings.Join(parts, " ")
}

func (m Model) renderFooter() string {
	if m.filterText != "" && !m.filtering {
		return ui.FooterStyle.Render(
			ui.FooterKeyStyle.Render("Filter: ") +
				ui.FilterInputStyle.Render(m.filterText) +
				ui.FooterDescStyle.Render(fmt.Sprintf("  (%d/%d)", len(m.filtered), len(m.containers))) +
				"  " + ui.FooterKeyStyle.Render("Esc") + ui.FooterDescStyle.Render(" clear"),
		)
	}

	hints := []struct{ key, desc string }{
		{"l", "Logs"},
		{"s", "Shell"},
		{"x", "Stop"},
		{"r", "Restart"},
		{"d", "Delete"},
		{"/", "Filter"},
		{"?", "Help"},
	}

	var parts []string
	for _, h := range hints {
		parts = append(parts, ui.FooterKeyStyle.Render("<"+h.key+">")+ui.FooterDescStyle.Render(h.desc))
	}

	all := strings.Join(parts, " ")
	if m.showStopped {
		all += "  " + ui.WarnStyle.Render("[ALL]")
	}
	return ui.FooterStyle.Render(all)
}

func (m Model) overlayConfirm(bg string) string {
	action := titleCase(m.confirm.Action)
	dialog := ui.DialogStyle.Render(
		ui.DialogTitleStyle.Render(fmt.Sprintf("%s container %q?", action, m.confirm.Name)) +
			"\n\n" +
			"              " + ui.FooterKeyStyle.Render("[Y]") + "es    " + ui.FooterKeyStyle.Render("[N]") + "o",
	)

	lines := strings.Split(bg, "\n")
	dLines := strings.Split(dialog, "\n")
	startRow := max(0, (len(lines)-len(dLines))/2)

	for i, dl := range dLines {
		row := startRow + i
		if row < len(lines) {
			pad := max(0, (m.width-lipgloss.Width(dl))/2)
			lines[row] = strings.Repeat(" ", pad) + dl
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewLogs() string {
	var b strings.Builder

	name := m.logContainerID[:12]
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

	rendered := 0
	for i := offset; i < end && rendered < viewH; i++ {
		line := m.logLines[i]
		if !m.logWrap && len(line) > m.width {
			line = line[:m.width-1] + "…"
		}
		b.WriteString(line)
		b.WriteString("\n")
		rendered++
	}
	for rendered < viewH {
		b.WriteString("\n")
		rendered++
	}

	footer := ui.FooterKeyStyle.Render("<f>") + ui.FooterDescStyle.Render("Follow") + " " +
		ui.FooterKeyStyle.Render("<w>") + ui.FooterDescStyle.Render("Wrap") + " " +
		ui.FooterKeyStyle.Render("<Esc>") + ui.FooterDescStyle.Render("Back")
	b.WriteString(ui.FooterStyle.Render(footer))

	return b.String()
}

func (m Model) viewInspect() string {
	if m.inspectContainer == nil {
		return "No container selected."
	}
	c := m.inspectContainer
	stats := m.statsCache[c.ID]

	var lines []string
	lines = append(lines, ui.OverlayHeaderStyle.Render("INSPECT: "+c.Name))
	lines = append(lines, strings.Repeat("─", m.width))
	lines = append(lines, fmt.Sprintf("  ID:         %s", c.ShortID))
	lines = append(lines, fmt.Sprintf("  Image:      %s", c.Image))
	lines = append(lines, fmt.Sprintf("  Status:     %s", c.Status))
	lines = append(lines, fmt.Sprintf("  State:      %s", ui.StatusStyle(c.State).Render(c.State)))
	lines = append(lines, fmt.Sprintf("  Created:    %s", c.Created.Format(time.RFC3339)))
	lines = append(lines, fmt.Sprintf("  Ports:      %s", c.Ports))
	lines = append(lines, "")
	lines = append(lines, strings.Repeat("─", m.width))
	lines = append(lines, "  RESOURCES")
	lines = append(lines, fmt.Sprintf("  CPU:        %.1f%%", stats.CPUPercent))
	lines = append(lines, fmt.Sprintf("  Memory:     %s / %s (%.1f%%)", formatBytes(stats.MemUsage), formatBytes(stats.MemLimit), stats.MemPercent))
	lines = append(lines, fmt.Sprintf("  PIDs:       %d", stats.PIDs))
	if c.ComposeProject != "" {
		lines = append(lines, "")
		lines = append(lines, strings.Repeat("─", m.width))
		lines = append(lines, "  COMPOSE")
		lines = append(lines, fmt.Sprintf("  Project:    %s", c.ComposeProject))
		lines = append(lines, fmt.Sprintf("  Service:    %s", c.ComposeService))
	}
	lines = append(lines, "")

	viewH := m.height - 2
	maxOff := max(0, len(lines)-viewH)
	start := min(m.inspectOffset, maxOff)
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
		ui.FooterKeyStyle.Render("<Esc>") + ui.FooterDescStyle.Render("Back")
	b.WriteString(ui.FooterStyle.Render(footer))

	return b.String()
}

func (m Model) viewHelp() string {
	help := `
  NAVIGATION                             ACTIONS
    j/k, Up/Down .... Move cursor          l .......... View logs
    g/G, Home/End ... Jump top/bottom      s .......... Shell into
    Ctrl-d/u ........ Page down/up         x .......... Stop
    Enter ........... Inspect              r .......... Restart
                                           d .......... Delete
  FILTERING & SORTING                     p .......... Pause toggle
    / ............... Filter
    1-6 ............. Sort by column      DISPLAY
                                           a .......... Toggle all
  GENERAL                                  i .......... Toggle IDs
    ? ............... This help
    q, Ctrl-c ...... Quit               LOG VIEWER
    Esc ............. Back / Cancel        f .......... Follow
                                           w .......... Wrap lines
                                           j/k ........ Scroll
`
	var b strings.Builder
	b.WriteString(ui.OverlayHeaderStyle.Render("HELP"))
	b.WriteString("\n")
	b.WriteString(strings.Repeat("─", m.width))
	b.WriteString("\n")
	b.WriteString(help)

	helpLines := strings.Count(help, "\n")
	for i := helpLines + 2; i < m.height-1; i++ {
		b.WriteString("\n")
	}

	b.WriteString(ui.FooterStyle.Render(ui.FooterDescStyle.Render("Press Esc to close")))
	return b.String()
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
