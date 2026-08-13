package docker

import (
	"context"
	"encoding/json"
	"time"

	"github.com/moby/moby/api/types/container"
	dockerclient "github.com/moby/moby/client"
)

// StreamStats streams resource usage stats for a container.
func (c *Client) StreamStats(ctx context.Context, containerID string, ch chan<- StatSnapshot) error {
	result, err := c.api.ContainerStats(ctx, containerID, dockerclient.ContainerStatsOptions{Stream: true})
	if err != nil {
		return err
	}
	defer func() { _ = result.Body.Close() }()

	decoder := json.NewDecoder(result.Body)
	for {
		var stats container.StatsResponse
		if err := decoder.Decode(&stats); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		snapshot := StatSnapshot{
			CPUPercent: calculateCPUPercent(&stats),
			MemUsage:   stats.MemoryStats.Usage,
			MemLimit:   stats.MemoryStats.Limit,
			MemPercent: calculateMemPercent(stats.MemoryStats.Usage, stats.MemoryStats.Limit),
			PIDs:       stats.PidsStats.Current,
			Timestamp:  time.Now(),
		}

		for _, net := range stats.Networks {
			snapshot.NetRx += net.RxBytes
			snapshot.NetTx += net.TxBytes
		}

		select {
		case ch <- snapshot:
		case <-ctx.Done():
			return nil
		}
	}
}

func calculateCPUPercent(stats *container.StatsResponse) float64 {
	// Guard against counter resets where current < previous (uint64 underflow)
	if stats.CPUStats.CPUUsage.TotalUsage < stats.PreCPUStats.CPUUsage.TotalUsage ||
		stats.CPUStats.SystemUsage < stats.PreCPUStats.SystemUsage {
		return 0.0
	}
	cpuDelta := float64(stats.CPUStats.CPUUsage.TotalUsage - stats.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(stats.CPUStats.SystemUsage - stats.PreCPUStats.SystemUsage)
	if systemDelta > 0 && cpuDelta > 0 {
		cpus := float64(stats.CPUStats.OnlineCPUs)
		if cpus == 0 {
			cpus = float64(len(stats.CPUStats.CPUUsage.PercpuUsage))
		}
		if cpus == 0 {
			cpus = 1
		}
		return (cpuDelta / systemDelta) * cpus * 100.0
	}
	return 0.0
}

func calculateMemPercent(usage, limit uint64) float64 {
	if limit == 0 {
		return 0
	}
	return float64(usage) / float64(limit) * 100.0
}
