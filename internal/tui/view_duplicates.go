package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

func (m *Model) duplicatesView() string {
	var content strings.Builder

	content.WriteString(headerStyle.Render("gh-ddupes - Duplicate Finder"))
	content.WriteString("\n")
	content.WriteString(statusStyle.Render(m.statusBar()))
	content.WriteString("\n")

	if m.selectedIssue == nil {
		content.WriteString(errorStyle.Render("No issue selected"))
		return content.String()
	}

	totalWidth := m.width - 4
	if totalWidth < 60 {
		totalWidth = 60
	}

	var panels string
	if m.sidebarVisible {
		leftWidth := totalWidth * 40 / 100
		rightWidth := totalWidth * 58 / 100
		leftPanel := m.renderSourceIssuePanel(leftWidth)

		var rightPanel string
		if m.expandedDuplicate != nil {
			rightPanel = m.renderExpandedDuplicatePanel(rightWidth)
		} else {
			rightPanel = m.renderDuplicatesPanel(rightWidth)
		}
		panels = lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, "  ", rightPanel)
	} else {
		rightWidth := totalWidth
		if m.expandedDuplicate != nil {
			panels = m.renderExpandedDuplicatePanel(rightWidth)
		} else {
			panels = m.renderDuplicatesPanel(rightWidth)
		}
	}

	content.WriteString(panels)
	content.WriteString("\n")
	if m.expandedDuplicate != nil {
		if m.sidebarVisible {
			content.WriteString(actionHintStyle.Render("  tab:switch  b:hide sidebar  j/k:scroll  d:mark dup  C:comment  x:close  o:open  y:copy  enter/esc:back"))
		} else {
			content.WriteString(actionHintStyle.Render("  b:show sidebar  j/k:scroll  d:mark dup  C:comment  x:close  o:open  y:copy  enter/esc:back"))
		}
	} else {
		if m.sidebarVisible {
			content.WriteString(actionHintStyle.Render("  tab:switch  b:hide sidebar  enter:expand  d:mark dup  C:comment  x:close  o:open  y:copy  esc:back"))
		} else {
			content.WriteString(actionHintStyle.Render("  b:show sidebar  enter:expand  d:mark dup  C:comment  x:close  o:open  y:copy  esc:back"))
		}
	}

	return lipgloss.NewStyle().Margin(0, 1).Render(content.String())
}

func (m *Model) initExpandedViewport() {
	totalWidth := m.width - 4
	if totalWidth < 60 {
		totalWidth = 60
	}
	rightWidth := totalWidth * 58 / 100

	viewportHeight := m.height - 12
	if viewportHeight < 5 {
		viewportHeight = 5
	}

	m.expandedDuplicateContent = m.buildExpandedDuplicateContent(rightWidth - 4)
	m.expandedViewport = viewport.New(rightWidth-4, viewportHeight)
	m.expandedViewport.SetContent(m.expandedDuplicateContent)
}

func (m *Model) initSourceIssueViewport() {
	if m.selectedIssue == nil {
		return
	}

	totalWidth := m.width - 4
	if totalWidth < 60 {
		totalWidth = 60
	}
	leftWidth := totalWidth * 40 / 100

	viewportHeight := m.height - 11
	if viewportHeight < 10 {
		viewportHeight = 10
	}

	m.sourceIssueContent = m.buildSourceIssueContent(leftWidth - 4)
	m.sourceIssueViewport = viewport.New(leftWidth-4, viewportHeight)
	m.sourceIssueViewport.SetContent(m.sourceIssueContent)
}

func (m *Model) buildSourceIssueContent(width int) string {
	if m.selectedIssue == nil {
		return ""
	}

	return m.buildIssueContent(m.selectedIssue, width)
}

func (m *Model) renderSourceIssuePanel(width int) string {
	if m.selectedIssue == nil {
		return ""
	}

	var panel strings.Builder
	focusIndicator := ""
	if m.leftPanelFocused {
		focusIndicator = " ◀"
	}

	scrollInfo := ""
	if m.sourceIssueViewport.TotalLineCount() > m.sourceIssueViewport.VisibleLineCount() {
		scrollPercent := m.sourceIssueViewport.ScrollPercent() * 100
		scrollInfo = metaStyle.Render(fmt.Sprintf(" [%.0f%%]", scrollPercent))
	}

	panel.WriteString(panelTitleStyle.Render(fmt.Sprintf("Source Issue #%d", m.selectedIssue.Number)))
	panel.WriteString(scrollInfo)
	panel.WriteString(focusIndicator)
	panel.WriteString("\n")
	panel.WriteString(m.sourceIssueViewport.View())

	panelHeight := m.height - 8
	if panelHeight < 10 {
		panelHeight = 10
	}

	return panelBorderStyle.Width(width).Height(panelHeight).Render(panel.String())
}

func (m *Model) renderDuplicatesPanel(width int) string {
	var content strings.Builder

	focusIndicator := ""
	if !m.leftPanelFocused {
		focusIndicator = " ◀"
	}
	content.WriteString(panelTitleStyle.Render(fmt.Sprintf("Potential Duplicates (%d)", len(m.duplicates))))
	content.WriteString(focusIndicator)
	content.WriteString("\n")

	if len(m.duplicates) == 0 {
		content.WriteString(metaStyle.Render("No potential duplicates found."))
		return panelBorderStyle.Width(width).Render(content.String())
	}

	panelHeight := m.height - 8
	if panelHeight < 10 {
		panelHeight = 10
	}
	itemHeight := 4
	visibleCount := panelHeight / itemHeight
	if visibleCount < 3 {
		visibleCount = 3
	}
	if visibleCount > len(m.duplicates) {
		visibleCount = len(m.duplicates)
	}

	selectedIdx := m.resultsList.Index()
	startIdx := 0
	endIdx := visibleCount
	if selectedIdx >= endIdx {
		endIdx = selectedIdx + 1
		startIdx = endIdx - visibleCount
	}
	if startIdx < 0 {
		startIdx = 0
		endIdx = visibleCount
	}
	if endIdx > len(m.duplicates) {
		endIdx = len(m.duplicates)
		startIdx = endIdx - visibleCount
		if startIdx < 0 {
			startIdx = 0
		}
	}

	if startIdx > 0 {
		content.WriteString(metaStyle.Render(fmt.Sprintf("  ↑ %d more above", startIdx)))
		content.WriteString("\n")
	}

	for i := startIdx; i < endIdx; i++ {
		dup := m.duplicates[i]
		isSelected := i == selectedIdx
		prefix := "  "
		if isSelected {
			prefix = "▸ "
		}

		var simStyle lipgloss.Style
		if dup.Score > 0.7 {
			simStyle = similarityHighStyle
		} else if dup.Score > 0.4 {
			simStyle = similarityMedStyle
		} else {
			simStyle = similarityLowStyle
		}

		stateIcon := "●"
		if dup.Issue.IsClosed() {
			stateIcon = "✗"
		}

		content.WriteString(fmt.Sprintf("%s%s #%d", prefix, stateIcon, dup.Issue.Number))
		content.WriteString(" ")
		content.WriteString(simStyle.Render(dup.MatchScore))
		content.WriteString("\n")

		titleLine := dup.Issue.Title
		maxTitleLen := width - 8
		if len(titleLine) > maxTitleLen {
			titleLine = titleLine[:maxTitleLen-3] + "..."
		}
		if isSelected {
			content.WriteString(lipgloss.NewStyle().Bold(true).Render("    " + titleLine))
		} else {
			content.WriteString("    " + titleLine)
		}
		content.WriteString("\n")

		if len(dup.Issue.Labels) > 0 && isSelected {
			content.WriteString("    ")
			for j, label := range dup.Issue.Labels {
				if j > 2 {
					content.WriteString(metaStyle.Render(fmt.Sprintf("+%d", len(dup.Issue.Labels)-3)))
					break
				}
				content.WriteString(renderLabel(label))
				content.WriteString(" ")
			}
			content.WriteString("\n")
		}

		if i < endIdx-1 {
			content.WriteString("\n")
		}
	}

	if remaining := len(m.duplicates) - endIdx; remaining > 0 {
		content.WriteString("\n")
		content.WriteString(metaStyle.Render(fmt.Sprintf("  ↓ %d more below", remaining)))
	}

	return panelBorderStyle.Width(width).Height(panelHeight).Render(content.String())
}

func (m *Model) renderExpandedDuplicatePanel(width int) string {
	if m.expandedDuplicate == nil {
		return ""
	}

	panelHeight := m.height - 10
	if panelHeight < 10 {
		panelHeight = 10
	}

	scrollInfo := ""
	if m.expandedViewport.TotalLineCount() > m.expandedViewport.VisibleLineCount() {
		scrollPercent := m.expandedViewport.ScrollPercent() * 100
		scrollInfo = metaStyle.Render(fmt.Sprintf(" [%.0f%%]", scrollPercent))
	}

	var panel strings.Builder
	focusIndicator := ""
	if !m.leftPanelFocused {
		focusIndicator = " ◀"
	}

	var simStyle lipgloss.Style
	if m.expandedDuplicate.Score > 0.7 {
		simStyle = similarityHighStyle
	} else if m.expandedDuplicate.Score > 0.4 {
		simStyle = similarityMedStyle
	} else {
		simStyle = similarityLowStyle
	}

	panel.WriteString(panelTitleStyle.Render(fmt.Sprintf("Duplicate #%d", m.expandedDuplicate.Issue.Number)))
	panel.WriteString("  ")
	panel.WriteString(simStyle.Render(m.expandedDuplicate.MatchScore))
	panel.WriteString(scrollInfo)
	panel.WriteString(focusIndicator)
	panel.WriteString("\n")
	panel.WriteString(m.expandedViewport.View())

	return panelBorderStyle.Width(width).Height(panelHeight).Render(panel.String())
}

func (m *Model) buildExpandedDuplicateContent(width int) string {
	if m.expandedDuplicate == nil {
		return ""
	}

	return m.buildIssueContent(&m.expandedDuplicate.Issue, width-4)
}

func (m *Model) buildIssueContent(issue *GitHubIssue, width int) string {
	var content strings.Builder

	content.WriteString(lipgloss.NewStyle().Bold(true).Render(wrapText(issue.Title, width)))
	content.WriteString("\n\n")

	if issue.IsOpen() {
		content.WriteString(openLabelStyle.Render("● OPEN"))
	} else {
		content.WriteString(closedLabelStyle.Render("✗ CLOSED"))
	}
	content.WriteString("\n\n")

	if len(issue.Labels) > 0 {
		content.WriteString(metaStyle.Render("Labels: "))
		for i, label := range issue.Labels {
			if i > 0 {
				content.WriteString(" ")
			}
			content.WriteString(renderLabel(label))
		}
		content.WriteString("\n\n")
	}

	if issue.Author != "" {
		content.WriteString(metaStyle.Render(fmt.Sprintf("Author: @%s", issue.Author)))
		content.WriteString("\n")
	}
	if !issue.CreatedAt.IsZero() {
		content.WriteString(metaStyle.Render(fmt.Sprintf("Created: %s", issue.CreatedAt.Format("Jan 2, 2006"))))
		content.WriteString("\n")
	}
	if issue.CommentCount > 0 {
		content.WriteString(metaStyle.Render(fmt.Sprintf("Comments: %d", issue.CommentCount)))
		content.WriteString("\n")
	}
	content.WriteString("\n")

	content.WriteString(metaStyle.Render("Description:"))
	content.WriteString("\n")
	if issue.Body != "" {
		content.WriteString(m.renderMarkdown(issue.Body, width))
	} else {
		content.WriteString(metaStyle.Render("(No description)"))
	}

	if issue.Comments != "" {
		content.WriteString("\n\n")
		content.WriteString(metaStyle.Render(fmt.Sprintf("Comments (%d):", issue.CommentCount)))
		content.WriteString("\n")
		content.WriteString(m.renderMarkdown(issue.Comments, width))
	}

	return content.String()
}
