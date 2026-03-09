package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

func (m *Model) renderView() string {
	if m.err != nil {
		return errorStyle.Render(fmt.Sprintf("Error: %v\n", m.err))
	}

	if m.showHelpScreen {
		return m.helpView()
	}

	switch m.currentScreen {
	case loadingScreen:
		return m.loadingView()
	case selectIssueScreen:
		return m.issueListView()
	case showDuplicatesScreen:
		return m.duplicatesView()
	case helpScreen:
		return m.helpView()
	default:
		return ""
	}
}

func (m *Model) statusBar() string {
	var parts []string

	parts = append(parts, fmt.Sprintf("%s/%s", m.owner, m.repo))

	if m.openCount > 0 || m.closedCount > 0 {
		countStr := fmt.Sprintf("%s open · %s closed", formatNumber(m.openCount), formatNumber(m.closedCount))
		if m.filterMode == FilterOpen {
			countStr = fmt.Sprintf("[%s open] · %s closed", formatNumber(m.openCount), formatNumber(m.closedCount))
		} else if m.filterMode == FilterClosed {
			countStr = fmt.Sprintf("%s open · [%s closed]", formatNumber(m.openCount), formatNumber(m.closedCount))
		} else if m.filterMode == FilterAll {
			countStr = fmt.Sprintf("[%s open · %s closed]", formatNumber(m.openCount), formatNumber(m.closedCount))
		}
		parts = append(parts, countStr)
	}

	if m.isIndexing {
		if m.indexTotal > 0 {
			parts = append(parts, fmt.Sprintf("%s Loading: %d/%d", m.spinner.View(), m.indexProgress, m.indexTotal))
		} else {
			parts = append(parts, fmt.Sprintf("%s Loading: %d issues", m.spinner.View(), m.indexProgress))
		}
	}

	if m.hasPendingUpdate && !m.isIndexing && !m.isRefreshing {
		parts = append(parts, toastWarningStyle.Render("New issues available (Esc to refresh)"))
	}

	if m.isRefreshing {
		if m.refreshTotal > 0 {
			parts = append(parts, fmt.Sprintf("%s Refreshing: %d/%d", m.spinner.View(), m.refreshProgress, m.refreshTotal))
		} else {
			parts = append(parts, fmt.Sprintf("%s Refreshing...", m.spinner.View()))
		}
	}

	if m.semanticEnabled && m.semanticProvider != "" {
		if m.isEmbedding {
			if m.semanticTotal > 0 {
				parts = append(parts, fmt.Sprintf("%s Embedding: %d/%d", m.spinner.View(), m.semanticProgress, m.semanticTotal))
			} else {
				parts = append(parts, fmt.Sprintf("%s Embedding...", m.spinner.View()))
			}
		} else {
			semanticStyle := lipgloss.NewStyle().Foreground(th.SuccessText)
			parts = append(parts, semanticStyle.Render(fmt.Sprintf("⚡%s", m.semanticProvider)))
		}
	}

	if m.service != nil && m.service.HasCompleteCache() && !m.isRefreshing && !m.isIndexing {
		age := m.service.LastRefreshAge()
		if age > 0 && age < 365*24*time.Hour {
			parts = append(parts, fmt.Sprintf("Cache: %s ago", humanizeDuration(age)))
		}
	}

	if m.statusMessage != "" && time.Since(m.statusMessageTime) < 5*time.Second {
		styledMsg := m.statusMessage
		switch m.statusMessageType {
		case "success":
			styledMsg = toastSuccessStyle.Render("✓ " + m.statusMessage)
		case "warning":
			styledMsg = toastWarningStyle.Render("⚠ " + m.statusMessage)
		case "error":
			styledMsg = toastErrorStyle.Render("✗ " + m.statusMessage)
		}
		parts = append(parts, styledMsg)
	}

	parts = append(parts, "?:help")
	return strings.Join(parts, " | ")
}

func formatNumber(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return fmt.Sprintf("%d,%03d", n/1000, n%1000)
}

func humanizeDuration(d time.Duration) string {
	if d < time.Minute {
		return "seconds"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d hr", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}
