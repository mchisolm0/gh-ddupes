package tui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mchisolm0/gh-ddupes/internal/app"
)

func (m *Model) updateModel(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		return m, tea.Quit
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		model, cmd := m.handleKeyMsg(msg)
		if model != nil {
			return model, cmd
		}
		return m.handleScreenKeyMsg(msg)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case statusMessageMsg:
		m.setStatusMessage(msg.Message)
		return m, nil

	case progressTickMsg:
		for {
			select {
			case next := <-m.appEvents:
				m.handleBackgroundMsg(next)
			default:
				return m, m.progressTick()
			}
		}

	case appEventMsg:
		m.handleAppEvent(msg.event)
		return m, nil

	case tea.WindowSizeMsg:
		m.resize(msg)
		return m, nil
	}

	return m.handleScreenUpdate(msg)
}

func (m *Model) handleScreenKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.currentScreen {
	case selectIssueScreen:
		var cmd tea.Cmd
		m.issueList, cmd = m.issueList.Update(msg)
		return m, cmd
	case showDuplicatesScreen:
		if m.leftPanelFocused {
			var cmd tea.Cmd
			m.sourceIssueViewport, cmd = m.sourceIssueViewport.Update(msg)
			return m, cmd
		}
		if m.expandedDuplicate != nil {
			var cmd tea.Cmd
			m.expandedViewport, cmd = m.expandedViewport.Update(msg)
			return m, cmd
		}
		var cmd tea.Cmd
		m.resultsList, cmd = m.resultsList.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m *Model) handleScreenUpdate(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.currentScreen {
	case selectIssueScreen:
		var cmd tea.Cmd
		m.issueList, cmd = m.issueList.Update(msg)
		return m, cmd
	case showDuplicatesScreen:
		var cmd tea.Cmd
		m.resultsList, cmd = m.resultsList.Update(msg)
		return m, cmd
	default:
		return m, nil
	}
}

func (m *Model) handleBackgroundMsg(msg tea.Msg) {
	switch next := msg.(type) {
	case appEventMsg:
		m.handleAppEvent(next.event)
	}
}

func (m *Model) handleAppEvent(event app.Event) {
	switch evt := event.(type) {
	case app.IssuesLoaded:
		m.allIssues = evt.Issues
		m.loadIssuesFromCache()
		m.hasData = len(evt.Issues) > 0
		if m.currentScreen == loadingScreen && m.hasData {
			m.currentScreen = selectIssueScreen
		}
		if m.currentScreen != showDuplicatesScreen {
			m.refreshIssueListForced()
		} else {
			m.hasPendingUpdate = true
		}

	case app.IndexProgress:
		m.indexProgress = evt.Indexed
		m.indexTotal = evt.Total
		m.isIndexing = !evt.Done
		if evt.Done {
			m.isIndexing = false
			m.setSuccessMessage(fmt.Sprintf("Indexing complete: %d issues", evt.Indexed))
		}

	case app.RefreshProgress:
		m.refreshProgress = evt.Progress
		m.refreshTotal = evt.Total
		m.refreshNew = evt.NewIssues
		m.refreshUpdated = evt.UpdatedIssues
		m.isRefreshing = !evt.Done
		if evt.Done {
			m.isRefreshing = false
			m.setSuccessMessage(fmt.Sprintf("Refresh complete: %d new, %d updated", evt.NewIssues, evt.UpdatedIssues))
		}

	case app.SemanticProgress:
		m.semanticProgress = evt.Current
		m.semanticTotal = evt.Total
		m.semanticProvider = evt.Provider
		m.isEmbedding = !evt.Done
		if evt.Done {
			m.isEmbedding = false
			m.setSuccessMessage(fmt.Sprintf("Semantic search ready (%s)", evt.Provider))
		}

	case app.DuplicatesFound:
		m.duplicates = evt.Duplicates
		m.resultsList = m.createResultsList(evt.Duplicates)
		m.currentScreen = showDuplicatesScreen
		m.leftPanelFocused = false
		m.sidebarVisible = true
		m.initSourceIssueViewport()

	case app.ActionCompleted:
		m.setSuccessMessage(evt.Message)

	case app.WarningRaised:
		m.setWarningMessage(evt.Message)

	case app.Failed:
		if evt.Operation == "find duplicates" {
			m.currentScreen = selectIssueScreen
			m.setErrorMessage(fmt.Sprintf("Search failed: %v", evt.Err))
			return
		}
		m.setErrorMessage(fmt.Sprintf("%s: %v", evt.Operation, evt.Err))
	}
}

func (m *Model) resize(msg tea.WindowSizeMsg) {
	m.width = msg.Width
	m.height = msg.Height

	if m.issueListInitialized {
		m.issueList.SetSize(msg.Width, msg.Height-5)
	}
	if m.currentScreen == showDuplicatesScreen {
		m.resultsList.SetSize(msg.Width/2, msg.Height-8)
		m.initSourceIssueViewport()
		if m.expandedDuplicate != nil {
			m.initExpandedViewport()
		}
	}
}
