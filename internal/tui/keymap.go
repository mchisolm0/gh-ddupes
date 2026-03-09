package tui

import (
	"fmt"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	isFiltering := m.currentScreen == selectIssueScreen &&
		m.issueListInitialized &&
		m.issueList.FilterState() == list.Filtering

	if isFiltering {
		switch key {
		case "ctrl+c":
			return m, tea.Quit
		case "esc", "enter":
			return nil, nil
		default:
			return nil, nil
		}
	}

	if m.isEnteringIssueNumber {
		return m.handleIssueNumberInputKey(key)
	}

	if key == "?" {
		if m.currentScreen == helpScreen {
			m.currentScreen = selectIssueScreen
			m.showHelpScreen = false
		} else {
			m.showHelpScreen = true
			m.currentScreen = helpScreen
		}
		return m, nil
	}

	if m.currentScreen == helpScreen {
		m.currentScreen = selectIssueScreen
		m.showHelpScreen = false
		return m, nil
	}

	if key == "g" {
		if m.lastKey == "g" && time.Since(m.lastKeyTime) < 500*time.Millisecond {
			m.lastKey = ""
			if m.currentScreen == selectIssueScreen {
				m.issueList.Select(0)
				if m.hasPendingUpdate {
					m.loadIssuesFromCache()
					m.refreshIssueListForced()
				}
			} else if m.currentScreen == showDuplicatesScreen {
				m.resultsList.Select(0)
			}
			return m, nil
		}
		m.lastKey = "g"
		m.lastKeyTime = time.Now()
		return m, nil
	}

	m.lastKey = ""

	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "#":
		if m.currentScreen == selectIssueScreen {
			m.isEnteringIssueNumber = true
			m.issueNumberInput = ""
		}
		return m, nil
	case "tab":
		if m.currentScreen == showDuplicatesScreen {
			m.leftPanelFocused = !m.leftPanelFocused
			if m.leftPanelFocused {
				m.setStatusMessage("Focus: Source Issue (left panel)")
			} else {
				m.setStatusMessage("Focus: Duplicates (right panel)")
			}
			return m, nil
		}
		if m.currentScreen == selectIssueScreen {
			m.filterMode = m.filterMode.Next()
			m.refreshIssueListForced()
			m.setStatusMessage(fmt.Sprintf("Filter: %s", m.filterMode.String()))
		}
		return m, nil
	case "b":
		if m.currentScreen == showDuplicatesScreen {
			m.sidebarVisible = !m.sidebarVisible
			if m.sidebarVisible {
				m.setStatusMessage("Sidebar visible")
			} else {
				m.setStatusMessage("Sidebar hidden")
				m.leftPanelFocused = false
			}
		}
		return m, nil
	case "G":
		if m.currentScreen == selectIssueScreen {
			m.issueList.Select(len(m.issueList.Items()) - 1)
		} else if m.currentScreen == showDuplicatesScreen {
			m.resultsList.Select(len(m.resultsList.Items()) - 1)
		}
		return m, nil
	case "ctrl+g":
		if m.currentScreen == selectIssueScreen {
			if m.issueList.Index() == 0 {
				m.issueList.Select(len(m.issueList.Items()) - 1)
			} else {
				m.issueList.Select(0)
			}
		} else if m.currentScreen == showDuplicatesScreen {
			if m.resultsList.Index() == 0 {
				m.resultsList.Select(len(m.resultsList.Items()) - 1)
			} else {
				m.resultsList.Select(0)
			}
		}
		return m, nil
	case "ctrl+d":
		if m.currentScreen == selectIssueScreen {
			newIdx := m.issueList.Index() + 10
			if newIdx >= len(m.issueList.Items()) {
				newIdx = len(m.issueList.Items()) - 1
			}
			m.issueList.Select(newIdx)
		} else if m.currentScreen == showDuplicatesScreen {
			newIdx := m.resultsList.Index() + 10
			if newIdx >= len(m.resultsList.Items()) {
				newIdx = len(m.resultsList.Items()) - 1
			}
			m.resultsList.Select(newIdx)
		}
		return m, nil
	case "ctrl+u":
		if m.currentScreen == selectIssueScreen {
			newIdx := m.issueList.Index() - 10
			if newIdx < 0 {
				newIdx = 0
			}
			m.issueList.Select(newIdx)
		} else if m.currentScreen == showDuplicatesScreen {
			newIdx := m.resultsList.Index() - 10
			if newIdx < 0 {
				newIdx = 0
			}
			m.resultsList.Select(newIdx)
		}
		return m, nil
	case "o":
		if m.currentScreen == selectIssueScreen || m.currentScreen == showDuplicatesScreen {
			return m, m.openInBrowser()
		}
		return m, nil
	case "y":
		if m.currentScreen == selectIssueScreen || m.currentScreen == showDuplicatesScreen {
			return m, m.copyIssueURL()
		}
		return m, nil
	case "r":
		if !m.isRefreshing && !m.isIndexing {
			m.isRefreshing = true
			m.setStatusMessage("Refreshing open issues...")
			return m, m.startRefresh(false)
		}
		return m, nil
	case "R":
		if !m.isRefreshing && !m.isIndexing {
			m.isRefreshing = true
			m.setStatusMessage("Full refresh in progress...")
			return m, m.startRefresh(true)
		}
		return m, nil
	case "c":
		m.setStatusMessage("Clearing cache...")
		return m, m.clearCache()
	case "d":
		if m.currentScreen == showDuplicatesScreen {
			return m, m.markAsDuplicate()
		}
		return m, nil
	case "C":
		if m.currentScreen == showDuplicatesScreen {
			return m, m.addDuplicateComment()
		}
		return m, nil
	case "x":
		if m.currentScreen == showDuplicatesScreen {
			return m, m.closeSelectedIssue()
		}
		return m, nil
	case "esc":
		if m.currentScreen == showDuplicatesScreen {
			if m.expandedDuplicate != nil {
				m.expandedDuplicate = nil
				return m, nil
			}
			m.currentScreen = selectIssueScreen
			m.selectedIssue = nil
			m.expandedDuplicate = nil
			if m.hasPendingUpdate {
				m.loadIssuesFromCache()
				m.refreshIssueListForced()
			}
			return m, nil
		}
		if m.currentScreen == selectIssueScreen && m.hasPendingUpdate && m.issueList.FilterState() == list.Unfiltered {
			m.loadIssuesFromCache()
			m.refreshIssueListForced()
			return m, nil
		}
		return nil, nil
	case "enter":
		if m.currentScreen == selectIssueScreen {
			if item, ok := m.issueList.SelectedItem().(IssueItem); ok {
				m.selectedIssue = &item.issue
				m.currentScreen = loadingScreen
				return m, tea.Batch(m.spinner.Tick, m.findDuplicates(item.issue))
			}
		} else if m.currentScreen == showDuplicatesScreen {
			if m.expandedDuplicate != nil {
				m.expandedDuplicate = nil
				m.expandedDuplicateContent = ""
			} else if len(m.duplicates) > 0 {
				idx := m.resultsList.Index()
				if idx >= 0 && idx < len(m.duplicates) {
					m.expandedDuplicate = &m.duplicates[idx]
					m.initExpandedViewport()
				}
			}
			return m, nil
		}
		return m, nil
	}

	return nil, nil
}

func (m *Model) handleIssueNumberInputKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.isEnteringIssueNumber = false
		m.issueNumberInput = ""
		m.refreshIssueListForced()
		return m, nil
	case "enter":
		m.isEnteringIssueNumber = false
		m.issueNumberInput = ""

		if item, ok := m.issueList.SelectedItem().(IssueItem); ok {
			m.selectedIssue = &item.issue
			m.refreshIssueListForced()
			m.currentScreen = loadingScreen
			return m, tea.Batch(m.spinner.Tick, m.findDuplicates(item.issue))
		}

		m.refreshIssueListForced()
		m.setWarningMessage("No matching issue found")
		return m, nil
	case "backspace":
		if len(m.issueNumberInput) > 0 {
			m.issueNumberInput = m.issueNumberInput[:len(m.issueNumberInput)-1]
			m.filterIssuesByNumber(m.issueNumberInput)
		} else {
			m.refreshIssueListForced()
		}
		return m, nil
	case "ctrl+v":
		if pasted, err := clipboard.ReadAll(); err == nil && pasted != "" {
			if digits := extractDigits(pasted); digits != "" {
				m.issueNumberInput += digits
				m.filterIssuesByNumber(m.issueNumberInput)
			}
		}
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	default:
		if len(key) > 1 {
			if digits := extractDigits(key); digits != "" {
				m.issueNumberInput += digits
				m.filterIssuesByNumber(m.issueNumberInput)
			}
		} else if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
			m.issueNumberInput += key
			m.filterIssuesByNumber(m.issueNumberInput)
		}
		return m, nil
	}
}
