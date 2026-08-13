package app

import (
	"strings"

	"github.com/k3vur/tug/internal/ui"
)

func (m Model) viewHelp() string {
	help := `
  NAVIGATION                             ACTIONS
    j/k, Up/Down .... Move cursor          l .......... View logs
    g/G, Home/End ... Jump top/bottom      s .......... Shell into
    Ctrl-d/u ........ Page down/up         x .......... Stop
    Enter ........... Inspect              r .......... Restart
                                           d .......... Delete
  FILTERING & SORTING                     p .......... Pause toggle
    / ............... Filter
    1-6 ............. Sort by column      DISPLAY
    : ............... Command mode         a .......... Toggle all
                                           i .......... Toggle IDs
  GENERAL
    ? ............... This help          LOG VIEWER
    q, Ctrl-c ...... Quit                 f .......... Follow
    Esc ............. Back / Cancel        w .......... Wrap lines
                                           t .......... Timestamps
                                           / .......... Search
                                           j/k ........ Scroll
`
	var b strings.Builder
	b.WriteString(ui.OverlayHeaderStyle.Render("HELP"))
	b.WriteString("\n")
	b.WriteString(strings.Repeat("─", m.width))
	b.WriteString("\n")
	b.WriteString(help)

	helpLines := strings.Count(help, "\n")
	for i := helpLines + 2; i < m.height-1; i++ {
		b.WriteString("\n")
	}

	b.WriteString(ui.FooterStyle.Render(ui.FooterDescStyle.Render("Press Esc to close")))
	return b.String()
}
