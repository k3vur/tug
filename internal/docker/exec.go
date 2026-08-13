package docker

import (
	"context"
	"fmt"
	"os"
	"os/exec"
)

// Shells to try in order of preference.
var defaultShells = []string{"/bin/bash", "/bin/sh", "/bin/ash"}

// ExecShell runs an interactive shell in the container by handing off to the
// docker CLI. This is the most reliable approach for TTY sessions — the Docker
// SDK's hijacked connection has edge cases with resize signals and terminal
// restoration that the CLI handles correctly.
//
// The caller is expected to have already suspended the TUI (via tea.Exec).
func (c *Client) ExecShell(ctx context.Context, containerID string) *exec.Cmd {
	// We use docker exec -it via the CLI for maximum compatibility.
	// The shell detection happens inside the container.
	shellCmd := fmt.Sprintf(
		`for sh in %s; do if [ -x "$sh" ]; then exec "$sh"; fi; done; echo "No shell found" >&2; exit 1`,
		shellList(),
	)

	cmd := exec.CommandContext(ctx, "docker", "exec", "-it", containerID, "/bin/sh", "-c", shellCmd)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Pass DOCKER_HOST to the subprocess if a custom host was configured,
	// so the docker CLI talks to the same daemon as this TUI.
	if c.Host != "" {
		cmd.Env = append(os.Environ(), "DOCKER_HOST="+c.Host)
	}

	return cmd
}

func shellList() string {
	result := ""
	for i, sh := range defaultShells {
		if i > 0 {
			result += " "
		}
		result += sh
	}
	return result
}
