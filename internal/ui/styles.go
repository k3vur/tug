// Package ui defines lipgloss styles and color constants for the TUI.
package ui

import "github.com/charmbracelet/lipgloss"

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
