# Tug -- UX Specification

**Version:** 1.0
**Date:** 2026-02-23
**Author:** UX Design (Claude)

---

## 1. Design Philosophy

This TUI is built for power users who are already comfortable with terminal
workflows. The guiding principles:

1. **Keyboard-first.** Every action is reachable from the keyboard. Mouse is
   supported but never required.
2. **One screen, zero tabs.** A single main view with modal overlays. No tab
   switching, no hidden panels. You see everything that matters at a glance.
3. **Opinionated defaults.** Show running containers by default, sort by name,
   use vim-style navigation. Configuration exists but the defaults should be
   good enough that most users never touch it.
4. **k9s muscle memory.** Borrow k9s's interaction vocabulary directly: `/` to
   filter, `?` for help, `l` for logs, `s` for shell, `Esc` to go back,
   `:` for commands. Users migrating from k9s should feel at home immediately.

---

## 2. Information Architecture

### 2.1 Default View: Running Containers

On launch the TUI shows **only running containers**. This matches the mental
model of "what is happening right now." Stopped/exited containers are one
keypress away (`a` to toggle "show all").

### 2.2 Container Data Model

Each row in the table represents one container. The columns are:

| Column     | Description                          | Width   | Truncation        |
|------------|--------------------------------------|---------|--------------------|
| NAME       | Container name                       | flex    | right-truncate ... |
| IMAGE      | Image name (without registry prefix) | flex    | right-truncate ... |
| STATUS     | Human-readable state                 | 12 char | never              |
| PORTS      | Published port mappings              | 20 char | right-truncate ... |
| CPU        | CPU usage percentage                 | 7 char  | never              |
| MEM        | Memory usage (e.g. 128M / 512M)     | 15 char | never              |
| UPTIME     | Relative time since started          | 10 char | never              |
| ID         | Short container ID (first 12 chars)  | 12 char | never              |

**Flex columns** (NAME, IMAGE) split the remaining horizontal space equally.
If the terminal is narrower than 120 columns, the PORTS column is hidden.
If narrower than 100 columns, CPU and MEM are also hidden.

### 2.3 Sorting

Default sort: **NAME ascending**. Available sort keys:

| Key   | Sort By    |
|-------|------------|
| `1`   | Name       |
| `2`   | Image      |
| `3`   | Status     |
| `4`   | CPU        |
| `5`   | Memory     |
| `6`   | Uptime     |

Pressing the same sort key again reverses the direction. The active sort column
is indicated by a `^` (ascending) or `v` (descending) marker in the column
header.

### 2.4 Filtering

Press `/` to open the filter bar at the bottom of the screen. Filtering is
**fuzzy** by default -- typing `post` would match a container named
`my-postgres-db`. The filter applies across NAME, IMAGE, and ID columns
simultaneously. Press `Esc` to clear the filter and dismiss the bar. Press
`Enter` to lock the filter and return focus to the table.

---

## 3. Layout & Visual Design

### 3.1 Main Screen

```
+----------------------------------------------------------------------+
| TUG       ctx: rancher-desktop     Containers: 7 running      |
|----------------------------------------------------------------------|
|  NAME              IMAGE            STATUS     PORTS    CPU  MEM  UP |
|  ------------------------------------------------------------------- |
|> api-server        myapp:latest     Running    8080     2%  128M  3h |
|  postgres-db       postgres:16      Running    5432     1%   64M  3h |
|  redis-cache       redis:7-alpine   Running    6379     0%   12M  3h |
|  nginx-proxy       nginx:1.25       Running  80,443     0%    8M  3h |
|  worker-1          myapp:latest     Running      --     5%  256M  2h |
|  worker-2          myapp:latest     Running      --     3%  210M  2h |
|  mailhog           mailhog:latest   Running    8025     0%   16M  1h |
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
|----------------------------------------------------------------------|
| <l>Logs <s>Shell <x>Stop <r>Restart <d>Delete </>Filter <?>Help     |
+----------------------------------------------------------------------+
```

**Header (1 line):** Application name on the left, Docker context in the
center, container count summary on the right. Background: dark blue.
Foreground: white.

**Table area (remaining height minus 2):** The full-width container list.
The selected row is highlighted with a reverse-video bar. The cursor indicator
`>` appears in column 0 of the selected row.

**Footer (1 line):** A persistent hint bar showing the most common actions.
Background: dark gray. Foreground: light gray. Action keys are highlighted in
a brighter color (cyan).

### 3.2 Color Scheme

Container states use color on the STATUS column text:

| State       | Color          | Example Text  |
|-------------|----------------|---------------|
| Running     | Green          | `Running`     |
| Restarting  | Yellow         | `Restarting`  |
| Paused      | Yellow         | `Paused`      |
| Exited (0)  | Gray           | `Exited (0)`  |
| Exited (>0) | Red            | `Exited (1)`  |
| Created     | Blue           | `Created`     |
| Dead        | Red, bold      | `Dead`        |
| Removing    | Yellow, italic | `Removing`    |

Resource usage colors (CPU and MEM):

| Threshold | Color  |
|-----------|--------|
| < 50%     | Green  |
| 50-80%    | Yellow |
| > 80%     | Red    |

The selected row uses **reverse video** (swap foreground/background) so it
remains readable regardless of the status color.

### 3.3 Responsive Behavior

The layout adapts to terminal width:

| Terminal Width | Layout                                                    |
|----------------|-----------------------------------------------------------|
| >= 60 cols     | Table (visible columns below)                              |
| 24-59 cols     | Compact two-line cards (name/state, image/CPU/mem)         |
| < 24 cols      | Fitted "terminal too small" message                        |

Heights below 4 rows show the same fitted message. An initial `0x0` size
renders nothing until the first resize event arrives.

Table columns by width:

| Terminal Width | Visible Columns                             |
|----------------|---------------------------------------------|
| >= 120 cols    | NAME, IMAGE, STATUS, PORTS, CPU, MEM, UP    |
| 100-119 cols   | NAME, IMAGE, STATUS, PORTS, UP              |
| 80-99 cols     | NAME, IMAGE, STATUS, UP                     |
| < 80 cols      | NAME, IMAGE, STATUS                         |

The ID column is hidden by default but can be toggled with `i`.

#### Compact mode (24-59 columns)

Designed for phone SSH sessions. Each container takes exactly two rows:

```text
TUG  home-lab                       2/3
> postgres-db                     exited
  postgres:16                      -- --
  web-server                     running
  nginx:1.27                    0.3% 41M

 l logs  enter info  ? help
```

- One-line header: `TUG <context> <running>/<total>`. The context truncates
  first; the counts are preserved.
- Row 1: cursor, name, right-aligned state (or pending action).
- Row 2: image (or short ID with `i`), right-aligned CPU and memory.
- Ports, uptime, and status-group separators are omitted; inspect shows the
  details. Stopped containers show `--` for CPU and memory.
- Footer priority: active input, notification, filter/running-only indicator,
  then the short hints.
- Page up/down move by half the visible card count. The selected card is kept
  fully visible on resize.

All other screens (logs, inspect, help, dialogs, disconnected views) are
clipped, wrapped, or scrolled to the terminal width. In compact mode the log
viewer shows one logical line per row and keeps long lines unwrapped, but
they are horizontally pannable (Left/Right or `h`/`l`, 8-cell steps, also via
mouse wheel); `w` explains that wrapping needs 60+ columns. Help becomes a
stacked, scrollable list (`j`/`k`, `g`/`G`, `Ctrl-d`/`Ctrl-u`).

---

## 4. Navigation

### 4.1 Movement Keys

| Key              | Action                          |
|------------------|---------------------------------|
| `j` / Down       | Move cursor down one row        |
| `k` / Up         | Move cursor up one row          |
| `g` / Home       | Jump to first row               |
| `G` / End        | Jump to last row                |
| `Ctrl-d`         | Page down (half screen)         |
| `Ctrl-u`         | Page up (half screen)           |

Both vim-style and arrow key navigation are supported. No configuration needed.

### 4.2 Mouse Support

- **Click** on a container row (wide layout) or either line of a card (compact
  layout) to select **and inspect** it — the same result as pressing `Enter`.
- **Scroll wheel** moves the selection up/down one container, like `k`/`j`.
  It never opens inspect.
- On the **logs**, **inspect/describe** and **help** screens, the wheel scrolls
  exactly like the Up/Down arrow keys, including follow-mode changes and
  offset clamping. Left clicks are inert there.
- In **logs**, horizontal wheel events pan sideways, and Shift+vertical wheel
  pans too (Shift+wheel-up pans left, Shift+wheel-down pans right).
- Mouse reporting is enabled by default through `WithMouseCellMotion`.
- Footer action labels are not clickable, and there is no config switch to
  disable mouse input.
- Mouse events are ignored in dialogs, input modes (filter, command, log
  search) and disconnected views, and main-list clicks on headers, footers,
  blank padding and the status separator. Horizontal wheel events outside the
  log screen are inert.

---

## 5. Actions & Interaction Patterns

### 5.1 Action Keybindings

All actions operate on the currently selected (highlighted) container.

| Key     | Action           | Confirmation? | Description                            |
|---------|------------------|---------------|----------------------------------------|
| `Enter` | Inspect          | No            | Full-screen detail view of container   |
| `l`     | Logs             | No            | Full-screen scrollable log viewer      |
| `s`     | Shell            | No            | Attach interactive shell               |
| `x`     | Stop             | Yes           | Stop the container (SIGTERM)           |
| `r`     | Restart          | No            | Restart the container                  |
| `d`     | Delete           | Yes           | Remove the container (must be stopped) |
| `p`     | Pause/Unpause    | No            | Toggle pause state                     |
| `a`     | Toggle All       | No            | Show/hide stopped containers           |
| `i`     | Toggle ID column | No            | Show/hide container ID column          |
| `/`     | Filter           | No            | Open filter input bar                  |
| `:`     | Command mode     | No            | Open command input bar                 |
| `?`     | Help             | No            | Full-screen help overlay               |
| `q`     | Quit             | No            | Exit the TUI                           |
| `Ctrl-c`| Quit             | No            | Exit the TUI                           |
| `Esc`   | Back/Cancel      | No            | Dismiss overlay / cancel action        |

### 5.2 Confirmation Dialog

Destructive actions (stop, delete) show an inline confirmation:

```
+----------------------------------------------------------------------+
|                                                                      |
|  ... container list ...                                              |
|                                                                      |
|  +----------------------------------------------+                   |
|  |  Stop container "api-server"?                 |                   |
|  |                                               |                   |
|  |              [Y]es    [N]o                    |                   |
|  +----------------------------------------------+                   |
|                                                                      |
|----------------------------------------------------------------------|
| <l>Logs <s>Shell <x>Stop <r>Restart <d>Delete </>Filter <?>Help     |
+----------------------------------------------------------------------+
```

- Press `y` or `Enter` to confirm.
- Press `n` or `Esc` to cancel.
- The dialog is a centered floating box. The table behind it is dimmed.

### 5.3 Command Mode

Press `:` to enter command mode. A single-line input appears at the bottom,
replacing the hint bar:

```
:_
```

Available commands:

| Command             | Description                                       |
|---------------------|---------------------------------------------------|
| `:q` / `:quit`      | Exit the TUI                                      |
| `:filter <text>`    | Same as pressing `/` then typing `<text>`         |
| `:sort <column>`    | Sort by column name (e.g. `:sort cpu`)            |
| `:all`              | Toggle showing all containers                     |
| `:pull <image>`     | Pull an image (shows progress in status bar)      |
| `:run <image>`      | Quick-run a container (advanced, opens sub-dialog)|

Commands auto-complete with `Tab`. Unknown commands show an inline error
message in red that auto-dismisses after 3 seconds.

---

## 6. Overlay Screens

All overlays are full-screen takeovers. Press `Esc` to return to the main
container list from any overlay.

### 6.1 Log Viewer

Triggered by pressing `l` on a selected container.

```
+----------------------------------------------------------------------+
| LOGS: api-server                                    [Follow: ON]     |
|----------------------------------------------------------------------|
| 2026-02-23T10:22:01Z  INFO  Server starting on :8080                 |
| 2026-02-23T10:22:01Z  INFO  Connected to database                   |
| 2026-02-23T10:22:02Z  INFO  Migrations complete                     |
| 2026-02-23T10:22:02Z  INFO  Ready to accept connections             |
| 2026-02-23T10:23:15Z  INFO  GET /health 200 1ms                     |
| 2026-02-23T10:23:15Z  INFO  GET /api/users 200 12ms                 |
| 2026-02-23T10:24:01Z  WARN  Slow query detected (234ms)             |
| 2026-02-23T10:24:01Z  INFO  POST /api/orders 201 45ms               |
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
|----------------------------------------------------------------------|
| <f>Follow <w>Wrap </>Search <t>Timestamps <Esc>Back                  |
+----------------------------------------------------------------------+
```

**Behavior:**

- Opens with **follow mode ON** by default. New log lines stream in at the
  bottom, and the view auto-scrolls.
- Pressing `f` toggles follow mode. When off, the user can scroll freely
  with `j`/`k`/`Ctrl-d`/`Ctrl-u`/`g`/`G`.
- Scrolling manually automatically disables follow mode. Pressing `f` or
  `G` (jump to end) re-enables it.
- Pressing `/` opens a search bar. Matches are highlighted in yellow.
  `n` goes to next match, `N` goes to previous.
- Pressing `w` toggles line wrapping (default: ON). Terminals narrower than
  60 columns always clip long lines one per row; `w` then reports that
  wrapping needs 60+ columns.
- Pressing `t` toggles timestamp display.
- The log buffer holds the **last 10,000 lines** in memory. Older lines are
  discarded.
- The header shows the container name and the follow-mode indicator.

### 6.2 Shell Session

Triggered by pressing `s` on a selected container.

```
+----------------------------------------------------------------------+
| SHELL: api-server (/bin/sh)                         <Ctrl-q> Exit    |
|----------------------------------------------------------------------|
| /app $ ls                                                            |
| Dockerfile  main.go  go.mod  go.sum                                 |
| /app $ _                                                             |
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
+----------------------------------------------------------------------+
```

**Behavior:**

- The TUI hands off the full terminal to `docker exec -it <container> <shell>`.
  This is a **full terminal handoff**, not an embedded pane. The TUI suspends
  itself and resumes when the shell session ends.
- Shell detection order: try `/bin/bash`, then `/bin/sh`, then `/bin/ash`.
  If none work, show an error (see section 8.2).
- Exit the shell session by:
  - Typing `exit` in the shell (normal shell exit).
  - Pressing `Ctrl-d` (EOF, standard shell behavior).
  - Pressing `Ctrl-q` (TUI-specific escape hatch, documented in header).
- After the shell session ends, the TUI resumes and the user is back at the
  container list with the same selection and scroll position preserved.

### 6.3 Container Inspect / Detail View

Triggered by pressing `Enter` on a selected container.

```
+----------------------------------------------------------------------+
| INSPECT: api-server                                                  |
|----------------------------------------------------------------------|
| ID:         a1b2c3d4e5f6                                            |
| Image:      myapp:latest (sha256:abc123...)                         |
| Created:    2026-02-23 07:22:00 UTC                                 |
| Status:     Running (Up 3 hours)                                    |
| Platform:   linux/arm64                                              |
| Restart:    unless-stopped                                           |
|----------------------------------------------------------------------|
| NETWORK                                                              |
|   bridge    172.17.0.5    gateway: 172.17.0.1                       |
|----------------------------------------------------------------------|
| PORTS                                                                |
|   8080/tcp -> 0.0.0.0:8080                                          |
|----------------------------------------------------------------------|
| MOUNTS                                                               |
|   /app/data -> /var/lib/data (rw)                                   |
|----------------------------------------------------------------------|
| ENVIRONMENT                                                          |
|   DATABASE_URL=postgres://db:5432/myapp                              |
|   REDIS_URL=redis://redis:6379                                       |
|   LOG_LEVEL=info                                                     |
|----------------------------------------------------------------------|
| <l>Logs <s>Shell <x>Stop <r>Restart <Esc>Back                       |
+----------------------------------------------------------------------+
```

**Behavior:**

- Scrollable with `j`/`k` if the content overflows the screen.
- The action keys (`l`, `s`, `x`, `r`) work from this view too, operating on
  the inspected container.
- Environment variables are shown but values matching common secret patterns
  (containing `PASSWORD`, `SECRET`, `TOKEN`, `KEY`) are redacted as `*****`
  unless the user presses `Ctrl-s` to reveal them.

### 6.4 Help Overlay

Triggered by pressing `?`.

```
+----------------------------------------------------------------------+
| HELP                                                                 |
|----------------------------------------------------------------------|
| NAVIGATION                              ACTIONS                      |
|   j/k, Up/Down .... Move cursor           l .......... View logs     |
|   g/G, Home/End ... Jump top/bottom        s .......... Shell into   |
|   Ctrl-d/u ........ Page down/up           x .......... Stop         |
|   Enter ........... Inspect                r .......... Restart      |
|                                            d .......... Delete       |
| FILTERING & SORTING                       p .......... Pause toggle  |
|   / ............... Filter                                           |
|   1-6 ............. Sort by column       DISPLAY                     |
|   : ............... Command mode           a .......... Toggle all   |
|                                            i .......... Toggle IDs   |
| GENERAL                                                              |
|   ? ............... This help            LOG VIEWER                   |
|   q, Ctrl-c ...... Quit                   f .......... Follow        |
|   Esc ............. Back / Cancel          w .......... Wrap lines    |
|                                            / .......... Search       |
|----------------------------------------------------------------------|
| Press Esc to close                                                   |
+----------------------------------------------------------------------+
```

---

## 7. Data Refresh & Performance

### 7.1 Polling Strategy

- **Container list:** Poll `docker ps` (or Docker API equivalent) every
  **2 seconds**. This is fast enough to feel live without hammering the daemon.
- **Resource stats (CPU/MEM):** Poll `docker stats --no-stream` every
  **3 seconds**. Stats lag slightly behind the container list, which is fine.
- **Logs:** Stream via `docker logs --follow`. No polling; this is a
  persistent connection.

### 7.2 Rendering

- Use differential rendering. Only redraw cells whose values changed since
  the last frame.
- The table row order is stable between refreshes. Containers do not jump
  around unless the sort order actually changes.
- When a container disappears (stopped and "show all" is off), it fades from
  the list on the next refresh. No animation -- it simply vanishes. The cursor
  moves to the nearest remaining row.

### 7.3 Startup

On startup:

1. Attempt to connect to the Docker daemon.
2. If successful, render the main screen immediately with a "Loading..." row.
3. First data arrives within ~500ms. Replace "Loading..." with real data.
4. If connection fails, show the error screen (see section 8.1).

---

## 8. Error States & Edge Cases

### 8.1 Docker Daemon Not Running

Full-screen error. No table, no footer. Just a centered message:

```
+----------------------------------------------------------------------+
|                                                                      |
|                                                                      |
|                                                                      |
|                                                                      |
|           Cannot connect to the Docker daemon.                       |
|                                                                      |
|           Is Docker (or Rancher Desktop) running?                    |
|                                                                      |
|           Error: connection refused at unix:///var/run/docker.sock   |
|                                                                      |
|           Retrying every 5 seconds...                                |
|           Press q to quit.                                           |
|                                                                      |
|                                                                      |
|                                                                      |
+----------------------------------------------------------------------+
```

The TUI retries the connection every 5 seconds. When the daemon comes up,
it automatically transitions to the main screen. No restart needed.

### 8.2 Shell Not Available

When the user presses `s` on a container that has no shell (e.g., a
`FROM scratch` or distroless image):

```
+----------------------------------------------+
|  Cannot open shell in "api-server"           |
|                                               |
|  No shell found. Tried:                      |
|    /bin/bash  -- not found                   |
|    /bin/sh    -- not found                   |
|    /bin/ash   -- not found                   |
|                                               |
|  This container may use a distroless or      |
|  scratch base image with no shell.           |
|                                               |
|              [OK]                             |
+----------------------------------------------+
```

Press `Enter` or `Esc` to dismiss.

### 8.3 Container Disappears During Action

If the user triggers an action on a container and the container disappears
(removed externally) before the action completes:

- Show a transient notification in the header area:
  `Container "api-server" no longer exists.`
- The notification auto-dismisses after 4 seconds.
- Return focus to the container list.

### 8.4 Permission Denied

If the Docker socket requires elevated permissions:

```
+----------------------------------------------+
|  Permission denied                           |
|                                               |
|  Cannot access the Docker socket.            |
|  Try running with sudo or adding your user   |
|  to the "docker" group.                      |
|                                               |
|  Error: permission denied while trying to    |
|  connect to /var/run/docker.sock             |
|                                               |
|              Press q to quit.                |
+----------------------------------------------+
```

### 8.5 No Containers

When there are zero containers (either none running, or none at all):

```
+----------------------------------------------------------------------+
| TUG       ctx: rancher-desktop     Containers: 0 running      |
|----------------------------------------------------------------------|
|  NAME              IMAGE            STATUS     PORTS    CPU  MEM  UP |
|  ------------------------------------------------------------------- |
|                                                                      |
|                                                                      |
|                    No running containers.                             |
|              Press 'a' to show stopped containers.                   |
|                                                                      |
|                                                                      |
|                                                                      |
|----------------------------------------------------------------------|
| <l>Logs <s>Shell <x>Stop <r>Restart <d>Delete </>Filter <?>Help     |
+----------------------------------------------------------------------+
```

If "show all" is on and there are still zero containers, the message changes
to: `No containers found. Use ':run <image>' to start one.`

### 8.6 Extremely Long Container Lists

If there are more than 100 containers, the search/filter bar shows a count:
`Filter (showing 23 of 147):`. Scrolling performance must remain smooth.
Virtual scrolling should be used so that only visible rows are rendered.

---

## 9. Notifications & Transient Messages

Transient notifications appear in the header bar, right-aligned, and
auto-dismiss after 4 seconds. They are used for:

- Action confirmations: `Container "api-server" stopped.`
- Action errors: `Failed to restart "worker-1": timeout`
- Filter results: `Filter matched 3 of 12 containers`

Only one notification is shown at a time. New notifications replace old ones.

Color coding:
- Success: green text
- Error: red text
- Info: yellow text

---

## 10. Configuration (Optional)

The TUI should work perfectly with zero configuration. For users who want to
customize, a YAML config file at `~/.config/tug/config.yaml`:

```yaml
# All fields are optional. These are the defaults.
refresh:
  containers: 2s
  stats: 3s

display:
  show_all: false          # Show stopped containers by default
  mouse: true              # Enable mouse support
  default_sort: name       # name, image, status, cpu, mem, uptime
  sort_ascending: true
  show_id: false           # Show container ID column
  timestamps_in_logs: true

keys:
  # Keybindings can be remapped. Key names follow tcell conventions.
  logs: "l"
  shell: "s"
  stop: "x"
  restart: "r"
  delete: "d"
  filter: "/"
  help: "?"
  quit: "q"

shell:
  # Ordered list of shells to try when opening a shell session.
  preference:
    - /bin/bash
    - /bin/sh
    - /bin/ash

secrets:
  # Patterns to redact in inspect view. Regex supported.
  redact_patterns:
    - "PASSWORD"
    - "SECRET"
    - "TOKEN"
    - "KEY"
    - "CREDENTIALS"
```

---

## 11. Accessibility Notes

- All colors are chosen to be distinguishable for the three common forms of
  color vision deficiency. Green/red states additionally use text labels, so
  color is never the sole indicator of state.
- The TUI works in monochrome mode. If `NO_COLOR` or `TERM=dumb` is set,
  all color is disabled and the selected row uses bold + underline instead of
  reverse video.
- Screen reader support is limited (this is a TUI), but the help overlay is
  structured clearly enough to be parsable.

---

## 12. Keyboard Reference Card

This is the complete keybinding reference, suitable for printing or a man page.

```
TUG -- KEYBOARD REFERENCE

MAIN VIEW
  Navigation
    j / Down .............. Move down
    k / Up ................ Move up
    g / Home .............. Jump to top
    G / End ............... Jump to bottom
    Ctrl-d ................ Page down
    Ctrl-u ................ Page up

  Actions
    Enter ................. Inspect container
    l ..................... View logs
    s ..................... Shell into container
    x ..................... Stop container (confirm)
    r ..................... Restart container
    d ..................... Delete container (confirm)
    p ..................... Pause / Unpause

  Display
    a ..................... Toggle show all containers
    i ..................... Toggle container ID column
    1-6 .................. Sort by column (press again to reverse)

  Search & Command
    / ..................... Filter containers
    : ..................... Command mode

  General
    ? ..................... Help
    q / Ctrl-c ........... Quit
    Esc .................. Back / Cancel / Clear filter

LOG VIEWER
    j / k ................ Scroll up/down
    g / G ................ Jump to top/bottom
    Ctrl-d / Ctrl-u ...... Page down/up
    f .................... Toggle follow mode
    w .................... Toggle line wrap
    t .................... Toggle timestamps
    / .................... Search in logs
    n / N ................ Next/previous search match
    Esc .................. Back to main view

INSPECT VIEW
    j / k ................ Scroll up/down
    l .................... View logs (of this container)
    s .................... Shell (into this container)
    x .................... Stop (this container)
    r .................... Restart (this container)
    Ctrl-s ............... Reveal redacted secrets
    Esc .................. Back to main view

CONFIRMATION DIALOGS
    y / Enter ............ Confirm
    n / Esc .............. Cancel
```

---

## 13. Screen Flow Diagram

```
                    +------------------+
                    |   Startup        |
                    +--------+---------+
                             |
                    +--------v---------+
                    |  Docker daemon   +----NO----> Error Screen
                    |  reachable?      |            (auto-retry)
                    +--------+---------+
                             |
                            YES
                             |
                    +--------v---------+
             +----->|  Main View       |<----- Esc ---+----+----+
             |      |  (Container List)|               |    |    |
             |      +--+----+----+-----+               |    |    |
             |         |    |    |                      |    |    |
             |     Enter    l    s                      |    |    |
             |         |    |    |                      |    |    |
             |  +------v-+  | +--v---------+           |    |    |
             |  |Inspect |  | |Shell       |           |    |    |
             |  |View    |  | |(full term  |           |    |    |
             |  |        |  | | handoff)   |           |    |    |
             |  +---+----+  | +--+---------+           |    |    |
             |      |       |    |                     |    |    |
             | l/s from     |  exit/Ctrl-d             |    |    |
             | inspect      |    |                     |    |    |
             |      |       |    +------->-------------+    |    |
             |      +-------+                               |    |
             |              |                               |    |
             |       +------v------+                        |    |
             |       | Log Viewer  +--- Esc ----------------+    |
             |       +-------------+                             |
             |                                                   |
             |       +-------------+                             |
             +-------+ Help        +--- Esc ---------------------+
                     | Overlay     |
                     +-------------+
```

---

## 14. Implementation Recommendations

While this is a UX spec and not an engineering doc, the following
recommendations support the UX goals:

- **Language:** Go. It produces a single binary, has excellent terminal UI
  libraries, and matches the Docker/k9s ecosystem.
- **TUI Framework:** [Bubble Tea](https://github.com/charmbracelet/bubbletea)
  with the [Bubbles](https://github.com/charmbracelet/bubbles) component
  library. The Model-View-Update architecture maps cleanly to this spec.
  Use [Lip Gloss](https://github.com/charmbracelet/lipgloss) for styling.
- **Docker Interaction:** Use the official Docker SDK for Go
  (`github.com/docker/docker/client`) rather than shelling out to the `docker`
  CLI. The SDK provides structured data and streaming APIs for logs and stats.
- **Shell Handoff:** Use `tea.Exec()` in Bubble Tea to hand off the terminal
  to the `docker exec` process. This suspends the TUI cleanly and resumes it
  when the subprocess exits.

---

## 15. Summary of Key Design Decisions

| Decision                        | Rationale                                       |
|---------------------------------|-------------------------------------------------|
| Single main view, no tabs       | Simpler mental model. Overlays for detail.       |
| Running containers only default | Matches "what's happening now" mental model.     |
| vim + arrow key navigation      | Serve both vim users and everyone else.          |
| `x` for stop (not `s`)         | `s` is shell. `x` evokes "kill/cross out."       |
| Full terminal handoff for shell | Embedded terminals are buggy. Handoff is clean.  |
| Full screen log viewer          | Split panes add complexity with little benefit.  |
| Confirmation only for stop/delete| Don't slow down non-destructive actions.        |
| Fuzzy filter across all columns | Power users expect fuzzy search everywhere.      |
| Auto-retry on daemon disconnect | Don't force restart when daemon restarts.        |
| Secrets redacted in inspect     | Prevent shoulder-surfing; reveal on demand.      |
