# docker-tui Development Guide

## Quick Commands

```
make build    # Build binary to bin/docker-tui
make run      # Build and run
make test     # Run tests with race detector and coverage
make lint     # Run golangci-lint
make fmt      # Format code with gofmt
make vet      # Run go vet
make check    # Run fmt + vet + lint + test (pre-commit gate)
make clean    # Remove bin/
```

## Project Structure

```
├── main.go                    # Entry point: creates Client, runs Bubble Tea program
├── Makefile                   # Build, test, lint, fmt, vet, check targets
├── go.mod                     # Module: github.com/k3vur/tug
├── internal/
│   ├── app/
│   │   ├── model.go           # Root Model, Init, Update, View, all screen renderers
│   │   ├── commands.go        # Bubble Tea Cmds (fetch, stream, ping, stats)
│   │   ├── messages.go        # Msg types (ContainerListMsg, TickMsg, etc.)
│   │   └── keymap.go          # Key bindings (KeyMap struct + defaults)
│   ├── docker/
│   │   ├── client.go          # Client wrapper, socket discovery, Ping
│   │   ├── containers.go      # ListContainers, Stop/Restart/Remove/Pause/Inspect
│   │   ├── stats.go           # StreamStats, calculateCPUPercent/MemPercent
│   │   ├── logs.go            # StreamLogs, TTY vs multiplexed detection
│   │   ├── events.go          # SubscribeEvents (container lifecycle)
│   │   ├── exec.go            # ExecShell (delegates to docker CLI)
│   │   └── types.go           # ContainerInfo, StatSnapshot, LogLine, DockerEvent
│   ├── ui/
│   │   └── styles.go          # Lipgloss styles (colors, borders, layout)
│   └── version/
│       └── version.go         # Version/Commit/Date set via ldflags
```

## Architecture: Bubble Tea MVU

The app follows the **Model-Update-View** pattern from [Bubble Tea](https://github.com/charmbracelet/bubbletea).

### Data flow

1. `fetchContainers` → `ContainerListMsg` → stored in `Model.containers`
2. `applyFilter` (fuzzy match on name/image) → `sortContainers` → stored in `Model.filtered`
3. `View()` renders from `Model.filtered` + `Model.statsCache`

### Screens

- **ScreenMain** — container list table with stats columns
- **ScreenLogs** — streaming log viewer (follow/wrap/scroll)
- **ScreenInspect** — container details (JSON inspect)
- **ScreenHelp** — key binding reference

### Stats caching

`fetchAllStats` collects one-shot stats for all visible containers in a single Cmd, returning a `StatsAllMsg` map. Cached in `Model.statsCache` keyed by container ID.

### Log streaming

Uses a persistent channel pattern: `startLogStream` launches a goroutine that writes `LogLine` values to a channel. `streamLogsCmd` batches lines every 50ms and returns `LogBatchMsg`. Context cancellation stops both.

### Events

`startEventStream` creates a goroutine subscribed to Docker container events. `listenForEvent` consumes one event at a time, returned as `DockerEventMsg`, which triggers a container list refresh.

## Docker SDK Notes

- **Moby split modules**: imports are `github.com/moby/moby/api` (types) and `github.com/moby/moby/client` (client), not `github.com/docker/docker`
- **Socket discovery**: tries `/var/run/docker.sock`, then `~/.rd/`, `~/.colima/`, `~/.docker/run/`, `~/.orbstack/` sockets
- **ExecShell**: delegates to `docker exec -it` CLI rather than SDK hijack, for reliable TTY handling
- **TTY vs multiplexed logs**: checks `inspect.Config.Tty` — TTY containers send raw text, non-TTY use Docker's 8-byte multiplexed header format
- **Events API**: two-channel pattern (`result.Messages` + `result.Err`) with `ctx.Done()` select
- **Response bodies**: many SDK calls return `io.ReadCloser` — always defer Close

## Testing

- **stdlib only** — `testing` package, no external test frameworks
- **Same-package tests** (white-box) — access unexported functions directly
- **Pure function focus** — test `formatPorts`, `shortenImage`, `calculateCPUPercent`, `calculateMemPercent`, `formatBytes`, `formatDuration`, `fuzzyMatch`, `titleCase`
- **No Docker daemon needed** — all tests run without a running Docker engine
- **Table-driven** where appropriate
- Run: `make test` or `go test ./... -race`

## Conventions

- Error wrapping with `%w` verb: `fmt.Errorf("doing thing: %w", err)`
- Context with timeouts on all Docker API calls (3-30s depending on operation)
- Unexported helper functions — only types and Client methods are exported
- No external test frameworks — stdlib `testing` only
- Model is a **value type** (Bubble Tea convention) — no pointer receivers except where slice mutation requires it
- Sort and filter always produce a new `filtered` slice from `containers`
