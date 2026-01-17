package main

import (
	"fmt"
	"time"

	"github.com/blevesearch/bleve/v2"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

// Label represents a GitHub label with name and color
type Label struct {
	Name  string `json:"name"`
	Color string `json:"color"` // Hex color without # prefix (e.g., "d73a4a")
}

// GitHubIssue represents a document in our index and cache
type GitHubIssue struct {
	Number       int       `json:"number"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	Labels       []Label   `json:"labels"`
	State        string    `json:"state"`         // "open" or "closed"
	Comments     string    `json:"comments"`      // Concatenated comment bodies
	Author       string    `json:"author"`        // Issue author username
	CreatedAt    time.Time `json:"created_at"`    // Issue creation time
	UpdatedAt    time.Time `json:"updated_at"`    // Last update time
	CommentCount int       `json:"comment_count"` // Number of comments
}

// LabelNames returns just the label names (for indexing and searching)
func (g *GitHubIssue) LabelNames() []string {
	names := make([]string, len(g.Labels))
	for i, label := range g.Labels {
		names[i] = label.Name
	}
	return names
}

// DuplicateResult wraps a potential duplicate with similarity info
type DuplicateResult struct {
	Issue      GitHubIssue
	Score      float64
	MatchScore string // Formatted similarity percentage
}

// TUI Messages
type (
	// Index loading messages
	indexLoadedMsg struct {
		index bleve.Index
	}
	indexProgressMsg struct {
		Indexed int
		Total   int
		Done    bool
		Err     error
	}
	indexErrorMsg struct {
		Err error
	}
	startFullIndexMsg  struct{}
	resumeFullIndexMsg struct{} // Resume incomplete indexing (keeps existing cache data)

	// cacheReadyMsg is sent when cache is loaded and indexer is ready
	// This carries the indexer references to be set in Update() to avoid data races
	cacheReadyMsg struct {
		indexer   *Indexer
		bgIndexer *BackgroundIndexer
		nextMsg   tea.Msg // The follow-up message to process (refresh, resume, etc.)
	}

	// indexerCreatedMsg is sent when a new indexer is created during full index
	// This carries the indexer references and signals that indexing has started
	indexerCreatedMsg struct {
		indexer   *Indexer
		bgIndexer *BackgroundIndexer
	}

	// indexingStartedMsg signals that background indexing has been started
	// Used by resumeFullIndex to set isIndexing flag in Update()
	indexingStartedMsg struct{}

	// Cache messages
	cacheLoadedMsg struct {
		issues []GitHubIssue
	}
	cacheLoadErrorMsg struct {
		Err error
	}
	cacheSavedMsg struct {
		path string
	}

	// Issue list messages
	recentIssuesMsg struct {
		items []list.Item
	}
	issueCountMsg struct {
		count int
	}

	// Duplicate finding messages
	duplicatesMsg struct {
		duplicates []DuplicateResult
	}
	duplicatesErrorMsg struct {
		Err error
	}

	// Refresh messages
	refreshRequestMsg struct {
		FullRefresh bool // false = open only, true = everything
	}
	refreshProgressMsg struct {
		Progress      int
		Total         int
		NewIssues     int
		UpdatedIssues int
		Done          bool
		Err           error
	}
	refreshCompleteMsg struct {
		NewIssues     int
		UpdatedIssues int
		TotalIndexed  int
	}
	refreshErrorMsg struct {
		Err error
	}

	// Status message (for toast notifications)
	statusMessageMsg struct {
		Message  string
		Duration time.Duration
	}

	// Rate limit notification
	rateLimitMsg struct {
		WaitTime time.Duration
		Attempt  int
		MaxRetry int
	}

	// Semantic search messages
	semanticIndexReadyMsg struct {
		Index    *SemanticIndex
		Provider EmbeddingProvider
	}
	semanticIndexErrorMsg struct {
		Err error
	}
	semanticIndexProgressMsg struct {
		Current int
		Total   int
		Done    bool
	}
)

// Screen types
type screen int

const (
	loadingScreen screen = iota
	selectIssueScreen
	showDuplicatesScreen
	helpScreen
)

// FilterMode for issue list filtering
type FilterMode int

const (
	FilterAll FilterMode = iota
	FilterOpen
	FilterClosed
)

// String returns the display name for the filter mode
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

// Next returns the next filter mode (for Tab cycling)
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

// IssueItem for selection list
type IssueItem struct {
	issue GitHubIssue
}

// StatusIcon returns the appropriate icon for issue state
func (i IssueItem) StatusIcon() string {
	if i.issue.State == "open" || i.issue.State == "OPEN" {
		return "●" // Open issue indicator
	}
	return "✗" // Closed issue indicator
}

// IsOpen returns true if the issue is open
func (i IssueItem) IsOpen() bool {
	return i.issue.State == "open" || i.issue.State == "OPEN"
}

func (i IssueItem) Title() string {
	labels := ""
	if len(i.issue.Labels) > 0 {
		labels = fmt.Sprintf(" [%s]", joinStrings(i.issue.LabelNames(), ", "))
	}
	return fmt.Sprintf("%s #%d - %s%s", i.StatusIcon(), i.issue.Number, i.issue.Title, labels)
}

func (i IssueItem) Description() string {
	preview := i.issue.Body
	if len(preview) > 120 {
		preview = preview[:120] + "..."
	}
	return preview
}

func (i IssueItem) FilterValue() string {
	return i.issue.Title
}

// DuplicateItem for results list
type DuplicateItem struct {
	result DuplicateResult
}

func (d DuplicateItem) Title() string {
	return fmt.Sprintf("#%d - %s (Similarity: %s)",
		d.result.Issue.Number,
		d.result.Issue.Title,
		d.result.MatchScore)
}

func (d DuplicateItem) Description() string {
	labels := ""
	if len(d.result.Issue.Labels) > 0 {
		labels = fmt.Sprintf("Labels: %s | ", joinStrings(d.result.Issue.LabelNames(), ", "))
	}
	preview := d.result.Issue.Body
	if len(preview) > 100 {
		preview = preview[:100] + "..."
	}
	return fmt.Sprintf("%sState: %s\n%s", labels, d.result.Issue.State, preview)
}

func (d DuplicateItem) FilterValue() string {
	return d.result.Issue.Title
}

// Helper function to join strings
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for i := 1; i < len(strs); i++ {
		result += sep + strs[i]
	}
	return result
}
