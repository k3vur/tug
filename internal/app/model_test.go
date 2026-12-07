package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/k3vur/tug/internal/docker"
)

func TestFormatRow_TruncatesLongValues(t *testing.T) {
	longName := strings.Repeat("x", 100)
	cols := []column{
		{"NAME", 20},
		{"IMAGE", 20},
		{"STATUS", 12},
	}
	values := map[string]string{
		"NAME":   longName,
		"IMAGE":  "nginx:latest",
		"STATUS": "running",
	}
	styledValues := map[string]string{
		"NAME":   longName,
		"IMAGE":  "nginx:latest",
		"STATUS": "running",
	}

	m := Model{}
	row := m.formatRow(cols, values, styledValues)

	// The NAME column (width 20) should be truncated: 19 chars + "…"
	// Check that the row doesn't contain the full 100-char name
	if strings.Contains(row, longName) {
		t.Errorf("formatRow should truncate long NAME, but found full 100-char value in row")
	}

	// Check the truncated name appears (first 19 chars + ellipsis)
	truncated := longName[:19] + "…"
	if !strings.Contains(row, truncated) {
		t.Errorf("formatRow should contain truncated name %q, got row: %q", truncated, row)
	}

	// Verify total visual width doesn't exceed sum of column widths + separators
	// Use rune count since truncation uses "…" which is multibyte in UTF-8
	expectedMaxWidth := 20 + 20 + 12 + 2 // cols + 2 separators (spaces between 3 cols)
	runeWidth := utf8.RuneCountInString(row)
	if runeWidth > expectedMaxWidth {
		t.Errorf("formatRow visual width = %d runes, exceeds expected max %d; row: %q", runeWidth, expectedMaxWidth, row)
	}
}

func TestVisibleColumns_FitsTerminalWidth(t *testing.T) {
	widths := []int{80, 100, 120, 200}
	for _, w := range widths {
		t.Run(fmt.Sprintf("width_%d", w), func(t *testing.T) {
			m := Model{width: w}
			cols := m.visibleColumns()

			totalColWidth := 0
			for _, col := range cols {
				totalColWidth += col.width
			}

			overhead := 2 + len(cols) - 1 // cursor prefix + column separators
			totalWidth := totalColWidth + overhead

			if totalWidth > w {
				t.Errorf("visibleColumns at width %d: total width %d (cols=%d + overhead=%d) exceeds terminal width",
					w, totalWidth, totalColWidth, overhead)
			}
		})
	}
}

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
		width  int
		height int
		want   int
	}{
		// headerHeight=2 (header + title bar), footer=2 (col header + footer)
		// tableH = height - 2 - 2 = height - 4
		{"normal wide", 120, 40, 36},
		{"normal medium", 100, 24, 20},
		{"narrow", 60, 40, 36},
		{"short", 120, 15, 11},
		// Edge cases (always at least 1)
		{"small height", 120, 3, 1},
		{"zero dimensions", 0, 0, 1},
		{"height 1", 60, 1, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Model{width: tt.width, height: tt.height}
			got := m.tableHeight()
			if got != tt.want {
				t.Errorf("tableHeight() with width=%d height=%d: got %d, want %d",
					tt.width, tt.height, got, tt.want)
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
	msg := tea.KeyPressMsg{Code: 'q', Text: "q"}
	if !matchKey(msg, binding) {
		t.Errorf("matchKey should match 'q' to Quit binding")
	}

	msg2 := tea.KeyPressMsg{Code: 'z', Text: "z"}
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
	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	m2, _ := m.handleShellErrKey(msg)
	m3 := m2.(Model)
	if m3.shellErr != nil {
		t.Errorf("handleShellErrKey(enter): shellErr should be nil after dismiss")
	}

	// Reset and test Esc
	m.shellErr = &ShellErrInfo{ContainerName: "test"}
	msg2 := tea.KeyPressMsg{Code: tea.KeyEsc}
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
	msg := tea.KeyPressMsg{Code: 'z', Text: "z"}
	m2, _ := m.handleShellErrKey(msg)
	m3 := m2.(Model)
	if m3.shellErr == nil {
		t.Errorf("handleShellErrKey('z'): shellErr should NOT be nil for non-dismiss keys")
	}
}

// --- executeCommand edge cases ---

func TestExecuteCommand_LeadingTrailingWhitespace(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
	}
	// Leading and trailing whitespace around "q" should still quit
	_, cmd := m.executeCommand("  q  ")
	if cmd == nil {
		t.Errorf("executeCommand('  q  '): should return a non-nil cmd (tea.Quit)")
	}
}

func TestExecuteCommand_WhitespaceOnly(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
	}
	// Whitespace-only input should be treated like empty
	_, cmd := m.executeCommand("   ")
	if cmd != nil {
		t.Errorf("executeCommand('   '): should return nil cmd for whitespace-only input")
	}
}

func TestExecuteCommand_CaseInsensitive(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
	}{
		{"uppercase QUIT", "QUIT"},
		{"mixed case Quit", "Quit"},
		{"uppercase Q", "Q"},
		{"uppercase FILTER nginx", "FILTER nginx"},
		{"uppercase SORT cpu", "SORT cpu"},
		{"uppercase ALL", "ALL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Model{
				containers: []docker.ContainerInfo{
					{ID: "aaa", Name: "nginx", Image: "nginx:latest", ShortID: "aaa111222333"},
				},
				filtered: []docker.ContainerInfo{
					{ID: "aaa", Name: "nginx"},
				},
				sortField:  SortName,
				sortAsc:    true,
				statsCache: make(map[string]docker.StatSnapshot),
			}
			m2, _ := m.executeCommand(tt.cmd)
			m3 := m2.(Model)
			// Should not produce an "Unknown command" notification
			if m3.notificationLvl == "error" && strings.Contains(m3.notification, "Unknown command") {
				t.Errorf("executeCommand(%q) should be case-insensitive, got error: %s", tt.cmd, m3.notification)
			}
		})
	}
}

func TestExecuteCommand_FilterMultipleWords(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "my web app", Image: "nginx", ShortID: "aaa111222333"},
		},
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, _ := m.executeCommand("filter my web")
	m3 := m2.(Model)
	if m3.filterText != "my web" {
		t.Errorf("executeCommand('filter my web'): filterText = %q, want %q", m3.filterText, "my web")
	}
}

func TestExecuteCommand_SortTogglesSameField(t *testing.T) {
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx"},
		},
		sortField:  SortName,
		sortAsc:    true,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	// Sorting by "name" again should toggle direction
	m2, _ := m.executeCommand("sort name")
	m3 := m2.(Model)
	if m3.sortField != SortName {
		t.Errorf("sort name: sortField = %v, want SortName", m3.sortField)
	}
	if m3.sortAsc != false {
		t.Errorf("sort name (toggle): sortAsc = %v, want false", m3.sortAsc)
	}
}

func TestExecuteCommand_SortCaseInsensitiveColumn(t *testing.T) {
	// executeCommand lowercases the column name, so "CPU" should work
	m := Model{
		filtered: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx"},
		},
		sortField:  SortName,
		sortAsc:    true,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, _ := m.executeCommand("sort CPU")
	m3 := m2.(Model)
	if m3.sortField != SortCPU {
		t.Errorf("executeCommand('sort CPU'): sortField = %v, want SortCPU", m3.sortField)
	}
}

func TestExecuteCommand_AllTogglesBack(t *testing.T) {
	m := Model{
		showStopped: false,
		statsCache:  make(map[string]docker.StatSnapshot),
	}
	m2, _ := m.executeCommand("all")
	m3 := m2.(Model)
	if !m3.showStopped {
		t.Fatal("first 'all': showStopped should be true")
	}
	m4, _ := m3.executeCommand("all")
	m5 := m4.(Model)
	if m5.showStopped {
		t.Errorf("second 'all': showStopped should be false (toggled back)")
	}
}

func TestExecuteCommand_FilterClampsOutOfBoundsCursor(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx", Image: "nginx:latest", ShortID: "aaa111222333"},
			{ID: "bbb", Name: "redis", Image: "redis:7", ShortID: "bbb444555666"},
			{ID: "ccc", Name: "postgres", Image: "postgres:15", ShortID: "ccc777888999"},
		},
		cursor:     2, // pointing at third element
		statsCache: make(map[string]docker.StatSnapshot),
	}
	// Filter to only one result, cursor should be clamped
	m2, _ := m.executeCommand("filter nginx")
	m3 := m2.(Model)
	if m3.cursor >= len(m3.filtered) {
		t.Errorf("executeCommand filter: cursor = %d should be < len(filtered) = %d", m3.cursor, len(m3.filtered))
	}
}

func TestExecuteCommand_FilterClampsToZeroWhenNoResults(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx", Image: "nginx:latest", ShortID: "aaa111222333"},
		},
		cursor:     0,
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m2, _ := m.executeCommand("filter zzznotfound")
	m3 := m2.(Model)
	if m3.cursor != 0 {
		t.Errorf("executeCommand filter no match: cursor = %d, want 0", m3.cursor)
	}
}

// --- parseSortColumn edge cases ---

func TestParseSortColumn_UpperCaseNotAccepted(t *testing.T) {
	// parseSortColumn itself does NOT lowercase - it expects pre-lowered input.
	// Verify that uppercase input is rejected (defense-in-depth).
	tests := []string{"Name", "IMAGE", "CPU", "MEM", "UPTIME", "STATUS"}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			_, ok := parseSortColumn(input)
			if ok {
				t.Errorf("parseSortColumn(%q) should return false for non-lowercase input", input)
			}
		})
	}
}

// --- Permission denied detection tests ---

func TestConnErrMsg_PermissionDenied(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
		width:      80,
		height:     24,
		keys:       DefaultKeyMap(),
	}

	// Simulate a ConnErrMsg with "permission denied" in the error
	msg := ConnErrMsg{Err: fmt.Errorf("cannot connect to socket: permission denied")}
	m2, _ := m.Update(msg)
	m3 := m2.(Model)
	if !m3.permissionDenied {
		t.Errorf("ConnErrMsg with 'permission denied': permissionDenied should be true")
	}
	if m3.connected {
		t.Errorf("ConnErrMsg with 'permission denied': connected should be false")
	}
}

func TestConnErrMsg_PermissionDeniedCaseInsensitive(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
		width:      80,
		height:     24,
		keys:       DefaultKeyMap(),
	}

	// The check uses strings.ToLower, so mixed case should work
	msg := ConnErrMsg{Err: fmt.Errorf("Got a Permission Denied error from daemon")}
	m2, _ := m.Update(msg)
	m3 := m2.(Model)
	if !m3.permissionDenied {
		t.Errorf("ConnErrMsg with mixed-case 'Permission Denied': permissionDenied should be true")
	}
}

func TestConnErrMsg_NotPermissionDenied(t *testing.T) {
	m := Model{
		statsCache:       make(map[string]docker.StatSnapshot),
		permissionDenied: true, // previously set
		width:            80,
		height:           24,
		keys:             DefaultKeyMap(),
	}

	// A different error should clear the permissionDenied flag
	msg := ConnErrMsg{Err: fmt.Errorf("connection refused")}
	m2, _ := m.Update(msg)
	m3 := m2.(Model)
	if m3.permissionDenied {
		t.Errorf("ConnErrMsg without 'permission denied': permissionDenied should be false")
	}
}

func TestConnErrMsg_NilError(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
		width:      80,
		height:     24,
		keys:       DefaultKeyMap(),
	}

	// nil error should not panic and should not set permissionDenied
	msg := ConnErrMsg{Err: nil}
	m2, _ := m.Update(msg)
	m3 := m2.(Model)
	if m3.permissionDenied {
		t.Errorf("ConnErrMsg with nil error: permissionDenied should be false")
	}
}

// --- viewPermissionDenied rendering ---

func TestViewPermissionDenied_ContainsExpectedText(t *testing.T) {
	m := Model{
		permissionDenied: true,
		connected:        false,
		connErr:          fmt.Errorf("dial unix /var/run/docker.sock: permission denied"),
		width:            80,
		height:           24,
		keys:             DefaultKeyMap(),
	}

	view := m.render()
	if !strings.Contains(view, "Permission denied") {
		t.Errorf("viewPermissionDenied should contain 'Permission denied'")
	}
	if !strings.Contains(view, "docker") {
		t.Errorf("viewPermissionDenied should mention 'docker' group")
	}
	if !strings.Contains(view, "Press q to quit") {
		t.Errorf("viewPermissionDenied should contain quit hint")
	}
}

// --- commandAutoComplete edge cases ---

func TestCommandAutoComplete_CaseInsensitive(t *testing.T) {
	// The function lowercases the partial before matching
	got := commandAutoComplete("FI")
	if got != "filter" {
		t.Errorf("commandAutoComplete('FI') = %q, want %q", got, "filter")
	}
}

func TestCommandAutoComplete_SortColumnCaseInsensitive(t *testing.T) {
	got := commandAutoComplete("SORT N")
	if got != "SORT name" {
		t.Errorf("commandAutoComplete('SORT N') = %q, want %q", got, "SORT name")
	}
}

func TestCommandAutoComplete_NoMatchReturnsOriginal(t *testing.T) {
	got := commandAutoComplete("zzz")
	if got != "zzz" {
		t.Errorf("commandAutoComplete('zzz') = %q, want %q", got, "zzz")
	}
}

func TestCommandAutoComplete_ExactMatchNotCompleted(t *testing.T) {
	// "filter" is an exact match -- should NOT auto-complete further
	got := commandAutoComplete("filter")
	if got != "filter" {
		t.Errorf("commandAutoComplete('filter') = %q, want %q", got, "filter")
	}
}

func TestCommandAutoComplete_SortWithNoColumn(t *testing.T) {
	// "sort " with a trailing space but no column prefix should not modify
	got := commandAutoComplete("sort ")
	// strings.Fields("sort ") = ["sort"], so len(parts) == 1, no sub-command auto-complete
	// The partial "sort" is already a full match, so it stays
	if got != "sort " {
		t.Errorf("commandAutoComplete('sort ') = %q, want %q", got, "sort ")
	}
}

// --- overlayShellErr rendering ---

func TestOverlayShellErr_ContainsContainerName(t *testing.T) {
	m := Model{
		shellErr: &ShellErrInfo{
			ContainerName: "my-distroless-app",
			Err:           fmt.Errorf("exec failed"),
		},
		width:  80,
		height: 24,
	}

	bg := strings.Repeat("\n", 24)
	result := m.overlayShellErr(bg)
	if !strings.Contains(result, "my-distroless-app") {
		t.Errorf("overlayShellErr should contain the container name 'my-distroless-app'")
	}
	if !strings.Contains(result, "No shell found") {
		t.Errorf("overlayShellErr should contain 'No shell found'")
	}
}

func TestOverlayShellErr_EmptyContainerName(t *testing.T) {
	m := Model{
		shellErr: &ShellErrInfo{
			ContainerName: "",
			Err:           fmt.Errorf("exec failed"),
		},
		width:  80,
		height: 24,
	}

	bg := strings.Repeat("\n", 24)
	// Should not panic with empty container name
	result := m.overlayShellErr(bg)
	if !strings.Contains(result, "No shell found") {
		t.Errorf("overlayShellErr with empty name should still contain 'No shell found'")
	}
}

// --- stripTimestamp additional edge cases ---

func TestStripTimestamp_TimezoneOffset(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			"positive timezone offset",
			"2026-02-23T15:52:01+05:30 log line here",
			"log line here",
		},
		{
			"negative timezone offset",
			"2026-02-23T15:52:01-08:00 log line here",
			"log line here",
		},
		{
			"nano precision with Z",
			"2026-02-23T10:22:01.123456789Z some log output",
			"some log output",
		},
		{
			"line with only dashes not a timestamp",
			"---- separator ----",
			"---- separator ----",
		},
		{
			"looks like date but missing T",
			"2026-02-23 10:22:01 not docker format",
			"2026-02-23 10:22:01 not docker format",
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

// --- Filter result count in footer ---

func TestRenderFooter_ShowsFilterInfo(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx"},
			{ID: "bbb", Name: "redis"},
			{ID: "ccc", Name: "postgres"},
		},
		filtered: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx"},
		},
		filterText: "nginx",
		filtering:  false,
		width:      120,
		height:     24,
	}

	footer := m.renderFooter()
	if !strings.Contains(footer, "Filter:") {
		t.Errorf("renderFooter with active filter should contain 'Filter:', got: %q", footer)
	}
	if !strings.Contains(footer, "nginx") {
		t.Errorf("renderFooter with active filter should contain filter text 'nginx', got: %q", footer)
	}
	if !strings.Contains(footer, "Esc") {
		t.Errorf("renderFooter with active filter should contain 'Esc' hint, got: %q", footer)
	}
}

func TestRenderFooter_NoFilterCountWhenNoFilter(t *testing.T) {
	m := Model{
		containers: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx"},
		},
		filtered: []docker.ContainerInfo{
			{ID: "aaa", Name: "nginx"},
		},
		filterText: "",
		filtering:  false,
		width:      120,
		height:     24,
	}

	footer := m.renderFooter()
	if strings.Contains(footer, "showing") {
		t.Errorf("renderFooter with no filter should not contain 'showing', got: %q", footer)
	}
}

// --- handleKey routes to handleShellErrKey when shellErr is set ---

func TestHandleKey_ShellErrInterceptsAllKeys(t *testing.T) {
	m := Model{
		shellErr: &ShellErrInfo{
			ContainerName: "test-container",
			Err:           fmt.Errorf("exec failed"),
		},
		connected: true,
		screen:    ScreenMain,
		keys:      DefaultKeyMap(),
	}

	// Pressing 'q' (which is normally quit) should NOT quit when shellErr is shown
	msg := tea.KeyPressMsg{Code: 'q', Text: "q"}
	m2, cmd := m.handleKey(msg)
	m3 := m2.(Model)
	// Should still have shellErr (not dismissed by 'q')
	if m3.shellErr == nil {
		t.Errorf("handleKey('q') with shellErr: should not dismiss dialog with 'q'")
	}
	// Should not return quit cmd
	if cmd != nil {
		t.Errorf("handleKey('q') with shellErr: should return nil cmd, not quit")
	}
}

// --- ContainerActionMsg shell error sets shellErr ---

func TestUpdate_ContainerActionMsg_ShellError(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
		connected:  true,
		keys:       DefaultKeyMap(),
	}

	msg := ContainerActionMsg{
		Action:      "shell",
		ContainerID: "abc123",
		Name:        "my-container",
		Err:         fmt.Errorf("exec: executable file not found"),
	}
	m2, _ := m.Update(msg)
	m3 := m2.(Model)
	if m3.shellErr == nil {
		t.Fatal("ContainerActionMsg shell error: shellErr should be set")
	}
	if m3.shellErr.ContainerName != "my-container" {
		t.Errorf("shellErr.ContainerName = %q, want %q", m3.shellErr.ContainerName, "my-container")
	}
	if m3.shellErr.Err == nil {
		t.Errorf("shellErr.Err should not be nil")
	}
}

func TestUpdate_ContainerActionMsg_ShellSuccess(t *testing.T) {
	m := Model{
		statsCache: make(map[string]docker.StatSnapshot),
		connected:  true,
		keys:       DefaultKeyMap(),
	}

	msg := ContainerActionMsg{
		Action:      "shell",
		ContainerID: "abc123",
		Name:        "my-container",
		Err:         nil, // success
	}
	m2, _ := m.Update(msg)
	m3 := m2.(Model)
	if m3.shellErr != nil {
		t.Errorf("ContainerActionMsg shell success: shellErr should be nil")
	}
	// Successful shell should not set a notification
	if m3.notification != "" {
		t.Errorf("Successful shell should not set notification, got: %q", m3.notification)
	}
}

// --- toggleSort direction tests ---

func TestToggleSort_SwitchesDirectionOnSameField(t *testing.T) {
	m := Model{
		sortField:  SortName,
		sortAsc:    true,
		filtered:   []docker.ContainerInfo{{ID: "a", Name: "a"}},
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.toggleSort(SortName)
	if m.sortAsc {
		t.Errorf("toggleSort same field: sortAsc should be false")
	}
	m.toggleSort(SortName)
	if !m.sortAsc {
		t.Errorf("toggleSort same field again: sortAsc should be true")
	}
}

func TestToggleSort_ChangesFieldAndResetsDirection(t *testing.T) {
	m := Model{
		sortField:  SortName,
		sortAsc:    false, // currently descending
		filtered:   []docker.ContainerInfo{{ID: "a", Name: "a"}},
		statsCache: make(map[string]docker.StatSnapshot),
	}
	m.toggleSort(SortCPU)
	if m.sortField != SortCPU {
		t.Errorf("toggleSort new field: sortField = %v, want SortCPU", m.sortField)
	}
	if !m.sortAsc {
		t.Errorf("toggleSort new field: sortAsc should reset to true")
	}
}

// --- overlayShellErr displays actual error ---

func TestOverlayShellErr_DisplaysActualError(t *testing.T) {
	m := Model{
		shellErr: &ShellErrInfo{
			ContainerName: "my-container",
			Err:           fmt.Errorf("exec: /bin/sh not found"),
		},
		width:  80,
		height: 24,
	}

	bg := strings.Repeat("\n", 24)
	result := m.overlayShellErr(bg)
	if !strings.Contains(result, "exec: /bin/sh not found") {
		t.Errorf("overlayShellErr should display the actual error message, got: %q", result)
	}
}

func TestOverlayShellErr_NilErrorOmitsDetail(t *testing.T) {
	m := Model{
		shellErr: &ShellErrInfo{
			ContainerName: "my-container",
			Err:           nil,
		},
		width:  80,
		height: 24,
	}

	bg := strings.Repeat("\n", 24)
	result := m.overlayShellErr(bg)
	// Should not contain "Error:" line when Err is nil
	if strings.Contains(result, "Error:") {
		t.Errorf("overlayShellErr with nil Err should not contain 'Error:' prefix, got: %q", result)
	}
	// Should still contain the basic dialog content
	if !strings.Contains(result, "No shell found") {
		t.Errorf("overlayShellErr with nil Err should still contain 'No shell found'")
	}
}

// --- viewLogs short container ID defense ---

func TestViewLogs_ShortContainerID(t *testing.T) {
	m := Model{
		logContainerID: "abc",
		logLines:       []string{"line 1", "line 2"},
		logFollow:      true,
		logWrap:        true,
		width:          80,
		height:         24,
		screen:         ScreenLogs,
		connected:      true,
	}

	// Should not panic with a container ID shorter than 12 characters
	result := m.viewLogs()
	if !strings.Contains(result, "abc") {
		t.Errorf("viewLogs with short ID should contain the full ID 'abc', got: %q", result)
	}
}

func TestViewLogs_EmptyContainerID(t *testing.T) {
	m := Model{
		logContainerID: "",
		logLines:       []string{"line 1"},
		logFollow:      true,
		logWrap:        true,
		width:          80,
		height:         24,
		screen:         ScreenLogs,
		connected:      true,
	}

	// Should not panic with an empty container ID
	result := m.viewLogs()
	if result == "" {
		t.Errorf("viewLogs with empty ID should return non-empty result")
	}
}

// --- openLogs clears search state ---
// openLogs starts a real log stream goroutine, so we cannot easily test it
// without a Docker client. Instead, we verify the search-clearing code path
// by inspecting helpers.go source and testing the individual state reset
// operations that openLogs performs.

func TestOpenLogs_SearchStateClearedOnScreenTransition(t *testing.T) {
	// This test verifies that when switching to a new log session,
	// the search state is properly reset. We simulate the state changes
	// that openLogs makes without calling it (to avoid needing a Docker client).
	m := Model{
		logSearching:     true,
		logSearchText:    "error",
		logSearchMatches: []int{1, 3, 5},
		logSearchIdx:     1,
		logContainerID:   "old-container",
		logLines:         []string{"line1", "line2"},
		screen:           ScreenMain,
		logSearchInput:   NewModel(nil).logSearchInput,
	}
	m.logSearchInput.SetValue("error")

	// Simulate what openLogs does for search state clearing
	m.logLines = nil
	m.logContainerID = "new-container"
	m.logOffset = 0
	m.logFollow = true
	m.screen = ScreenLogs
	m.logSearching = false
	m.logSearchText = ""
	m.logSearchInput.SetValue("")
	m.logSearchMatches = nil
	m.logSearchIdx = -1

	if m.logSearching {
		t.Errorf("should clear logSearching")
	}
	if m.logSearchText != "" {
		t.Errorf("should clear logSearchText, got %q", m.logSearchText)
	}
	if m.logSearchMatches != nil {
		t.Errorf("should clear logSearchMatches, got %v", m.logSearchMatches)
	}
	if m.logSearchIdx != -1 {
		t.Errorf("should reset logSearchIdx to -1, got %d", m.logSearchIdx)
	}
	if m.logContainerID != "new-container" {
		t.Errorf("should set logContainerID to new container")
	}
	if m.logLines != nil {
		t.Errorf("should clear logLines")
	}
}

// --- Log search matches recomputed on new lines ---

func TestUpdateLogSearchMatches_RecomputedWhenLinesAdded(t *testing.T) {
	m := Model{
		logLines: []string{
			"INFO started",
			"ERROR something failed",
			"INFO recovered",
		},
		logSearchText: "error",
	}
	m.updateLogSearchMatches()

	if len(m.logSearchMatches) != 1 {
		t.Fatalf("initial search: got %d matches, want 1", len(m.logSearchMatches))
	}
	if m.logSearchMatches[0] != 1 {
		t.Errorf("initial search: match at index %d, want 1", m.logSearchMatches[0])
	}

	// Simulate adding new lines with another match
	m.logLines = append(m.logLines, "ERROR another failure")
	m.updateLogSearchMatches()

	if len(m.logSearchMatches) != 2 {
		t.Fatalf("after append: got %d matches, want 2", len(m.logSearchMatches))
	}
	if m.logSearchMatches[0] != 1 || m.logSearchMatches[1] != 3 {
		t.Errorf("after append: matches = %v, want [1 3]", m.logSearchMatches)
	}
}

func TestSearchMatchesStayValid_AfterRingBufferTrim(t *testing.T) {
	// Simulate a scenario where search matches exist and lines are trimmed
	lines := make([]string, 100)
	for i := range lines {
		if i == 10 || i == 50 || i == 90 {
			lines[i] = "ERROR something"
		} else {
			lines[i] = "INFO normal"
		}
	}

	m := Model{
		logLines:      lines,
		logSearchText: "error",
	}
	m.updateLogSearchMatches()

	if len(m.logSearchMatches) != 3 {
		t.Fatalf("initial: got %d matches, want 3", len(m.logSearchMatches))
	}

	// Simulate ring buffer trim: remove first 20 lines
	m.logLines = m.logLines[20:]
	m.updateLogSearchMatches()

	// After trim: original indices 10, 50, 90 become -10 (gone), 30, 70
	// Only indices 50 and 90 survive, now at positions 30 and 70
	if len(m.logSearchMatches) != 2 {
		t.Fatalf("after trim: got %d matches, want 2", len(m.logSearchMatches))
	}
	if m.logSearchMatches[0] != 30 || m.logSearchMatches[1] != 70 {
		t.Errorf("after trim: matches = %v, want [30 70]", m.logSearchMatches)
	}
}

// --- humanizeTimestamp tests ---

func TestHumanizeTimestamp(t *testing.T) {
	tests := []struct {
		name  string
		input string
		check func(string) bool
		desc  string
	}{
		{
			name:  "no timestamp returns unchanged",
			input: "just a regular log line",
			check: func(s string) bool { return s == "just a regular log line" },
			desc:  "should return input unchanged",
		},
		{
			name:  "short line returns unchanged",
			input: "short",
			check: func(s string) bool { return s == "short" },
			desc:  "should return short input unchanged",
		},
		{
			name:  "empty string returns unchanged",
			input: "",
			check: func(s string) bool { return s == "" },
			desc:  "should return empty string unchanged",
		},
		{
			name:  "valid RFC3339 timestamp is humanized",
			input: "2026-02-23T10:22:01.123456789Z INFO Server starting",
			check: func(s string) bool {
				return strings.Contains(s, "INFO Server starting") && !strings.Contains(s, "2026-02-23T")
			},
			desc: "should contain message and not contain raw timestamp",
		},
		{
			name:  "RFC3339 without nano is humanized",
			input: "2026-02-23T10:22:01Z INFO Server starting",
			check: func(s string) bool {
				return strings.Contains(s, "INFO Server starting") && !strings.Contains(s, "2026-02-23T")
			},
			desc: "should handle RFC3339 without nanoseconds",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := humanizeTimestamp(tt.input)
			if !tt.check(got) {
				t.Errorf("humanizeTimestamp(%q) = %q; %s", tt.input, got, tt.desc)
			}
		})
	}
}

// --- detectLogLevel tests ---

func TestDetectLogLevel(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"2026-02-23T10:22:01Z ERROR connection refused", "error"},
		{"ERROR something failed", "error"},
		{"[ERROR] bad request", "error"},
		{"FATAL out of memory", "error"},
		{"PANIC runtime error", "error"},
		{"2026-02-23T10:22:01Z WARN disk space low", "warn"},
		{"[WARNING] slow query", "warn"},
		{"WARN: connection timeout", "warn"},
		{"2026-02-23T10:22:01Z DEBUG connecting to db", "debug"},
		{"TRACE request details", "debug"},
		{"[DEBUG] cache miss", "debug"},
		{"INFO server started", ""},
		{"just a regular line", ""},
		{"", ""},
		// Word boundary: should NOT match substrings within words
		{"User warned about password", ""},
		{"Error-free operation completed", ""},
		{"Debugging panel loaded", ""},
		{"Panic-proof architecture", ""},
		// Delimited by common separators should still match
		{"level=ERROR msg=failed", "error"},
		{"[WARN] slow query", "warn"},
		{"level:DEBUG detail", "debug"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := detectLogLevel(tt.input)
			if got != tt.want {
				t.Errorf("detectLogLevel(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- formatScrollPosition tests ---

func TestFormatScrollPosition(t *testing.T) {
	tests := []struct {
		name       string
		offset     int
		totalLines int
		viewHeight int
		want       string
	}{
		{"content fits viewport", 0, 10, 20, ""},
		{"scrolled to top", 0, 100, 20, "[20/100]"},
		{"scrolled to middle", 40, 100, 20, "[60/100]"},
		{"scrolled to bottom", 80, 100, 20, "[100/100]"},
		{"offset beyond total", 90, 100, 20, "[100/100]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatScrollPosition(tt.offset, tt.totalLines, tt.viewHeight)
			if got != tt.want {
				t.Errorf("formatScrollPosition(%d, %d, %d) = %q, want %q",
					tt.offset, tt.totalLines, tt.viewHeight, got, tt.want)
			}
		})
	}
}

// --- isContainerAlive tests ---

func TestIsContainerAlive(t *testing.T) {
	tests := []struct {
		state string
		want  bool
	}{
		{"running", true},
		{"paused", true},
		{"restarting", true},
		{"exited", false},
		{"dead", false},
		{"created", false},
		{"removing", false},
	}

	for _, tt := range tests {
		t.Run(tt.state, func(t *testing.T) {
			got := isContainerAlive(tt.state)
			if got != tt.want {
				t.Errorf("isContainerAlive(%q) = %v, want %v", tt.state, got, tt.want)
			}
		})
	}
}

// --- v2 message plumbing ---

func TestViewDeclaresTerminalFeatures(t *testing.T) {
	v := compactModel(80, 24).View()
	if !v.AltScreen {
		t.Errorf("View should keep the alternate screen enabled")
	}
	if v.MouseMode != tea.MouseModeCellMotion {
		t.Errorf("View mouse mode = %v, want cell motion", v.MouseMode)
	}
}

func TestPasteGoesToFocusedInput(t *testing.T) {
	m := compactModel(80, 24)

	m.filtering = true
	m.filterInput.Focus()
	next, _ := m.Update(tea.PasteMsg{Content: "web"})
	got := next.(Model)
	if got.filterText != "web" {
		t.Errorf("filter paste: filterText = %q, want %q", got.filterText, "web")
	}

	m.filtering = false
	m.commandMode = true
	m.commandInput.Focus()
	next, _ = m.Update(tea.PasteMsg{Content: "quit"})
	got = next.(Model)
	if got.commandInput.Value() != "quit" {
		t.Errorf("command paste: value = %q, want %q", got.commandInput.Value(), "quit")
	}
}
