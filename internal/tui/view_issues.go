package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m *Model) issueListView() string {
	var content strings.Builder

	content.WriteString(headerStyle.Render(fmt.Sprintf("gh-ddupes • %s/%s", m.owner, m.repo)))
	content.WriteString("\n")
	content.WriteString(statusStyle.Render(m.statusBar()))
	content.WriteString("\n")

	if m.isEnteringIssueNumber {
		inputStyle := lipgloss.NewStyle().Foreground(th.FocusBorder).Bold(true)
		content.WriteString(inputStyle.Render(fmt.Sprintf("Go to issue: #%s_", m.issueNumberInput)))
		content.WriteString("\n")
	}

	if len(m.issueList.Items()) > 0 {
		content.WriteString(m.issueList.View())
	} else if m.isIndexing || m.isRefreshing {
		if m.indexTotal > 0 {
			content.WriteString(fmt.Sprintf("\n%s Loading: %d/%d issues...\n", m.spinner.View(), m.indexProgress, m.indexTotal))
		} else {
			content.WriteString(fmt.Sprintf("\n%s Loading issues...\n", m.spinner.View()))
		}
	} else {
		content.WriteString(errorStyle.Render(fmt.Sprintf("No %s issues found for %s/%s", m.filterMode.String(), m.owner, m.repo)))
	}

	return lipgloss.NewStyle().Margin(0, 2).Render(content.String())
}
