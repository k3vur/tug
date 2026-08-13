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
			name:  "empty returns blank",
			ports: nil,
			want:  "",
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
			want: "3000,5432,8080,84...",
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

func TestShortenImage_RegistryPrefixes(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"ghcr.io/org/image:v1", "org/image:v1"},
		{"gcr.io/project/image:latest", "project/image:latest"},
		{"registry.k8s.io/kube-proxy:v1.28", "kube-proxy:v1.28"},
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

func TestShortenImage_BareSha256(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "long bare sha256 truncated",
			input: "sha256:bc6c1e09a843da7191a25631adb08537bdcf0ee8c188bcb55ca",
			want:  "sha256:bc6c1e09a843",
		},
		{
			name:  "short bare sha256 unchanged",
			input: "sha256:abc123",
			want:  "sha256:abc123",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shortenImage(tt.input)
			if got != tt.want {
				t.Errorf("shortenImage(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestShortenImage_CombinedDockerIOPrefixAndSha256(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "docker.io prefix with sha256 digest",
			input: "docker.io/myorg/myapp@sha256:abcdef1234567890",
			want:  "myorg/myapp",
		},
		{
			name:  "docker.io/library prefix with sha256 digest",
			input: "docker.io/library/nginx@sha256:abcdef1234567890abcdef1234567890",
			want:  "nginx",
		},
		{
			name:  "no prefix no digest",
			input: "myapp:latest",
			want:  "myapp:latest",
		},
		{
			name:  "only sha256 digest no tag",
			input: "myapp@sha256:abc",
			want:  "myapp",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shortenImage(tt.input)
			if got != tt.want {
				t.Errorf("shortenImage(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFormatPorts_StableOrder(t *testing.T) {
	portsA := []container.PortSummary{
		{PublicPort: 9090, PrivatePort: 9090, Type: "tcp"},
		{PublicPort: 3000, PrivatePort: 3000, Type: "tcp"},
		{PublicPort: 8080, PrivatePort: 80, Type: "tcp"},
	}
	portsB := []container.PortSummary{
		{PublicPort: 3000, PrivatePort: 3000, Type: "tcp"},
		{PublicPort: 8080, PrivatePort: 80, Type: "tcp"},
		{PublicPort: 9090, PrivatePort: 9090, Type: "tcp"},
	}
	a := formatPorts(portsA)
	b := formatPorts(portsB)
	if a != b {
		t.Errorf("formatPorts produced different results for same ports in different order: %q vs %q", a, b)
	}
	if a != "3000,8080,9090" {
		t.Errorf("formatPorts() = %q, want %q", a, "3000,8080,9090")
	}
}

func TestFormatPorts_OnlyPrivatePorts(t *testing.T) {
	tests := []struct {
		name  string
		ports []container.PortSummary
		want  string
	}{
		{
			name: "single private port",
			ports: []container.PortSummary{
				{PrivatePort: 3306, Type: "tcp"},
			},
			want: "3306/tcp",
		},
		{
			name: "multiple private ports",
			ports: []container.PortSummary{
				{PrivatePort: 3306, Type: "tcp"},
				{PrivatePort: 5432, Type: "tcp"},
			},
			want: "3306/tcp,5432/tcp",
		},
		{
			name: "private port with udp type",
			ports: []container.PortSummary{
				{PrivatePort: 53, Type: "udp"},
			},
			want: "53/udp",
		},
		{
			name: "mixed private and public ports",
			ports: []container.PortSummary{
				{PublicPort: 8080, PrivatePort: 80, Type: "tcp"},
				{PrivatePort: 443, Type: "tcp"},
			},
			want: "443/tcp,8080",
		},
		{
			name: "duplicate private ports deduplicated",
			ports: []container.PortSummary{
				{PrivatePort: 3306, Type: "tcp"},
				{PrivatePort: 3306, Type: "tcp"},
			},
			want: "3306/tcp",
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
