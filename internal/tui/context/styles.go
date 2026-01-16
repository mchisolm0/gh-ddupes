package context

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/mchisolm0/gh-ddupes/internal/tui/theme"
)

// Styles holds all lipgloss styles used throughout the UI.
// Styles are derived from the Theme colors for consistency.
type Styles struct {
	// Common styles
	Header    lipgloss.Style
	Status    lipgloss.Style
	Error     lipgloss.Style
	Help      lipgloss.Style
	FaintText lipgloss.Style

	// Panel styles
	Panel         lipgloss.Style
	PanelFocused  lipgloss.Style
	PanelTitle    lipgloss.Style
	PanelTitleDim lipgloss.Style

	// Table styles
	Table TableStyles

	// Sidebar styles
	Sidebar SidebarStyles

	// Footer styles
	Footer FooterStyles

	// Badge styles (for issue state, labels)
	Badge BadgeStyles

	// Similarity score styles
	Similarity SimilarityStyles

	// List item styles
	ListItem ListItemStyles
}

// TableStyles holds styles specific to the table component.
type TableStyles struct {
	Header       lipgloss.Style
	Cell         lipgloss.Style
	SelectedCell lipgloss.Style
	SelectedRow  lipgloss.Style
}

// SidebarStyles holds styles specific to the sidebar component.
type SidebarStyles struct {
	Panel    lipgloss.Style
	Title    lipgloss.Style
	Pager    lipgloss.Style
	Content  lipgloss.Style
	Meta     lipgloss.Style
	BodyText lipgloss.Style
}

// FooterStyles holds styles specific to the footer component.
type FooterStyles struct {
	Bar       lipgloss.Style
	Section   lipgloss.Style
	Help      lipgloss.Style
	ItemCount lipgloss.Style
}

// BadgeStyles holds styles for status badges and labels.
type BadgeStyles struct {
	Open      lipgloss.Style
	Closed    lipgloss.Style
	Merged    lipgloss.Style
	Label     lipgloss.Style
	LabelText lipgloss.Style
}

// SimilarityStyles holds styles for similarity score display.
type SimilarityStyles struct {
	High   lipgloss.Style
	Medium lipgloss.Style
	Low    lipgloss.Style
}

// ListItemStyles holds styles for list items.
type ListItemStyles struct {
	Normal      lipgloss.Style
	Selected    lipgloss.Style
	Title       lipgloss.Style
	TitleDim    lipgloss.Style
	Description lipgloss.Style
	Meta        lipgloss.Style
}

// NewStyles creates a new Styles instance from the given theme.
func NewStyles(t theme.Theme) *Styles {
	s := &Styles{}

	// Common styles
	s.Header = lipgloss.NewStyle().
		Bold(true).
		Foreground(t.PrimaryText).
		MarginBottom(1)

	s.Status = lipgloss.NewStyle().
		Foreground(t.SecondaryText)

	s.Error = lipgloss.NewStyle().
		Foreground(t.ErrorText).
		Bold(true)

	s.Help = lipgloss.NewStyle().
		Foreground(t.FaintText)

	s.FaintText = lipgloss.NewStyle().
		Foreground(t.FaintText)

	// Panel styles
	s.Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.FaintBorder).
		Padding(0, 1)

	s.PanelFocused = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.FocusBorder).
		Padding(0, 1)

	s.PanelTitle = lipgloss.NewStyle().
		Bold(true).
		Foreground(t.PrimaryText).
		MarginBottom(1)

	s.PanelTitleDim = lipgloss.NewStyle().
		Foreground(t.SecondaryText).
		MarginBottom(1)

	// Table styles
	s.Table = TableStyles{
		Header: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TableHeaderText).
			BorderBottom(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(t.FaintBorder),

		Cell: lipgloss.NewStyle().
			Foreground(t.PrimaryText).
			PaddingRight(1),

		SelectedCell: lipgloss.NewStyle().
			Foreground(t.PrimaryText).
			Background(t.SelectedBackground).
			PaddingRight(1),

		SelectedRow: lipgloss.NewStyle().
			Background(t.SelectedBackground),
	}

	// Sidebar styles
	s.Sidebar = SidebarStyles{
		Panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.FaintBorder).
			Padding(0, 1),

		Title: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.PrimaryText),

		Pager: lipgloss.NewStyle().
			Foreground(t.FaintText).
			Align(lipgloss.Right),

		Content: lipgloss.NewStyle().
			Foreground(t.PrimaryText),

		Meta: lipgloss.NewStyle().
			Foreground(t.SecondaryText),

		BodyText: lipgloss.NewStyle().
			Foreground(t.SecondaryText),
	}

	// Footer styles
	s.Footer = FooterStyles{
		Bar: lipgloss.NewStyle().
			Foreground(t.SecondaryText),

		Section: lipgloss.NewStyle().
			Foreground(t.SecondaryText),

		Help: lipgloss.NewStyle().
			Foreground(t.FaintText),

		ItemCount: lipgloss.NewStyle().
			Foreground(t.FaintText),
	}

	// Badge styles
	s.Badge = BadgeStyles{
		Open: lipgloss.NewStyle().
			Foreground(t.InverseText).
			Background(t.OpenState).
			Padding(0, 1).
			Bold(true),

		Closed: lipgloss.NewStyle().
			Foreground(t.InverseText).
			Background(t.ClosedState).
			Padding(0, 1).
			Bold(true),

		Merged: lipgloss.NewStyle().
			Foreground(t.InverseText).
			Background(t.MergedState).
			Padding(0, 1).
			Bold(true),

		Label: lipgloss.NewStyle().
			Foreground(t.LabelText).
			Background(t.LabelBackground).
			Padding(0, 1),

		LabelText: lipgloss.NewStyle().
			Foreground(t.LabelText),
	}

	// Similarity styles
	s.Similarity = SimilarityStyles{
		High: lipgloss.NewStyle().
			Foreground(t.SimilarityHigh).
			Bold(true),

		Medium: lipgloss.NewStyle().
			Foreground(t.SimilarityMedium),

		Low: lipgloss.NewStyle().
			Foreground(t.SimilarityLow),
	}

	// List item styles
	s.ListItem = ListItemStyles{
		Normal: lipgloss.NewStyle().
			Foreground(t.PrimaryText),

		Selected: lipgloss.NewStyle().
			Foreground(t.PrimaryText).
			Background(t.SelectedBackground),

		Title: lipgloss.NewStyle().
			Foreground(t.PrimaryText),

		TitleDim: lipgloss.NewStyle().
			Foreground(t.SecondaryText),

		Description: lipgloss.NewStyle().
			Foreground(t.SecondaryText),

		Meta: lipgloss.NewStyle().
			Foreground(t.FaintText),
	}

	return s
}

// SimilarityStyle returns the appropriate style for a similarity score.
func (s *Styles) SimilarityStyle(score float64) lipgloss.Style {
	switch {
	case score >= 0.7:
		return s.Similarity.High
	case score >= 0.4:
		return s.Similarity.Medium
	default:
		return s.Similarity.Low
	}
}

// StateBadge returns the appropriate badge style for an issue state.
func (s *Styles) StateBadge(state string) lipgloss.Style {
	switch state {
	case "OPEN":
		return s.Badge.Open
	case "MERGED":
		return s.Badge.Merged
	default:
		return s.Badge.Closed
	}
}
