package app

import (
	"time"

	"github.com/k3vur/tug/internal/docker"
)

// TickMsg triggers periodic container list refresh.
type TickMsg time.Time

// ContainerListMsg carries a refreshed container list.
type ContainerListMsg struct {
	Containers []docker.ContainerInfo
	Err        error
}

// StatsMsg carries a stats snapshot for a container.
type StatsMsg struct {
	ContainerID string
	Stats       docker.StatSnapshot
	Err         error
}

// StatsAllMsg carries stats snapshots for all visible containers.
type StatsAllMsg struct {
	Stats map[string]docker.StatSnapshot
}

// LogBatchMsg carries a batch of log lines (flushed every 50ms).
type LogBatchMsg struct {
	ContainerID string
	Lines       []docker.LogLine
}

// LogErrMsg indicates the log stream encountered an error.
type LogErrMsg struct {
	ContainerID string
	Err         error
}

// DockerEventMsg indicates a container lifecycle event occurred.
type DockerEventMsg struct {
	Event docker.DockerEvent
}

// ContainerActionMsg carries the result of an action (stop, restart, remove).
type ContainerActionMsg struct {
	Action      string
	ContainerID string
	Name        string
	Err         error
}

// NotificationMsg shows a transient notification in the header.
type NotificationMsg struct {
	Text  string
	Level string // "success", "error", "info"
}

// ClearNotificationMsg dismisses the notification.
type ClearNotificationMsg struct{}

// ConnErrMsg indicates the Docker daemon is unreachable.
type ConnErrMsg struct {
	Err error
}

// InspectDataMsg carries the parsed inspect data for a container.
type InspectDataMsg struct {
	ContainerID string
	Data        *InspectData
	Err         error
}

// ConnOKMsg indicates the Docker daemon is reachable.
type ConnOKMsg struct{}

// SpinnerTickMsg drives the spinner animation for pending actions.
type SpinnerTickMsg struct{}

// ShellErrInfo holds information for the shell-not-available error dialog.
type ShellErrInfo struct {
	ContainerName string
	Err           error
}
