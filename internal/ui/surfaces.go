package ui

import (
	"image/color"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// surfaces are the shades that separate the window's areas (soft redesign
// spec, "Surfaces"). Pop surfaces (palette, alert cards, popovers) use the
// theme's ToastBG.
type surfaces struct {
	Shell color.NRGBA // title bar, sidebar, status bar, gutters
	Sheet color.NRGBA // terminal, tab strip, board, documents, settings pane
	Lift  color.NRGBA // selected tab, buttons on the sheet
	Side  color.NRGBA // selected row on the shell, meter tracks
	Hover color.NRGBA // hovered rows, settings cards
	Code  color.NRGBA // code blocks and table heads in documents and reports
}

// surfacesFor derives them from any theme; no theme has values of its own.
// A light theme's shell is only slightly darker than its chrome.
func surfacesFor(t theme.Theme) surfaces {
	black := color.NRGBA{A: 0xff}
	shade := float32(0.30)
	if isLight(t.Term.BG) {
		shade = 0.04
	}
	bg, fg := t.Term.BG, t.Term.FG
	shell := mix(t.UI.Chrome, black, shade)
	return surfaces{
		Shell: shell,
		Sheet: bg,
		Lift:  mix(bg, fg, 0.09),
		Side:  mix(shell, fg, 0.12),
		Hover: mix(bg, fg, 0.045),
		Code:  mix(bg, fg, 0.07),
	}
}
