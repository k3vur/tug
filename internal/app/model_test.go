package app

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k3vur/tug/internal/docker"
)

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		input uint64
		want  string
	}{
		{0, "0B"},
		{1024, "1K"},
		{1048576, "1M"},
		{1073741824, "1.0G"},
		{1610612736, "1.5G"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := formatBytes(tt.input)
			if got != tt.want {
				t.Errorf("formatBytes(%d) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFormatBytesEdgeCases(t *testing.T) {
	tests := []struct {
		name  string
		input uint64
		want  string
	}{
		{"zero", 0, "0B"},
		{"one byte", 1, "1B"},
		{"1023 bytes", 1023, "1023B"},
		{"exactly 1K", 1024, "1K"},
		{"1025 bytes rounds to 1K", 1025, "1K"},
		{"just under 1M", 1<<20 - 1, "1024K"},
		{"exactly 1M", 1 << 20, "1M"},
		{"just under 1G", 1<<30 - 1, "1024M"},
		{"exactly 1G", 1 << 30, "1.0G"},
		{"large value 10G", 10 * (1 << 30), "10.0G"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatBytes(tt.input)
			if got != tt.want {
				t.Errorf("formatBytes(%d) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		input time.Duration
		want  string
	}{
		{30 * time.Second, "30s"},
		{5 * time.Minute, "5m"},
		{3 * time.Hour, "3h"},
		{48 * time.Hour, "2d"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := formatDuration(tt.input)
			if got != tt.want {
				t.Errorf("formatDuration(%v) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFormatDurationEdgeCases(t *testing.T) {
	tests := []struct {
		name  string
		input time.Duration
		want  string
	}{
		{"zero duration", 0, "0s"},
		{"sub-second 500ms", 500 * time.Millisecond, "0s"},
		{"exactly one second", time.Second, "1s"},
		{"59 seconds", 59 * time.Second, "59s"},
		{"exactly one minute", time.Minute, "1m"},
		{"59 minutes", 59 * time.Minute, "59m"},
		{"exactly one hour", time.Hour, "1h"},
		{"23 hours", 23 * time.Hour, "23h"},
		{"exactly one day", 24 * time.Hour, "1d"},
		{"365 days", 365 * 24 * time.Hour, "365d"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatDuration(tt.input)
			if got != tt.want {
				t.Errorf("formatDuration(%v) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFuzzyMatch(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		target string
		want   bool
	}{
		{"exact match", "nginx", "nginx", true},
		{"subsequence match", "ngx", "nginx", true},
		{"no match", "xyz", "nginx", false},
		{"empty query matches all", "", "nginx", true},
		{"case sensitive mismatch", "NGX", "nginx", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fuzzyMatch(tt.query, tt.target)
			if got != tt.want {
				t.Errorf("fuzzyMatch(%q, %q) = %v, want %v", tt.query, tt.target, got, tt.want)
			}
		})
	}
}

func TestTitleCase(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"", ""},
		{"running", "Running"},
		{"Running", "Running"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := titleCase(tt.input)
			if got != tt.want {
				t.Errorf("titleCase(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- selectedContainer tests ---

func TestSelectedContainer_EmptyList(t *testing.T) {
	m := Model{
		filtered: nil,
		cursor:   0,
	}
	got := m.selectedContainer()
	if got != nil {
		t.Errorf("selectedContainer() on empty list = %v, want nil", got)
	}
}

func TestSelectedContainer_ValidCursor(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "alpha"},
		{ID: "bbb", Name: "beta"},
		{ID: "ccc", Name: "charlie"},
	}
	m := Model{
		filtered: containers,
		cursor:   1,
	}
	got := m.selectedContainer()
	if got == nil {
		t.Fatal("selectedContainer() returned nil, want non-nil")
	}
	if got.ID != "bbb" {
		t.Errorf("selectedContainer().ID = %q, want %q", got.ID, "bbb")
	}
}

func TestSelectedContainer_CursorAtZero(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "alpha"},
	}
	m := Model{
		filtered: containers,
		cursor:   0,
	}
	got := m.selectedContainer()
	if got == nil {
		t.Fatal("selectedContainer() returned nil, want non-nil")
	}
	if got.ID != "aaa" {
		t.Errorf("selectedContainer().ID = %q, want %q", got.ID, "aaa")
	}
}

func TestSelectedContainer_CursorOutOfBounds(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "alpha"},
	}
	m := Model{
		filtered: containers,
		cursor:   5,
	}
	got := m.selectedContainer()
	if got != nil {
		t.Errorf("selectedContainer() with out-of-bounds cursor = %v, want nil", got)
	}
}

func TestSelectedContainer_NegativeCursor(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "alpha"},
	}
	m := Model{
		filtered: containers,
		cursor:   -1,
	}
	got := m.selectedContainer()
	if got != nil {
		t.Errorf("selectedContainer() with negative cursor = %v, want nil", got)
	}
}

// --- applyFilter tests ---

func TestApplyFilter_NoFilterReturnsAll(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "nginx", Image: "nginx:latest"},
		{ID: "bbb", Name: "redis", Image: "redis:7"},
		{ID: "ccc", Name: "postgres", Image: "postgres:15"},
	}
	m := Model{
		containers: containers,
		filterText: "",
	}
	m.applyFilter()
	if len(m.filtered) != 3 {
		t.Errorf("applyFilter with no filter: len(filtered) = %d, want 3", len(m.filtered))
	}
}

func TestApplyFilter_MatchesByName(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "nginx-web", Image: "nginx:latest", ShortID: "aaa111222333"},
		{ID: "bbb", Name: "redis-cache", Image: "redis:7", ShortID: "bbb444555666"},
		{ID: "ccc", Name: "postgres-db", Image: "postgres:15", ShortID: "ccc777888999"},
	}
	m := Model{
		containers: containers,
		filterText: "redis",
	}
	m.applyFilter()
	if len(m.filtered) != 1 {
		t.Fatalf("applyFilter by name: len(filtered) = %d, want 1", len(m.filtered))
	}
	if m.filtered[0].Name != "redis-cache" {
		t.Errorf("applyFilter by name: filtered[0].Name = %q, want %q", m.filtered[0].Name, "redis-cache")
	}
}

func TestApplyFilter_MatchesByImage(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "web1", Image: "nginx:latest", ShortID: "aaa111222333"},
		{ID: "bbb", Name: "web2", Image: "nginx:alpine", ShortID: "bbb444555666"},
		{ID: "ccc", Name: "db", Image: "postgres:15", ShortID: "ccc777888999"},
	}
	m := Model{
		containers: containers,
		filterText: "nginx",
	}
	m.applyFilter()
	if len(m.filtered) != 2 {
		t.Errorf("applyFilter by image: len(filtered) = %d, want 2", len(m.filtered))
	}
}

func TestApplyFilter_MatchesByShortID(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa111222333444", Name: "web", Image: "nginx:latest", ShortID: "aaa111222333"},
		{ID: "bbb444555666777", Name: "db", Image: "postgres:15", ShortID: "bbb444555666"},
	}
	m := Model{
		containers: containers,
		filterText: "bbb444",
	}
	m.applyFilter()
	if len(m.filtered) != 1 {
		t.Fatalf("applyFilter by ShortID: len(filtered) = %d, want 1", len(m.filtered))
	}
	if m.filtered[0].Name != "db" {
		t.Errorf("applyFilter by ShortID: filtered[0].Name = %q, want %q", m.filtered[0].Name, "db")
	}
}

func TestApplyFilter_FuzzySubsequenceMatching(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "my-nginx-proxy", Image: "nginx", ShortID: "aaa111222333"},
		{ID: "bbb", Name: "redis", Image: "redis:7", ShortID: "bbb444555666"},
	}
	m := Model{
		containers: containers,
		filterText: "ngx", // subsequence of "nginx"
	}
	m.applyFilter()
	if len(m.filtered) != 1 {
		t.Fatalf("applyFilter fuzzy: len(filtered) = %d, want 1", len(m.filtered))
	}
	if m.filtered[0].ID != "aaa" {
		t.Errorf("applyFilter fuzzy: filtered[0].ID = %q, want %q", m.filtered[0].ID, "aaa")
	}
}

func TestApplyFilter_NoMatchReturnsEmpty(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "nginx", Image: "nginx:latest", ShortID: "aaa111222333"},
		{ID: "bbb", Name: "redis", Image: "redis:7", ShortID: "bbb444555666"},
	}
	m := Model{
		containers: containers,
		filterText: "zzznotfound",
	}
	m.applyFilter()
	if len(m.filtered) != 0 {
		t.Errorf("applyFilter no match: len(filtered) = %d, want 0", len(m.filtered))
	}
}

func TestApplyFilter_DoesNotMutateSourceSlice(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "nginx", Image: "nginx:latest", ShortID: "aaa111222333"},
		{ID: "bbb", Name: "redis", Image: "redis:7", ShortID: "bbb444555666"},
		{ID: "ccc", Name: "postgres", Image: "postgres:15", ShortID: "ccc777888999"},
	}
	m := Model{
		containers: containers,
		filterText: "redis",
	}
	m.applyFilter()

	// Source slice must remain unchanged
	if len(m.containers) != 3 {
		t.Errorf("applyFilter mutated source: len(containers) = %d, want 3", len(m.containers))
	}
	if m.containers[0].Name != "nginx" || m.containers[1].Name != "redis" || m.containers[2].Name != "postgres" {
		t.Errorf("applyFilter mutated container order or contents")
	}
}

func TestApplyFilter_CaseInsensitive(t *testing.T) {
	containers := []docker.ContainerInfo{
		{ID: "aaa", Name: "MyNginx", Image: "NGINX:latest", ShortID: "aaa111222333"},
	}
	m := Model{
		containers: containers,
		filterText: "nginx",
	}
	m.applyFilter()
	if len(m.filtered) != 1 {
		t.Errorf("applyFilter case insensitive: len(filtered) = %d, want 1", len(m.filtered))
	}
}

// --- sortContainers tests ---

func TestSortContainers_ByNameAscending(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "1", Name: "charlie"},
			{ID: "2", Name: "alpha"},
			{ID: "3", Name: "bravo"},
		},
		sortField:  SortName,
		sortAsc:    true,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.sortContainers()
	want := []string{"alpha", "bravo", "charlie"}
	for i, w := range want {
		if m.filtered[i].Name != w {
			t.Errorf("sortContainers ByNameAsc: filtered[%d].Name = %q, want %q", i, m.filtered[i].Name, w)
		}
	}
}

func TestSortContainers_ByNameDescending(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "1", Name: "alpha"},
			{ID: "2", Name: "charlie"},
			{ID: "3", Name: "bravo"},
		},
		sortField:  SortName,
		sortAsc:    false,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.sortContainers()
	want := []string{"charlie", "bravo", "alpha"}
	for i, w := range want {
		if m.filtered[i].Name != w {
			t.Errorf("sortContainers ByNameDesc: filtered[%d].Name = %q, want %q", i, m.filtered[i].Name, w)
		}
	}
}

func TestSortContainers_ByCPU(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "low", Name: "low-cpu"},
			{ID: "high", Name: "high-cpu"},
			{ID: "mid", Name: "mid-cpu"},
		},
		sortField: SortCPU,
		sortAsc:   true,
		statsCache: map[string]docker.StatSnapshot{
			"low":  {CPUPercent: 1.0},
			"high": {CPUPercent: 90.0},
			"mid":  {CPUPercent: 50.0},
		},
	}
	m.sortContainers()
	want := []string{"low-cpu", "mid-cpu", "high-cpu"}
	for i, w := range want {
		if m.filtered[i].Name != w {
			t.Errorf("sortContainers ByCPUAsc: filtered[%d].Name = %q, want %q", i, m.filtered[i].Name, w)
		}
	}
}

func TestSortContainers_ByCPUDescending(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "low", Name: "low-cpu"},
			{ID: "high", Name: "high-cpu"},
			{ID: "mid", Name: "mid-cpu"},
		},
		sortField: SortCPU,
		sortAsc:   false,
		statsCache: map[string]docker.StatSnapshot{
			"low":  {CPUPercent: 1.0},
			"high": {CPUPercent: 90.0},
			"mid":  {CPUPercent: 50.0},
		},
	}
	m.sortContainers()
	want := []string{"high-cpu", "mid-cpu", "low-cpu"}
	for i, w := range want {
		if m.filtered[i].Name != w {
			t.Errorf("sortContainers ByCPUDesc: filtered[%d].Name = %q, want %q", i, m.filtered[i].Name, w)
		}
	}
}

func TestSortContainers_ByMem(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "big", Name: "big-mem"},
			{ID: "small", Name: "small-mem"},
		},
		sortField: SortMem,
		sortAsc:   true,
		statsCache: map[string]docker.StatSnapshot{
			"big":   {MemUsage: 1 << 30},
			"small": {MemUsage: 1 << 20},
		},
	}
	m.sortContainers()
	if m.filtered[0].Name != "small-mem" {
		t.Errorf("sortContainers ByMemAsc: filtered[0].Name = %q, want %q", m.filtered[0].Name, "small-mem")
	}
	if m.filtered[1].Name != "big-mem" {
		t.Errorf("sortContainers ByMemAsc: filtered[1].Name = %q, want %q", m.filtered[1].Name, "big-mem")
	}
}

func TestSortContainers_ByUptime(t *testing.T) {
	now := time.Now()
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "new", Name: "newer", Created: now.Add(-1 * time.Hour)},
			{ID: "old", Name: "older", Created: now.Add(-48 * time.Hour)},
		},
		sortField:  SortUptime,
		sortAsc:    true,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.sortContainers()
	// Ascending by Created time means oldest first
	if m.filtered[0].Name != "older" {
		t.Errorf("sortContainers ByUptimeAsc: filtered[0].Name = %q, want %q", m.filtered[0].Name, "older")
	}
}

func TestSortContainers_EmptyList(t *testing.T) {
	m := Model{
		filtered:   nil,
		sortField:  SortName,
		sortAsc:    true,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	// Should not panic
	m.sortContainers()
	if len(m.filtered) != 0 {
		t.Errorf("sortContainers on empty: len(filtered) = %d, want 0", len(m.filtered))
	}
}

func TestSortContainers_MissingStatsDefaultsToZero(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "has-stats", Name: "with-stats"},
			{ID: "no-stats", Name: "without-stats"},
		},
		sortField: SortCPU,
		sortAsc:   false,
		statsCache: map[string]docker.StatSnapshot{
			"has-stats": {CPUPercent: 50.0},
			// "no-stats" not in cache -- should default to zero
		},
	}
	m.sortContainers()
	// Descending: highest CPU first
	if m.filtered[0].Name != "with-stats" {
		t.Errorf("sortContainers missing stats: filtered[0].Name = %q, want %q", m.filtered[0].Name, "with-stats")
	}
	if m.filtered[1].Name != "without-stats" {
		t.Errorf("sortContainers missing stats: filtered[1].Name = %q, want %q", m.filtered[1].Name, "without-stats")
	}
}

func TestSortContainers_ByImage(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "1", Name: "c1", Image: "redis:7"},
			{ID: "2", Name: "c2", Image: "nginx:latest"},
			{ID: "3", Name: "c3", Image: "postgres:15"},
		},
		sortField:  SortImage,
		sortAsc:    true,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.sortContainers()
	want := []string{"nginx:latest", "postgres:15", "redis:7"}
	for i, w := range want {
		if m.filtered[i].Image != w {
			t.Errorf("sortContainers ByImageAsc: filtered[%d].Image = %q, want %q", i, m.filtered[i].Image, w)
		}
	}
}

func TestSortContainers_ByStatus(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "1", Name: "c1", State: "running"},
			{ID: "2", Name: "c2", State: "exited"},
			{ID: "3", Name: "c3", State: "paused"},
		},
		sortField:  SortStatus,
		sortAsc:    true,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.sortContainers()
	want := []string{"exited", "paused", "running"}
	for i, w := range want {
		if m.filtered[i].State != w {
			t.Errorf("sortContainers ByStatusAsc: filtered[%d].State = %q, want %q", i, m.filtered[i].State, w)
		}
	}
}

// --- pruneStatsCache tests ---

func TestPruneStatsCache_RemovesStaleEntries(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "keep-1"},
			{ID: "keep-2"},
		},
		statsCache: map[string]docker.StatSnapshot{
			"keep-1": {CPUPercent: 10.0},
			"keep-2": {CPUPercent: 20.0},
			"stale":  {CPUPercent: 99.0},
		},
	}
	m.pruneStatsCache()
	if len(m.statsCache) != 2 {
		t.Errorf("pruneStatsCache: len(statsCache) = %d, want 2", len(m.statsCache))
	}
	if _, ok := m.statsCache["stale"]; ok {
		t.Errorf("pruneStatsCache: stale entry not removed")
	}
	if _, ok := m.statsCache["keep-1"]; !ok {
		t.Errorf("pruneStatsCache: keep-1 incorrectly removed")
	}
	if _, ok := m.statsCache["keep-2"]; !ok {
		t.Errorf("pruneStatsCache: keep-2 incorrectly removed")
	}
}

func TestPruneStatsCache_EmptyContainers(t *testing.T) {
	m := Model{
		containers: nil,
		statsCache: map[string]docker.StatSnapshot{
			"orphan-1": {CPUPercent: 10.0},
			"orphan-2": {CPUPercent: 20.0},
		},
	}
	m.pruneStatsCache()
	if len(m.statsCache) != 0 {
		t.Errorf("pruneStatsCache empty containers: len(statsCache) = %d, want 0", len(m.statsCache))
	}
}

func TestPruneStatsCache_EmptyCache(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa"},
		},
		statsCache: make(map[string]docker.StatSnapshot),
	}
	// Should not panic
	m.pruneStatsCache()
	if len(m.statsCache) != 0 {
		t.Errorf("pruneStatsCache empty cache: len(statsCache) = %d, want 0", len(m.statsCache))
	}
}

// --- Cursor bounds tests ---

func TestCursorClampedWhenFilteredListShrinks(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "alpha", Image: "img", ShortID: "aaa111222333"},
			{ID: "bbb", Name: "bravo", Image: "img", ShortID: "bbb444555666"},
			{ID: "ccc", Name: "charlie", Image: "img", ShortID: "ccc777888999"},
		},
		cursor:     2, // pointing at last element
		filterText: "",
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.applyFilter()
	m.sortContainers()

	// Now apply a filter that shrinks the list to 1 element
	m.filterText = "alpha"
	m.applyFilter()
	m.sortContainers()

	// Simulate the cursor clamping logic from Update (ContainerListMsg handler)
	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}

	if m.cursor != 0 {
		t.Errorf("cursor after shrink = %d, want 0", m.cursor)
	}
}

func TestCursorClampedToZeroWhenFilteredEmpty(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "alpha", Image: "img", ShortID: "aaa111222333"},
		},
		cursor:     0,
		filterText: "zzzzz_no_match",
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.applyFilter()
	m.sortContainers()

	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}

	if m.cursor != 0 {
		t.Errorf("cursor when filtered empty = %d, want 0", m.cursor)
	}
}

// --- Log offset clamping tests ---

func TestLogOffsetClampedWithinValidRange(t *testing.T) {
	m := Model{
		logLines:  make([]string, 50),
		logOffset: 100, // way beyond valid range
		height:    20,  // logViewHeight = max(1, 20-3) = 17
	}

	viewH := m.logViewHeight()
	maxOff := max(0, len(m.logLines)-viewH)

	if m.logOffset > maxOff {
		m.logOffset = maxOff
	}

	// maxOff = max(0, 50-17) = 33
	if m.logOffset != 33 {
		t.Errorf("logOffset clamped = %d, want 33", m.logOffset)
	}
}

func TestLogOffsetZeroWhenFewLines(t *testing.T) {
	m := Model{
		logLines:  make([]string, 5),
		logOffset: 10,
		height:    20,
	}

	viewH := m.logViewHeight()
	maxOff := max(0, len(m.logLines)-viewH)

	if m.logOffset > maxOff {
		m.logOffset = maxOff
	}

	// maxOff = max(0, 5-17) = 0
	if m.logOffset != 0 {
		t.Errorf("logOffset with few lines = %d, want 0", m.logOffset)
	}
}

// --- tableHeight and logViewHeight tests ---

func TestTableHeight(t *testing.T) {
	tests := []struct {
		name   string
		height int
		want   int
	}{
		{"normal height", 40, 37},
		{"small height", 3, 1},
		{"zero height", 0, 1},
		{"height 1", 1, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Model{height: tt.height}
			got := m.tableHeight()
			if got != tt.want {
				t.Errorf("tableHeight() with height=%d: got %d, want %d", tt.height, got, tt.want)
			}
		})
	}
}

func TestLogViewHeight(t *testing.T) {
	tests := []struct {
		name   string
		height int
		want   int
	}{
		{"normal height", 40, 37},
		{"small height", 3, 1},
		{"zero height", 0, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Model{height: tt.height}
			got := m.logViewHeight()
			if got != tt.want {
				t.Errorf("logViewHeight() with height=%d: got %d, want %d", tt.height, got, tt.want)
			}
		})
	}
}

// --- log search tests ---

func TestUpdateLogSearchMatches(t *testing.T) {
	m := Model{
		logLines: []string{
			"INFO server starting on :8080",
			"DEBUG connecting to database",
			"INFO ready to accept connections",
			"ERROR connection refused",
			"INFO GET /health 200 1ms",
			"ERROR timeout after 30s",
		},
	}

	// Search for "ERROR"
	m.logSearchText = "error"
	m.updateLogSearchMatches()
	if len(m.logSearchMatches) != 2 {
		t.Fatalf("search 'error': got %d matches, want 2", len(m.logSearchMatches))
	}
	if m.logSearchMatches[0] != 3 || m.logSearchMatches[1] != 5 {
		t.Errorf("search 'error': matches = %v, want [3 5]", m.logSearchMatches)
	}

	// Search for something with no matches
	m.logSearchText = "zzznotfound"
	m.updateLogSearchMatches()
	if len(m.logSearchMatches) != 0 {
		t.Errorf("search no match: got %d matches, want 0", len(m.logSearchMatches))
	}

	// Empty search clears matches
	m.logSearchText = ""
	m.updateLogSearchMatches()
	if len(m.logSearchMatches) != 0 {
		t.Errorf("empty search: got %d matches, want 0", len(m.logSearchMatches))
	}
}

func TestHighlightSearchMatches(t *testing.T) {
	// Test that the function processes a match (result contains match text)
	result := highlightSearchMatches("ERROR connection refused", "error", false)
	if result == "" {
		t.Errorf("highlightSearchMatches should return non-empty result")
	}
	// The result should still contain the matched text and surrounding text
	if !strings.Contains(result, "connection refused") {
		t.Errorf("highlightSearchMatches should preserve non-matched text: got %q", result)
	}

	// Test no match returns unchanged
	result = highlightSearchMatches("INFO all good", "error", false)
	if result != "INFO all good" {
		t.Errorf("highlightSearchMatches should not modify line when no match: got %q", result)
	}

	// Test empty query returns unchanged
	result = highlightSearchMatches("some line", "", false)
	if result != "some line" {
		t.Errorf("highlightSearchMatches with empty query should return original line")
	}

	// Test case insensitive matching
	result = highlightSearchMatches("Hello World", "hello", false)
	if !strings.Contains(result, "World") {
		t.Errorf("highlightSearchMatches case insensitive: should preserve surrounding text")
	}
}

func TestScrollToSearchMatch(t *testing.T) {
	m := Model{
		logLines:         make([]string, 100),
		logSearchMatches: []int{10, 50, 90},
		logSearchIdx:     1,  // pointing at line 50
		height:           22, // logViewHeight = max(1, 22-3) = 19
		logFollow:        true,
	}
	m.scrollToSearchMatch()

	// Should center line 50 in viewport of height 19
	// Expected offset: max(0, 50 - 19/2) = max(0, 50-9) = 41
	expectedOffset := 41
	if m.logOffset != expectedOffset {
		t.Errorf("scrollToSearchMatch: offset = %d, want %d", m.logOffset, expectedOffset)
	}
	if m.logFollow {
		t.Errorf("scrollToSearchMatch should disable follow mode")
	}
}

// --- matchKey tests ---

func TestMatchKey(t *testing.T) {
	binding := DefaultKeyMap().Quit
	// The quit key is "q"
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	if !matchKey(msg, binding) {
		t.Errorf("matchKey should match 'q' to Quit binding")
	}

	msg2 := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}}
	if matchKey(msg2, binding) {
		t.Errorf("matchKey should not match 'z' to Quit binding")
	}
}

// --- Command mode tests ---

func TestCommandAutoComplete_FirstWord(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"complete quit from q", "q", "quit"},
		{"complete filter from fi", "fi", "filter"},
		{"complete sort from so", "so", "sort"},
		{"complete all from al", "al", "all"},
		{"no change for full command", "quit", "quit"},
		{"no change for unknown", "xyz", "xyz"},
		{"empty input", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := commandAutoComplete(tt.input)
			if got != tt.want {
				t.Errorf("commandAutoComplete(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestCommandAutoComplete_SortColumn(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"complete cpu from c", "sort c", "sort cpu"},
		{"complete name from n", "sort n", "sort name"},
		{"complete image from im", "sort im", "sort image"},
		{"complete uptime from up", "sort up", "sort uptime"},
		{"no change for full column", "sort name", "sort name"},
		{"no change for unknown column", "sort xyz", "sort xyz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := commandAutoComplete(tt.input)
			if got != tt.want {
				t.Errorf("commandAutoComplete(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseSortColumn(t *testing.T) {
	tests := []struct {
		input string
		want  SortField
		ok    bool
	}{
		{"name", SortName, true},
		{"image", SortImage, true},
		{"status", SortStatus, true},
		{"cpu", SortCPU, true},
		{"mem", SortMem, true},
		{"memory", SortMem, true},
		{"uptime", SortUptime, true},
		{"unknown", SortName, false},
		{"", SortName, false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, ok := parseSortColumn(tt.input)
			if ok != tt.ok {
				t.Errorf("parseSortColumn(%q) ok = %v, want %v", tt.input, ok, tt.ok)
			}
			if ok && got != tt.want {
				t.Errorf("parseSortColumn(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// --- stripTimestamp tests ---

func TestStripTimestamp(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			"docker RFC3339Nano timestamp",
			"2026-02-23T10:22:01.123456789Z INFO Server starting on :8080",
			"INFO Server starting on :8080",
		},
		{
			"docker RFC3339 timestamp",
			"2026-02-23T10:22:01Z INFO Server starting",
			"INFO Server starting",
		},
		{
			"timestamp with timezone offset",
			"2026-02-23T10:22:01+00:00 INFO Server starting",
			"INFO Server starting",
		},
		{
			"no timestamp",
			"just a regular log line",
			"just a regular log line",
		},
		{
			"short line",
			"short",
			"short",
		},
		{
			"empty string",
			"",
			"",
		},
		{
			"only timestamp no content",
			"2026-02-23T10:22:01Z ",
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripTimestamp(tt.input)
			if got != tt.want {
				t.Errorf("stripTimestamp(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- executeCommand tests ---

func TestExecuteCommand_Quit(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
	}
	_, cmd := m.executeCommand("q")
	if cmd == nil {
		t.Errorf("executeCommand('q') should return a non-nil cmd (tea.Quit)")
	}
}

func TestExecuteCommand_QuitLong(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
	}
	_, cmd := m.executeCommand("quit")
	if cmd == nil {
		t.Errorf("executeCommand('quit') should return a non-nil cmd (tea.Quit)")
	}
}

func TestExecuteCommand_Filter(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx", Image: "nginx:latest", ShortID: "aaa111222333"},
			{ID: "bbb", Name: "redis", Image: "redis:7", ShortID: "bbb444555666"},
		},
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, _ := m.executeCommand("filter nginx")
	m3 := m2.(Model)
	if m3.filterText != "nginx" {
		t.Errorf("executeCommand('filter nginx'): filterText = %q, want %q", m3.filterText, "nginx")
	}
	if len(m3.filtered) != 1 {
		t.Errorf("executeCommand('filter nginx'): len(filtered) = %d, want 1", len(m3.filtered))
	}
}

func TestExecuteCommand_FilterEmpty(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx", Image: "nginx:latest", ShortID: "aaa111222333"},
		},
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, _ := m.executeCommand("filter")
	m3 := m2.(Model)
	if m3.filterText != "" {
		t.Errorf("executeCommand('filter'): filterText = %q, want %q", m3.filterText, "")
	}
}

func TestExecuteCommand_Sort(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx"},
			{ID: "bbb", Name: "redis"},
		},
		sortField:  SortName,
		sortAsc:    true,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, _ := m.executeCommand("sort cpu")
	m3 := m2.(Model)
	if m3.sortField != SortCPU {
		t.Errorf("executeCommand('sort cpu'): sortField = %v, want SortCPU", m3.sortField)
	}
}

func TestExecuteCommand_SortInvalidColumn(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, cmd := m.executeCommand("sort unknown")
	m3 := m2.(Model)
	if m3.notification == "" {
		t.Errorf("executeCommand('sort unknown'): should set error notification")
	}
	if m3.notificationLvl != "error" {
		t.Errorf("executeCommand('sort unknown'): notificationLvl = %q, want %q", m3.notificationLvl, "error")
	}
	if cmd == nil {
		t.Errorf("executeCommand('sort unknown'): should return clearNotification cmd")
	}
}

func TestExecuteCommand_All(t *testing.T) {
	m := Model{
		showStopped: false,
		statsCache:  make(map[string]docker.StatSnapshot),
	}
	m2, _ := m.executeCommand("all")
	m3 := m2.(Model)
	if !m3.showStopped {
		t.Errorf("executeCommand('all'): showStopped = false, want true")
	}
}

func TestExecuteCommand_Unknown(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, cmd := m.executeCommand("badcmd")
	m3 := m2.(Model)
	if m3.notification == "" {
		t.Errorf("executeCommand('badcmd'): should set error notification")
	}
	if m3.notificationLvl != "error" {
		t.Errorf("executeCommand('badcmd'): notificationLvl = %q, want %q", m3.notificationLvl, "error")
	}
	if cmd == nil {
		t.Errorf("executeCommand('badcmd'): should return clearNotification cmd")
	}
}

func TestExecuteCommand_EmptyString(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
	}
	_, cmd := m.executeCommand("")
	if cmd != nil {
		t.Errorf("executeCommand(''): should return nil cmd")
	}
}

func TestExecuteCommand_SortMissingArg(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, cmd := m.executeCommand("sort")
	m3 := m2.(Model)
	if m3.notification == "" {
		t.Errorf("executeCommand('sort'): should set error notification for missing arg")
	}
	if m3.notificationLvl != "error" {
		t.Errorf("executeCommand('sort'): notificationLvl = %q, want %q", m3.notificationLvl, "error")
	}
	if cmd == nil {
		t.Errorf("executeCommand('sort'): should return clearNotification cmd")
	}
}

// --- handleShellErrKey tests ---

func TestHandleShellErrKey_Dismiss(t *testing.T) {
	m := Model{
		shellErr: &ShellErrInfo{
			ContainerName: "test-container",
		},
	}

	// Enter dismisses
	msg := tea.KeyMsg{Type: tea.KeyEnter}
	m2, _ := m.handleShellErrKey(msg)
	m3 := m2.(Model)
	if m3.shellErr != nil {
		t.Errorf("handleShellErrKey(enter): shellErr should be nil after dismiss")
	}

	// Reset and test Esc
	m.shellErr = &ShellErrInfo{ContainerName: "test"}
	msg2 := tea.KeyMsg{Type: tea.KeyEscape}
	m4, _ := m.handleShellErrKey(msg2)
	m5 := m4.(Model)
	if m5.shellErr != nil {
		t.Errorf("handleShellErrKey(esc): shellErr should be nil after dismiss")
	}
}

func TestHandleShellErrKey_OtherKeyIgnored(t *testing.T) {
	m := Model{
		shellErr: &ShellErrInfo{
			ContainerName: "test-container",
		},
	}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}}
	m2, _ := m.handleShellErrKey(msg)
	m3 := m2.(Model)
	if m3.shellErr == nil {
		t.Errorf("handleShellErrKey('z'): shellErr should NOT be nil for non-dismiss keys")
	}
}
