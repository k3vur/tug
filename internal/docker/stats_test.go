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

func TestCalculateCPUPercent_ZeroOnlineCPUsAndNilPercpuUsage(t *testing.T) {
	// When both OnlineCPUs is 0 and PercpuUsage is nil/empty,
	// the function should fall back to cpus=1
	stats := &container.StatsResponse{
		CPUStats: container.CPUStats{
			CPUUsage: container.CPUUsage{
				TotalUsage:  200,
				PercpuUsage: nil, // nil
			},
			SystemUsage: 1000,
			OnlineCPUs:  0,
		},
		PreCPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 100},
			SystemUsage: 500,
		},
	}
	got := calculateCPUPercent(stats)
	// cpuDelta=100, systemDelta=500, cpus=1 (fallback)
	// (100/500) * 1 * 100 = 20.0
	want := 20.0
	if got != want {
		t.Errorf("calculateCPUPercent with zero OnlineCPUs and nil PercpuUsage = %v, want %v", got, want)
	}
}

func TestCalculateCPUPercent_ZeroOnlineCPUsAndEmptyPercpuUsage(t *testing.T) {
	stats := &container.StatsResponse{
		CPUStats: container.CPUStats{
			CPUUsage: container.CPUUsage{
				TotalUsage:  200,
				PercpuUsage: []uint64{}, // empty slice
			},
			SystemUsage: 1000,
			OnlineCPUs:  0,
		},
		PreCPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 100},
			SystemUsage: 500,
		},
	}
	got := calculateCPUPercent(stats)
	// cpuDelta=100, systemDelta=500, cpus=1 (len(empty)==0, fallback to 1)
	// (100/500) * 1 * 100 = 20.0
	want := 20.0
	if got != want {
		t.Errorf("calculateCPUPercent with zero OnlineCPUs and empty PercpuUsage = %v, want %v", got, want)
	}
}

func TestCalculateCPUPercent_ZeroCPUDeltaPositiveSystemDelta(t *testing.T) {
	stats := &container.StatsResponse{
		CPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 100},
			SystemUsage: 1000,
			OnlineCPUs:  4,
		},
		PreCPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 100}, // same as CPUStats, so cpuDelta is 0
			SystemUsage: 500,                                 // yields a positive systemDelta
		},
	}
	got := calculateCPUPercent(stats)
	// cpuDelta=0, systemDelta=500 => condition (systemDelta > 0 && cpuDelta > 0) is FALSE
	want := 0.0
	if got != want {
		t.Errorf("calculateCPUPercent with zero cpuDelta = %v, want %v", got, want)
	}
}

func TestCalculateCPUPercent_NegativeCPUDelta(t *testing.T) {
	// Container stats can theoretically have counter resets (current < previous).
	// The function should return 0 instead of wrapping via uint64 underflow.
	stats := &container.StatsResponse{
		CPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 50},
			SystemUsage: 1000,
			OnlineCPUs:  2,
		},
		PreCPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 100}, // current < pre => counter reset
			SystemUsage: 500,
		},
	}
	got := calculateCPUPercent(stats)
	if got != 0.0 {
		t.Errorf("calculateCPUPercent with counter reset = %v, want 0.0", got)
	}
}

func TestCalculateCPUPercent_NegativeSystemDelta(t *testing.T) {
	// System usage counter reset should also return 0.
	stats := &container.StatsResponse{
		CPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 200},
			SystemUsage: 100,
			OnlineCPUs:  2,
		},
		PreCPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 100},
			SystemUsage: 500, // current system < pre system => counter reset
		},
	}
	got := calculateCPUPercent(stats)
	if got != 0.0 {
		t.Errorf("calculateCPUPercent with system counter reset = %v, want 0.0", got)
	}
}
