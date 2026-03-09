// Package theme provides color definitions with adaptive light/dark mode support.
package theme

import "github.com/charmbracelet/lipgloss"

// Theme holds all color definitions for the UI.
// Colors use AdaptiveColor to automatically adjust for light/dark terminals.
type Theme struct {
	// Borders
	PrimaryBorder lipgloss.AdaptiveColor
	FaintBorder   lipgloss.AdaptiveColor
	FocusBorder   lipgloss.AdaptiveColor

	// Text colors
	PrimaryText   lipgloss.AdaptiveColor
	SecondaryText lipgloss.AdaptiveColor
	FaintText     lipgloss.AdaptiveColor
	InverseText   lipgloss.AdaptiveColor

	// Status colors
	SuccessText lipgloss.AdaptiveColor
	WarningText lipgloss.AdaptiveColor
	ErrorText   lipgloss.AdaptiveColor

	// Issue state colors (GitHub-inspired)
	OpenState   lipgloss.AdaptiveColor
	ClosedState lipgloss.AdaptiveColor
	MergedState lipgloss.AdaptiveColor

	// UI element colors
	SelectedBackground lipgloss.AdaptiveColor
	HeaderBackground   lipgloss.AdaptiveColor
	TableHeaderText    lipgloss.AdaptiveColor

	// Similarity score colors
	SimilarityHigh   lipgloss.AdaptiveColor
	SimilarityMedium lipgloss.AdaptiveColor
	SimilarityLow    lipgloss.AdaptiveColor

	// Label colors
	LabelBackground lipgloss.AdaptiveColor
	LabelText       lipgloss.AdaptiveColor
}

// DefaultTheme returns the default theme with GitHub-inspired colors.
func DefaultTheme() Theme {
	return Theme{
		// Borders - subtle in both modes
		PrimaryBorder: lipgloss.AdaptiveColor{Light: "#d0d7de", Dark: "#444c56"},
		FaintBorder:   lipgloss.AdaptiveColor{Light: "#d8dee4", Dark: "#30363d"},
		FocusBorder:   lipgloss.AdaptiveColor{Light: "#0969da", Dark: "#58a6ff"},

		// Text colors
		PrimaryText:   lipgloss.AdaptiveColor{Light: "#1f2328", Dark: "#e6edf3"},
		SecondaryText: lipgloss.AdaptiveColor{Light: "#59636e", Dark: "#8b949e"},
		FaintText:     lipgloss.AdaptiveColor{Light: "#8c959f", Dark: "#6e7681"},
		InverseText:   lipgloss.AdaptiveColor{Light: "#ffffff", Dark: "#ffffff"},

		// Status colors - GitHub's status colors
		SuccessText: lipgloss.AdaptiveColor{Light: "#1a7f37", Dark: "#3fb950"},
		WarningText: lipgloss.AdaptiveColor{Light: "#9a6700", Dark: "#d29922"},
		ErrorText:   lipgloss.AdaptiveColor{Light: "#d1242f", Dark: "#f85149"},

		// Issue states - GitHub's exact colors
		OpenState:   lipgloss.AdaptiveColor{Light: "#1a7f37", Dark: "#238636"},
		ClosedState: lipgloss.AdaptiveColor{Light: "#8250df", Dark: "#8957e5"},
		MergedState: lipgloss.AdaptiveColor{Light: "#8250df", Dark: "#a371f7"},

		// UI elements
		SelectedBackground: lipgloss.AdaptiveColor{Light: "#ddf4ff", Dark: "#388bfd26"},
		HeaderBackground:   lipgloss.AdaptiveColor{Light: "#f6f8fa", Dark: "#161b22"},
		TableHeaderText:    lipgloss.AdaptiveColor{Light: "#59636e", Dark: "#8b949e"},

		// Similarity scores
		SimilarityHigh:   lipgloss.AdaptiveColor{Light: "#1a7f37", Dark: "#238636"},
		SimilarityMedium: lipgloss.AdaptiveColor{Light: "#9a6700", Dark: "#d29922"},
		SimilarityLow:    lipgloss.AdaptiveColor{Light: "#8c959f", Dark: "#6e7681"},

		// Labels
		LabelBackground: lipgloss.AdaptiveColor{Light: "#ddf4ff", Dark: "#388bfd26"},
		LabelText:       lipgloss.AdaptiveColor{Light: "#0969da", Dark: "#58a6ff"},
	}
}

// Glyphs holds common icons/symbols used in the UI.
var Glyphs = struct {
	Open       string
	Closed     string
	Merged     string
	Comment    string
	Check      string
	Cross      string
	Dot        string
	Arrow      string
	ArrowRight string
	ArrowLeft  string
	Ellipsis   string
	Search     string
	Filter     string
	Help       string
	Spinner    string
}{
	Open:       "●",
	Closed:     "✗",
	Merged:     "◆",
	Comment:    "💬",
	Check:      "✓",
	Cross:      "✗",
	Dot:        "•",
	Arrow:      "→",
	ArrowRight: "▶",
	ArrowLeft:  "◀",
	Ellipsis:   "…",
	Search:     "🔍",
	Filter:     "⏲",
	Help:       "?",
	Spinner:    "⠋",
}
