package docker

import (
	"testing"

	"github.com/moby/moby/api/types/container"
)

func TestFormatPorts(t *testing.T) {
	tests := []struct {
		name  string
		ports []container.PortSummary
		want  string
	}{
		{
			name:  "empty returns dash",
			ports: nil,
			want:  "--",
		},
		{
			name: "single public port",
			ports: []container.PortSummary{
				{PublicPort: 8080, PrivatePort: 80, Type: "tcp"},
			},
			want: "8080",
		},
		{
			name: "private only port",
			ports: []container.PortSummary{
				{PrivatePort: 3306, Type: "tcp"},
			},
			want: "3306/tcp",
		},
		{
			name: "deduplication",
			ports: []container.PortSummary{
				{PublicPort: 8080, PrivatePort: 80, Type: "tcp"},
				{PublicPort: 8080, PrivatePort: 80, Type: "tcp"},
			},
			want: "8080",
		},
		{
			name: "truncation at 20 chars",
			ports: []container.PortSummary{
				{PublicPort: 8080, PrivatePort: 80, Type: "tcp"},
				{PublicPort: 8443, PrivatePort: 443, Type: "tcp"},
				{PublicPort: 9090, PrivatePort: 9090, Type: "tcp"},
				{PublicPort: 3000, PrivatePort: 3000, Type: "tcp"},
				{PublicPort: 5432, PrivatePort: 5432, Type: "tcp"},
			},
			want: "8080,8443,9090,30...",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatPorts(tt.ports)
			if got != tt.want {
				t.Errorf("formatPorts() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestShortenImage(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"nginx", "nginx"},
		{"docker.io/library/nginx", "nginx"},
		{"docker.io/grafana/grafana", "grafana/grafana"},
		{"myapp@sha256:abc123def456", "myapp"},
		{"docker.io/library/redis@sha256:abc123", "redis"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := shortenImage(tt.input)
			if got != tt.want {
				t.Errorf("shortenImage(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
