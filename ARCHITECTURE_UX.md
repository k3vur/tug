# UX Architecture Guide

## Section 1: Sprint 1+2 Architectural Decisions

### 1.1 `isContainerAlive` Helper

Defined in `internal/app/screen_main.go:338`. Returns `true` for states `running`, `paused`, `restarting`. Used in `renderRow` to:

- Gate stats/uptime display (show `--` for non-alive containers).
- Gate dim styling (non-alive + not selected = dim row).
- Gate resource coloring (alive containers get `ResourceStyle`, others get `DimTextStyle`).

This is the single source of truth for "does this container have meaningful stats". Any new feature that conditions on container liveness must use this function.

### 1.2 Structured Help Sections

Help screen (`internal/app/screen_help.go`) uses typed data structures:

```go
type helpEntry struct { key, desc string }
type helpSection struct { title string; entries []helpEntry }
```

Sections are defined as package-level vars `helpLeft` and `helpRight`, rendered side-by-side via `lipgloss.JoinHorizontal` when width >= 70, stacked vertically otherwise. New key bindings must be added to both `DefaultKeyMap()` in `keymap.go` AND the appropriate `helpSection` slice.

### 1.3 Log Level Detection

`detectLogLevel` in `internal/app/helpers.go:149` strips the timestamp first (via `stripTimestamp`), uppercases the first 80 characters, and checks for keywords:

- **error**: ERROR, FATAL, PANIC
- **warn**: WARN (catches WARNING too)
- **debug**: DEBUG, TRACE

The 80-character prefix limit is a performance optimization -- level keywords appear near the start of a line.

### 1.4 Log Rendering Pipeline

In `viewLogs` (`internal/app/screen_logs.go:178`), each visible line goes through this pipeline in order:

```
1. detectLogLevel(line)         -- on ORIGINAL line (before any transforms)
2. stripTimestamp(line)          -- if timestamps disabled
   OR humanizeTimestamp(line)    -- if timestamps enabled
3. truncation                   -- if !logWrap && len > width
4. highlightSearchMatches(line) -- if search active AND line matches
   OR log level coloring        -- if no search match on this line
```

Key design decision: log level is detected from the raw line (step 1) before any transformation. Search highlighting takes precedence over level coloring -- they are mutually exclusive per line.

### 1.5 Dim Row Styling Composition

In `renderRow` (`internal/app/screen_main.go:342`), the styling cascade is:

```
For each column value:
  if STATUS column:      always use StatusStyle(state)
  if CPU/MEM column:
    if alive:            use ResourceStyle(percent)
    else:                use DimTextStyle
  if other column:
    if !alive && !selected: use DimRowStyle
    else:                   plain text (no style)

After all columns rendered:
  if selected:           wrap entire row in SelectedRowStyle
```

The selected row style (`Background(ColorSelectedBg) + Foreground(ColorWhite) + Bold`) is applied to the whole row string after column-level styling. This means `DimRowStyle` on individual columns is overridden when the row is selected, because `SelectedRowStyle.Render()` wraps the entire output. Status and resource colors within the selected row are preserved because they are ANSI sequences embedded in the string before `SelectedRowStyle` wraps it -- lipgloss does not strip inner sequences.

### 1.6 NO_COLOR Support Pattern

All styles are defined as package-level `var` in `internal/ui/styles.go`. The `InitStyles()` function checks `NO_COLOR` env var and `TERM=dumb`. If detected, `disableColors()` replaces every style variable with a plain-text equivalent (bold/underline only, no color). Dynamic style functions (`StatusStyle`, `ResourceStyle`) check the `NoColor` bool at call time.

Pattern for adding a new style:

1. Define the color version as a package-level `var` in `styles.go`.
2. Add a plain-text replacement in `disableColors()`.
3. If the style is dynamic (depends on runtime value), add `if NoColor { ... }` at the top.


## Section 2: Sprint 3 Architectural Guidance

### 2.1 Compact Header (Reduce from 8 to ~4 Lines)

**Goal**: Remove the shortcuts panel from the full header, keeping only the info panel + logo. Reduce `headerHeight()` from 8 to ~4.

**Functions to modify**:

- `headerHeight()` in `screen_main.go:26` -- change full-mode return from `8` to `4` (3-line info panel + 1 title bar).
- `renderHeaderArea()` in `screen_main.go:194` -- remove the `shortcuts` panel. Keep `info` and conditionally `logo`. Reduce vertical padding from 6 lines to 3.
- `renderShortcutsPanel()` in `screen_main.go:138` -- can be deleted entirely (shortcuts are already in the footer and help screen).
- `renderInfoPanel()` in `screen_main.go:116` -- no changes needed; it already outputs 3 lines.

**Impact on `tableHeight()` and tests**:

`tableHeight()` in `model.go:533` is `max(1, m.height - m.headerHeight() - 2)`. Changing `headerHeight()` from 8 to 4 means the table gets 4 more rows in full mode.

Tests in `model_test.go:798` (`TestTableHeight`) have hardcoded expected values:

```go
{"full mode normal", 120, 40, 30},   // becomes 34 (40-4-2)
{"full mode 24 lines", 100, 24, 14}, // becomes 18 (24-4-2)
```

Update these expected values. Compact-mode tests are unaffected (headerHeight stays 2).

**Notification relocation**: The full-mode header currently shows notifications in `renderHeader()` (compact mode). With the shortcuts panel removed, notifications should move exclusively to the footer's right side, which already handles them in `renderFooter()`. No new code needed -- just verify `renderHeaderArea()` does not try to show notifications.

### 2.3 Alternating Row Backgrounds

**Goal**: Subtle even/odd row coloring for readability.

**New styles to add in `styles.go`**:

```go
// Alternating row background
var AltRowStyle = lipgloss.NewStyle().Background(lipgloss.Color("#1e1e3a"))
```

In `disableColors()`: `AltRowStyle = lipgloss.NewStyle()` (no visual difference in no-color mode).

**Function to modify**: `renderRow()` in `screen_main.go:342`.

Add an `idx` parity check. The composition order becomes:

```
1. Column-level styling (status color, resource color, dim)
2. Alt row background (even indices only)
3. Selected row override (if selected)
```

Implementation sketch in `renderRow`:

```go
row := m.formatRow(cols, values, styledValues)
if selected {
    row = ui.SelectedRowStyle.Render(row)
} else if idx%2 == 0 {
    row = ui.AltRowStyle.Render(row)
}
```

Selected rows must NOT get alt-row background -- `SelectedRowStyle` already sets its own background (`ColorSelectedBg`). The `else if` ensures mutual exclusivity.

**Dim + alt row composition**: For non-alive, non-selected containers on even rows, the column text is already dimmed by `DimRowStyle`/`DimTextStyle` (foreground color). `AltRowStyle` adds only a background. These compose correctly -- lipgloss foreground and background are independent properties.

**Edge case**: Alt row index should be based on the visual row index (position in the viewport), not the data index, so that the pattern is stable when scrolling. Use `rendered` counter (the loop variable in `viewMain`) rather than `i` from the data slice.

### 3.2 Container Group Separator

**Goal**: Thin horizontal line between running/stopped groups when sorted by status.

**Function to modify**: The rendering loop in `viewMain()` (`screen_main.go:73-83`).

**Detection logic**: Insert a separator when `m.sortField == SortStatus` and the state of `m.filtered[i]` differs from `m.filtered[i-1]`. The separator is a styled horizontal rule:

```go
separator := ui.TitleBarRuleStyle.Render(strings.Repeat("─", m.width))
```

**Implementation sketch**:

```go
for i := startIdx; i < len(m.filtered) && rendered < tableH; i++ {
    // Group separator
    if m.sortField == SortStatus && i > startIdx && i > 0 &&
        m.filtered[i].State != m.filtered[i-1].State {
        if rendered < tableH {
            b.WriteString(ui.TitleBarRuleStyle.Render(strings.Repeat("─", m.width)))
            b.WriteString("\n")
            rendered++
        }
    }
    if rendered >= tableH {
        break
    }
    row := m.renderRow(i, i == m.cursor)
    b.WriteString(row)
    b.WriteString("\n")
    rendered++
}
```

**Cursor navigation edge cases**:

- The separator is a visual-only row. It consumes one line of `tableH` but is NOT a selectable row. The cursor (which indexes into `m.filtered`) skips over it naturally because cursor movement increments/decrements the data index, not the visual row.
- `PageDown`/`PageUp` use `tableHeight()/2` as the jump size. With separators consuming rows, the visible data rows are fewer. This is acceptable -- the jump is approximate anyway.
- When scrolling (`startIdx` calculation), separators between `startIdx` and `cursor` may push the cursor row off-screen. To handle this, count separators between `startIdx` and `cursor` and adjust `startIdx` downward. A simpler approach: after rendering, if the cursor row was not rendered, increment `startIdx` and re-render. However, the simplest correct approach is to pre-compute the number of separator lines that will appear in the visible range and subtract them from `tableH` available for data rows.

**Recommended approach**: Pre-scan separators.

```go
func (m Model) separatorCount(start, end int) int {
    if m.sortField != SortStatus { return 0 }
    n := 0
    for i := max(1, start); i < end && i < len(m.filtered); i++ {
        if m.filtered[i].State != m.filtered[i-1].State { n++ }
    }
    return n
}
```

Then in the scroll calculation, account for separators to ensure the cursor row is always visible.

### 3.4 Inspect View Styling

**Goal**: Consistent key-value alignment using lipgloss styles instead of `fmt.Sprintf` with manual padding.

**Current state**: `viewInspect()` in `screen_inspect.go:64` uses hardcoded `fmt.Sprintf("  %-10s %s", ...)` for alignment. Each section has slightly different formatting.

**New styles to add in `styles.go`**:

```go
var InspectKeyStyle = lipgloss.NewStyle().
    Foreground(ColorDimGray).
    Width(14).
    Align(lipgloss.Right)

var InspectValueStyle = lipgloss.NewStyle().
    Foreground(ColorWhite)

var InspectSectionStyle = lipgloss.NewStyle().
    Foreground(ColorCyan).
    Bold(true)
```

In `disableColors()`:

```go
InspectKeyStyle = lipgloss.NewStyle().Width(14).Align(lipgloss.Right)
InspectValueStyle = lipgloss.NewStyle()
InspectSectionStyle = lipgloss.NewStyle().Bold(true)
```

**Functions to modify**: `viewInspect()` in `screen_inspect.go`.

Replace all `fmt.Sprintf("  %-10s %s", key, value)` patterns with:

```go
ui.InspectKeyStyle.Render(key) + " " + ui.InspectValueStyle.Render(value)
```

Replace section headers (currently `ui.TableHeaderStyle.Render("  RESOURCES")`) with:

```go
ui.InspectSectionStyle.Render("  RESOURCES")
```

This is cosmetic; the section header style can reuse `TableHeaderStyle` or use the new `InspectSectionStyle` for independent control.

**Key-value data for each section** (for consistent width):

| Section      | Key width | Notes                           |
|-------------|-----------|----------------------------------|
| Container   | 14        | "ID:", "Image:", "Created:", etc. |
| Resources   | 14        | "CPU:", "Memory:", "PIDs:"       |
| Network     | 14        | Network name as key              |
| Ports       | varies    | Container port -> host binding   |
| Mounts      | varies    | Source -> destination             |
| Environment | varies    | KEY=VALUE format (keep as-is)    |

Ports and Mounts use arrow notation (`->`) rather than key-value, so they should keep their current format. Environment variables use `KEY=VALUE` format which is a Docker convention -- keep as-is.


## Section 3: Sprint 4 Architectural Guidance

### 3.3 Loading Spinners for Pending Actions

**Goal**: Show a spinner in the container row while an action (stop, restart, delete, pause) is in progress.

#### Model Changes

Add to `Model` struct in `model.go:52`:

```go
// Pending actions -- keyed by container ID
pendingActions map[string]string // containerID -> action name ("stopping", "restarting", ...)
spinnerFrame   int               // current spinner animation frame
```

Initialize in `NewModel`:

```go
pendingActions: make(map[string]string),
```

#### New Message Type

Add to `messages.go`:

```go
type SpinnerTickMsg struct{}
```

#### Spinner Tick Integration

The spinner needs periodic ticks (every 100ms) to animate. To avoid unnecessary ticks when no actions are pending:

**Start ticks**: When an action is dispatched (stop, restart, delete, pause), add the container ID to `pendingActions` and start spinner ticks if not already running.

```go
// In the stop/restart/delete/pause key handlers:
m.pendingActions[sel.ID] = "stopping"
return m, tea.Batch(
    stopContainer(m.client, sel.ID, sel.Name),
    spinnerTick(), // starts the tick chain
)
```

**Tick command**:

```go
func spinnerTick() tea.Cmd {
    return tea.Tick(100*time.Millisecond, func(_ time.Time) tea.Msg {
        return SpinnerTickMsg{}
    })
}
```

**Handle SpinnerTickMsg in Update**:

```go
case SpinnerTickMsg:
    if len(m.pendingActions) > 0 {
        m.spinnerFrame++
        return m, spinnerTick() // keep ticking
    }
    // No pending actions -- stop ticking (do not re-schedule)
    return m, nil
```

**Clear pending**: When `ContainerActionMsg` arrives, remove the container from `pendingActions`:

```go
case ContainerActionMsg:
    delete(m.pendingActions, msg.ContainerID)
    // ... existing notification logic ...
```

This ensures spinner ticks are self-terminating: the tick chain stops when the last pending action completes.

#### Spinner Frames

Use a simple braille spinner:

```go
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
```

Or for NO_COLOR mode: `[]string{"|", "/", "-", "\\"}`.

#### Row Rendering Integration

In `renderRow` (`screen_main.go:342`), check if the container has a pending action:

```go
if action, pending := m.pendingActions[c.ID]; pending {
    frame := spinnerFrames[m.spinnerFrame % len(spinnerFrames)]
    // Replace the STATUS column value with spinner + action
    values["STATUS"] = frame + " " + action
    styledValues["STATUS"] = ui.WarnStyle.Render(frame + " " + action)
}
```

This replaces only the STATUS column content. The rest of the row (name, image, CPU, etc.) renders normally. The spinner composes with:

- **Dim rows**: A pending action on a stopped container (e.g., "deleting") will show the spinner in warn color, overriding the dim style for that column only.
- **Selected rows**: `SelectedRowStyle` wraps the whole row, so the spinner's warn color is preserved as an inner ANSI sequence.
- **Alt row backgrounds** (if implemented): Background from alt-row or selected-row is independent of the spinner's foreground color.

#### Edge Cases

- **Multiple pending actions**: Each container can have at most one pending action. If a user restarts container A and then immediately stops container B, both show independent spinners.
- **Action on already-pending container**: Guard against double-dispatch. Before adding to `pendingActions`, check if already present; if so, ignore the new action.
- **Container disappears during action**: `ContainerActionMsg` still fires and clears `pendingActions`. If the container is gone from the list, the spinner row simply disappears.
- **Confirm dialog + pending**: The confirm dialog blocks key input, so no new actions can be dispatched while confirming. But a previously dispatched action may complete while the dialog is showing -- this is fine, the dialog stays until dismissed.


## Section 4: Style System Overview

### Style Catalog

All styles are defined in `internal/ui/styles.go`.

**Colors** (line 78):

| Variable        | Hex       | Usage                           |
|----------------|-----------|----------------------------------|
| ColorGreen     | #00ff87   | Running status, success          |
| ColorYellow    | #ffff00   | Paused/restarting, warnings      |
| ColorRed       | #ff5f5f   | Dead status, errors, high usage  |
| ColorBlue      | #5f87ff   | Created status                   |
| ColorGray      | #808080   | Exited status, footer text       |
| ColorCyan      | #00d7ff   | Headers, accents, cursor         |
| ColorWhite     | #ffffff   | Primary text                     |
| ColorDimGray   | #585858   | Stopped container text, labels   |
| ColorBg        | #1a1a2e   | (Unused -- app background)       |
| ColorHeaderBg  | #16213e   | Compact header background        |
| ColorFooterBg  | #2a2a3e   | Footer bar background            |
| ColorSelectedBg| #0f3460   | Selected row background          |

**Header Styles** (line 94):

| Style              | Properties                                    |
|-------------------|-----------------------------------------------|
| HeaderStyle       | HeaderBg background, white fg, bold, padding  |
| HeaderContextStyle| Cyan fg                                        |
| HeaderCountStyle  | Gray fg                                        |

**Table Styles** (line 109):

| Style             | Properties                        |
|------------------|-----------------------------------|
| TableHeaderStyle | Cyan fg, bold                      |
| SelectedRowStyle | SelectedBg background, white, bold |
| NormalRowStyle   | White fg                           |
| CursorStyle      | Cyan fg, bold                      |

**Footer Styles** (line 176):

| Style           | Properties                      |
|----------------|----------------------------------|
| FooterStyle    | FooterBg background, gray, pad   |
| FooterKeyStyle | Cyan fg, bold                    |
| FooterDescStyle| Gray fg                          |

**Overlay/Dialog Styles** (line 191):

| Style              | Properties                        |
|-------------------|-----------------------------------|
| OverlayHeaderStyle| Cyan fg, bold, padding             |
| DialogStyle       | Rounded border, cyan border, padding|
| DialogTitleStyle  | White fg, bold                     |
| ErrorStyle        | Red fg                             |
| SuccessStyle      | Green fg                           |
| WarnStyle         | Yellow fg                          |

**Filter Styles** (line 217):

| Style             | Properties     |
|------------------|----------------|
| FilterPromptStyle| Cyan fg, bold   |
| FilterInputStyle | White fg        |

**Notification Styles** (line 227):

| Style             | Properties |
|------------------|------------|
| NotifSuccessStyle| Green fg    |
| NotifErrorStyle  | Red fg      |
| NotifInfoStyle   | Yellow fg   |

**Search Styles** (line 234):

| Style                   | Properties                          |
|------------------------|--------------------------------------|
| SearchMatchStyle       | Olive background (#808000), white fg |
| SearchCurrentMatchStyle| Yellow background, black fg, bold    |

**Info Panel Styles** (line 246):

| Style              | Properties                  |
|-------------------|-----------------------------|
| InfoLabelStyle    | DimGray fg, width 13, right-align |
| InfoValueStyle    | White fg                     |
| InfoHighlightStyle| Cyan fg, bold                |

**Shortcut Styles** (line 261):

| Style             | Properties      |
|------------------|-----------------|
| ShortcutKeyStyle | Cyan fg, bold    |
| ShortcutDescStyle| DimGray fg       |

**Misc Styles** (line 271+):

| Style              | Properties           |
|-------------------|----------------------|
| LogoStyle         | Cyan fg, bold         |
| DimRowStyle       | DimGray fg            |
| DimTextStyle      | DimGray fg            |
| LogLevelErrorStyle| Red fg                |
| LogLevelWarnStyle | Yellow fg             |
| LogLevelDebugStyle| DimGray fg            |
| TitleBarStyle     | White fg, bold        |
| TitleBarRuleStyle | DimGray fg            |

### NO_COLOR Fallback Pattern

The `disableColors()` function (line 26) replaces every style variable. The pattern:

1. **Structural properties preserved**: Width, alignment, padding, border shape.
2. **Color removed**: No foreground/background color.
3. **Emphasis via bold/underline only**: Selected rows use bold+underline. Errors use bold. Everything else is plain.
4. **Dynamic style functions** (`StatusStyle`, `ResourceStyle`): Check `NoColor` bool at the top and return simplified styles.

### Adding New Styles Checklist

1. Define the colored version as a `var` in the appropriate section of `styles.go`.
2. Add a no-color replacement in `disableColors()` -- preserve structure (width, alignment, padding), remove all color, use bold/underline sparingly.
3. If the style depends on runtime data, make it a function with `if NoColor { ... }` guard.
4. Document the style in this catalog.
