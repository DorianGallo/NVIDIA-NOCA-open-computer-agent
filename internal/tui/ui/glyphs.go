package ui

// Box-drawing glyphs for composing ASCII diagrams (e.g. the simple-mode
// topology) outside this package. Rendering code under internal/tui must
// route box-drawing through this facade rather than hard-coding the runes.
const (
	BoxTopLeft     = "┌"
	BoxTopRight    = "┐"
	BoxBottomLeft  = "└"
	BoxBottomRight = "┘"
	BoxVertical    = "│"
	BoxHorizontal  = "─"
)
