package app

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k3vur/tug/internal/docker"
)

func (m Model) handleFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filtering = false
		m.filterText = ""
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.applyFilter()
		m.sortContainers()
		return m, nil
	case "enter":
		m.filtering = false
		m.filterText = m.filterInput.Value()
		m.filterInput.Blur()
		m.applyFilter()
		m.sortContainers()
		return m, nil
	default:
		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(msg)
		m.filterText = m.filterInput.Value()
		m.applyFilter()
		m.sortContainers()
		if m.cursor >= len(m.filtered) {
			m.cursor = max(0, len(m.filtered)-1)
		}
		return m, cmd
	}
}

func (m *Model) applyFilter() {
	// Always copy to avoid mutating m.containers when sorting
	if m.filterText == "" {
		m.filtered = make([]docker.ContainerInfo, len(m.containers))
		copy(m.filtered, m.containers)
		return
	}
	query := strings.ToLower(m.filterText)
	m.filtered = nil
	for i := range m.containers {
		c := &m.containers[i]
		if fuzzyMatch(query, strings.ToLower(c.Name)) ||
			fuzzyMatch(query, strings.ToLower(c.Image)) ||
			fuzzyMatch(query, strings.ToLower(c.ShortID)) {
			m.filtered = append(m.filtered, *c)
		}
	}
}

func (m *Model) toggleSort(field SortField) {
	if m.sortField == field {
		m.sortAsc = !m.sortAsc
	} else {
		m.sortField = field
		m.sortAsc = true
	}
	m.sortContainers()
}

func (m *Model) sortContainers() {
	if len(m.filtered) == 0 {
		return
	}
	sf := m.sortField
	asc := m.sortAsc
	cache := m.statsCache
	sort.SliceStable(m.filtered, func(i, j int) bool {
		a, b := &m.filtered[i], &m.filtered[j]
		var cmp int
		switch sf {
		case SortName:
			cmp = strings.Compare(a.Name, b.Name)
		case SortImage:
			cmp = strings.Compare(a.Image, b.Image)
		case SortStatus:
			cmp = strings.Compare(a.State, b.State)
		case SortCPU:
			sa := cache[a.ID]
			sb := cache[b.ID]
			if sa.CPUPercent < sb.CPUPercent {
				cmp = -1
			} else if sa.CPUPercent > sb.CPUPercent {
				cmp = 1
			}
		case SortMem:
			sa := cache[a.ID]
			sb := cache[b.ID]
			if sa.MemUsage < sb.MemUsage {
				cmp = -1
			} else if sa.MemUsage > sb.MemUsage {
				cmp = 1
			}
		case SortUptime:
			if a.Created.Before(b.Created) {
				cmp = -1
			} else if a.Created.After(b.Created) {
				cmp = 1
			}
		}
		if !asc {
			cmp = -cmp
		}
		return cmp < 0
	})
}

func (m *Model) pruneStatsCache() {
	ids := make(map[string]bool, len(m.containers))
	for _, c := range m.containers {
		ids[c.ID] = true
	}
	for id := range m.statsCache {
		if !ids[id] {
			delete(m.statsCache, id)
		}
	}
}

func fuzzyMatch(query, target string) bool {
	qi := 0
	for ti := 0; ti < len(target) && qi < len(query); ti++ {
		if target[ti] == query[qi] {
			qi++
		}
	}
	return qi == len(query)
}
