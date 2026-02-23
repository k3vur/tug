package docker

import (
	"testing"

	"github.com/moby/moby/api/types/container"
)

func TestCalculateCPUPercent(t *testing.T) {
	tests := []struct {
		name  string
		stats *container.StatsResponse
		want  float64
	}{
		{
			name:  "zero deltas",
			stats: &container.StatsResponse{},
			want:  0.0,
		},
		{
			name: "normal usage",
			stats: &container.StatsResponse{
				CPUStats: container.CPUStats{
					CPUUsage:    container.CPUUsage{TotalUsage: 200},
					SystemUsage: 1000,
					OnlineCPUs:  4,
				},
				PreCPUStats: container.CPUStats{
					CPUUsage:    container.CPUUsage{TotalUsage: 100},
					SystemUsage: 500,
				},
			},
			want: (100.0 / 500.0) * 4.0 * 100.0, // 80%
		},
		{
			name: "zero OnlineCPUs falls back to PercpuUsage",
			stats: &container.StatsResponse{
				CPUStats: container.CPUStats{
					CPUUsage: container.CPUUsage{
						TotalUsage:  200,
						PercpuUsage: []uint64{100, 100},
					},
					SystemUsage: 1000,
					OnlineCPUs:  0,
				},
				PreCPUStats: container.CPUStats{
					CPUUsage:    container.CPUUsage{TotalUsage: 100},
					SystemUsage: 500,
				},
			},
			want: (100.0 / 500.0) * 2.0 * 100.0, // 40%
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateCPUPercent(tt.stats)
			if got != tt.want {
				t.Errorf("calculateCPUPercent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCalculateMemPercent(t *testing.T) {
	tests := []struct {
		name  string
		usage uint64
		limit uint64
		want  float64
	}{
		{"zero limit", 100, 0, 0},
		{"zero usage", 0, 1000, 0},
		{"fifty percent", 500, 1000, 50.0},
		{"hundred percent", 1000, 1000, 100.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateMemPercent(tt.usage, tt.limit)
			if got != tt.want {
				t.Errorf("calculateMemPercent(%d, %d) = %v, want %v", tt.usage, tt.limit, got, tt.want)
			}
		})
	}
}
