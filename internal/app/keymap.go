package app

import "github.com/charmbracelet/bubbles/key"

// KeyMap defines all keybindings for the application.
type KeyMap struct {
	// Navigation
	Up       key.Binding
	Down     key.Binding
	Top      key.Binding
	Bottom   key.Binding
	PageUp   key.Binding
	PageDown key.Binding

	// Actions
	Logs    key.Binding
	Shell   key.Binding
	Stop    key.Binding
	Restart key.Binding
	Delete  key.Binding
	Pause   key.Binding
	Inspect key.Binding

	// Display
	ToggleAll key.Binding
	ToggleID  key.Binding
	Sort1     key.Binding
	Sort2     key.Binding
	Sort3     key.Binding
	Sort4     key.Binding
	Sort5     key.Binding
	Sort6     key.Binding

	// Search & command
	Filter  key.Binding
	Command key.Binding

	// General
	Help key.Binding
	Quit key.Binding
	Back key.Binding
}

// DefaultKeyMap returns the default keybindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up: key.NewBinding(
			key.WithKeys("k", "up"),
			key.WithHelp("k/Up", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("j", "down"),
			key.WithHelp("j/Down", "down"),
		),
		Top: key.NewBinding(
			key.WithKeys("g", "home"),
			key.WithHelp("g/Home", "top"),
		),
		Bottom: key.NewBinding(
			key.WithKeys("G", "end"),
			key.WithHelp("G/End", "bottom"),
		),
		PageUp: key.NewBinding(
			key.WithKeys("ctrl+u"),
			key.WithHelp("Ctrl-u", "page up"),
		),
		PageDown: key.NewBinding(
			key.WithKeys("ctrl+d"),
			key.WithHelp("Ctrl-d", "page down"),
		),
		Logs: key.NewBinding(
			key.WithKeys("l"),
			key.WithHelp("l", "logs"),
		),
		Shell: key.NewBinding(
			key.WithKeys("s"),
			key.WithHelp("s", "shell"),
		),
		Stop: key.NewBinding(
			key.WithKeys("x"),
			key.WithHelp("x", "stop"),
		),
		Restart: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "restart"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d"),
			key.WithHelp("d", "delete"),
		),
		Pause: key.NewBinding(
			key.WithKeys("p"),
			key.WithHelp("p", "pause"),
		),
		Inspect: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("Enter", "inspect"),
		),
		ToggleAll: key.NewBinding(
			key.WithKeys("a"),
			key.WithHelp("a", "toggle all"),
		),
		ToggleID: key.NewBinding(
			key.WithKeys("i"),
			key.WithHelp("i", "toggle ID"),
		),
		Sort1: key.NewBinding(key.WithKeys("1")),
		Sort2: key.NewBinding(key.WithKeys("2")),
		Sort3: key.NewBinding(key.WithKeys("3")),
		Sort4: key.NewBinding(key.WithKeys("4")),
		Sort5: key.NewBinding(key.WithKeys("5")),
		Sort6: key.NewBinding(key.WithKeys("6")),
		Filter: key.NewBinding(
			key.WithKeys("/"),
			key.WithHelp("/", "filter"),
		),
		Command: key.NewBinding(
			key.WithKeys(":"),
			key.WithHelp(":", "command"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("Esc", "back"),
		),
	}
}
