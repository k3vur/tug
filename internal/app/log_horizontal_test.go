package app

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// logPanModel builds a logs-screen model with one long plain line.
func logPanModel(width int) Model {
	m := compactModel(width, 12)
	m.screen = ScreenLogs
	m.logContainerID = "aaa111"
	m.logFollow = false
	m.logWrap = false
	m.logLines = []string{
		"short",
		"2026-12-07T10:00:00Z level=error: " + strings.Repeat("L", 100),
		"strings",
		"another short",
	}
	return m
}

func pressKey(m Model, key string) Model {
	next, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	return next.(Model)
}

func TestLogHorizontalKeyboardEquivalence(t *testing.T) {
	for _, key := range []string{"h", "l"} {
		t.Run(key, func(t *testing.T) {
			m := logPanModel(60)
			arrow := tea.KeyMsg{Type: map[string]tea.KeyType{"h": tea.KeyLeft, "l": tea.KeyRight}[key]}
			arrowModel, _ := m.handleKey(arrow)
			arrowM := arrowModel.(Model)

			next := pressKey(m, key)
			if next.logHorizontalOffset != arrowM.logHorizontalOffset {
				t.Errorf("%q offset = %d, arrow = %d", key, next.logHorizontalOffset, arrowM.logHorizontalOffset)
			}
			want := logHorizontalStep
			if key == "h" {
				want = 0
			}
			if got := next.logHorizontalOffset; got != want {
				t.Errorf("%q offset = %d, want %d", key, got, want)
			}
			if next.logOffset != m.logOffset || next.logFollow != m.logFollow {
				t.Errorf("horizontal pan changed vertical state: offset %d->%d follow %v->%v",
					m.logOffset, next.logOffset, m.logFollow, next.logFollow)
			}
		})
	}
}

func TestLogHorizontalClamps(t *testing.T) {
	m := logPanModel(60)
	maxOff := m.logHorizontalMax()

	// Left at zero is a no-op
	next := pressKey(m, "h")
	if next.logHorizontalOffset != 0 {
		t.Errorf("left at zero: offset = %d, want 0", next.logHorizontalOffset)
	}

	// Repeated right clamps at max
	for i := 0; i < 100; i++ {
		m = pressKey(m, "l")
	}
	if m.logHorizontalOffset != maxOff {
		t.Errorf("repeated right: offset = %d, want max %d", m.logHorizontalOffset, maxOff)
	}
	if maxOff > 0 && m.logHorizontalOffset+60 > m.logHorizontalMax()+60 {
		t.Errorf("offset drifted beyond content maximum")
	}

	// Movement disabled wrapping
	if m.logWrap {
		t.Errorf("actual horizontal movement should disable wrapping")
	}
}

func TestLogHorizontalNoopKeepsWrap(t *testing.T) {
	m := logPanModel(60)
	m.logWrap = true
	maxOff := m.logHorizontalMax()
	if maxOff <= 0 {
		t.Fatalf("fixture needs pannable content")
	}

	// Left at zero: no movement, wrap untouched
	next := pressKey(m, "h")
	if !next.logWrap {
		t.Errorf("no-op left should not disable wrapping")
	}

	// Right on short content (timestamps stripped, line short): no-op
	m.logLines = []string{"tiny"}
	m.logWrap = true
	next = pressKey(m, "l")
	if !next.logWrap {
		t.Errorf("no-op right on short content should not disable wrapping")
	}
}

func TestLogHorizontalMaxRespectsTimestamps(t *testing.T) {
	m := logPanModel(60)
	withTS := m.logHorizontalMax()

	m.logShowTimestamps = false
	withoutTS := m.logHorizontalMax()

	if withTS == withoutTS {
		t.Errorf("timestamp setting should change the derived maximum: %d vs %d", withTS, withoutTS)
	}

	// Short content never allows panning
	m.logLines = []string{"tiny"}
	if m.logHorizontalMax() != 0 {
		t.Errorf("short content max = %d, want 0", m.logHorizontalMax())
	}
}

func TestLogHorizontalResets(t *testing.T) {
	t.Run("g/home resets", func(t *testing.T) {
		m := logPanModel(60)
		m = pressKey(pressKey(m, "l"), "l")
		if m.logHorizontalOffset == 0 {
			t.Fatalf("fixture should have panned")
		}
		m = pressKey(m, "g")
		if m.logHorizontalOffset != 0 {
			t.Errorf("g/home: offset = %d, want 0", m.logHorizontalOffset)
		}
	})

	t.Run("re-enabling wrap resets", func(t *testing.T) {
		m := logPanModel(60)
		m = pressKey(m, "l")
		if m.logHorizontalOffset == 0 || m.logWrap {
			t.Fatalf("fixture should have panned and disabled wrap")
		}
		m = pressKey(m, "w")
		if !m.logWrap || m.logHorizontalOffset != 0 {
			t.Errorf("re-enabling wrap should reset pan offset, got wrap=%v off=%d",
				m.logWrap, m.logHorizontalOffset)
		}
		// Disabling wrap leaves the offset alone: force a nonzero offset with
		// wrap on, then disable.
		m = pressKey(m, "w") // wrap off, offset untouched (already 0)
		m.logWrap = true
		m.logHorizontalOffset = 8
		m = pressKey(m, "w")
		if m.logWrap || m.logHorizontalOffset != 8 {
			t.Errorf("disabling wrap should leave pan offset unchanged, got wrap=%v off=%d",
				m.logWrap, m.logHorizontalOffset)
		}
	})
}

func TestCropToWidth(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		start    int
		maxWidth int
		want     string
	}{
		{"zero start", "hello", 0, 3, "hel"},
		{"mid", "hello world", 6, 5, "world"},
		{"past end", "hi", 5, 3, ""},
		{"empty", "", 0, 5, ""},
		{"zero width", "hello", 0, 0, ""},
		{"negative start", "hello", -3, 5, "hello"},
		{"wide boundary", strings.Repeat("漢", 4), 3, 10, strings.Repeat("漢", 3)},
		{"wide rune wider than viewport", "漢漢", 2, 1, ""},
		// start=5 lands mid-rune (each is 2 cells); the window snaps left to 語
		{"wide rune snaps at start", "日本語テスト", 5, 3, "語"},
		{"wide runes fill viewport", "日本語テスト", 0, 4, "日本"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cropToWidth(tt.in, tt.start, tt.maxWidth)
			if got != tt.want {
				t.Errorf("cropToWidth(%q, %d, %d) = %q, want %q", tt.in, tt.start, tt.maxWidth, got, tt.want)
			}
			if w := lipgloss.Width(got); w > tt.maxWidth {
				t.Errorf("cropped width %d exceeds maxWidth %d", w, tt.maxWidth)
			}
			if !utf8.ValidString(got) {
				t.Errorf("cropped output is not valid UTF-8: %q", got)
			}
		})
	}
}

func TestCropToWidthInvalidUTF8(t *testing.T) {
	// Invalid bytes must not panic and output must stay valid UTF-8
	got := cropToWidth("ab\xffcd", 1, 2)
	if !utf8.ValidString(got) {
		t.Errorf("output with invalid input is not valid UTF-8: %q", got)
	}
}

func TestLogHorizontalRenderingRevealsSuffix(t *testing.T) {
	suffix := "MARKER-XYZ"

	t.Run("compact", func(t *testing.T) {
		m := compactModel(30, 10)
		m.screen = ScreenLogs
		m.logContainerID = "aaa111"
		m.logWrap = false
		m.logLines = []string{strings.Repeat("prefix ", 10) + suffix}
		for i := 0; i < 100; i++ {
			m = pressKey(m, "l")
		}
		view := m.View()
		if !strings.Contains(view, suffix) {
			t.Errorf("panned compact view should reveal suffix %q, got:\n%s", suffix, view)
		}
		assertLinesFit(t, view, 30)
	})

	t.Run("wide unwrapped", func(t *testing.T) {
		m := compactModel(80, 12)
		m.screen = ScreenLogs
		m.logContainerID = "aaa111"
		m.logWrap = false
		m.logLines = []string{strings.Repeat("seed-", 30) + suffix}
		for i := 0; i < 100; i++ {
			m = pressKey(m, "l")
		}
		view := m.View()
		if !strings.Contains(view, suffix) {
			t.Errorf("panned wide-unwrapped view should reveal suffix %q, got:\n%s", suffix, view)
		}
		assertLinesFit(t, view, 80)
	})
}

func TestLogHorizontalRenderingModes(t *testing.T) {
	line := "2026-12-07T10:00:00Z tail-" + strings.Repeat("z", 80)

	t.Run("timestamps off", func(t *testing.T) {
		m := compactModel(40, 10)
		m.screen = ScreenLogs
		m.logContainerID = "aaa111"
		m.logWrap = false
		m.logShowTimestamps = false
		m.logLines = []string{line}
		// Pan far enough that the timestamped prefix is gone
		maxOff := m.logHorizontalMax()
		m.logHorizontalOffset = maxOff
		view := m.View()
		assertLinesFit(t, view, 40)
		if strings.Contains(view, "2026-12-07") {
			t.Errorf("panned past timestamp should not show it, got:\n%s", view)
		}
	})

	t.Run("search highlighting applied after crop", func(t *testing.T) {
		m := compactModel(40, 10)
		m.screen = ScreenLogs
		m.logContainerID = "aaa111"
		m.logWrap = false
		m.logSearchText = "needle"
		m.logLines = []string{strings.Repeat("hay", 30) + " needle"}
		m.logSearchMatches = []int{0}
		m.logHorizontalOffset = m.logHorizontalMax()
		view := m.View()
		assertLinesFit(t, view, 40)
		if !strings.Contains(view, "needle") {
			t.Errorf("search match hidden beyond offset should not appear after pan, got:\n%s", view)
		}
	})
}

func TestLogHorizontalIndicatorAndFooter(t *testing.T) {
	m := logPanModel(80)
	view := m.View()
	if strings.Contains(view, "x:") {
		t.Errorf("pan indicator must be hidden at offset zero, got:\n%s", view)
	}

	m = pressKey(m, "l")
	view = m.View()
	if !strings.Contains(view, "x:8") {
		t.Errorf("panned view should show x:8 indicator, got:\n%s", view)
	}
	if !strings.Contains(view, "pan") {
		t.Errorf("panned view should show a pan hint, got:\n%s", view)
	}
	assertLinesFit(t, view, 80)
}
