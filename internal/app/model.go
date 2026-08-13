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
	client           *docker.Client
	connected        bool
	connErr          error
	permissionDenied bool
	contextName      string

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

	// Command mode
	commandMode  bool
	commandInput textinput.Model

	// Log viewer state
	logLines          []string
	logContainerID    string
	logFollow         bool
	logWrap           bool
	logShowTimestamps bool
	logOffset         int
	logCancel         context.CancelFunc
	logCtxVal         context.Context     // context for current log stream
	logCh             chan docker.LogLine // persistent log channel

	// Inspect state
	inspectContainer  *docker.ContainerInfo
	inspectOffset     int
	inspectData       *InspectData
	inspectShowSecret bool

	// Log search state
	logSearching     bool
	logSearchInput   textinput.Model
	logSearchText    string
	logSearchMatches []int // line indices that match
	logSearchIdx     int   // current match index (-1 = none)

	// Shell error dialog
	shellErr *ShellErrInfo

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

	si := textinput.New()
	si.Prompt = "/"
	si.PromptStyle = ui.FilterPromptStyle
	si.TextStyle = ui.FilterInputStyle
	si.CharLimit = 200

	ci := textinput.New()
	ci.Prompt = ":"
	ci.PromptStyle = ui.FilterPromptStyle
	ci.TextStyle = ui.FilterInputStyle
	ci.CharLimit = 200

	return Model{
		client:            client,
		connected:         false,
		statsCache:        make(map[string]docker.StatSnapshot),
		sortField:         SortName,
		sortAsc:           true,
		logFollow:         true,
		logWrap:           true,
		logShowTimestamps: true,
		filterInput:       ti,
		logSearchInput:    si,
		logSearchIdx:      -1,
		commandInput:      ci,
		keys:              DefaultKeyMap(),
		screen:            ScreenMain,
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
		if msg.Err != nil && strings.Contains(strings.ToLower(msg.Err.Error()), "permission denied") {
			m.permissionDenied = true
			return m, nil
		}
		m.permissionDenied = false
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
		if msg.Action == "shell" && msg.Err != nil {
			m.shellErr = &ShellErrInfo{
				ContainerName: msg.Name,
				Err:           msg.Err,
			}
			return m, nil
		}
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

	case InspectDataMsg:
		if msg.Err == nil && m.inspectContainer != nil && msg.ContainerID == m.inspectContainer.ID {
			m.inspectData = msg.Data
		}
		return m, nil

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

	// Shell error dialog intercepts all keys
	if m.shellErr != nil {
		return m.handleShellErrKey(msg)
	}

	// Confirm dialog intercepts all keys
	if m.confirm != nil {
		return m.handleConfirmKey(msg)
	}

	// Command mode input
	if m.commandMode {
		return m.handleCommandKey(msg)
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

	case matchKey(msg, m.keys.Command):
		m.commandMode = true
		m.commandInput.SetValue("")
		m.commandInput.Focus()
		return m, m.commandInput.Focus()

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
			m.inspectData = nil
			m.inspectShowSecret = false
			m.screen = ScreenInspect
			return m, fetchInspectData(m.client, sel.ID)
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

func (m Model) handleShellErrKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", "esc":
		m.shellErr = nil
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

func (m Model) handleInspectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.screen = ScreenMain
		m.inspectData = nil
		m.inspectShowSecret = false
		return m, nil
	case "j", "down":
		m.inspectOffset++
		return m, nil
	case "k", "up":
		if m.inspectOffset > 0 {
			m.inspectOffset--
		}
		return m, nil
	case "g", "home":
		m.inspectOffset = 0
		return m, nil
	case "G", "end":
		// Will be clamped by view
		m.inspectOffset = 99999
		return m, nil
	case "ctrl+d":
		m.inspectOffset += max(1, (m.height-2)/2)
		return m, nil
	case "ctrl+u":
		m.inspectOffset = max(0, m.inspectOffset-max(1, (m.height-2)/2))
		return m, nil
	case "ctrl+s":
		m.inspectShowSecret = !m.inspectShowSecret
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

// Minimum terminal dimensions for usable display.
const (
	minWidth  = 60
	minHeight = 10
)

// View renders the current screen.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}

	if m.width < minWidth || m.height < minHeight {
		return m.viewTooSmall()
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

func (m Model) viewTooSmall() string {
	msg := fmt.Sprintf("Terminal too small (need %dx%d, have %dx%d)", minWidth, minHeight, m.width, m.height)
	style := lipgloss.NewStyle().
		Width(m.width).
		Height(m.height).
		Align(lipgloss.Center, lipgloss.Center)
	return style.Render(msg)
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

	style := lipgloss.NewStyle().
		Width(m.width).
		Height(m.height).
		Align(lipgloss.Center, lipgloss.Center)
	return style.Render(msg)
}

func (m Model) viewPermissionDenied() string {
	msg := ui.ErrorStyle.Render("Permission denied") + "\n\n"
	msg += "Cannot access the Docker socket.\n"
	msg += "Try running with sudo or adding your user\n"
	msg += "to the \"docker\" group.\n\n"
	if m.connErr != nil {
		msg += ui.ErrorStyle.Render(fmt.Sprintf("Error: %s", m.connErr)) + "\n\n"
	}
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

	if m.shellErr != nil {
		return m.overlayShellErr(b.String())
	}

	if m.confirm != nil {
		return m.overlayConfirm(b.String())
	}

	switch {
	case m.filtering:
		b.WriteString(m.filterInput.View())
	case m.commandMode:
		b.WriteString(m.commandInput.View())
	default:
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
			ui.FooterKeyStyle.Render(fmt.Sprintf("Filter (showing %d of %d): ", len(m.filtered), len(m.containers))) +
				ui.FilterInputStyle.Render(m.filterText) +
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

func (m Model) overlayShellErr(bg string) string {
	name := m.shellErr.ContainerName
	content := ui.DialogTitleStyle.Render(fmt.Sprintf("Cannot open shell in %q", name)) +
		"\n\n" +
		"No shell found. Tried:\n" +
		"  /bin/bash  -- not found\n" +
		"  /bin/sh    -- not found\n" +
		"  /bin/ash   -- not found\n\n" +
		"This container may use a distroless or\n" +
		"scratch base image with no shell.\n\n" +
		"              " + ui.FooterKeyStyle.Render("[OK]")
	dialog := ui.DialogStyle.Render(content)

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

func (m Model) viewInspect() string {
	if m.inspectContainer == nil {
		return "No container selected."
	}
	c := m.inspectContainer
	stats := m.statsCache[c.ID]
	sep := strings.Repeat("─", m.width)

	var lines []string
	lines = append(lines, ui.OverlayHeaderStyle.Render("INSPECT: "+c.Name))
	lines = append(lines, sep)

	if m.inspectData == nil {
		// Fallback: show basic info while loading
		lines = append(lines, fmt.Sprintf("  ID:         %s", c.ShortID))
		lines = append(lines, fmt.Sprintf("  Image:      %s", c.Image))
		lines = append(lines, fmt.Sprintf("  Status:     %s", c.Status))
		lines = append(lines, fmt.Sprintf("  State:      %s", ui.StatusStyle(c.State).Render(c.State)))
		lines = append(lines, fmt.Sprintf("  Created:    %s", c.Created.Format(time.RFC3339)))
		lines = append(lines, "")
		lines = append(lines, ui.FooterDescStyle.Render("  Loading inspect data..."))
	} else {
		d := m.inspectData

		// Container info section
		lines = append(lines, fmt.Sprintf("  ID:         %s", d.ID))
		lines = append(lines, fmt.Sprintf("  Image:      %s", d.Image))
		lines = append(lines, fmt.Sprintf("  Created:    %s", d.Created))
		lines = append(lines, fmt.Sprintf("  Status:     %s", ui.StatusStyle(c.State).Render(d.Status)))
		lines = append(lines, fmt.Sprintf("  Platform:   %s", d.Platform))
		lines = append(lines, fmt.Sprintf("  Restart:    %s", d.RestartPolicy))

		// Resources section
		lines = append(lines, sep)
		lines = append(lines, ui.TableHeaderStyle.Render("  RESOURCES"))
		lines = append(lines, fmt.Sprintf("  CPU:        %s", ui.ResourceStyle(stats.CPUPercent).Render(fmt.Sprintf("%.1f%%", stats.CPUPercent))))
		lines = append(lines, fmt.Sprintf("  Memory:     %s / %s (%s)", formatBytes(stats.MemUsage), formatBytes(stats.MemLimit), ui.ResourceStyle(stats.MemPercent).Render(fmt.Sprintf("%.1f%%", stats.MemPercent))))
		lines = append(lines, fmt.Sprintf("  PIDs:       %d", stats.PIDs))

		// Network section
		if len(d.Networks) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.TableHeaderStyle.Render("  NETWORK"))
			for _, net := range d.Networks {
				gw := ""
				if net.Gateway != "" {
					gw = fmt.Sprintf("    gateway: %s", net.Gateway)
				}
				lines = append(lines, fmt.Sprintf("  %-10s %s%s", net.Name, net.IP, gw))
			}
		}

		// Ports section
		if len(d.Ports) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.TableHeaderStyle.Render("  PORTS"))
			for _, p := range d.Ports {
				lines = append(lines, fmt.Sprintf("  %s -> %s", p.ContainerPort, p.HostBinding))
			}
		}

		// Mounts section
		if len(d.Mounts) > 0 {
			lines = append(lines, sep)
			lines = append(lines, ui.TableHeaderStyle.Render("  MOUNTS"))
			for _, mount := range d.Mounts {
				lines = append(lines, fmt.Sprintf("  %s -> %s (%s)", mount.Source, mount.Destination, mount.Mode))
			}
		}

		// Environment section
		if len(d.EnvVars) > 0 {
			lines = append(lines, sep)
			secretHint := ""
			if !m.inspectShowSecret {
				secretHint = ui.FooterDescStyle.Render("  (Ctrl-s to reveal secrets)")
			} else {
				secretHint = ui.WarnStyle.Render("  (secrets visible)")
			}
			lines = append(lines, ui.TableHeaderStyle.Render("  ENVIRONMENT")+secretHint)
			for _, env := range d.EnvVars {
				val := env.Value
				if env.Sensitive && !m.inspectShowSecret {
					val = "*****"
				}
				lines = append(lines, fmt.Sprintf("  %s=%s", env.Key, val))
			}
		}

		// Compose section
		if c.ComposeProject != "" {
			lines = append(lines, sep)
			lines = append(lines, ui.TableHeaderStyle.Render("  COMPOSE"))
			lines = append(lines, fmt.Sprintf("  Project:    %s", c.ComposeProject))
			lines = append(lines, fmt.Sprintf("  Service:    %s", c.ComposeService))
		}
	}

	lines = append(lines, "")

	viewH := m.height - 2
	maxOff := max(0, len(lines)-viewH)
	if m.inspectOffset > maxOff {
		m.inspectOffset = maxOff
	}
	start := m.inspectOffset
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
		ui.FooterKeyStyle.Render("<Ctrl-s>") + ui.FooterDescStyle.Render("Secrets") + " " +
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
    : ............... Command mode         a .......... Toggle all
                                           i .......... Toggle IDs
  GENERAL
    ? ............... This help          LOG VIEWER
    q, Ctrl-c ...... Quit                 f .......... Follow
    Esc ............. Back / Cancel        w .......... Wrap lines
                                           t .......... Timestamps
                                           / .......... Search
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
