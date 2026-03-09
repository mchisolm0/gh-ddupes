package tui

import (
	"fmt"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/pkg/browser"
)

func (m *Model) getIssueURL(number int) string {
	return fmt.Sprintf("https://github.com/%s/%s/issues/%d", m.owner, m.repo, number)
}

func (m *Model) openInBrowser() tea.Cmd {
	return func() tea.Msg {
		var number int
		if m.currentScreen == selectIssueScreen {
			if item, ok := m.issueList.SelectedItem().(IssueItem); ok {
				number = item.issue.Number
			}
		} else if m.currentScreen == showDuplicatesScreen {
			if item, ok := m.resultsList.SelectedItem().(DuplicateItem); ok {
				number = item.result.Issue.Number
			}
		}

		if number == 0 {
			return nil
		}

		url := m.getIssueURL(number)
		if err := browser.OpenURL(url); err != nil {
			return statusMessageMsg{Message: fmt.Sprintf("Failed to open browser: %v", err)}
		}
		return statusMessageMsg{Message: fmt.Sprintf("Opened #%d in browser", number)}
	}
}

func (m *Model) copyIssueURL() tea.Cmd {
	return func() tea.Msg {
		var number int
		if m.currentScreen == selectIssueScreen {
			if item, ok := m.issueList.SelectedItem().(IssueItem); ok {
				number = item.issue.Number
			}
		} else if m.currentScreen == showDuplicatesScreen {
			if item, ok := m.resultsList.SelectedItem().(DuplicateItem); ok {
				number = item.result.Issue.Number
			}
		}

		if number == 0 {
			return nil
		}

		url := m.getIssueURL(number)
		if err := clipboard.WriteAll(url); err != nil {
			return statusMessageMsg{Message: fmt.Sprintf("Failed to copy URL: %v", err)}
		}
		return statusMessageMsg{Message: fmt.Sprintf("Copied URL for #%d", number)}
	}
}

func (m *Model) getSelectedDuplicate() int {
	if m.currentScreen != showDuplicatesScreen || len(m.duplicates) == 0 {
		return 0
	}
	idx := m.resultsList.Index()
	if idx >= 0 && idx < len(m.duplicates) {
		return m.duplicates[idx].Issue.Number
	}
	return 0
}

func (m *Model) markAsDuplicate() tea.Cmd {
	dupNumber := m.getSelectedDuplicate()
	if dupNumber == 0 {
		m.setWarningMessage("No duplicate selected")
		return nil
	}

	return func() tea.Msg {
		m.watchEvents(m.service.MarkDuplicate(dupNumber))
		return nil
	}
}

func (m *Model) addDuplicateComment() tea.Cmd {
	dupNumber := m.getSelectedDuplicate()
	if dupNumber == 0 {
		m.setWarningMessage("No duplicate selected")
		return nil
	}
	if m.selectedIssue == nil {
		m.setWarningMessage("No source issue")
		return nil
	}

	return func() tea.Msg {
		m.watchEvents(m.service.AddDuplicateComment(dupNumber, m.selectedIssue.Number))
		return nil
	}
}

func (m *Model) closeSelectedIssue() tea.Cmd {
	dupNumber := m.getSelectedDuplicate()
	if dupNumber == 0 {
		m.setWarningMessage("No duplicate selected")
		return nil
	}

	return func() tea.Msg {
		m.watchEvents(m.service.CloseIssue(dupNumber))
		return nil
	}
}

func (m *Model) startStartup() tea.Cmd {
	return func() tea.Msg {
		m.watchEvents(m.service.Startup())
		return nil
	}
}

func (m *Model) startRefresh(fullRefresh bool) tea.Cmd {
	return func() tea.Msg {
		m.watchEvents(m.service.Refresh(fullRefresh))
		return nil
	}
}

func (m *Model) clearCache() tea.Cmd {
	m.setWarningMessage("Cache clear requires restarting the app")
	return nil
}

func (m *Model) findDuplicates(issue GitHubIssue) tea.Cmd {
	return func() tea.Msg {
		m.watchEvents(m.service.FindDuplicates(issue, 20))
		return nil
	}
}
