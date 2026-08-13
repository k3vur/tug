// Package docker wraps the Moby SDK with convenience methods for container management.
package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	dockerclient "github.com/moby/moby/client"
)

// Client wraps the Docker SDK client with convenience methods.
type Client struct {
	api        *dockerclient.Client
	APIVersion string
	Host       string
}

// knownSocketPaths returns common Docker socket locations across runtimes.
// Evaluated lazily so HOME is resolved at call time, not package init.
func knownSocketPaths() []string {
	home := os.Getenv("HOME")
	if home == "" {
		return []string{"/var/run/docker.sock"}
	}
	return []string{
		"/var/run/docker.sock",
		filepath.Join(home, ".rd", "docker.sock"),
		filepath.Join(home, ".colima", "default", "docker.sock"),
		filepath.Join(home, ".docker", "run", "docker.sock"),
		filepath.Join(home, ".orbstack", "run", "docker.sock"),
	}
}

// NewClient creates a Docker client, discovering the socket path automatically.
func NewClient(host string) (*Client, error) {
	opts := []dockerclient.Opt{
		dockerclient.WithAPIVersionNegotiation(),
	}

	switch {
	case host != "":
		opts = append(opts, dockerclient.WithHost(host))
	case os.Getenv("DOCKER_HOST") != "":
		opts = append(opts, dockerclient.FromEnv)
	default:
		socketPath := discoverSocket()
		if socketPath != "" {
			opts = append(opts, dockerclient.WithHost("unix://"+socketPath))
		} else {
			opts = append(opts, dockerclient.FromEnv)
		}
	}

	api, err := dockerclient.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("creating docker client: %w", err)
	}

	c := &Client{
		api:  api,
		Host: api.DaemonHost(),
	}

	return c, nil
}

func discoverSocket() string {
	for _, path := range knownSocketPaths() {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err == nil && info.Mode()&os.ModeSocket != 0 {
			return path
		}
	}
	return ""
}

// Ping verifies connectivity to the Docker daemon.
func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	ping, err := c.api.Ping(ctx, dockerclient.PingOptions{})
	if err != nil {
		return fmt.Errorf("docker ping failed: %w", err)
	}
	c.APIVersion = ping.APIVersion
	return nil
}

// Close closes the underlying API client.
func (c *Client) Close() error {
	return c.api.Close()
}

// ContextName attempts to determine the active Docker context name from the host.
func (c *Client) ContextName() string {
	host := c.Host
	switch {
	case strings.Contains(host, ".rd/"):
		return "rancher-desktop"
	case strings.Contains(host, ".colima/"):
		return "colima"
	case strings.Contains(host, ".orbstack/"):
		return "orbstack"
	default:
		return "default"
	}
}
