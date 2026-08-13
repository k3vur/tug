// Package ui defines lipgloss styles and color constants for the TUI.
package ui

import (
	"os"

	"github.com/charmbracelet/lipgloss"
)

// NoColor indicates whether color output is disabled.
var NoColor bool

// InitStyles checks for NO_COLOR env var or TERM=dumb and adjusts styles.
// Must be called before the TUI starts.
func InitStyles() {
	_, noColor := os.LookupEnv("NO_COLOR")
	term := os.Getenv("TERM")
	if noColor || term == "dumb" {
		NoColor = true
		disableColors()
	}
}

// disableColors replaces all color styles with plain text alternatives.
func disableColors() {
	// Reset all colors to no-color
	HeaderStyle = lipgloss.NewStyle().Bold(true).Padding(0, 1)
	HeaderContextStyle = lipgloss.NewStyle()
	HeaderCountStyle = lipgloss.NewStyle()

	TableHeaderStyle = lipgloss.NewStyle().Bold(true)
	SelectedRowStyle = lipgloss.NewStyle().Bold(true).Underline(true)
	NormalRowStyle = lipgloss.NewStyle()
	CursorStyle = lipgloss.NewStyle().Bold(true)

	FooterStyle = lipgloss.NewStyle().Padding(0, 1)
	FooterKeyStyle = lipgloss.NewStyle().Bold(true)
	FooterDescStyle = lipgloss.NewStyle()

	OverlayHeaderStyle = lipgloss.NewStyle().Bold(true).Padding(0, 1)
	DialogStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 2)
	DialogTitleStyle = lipgloss.NewStyle().Bold(true)
	ErrorStyle = lipgloss.NewStyle().Bold(true)
	SuccessStyle = lipgloss.NewStyle()
	WarnStyle = lipgloss.NewStyle()

	FilterPromptStyle = lipgloss.NewStyle().Bold(true)
	FilterInputStyle = lipgloss.NewStyle()

	NotifSuccessStyle = lipgloss.NewStyle()
	NotifErrorStyle = lipgloss.NewStyle().Bold(true)
	NotifInfoStyle = lipgloss.NewStyle()

	SearchMatchStyle = lipgloss.NewStyle().Bold(true)
	SearchCurrentMatchStyle = lipgloss.NewStyle().Bold(true).Underline(true)

	InfoLabelStyle = lipgloss.NewStyle().Width(13).Align(lipgloss.Right)
	InfoValueStyle = lipgloss.NewStyle()
	InfoHighlightStyle = lipgloss.NewStyle().Bold(true)

	ShortcutKeyStyle = lipgloss.NewStyle().Bold(true)
	ShortcutDescStyle = lipgloss.NewStyle()

	LogoStyle = lipgloss.NewStyle().Bold(true)

	DimRowStyle = lipgloss.NewStyle()
	DimTextStyle = lipgloss.NewStyle()

	LogLevelErrorStyle = lipgloss.NewStyle().Bold(true)
	LogLevelWarnStyle = lipgloss.NewStyle()
	LogLevelDebugStyle = lipgloss.NewStyle()

	AltRowStyle = lipgloss.NewStyle()

	InspectLabelStyle = lipgloss.NewStyle().Width(14).Align(lipgloss.Right)
	InspectValueStyle = lipgloss.NewStyle()
	InspectSectionStyle = lipgloss.NewStyle().Bold(true)

	TitleBarStyle = lipgloss.NewStyle().Bold(true)
	TitleBarRuleStyle = lipgloss.NewStyle()
}

// Colors
var (
	ColorGreen      = lipgloss.Color("#00ff87")
	ColorYellow     = lipgloss.Color("#ffff00")
	ColorRed        = lipgloss.Color("#ff5f5f")
	ColorBlue       = lipgloss.Color("#5f87ff")
	ColorGray       = lipgloss.Color("#808080")
	ColorCyan       = lipgloss.Color("#00d7ff")
	ColorWhite      = lipgloss.Color("#ffffff")
	ColorDimGray    = lipgloss.Color("#585858")
	ColorBg         = lipgloss.Color("#1a1a2e")
	ColorHeaderBg   = lipgloss.Color("#16213e")
	ColorFooterBg   = lipgloss.Color("#2a2a3e")
	ColorSelectedBg = lipgloss.Color("#0f3460")
)

// Header styles
var (
	HeaderStyle = lipgloss.NewStyle().
			Background(ColorHeaderBg).
			Foreground(ColorWhite).
			Bold(true).
			Padding(0, 1)

	HeaderContextStyle = lipgloss.NewStyle().
				Foreground(ColorCyan)

	HeaderCountStyle = lipgloss.NewStyle().
				Foreground(ColorGray)
)

// Table styles
var (
	TableHeaderStyle = lipgloss.NewStyle().
				Foreground(ColorCyan).
				Bold(true)

	SelectedRowStyle = lipgloss.NewStyle().
				Background(ColorSelectedBg).
				Foreground(ColorWhite).
				Bold(true)

	NormalRowStyle = lipgloss.NewStyle().
			Foreground(ColorWhite)

	CursorStyle = lipgloss.NewStyle().
			Foreground(ColorCyan).
			Bold(true)
)

// StatusStyle returns a style colored by container state.
func StatusStyle(state string) lipgloss.Style {
	if NoColor {
		switch state {
		case "dead":
			return lipgloss.NewStyle().Bold(true)
		default:
			return lipgloss.NewStyle()
		}
	}
	switch state {
	case "running":
		return lipgloss.NewStyle().Foreground(ColorGreen)
	case "restarting":
		return lipgloss.NewStyle().Foreground(ColorYellow)
	case "paused":
		return lipgloss.NewStyle().Foreground(ColorYellow)
	case "exited":
		return lipgloss.NewStyle().Foreground(ColorGray)
	case "dead":
		return lipgloss.NewStyle().Foreground(ColorRed).Bold(true)
	case "created":
		return lipgloss.NewStyle().Foreground(ColorBlue)
	case "removing":
		return lipgloss.NewStyle().Foreground(ColorYellow).Italic(true)
	default:
		return lipgloss.NewStyle().Foreground(ColorGray)
	}
}

// ResourceStyle returns a style colored by resource usage percentage.
func ResourceStyle(percent float64) lipgloss.Style {
	if NoColor {
		if percent > 80 {
			return lipgloss.NewStyle().Bold(true)
		}
		return lipgloss.NewStyle()
	}
	switch {
	case percent > 80:
		return lipgloss.NewStyle().Foreground(ColorRed)
	case percent > 50:
		return lipgloss.NewStyle().Foreground(ColorYellow)
	default:
		return lipgloss.NewStyle().Foreground(ColorGreen)
	}
}

// Footer styles
var (
	FooterStyle = lipgloss.NewStyle().
			Background(ColorFooterBg).
			Foreground(ColorGray).
			Padding(0, 1)

	FooterKeyStyle = lipgloss.NewStyle().
			Foreground(ColorCyan).
			Bold(true)

	FooterDescStyle = lipgloss.NewStyle().
			Foreground(ColorGray)
)

// Overlay styles
var (
	OverlayHeaderStyle = lipgloss.NewStyle().
				Foreground(ColorCyan).
				Bold(true).
				Padding(0, 1)

	DialogStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorCyan).
			Padding(1, 2)

	DialogTitleStyle = lipgloss.NewStyle().
				Foreground(ColorWhite).
				Bold(true)

	ErrorStyle = lipgloss.NewStyle().
			Foreground(ColorRed)

	SuccessStyle = lipgloss.NewStyle().
			Foreground(ColorGreen)

	WarnStyle = lipgloss.NewStyle().
			Foreground(ColorYellow)
)

// Filter bar styles
var (
	FilterPromptStyle = lipgloss.NewStyle().
				Foreground(ColorCyan).
				Bold(true)

	FilterInputStyle = lipgloss.NewStyle().
				Foreground(ColorWhite)
)

// Notification styles
var (
	NotifSuccessStyle = lipgloss.NewStyle().Foreground(ColorGreen)
	NotifErrorStyle   = lipgloss.NewStyle().Foreground(ColorRed)
	NotifInfoStyle    = lipgloss.NewStyle().Foreground(ColorYellow)
)

// NotifStyle returns the notification style for a given level ("success", "error", or default "info").
func NotifStyle(level string) lipgloss.Style {
	switch level {
	case "success":
		return NotifSuccessStyle
	case "error":
		return NotifErrorStyle
	default:
		return NotifInfoStyle
	}
}

// Search match styles
var (
	SearchMatchStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("#808000")).
				Foreground(ColorWhite)

	SearchCurrentMatchStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("#ffff00")).
				Foreground(lipgloss.Color("#000000")).
				Bold(true)
)

// Info panel styles (header area)
var (
	InfoLabelStyle = lipgloss.NewStyle().
			Foreground(ColorDimGray).
			Width(13).
			Align(lipgloss.Right)

	InfoValueStyle = lipgloss.NewStyle().
			Foreground(ColorWhite)

	InfoHighlightStyle = lipgloss.NewStyle().
				Foreground(ColorCyan).
				Bold(true)
)

// Shortcuts panel styles (header area)
var (
	ShortcutKeyStyle = lipgloss.NewStyle().
				Foreground(ColorCyan).
				Bold(true)

	ShortcutDescStyle = lipgloss.NewStyle().
				Foreground(ColorDimGray)
)

// LogoStyle is the style for the ASCII art logo in the header area.
var LogoStyle = lipgloss.NewStyle().
	Foreground(ColorCyan).
	Bold(true)

// Dim row style for stopped/exited containers
var (
	DimRowStyle  = lipgloss.NewStyle().Foreground(ColorDimGray)
	DimTextStyle = lipgloss.NewStyle().Foreground(ColorDimGray)
)

// Alternating row background
var (
	ColorAltRowBg = lipgloss.Color("#1e1e34")
	AltRowStyle   = lipgloss.NewStyle().Background(ColorAltRowBg)
)

// Inspect view styles
var (
	InspectLabelStyle = lipgloss.NewStyle().
				Foreground(ColorDimGray).
				Width(14).
				Align(lipgloss.Right)
	InspectValueStyle   = lipgloss.NewStyle().Foreground(ColorWhite)
	InspectSectionStyle = lipgloss.NewStyle().Foreground(ColorCyan).Bold(true)
)

// Log level styles
var (
	LogLevelErrorStyle = lipgloss.NewStyle().Foreground(ColorRed)
	LogLevelWarnStyle  = lipgloss.NewStyle().Foreground(ColorYellow)
	LogLevelDebugStyle = lipgloss.NewStyle().Foreground(ColorDimGray)
)

// Title bar styles
var (
	TitleBarStyle = lipgloss.NewStyle().
			Foreground(ColorWhite).
			Bold(true)

	TitleBarRuleStyle = lipgloss.NewStyle().
				Foreground(ColorDimGray)
)
