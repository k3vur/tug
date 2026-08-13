# Code Review: tug (Docker TUI)

## Overall Assessment

This is a well-crafted project. The Bubble Tea MVU architecture is followed correctly, the code is readable, separation of concerns is clean, and test coverage is good for a TUI project.

## Bugs & Correctness Issues

### 1. `go 1.25.0` doesn't exist (`go.mod:3`)
Go 1.25 hasn't been released. Should be a valid Go version.

### 2. CPU percentage underflow with uint64 subtraction (`stats.go:53`)
If `TotalUsage` decreases (counter reset), uint64 subtraction wraps to a massive value.

### 3. `viewInspect` offset clamping is dead code (`screen_inspect.go:181`)
Value receiver means the clamped offset is never persisted.

### 4. `streamMuxLogs` allows unbounded allocation (`logs.go:90`)
A malformed header could specify up to ~4GB, causing OOM.

### 5. `filterInput.Focus()` called twice (`model.go:415-416`)
Same issue at `model.go:421-422` and `screen_logs.go:53-54`.

### 6. `ContainerInfo.Started` is always the `Created` timestamp (`containers.go:37`)
The Docker list API doesn't expose started-at time.

## Concurrency & Resource Management

### 7. Event stream goroutine never cleaned up on exit
`eventCancel()` is never called on quit.

### 8. Log stream not cancelled on `ctrl+c` from log screen

### 9. `fetchAllStats` is sequential — O(N * timeout) (`commands.go:126-144`)
Could be parallelized.

### 10. `logCtx()` allocates a cancelled context on every call (`model.go:354-361`)

## Data Integrity & Edge Cases

### 11. `isSecretEnvVar` has broad "KEY" pattern (`inspect.go:63`)

### 12. `formatRow` truncation uses byte length, not rune width (`screen_main.go:319`)

### 13. `SortUptime` sorts by `Created`, not actual uptime (`filter_sort.go:103-108`)

### 14. `handleInspectKey` scroll-down has no upper bound (`screen_inspect.go:20-21`)

## Code Quality & Maintainability

### 15. `shellList()` reimplements `strings.Join` (`exec.go:41-49`)

### 16. `NotificationMsg` is defined but unused (`messages.go:55-59`)

### 17. Magic numbers should be named constants

### 18. Duplicate notification rendering logic

### 19. `knownSocketPaths` evaluated at init time (`client.go:23-29`)

## Dependencies

### 20. `golang.org/x/text v0.3.8` is outdated

### 21. All transitive OpenTelemetry deps are stale

## Testing

### 22. No integration test for the `docker` package

### 23. No test for `View()` rendering paths
