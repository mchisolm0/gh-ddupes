package tui

import (
	"log"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/mchisolm0/gh-ddupes/internal/app"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

type GitHubIssue = domain.Issue
type DuplicateResult = domain.DuplicateMatch
type Label = domain.Label

type screen int

const (
	loadingScreen screen = iota
	selectIssueScreen
	showDuplicatesScreen
	helpScreen
)

type FilterMode int

const (
	FilterAll FilterMode = iota
	FilterOpen
	FilterClosed
)

func (f FilterMode) String() string {
	switch f {
	case FilterAll:
		return "all"
	case FilterOpen:
		return "open"
	case FilterClosed:
		return "closed"
	default:
		return "all"
	}
}

func (f FilterMode) Next() FilterMode {
	switch f {
	case FilterAll:
		return FilterOpen
	case FilterOpen:
		return FilterClosed
	case FilterClosed:
		return FilterAll
	default:
		return FilterAll
	}
}

type issueBrowserState struct {
	filterMode  FilterMode
	openCount   int
	closedCount int
	allIssues   []GitHubIssue

	issueList             list.Model
	issueListInitialized  bool
	hasData               bool
	hasPendingUpdate      bool
	isEnteringIssueNumber bool
	issueNumberInput      string
	lastKey               string
	lastKeyTime           time.Time
}

type duplicatesState struct {
	selectedIssue *GitHubIssue
	duplicates    []DuplicateResult
	resultsList   list.Model

	expandedDuplicate        *DuplicateResult
	expandedDuplicateContent string
	expandedViewport         viewport.Model

	sourceIssueContent  string
	sourceIssueViewport viewport.Model
	leftPanelFocused    bool
	sidebarVisible      bool
}

type progressState struct {
	spinner         spinner.Model
	indexProgress   int
	indexTotal      int
	refreshProgress int
	refreshTotal    int
	refreshNew      int
	refreshUpdated  int
	isIndexing      bool
	isRefreshing    bool

	semanticEnabled  bool
	semanticProvider string
	semanticProgress int
	semanticTotal    int
	isEmbedding      bool
}

type statusState struct {
	statusMessage     string
	statusMessageTime time.Time
	statusMessageType string
	err               error
}

type windowState struct {
	width          int
	height         int
	currentScreen  screen
	showHelpScreen bool
}

type integrationState struct {
	service *app.Service
	owner   string
	repo    string

	help help.Model

	appEvents chan tea.Msg
	options   app.Options

	mdRenderer      *glamour.TermRenderer
	mdRendererWidth int
}

func (m *Model) loadIssuesFromCache() {
	m.openCount = 0
	m.closedCount = 0
	for _, issue := range m.allIssues {
		if issue.IsOpen() {
			m.openCount++
		} else {
			m.closedCount++
		}
	}
}

func (m *Model) filterIssues() []GitHubIssue {
	if len(m.allIssues) == 0 {
		return nil
	}

	switch m.filterMode {
	case FilterOpen:
		var result []GitHubIssue
		for _, issue := range m.allIssues {
			if issue.IsOpen() {
				result = append(result, issue)
			}
		}
		return result
	case FilterClosed:
		var result []GitHubIssue
		for _, issue := range m.allIssues {
			if issue.IsClosed() {
				result = append(result, issue)
			}
		}
		return result
	default:
		return m.allIssues
	}
}

func (m *Model) refreshIssueList() {
	m.refreshIssueListWithDefer(true)
}

func (m *Model) refreshIssueListForced() {
	m.refreshIssueListWithDefer(false)
}

func (m *Model) refreshIssueListWithDefer(checkDefer bool) {
	issues := m.filterIssues()
	if len(issues) == 0 {
		return
	}

	if checkDefer && m.issueListInitialized && m.shouldDeferListUpdate() {
		m.hasPendingUpdate = true
		log.Printf("Deferring list update: filter state=%v index=%d", m.issueList.FilterState(), m.issueList.Index())
		return
	}

	if !m.issueListInitialized {
		m.issueList = m.createIssueList(issues)
		m.issueListInitialized = true
	} else {
		var selectedNumber int
		if item, ok := m.issueList.SelectedItem().(IssueItem); ok {
			selectedNumber = item.issue.Number
		}
		prevIndex := m.issueList.Index()

		items := make([]list.Item, len(issues))
		for i, issue := range issues {
			items[i] = IssueItem{issue: issue}
		}
		m.issueList.SetItems(items)

		if selectedNumber > 0 {
			for i, item := range items {
				if ii, ok := item.(IssueItem); ok && ii.issue.Number == selectedNumber {
					m.issueList.Select(i)
					break
				}
			}
		} else if prevIndex > 0 && prevIndex < len(items) {
			m.issueList.Select(prevIndex)
		}
	}

	m.hasData = true
	m.hasPendingUpdate = false
}

func (m *Model) shouldDeferListUpdate() bool {
	if len(m.issueList.Items()) == 0 {
		return false
	}
	if m.issueList.FilterState() == list.Filtering {
		return true
	}
	if m.issueList.FilterState() == list.FilterApplied {
		return true
	}
	return m.issueList.Index() > 0
}

func (m *Model) setStatusMessage(msg string) {
	m.statusMessage = msg
	m.statusMessageTime = time.Now()
	m.statusMessageType = ""
}

func (m *Model) setSuccessMessage(msg string) {
	m.statusMessage = msg
	m.statusMessageTime = time.Now()
	m.statusMessageType = "success"
}

func (m *Model) setWarningMessage(msg string) {
	m.statusMessage = msg
	m.statusMessageTime = time.Now()
	m.statusMessageType = "warning"
}

func (m *Model) setErrorMessage(msg string) {
	m.statusMessage = msg
	m.statusMessageTime = time.Now()
	m.statusMessageType = "error"
}
