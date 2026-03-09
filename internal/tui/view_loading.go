package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m *Model) loadingView() string {
	var content strings.Builder

	content.WriteString(headerStyle.Render("gh-ddupes"))
	content.WriteString("\n\n")

	if m.isIndexing {
		if m.indexTotal > 0 {
			percent := float64(m.indexProgress) / float64(m.indexTotal) * 100
			content.WriteString(fmt.Sprintf("%s Indexing: %d/%d issues (%.1f%%)\n", m.spinner.View(), m.indexProgress, m.indexTotal, percent))
		} else {
			content.WriteString(fmt.Sprintf("%s Indexing: %d issues...\n", m.spinner.View(), m.indexProgress))
		}
	} else if m.isRefreshing {
		content.WriteString(fmt.Sprintf("%s Refreshing open issues...", m.spinner.View()))
	} else {
		content.WriteString(fmt.Sprintf("%s Loading...", m.spinner.View()))
	}

	content.WriteString("\n")
	content.WriteString(statusStyle.Render(m.statusBar()))

	return lipgloss.NewStyle().Margin(1, 2).Render(content.String())
}
