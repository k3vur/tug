# Docker TUI -- Technical Architecture Document

## 1. Language & Framework

### Why Go with Bubble Tea

1. **Docker is written in Go.** The Moby SDK (`github.com/moby/moby/client`) is a first-class Go library with typed access to every Docker API endpoint.
2. **Proven at scale.** Both lazydocker and k9s demonstrate that Go TUIs work at production quality for container management.
3. **Concurrency is trivial.** Goroutines and channels map directly to the problem: one goroutine streams events, another streams logs, another handles keyboard input. Bubble Tea's `Cmd`/`Msg` system provides a clean abstraction over this concurrency.
4. **Distribution is frictionless.** `go build` produces a single statically-linked binary (~11 MB) with zero runtime dependencies.
5. **The Charm ecosystem is mature.** Bubble Tea (MVU), Bubbles (text input, key bindings), and Lip Gloss (styling) provide a complete component library.

---

## 2. Core Framework Stack

| Role              | Package                                              | Version   |
|-------------------|------------------------------------------------------|-----------|
| TUI framework     | `github.com/charmbracelet/bubbletea`                 | v1.3.x    |
| UI components     | `github.com/charmbracelet/bubbles`                   | v1.0.x    |
| Styling           | `github.com/charmbracelet/lipgloss`                  | v1.1.x    |
| Docker SDK client | `github.com/moby/moby/client`                        | v0.2.x    |
| Docker API types  | `github.com/moby/moby/api`                           | v1.53.x   |

**Not used** (listed in original architecture doc but not adopted): `spf13/viper` (config), `charmbracelet/log` (logging), `goreleaser` (release tooling). Configuration, theming, and release automation are not yet implemented.

---

## 3. Application Architecture

### 3.1 High-Level Architecture

```
+------------------------------------------------------------+
|                     Bubble Tea Runtime                      |
|                                                             |
|  +-----------+    +------------+    +--------------------+  |
|  | KeyMsg    |    | TickMsg    |    | DockerEventMsg     |  |
|  | MouseMsg  |    | StatsAllMsg|    | LogBatchMsg        |  |
|  | ResizeMsg |    |            |    | ContainerListMsg   |  |
|  |           |    |            |    | InspectDataMsg     |  |
|  +-----------+    +------------+    +--------------------+  |
|        |                |                    |              |
|        +-------+--------+--------------------+              |
|                |                                            |
|                v                                            |
|        +---------------+                                    |
|        |   Update()    |  <-- state transitions + Cmds      |
|        +---------------+                                    |
|                |                                            |
|                v                                            |
|        +---------------+                                    |
|        |    View()     |  <-- pure render function          |
|        +---------------+                                    |
|                |                                            |
|                v                                            |
|        +---------------+                                    |
|        |   Terminal    |                                    |
|        +---------------+                                    |
+------------------------------------------------------------+
         |            ^
         v            |
+------------------------------------------------------------+
|                  Docker Daemon (via Moby SDK)               |
|   unix:///var/run/docker.sock  (or discovered socket)       |
+------------------------------------------------------------+
```

### 3.2 Model-View-Update (MVU) Flow

Bubble Tea enforces the Elm Architecture:

1. **Model** -- A struct holding all application state (container list, filtered list, cursor, stats cache, log buffer, screen mode, confirm dialog, notification).
2. **Update** -- Receives a `Msg`, returns a new `Model` and optionally a `Cmd` (an async side-effect that produces a future `Msg`).
3. **View** -- A pure function from `Model` to `string`. No side effects. Called after every `Update`.

The Model is a **value type** (Bubble Tea convention). Pointer receivers are used only on `applyFilter`, `sortContainers`, and `pruneStatsCache` where slice mutation is required.

### 3.3 Package Structure

```
docker-tui/
|-- main.go                     # Entry point: parse flags, create docker.Client, run tea.Program
|-- go.mod / go.sum             # Module: github.com/k3vur/tug
|-- Makefile                    # build, run, clean, test, lint, fmt, vet, check targets
|
|-- internal/
|   |-- app/
|   |   |-- model.go            # Root Model struct, Init(), Update(), View(), all screen renderers
|   |   |-- messages.go         # All Msg type definitions (incl. ShellErrInfo, InspectDataMsg)
|   |   |-- commands.go         # All Cmd factories (async operations)
|   |   |-- keymap.go           # Key binding definitions (KeyMap struct + DefaultKeyMap)
|   |   |-- inspect.go          # InspectData types and fetchInspectData command
|   |   |-- model_test.go       # Tests for formatBytes, formatDuration, fuzzyMatch, titleCase
|   |
|   |-- docker/
|   |   |-- client.go           # Client wrapper, socket discovery, Ping, Close, ContextName
|   |   |-- containers.go       # ListContainers, Stop, Restart, Remove, Pause, Unpause, Inspect
|   |   |-- stats.go            # StreamStats, calculateCPUPercent, calculateMemPercent
|   |   |-- logs.go             # StreamLogs (TTY + multiplexed), LogOptions
|   |   |-- exec.go             # ExecShell (delegates to docker CLI, not SDK)
|   |   |-- events.go           # SubscribeEvents (container lifecycle)
|   |   |-- types.go            # ContainerInfo, StatSnapshot, LogLine, DockerEvent
|   |   |-- containers_test.go  # Tests for formatPorts, shortenImage
|   |   |-- stats_test.go       # Tests for calculateCPUPercent, calculateMemPercent
|   |
|   |-- ui/
|   |   |-- styles.go           # Lip Gloss style definitions, StatusStyle, ResourceStyle
|   |
|   |-- version/
|       |-- version.go          # Build-time version info (Version, Commit, Date via ldflags)
```

**Design decision:** All rendering logic lives in `model.go` rather than being split across separate UI component files. The `ui/` package contains only style definitions. This keeps the MVU flow simple -- `View()` directly calls `viewMain()`, `viewLogs()`, `viewInspect()`, `viewHelp()`, and `viewDisconnected()` as methods on Model, with no sub-model delegation.

---

## 4. State Management

### 4.1 Root Model

```go
type Model struct {
    // Docker connection
    client           *docker.Client
    connected        bool
    connErr          error
    permissionDenied bool             // specific error: socket permission denied
    contextName      string

    // Container data
    containers  []docker.ContainerInfo   // raw container list from API
    filtered    []docker.ContainerInfo   // after filter + sort (always a copy)
    statsCache  map[string]docker.StatSnapshot // container ID -> latest stats
    cursor      int                      // selected row index in filtered
    showStopped bool                     // toggle: show stopped containers
    showID      bool                     // toggle: show ID column

    // Sorting
    sortField SortField                  // SortName, SortImage, SortStatus, SortCPU, SortMem, SortUptime
    sortAsc   bool

    // Filter
    filterInput textinput.Model          // Bubbles text input component
    filtering   bool                     // is filter input focused
    filterText  string                   // current filter query

    // Screen state
    screen     Screen                    // ScreenMain, ScreenLogs, ScreenInspect, ScreenHelp
    prevScreen Screen                    // for returning from help overlay

    // Command mode
    commandMode  bool                    // is command input focused
    commandInput textinput.Model         // Bubbles text input for ":" commands

    // Log viewer state
    logLines          []string           // log lines (ring buffer via append+trim)
    logContainerID    string             // which container's logs are shown
    logFollow         bool               // auto-scroll to bottom
    logWrap           bool               // wrap long lines
    logShowTimestamps bool               // toggle: show/hide timestamps in log lines
    logOffset         int                // scroll position
    logCancel         context.CancelFunc // cancel current log stream
    logCtxVal         context.Context    // context for current log stream
    logCh             chan docker.LogLine // persistent log channel

    // Log search state
    logSearching     bool               // is search input focused
    logSearchInput   textinput.Model    // Bubbles text input for "/" search
    logSearchText    string             // current search query
    logSearchMatches []int              // line indices that match
    logSearchIdx     int                // current match index (-1 = none)

    // Inspect state
    inspectContainer  *docker.ContainerInfo
    inspectOffset     int
    inspectData       *InspectData      // parsed inspect API data
    inspectShowSecret bool              // toggle: reveal sensitive env vars

    // Shell error dialog
    shellErr *ShellErrInfo              // non-nil when shell error dialog is showing

    // Confirm dialog
    confirm *ConfirmAction              // non-nil when dialog is showing

    // Notification
    notification    string              // transient header notification text
    notificationLvl string              // "success", "error", "info"

    // Dimensions
    width  int
    height int

    // Key bindings
    keys KeyMap

    // Event stream
    eventCh     <-chan docker.DockerEvent // persistent event channel
    eventCancel context.CancelFunc
}
```

### 4.2 State Synchronization Strategy

Container state is kept in sync through three complementary mechanisms:

1. **Periodic polling (primary):** A `tea.Tick` fires every 2 seconds, triggering both a `ContainerList` API call and a `fetchAllStats` call for all visible containers. The resulting `ContainerListMsg` replaces the entire container slice, then `applyFilter()` and `sortContainers()` rebuild the `filtered` slice.

2. **Docker event stream (reactive):** A persistent goroutine (`startEventStream`) subscribes to `client.Events()` and writes events to a shared channel. `listenForEvent()` reads one event at a time and returns a `DockerEventMsg`, which triggers an immediate container list refresh. After each event, `listenForEvent()` is re-invoked to keep listening.

3. **Stats fetching (batch, one-shot):** On each tick, `fetchAllStats` collects one-shot stats for all visible container IDs in a single Cmd. For each container, it opens a streaming stats connection, reads one frame, and closes. Results arrive as a `StatsAllMsg` map, merged into `statsCache`.

```
Docker Daemon
    |
    |--- Events channel ---------> DockerEventMsg --> Update() --> immediate refresh
    |
    |--- ContainerList (poll) ---> ContainerListMsg --> Update() --> replace list, refilter, resort
    |
    |--- ContainerStats (batch) -> StatsAllMsg --> Update() --> merge into statsCache
    |
    |--- ContainerLogs (stream) -> LogBatchMsg --> Update() --> append to logLines (ring buffer)
```

### 4.3 Log Buffer

Logs are stored as a plain `[]string` slice with an append-and-trim pattern acting as a ring buffer (cap: 10,000 lines). When `logLines` exceeds 10,000 entries, older lines are trimmed from the front:

```go
if len(m.logLines) > 10000 {
    m.logLines = m.logLines[len(m.logLines)-10000:]
}
```

There is no formal `RingBuffer` struct or LRU cache across containers. When switching to a different container's logs, the previous buffer is discarded and a new stream is started. The log offset is clamped after every trim and in every view render to prevent out-of-bounds access.

### 4.4 Filter and Sort Pipeline

The data pipeline on every container list refresh:

1. `ContainerListMsg` arrives with fresh `[]ContainerInfo`
2. `m.containers` is replaced wholesale
3. `m.applyFilter()` copies to `m.filtered`, applying fuzzy match if `filterText` is set
4. `m.sortContainers()` sorts `m.filtered` in place by current `sortField`/`sortAsc`
5. Cursor is clamped to `[0, len(filtered)-1]`
6. `m.pruneStatsCache()` removes entries for containers no longer in the list

The filter always copies the slice to avoid mutating `m.containers` during sort. Fuzzy matching is a simple subsequence check across name, image, and short ID (all lowercased).

---

## 5. Message Types and Commands

### 5.1 Message Types

```go
// Connection lifecycle
type ConnOKMsg struct{}                     // Ping succeeded
type ConnErrMsg struct{ Err error }         // Ping failed

// Timer
type TickMsg time.Time                      // Periodic refresh (2s connected, 5s disconnected)

// Docker data
type ContainerListMsg struct {
    Containers []docker.ContainerInfo
    Err        error
}

type StatsMsg struct {                      // Single container stats (unused in current flow)
    ContainerID string
    Stats       docker.StatSnapshot
    Err         error
}

type StatsAllMsg struct {                   // Batch stats for all visible containers
    Stats map[string]docker.StatSnapshot
}

type LogBatchMsg struct {                   // Batch of log lines (flushed every 50ms or 100 lines)
    ContainerID string
    Lines       []docker.LogLine
}

type LogErrMsg struct {                     // Log stream error or cancellation
    ContainerID string
    Err         error
}

type DockerEventMsg struct {                // Container lifecycle event
    Event docker.DockerEvent
}

// Operation results
type ContainerActionMsg struct {
    Action      string                      // "stop", "restart", "delete", "pause", "unpause", "shell"
    ContainerID string
    Name        string
    Err         error                       // shell errors trigger ShellErrInfo dialog
}

type InspectDataMsg struct {                // Parsed inspect data for detail view
    ContainerID string
    Data        *InspectData
    Err         error
}

// UI control
type NotificationMsg struct {               // (defined but dispatched inline)
    Text  string
    Level string
}

type ClearNotificationMsg struct{}          // Auto-dismiss notification after 4s

// Shell error dialog
type ShellErrInfo struct {                  // Displayed when shell exec fails
    ContainerName string
    Err           error
}
```

### 5.2 Command Factories

Each async operation is encapsulated as a `tea.Cmd`:

| Command | Trigger | Returns | Timeout |
|---------|---------|---------|---------|
| `pingDocker` | Init, reconnect tick | `ConnOKMsg` / `ConnErrMsg` | 5s |
| `fetchContainers` | Tick, event, action complete | `ContainerListMsg` | 10s |
| `fetchAllStats` | Tick (for all visible IDs) | `StatsAllMsg` | 3s per container |
| `stopContainer` | Confirm dialog "yes" | `ContainerActionMsg` | 30s |
| `restartContainer` | `r` key | `ContainerActionMsg` | 30s |
| `removeContainer` | Confirm dialog "yes" | `ContainerActionMsg` | 10s |
| `pauseContainer` | `p` key | `ContainerActionMsg` | 10s |
| `tickEvery` | After each tick | `TickMsg` | N/A |
| `clearNotificationAfter` | After action | `ClearNotificationMsg` | 4s |
| `fetchInspectData` | Entering inspect view | `InspectDataMsg` | 10s |
| `listenForEvent` | After ConnOK, after each event | `DockerEventMsg` | blocking |
| `streamLogsCmd` | After opening logs, after each batch | `LogBatchMsg` / `LogErrMsg` | blocking |

### 5.3 Update Dispatch

The root `Update` method dispatches by message type:

1. `tea.WindowSizeMsg` -- updates dimensions
2. `ConnOKMsg` -- marks connected, starts event stream, fetches containers, starts tick
3. `ConnErrMsg` -- marks disconnected, schedules 5s reconnect tick
4. `TickMsg` -- if disconnected: ping; if connected: fetch containers + stats, schedule next tick
5. `ContainerListMsg` -- replaces containers, refilters, resorts, clamps cursor, prunes stats cache
6. `StatsAllMsg` -- merges stats into cache
7. `LogBatchMsg` -- appends lines, trims ring buffer, clamps offset, re-invokes log stream cmd
8. `DockerEventMsg` -- immediate container refresh, re-invokes event listener
9. `ContainerActionMsg` -- sets notification, refreshes containers, schedules notification clear; shell errors set `shellErr` dialog instead
10. `InspectDataMsg` -- stores parsed inspect data for the detail view
11. `tea.KeyMsg` -- dispatched to `handleKey` which routes by dialog state, input mode, and screen

Key dispatch priority: `Ctrl+C` (always quit) > shell error dialog > confirm dialog > command mode > filter input > screen-specific > main screen keys.

---

## 6. Docker Integration

### 6.1 Moby SDK (Split Modules)

The project uses the **new Moby split module layout**, not the older `github.com/docker/docker` monorepo:

- `github.com/moby/moby/client` v0.2.x -- client methods (`ContainerList`, `ContainerStop`, etc.)
- `github.com/moby/moby/api` v1.53.x -- container types (`container.Summary`, `container.StatsResponse`, etc.)

Key API differences from the older `docker/docker` SDK:
- `ContainerList` returns `ContainerListResult{Items: []container.Summary}` (not a raw slice)
- All mutating methods return `*Result` types (the result is typically ignored with `_`)
- Option types live in the `client` package: `client.ContainerStopOptions`, `client.ContainerLogsOptions`, etc.
- Filters use `client.Filters{}.Add("key", "value")` (not a separate `filters` package)
- `Port` is `container.PortSummary`
- `State` is `container.ContainerState` (a named string type, needs `string()` cast)
- `Ping` requires `client.PingOptions{}`

### 6.2 Client Initialization and Socket Discovery

The client does **not** ping at construction time. Instead, `NewClient` creates the SDK client and returns immediately. The `Ping` happens asynchronously via `Init() -> pingDocker()`, allowing the TUI to show a "connecting..." screen gracefully.

**Permission denied handling:** When a `ConnErrMsg` contains "permission denied" in the error string, the model sets `m.permissionDenied = true` and renders a dedicated `viewPermissionDenied()` screen. Unlike generic connection errors, permission denied does **not** auto-retry -- the user must fix permissions and restart. The screen advises running with sudo or adding the user to the "docker" group.

Socket discovery probes known paths in order:

```go
var knownSocketPaths = []string{
    "/var/run/docker.sock",
    "~/.rd/docker.sock",           // Rancher Desktop
    "~/.colima/default/docker.sock", // Colima
    "~/.docker/run/docker.sock",    // Docker Desktop
    "~/.orbstack/run/docker.sock",  // OrbStack
}
```

Priority:
1. `--docker-host` CLI flag (highest)
2. `DOCKER_HOST` environment variable
3. Socket discovery from `knownSocketPaths`
4. `client.FromEnv` fallback

The `ContextName()` method infers the Docker context from the host path (e.g., `.rd/` -> "rancher-desktop").

### 6.3 Stats Collection

Stats are collected as **one-shot batch fetches**, not persistent streams. On each 2-second tick, `fetchAllStats` iterates over all visible container IDs, opens a streaming stats connection for each, reads the first frame, and closes. This avoids the complexity of maintaining persistent stats streams for many containers.

```go
func fetchAllStats(client *docker.Client, ids []string) tea.Cmd {
    return func() tea.Msg {
        results := make(map[string]docker.StatSnapshot)
        for _, id := range ids {
            ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
            ch := make(chan docker.StatSnapshot, 1)
            go func(cid string) { _ = client.StreamStats(ctx, cid, ch) }(id)
            select {
            case stats := <-ch: results[id] = stats
            case <-ctx.Done():
            }
            cancel()
        }
        return StatsAllMsg{Stats: results}
    }
}
```

CPU percentage calculation handles the `OnlineCPUs == 0` edge case by falling back to `len(PercpuUsage)`, then to 1.

### 6.4 Log Streaming

Log streaming uses a **persistent channel pattern**:

1. `startLogStream()` launches a goroutine that calls `client.StreamLogs()` and writes `LogLine` values to a buffered channel (capacity 256).
2. `streamLogsCmd()` reads from the channel, batching lines every 50ms or 100 lines (whichever comes first), and returns a `LogBatchMsg`.
3. After processing each batch, `Update()` re-invokes `streamLogsCmd()` with the **same** channel and context -- no new goroutine is created.
4. Context cancellation stops both the goroutine and the batching command.

TTY vs multiplexed detection: `StreamLogs` inspects `Config.Tty` on the container. TTY containers send raw text (read with `bufio.Scanner`). Non-TTY containers use Docker's 8-byte multiplexed header format (stream type byte + 3 padding + 4-byte big-endian size).

### 6.5 Shell Exec (CLI Handoff)

Shell sessions delegate to `docker exec -it` via the **docker CLI**, not the SDK's exec/hijack API. The TUI hands off the terminal using `tea.ExecProcess()`:

```go
func (m Model) openShell(c *docker.ContainerInfo) (tea.Model, tea.Cmd) {
    cmd := m.client.ExecShell(context.Background(), c.ID)
    return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
        return ContainerActionMsg{Action: "shell", ...}
    })
}
```

The `ExecShell` method constructs a command that tries `/bin/bash`, `/bin/sh`, and `/bin/ash` in order inside the container via a shell one-liner. This avoids the complexity of the SDK's hijacked connection with resize signals and terminal restoration.

When shell exec fails (e.g., distroless or scratch containers with no shell binary), the error is returned as a `ContainerActionMsg` with `Action: "shell"` and a non-nil `Err`. The `Update` handler detects this and sets `m.shellErr` to display a modal error dialog explaining which shells were tried.

**Known limitation:** The `--docker-host` flag is not forwarded to the `docker exec` CLI invocation, so shell sessions may use a different Docker context than the TUI.

### 6.6 Docker Event Subscription

A single persistent goroutine subscribes to container events:

```go
func startEventStream(client *docker.Client) (ch <-chan docker.DockerEvent, cancel context.CancelFunc) {
    ctx, cancelFn := context.WithCancel(context.Background())
    eventCh := make(chan docker.DockerEvent, 64)
    go func() {
        defer close(eventCh)
        _ = client.SubscribeEvents(ctx, eventCh)
    }()
    return eventCh, cancelFn
}
```

`listenForEvent()` reads one event at a time from the channel as a `tea.Cmd`, returning a `DockerEventMsg`. After each event, `Update()` re-invokes `listenForEvent()` to keep listening. This avoids goroutine leaks -- there is exactly one persistent goroutine for the event stream.

**Not yet implemented:** Event debouncing. A `docker-compose up` can produce dozens of events in rapid succession, each triggering a `ContainerList` API call. A coalesce window (e.g., 200ms) would reduce this to a single refresh.

---

## 7. UI Architecture

### 7.1 Single View with Overlays

The UI follows the UX spec's "one screen, zero tabs" principle. There is a single main container list view with full-screen overlays for logs, inspect, and help. No tab bar, no split panels.

### 7.2 Screens

| Screen | Enum | Entry | Exit |
|--------|------|-------|------|
| Main (container list) | `ScreenMain` | Default, `Esc` from overlays | `q`, `Ctrl+C` |
| Log viewer | `ScreenLogs` | `l` on container | `Esc`, `q` |
| Container inspect | `ScreenInspect` | `Enter` on container | `Esc`, `q` |
| Help overlay | `ScreenHelp` | `?` | `Esc`, `?`, `q` |
| Disconnected | (not a Screen enum; checked via `m.connected`) | Startup/disconnect | Auto-transitions on reconnect |
| Permission denied | (sub-case of disconnected; checked via `m.permissionDenied`) | Socket permission error | `q` only (no auto-retry) |

**Modal overlays** (rendered on top of the main view):

| Overlay | Trigger | Dismiss |
|---------|---------|---------|
| Confirm dialog | `x` (stop), `d` (delete) | `y`/`Enter` confirms, `n`/`Esc` cancels |
| Shell error dialog | Shell exec fails (no shell in container) | `Enter`/`Esc` dismisses |

All rendering is done in `model.go` via `View()` dispatching to `viewMain()`, `viewLogs()`, `viewInspect()`, `viewHelp()`, `viewDisconnected()`, or `viewPermissionDenied()`. Modal overlays are composited via `overlayConfirm()` and `overlayShellErr()` which replace lines on top of the rendered main view.

### 7.3 Main Screen Layout

```
+----------------------------------------------------------------------+
| DOCKER TUI       ctx: rancher-desktop     Containers: 7 running      |
|----------------------------------------------------------------------|
|  NAME              IMAGE            STATUS     UPTIME  PORTS  CPU MEM|
|> api-server        myapp:latest     running    3h      8080   2% 128M|
|  postgres-db       postgres:16      running    3h      5432   1%  64M|
|  ...                                                                 |
|----------------------------------------------------------------------|
| <l>Logs <s>Shell <x>Stop <r>Restart <d>Delete </>Filter <?>Help     |
+----------------------------------------------------------------------+
```

**Header (1 line):** Title left, Docker context center, container count (or notification) right.

**Column header (1 line):** Active sort column marked with `^` (ascending) or `v` (descending).

**Table area (height - 3 lines):** Virtual scrolling -- only visible rows rendered. Cursor `>` on selected row with reverse-video highlight.

**Footer (1 line):** Hint bar with action shortcuts. When filtering, replaced by the filter text input. When command mode is active, replaced by the command input (`:` prompt). When filter is locked, shows filter text with result count ("showing X of Y").

### 7.4 Responsive Columns

| Terminal Width | Visible Columns |
|---------------|----------------|
| >= 120 | NAME, IMAGE, STATUS, UPTIME, PORTS, CPU, MEM |
| >= 100 | NAME, IMAGE, STATUS, UPTIME, PORTS |
| >= 80 | NAME, IMAGE, STATUS, UPTIME |
| < 80 | NAME, IMAGE, STATUS |

NAME and IMAGE are flex columns splitting remaining space equally. ID column is toggled separately with `i`.

### 7.5 Confirm Dialog

Destructive actions (stop, delete) show a centered overlay dialog on top of the main view. The table content is rendered first, then the dialog is overlaid by replacing lines at the vertical center. `y`/`Enter` confirms, `n`/`Esc` cancels.

### 7.6 Shell Error Dialog

When a shell exec fails (typically because the container has no shell -- distroless/scratch images), a modal error dialog is displayed listing the shells that were tried (`/bin/bash`, `/bin/sh`, `/bin/ash`). The dialog is rendered via `overlayShellErr()` using the same overlay technique as the confirm dialog. Dismissed with `Enter` or `Esc`.

### 7.7 Notifications

Transient notifications appear in the header area (replacing the container count) and auto-dismiss after 4 seconds via `ClearNotificationMsg`. Color-coded: green for success, red for error, yellow for info.

---

## 8. Key Bindings

### 8.1 Main View

| Key | Action |
|-----|--------|
| `j` / `Down` | Move cursor down |
| `k` / `Up` | Move cursor up |
| `g` / `Home` | Jump to first row |
| `G` / `End` | Jump to last row |
| `Ctrl-d` | Page down (half screen) |
| `Ctrl-u` | Page up (half screen) |
| `Enter` | Inspect container |
| `l` | View logs |
| `s` | Shell into container |
| `x` | Stop container (with confirmation) |
| `r` | Restart container |
| `d` | Delete container (with confirmation) |
| `p` | Pause/unpause container |
| `a` | Toggle show all/running containers |
| `i` | Toggle ID column |
| `1`-`6` | Sort by column (press again to reverse) |
| `/` | Open filter input |
| `:` | Open command mode |
| `?` | Help overlay |
| `q` | Quit |
| `Ctrl+C` | Quit (from any screen) |
| `Esc` | Clear filter (if active) |

### 8.2 Log Viewer

| Key | Action |
|-----|--------|
| `j` / `Down` | Scroll down (disables follow) |
| `k` / `Up` | Scroll up (disables follow) |
| `g` / `Home` | Scroll to top (disables follow) |
| `G` / `End` | Scroll to bottom (enables follow) |
| `Ctrl-d` | Page down (disables follow) |
| `Ctrl-u` | Page up (disables follow) |
| `f` | Toggle follow mode |
| `w` | Toggle line wrap |
| `t` | Toggle timestamp display |
| `/` | Open search input |
| `n` | Jump to next search match |
| `N` | Jump to previous search match |
| `Esc` | Clear search (if active), else return to main |
| `q` | Return to main view |

### 8.3 Command Mode

Entered with `:` from the main view. A text input appears in the footer with a `:` prompt.

| Key | Action |
|-----|--------|
| `Tab` | Auto-complete command (or sort column argument) |
| `Enter` | Execute command |
| `Esc` | Cancel command mode |

**Available commands:**

| Command | Effect |
|---------|--------|
| `:q` / `:quit` | Quit the application |
| `:filter <text>` | Set filter to `<text>` (empty text clears filter) |
| `:sort <column>` | Sort by column (name, image, status, cpu, mem, uptime) |
| `:all` | Toggle show all/running containers |

Tab auto-complete works for command names and for `:sort` column arguments.

### 8.4 Inspect View

| Key | Action |
|-----|--------|
| `j` / `Down` | Scroll down |
| `k` / `Up` | Scroll up |
| `g` / `Home` | Scroll to top |
| `G` / `End` | Scroll to bottom |
| `Ctrl-d` | Page down |
| `Ctrl-u` | Page up |
| `Ctrl-s` | Toggle secret/env var visibility |
| `l` | View logs (of this container) |
| `s` | Shell into this container |
| `x` | Stop this container (confirm) |
| `r` | Restart this container |
| `Esc` / `q` | Return to main view |

### 8.5 Confirm Dialog

| Key | Action |
|-----|--------|
| `y` / `Enter` | Confirm action |
| `n` / `Esc` | Cancel |

### 8.6 Shell Error Dialog

| Key | Action |
|-----|--------|
| `Enter` / `Esc` | Dismiss dialog |

---

## 9. Build & Distribution

### 9.1 Build

```makefile
BINARY_NAME := docker-tui
LDFLAGS := -s -w \
    -X github.com/k3vur/tug/internal/version.Version=$(VERSION) \
    -X github.com/k3vur/tug/internal/version.Commit=$(COMMIT) \
    -X github.com/k3vur/tug/internal/version.Date=$(DATE)

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY_NAME) .
```

Available make targets: `build`, `run`, `clean`, `test`, `lint`, `fmt`, `vet`, `check` (fmt + vet + lint + test).

### 9.2 Entry Point

`main.go` parses two flags (`--docker-host`, `--version`), creates a `docker.Client`, and runs a `tea.Program` with alt screen and mouse cell motion enabled.

---

## 10. Testing Strategy

### 10.1 Current Tests

Tests use **stdlib `testing` only** (no external test frameworks). All tests are **same-package** (white-box) and run without a Docker daemon.

| File | Tests |
|------|-------|
| `internal/app/model_test.go` | `formatBytes`, `formatDuration`, `fuzzyMatch`, `titleCase` |
| `internal/docker/containers_test.go` | `formatPorts`, `shortenImage` |
| `internal/docker/stats_test.go` | `calculateCPUPercent`, `calculateMemPercent` |

All tests are table-driven. Run with `make test` or `go test ./... -race`.

### 10.2 Not Yet Implemented

- Docker client mock / `ContainerBackend` interface for unit testing SDK interactions
- Integration tests with real Docker daemon
- View snapshot tests
- Terminal interaction tests with `teatest`

---

## 11. Concurrency Patterns

### 11.1 Persistent Goroutines

Two long-lived goroutine patterns avoid goroutine leaks:

**Event stream:** `startEventStream()` creates one goroutine + buffered channel (64). The goroutine runs `SubscribeEvents()` which blocks on the Docker event API. `listenForEvent()` reads one event at a time as a `tea.Cmd`. Context cancellation from `eventCancel` shuts down both.

**Log stream:** `startLogStream()` creates one goroutine + buffered channel (256). The goroutine runs `StreamLogs()` which blocks on the Docker log API. `streamLogsCmd()` batches from the channel. Context cancellation from `logCancel` shuts down both.

### 11.2 Stats Collection

Stats fetching runs sequentially through all visible container IDs within a single `tea.Cmd` goroutine. Each container gets a 3-second timeout. This is simple but could be slow with many containers. A parallel fan-out with `sync.WaitGroup` would improve throughput.

### 11.3 Context Management

Every Docker API call uses `context.WithTimeout`:
- Ping: 5s
- Container list: 10s
- Stop/restart: 30s
- Remove/pause/unpause: 10s
- Stats: 3s per container
- Logs: cancelled when leaving log screen
- Events: cancelled on program exit

---

## 12. Architectural Risks and Known Limitations

### 12.1 Known Issues

| Issue | Impact | Notes |
|-------|--------|-------|
| `--docker-host` not forwarded to shell exec | Shell may use wrong daemon | The `docker exec` CLI reads its own config |
| No event debouncing | Extra API calls during `docker-compose up` | Each event triggers a full container list refresh |
| Sequential stats collection | Slow with many containers | Could be parallelized |
| No `NO_COLOR` / `TERM=dumb` support | Inaccessible in monochrome terminals | Should disable colors |

### 12.2 Memory Profile

| Component | Budget | Strategy |
|-----------|--------|----------|
| Container list | ~1 MB | Slice of structs, replaced each refresh |
| Filtered list | ~1 MB | Copy of container list |
| Stats cache | ~100 KB | Map of latest snapshot per container |
| Log buffer | ~5 MB max | 10K lines * ~500 bytes |
| UI strings | ~1 MB | Rebuilt each frame, GC'd immediately |

Total expected: 10-15 MB typical, up to ~20 MB with full log buffer.

---

## 13. References

- [Bubble Tea Framework](https://github.com/charmbracelet/bubbletea) -- Go TUI framework using the Elm Architecture
- [Bubbles Components](https://github.com/charmbracelet/bubbles) -- Pre-built TUI components
- [Lip Gloss](https://github.com/charmbracelet/lipgloss) -- Style definitions for terminal rendering
- [Moby SDK (client)](https://pkg.go.dev/github.com/moby/moby/client) -- Docker client library (split modules)
- [Moby SDK (API types)](https://pkg.go.dev/github.com/moby/moby/api) -- Docker API type definitions
- [lazydocker](https://github.com/jesseduffield/lazydocker) -- Go TUI for Docker (architectural reference)
- [k9s](https://github.com/derailed/k9s) -- Go TUI for Kubernetes (UX reference)
