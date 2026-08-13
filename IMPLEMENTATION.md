# Docker TUI -- Implementation Reference

## Overview

A k9s-style terminal UI for managing Docker containers, built for users who've switched from Docker Desktop to Rancher Desktop (or Colima, OrbStack, etc.) and want a fast keyboard-driven interface.

**Stack:** Go + Bubble Tea (MVU architecture) + Lip Gloss (styling) + Moby SDK (Docker API)

**Binary:** Single static binary, ~11 MB, zero runtime dependencies.

---

## Project Structure

```
docker-tui/
├── main.go                          # Entry point: flags, client init, tea.Program
├── go.mod / go.sum                  # Module: github.com/k3vur/tug
├── Makefile                         # build, run, clean, test, lint, fmt, vet, check targets
│
├── internal/
│   ├── app/                         # Bubble Tea application layer
│   │   ├── model.go                 # Root Model struct, Init(), Update(), View(), all renderers
│   │   ├── messages.go              # All Msg type definitions
│   │   ├── commands.go              # All Cmd factories (async operations)
│   │   ├── keymap.go                # Key binding definitions (KeyMap struct + DefaultKeyMap)
│   │   └── model_test.go            # Tests: formatBytes, formatDuration, fuzzyMatch, titleCase
│   │
│   ├── docker/                      # Docker SDK wrapper
│   │   ├── client.go                # Client init, socket discovery, Ping, Close, ContextName
│   │   ├── containers.go            # List, stop, restart, remove, pause, unpause, inspect
│   │   ├── stats.go                 # Stats streaming (CPU, memory, network, PIDs)
│   │   ├── logs.go                  # Log streaming (TTY + multiplexed formats)
│   │   ├── exec.go                  # Shell exec via docker CLI (not SDK)
│   │   ├── events.go                # Docker event subscription
│   │   ├── types.go                 # Domain types: ContainerInfo, StatSnapshot, LogLine, DockerEvent
│   │   ├── containers_test.go       # Tests: formatPorts, shortenImage
│   │   └── stats_test.go            # Tests: calculateCPUPercent, calculateMemPercent
│   │
│   ├── ui/
│   │   └── styles.go                # Lip Gloss styles, colors, StatusStyle, ResourceStyle
│   │
│   └── version/
│       └── version.go               # Build-time version info (ldflags)
│
├── CLAUDE.md                        # Development guide for AI agents
├── UX_SPEC.md                       # Full UX specification (design reference)
├── ARCHITECTURE.md                  # Technical architecture document
└── IMPLEMENTATION.md                # This file
```

---

## Architecture Decisions

### 1. UX: Single view with overlays (not tabs)
The UX spec won over the architecture doc's original tab proposal. One main container list view with full-screen overlays for logs, inspect, and help. Simpler mental model, no tab switching.

### 2. Docker SDK: Moby split modules
Uses the new split module layout:
- `github.com/moby/moby/client` v0.2.2 (client methods)
- `github.com/moby/moby/api` v1.53.0 (container types)

Key API differences from older `docker/docker` SDK:
- `ContainerList` returns `ContainerListResult{Items: []container.Summary}`
- All mutating methods return `*Result` types (typically ignored)
- Option types live in the `client` package (`client.ContainerStopOptions`, etc.)
- Filters use `client.Filters{}.Add()` (not a separate `filters` package)
- `Port` is now `container.PortSummary`
- `State` is `container.ContainerState` (named string type, needs `string()` cast)
- `Ping` requires `client.PingOptions{}`

### 3. Shell exec: CLI handoff (not SDK)
Shell sessions use `docker exec -it` via `tea.ExecProcess()` rather than the SDK's exec API. The TUI suspends, the terminal is handed to docker, and resumes when the shell exits. Same approach as lazydocker/k9s.

### 4. Socket discovery
Probes known paths in order: `/var/run/docker.sock`, `~/.rd/docker.sock` (Rancher), `~/.colima/default/docker.sock`, `~/.docker/run/docker.sock`, `~/.orbstack/run/docker.sock`. The `DOCKER_HOST` env var and `--docker-host` flag override discovery.

### 5. Concurrency: Persistent goroutines with shared channels
Avoids goroutine leaks. Two long-lived goroutine patterns:
- **Event stream:** `startEventStream()` creates one goroutine + channel; `listenForEvent()` reads one event at a time, re-invoked after each event.
- **Log stream:** `startLogStream()` creates one goroutine + channel; `streamLogsCmd()` batches lines from the channel (50ms flush / 100 line cap), re-invoked after each batch.

### 6. Deferred connection check
`NewClient` does not ping at construction time. The ping happens asynchronously via `Init() -> pingDocker()`, allowing the TUI to show a graceful "Cannot connect" screen with auto-retry every 5 seconds.

### 7. All rendering in model.go
Rendering logic lives in `model.go` as methods on Model (`viewMain`, `viewLogs`, `viewInspect`, `viewHelp`, `viewDisconnected`) rather than being split across separate UI component files. The `ui/` package contains only Lip Gloss style definitions.

---

## Key Patterns

### Model-View-Update (MVU)
All state lives in `Model`. `Update()` receives messages, returns new model + commands. `View()` is a pure render function. No side effects in View.

### Message flow
```
User input / Timer / Docker event
    -> tea.Msg
    -> Update() modifies Model, returns tea.Cmd
    -> Cmd runs async (goroutine), produces next Msg
    -> View() renders from Model
```

### Message types (messages.go)
| Message | Trigger | Effect |
|---------|---------|--------|
| `ConnOKMsg` | Ping success | Start event stream, fetch containers, start tick |
| `ConnErrMsg` | Ping failure | Show disconnected screen, retry in 5s |
| `TickMsg` | Every 2s (connected) or 5s (disconnected) | Refresh container list + stats, or retry ping |
| `ContainerListMsg` | API response | Replace container list, refilter, resort, clamp cursor |
| `StatsAllMsg` | API response | Merge stats for all visible containers into cache |
| `DockerEventMsg` | Event stream | Immediate container list refresh |
| `LogBatchMsg` | Log channel | Append lines, trim ring buffer (10k lines) |
| `LogErrMsg` | Log stream error/cancel | No-op (stream already stopped) |
| `ContainerActionMsg` | Stop/restart/delete/pause/shell | Show notification, refresh list |
| `ClearNotificationMsg` | 4s after action | Clear header notification |

### Screens
| Screen | Key to enter | Key to exit |
|--------|-------------|-------------|
| Main (container list) | default | `q` / `Ctrl+C` |
| Logs | `l` on container | `Esc` / `q` |
| Inspect | `Enter` on container | `Esc` / `q` |
| Help | `?` | `Esc` / `?` / `q` |

### Keybindings (k9s-style)
| Key | Action | Context |
|-----|--------|---------|
| `j`/`k` or arrows | Navigate | All views |
| `g`/`G` or Home/End | Jump top/bottom | All views |
| `Ctrl-d`/`Ctrl-u` | Page down/up | All views |
| `l` | View logs | Main + Inspect |
| `s` | Shell into container | Main + Inspect |
| `x` | Stop container (confirm) | Main + Inspect |
| `r` | Restart container | Main + Inspect |
| `d` | Delete container (confirm) | Main |
| `p` | Pause/unpause | Main |
| `a` | Toggle show stopped | Main |
| `i` | Toggle ID column | Main |
| `1`-`6` | Sort by column (toggle direction) | Main |
| `/` | Filter | Main |
| `?` | Help | Main |
| `f` | Toggle follow | Logs |
| `w` | Toggle wrap | Logs |
| `Ctrl+C` | Quit | Everywhere |

### Confirm dialog
Destructive actions (stop, delete) show a centered overlay dialog. `y`/`Enter` confirms, `n`/`Esc` cancels.

### Responsive columns
| Terminal width | Visible columns |
|---------------|----------------|
| >= 120 | NAME, IMAGE, STATUS, UPTIME, PORTS, CPU, MEM |
| >= 100 | NAME, IMAGE, STATUS, UPTIME, PORTS |
| >= 80 | NAME, IMAGE, STATUS, UPTIME |
| < 80 | NAME, IMAGE, STATUS |

ID column toggled separately with `i`.

---

## Data Refresh Strategy

| Data | Method | Interval |
|------|--------|----------|
| Container list | Polling (`ContainerList` API) | 2 seconds |
| Container stats | One-shot batch fetch for all visible containers | Every tick (2s) |
| Logs | Persistent stream via channel | Real-time (50ms / 100-line batching) |
| Events | Persistent subscription via channel | Real-time |
| Connectivity | Ping on startup, retry on failure | 5 seconds |

---

## Bug Fixes Applied

### P0 (Critical)
- **Goroutine leak in events:** Replaced per-event goroutine spawning with persistent `startEventStream` + `listenForEvent` pattern.
- **Goroutine leak in logs:** Replaced per-batch context creation with persistent `startLogStream` + shared channel pattern.
- **Log offset out of bounds:** Clamped `logOffset` with `maxOff` in every handler and view.
- **`strings.Title` deprecated:** Replaced with custom `titleCase()` function.

### P1 (Important)
- **Stats only for selected container:** Now fetches stats for all visible containers via `fetchAllStats`.
- **Truncated ID used for actions:** Full container ID stored in `ContainerInfo.ID`; `ShortID` (12 chars) only for display.
- **Sort lost on refresh:** `sortContainers()` called after every `applyFilter()`.
- **Shared slice in applyFilter:** Always copies slice to avoid mutating `m.containers` during sort.
- **Event stream re-subscribes per event:** Fixed by persistent event stream.

### P2 (Minor)
- **Stale stats cache:** `pruneStatsCache()` runs on each container list refresh.
- **Ctrl+C handled globally:** Works from any screen.
- **Inspect actions:** `x`/`r`/`l`/`s` keys work in inspect view.
- **Help text:** Removed command mode reference (not yet implemented).

---

## Remaining Work

### Missing from UX Spec
| Feature | Priority | Notes |
|---------|----------|-------|
| Command mode (`:`) | Medium | `:q`, `:sort`, `:filter`, `:all` -- keybinding defined but not wired |
| Log search (`/` in log view) | Medium | Highlight matches, `n`/`N` navigation |
| Timestamps toggle in logs (`t`) | Low | Toggle timestamp display on/off |
| Config file | Low | `~/.config/docker-tui/config.yaml` for keybindings, refresh intervals, etc. |
| Mouse click on rows | Low | Mouse wheel scrolling works via Bubble Tea |
| Full inspect view | Medium | Networks, mounts, env vars with secret redaction (`Ctrl-s` to reveal) |
| Fuzzy filter result count in filter bar | Low | "showing X of Y" while typing (currently only shown when filter is locked) |
| Sort direction indicator in UX spec style | Low | Currently uses `^`/`v` which matches spec |
| Transient notification for "container disappeared" | Low | Spec section 8.3 |

### Missing from Architecture Doc (now updated)
| Feature | Priority | Notes |
|---------|----------|-------|
| `ContainerBackend` interface | Low | For testability / Podman support |
| Event debouncing | Low | Coalesce rapid events (e.g., docker-compose up) |
| Log ring buffer as formal data structure | Low | Currently using slice append + trim (works fine) |
| LRU log cache across containers | Low | Currently discards logs on container switch |
| Parallel stats collection | Low | Currently sequential; slow with 50+ containers |

### P2 Bugs Still Open
| Bug | Notes |
|-----|-------|
| `--docker-host` not passed to exec CLI | Shell exec uses `docker exec` which reads its own config |
| Small terminal handling | No minimum size check or graceful degradation below ~40 cols |
| No `NO_COLOR` / `TERM=dumb` support | Should disable colors for accessibility |
| Inspect view has no upper scroll bound | `inspectOffset` can increment beyond content length |

---

## Building & Running

```bash
# Build
make build
# or: go build -o docker-tui .

# Run
./bin/docker-tui

# Run with specific Docker host
./bin/docker-tui --docker-host unix:///path/to/docker.sock

# Version
./bin/docker-tui --version

# Build with version info
make build

# Run all checks (fmt + vet + lint + test)
make check
```

---

## Dependencies

| Package | Role | Version |
|---------|------|---------|
| `github.com/charmbracelet/bubbletea` | TUI framework (MVU) | v1.3.10 |
| `github.com/charmbracelet/lipgloss` | Terminal styling | v1.1.0 |
| `github.com/charmbracelet/bubbles` | TUI components (textinput, key) | v1.0.0 |
| `github.com/moby/moby/client` | Docker SDK client | v0.2.2 |
| `github.com/moby/moby/api` | Docker API types | v1.53.0 |
