// Package app implements the Bubble Tea application model, commands, and views.
package app

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k3vur/tug/internal/docker"
)

func fetchContainers(client *docker.Client, showStopped bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		containers, err := client.ListContainers(ctx, showStopped)
		return ContainerListMsg{Containers: containers, Err: err}
	}
}

func tickEvery(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

func stopContainer(client *docker.Client, id, name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := client.StopContainer(ctx, id, 10)
		return ContainerActionMsg{Action: "stop", ContainerID: id, Name: name, Err: err}
	}
}

func restartContainer(client *docker.Client, id, name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := client.RestartContainer(ctx, id, 10)
		return ContainerActionMsg{Action: "restart", ContainerID: id, Name: name, Err: err}
	}
}

func removeContainer(client *docker.Client, id, name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := client.RemoveContainer(ctx, id)
		return ContainerActionMsg{Action: "delete", ContainerID: id, Name: name, Err: err}
	}
}

func pauseContainer(client *docker.Client, id, name string, paused bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var err error
		action := "pause"
		if paused {
			err = client.UnpauseContainer(ctx, id)
			action = "unpause"
		} else {
			err = client.PauseContainer(ctx, id)
		}
		return ContainerActionMsg{Action: action, ContainerID: id, Name: name, Err: err}
	}
}

func pingDocker(client *docker.Client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Ping(ctx); err != nil {
			return ConnErrMsg{Err: err}
		}
		return ConnOKMsg{}
	}
}

func clearNotificationAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(_ time.Time) tea.Msg {
		return ClearNotificationMsg{}
	})
}

// fetchInspectData fetches and parses the full inspect data for a container.
func fetchInspectData(client *docker.Client, containerID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		resp, err := client.InspectContainer(ctx, containerID)
		if err != nil {
			return InspectDataMsg{ContainerID: containerID, Err: err}
		}
		data := parseInspectData(resp)
		return InspectDataMsg{ContainerID: containerID, Data: data}
	}
}

// listenForEvent waits for a single event from the shared event channel
// and returns it as a message. This is called repeatedly to keep listening.
func listenForEvent(eventCh <-chan docker.DockerEvent) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-eventCh
		if !ok {
			return nil
		}
		return DockerEventMsg{Event: event}
	}
}

// startEventStream starts a persistent event subscription goroutine.
// Returns the event channel and a cancel function.
func startEventStream(client *docker.Client) (ch <-chan docker.DockerEvent, cancel context.CancelFunc) {
	ctx, cancelFn := context.WithCancel(context.Background())
	eventCh := make(chan docker.DockerEvent, 64)
	go func() {
		defer close(eventCh)
		_ = client.SubscribeEvents(ctx, eventCh)
	}()
	return eventCh, cancelFn
}

// fetchAllStats fetches one-shot stats for a list of container IDs.
func fetchAllStats(client *docker.Client, ids []string) tea.Cmd {
	return func() tea.Msg {
		results := make(map[string]docker.StatSnapshot)
		for _, id := range ids {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			ch := make(chan docker.StatSnapshot, 1)
			go func(cid string) {
				_ = client.StreamStats(ctx, cid, ch)
			}(id)
			select {
			case stats := <-ch:
				results[id] = stats
			case <-ctx.Done():
			}
			cancel()
		}
		return StatsAllMsg{Stats: results}
	}
}

// streamLogsCmd starts streaming logs for a container, batching lines every 50ms.
// The goroutine runs until ctx is cancelled. Each call returns one batch; the
// caller must re-invoke with the SAME ctx to get the next batch.
func streamLogsCmd(client *docker.Client, containerID string, ctx context.Context, logCh chan docker.LogLine) tea.Cmd {
	return func() tea.Msg {
		batch := make([]docker.LogLine, 0, 64)
		timer := time.NewTimer(50 * time.Millisecond)
		defer timer.Stop()

		for {
			select {
			case line, ok := <-logCh:
				if !ok {
					if len(batch) > 0 {
						return LogBatchMsg{ContainerID: containerID, Lines: batch}
					}
					return LogErrMsg{ContainerID: containerID}
				}
				batch = append(batch, line)
				if len(batch) >= 100 {
					return LogBatchMsg{ContainerID: containerID, Lines: batch}
				}
			case <-timer.C:
				if len(batch) > 0 {
					return LogBatchMsg{ContainerID: containerID, Lines: batch}
				}
				timer.Reset(50 * time.Millisecond)
			case <-ctx.Done():
				return LogErrMsg{ContainerID: containerID}
			}
		}
	}
}

// startLogStream starts a persistent log streaming goroutine for a container.
// Returns the log line channel.
func startLogStream(client *docker.Client, containerID string, ctx context.Context) chan docker.LogLine {
	ch := make(chan docker.LogLine, 256)
	go func() {
		defer close(ch)
		_ = client.StreamLogs(ctx, containerID, docker.LogOptions{
			Tail:       "500",
			Timestamps: true,
		}, ch)
	}()
	return ch
}
