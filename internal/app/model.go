package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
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

// Terminal layout breakpoints: the table layout needs compactWidth columns,
// below which the compact card layout is used. Below the emergency floor no
// UI fits at all.
const (
	compactWidth       = 60
	emergencyMinWidth  = 24
	emergencyMinHeight = 4
)

// Operational constants.
const (
	logRingBufferSize  = 10000 // maximum log lines kept in memory
	logTailLines       = "500" // initial number of log lines to fetch
	logHorizontalStep  = 8     // display cells per horizontal log pan
	logBatchInterval   = 50 * time.Millisecond
	logChannelBuffer   = 256
	eventChannelBuffer = 64
)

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
	logLines            []string
	logContainerID      string
	logFollow           bool
	logWrap             bool
	logShowTimestamps   bool
	logOffset           int
	logHorizontalOffset int
	logCancel           context.CancelFunc
	logCtxVal           context.Context     // context for current log stream
	logCh               chan docker.LogLine // persistent log channel

	// Inspect state
	inspectContainer  *docker.ContainerInfo
	inspectOffset     int
	inspectData       *InspectData
	inspectShowSecret bool

	// Help scroll state
	helpOffset int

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

	// Pending async actions (container ID -> action name e.g. "stopping")
	pendingActions map[string]string
	spinnerFrame   int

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
	ti := newInput("/", 100)
	si := newInput("/", 200)
	ci := newInput(":", 200)

	return Model{
		client:            client,
		connected:         false,
		statsCache:        make(map[string]docker.StatSnapshot),
		pendingActions:    make(map[string]string),
		sortField:         SortName,
		sortAsc:           true,
		showStopped:       true,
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

// newInput builds a filter/command text input with the shared prompt styles.
func newInput(prompt string, charLimit int) textinput.Model {
	in := textinput.New()
	in.Prompt = prompt
	in.CharLimit = charLimit
	styles := textinput.DefaultDarkStyles()
	styles.Focused.Prompt = ui.FilterPromptStyle
	styles.Focused.Text = ui.FilterInputStyle
	styles.Blurred.Prompt = ui.FilterPromptStyle
	styles.Blurred.Text = ui.FilterInputStyle
	in.SetStyles(styles)
	return in
}

// Init initializes the model.
func (m Model) Init() tea.Cmd {
	return pingDocker(m.client)
}

// Update handles all messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Constrain text inputs so soft keyboards and long queries cannot
		// force the footer to overflow.
		inputWidth := max(8, m.width-4)
		m.filterInput.SetWidth(inputWidth)
		m.commandInput.SetWidth(inputWidth)
		m.logSearchInput.SetWidth(inputWidth)
		return m, nil

	case ConnOKMsg:
		m.connected = true
		m.connErr = nil
		m.contextName = m.client.ContextName()

		// Cancel any previous event stream before starting a new one
		if m.eventCancel != nil {
			m.eventCancel()
		}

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
			// Ring buffer: keep last N lines
			if len(m.logLines) > logRingBufferSize {
				m.logLines = m.logLines[len(m.logLines)-logRingBufferSize:]
			}
			// Recompute search matches when new lines arrive (indices may
			// shift after ring buffer trim, and new lines may contain matches)
			if m.logSearchText != "" {
				m.updateLogSearchMatches()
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
		// Clear pending action for this container
		delete(m.pendingActions, msg.ContainerID)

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

	case SpinnerTickMsg:
		if len(m.pendingActions) > 0 {
			m.spinnerFrame = (m.spinnerFrame + 1) % len(spinnerFrames)
			return m, spinnerTick()
		}
		return m, nil

	case ClearNotificationMsg:
		m.notification = ""
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)

	case tea.PasteMsg:
		return m.handlePaste(msg)

	case tea.MouseMsg:
		return m.handleMouse(msg)
	}

	return m, nil
}

// cancelledCtx is a pre-cancelled context used as a safe default when no log stream is active.
var cancelledCtx context.Context

func init() {
	var cancel context.CancelFunc
	cancelledCtx, cancel = context.WithCancel(context.Background())
	cancel()
}

// logCtx returns the context for the current log stream, or a cancelled one if none.
func (m Model) logCtx() context.Context {
	if m.logCtxVal != nil {
		return m.logCtxVal
	}
	return cancelledCtx
}

// cleanup cancels all background goroutines (event stream, log stream).
func (m *Model) cleanup() {
	if m.eventCancel != nil {
		m.eventCancel()
		m.eventCancel = nil
	}
	if m.logCancel != nil {
		m.logCancel()
		m.logCancel = nil
		m.logCtxVal = nil
		m.logCh = nil
	}
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C always quits from any screen
	if msg.String() == "ctrl+c" {
		m.cleanup()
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
		switch msg.String() {
		case "esc", "?", "q":
			m.screen = m.prevScreen
			return m, nil
		case "j", "down":
			m.helpOffset++
		case "k", "up":
			m.helpOffset = max(0, m.helpOffset-1)
		case "g", "home":
			m.helpOffset = 0
		case "G", "end":
			m.helpOffset = maxHelpOffset
		case "ctrl+d":
			m.helpOffset += max(1, (m.height-2)/2)
		case "ctrl+u":
			m.helpOffset = max(0, m.helpOffset-max(1, (m.height-2)/2))
		}
		return m, nil
	}

	// Main screen keys
	switch {
	case matchKey(msg, m.keys.Quit):
		m.cleanup()
		return m, tea.Quit

	case matchKey(msg, m.keys.Help):
		m.prevScreen = m.screen
		m.screen = ScreenHelp
		m.helpOffset = 0
		return m, nil

	case matchKey(msg, m.keys.Filter):
		m.filtering = true
		return m, m.filterInput.Focus()

	case matchKey(msg, m.keys.Command):
		m.commandMode = true
		m.commandInput.SetValue("")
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
		m.cursor = min(m.cursor+max(1, m.listCapacity()/2), max(0, len(m.filtered)-1))
		return m, nil

	case matchKey(msg, m.keys.PageUp):
		m.cursor = max(m.cursor-max(1, m.listCapacity()/2), 0)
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
			needSpinner := len(m.pendingActions) == 0
			m.pendingActions[sel.ID] = "restarting"
			cmds := []tea.Cmd{restartContainer(m.client, sel.ID, sel.Name)}
			if needSpinner {
				cmds = append(cmds, spinnerTick())
			}
			return m, tea.Batch(cmds...)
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
			needSpinner := len(m.pendingActions) == 0
			if paused {
				m.pendingActions[sel.ID] = "unpausing"
			} else {
				m.pendingActions[sel.ID] = "pausing"
			}
			cmds := []tea.Cmd{pauseContainer(m.client, sel.ID, sel.Name, paused)}
			if needSpinner {
				cmds = append(cmds, spinnerTick())
			}
			return m, tea.Batch(cmds...)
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

func (m Model) selectedContainer() *docker.ContainerInfo {
	if m.cursor >= 0 && m.cursor < len(m.filtered) {
		return &m.filtered[m.cursor]
	}
	return nil
}

func (m Model) tableHeight() int {
	if m.compact() {
		// Compact layout: one-line header + one-line footer, no column header.
		return max(1, m.height-2)
	}
	// headerHeight() is defined in screen_main.go (varies by compact/full mode).
	// Subtract: header area + title bar (headerHeight) + column header + footer (+2).
	return max(1, m.height-m.headerHeight()-2)
}

// compact reports whether the terminal is too narrow for the table layout.
func (m Model) compact() bool {
	return m.width < compactWidth
}

// listCapacity returns how many container rows fit in the list area. Compact
// cards are two lines tall, so half as many fit.
func (m Model) listCapacity() int {
	if m.compact() {
		return max(1, m.tableHeight()/2)
	}
	return m.tableHeight()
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

// handlePaste feeds pasted text to the focused input; v2 delivers pastes as
// their own message instead of key presses.
func (m Model) handlePaste(msg tea.PasteMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch {
	case m.commandMode:
		m.commandInput, cmd = m.commandInput.Update(msg)
	case m.filtering:
		m.filterInput, cmd = m.filterInput.Update(msg)
		m.filterText = m.filterInput.Value()
		m.applyFilter()
		m.sortContainers()
	case m.logSearching:
		m.logSearchInput, cmd = m.logSearchInput.Update(msg)
	}
	return m, cmd
}

// View renders the current screen. Terminal features are declared here in v2
// instead of as program options.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m Model) render() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}

	if m.width < emergencyMinWidth || m.height < emergencyMinHeight {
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
