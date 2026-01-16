// Package footer provides a footer component for displaying status information.
package footer

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mchisolm0/gh-ddupes/internal/tui/context"
)

// Model represents the footer state.
type Model struct {
	ctx *context.ProgramContext

	// Content sections
	left   string // Filter mode, item position
	center string // Status messages, progress
	right  string // Help indicator

	// Dimensions
	width int
}

// New creates a new footer model.
func New() Model {
	return Model{
		right: "? help",
	}
}

// SetContext sets the program context for styling.
func (m *Model) SetContext(ctx *context.ProgramContext) {
	m.ctx = ctx
}

// SetWidth sets the footer width.
func (m *Model) SetWidth(width int) {
	m.width = width
}

// SetLeft sets the left section content.
func (m *Model) SetLeft(text string) {
	m.left = text
}

// SetCenter sets the center section content.
func (m *Model) SetCenter(text string) {
	m.center = text
}

// SetRight sets the right section content.
func (m *Model) SetRight(text string) {
	m.right = text
}

// SetItemPosition sets the left section to show item position (e.g., "5/100").
func (m *Model) SetItemPosition(current, total int) {
	if total == 0 {
		m.left = "No items"
	} else {
		m.left = fmt.Sprintf("%d/%d", current, total)
	}
}

// SetProgress sets the center section to show progress.
func (m *Model) SetProgress(current, total int, label string) {
	if total > 0 {
		percent := current * 100 / total
		m.center = fmt.Sprintf("%s %d%% (%d/%d)", label, percent, current, total)
	} else {
		m.center = label
	}
}

// SetStatus sets the center section to show a status message.
func (m *Model) SetStatus(text string) {
	m.center = text
}

// ClearStatus clears the center section.
func (m *Model) ClearStatus() {
	m.center = ""
}

// Update handles messages (footer is mostly static, but could handle animations).
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	return m, nil
}

// View renders the footer.
func (m Model) View() string {
	if m.ctx == nil {
		return ""
	}

	styles := m.ctx.Styles

	// Calculate available width for spacing
	leftWidth := lipgloss.Width(m.left)
	centerWidth := lipgloss.Width(m.center)
	rightWidth := lipgloss.Width(m.right)

	// We need at least some padding between sections
	minPadding := 2
	totalContentWidth := leftWidth + centerWidth + rightWidth + (minPadding * 2)

	var result string

	if m.width < totalContentWidth {
		// Not enough space - truncate or simplify
		if m.width > rightWidth+leftWidth+minPadding {
			// Show left and right, skip center
			spacing := m.width - leftWidth - rightWidth
			result = styles.Footer.Section.Render(m.left) +
				strings.Repeat(" ", spacing) +
				styles.Footer.Help.Render(m.right)
		} else {
			// Just show what fits
			result = styles.Footer.Help.Render(m.right)
		}
	} else {
		// Normal layout with auto-spacing
		leftPart := styles.Footer.Section.Render(m.left)
		centerPart := styles.Footer.Section.Render(m.center)
		rightPart := styles.Footer.Help.Render(m.right)

		// Calculate spacing to distribute
		remainingSpace := m.width - leftWidth - centerWidth - rightWidth
		leftSpacing := remainingSpace / 2
		rightSpacing := remainingSpace - leftSpacing

		result = leftPart +
			strings.Repeat(" ", leftSpacing) +
			centerPart +
			strings.Repeat(" ", rightSpacing) +
			rightPart
	}

	return styles.Footer.Bar.Width(m.width).Render(result)
}
