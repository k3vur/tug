package docker

import (
	"strings"
	"testing"
)

func TestShellList(t *testing.T) {
	got := shellList()
	want := "/bin/bash /bin/sh /bin/ash"
	if got != want {
		t.Errorf("shellList() = %q, want %q", got, want)
	}
}

func TestShellListContainsAllDefaultShells(t *testing.T) {
	got := shellList()
	for _, sh := range defaultShells {
		if !strings.Contains(got, sh) {
			t.Errorf("shellList() = %q, does not contain %q", got, sh)
		}
	}
}

func TestShellListIsSpaceSeparated(t *testing.T) {
	got := shellList()
	parts := strings.Split(got, " ")
	if len(parts) != len(defaultShells) {
		t.Errorf("shellList() split into %d parts, want %d", len(parts), len(defaultShells))
	}
	for i, part := range parts {
		if part != defaultShells[i] {
			t.Errorf("shellList() part[%d] = %q, want %q", i, part, defaultShells[i])
		}
	}
}

func TestShellListNoLeadingOrTrailingSpaces(t *testing.T) {
	got := shellList()
	if strings.HasPrefix(got, " ") {
		t.Errorf("shellList() has leading space: %q", got)
	}
	if strings.HasSuffix(got, " ") {
		t.Errorf("shellList() has trailing space: %q", got)
	}
}
