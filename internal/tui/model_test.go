package tui

import (
	"testing"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mchisolm0/gh-ddupes/internal/app"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

func TestRefreshIssueListPreservesSelection(t *testing.T) {
	m := &Model{
		issueBrowserState: issueBrowserState{
			filterMode: FilterOpen,
			allIssues: []GitHubIssue{
				{Number: 1, Title: "First", State: "OPEN"},
				{Number: 2, Title: "Second", State: "OPEN"},
			},
		},
		progressState: progressState{spinner: spinner.New()},
		windowState:   windowState{width: defaultWidth, height: defaultHeight, currentScreen: selectIssueScreen},
		integrationState: integrationState{
			help:      help.New(),
			appEvents: make(chan tea.Msg, 4),
		},
	}

	m.issueList = m.createIssueList(m.allIssues)
	m.issueListInitialized = true
	m.issueList.Select(1)

	m.allIssues = []GitHubIssue{
		{Number: 1, Title: "First", State: "OPEN"},
		{Number: 2, Title: "Second updated", State: "OPEN"},
		{Number: 3, Title: "Third", State: "OPEN"},
	}
	m.refreshIssueListForced()

	item, ok := m.issueList.SelectedItem().(IssueItem)
	if !ok {
		t.Fatal("expected selected issue item")
	}
	if item.issue.Number != 2 {
		t.Fatalf("expected selection to stay on issue #2, got #%d", item.issue.Number)
	}
}

func TestHandleAppEventDefersIssueUpdateOnDuplicatesScreen(t *testing.T) {
	m := &Model{
		issueBrowserState: issueBrowserState{
			filterMode: FilterOpen,
			allIssues:  []GitHubIssue{{Number: 1, Title: "First", State: "OPEN"}},
		},
		progressState: progressState{spinner: spinner.New()},
		windowState:   windowState{width: defaultWidth, height: defaultHeight, currentScreen: showDuplicatesScreen},
		integrationState: integrationState{
			service:   &app.Service{},
			help:      help.New(),
			appEvents: make(chan tea.Msg, 4),
		},
	}
	m.issueList = list.New(nil, list.NewDefaultDelegate(), defaultWidth, defaultHeight-5)
	m.issueListInitialized = true

	m.handleAppEvent(app.IssuesLoaded{
		Issues: []domain.Issue{
			{Number: 1, Title: "First", State: "OPEN"},
			{Number: 2, Title: "Second", State: "OPEN"},
		},
		OpenCount: 2,
	})

	if !m.hasPendingUpdate {
		t.Fatal("expected duplicates screen to defer list update")
	}
}
