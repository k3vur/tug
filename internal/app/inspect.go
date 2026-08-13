package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
)

// InspectData holds parsed container inspection data for display.
type InspectData struct {
	// Container info
	ID            string
	Image         string
	Created       string
	Status        string
	Platform      string
	RestartPolicy string

	// Networks
	Networks []InspectNetwork

	// Ports
	Ports []InspectPort

	// Mounts
	Mounts []InspectMount

	// Environment variables
	EnvVars []InspectEnvVar
}

// InspectNetwork holds network details for display.
type InspectNetwork struct {
	Name    string
	IP      string
	Gateway string
}

// InspectPort holds port mapping details for display.
type InspectPort struct {
	ContainerPort string
	HostBinding   string
}

// InspectMount holds mount details for display.
type InspectMount struct {
	Source      string
	Destination string
	Mode        string
}

// InspectEnvVar holds an environment variable with redaction info.
type InspectEnvVar struct {
	Key       string
	Value     string
	Sensitive bool
}

// secretSubstrings are broad patterns that always indicate secrets.
var secretSubstrings = []string{"PASSWORD", "SECRET", "TOKEN", "CREDENTIALS"}

// secretSuffixes match env var names ending with these (e.g. API_KEY, SSH_KEY).
var secretSuffixes = []string{"_KEY", "_KEYS"}

// isSecretEnvVar checks if an environment variable name suggests a secret value.
func isSecretEnvVar(name string) bool {
	upper := strings.ToUpper(name)
	for _, pattern := range secretSubstrings {
		if strings.Contains(upper, pattern) {
			return true
		}
	}
	for _, suffix := range secretSuffixes {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	return false
}

// parseInspectData converts a Docker inspect response into displayable data.
func parseInspectData(resp *container.InspectResponse) *InspectData {
	data := &InspectData{}

	// Container info
	data.ID = resp.ID
	if len(data.ID) > 12 {
		data.ID = data.ID[:12]
	}
	data.Image = resp.Config.Image
	if resp.Image != "" && resp.Config.Image != "" {
		// Show image digest if available
		if strings.Contains(resp.Image, "sha256:") {
			digest := resp.Image
			if len(digest) > 19 {
				digest = digest[:19] + "..."
			}
			data.Image = resp.Config.Image + " (" + digest + ")"
		}
	}
	created, err := time.Parse(time.RFC3339Nano, resp.Created)
	if err == nil {
		data.Created = created.Format("2006-01-02 15:04:05 UTC")
	} else {
		data.Created = resp.Created
	}
	data.Status = fmt.Sprintf("%s (%s)", titleCase(string(resp.State.Status)), string(resp.State.Status))
	if resp.State.Running {
		startedAt, err := time.Parse(time.RFC3339Nano, resp.State.StartedAt)
		if err == nil {
			data.Status = fmt.Sprintf("Running (Up %s)", formatDuration(time.Since(startedAt)))
		}
	}
	data.Platform = resp.Platform
	if data.Platform == "" {
		data.Platform = "linux"
	}

	// Restart policy
	if resp.HostConfig != nil {
		data.RestartPolicy = string(resp.HostConfig.RestartPolicy.Name)
		if data.RestartPolicy == "" {
			data.RestartPolicy = "no"
		}
	}

	// Networks
	if resp.NetworkSettings != nil && resp.NetworkSettings.Networks != nil {
		names := make([]string, 0, len(resp.NetworkSettings.Networks))
		for name := range resp.NetworkSettings.Networks {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			net := resp.NetworkSettings.Networks[name]
			data.Networks = append(data.Networks, InspectNetwork{
				Name:    name,
				IP:      net.IPAddress.String(),
				Gateway: net.Gateway.String(),
			})
		}
	}

	// Ports
	if resp.HostConfig != nil && resp.HostConfig.PortBindings != nil {
		// Collect port keys as strings for stable ordering
		portStrs := make(map[string]bool)
		for port := range resp.HostConfig.PortBindings {
			portStrs[port.String()] = true
		}
		sortedKeys := make([]string, 0, len(portStrs))
		for k := range portStrs {
			sortedKeys = append(sortedKeys, k)
		}
		sort.Strings(sortedKeys)

		for _, portStr := range sortedKeys {
			// Find matching port
			for port, bindings := range resp.HostConfig.PortBindings {
				if port.String() != portStr {
					continue
				}
				if len(bindings) == 0 {
					data.Ports = append(data.Ports, InspectPort{
						ContainerPort: portStr,
						HostBinding:   "(not published)",
					})
					continue
				}
				for _, binding := range bindings {
					hostIP := binding.HostIP.String()
					if !binding.HostIP.IsValid() || hostIP == "" {
						hostIP = "0.0.0.0"
					}
					data.Ports = append(data.Ports, InspectPort{
						ContainerPort: portStr,
						HostBinding:   fmt.Sprintf("%s:%s", hostIP, binding.HostPort),
					})
				}
				break
			}
		}
	}

	// Mounts
	for _, mount := range resp.Mounts {
		mode := "rw"
		if !mount.RW {
			mode = "ro"
		}
		data.Mounts = append(data.Mounts, InspectMount{
			Source:      mount.Source,
			Destination: mount.Destination,
			Mode:        mode,
		})
	}

	// Environment variables
	if resp.Config != nil {
		for _, env := range resp.Config.Env {
			parts := strings.SplitN(env, "=", 2)
			key := parts[0]
			value := ""
			if len(parts) > 1 {
				value = parts[1]
			}
			data.EnvVars = append(data.EnvVars, InspectEnvVar{
				Key:       key,
				Value:     value,
				Sensitive: isSecretEnvVar(key),
			})
		}
	}

	return data
}
