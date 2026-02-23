package docker

import "time"

// ContainerInfo holds the displayable information for a container.
type ContainerInfo struct {
	ID      string // full container ID
	ShortID string // first 12 chars for display
	Name    string
	Image   string
	Status  string
	State   string // running, exited, paused, restarting, dead, created, removing
	Ports   string
	Created time.Time
	Started time.Time

	// Compose metadata
	ComposeProject string
	ComposeService string
}

// StatSnapshot holds a point-in-time resource usage snapshot.
type StatSnapshot struct {
	CPUPercent float64
	MemUsage   uint64
	MemLimit   uint64
	MemPercent float64
	NetRx      uint64
	NetTx      uint64
	PIDs       uint64
	Timestamp  time.Time
}

// LogLine represents a single log line from a container.
type LogLine struct {
	Line      string
	Stream    string // "stdout" or "stderr"
	Timestamp time.Time
}

// DockerEvent represents a container lifecycle event.
type DockerEvent struct {
	Action      string
	ContainerID string
	Name        string
	Timestamp   time.Time
}
