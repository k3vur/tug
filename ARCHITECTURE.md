# Docker TUI -- Technical Architecture Document

## 1. Language & Framework Recommendation

### Evaluation Matrix

| Criterion                  | Go + Bubble Tea        | Rust + Ratatui           | Python + Textual       |
|----------------------------|------------------------|--------------------------|------------------------|
| Docker ecosystem fit       | Native SDK, same lang  | Bindings exist (bollard) | docker-py SDK          |
| Binary distribution        | Single static binary   | Single static binary     | Requires Python runtime|
| Development speed          | Fast                   | Slower (borrow checker)  | Fastest prototyping    |
| Concurrency model          | Goroutines (excellent) | async/tokio (excellent)  | asyncio (adequate)     |
| Terminal compatibility     | Excellent (Lip Gloss)  | Excellent (crossterm)    | Good (Rich)            |
| Existing precedent         | lazydocker, k9s        | gitui                    | None notable           |
| Component ecosystem        | Bubbles (rich)         | Growing                  | Rich built-in widgets  |
| Memory footprint           | Low (~10-20 MB)        | Lowest (~5-10 MB)        | Higher (~50+ MB)       |
| Startup time               | ~10 ms                 | ~5 ms                    | ~500 ms+               |

### Recommendation: Go with Bubble Tea

**Primary justification:**

1. **Docker is written in Go.** The official Docker Engine SDK (`github.com/docker/docker/client`) is a first-class Go library. There are no serialization boundaries, no FFI overhead, and no API version mismatch risks. The SDK provides typed access to every Docker API endpoint including `ContainerList`, `ContainerStats`, `ContainerLogs`, `ContainerExecCreate`, `ContainerExecAttach`, and the real-time `Events` stream.

2. **Proven at scale.** Both [lazydocker](https://github.com/jesseduffield/lazydocker) and [k9s](https://github.com/derailed/k9s) demonstrate that Go TUIs work at production quality for container management. We are not pioneering uncharted territory.

3. **Concurrency is trivial.** Goroutines and channels map directly to the problem: one goroutine polls stats, another streams logs, another listens for Docker events, another handles keyboard input. The Bubble Tea framework's `Cmd` and `Msg` system provides a clean abstraction over this concurrency.

4. **Distribution is frictionless.** `go build` produces a single statically-linked binary with zero runtime dependencies. Cross-compilation to linux/amd64, linux/arm64, darwin/amd64, darwin/arm64 is a single `GOOS`/`GOARCH` flag. GoReleaser automates the entire release pipeline including Homebrew taps.

5. **The Charm ecosystem is mature.** Bubble Tea (MVU architecture), Bubbles (table, list, viewport, spinner, text input), and Lip Gloss (styling) provide a complete, well-tested component library with over 25k GitHub stars combined.

**Why not Rust:** Ratatui is excellent, but the Docker SDK situation is weaker (the `bollard` crate is community-maintained and lags the API), and development velocity would be 30-50% slower for equivalent features. The marginal memory savings (5 MB vs 15 MB) do not justify this for a desktop tool.

**Why not Python:** Textual produces attractive UIs, but requiring a Python runtime makes distribution painful (venvs, pip, version conflicts). Startup time is an order of magnitude slower. The `docker-py` SDK is adequate but not as tightly integrated as Go's.

---

## 2. Core Framework Stack

| Role              | Package                                              | Version   |
|-------------------|------------------------------------------------------|-----------|
| TUI framework     | `github.com/charmbracelet/bubbletea`                 | v2.x      |
| UI components     | `github.com/charmbracelet/bubbles`                   | latest    |
| Styling           | `github.com/charmbracelet/lipgloss`                  | v2.x      |
| Docker SDK        | `github.com/docker/docker/client`                    | v27.x+    |
| Configuration     | `github.com/spf13/viper`                             | v1.x      |
| Logging (debug)   | `github.com/charmbracelet/log`                       | v0.4+     |
| Release tooling   | `goreleaser/goreleaser`                              | v2.x      |

---

## 3. Application Architecture

### 3.1 High-Level Architecture

```
+------------------------------------------------------------+
|                     Bubble Tea Runtime                      |
|                                                             |
|  +-----------+    +------------+    +--------------------+  |
|  | KeyMsg    |    | TickMsg    |    | DockerEventMsg     |  |
|  | MouseMsg  |    | StatsMsg   |    | LogLineMsg         |  |
|  | ResizeMsg |    |            |    | ContainerListMsg   |  |
|  +-----------+    +------------+    +--------------------+  |
|        |                |                    |              |
|        +-------+--------+--------------------+              |
|                |                                            |
|                v                                            |
|        +---------------+                                    |
|        |   Update()    |  <-- pure state transitions        |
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
|                  Docker Daemon (via SDK)                    |
|   unix:///var/run/docker.sock  or  tcp://host:2376         |
+------------------------------------------------------------+
```

### 3.2 Model-View-Update (MVU) Flow

Bubble Tea enforces the Elm Architecture:

1. **Model** -- A struct holding all application state (container list, selected index, active panel, log buffer, stats cache, modal state).
2. **Update** -- Receives a `Msg`, returns a new `Model` and optionally a `Cmd` (an async side-effect that will produce a future `Msg`).
3. **View** -- A pure function from `Model` to `string`. No side effects. Called after every `Update`.

This architecture guarantees that the UI is always a direct reflection of the current state, eliminating an entire class of rendering bugs.

### 3.3 Module / Package Structure

```
docker-tui/
|-- main.go                     # Entry point: parse flags, create tea.Program
|-- go.mod
|-- go.sum
|
|-- internal/
|   |-- app/
|   |   |-- model.go            # Root Model struct, Init(), Update(), View()
|   |   |-- messages.go         # All Msg type definitions
|   |   |-- commands.go         # All Cmd factories (async operations)
|   |   |-- keymap.go           # Key binding definitions and help text
|   |
|   |-- docker/
|   |   |-- client.go           # Docker client wrapper (connect, negotiate API)
|   |   |-- containers.go       # List, inspect, stop, restart, remove
|   |   |-- stats.go            # Stats streaming and parsing
|   |   |-- logs.go             # Log streaming with ring buffer
|   |   |-- exec.go             # Exec session creation and PTY management
|   |   |-- events.go           # Docker event subscription
|   |   |-- types.go            # Domain types (ContainerInfo, StatSnapshot)
|   |
|   |-- ui/
|   |   |-- layout.go           # Top-level layout (panels, splits, focus)
|   |   |-- container_list.go   # Container table panel (Bubbles table)
|   |   |-- container_detail.go # Detail/inspect panel
|   |   |-- log_viewer.go       # Log viewport with search
|   |   |-- stats_panel.go      # CPU/memory bar charts
|   |   |-- help_panel.go       # Key binding help overlay
|   |   |-- confirm_dialog.go   # Confirmation modal (stop/remove)
|   |   |-- exec_panel.go       # Embedded terminal for exec
|   |   |-- statusbar.go        # Bottom status bar
|   |   |-- styles.go           # Lip Gloss style definitions
|   |   |-- theme.go            # Theme configuration (colors, borders)
|   |
|   |-- config/
|   |   |-- config.go           # Config loading, defaults, validation
|   |   |-- types.go            # Config struct definitions
|   |
|   |-- version/
|       |-- version.go          # Build-time version info (ldflags)
|
|-- config/
|   |-- default.yaml            # Embedded default configuration
|
|-- .goreleaser.yaml            # GoReleaser configuration
|-- Makefile                    # Build, test, lint targets
|-- .github/
    |-- workflows/
        |-- ci.yml              # CI pipeline
        |-- release.yml         # Release pipeline
```

---

## 4. State Management

### 4.1 Root Model

```go
type Model struct {
    // Docker connection
    dockerClient *docker.Client
    connected    bool
    apiVersion   string

    // Container data
    containers   []docker.ContainerInfo   // current container list
    statsCache   map[string]docker.StatSnapshot // container ID -> latest stats
    selectedID   string                   // currently selected container ID
    filterText   string                   // filter/search string
    showStopped  bool                     // toggle: show stopped containers

    // UI state
    activePanel  Panel                    // which panel has focus
    screenMode   ScreenMode              // normal / half / fullscreen
    width        int                      // terminal width
    height       int                      // terminal height

    // Sub-models (Bubbles components)
    containerTable  table.Model
    logViewport     viewport.Model
    helpOverlay     help.Model
    filterInput     textinput.Model
    confirmDialog   *ConfirmDialog

    // Log streaming
    logBuffer    *RingBuffer              // bounded log buffer per container
    logStreaming bool                     // is log stream active
    logContainerID string                 // which container's logs are shown

    // Exec state
    execActive   bool
    execSession  *docker.ExecSession

    // Timers
    lastRefresh  time.Time

    // Error state
    lastError    error
}
```

### 4.2 State Synchronization Strategy

Container state is kept in sync through three complementary mechanisms:

1. **Periodic polling (primary):** A `tea.Tick` command fires every 2 seconds, triggering a `ContainerList` API call. The resulting `ContainerListMsg` replaces the entire container slice in the model. This is the baseline synchronization mechanism.

2. **Docker event stream (reactive):** A long-running goroutine subscribes to `client.Events()` and forwards `start`, `stop`, `die`, `destroy`, `create` events as `DockerEventMsg` values into the Bubble Tea runtime. On receiving such a message, the app immediately triggers a refresh rather than waiting for the next tick. This provides sub-second responsiveness.

3. **Stats streaming (per-container):** When a container is selected, a dedicated goroutine calls `client.ContainerStats(ctx, id, true)` with `stream=true` and decodes JSON stats frames, sending each as a `StatsMsg`. The stats cache is updated on each message. The stream is cancelled (via context) when the user selects a different container.

```
Docker Daemon
    |
    |--- Events channel ---------> DockerEventMsg --> Update() --> immediate refresh
    |
    |--- ContainerList (poll) ---> ContainerListMsg --> Update() --> replace list
    |
    |--- ContainerStats (stream) -> StatsMsg --> Update() --> update stats cache
    |
    |--- ContainerLogs (stream) --> LogLineMsg --> Update() --> append to ring buffer
```

### 4.3 Ring Buffer for Logs

Logs are stored in a fixed-capacity ring buffer (default 10,000 lines) per container. This prevents unbounded memory growth from chatty containers. The ring buffer is implemented as a circular slice with head/tail pointers.

```go
type RingBuffer struct {
    lines    []string
    capacity int
    head     int
    tail     int
    count    int
    mu       sync.Mutex
}
```

When the user switches to a different container's logs, the current log stream is cancelled and a new one is started. The ring buffer for the previous container is retained in a small LRU cache (default: 5 containers) so switching back does not require re-fetching.

---

## 5. Event Handling Architecture

### 5.1 Message Types

```go
// User input (handled by Bubble Tea automatically)
// tea.KeyMsg, tea.MouseMsg, tea.WindowSizeMsg

// Timer ticks
type TickMsg time.Time

// Docker data messages
type ContainerListMsg struct {
    Containers []docker.ContainerInfo
    Err        error
}

type StatsMsg struct {
    ContainerID string
    Stats       docker.StatSnapshot
    Err         error
}

type LogLineMsg struct {
    ContainerID string
    Line        string
    Stream      string // "stdout" or "stderr"
}

type DockerEventMsg struct {
    Action      string // "start", "stop", "die", etc.
    ContainerID string
    Attributes  map[string]string
}

// Operation results
type ContainerActionMsg struct {
    Action      string // "stop", "restart", "remove"
    ContainerID string
    Err         error
}

// Exec messages
type ExecOutputMsg struct {
    Data []byte
}

type ExecExitMsg struct {
    ExitCode int
}
```

### 5.2 Command Factories

Each async operation is encapsulated as a `tea.Cmd` factory:

```go
func fetchContainers(client *docker.Client, showStopped bool) tea.Cmd {
    return func() tea.Msg {
        containers, err := client.ListContainers(context.Background(), showStopped)
        return ContainerListMsg{Containers: containers, Err: err}
    }
}

func streamStats(client *docker.Client, containerID string) tea.Cmd {
    return func() tea.Msg {
        // This returns the first stats frame.
        // Subsequent frames are sent via a subscription (tea.Sub).
        stats, err := client.GetStats(context.Background(), containerID)
        return StatsMsg{ContainerID: containerID, Stats: stats, Err: err}
    }
}

func stopContainer(client *docker.Client, containerID string, timeout int) tea.Cmd {
    return func() tea.Msg {
        err := client.StopContainer(context.Background(), containerID, timeout)
        return ContainerActionMsg{Action: "stop", ContainerID: containerID, Err: err}
    }
}

func tickEvery(d time.Duration) tea.Cmd {
    return tea.Tick(d, func(t time.Time) tea.Msg {
        return TickMsg(t)
    })
}
```

### 5.3 Update Dispatch

The root `Update` function acts as a dispatcher:

```go
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    var cmds []tea.Cmd

    switch msg := msg.(type) {

    case tea.KeyMsg:
        // If exec is active, forward all keys to exec
        if m.execActive {
            return m.handleExecKey(msg)
        }
        // If filter input is focused, forward to text input
        if m.filterInput.Focused() {
            return m.handleFilterKey(msg)
        }
        // Global key handling
        return m.handleGlobalKey(msg)

    case tea.WindowSizeMsg:
        m.width = msg.Width
        m.height = msg.Height
        m = m.recalculateLayout()
        return m, nil

    case TickMsg:
        cmds = append(cmds, fetchContainers(m.dockerClient, m.showStopped))
        cmds = append(cmds, tickEvery(2*time.Second))
        return m, tea.Batch(cmds...)

    case ContainerListMsg:
        if msg.Err != nil {
            m.lastError = msg.Err
            return m, nil
        }
        m.containers = msg.Containers
        m = m.syncTableRows()
        return m, nil

    case StatsMsg:
        if msg.Err == nil {
            m.statsCache[msg.ContainerID] = msg.Stats
        }
        return m, nil

    case LogLineMsg:
        if msg.ContainerID == m.logContainerID {
            m.logBuffer.Append(msg.Line)
            m.logViewport.SetContent(m.logBuffer.String())
            m.logViewport.GotoBottom()
        }
        return m, nil

    case DockerEventMsg:
        // Immediately refresh container list on relevant events
        cmds = append(cmds, fetchContainers(m.dockerClient, m.showStopped))
        return m, tea.Batch(cmds...)

    case ContainerActionMsg:
        if msg.Err != nil {
            m.lastError = msg.Err
        }
        // Refresh after action
        cmds = append(cmds, fetchContainers(m.dockerClient, m.showStopped))
        return m, tea.Batch(cmds...)
    }

    return m, nil
}
```

---

## 6. Docker Integration

### 6.1 SDK vs CLI Shelling Out

| Aspect                | Docker Go SDK                  | Shelling out to `docker` CLI      |
|-----------------------|--------------------------------|-----------------------------------|
| Performance           | Direct API calls, no fork/exec | Fork+exec per command             |
| Structured data       | Typed Go structs               | Parse text/JSON output            |
| Streaming             | Native io.ReadCloser           | Pipe stdout, fragile              |
| Exec/PTY              | HijackedResponse with raw conn | `docker exec -it` (needs real TTY)|
| Error handling        | Typed errors, status codes     | Parse stderr strings              |
| Docker socket access  | Direct                         | Via CLI binary                    |
| API version compat    | Auto-negotiation               | Depends on installed CLI version  |
| Dependency            | Compiled in                    | Requires `docker` CLI on PATH     |

**Decision: Use the Docker Go SDK exclusively.** The advantages are overwhelming for a TUI that needs streaming, structured data, and exec sessions. The CLI approach is only preferable for one-off scripts.

### 6.2 Client Initialization

```go
package docker

import (
    "context"
    "github.com/docker/docker/client"
)

type Client struct {
    api        *client.Client
    apiVersion string
}

func NewClient(host string) (*Client, error) {
    opts := []client.Opt{
        client.FromEnv,                  // respect DOCKER_HOST, DOCKER_TLS_VERIFY, etc.
        client.WithAPIVersionNegotiation(), // auto-negotiate API version
    }
    if host != "" {
        opts = append(opts, client.WithHost(host))
    }

    api, err := client.NewClientWithOpts(opts...)
    if err != nil {
        return nil, fmt.Errorf("docker client init: %w", err)
    }

    // Ping to verify connectivity
    ping, err := api.Ping(context.Background())
    if err != nil {
        return nil, fmt.Errorf("docker ping failed: %w", err)
    }

    return &Client{
        api:        api,
        apiVersion: ping.APIVersion,
    }, nil
}
```

Key points:
- `client.WithAPIVersionNegotiation()` automatically downgrades the API version to match the daemon. This eliminates version mismatch errors.
- `client.FromEnv` respects `DOCKER_HOST` (for remote daemons), `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`.
- The `Ping` call at init time provides a fast-fail if the daemon is unreachable.

### 6.3 Container Stats Streaming

```go
func (c *Client) StreamStats(ctx context.Context, containerID string, ch chan<- StatSnapshot) error {
    resp, err := c.api.ContainerStats(ctx, containerID, true) // stream=true
    if err != nil {
        return err
    }
    defer resp.Body.Close()

    decoder := json.NewDecoder(resp.Body)
    for {
        var stats container.StatsResponse
        if err := decoder.Decode(&stats); err != nil {
            if ctx.Err() != nil {
                return nil // context cancelled, normal shutdown
            }
            return err
        }

        snapshot := StatSnapshot{
            CPUPercent: calculateCPUPercent(&stats),
            MemUsage:   stats.MemoryStats.Usage,
            MemLimit:   stats.MemoryStats.Limit,
            MemPercent: float64(stats.MemoryStats.Usage) / float64(stats.MemoryStats.Limit) * 100,
            NetRx:      sumNetworkRx(&stats),
            NetTx:      sumNetworkTx(&stats),
            BlockRead:  sumBlockRead(&stats),
            BlockWrite: sumBlockWrite(&stats),
            PIDs:       stats.PidsStats.Current,
            Timestamp:  stats.Read,
        }

        select {
        case ch <- snapshot:
        case <-ctx.Done():
            return nil
        }
    }
}

func calculateCPUPercent(stats *container.StatsResponse) float64 {
    cpuDelta := float64(stats.CPUStats.CPUUsage.TotalUsage - stats.PreCPUStats.CPUUsage.TotalUsage)
    systemDelta := float64(stats.CPUStats.SystemUsage - stats.PreCPUStats.SystemUsage)
    if systemDelta > 0 && cpuDelta > 0 {
        return (cpuDelta / systemDelta) * float64(stats.CPUStats.OnlineCPUs) * 100.0
    }
    return 0.0
}
```

### 6.4 Log Streaming

```go
func (c *Client) StreamLogs(ctx context.Context, containerID string, ch chan<- LogLine) error {
    opts := container.LogsOptions{
        ShowStdout: true,
        ShowStderr: true,
        Follow:     true,
        Tail:       "200",       // start with last 200 lines
        Timestamps: true,
    }

    reader, err := c.api.ContainerLogs(ctx, containerID, opts)
    if err != nil {
        return err
    }
    defer reader.Close()

    // Use stdcopy to demultiplex stdout/stderr
    // For TTY containers, read directly
    inspect, err := c.api.ContainerInspect(ctx, containerID)
    if err != nil {
        return err
    }

    if inspect.Config.Tty {
        scanner := bufio.NewScanner(reader)
        for scanner.Scan() {
            select {
            case ch <- LogLine{Stream: "stdout", Line: scanner.Text()}:
            case <-ctx.Done():
                return nil
            }
        }
    } else {
        // Demultiplex using Docker's stdcopy
        stdoutPipe, stderrPipe := demuxDockerStream(reader)
        // Read from both pipes, tag with stream name, send to channel
        // (implementation uses two goroutines + sync.WaitGroup)
    }
    return nil
}
```

### 6.5 Exec Session (Shell Into Container)

```go
func (c *Client) CreateExecSession(ctx context.Context, containerID string, shell string) (*ExecSession, error) {
    if shell == "" {
        shell = detectShell(ctx, c.api, containerID) // try /bin/bash, fallback /bin/sh
    }

    execConfig := container.ExecOptions{
        AttachStdin:  true,
        AttachStdout: true,
        AttachStderr: true,
        Tty:          true,
        Cmd:          []string{shell},
    }

    execResp, err := c.api.ContainerExecCreate(ctx, containerID, execConfig)
    if err != nil {
        return nil, err
    }

    hijacked, err := c.api.ContainerExecAttach(ctx, execResp.ID, container.ExecAttachOptions{
        Tty: true,
    })
    if err != nil {
        return nil, err
    }

    return &ExecSession{
        ID:       execResp.ID,
        Conn:     hijacked,
        // The TUI will temporarily exit alt-screen and hand over the terminal
        // to this exec session, similar to how vim handles sub-shells.
    }, nil
}
```

**Exec UX strategy:** When the user presses `E` to exec into a container, the TUI will:
1. Suspend the Bubble Tea program (`tea.Suspend`).
2. Execute the shell session in the foreground terminal.
3. When the exec session exits, resume the Bubble Tea program.

This avoids the complexity of embedding a terminal emulator within the TUI. It is the same approach used by lazydocker and k9s.

### 6.6 Docker Event Subscription

```go
func (c *Client) SubscribeEvents(ctx context.Context, ch chan<- DockerEvent) error {
    eventCh, errCh := c.api.Events(ctx, events.ListOptions{
        Filters: filters.NewArgs(
            filters.Arg("type", "container"),
        ),
    })

    for {
        select {
        case event := <-eventCh:
            ch <- DockerEvent{
                Action:      string(event.Action),
                ContainerID: event.Actor.ID,
                Attributes:  event.Actor.Attributes,
                Timestamp:   time.Unix(event.Time, event.TimeNano),
            }
        case err := <-errCh:
            if ctx.Err() != nil {
                return nil
            }
            return err
        case <-ctx.Done():
            return nil
        }
    }
}
```

### 6.7 Docker Socket Permissions

The application connects to the Docker daemon via:
1. **Unix socket** (default): `/var/run/docker.sock` -- requires the user to be in the `docker` group or run with `sudo`.
2. **TCP** (remote): `tcp://host:2376` -- set via `DOCKER_HOST` env var.
3. **SSH** (tunneled): `ssh://user@host` -- supported by the Docker SDK.

The application should:
- Detect the connection method from environment and config.
- On startup, attempt to `Ping` the daemon and display a clear error message if permission is denied, including the remediation command (`sudo usermod -aG docker $USER`).
- Support TLS configuration for remote daemons via `DOCKER_TLS_VERIFY` and `DOCKER_CERT_PATH`.

---

## 7. Data Flow

### 7.1 Render Cycle

```
User presses key
    |
    v
tea.KeyMsg dispatched to Update()
    |
    v
Update() modifies Model, returns new Model + optional Cmd
    |
    v
Bubble Tea calls View() on new Model
    |
    v
View() builds string from current Model state
    |
    v
Bubble Tea diffs previous frame, writes only changed bytes to terminal
    |
    (frame rate limiter: max 60 FPS)
```

### 7.2 Preventing Flicker

Bubble Tea's renderer already handles flicker prevention through:

1. **Differential rendering:** Only changed regions are rewritten. The framework maintains the previous frame and computes a minimal set of ANSI escape sequences to update the terminal.
2. **Frame rate limiting:** The renderer enforces a maximum frame rate (configurable, default ~60 FPS). Multiple rapid `Update` calls within a single frame are batched -- `View()` is called only once at the end.
3. **Alternate screen buffer:** The application runs in the terminal's alternate screen (`tea.WithAltScreen()`), which prevents scroll-back interference.

### 7.3 Debouncing and Batching

| Source           | Frequency          | Strategy                                    |
|------------------|--------------------|---------------------------------------------|
| Container list   | Every 2 seconds    | Full replacement on tick                    |
| Docker events    | Bursty             | Debounce: coalesce events within 200ms      |
| Stats stream     | ~1/sec per container| Direct update to stats cache               |
| Log stream       | Highly variable    | Batch: accumulate lines, flush every 50ms   |
| Key input        | Human speed        | No debouncing needed                        |
| Window resize    | Bursty             | Handled per-event (Bubble Tea debounces)    |

For Docker events specifically, the debounce implementation:

```go
func debounceDockerEvents(incoming <-chan DockerEvent, out chan<- DockerEventMsg, window time.Duration) {
    var timer *time.Timer
    for event := range incoming {
        if timer != nil {
            timer.Stop()
        }
        timer = time.AfterFunc(window, func() {
            out <- DockerEventMsg{Action: "batch-refresh"}
        })
    }
}
```

This prevents a `docker-compose up` (which produces dozens of events in rapid succession) from triggering dozens of `ContainerList` API calls.

---

## 8. UI Layout

### 8.1 Screen Modes

```
NORMAL MODE (default):
+-----------------------------------------------+
| [1]Containers [2]Images [3]Volumes [4]Networks |  <- tab bar
+-------------------+---------------------------+
|                   |                           |
| Container List    |  Detail Panel             |
| (table)           |  [Logs] [Stats] [Inspect] |
|                   |                           |
|                   |                           |
|                   |                           |
+-------------------+---------------------------+
| Status: Connected to docker v27.3 | 12 containers | CPU: 23% |
+-----------------------------------------------+

FULLSCREEN MODE (toggle with +):
+-----------------------------------------------+
| Container List (full width, full height)       |
|                                                |
|                                                |
+-----------------------------------------------+

HALF MODE:
+-----------------------------------------------+
| Container List (top half)                      |
+-----------------------------------------------+
| Detail Panel (bottom half)                     |
+-----------------------------------------------+
```

### 8.2 Container Table Columns

```
NAME            | IMAGE                  | STATUS    | CPU   | MEM       | PORTS          | ID
my-web-app      | nginx:1.25             | Up 3h     | 2.3%  | 45/512 MB | 80->8080       | a1b2c3d4
my-postgres     | postgres:16            | Up 3h     | 0.5%  | 120/1 GB  | 5432->5432     | e5f6g7h8
```

Columns are sortable (press `s` to cycle sort field). The list supports fuzzy filtering (press `/`).

---

## 9. Key Bindings

```
Global:
  q / Ctrl+C       Quit
  1-4               Switch to tab (Containers, Images, Volumes, Networks)
  ?                 Toggle help overlay
  + / -             Cycle screen mode
  /                 Filter/search
  Esc               Clear filter / close modal / exit fullscreen

Container List:
  j / Down          Move cursor down
  k / Up            Move cursor up
  Enter             Focus detail panel
  s                 Stop container (with confirmation)
  r                 Restart container
  d                 Remove container (with confirmation)
  l                 View logs (switches to log tab in detail)
  E                 Exec shell into container
  e                 Toggle show/hide stopped containers
  S                 Sort by next column
  p                 Pause/unpause container

Log Viewer:
  g / Home          Scroll to top
  G / End           Scroll to bottom
  / (in log view)   Search within logs
  f                 Toggle follow mode (auto-scroll)
  w                 Toggle line wrap
```

---

## 10. Build & Distribution

### 10.1 Build

```makefile
# Makefile
BINARY_NAME := docker-tui
VERSION := $(shell git describe --tags --always --dirty)
COMMIT := $(shell git rev-parse --short HEAD)
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
    -X docker-tui/internal/version.Version=$(VERSION) \
    -X docker-tui/internal/version.Commit=$(COMMIT) \
    -X docker-tui/internal/version.Date=$(DATE)

.PHONY: build
build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY_NAME) .

.PHONY: build-all
build-all:
	GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY_NAME)-linux-amd64 .
	GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY_NAME)-linux-arm64 .
	GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY_NAME)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY_NAME)-darwin-arm64 .

.PHONY: test
test:
	go test ./... -race -cover

.PHONY: lint
lint:
	golangci-lint run ./...
```

### 10.2 GoReleaser Configuration

```yaml
# .goreleaser.yaml
version: 2
builds:
  - main: .
    binary: docker-tui
    env:
      - CGO_ENABLED=0
    goos:
      - linux
      - darwin
    goarch:
      - amd64
      - arm64
    ldflags:
      - -s -w
      - -X docker-tui/internal/version.Version={{.Version}}
      - -X docker-tui/internal/version.Commit={{.ShortCommit}}
      - -X docker-tui/internal/version.Date={{.Date}}

archives:
  - format: tar.gz
    name_template: "{{ .ProjectName }}_{{ .Os }}_{{ .Arch }}"

brews:
  - repository:
      owner: <github-org>
      name: homebrew-tap
    homepage: "https://github.com/<github-org>/docker-tui"
    description: "A k9s-style TUI for managing Docker containers"
    install: |
      bin.install "docker-tui"

checksum:
  name_template: "checksums.txt"

changelog:
  sort: asc
  filters:
    exclude:
      - "^docs:"
      - "^test:"
      - "^chore:"
```

### 10.3 Distribution Channels

1. **GitHub Releases:** Automated via GoReleaser on tag push. Produces tarballs + checksums for each OS/arch.
2. **Homebrew:** `brew install <org>/tap/docker-tui` via a Homebrew tap repository auto-updated by GoReleaser.
3. **Go install:** `go install github.com/<org>/docker-tui@latest` for Go developers.
4. **AUR (Arch Linux):** Community package, low-priority.

### 10.4 Configuration

Config file location (following XDG convention):
- `$XDG_CONFIG_HOME/docker-tui/config.yaml` (typically `~/.config/docker-tui/config.yaml`)
- Fallback: `~/.docker-tui.yaml`

```yaml
# config.yaml
docker:
  host: ""                    # empty = use DOCKER_HOST env or default socket
  tls_verify: false
  cert_path: ""

ui:
  theme: "dark"               # "dark" | "light" | "auto"
  refresh_interval: "2s"      # container list poll interval
  show_stopped: false         # show stopped containers by default
  default_shell: ""           # empty = auto-detect (/bin/bash -> /bin/sh)
  log_buffer_size: 10000      # max lines per container log buffer
  log_tail_lines: 200         # initial lines to fetch when opening logs
  timestamp_format: "15:04:05" # Go time format for log timestamps
  confirm_destructive: true   # require confirmation for stop/remove

keybindings:
  # Override default key bindings
  quit: "q"
  exec_shell: "E"
  stop_container: "s"
  restart_container: "r"
```

---

## 11. Key Technical Risks and Mitigations

### 11.1 Terminal Compatibility

| Risk                                    | Mitigation                                                |
|-----------------------------------------|-----------------------------------------------------------|
| Terminals with limited color support    | Detect via `$TERM`/`$COLORTERM`; degrade to 256/16 colors |
| Windows Terminal differences            | Not in scope (Linux + macOS only initially)               |
| tmux/screen rendering artifacts         | Bubble Tea handles this; test in CI with tmux             |
| Unicode/emoji width miscalculation      | Use `go.uber.org/runewidth` for accurate width calc       |
| SSH sessions with latency               | Frame rate auto-adjusts; keep frames small                |

### 11.2 Performance with 100+ Containers

| Risk                                    | Mitigation                                                |
|-----------------------------------------|-----------------------------------------------------------|
| Slow ContainerList with many containers | Use `Filters` to query only running containers by default |
| Stats streaming for all containers      | Stream stats only for the selected container              |
| Table rendering with 100+ rows          | Bubbles table uses virtual scrolling (renders only visible rows) |
| Log streaming from chatty containers    | Ring buffer caps memory; batch flushes to viewport        |

Benchmark target: `ContainerList` for 200 containers should complete in < 100ms. The Docker API typically returns this in ~20-50ms on a local socket.

### 11.3 Memory Management

| Component        | Budget       | Strategy                                       |
|------------------|--------------|-------------------------------------------------|
| Container list   | ~1 MB        | Slice of structs, replaced on each refresh      |
| Stats cache      | ~100 KB      | Map of latest snapshot per container, no history |
| Log buffers      | ~50 MB max   | Ring buffer, 10K lines * ~500 bytes * 5 cached  |
| Exec sessions    | Minimal      | Terminal handed off; TUI suspended               |
| UI strings       | ~1 MB        | Rebuilt each frame, GC'd immediately             |

Total expected memory: 15-60 MB depending on log activity. This is acceptable for a desktop tool.

### 11.4 Docker API Version Differences

| Risk                                    | Mitigation                                                |
|-----------------------------------------|-----------------------------------------------------------|
| API field missing in older versions     | `WithAPIVersionNegotiation()` auto-downgrades             |
| Stats response format changes           | Defensive decoding with zero-value fallbacks              |
| Missing features on old Docker          | Check `apiVersion` at startup; disable unsupported views  |
| Podman compatibility                    | Podman exposes Docker-compatible API; test in CI          |

### 11.5 Connection Reliability

| Risk                                    | Mitigation                                                |
|-----------------------------------------|-----------------------------------------------------------|
| Docker daemon restarts                  | Event stream reconnects with exponential backoff          |
| Socket permission denied                | Clear error message at startup with remediation steps     |
| Remote daemon network interruption      | Detect broken pipe; reconnect with status indicator       |
| Context deadline on slow daemons        | Configurable timeout; default 10s for list, 30s for exec  |

Reconnection strategy:

```go
func (c *Client) reconnectLoop(ctx context.Context) {
    backoff := 1 * time.Second
    maxBackoff := 30 * time.Second

    for {
        select {
        case <-ctx.Done():
            return
        case <-time.After(backoff):
            _, err := c.api.Ping(ctx)
            if err == nil {
                c.connected = true
                backoff = 1 * time.Second
                return
            }
            c.connected = false
            backoff = min(backoff*2, maxBackoff)
        }
    }
}
```

---

## 12. Testing Strategy

### 12.1 Unit Tests

- **Docker client wrapper:** Mock the Docker SDK interface using a `DockerAPIClient` interface. The SDK already defines this as `client.CommonAPIClient`.
- **Ring buffer:** Pure data structure, straightforward unit tests.
- **State transitions:** Test `Update()` with specific `Msg` inputs, assert Model changes.
- **View rendering:** Snapshot tests comparing `View()` output strings (using `github.com/charmbracelet/x/exp/teatest`).

### 12.2 Integration Tests

- Use `testcontainers-go` to spin up real Docker containers in CI.
- Test the full `ListContainers -> Stats -> Logs -> Exec` flow against a real daemon.
- Test reconnection behavior by stopping and restarting the Docker daemon in CI.

### 12.3 Terminal Tests

- Use `teatest` (Charm's testing library) for automated TUI interaction tests.
- Manual testing matrix: iTerm2, Terminal.app, Alacritty, kitty, tmux, ssh sessions.

---

## 13. Development Phases

### Phase 1: Foundation (Weeks 1-2)
- Project scaffolding with Go modules
- Docker client wrapper with `ListContainers`, `Ping`, `Events`
- Basic Bubble Tea app with container table
- Keyboard navigation and container selection

### Phase 2: Core Features (Weeks 3-4)
- Log streaming with ring buffer and viewport
- Stats streaming with CPU/memory display
- Container actions (stop, restart, remove with confirmation)
- Filter/search functionality

### Phase 3: Advanced Features (Weeks 5-6)
- Exec sessions (shell into container)
- Container inspect view
- Multi-tab interface (Images, Volumes, Networks)
- Configuration file support

### Phase 4: Polish (Weeks 7-8)
- Theme support (dark/light)
- Homebrew distribution via GoReleaser
- CI/CD pipeline
- Documentation and README
- Performance testing with 100+ containers

---

## 14. References

- [Bubble Tea Framework](https://github.com/charmbracelet/bubbletea) -- Go TUI framework using the Elm Architecture
- [Bubbles Components](https://github.com/charmbracelet/bubbles) -- Pre-built TUI components (table, list, viewport, spinner)
- [Lip Gloss](https://github.com/charmbracelet/lipgloss) -- Style definitions for terminal rendering
- [Docker Engine Go SDK](https://pkg.go.dev/github.com/docker/docker/client) -- Official Docker client library for Go
- [lazydocker](https://github.com/jesseduffield/lazydocker) -- Existing Go TUI for Docker (uses gocui, not Bubble Tea)
- [k9s](https://github.com/derailed/k9s) -- Go TUI for Kubernetes (uses tview, architectural reference)
- [Ratatui](https://ratatui.rs/) -- Rust TUI framework (considered, not recommended)
- [Textual](https://textual.textualize.io/) -- Python TUI framework (considered, not recommended)
