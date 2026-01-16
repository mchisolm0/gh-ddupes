// Package sidebar provides a toggleable sidebar component for displaying content.
package sidebar

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mchisolm0/gh-ddupes/internal/tui/context"
)

// Model represents the sidebar state.
type Model struct {
	ctx      *context.ProgramContext
	viewport viewport.Model

	// Content
	title   string
	content string

	// State
	isOpen  bool
	focused bool

	// Dimensions
	width  int
	height int
}

// New creates a new sidebar model.
func New(width, height int) Model {
	vp := viewport.New(width-4, height-3) // Account for border and title
	return Model{
		viewport: vp,
		width:    width,
		height:   height,
		isOpen:   true,
	}
}

// SetContext sets the program context for styling.
func (m *Model) SetContext(ctx *context.ProgramContext) {
	m.ctx = ctx
}

// SetSize updates the sidebar dimensions.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
	// Viewport is smaller due to border (2) + padding (2) + title line (1) + pager line (1)
	m.viewport.Width = width - 4
	m.viewport.Height = height - 4
	// Re-set content to adjust wrapping
	if m.content != "" {
		m.viewport.SetContent(m.content)
	}
}

// SetTitle sets the sidebar title.
func (m *Model) SetTitle(title string) {
	m.title = title
}

// SetContent sets the sidebar content.
func (m *Model) SetContent(content string) {
	m.content = content
	m.viewport.SetContent(content)
	m.viewport.GotoTop()
}

// SetFocused sets whether the sidebar is focused.
func (m *Model) SetFocused(focused bool) {
	m.focused = focused
}

// IsFocused returns whether the sidebar is focused.
func (m *Model) IsFocused() bool {
	return m.focused
}

// Toggle toggles the sidebar open/closed state.
func (m *Model) Toggle() {
	m.isOpen = !m.isOpen
}

// IsOpen returns whether the sidebar is open.
func (m *Model) IsOpen() bool {
	return m.isOpen
}

// SetOpen sets the sidebar open state.
func (m *Model) SetOpen(open bool) {
	m.isOpen = open
}

// ScrollToTop scrolls the viewport to the top.
func (m *Model) ScrollToTop() {
	m.viewport.GotoTop()
}

// Update handles messages for the sidebar.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.isOpen || !m.focused {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.viewport.LineDown(1)
		case "k", "up":
			m.viewport.LineUp(1)
		case "ctrl+d":
			m.viewport.ViewDown()
		case "ctrl+u":
			m.viewport.ViewUp()
		case "g":
			m.viewport.GotoTop()
		case "G":
			m.viewport.GotoBottom()
		}
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

// View renders the sidebar.
func (m Model) View() string {
	if !m.isOpen || m.ctx == nil {
		return ""
	}

	styles := m.ctx.Styles

	// Build title with focus indicator
	titleStr := m.title
	if m.focused {
		titleStr = "▶ " + titleStr
	}
	title := styles.Sidebar.Title.Render(titleStr)

	// Build pager showing scroll position
	pagerStr := fmt.Sprintf("%d%%", int(m.viewport.ScrollPercent()*100))
	pager := styles.Sidebar.Pager.Width(m.width - 4).Render(pagerStr)

	// Build content
	content := lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		m.viewport.View(),
		pager,
	)

	// Apply panel style based on focus
	var panelStyle lipgloss.Style
	if m.focused {
		panelStyle = styles.PanelFocused.Width(m.width - 2).Height(m.height - 2)
	} else {
		panelStyle = styles.Panel.Width(m.width - 2).Height(m.height - 2)
	}

	return panelStyle.Render(content)
}

// ContentWidth returns the width available for content inside the sidebar.
func (m *Model) ContentWidth() int {
	return m.width - 4 // Border (2) + padding (2)
}

// BuildIssueContent builds formatted content for displaying an issue.
// This is a helper to ensure consistent issue rendering.
func BuildIssueContent(
	ctx *context.ProgramContext,
	number int,
	title string,
	state string,
	labels []string,
	author string,
	createdAt string,
	commentCount int,
	body string,
	comments []string,
	width int,
) string {
	if ctx == nil {
		return ""
	}

	styles := ctx.Styles
	var content strings.Builder

	// Issue number and title
	titleLine := fmt.Sprintf("#%d %s", number, title)
	content.WriteString(styles.Sidebar.Title.Render(wrapText(titleLine, width)))
	content.WriteString("\n\n")

	// State badge
	var stateBadge string
	if state == "OPEN" {
		stateBadge = styles.Badge.Open.Render("OPEN")
	} else {
		stateBadge = styles.Badge.Closed.Render("CLOSED")
	}
	content.WriteString(stateBadge)
	content.WriteString("\n\n")

	// Labels
	if len(labels) > 0 {
		var labelParts []string
		for _, label := range labels {
			labelParts = append(labelParts, styles.Badge.Label.Render(label))
		}
		content.WriteString(strings.Join(labelParts, " "))
		content.WriteString("\n\n")
	}

	// Metadata
	meta := fmt.Sprintf("By %s on %s", author, createdAt)
	if commentCount > 0 {
		meta += fmt.Sprintf(" • %d comments", commentCount)
	}
	content.WriteString(styles.Sidebar.Meta.Render(meta))
	content.WriteString("\n\n")

	// Body
	if body != "" {
		content.WriteString(styles.Sidebar.BodyText.Render(wrapText(body, width)))
	} else {
		content.WriteString(styles.Sidebar.Meta.Render("(No description)"))
	}

	// Comments
	if len(comments) > 0 {
		content.WriteString("\n\n")
		content.WriteString(styles.Sidebar.Title.Render("Comments"))
		content.WriteString("\n")
		for i, comment := range comments {
			content.WriteString("\n")
			content.WriteString(styles.Sidebar.BodyText.Render(wrapText(comment, width)))
			if i < len(comments)-1 {
				content.WriteString("\n")
				content.WriteString(styles.Sidebar.Meta.Render(strings.Repeat("─", width/2)))
			}
		}
	}

	return content.String()
}

// wrapText wraps text to the given width.
func wrapText(text string, width int) string {
	if width <= 0 {
		return text
	}

	var result strings.Builder
	var lineLen int

	words := strings.Fields(text)
	for i, word := range words {
		wordLen := len(word)

		if lineLen+wordLen+1 > width && lineLen > 0 {
			result.WriteString("\n")
			lineLen = 0
		}

		if lineLen > 0 {
			result.WriteString(" ")
			lineLen++
		}

		result.WriteString(word)
		lineLen += wordLen

		_ = i // silence unused variable warning
	}

	return result.String()
}
