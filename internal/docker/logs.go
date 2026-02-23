package docker

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"strings"
	"time"

	dockerclient "github.com/moby/moby/client"
)

// LogOptions configures log streaming.
type LogOptions struct {
	Tail       string
	Timestamps bool
}

// StreamLogs streams logs for a container, sending lines to the channel.
func (c *Client) StreamLogs(ctx context.Context, containerID string, opts LogOptions, ch chan<- LogLine) error {
	if opts.Tail == "" {
		opts.Tail = "200"
	}

	logOpts := dockerclient.ContainerLogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     true,
		Tail:       opts.Tail,
		Timestamps: opts.Timestamps,
	}

	reader, err := c.api.ContainerLogs(ctx, containerID, logOpts)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()

	// Check if container uses TTY
	inspect, err := c.InspectContainer(ctx, containerID)
	if err != nil {
		return err
	}

	if inspect.Config.Tty {
		return streamTTYLogs(ctx, reader, ch)
	}
	return streamMuxLogs(ctx, reader, ch)
}

func streamTTYLogs(ctx context.Context, reader io.Reader, ch chan<- LogLine) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		select {
		case ch <- LogLine{Line: line, Stream: "stdout", Timestamp: time.Now()}:
		case <-ctx.Done():
			return nil
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	return scanner.Err()
}

func streamMuxLogs(ctx context.Context, reader io.Reader, ch chan<- LogLine) error {
	header := make([]byte, 8)
	for {
		_, err := io.ReadFull(reader, header)
		if err != nil {
			if ctx.Err() != nil || err == io.EOF {
				return nil
			}
			return err
		}

		stream := "stdout"
		if header[0] == 2 {
			stream = "stderr"
		}

		size := binary.BigEndian.Uint32(header[4:8])
		if size == 0 {
			continue
		}

		payload := make([]byte, size)
		_, err = io.ReadFull(reader, payload)
		if err != nil {
			if ctx.Err() != nil || err == io.EOF {
				return nil
			}
			return err
		}

		text := strings.TrimRight(string(payload), "\n")
		for _, line := range strings.Split(text, "\n") {
			select {
			case ch <- LogLine{Line: line, Stream: stream, Timestamp: time.Now()}:
			case <-ctx.Done():
				return nil
			}
		}
	}
}
