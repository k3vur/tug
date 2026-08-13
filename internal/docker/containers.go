package docker

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	dockerclient "github.com/moby/moby/client"
)

// ListContainers returns containers, optionally including stopped ones.
func (c *Client) ListContainers(ctx context.Context, all bool) ([]ContainerInfo, error) {
	opts := dockerclient.ContainerListOptions{All: all}
	if !all {
		opts.Filters = dockerclient.Filters{}.
			Add("status", "running").
			Add("status", "restarting").
			Add("status", "paused")
	}

	result, err := c.api.ContainerList(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}

	infos := make([]ContainerInfo, 0, len(result.Items))
	for _, ctr := range result.Items {
		name := ""
		if len(ctr.Names) > 0 {
			name = strings.TrimPrefix(ctr.Names[0], "/")
		}

		ports := formatPorts(ctr.Ports)
		started := time.Unix(ctr.Created, 0)

		shortID := ctr.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}

		info := ContainerInfo{
			ID:             ctr.ID,
			ShortID:        shortID,
			Name:           name,
			Image:          shortenImage(ctr.Image),
			Status:         ctr.Status,
			State:          string(ctr.State),
			Ports:          ports,
			Created:        time.Unix(ctr.Created, 0),
			Started:        started,
			ComposeProject: ctr.Labels["com.docker.compose.project"],
			ComposeService: ctr.Labels["com.docker.compose.service"],
		}
		infos = append(infos, info)
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].Name < infos[j].Name
	})

	return infos, nil
}

// StopContainer stops a container with the given timeout in seconds.
func (c *Client) StopContainer(ctx context.Context, id string, timeoutSecs int) error {
	timeout := timeoutSecs
	_, err := c.api.ContainerStop(ctx, id, dockerclient.ContainerStopOptions{Timeout: &timeout})
	return err
}

// RestartContainer restarts a container.
func (c *Client) RestartContainer(ctx context.Context, id string, timeoutSecs int) error {
	timeout := timeoutSecs
	_, err := c.api.ContainerRestart(ctx, id, dockerclient.ContainerRestartOptions{Timeout: &timeout})
	return err
}

// RemoveContainer removes a stopped container.
func (c *Client) RemoveContainer(ctx context.Context, id string) error {
	_, err := c.api.ContainerRemove(ctx, id, dockerclient.ContainerRemoveOptions{})
	return err
}

// PauseContainer pauses a running container.
func (c *Client) PauseContainer(ctx context.Context, id string) error {
	_, err := c.api.ContainerPause(ctx, id, dockerclient.ContainerPauseOptions{})
	return err
}

// UnpauseContainer unpauses a paused container.
func (c *Client) UnpauseContainer(ctx context.Context, id string) error {
	_, err := c.api.ContainerUnpause(ctx, id, dockerclient.ContainerUnpauseOptions{})
	return err
}

// InspectContainer returns detailed information about a container.
func (c *Client) InspectContainer(ctx context.Context, id string) (*container.InspectResponse, error) {
	result, err := c.api.ContainerInspect(ctx, id, dockerclient.ContainerInspectOptions{})
	if err != nil {
		return nil, err
	}
	return &result.Container, nil
}

func formatPorts(ports []container.PortSummary) string {
	if len(ports) == 0 {
		return ""
	}

	seen := make(map[string]bool)
	var parts []string
	for _, p := range ports {
		var s string
		if p.PublicPort != 0 {
			s = fmt.Sprintf("%d", p.PublicPort)
		} else {
			s = fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
		}
		if !seen[s] {
			seen[s] = true
			parts = append(parts, s)
		}
	}

	result := strings.Join(parts, ",")
	if len(result) > 20 {
		result = result[:17] + "..."
	}
	return result
}

func shortenImage(image string) string {
	// Strip common registry prefixes
	for _, prefix := range []string{
		"docker.io/library/",
		"docker.io/",
		"ghcr.io/",
		"gcr.io/",
		"registry.k8s.io/",
	} {
		image = strings.TrimPrefix(image, prefix)
	}
	// Strip sha256 digest suffix (e.g. myapp@sha256:abc...)
	if idx := strings.Index(image, "@sha256:"); idx != -1 {
		image = image[:idx]
	}
	// Handle bare sha256 references (e.g. sha256:abc123...)
	if strings.HasPrefix(image, "sha256:") {
		if len(image) > 19 {
			return image[:19]
		}
		return image
	}
	return image
}
