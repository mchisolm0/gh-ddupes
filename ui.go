package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/mchisolm0/gh-ddupes/internal/tui/theme"
	"github.com/pkg/browser"
)

// UI constants
const (
	defaultWidth  = 80
	defaultHeight = 30
)

// Theme instance for adaptive light/dark mode colors
var th = theme.DefaultTheme()

// Styles for the TUI - using adaptive colors from theme
var (
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(th.FocusBorder).
			Margin(1, 2, 0, 2)

	statusStyle = lipgloss.NewStyle().
			Foreground(th.SecondaryText).
			Margin(0, 2, 1, 2)

	errorStyle = lipgloss.NewStyle().
			Foreground(th.ErrorText).
			Margin(1, 2)

	helpStyle = lipgloss.NewStyle().
			Foreground(th.FaintText).
			Margin(1, 2)

	// Panel styles for split view
	panelBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(th.PrimaryBorder).
				Padding(0, 1)

	panelTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(th.FocusBorder).
			MarginBottom(1)

	labelStyle = lipgloss.NewStyle().
			Foreground(th.LabelText).
			Background(th.LabelBackground).
			Padding(0, 1).
			MarginRight(1)

	openLabelStyle = lipgloss.NewStyle().
			Foreground(th.InverseText).
			Background(th.OpenState).
			Padding(0, 1).
			MarginRight(1)

	closedLabelStyle = lipgloss.NewStyle().
				Foreground(th.InverseText).
				Background(th.ClosedState).
				Padding(0, 1).
				MarginRight(1)

	metaStyle = lipgloss.NewStyle().
			Foreground(th.SecondaryText)

	bodyPreviewStyle = lipgloss.NewStyle().
				Foreground(th.FaintText)

	similarityHighStyle = lipgloss.NewStyle().
				Foreground(th.SimilarityHigh).
				Bold(true)

	similarityMedStyle = lipgloss.NewStyle().
				Foreground(th.SimilarityMedium)

	similarityLowStyle = lipgloss.NewStyle().
				Foreground(th.SimilarityLow)

	actionHintStyle = lipgloss.NewStyle().
			Foreground(th.FaintText).
			Italic(true)

	// Toast notification styles
	toastSuccessStyle = lipgloss.NewStyle().
				Foreground(th.SuccessText).
				Bold(true)

	toastWarningStyle = lipgloss.NewStyle().
				Foreground(th.WarningText).
				Bold(true)

	toastErrorStyle = lipgloss.NewStyle().
			Foreground(th.ErrorText).
			Bold(true)
)

// renderLabel renders a label with its GitHub color as background
// and automatically selects a contrasting text color (black or white)
func renderLabel(label Label) string {
	if label.Color == "" {
		// Fallback to default label style if no color
		return labelStyle.Render(label.Name)
	}

	// Parse the hex color (without #)
	bg := lipgloss.Color("#" + label.Color)

	// Calculate relative luminance to determine text color
	// Using the formula from WCAG 2.0
	fg := getContrastColor(label.Color)

	style := lipgloss.NewStyle().
		Background(bg).
		Foreground(fg).
		Padding(0, 1)

	return style.Render(label.Name)
}

// getContrastColor returns white or black based on the background color luminance
func getContrastColor(hexColor string) lipgloss.Color {
	// Parse hex color (format: "d73a4a" without #)
	if len(hexColor) != 6 {
		return lipgloss.Color("#000000") // Default to black
	}

	// Parse RGB components
	r := hexToInt(hexColor[0:2])
	g := hexToInt(hexColor[2:4])
	b := hexToInt(hexColor[4:6])

	// Calculate relative luminance using sRGB
	// https://www.w3.org/TR/WCAG20/#relativeluminancedef
	luminance := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 255.0

	// Use white text for dark backgrounds, black for light
	if luminance > 0.5 {
		return lipgloss.Color("#000000")
	}
	return lipgloss.Color("#ffffff")
}

// hexToInt converts a 2-character hex string to an integer
func hexToInt(hex string) int {
	var result int
	for _, c := range hex {
		result *= 16
		switch {
		case c >= '0' && c <= '9':
			result += int(c - '0')
		case c >= 'a' && c <= 'f':
			result += int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			result += int(c-'A') + 10
		}
	}
	return result
}

// progressTickMsg is sent periodically to check for background progress
type progressTickMsg struct{}

// Model is the main TUI model
type Model struct {
	// Repo info
	owner string
	repo  string

	// Components
	indexer       *Indexer
	client        *GitHubClient
	cache         *CacheManager
	bgIndexer     *BackgroundIndexer
	semanticIndex *SemanticIndex // Optional semantic search index

	// UI state
	currentScreen  screen
	showHelpScreen bool

	// Window dimensions
	width  int
	height int

	// Filter state
	filterMode  FilterMode
	openCount   int
	closedCount int
	allIssues   []GitHubIssue // All issues from cache (for filtering)

	// Lists
	issueList   list.Model
	resultsList list.Model

	// Selected issue
	selectedIssue *GitHubIssue

	// Duplicates
	duplicates []DuplicateResult

	// Progress tracking
	spinner              spinner.Model
	indexProgress        int
	indexTotal           int
	refreshProgress      int
	refreshTotal         int
	refreshNew           int
	refreshUpdated       int
	isIndexing           bool
	isRefreshing         bool
	hasData              bool // Have we loaded any issues yet
	hasPendingUpdate     bool // New issues available but deferred
	issueListInitialized bool // Has the issue list been created

	// Semantic search tracking
	semanticEnabled  bool   // Is semantic search enabled
	semanticProvider string // "Ollama", "OpenAI", or ""
	semanticProgress int    // Embedding progress
	semanticTotal    int    // Total to embed
	isEmbedding      bool   // Currently embedding issues

	// Key sequence tracking (for gg)
	lastKey     string
	lastKeyTime time.Time

	// Issue number input mode (# key)
	isEnteringIssueNumber bool
	issueNumberInput      string

	// Expanded duplicate view (in duplicates screen)
	expandedDuplicate        *DuplicateResult
	expandedDuplicateContent string         // Pre-rendered content for viewport
	expandedViewport         viewport.Model // Viewport for scrolling expanded content

	// Source issue viewport (left panel in duplicates screen)
	sourceIssueContent  string         // Pre-rendered content for viewport
	sourceIssueViewport viewport.Model // Viewport for scrolling source issue
	leftPanelFocused    bool           // True if left panel has focus (for scrolling)
	sidebarVisible      bool           // True if sidebar (left panel) is visible

	// Markdown rendering cache
	mdRenderer      *glamour.TermRenderer // Cached markdown renderer
	mdRendererWidth int                   // Width the renderer was created for

	// Status message
	statusMessage     string
	statusMessageTime time.Time
	statusMessageType string // "success", "warning", "error", or "" for info

	// Error
	err error

	// Help
	help help.Model

	// Progress channels for background indexing
	progressChan  chan indexProgressMsg
	refreshChan   chan refreshProgressMsg
	rateLimitChan chan rateLimitMsg
	semanticChan  chan semanticIndexProgressMsg // Semantic embedding progress

	// CLI options
	options ModelOptions
}

// ModelOptions contains CLI options for model initialization
type ModelOptions struct {
	NoCache        bool // Ignore existing cache
	Refresh        bool // Refresh open issues on startup
	FullRefresh    bool // Full refresh on startup
	SemanticSearch bool // Enable semantic search
}

// NewModel creates a new TUI model with default options
func NewModel() (*Model, error) {
	return NewModelWithOptions(ModelOptions{})
}

// NewModelWithOptions creates a new TUI model with the given options
func NewModelWithOptions(options ModelOptions) (*Model, error) {
	// Enable debug logging - do this first
	logFile, err := os.OpenFile("/tmp/gh-dupes.log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err == nil {
		log.SetOutput(logFile)
	}
	log.Println("NewModel: Starting...")

	repo, err := repository.Current()
	if err != nil {
		log.Printf("NewModel: Error getting repo: %v", err)
		return nil, fmt.Errorf("not in a git repo: %w", err)
	}
	log.Printf("NewModel: Found repo %s/%s", repo.Owner, repo.Name)

	cache, err := NewCacheManager(repo.Owner, repo.Name)
	if err != nil {
		return nil, fmt.Errorf("creating cache manager: %w", err)
	}

	// Handle --no-cache flag
	if options.NoCache {
		log.Println("NewModel: --no-cache flag set, clearing cache...")
		if err := cache.Clear(); err != nil {
			log.Printf("NewModel: Warning: could not clear cache: %v", err)
		}
	}

	client, err := NewGitHubClient()
	if err != nil {
		return nil, fmt.Errorf("creating GitHub client: %w", err)
	}

	m := &Model{
		owner:           repo.Owner,
		repo:            repo.Name,
		cache:           cache,
		client:          client,
		currentScreen:   loadingScreen,
		filterMode:      FilterOpen, // Default to showing open issues
		width:           defaultWidth,
		height:          defaultHeight,
		spinner:         spinner.New(spinner.WithSpinner(spinner.Dot)),
		showHelpScreen:  false,
		help:            help.New(),
		progressChan:    make(chan indexProgressMsg, 10),
		refreshChan:     make(chan refreshProgressMsg, 10),
		rateLimitChan:   make(chan rateLimitMsg, 5),
		semanticChan:    make(chan semanticIndexProgressMsg, 10),
		options:         options,
		semanticEnabled: options.SemanticSearch,
	}

	// Initialize semantic search if enabled
	if options.SemanticSearch {
		log.Println("NewModel: Semantic search enabled, initializing...")
		semanticConfig := GetSemanticConfig(true)
		semanticIndex, err := NewSemanticIndex(cache.Path(), semanticConfig)
		if err != nil {
			log.Printf("NewModel: Warning: could not initialize semantic search: %v", err)
			m.semanticEnabled = false
			// Don't fail - continue without semantic search
		} else if semanticIndex != nil {
			m.semanticIndex = semanticIndex
			m.semanticProvider = semanticIndex.ProviderName()
			log.Printf("NewModel: Semantic search ready with provider: %s", m.semanticProvider)
		}
	}

	// Set up rate limit callback to notify UI
	SetRateLimitCallback(func(waitTime time.Duration, attempt, maxRetries int) {
		select {
		case m.rateLimitChan <- rateLimitMsg{WaitTime: waitTime, Attempt: attempt, MaxRetry: maxRetries}:
		default:
			// Channel full, skip
		}
	})

	return m, nil
}

// Close cleans up resources (BoltDB, Bleve index, background goroutines, etc.)
func (m *Model) Close() {
	// Cancel background indexing first (waits for goroutines to finish)
	if m.bgIndexer != nil {
		m.bgIndexer.Cancel()
	}
	if m.indexer != nil {
		m.indexer.Close()
	}
	if m.semanticIndex != nil {
		m.semanticIndex.Close()
	}
	if m.cache != nil {
		m.cache.Close()
	}
}

// loadIssuesFromCache loads all issues from cache and updates counts
func (m *Model) loadIssuesFromCache() {
	if m.cache == nil {
		return
	}

	issues, err := m.cache.GetIssues()
	if err != nil {
		log.Printf("Error loading issues from cache: %v", err)
		return
	}

	m.allIssues = issues

	// Count open/closed
	m.openCount = 0
	m.closedCount = 0
	for _, issue := range issues {
		if issue.State == "open" || issue.State == "OPEN" {
			m.openCount++
		} else {
			m.closedCount++
		}
	}
}

// filterIssues returns issues based on current filter mode
func (m *Model) filterIssues() []GitHubIssue {
	if len(m.allIssues) == 0 {
		return nil
	}

	switch m.filterMode {
	case FilterOpen:
		var result []GitHubIssue
		for _, issue := range m.allIssues {
			if issue.State == "open" || issue.State == "OPEN" {
				result = append(result, issue)
			}
		}
		return result
	case FilterClosed:
		var result []GitHubIssue
		for _, issue := range m.allIssues {
			if issue.State == "closed" || issue.State == "CLOSED" {
				result = append(result, issue)
			}
		}
		return result
	default: // FilterAll
		return m.allIssues
	}
}

// refreshIssueList updates the issue list based on current filter
func (m *Model) refreshIssueList() {
	m.refreshIssueListWithDefer(true)
}

// refreshIssueListForced updates the issue list, ignoring defer checks
func (m *Model) refreshIssueListForced() {
	m.refreshIssueListWithDefer(false)
}

// refreshIssueListWithDefer updates the issue list, optionally checking if update should be deferred
func (m *Model) refreshIssueListWithDefer(checkDefer bool) {
	issues := m.filterIssues()
	if len(issues) == 0 {
		return
	}

	// Check if we should defer the update (only if list is initialized)
	if checkDefer && m.issueListInitialized && m.shouldDeferListUpdate() {
		m.hasPendingUpdate = true
		log.Printf("Deferring list update: user is interacting (filter state: %v, index: %d)",
			m.issueList.FilterState(), m.issueList.Index())
		return
	}

	// If list not initialized, create it; otherwise update in place
	if !m.issueListInitialized {
		m.issueList = m.createIssueList(issues)
		m.issueListInitialized = true
	} else {
		// Remember current selection by issue number
		var selectedNumber int
		if item, ok := m.issueList.SelectedItem().(IssueItem); ok {
			selectedNumber = item.issue.Number
		}
		prevIndex := m.issueList.Index()

		// Convert to items
		items := make([]list.Item, len(issues))
		for i, issue := range issues {
			items[i] = IssueItem{issue: issue}
		}

		// Update items using SetItems (this resets filter state but preserves other settings)
		m.issueList.SetItems(items)

		// Restore selection by finding the same issue number
		if selectedNumber > 0 {
			for i, item := range items {
				if ii, ok := item.(IssueItem); ok && ii.issue.Number == selectedNumber {
					m.issueList.Select(i)
					break
				}
			}
		} else if prevIndex > 0 && prevIndex < len(items) {
			// If we couldn't find by number, try to keep same position
			m.issueList.Select(prevIndex)
		}
	}

	m.hasData = true
	m.hasPendingUpdate = false
}

// shouldDeferListUpdate returns true if list update should be deferred
// to avoid disrupting user interaction
func (m *Model) shouldDeferListUpdate() bool {
	// Don't defer if list is empty (first load)
	if len(m.issueList.Items()) == 0 {
		return false
	}

	// Defer if user is actively filtering (typing in filter box)
	if m.issueList.FilterState() == list.Filtering {
		return true
	}

	// Defer if filter is applied (user has filtered results)
	if m.issueList.FilterState() == list.FilterApplied {
		return true
	}

	// Defer if user has scrolled away from top (actively browsing)
	if m.issueList.Index() > 0 {
		return true
	}

	return false
}

// getIssueURL returns the GitHub URL for an issue
func (m *Model) getIssueURL(number int) string {
	return fmt.Sprintf("https://github.com/%s/%s/issues/%d", m.owner, m.repo, number)
}

// openInBrowser opens the currently selected issue in the browser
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

		if number > 0 {
			url := m.getIssueURL(number)
			if err := browser.OpenURL(url); err != nil {
				return statusMessageMsg{Message: fmt.Sprintf("Failed to open browser: %v", err)}
			}
			return statusMessageMsg{Message: fmt.Sprintf("Opened #%d in browser", number)}
		}
		return nil
	}
}

// copyIssueURL copies the URL of the currently selected issue to clipboard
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

		if number > 0 {
			url := m.getIssueURL(number)
			if err := clipboard.WriteAll(url); err != nil {
				return statusMessageMsg{Message: fmt.Sprintf("Failed to copy URL: %v", err)}
			}
			return statusMessageMsg{Message: fmt.Sprintf("Copied URL for #%d", number)}
		}
		return nil
	}
}

// getSelectedDuplicate returns the currently selected duplicate issue number
func (m *Model) getSelectedDuplicate() int {
	if m.currentScreen != showDuplicatesScreen {
		return 0
	}
	if len(m.duplicates) == 0 {
		return 0
	}
	idx := m.resultsList.Index()
	if idx >= 0 && idx < len(m.duplicates) {
		return m.duplicates[idx].Issue.Number
	}
	return 0
}

// markAsDuplicate adds a "duplicate" label to the selected issue
func (m *Model) markAsDuplicate() tea.Cmd {
	return func() tea.Msg {
		dupNumber := m.getSelectedDuplicate()
		if dupNumber == 0 {
			return statusMessageMsg{Message: "No duplicate selected"}
		}

		// Use "duplicate" as the default label name
		labelName := "duplicate"

		err := m.client.AddLabelToIssue(m.owner, m.repo, dupNumber, labelName)
		if err != nil {
			return statusMessageMsg{Message: fmt.Sprintf("Failed to add label: %v", err)}
		}

		return statusMessageMsg{Message: fmt.Sprintf("Marked #%d as duplicate", dupNumber)}
	}
}

// addDuplicateComment adds a comment to the duplicate linking to the source issue
func (m *Model) addDuplicateComment() tea.Cmd {
	return func() tea.Msg {
		dupNumber := m.getSelectedDuplicate()
		if dupNumber == 0 {
			return statusMessageMsg{Message: "No duplicate selected"}
		}

		if m.selectedIssue == nil {
			return statusMessageMsg{Message: "No source issue"}
		}

		sourceNumber := m.selectedIssue.Number
		comment := fmt.Sprintf("This issue appears to be a duplicate of #%d.", sourceNumber)

		err := m.client.AddCommentToIssue(m.owner, m.repo, dupNumber, comment)
		if err != nil {
			return statusMessageMsg{Message: fmt.Sprintf("Failed to add comment: %v", err)}
		}

		return statusMessageMsg{Message: fmt.Sprintf("Added comment to #%d linking to #%d", dupNumber, sourceNumber)}
	}
}

// closeSelectedIssue closes the selected duplicate issue
func (m *Model) closeSelectedIssue() tea.Cmd {
	return func() tea.Msg {
		dupNumber := m.getSelectedDuplicate()
		if dupNumber == 0 {
			return statusMessageMsg{Message: "No duplicate selected"}
		}

		err := m.client.CloseIssue(m.owner, m.repo, dupNumber)
		if err != nil {
			return statusMessageMsg{Message: fmt.Sprintf("Failed to close issue: %v", err)}
		}

		return statusMessageMsg{Message: fmt.Sprintf("Closed issue #%d", dupNumber)}
	}
}

// filterIssuesByNumber filters the issue list to show only issues whose number contains the input prefix
func (m *Model) filterIssuesByNumber(input string) {
	if input == "" {
		m.refreshIssueListForced()
		return
	}

	// Get issues that match the current filter mode
	filteredIssues := m.filterIssues()

	// Further filter by issue number prefix
	var matchingIssues []GitHubIssue
	for _, issue := range filteredIssues {
		issueNumStr := fmt.Sprintf("%d", issue.Number)
		if strings.HasPrefix(issueNumStr, input) {
			matchingIssues = append(matchingIssues, issue)
		}
	}

	// Update the list with matching issues
	if len(matchingIssues) > 0 {
		items := make([]list.Item, len(matchingIssues))
		for i, issue := range matchingIssues {
			items[i] = IssueItem{issue: issue}
		}
		m.issueList.SetItems(items)
		m.issueList.Select(0) // Select the first match
	} else {
		// No matches - show empty list
		m.issueList.SetItems([]list.Item{})
	}
}

// Init initializes the model
func (m *Model) Init() tea.Cmd {
	log.Printf("Init: Starting for %s/%s", m.owner, m.repo)

	return tea.Batch(
		m.spinner.Tick,
		m.checkCacheAndLoad(),
		m.progressTick(),
	)
}

// progressTick returns a command that checks for progress updates
func (m *Model) progressTick() tea.Cmd {
	return func() tea.Msg {
		time.Sleep(100 * time.Millisecond) // Small delay to prevent CPU spinning
		return progressTickMsg{}
	}
}

// checkCacheAndLoad checks cache and starts loading
func (m *Model) checkCacheAndLoad() tea.Cmd {
	return func() tea.Msg {
		log.Println("checkCacheAndLoad: Starting...")

		// Check if cache exists
		if m.cache.Exists() {
			log.Println("checkCacheAndLoad: Cache exists, loading...")

			cachedIssues, err := m.cache.GetIssues()
			if err != nil {
				log.Printf("checkCacheAndLoad: Error loading cache: %v", err)
			} else if len(cachedIssues) > 0 {
				log.Printf("checkCacheAndLoad: Loaded %d issues from cache", len(cachedIssues))

				indexPath := m.cache.IndexPath()
				indexer, err := NewIndexer(m.owner, m.repo, indexPath)
				if err != nil {
					log.Printf("checkCacheAndLoad: Error opening index: %v", err)
				} else {
					log.Println("checkCacheAndLoad: Index opened successfully")
					bgIndexer := NewBackgroundIndexer(indexer, m.client, m.cache)

					// Determine what follow-up action to take
					var nextMsg tea.Msg

					// Handle CLI refresh flags
					if m.options.FullRefresh {
						log.Println("checkCacheAndLoad: --full-refresh flag set")
						nextMsg = refreshRequestMsg{FullRefresh: true}
					} else if m.options.Refresh {
						log.Println("checkCacheAndLoad: --refresh flag set")
						nextMsg = refreshRequestMsg{FullRefresh: false}
					} else if !m.cache.IsComplete() {
						// Check if previous indexing was incomplete (user quit mid-indexing)
						log.Println("checkCacheAndLoad: Cache is incomplete, resuming full index...")
						nextMsg = resumeFullIndexMsg{}
					} else if m.cache.IsStale(24 * time.Hour) {
						// Start background refresh if cache is stale
						nextMsg = refreshRequestMsg{FullRefresh: false}
					} else {
						nextMsg = recentIssuesMsg{}
					}

					// Return the indexer via message to be set in Update() - avoids data race
					return cacheReadyMsg{
						indexer:   indexer,
						bgIndexer: bgIndexer,
						nextMsg:   nextMsg,
					}
				}
			}
		}

		// No cache, need to fetch
		log.Println("checkCacheAndLoad: No cache found, starting full index...")
		return startFullIndexMsg{}
	}
}

// startFullIndex starts a full background index
func (m *Model) startFullIndex() tea.Cmd {
	return func() tea.Msg {
		log.Println("startFullIndex: Starting...")
		indexPath := m.cache.IndexPath()
		log.Printf("startFullIndex: Index path: %s", indexPath)

		indexer, err := NewIndexer(m.owner, m.repo, indexPath)
		if err != nil {
			log.Printf("startFullIndex: Error creating indexer: %v", err)
			return indexErrorMsg{Err: err}
		}
		log.Println("startFullIndex: Indexer created")
		bgIndexer := NewBackgroundIndexer(indexer, m.client, m.cache)

		// Initialize cache metadata
		metadata := &CacheMetadata{
			Owner: m.owner,
			Repo:  m.repo,
		}
		m.cache.SaveMetadata(metadata)

		// Start background indexing
		log.Println("startFullIndex: Starting background indexing...")
		bgProgressChan, err := bgIndexer.StartFullIndex()
		if err != nil {
			log.Printf("startFullIndex: Error starting background indexer: %v", err)
			return indexErrorMsg{Err: err}
		}
		log.Println("startFullIndex: Background indexer started")

		// Forward progress updates to our channel
		// Note: We use the local progressChan reference which is safe
		progressChan := m.progressChan
		go func() {
			log.Println("startFullIndex: Progress goroutine started")
			for p := range bgProgressChan {
				log.Printf("startFullIndex: Progress update: %d/%d done=%v err=%v", p.Indexed, p.Total, p.Done, p.Err)
				msg := indexProgressMsg{
					Indexed: p.Indexed,
					Total:   p.Total,
					Done:    p.Done,
					Err:     p.Err,
				}
				select {
				case progressChan <- msg:
				default:
					// Channel full, skip
				}
			}
		}()

		log.Println("startFullIndex: Returning indexerCreatedMsg")
		// Return the indexer references to be set in Update() - avoids data race
		return indexerCreatedMsg{
			indexer:   indexer,
			bgIndexer: bgIndexer,
		}
	}
}

// resumeFullIndex resumes an incomplete full index (uses existing indexer from cache load)
func (m *Model) resumeFullIndex() tea.Cmd {
	return func() tea.Msg {
		log.Println("resumeFullIndex: Resuming incomplete index...")

		if m.bgIndexer == nil {
			log.Println("resumeFullIndex: bgIndexer is nil, cannot resume")
			return indexErrorMsg{Err: fmt.Errorf("background indexer not initialized")}
		}

		// Capture references for use in goroutine
		bgIndexer := m.bgIndexer
		progressChan := m.progressChan

		// Get the saved cursor and progress from cache
		cursor, indexedCount, _ := m.cache.GetResumeCursor()
		log.Printf("resumeFullIndex: Resume cursor=%q, indexedCount=%d", cursor, indexedCount)

		// Start background indexing from where we left off
		var bgProgressChan <-chan indexProgressMsg
		var err error

		if cursor != "" && indexedCount > 0 {
			log.Printf("resumeFullIndex: Resuming from cursor, %d issues already indexed", indexedCount)
			bgProgressChan, err = bgIndexer.ResumeFullIndex(cursor, indexedCount)
		} else {
			log.Println("resumeFullIndex: No valid cursor, starting fresh full index")
			bgProgressChan, err = bgIndexer.StartFullIndex()
		}

		if err != nil {
			log.Printf("resumeFullIndex: Error starting background indexer: %v", err)
			return indexErrorMsg{Err: err}
		}
		log.Println("resumeFullIndex: Background indexer started")

		// Forward progress updates to our channel
		// Note: We use the captured progressChan reference which is safe
		go func() {
			log.Println("resumeFullIndex: Progress goroutine started")
			for p := range bgProgressChan {
				log.Printf("resumeFullIndex: Progress update: %d/%d done=%v err=%v", p.Indexed, p.Total, p.Done, p.Err)
				msg := indexProgressMsg{
					Indexed: p.Indexed,
					Total:   p.Total,
					Done:    p.Done,
					Err:     p.Err,
				}
				select {
				case progressChan <- msg:
				default:
					// Channel full, skip
				}
			}
		}()

		// Return a message to set isIndexing flag in Update()
		// Stay on issue list screen (we already have cached data)
		log.Println("resumeFullIndex: Returning indexingStartedMsg")
		return indexingStartedMsg{}
	}
}

// startSemanticIndexing starts embedding open issues for semantic search
func (m *Model) startSemanticIndexing() tea.Cmd {
	return func() tea.Msg {
		log.Println("startSemanticIndexing: Starting...")

		if m.semanticIndex == nil {
			log.Println("startSemanticIndexing: Semantic index is nil, skipping")
			return nil
		}

		// Get open issues from cache
		issues, err := m.cache.GetIssues()
		if err != nil {
			log.Printf("startSemanticIndexing: Error getting issues: %v", err)
			return semanticIndexErrorMsg{Err: err}
		}

		// Filter to open issues only
		var openIssues []GitHubIssue
		for _, issue := range issues {
			if issue.State == "open" || issue.State == "OPEN" {
				openIssues = append(openIssues, issue)
			}
		}

		if len(openIssues) == 0 {
			log.Println("startSemanticIndexing: No open issues to index")
			return semanticIndexReadyMsg{
				Index:    m.semanticIndex,
				Provider: m.semanticIndex.Provider(),
			}
		}

		log.Printf("startSemanticIndexing: Checking %d open issues against existing embeddings", len(openIssues))

		// Index issues with progress callback (will skip already-indexed ones)
		ctx := context.Background()
		semanticChan := m.semanticChan

		// Run indexing in background and report progress
		go func() {
			indexed, err := m.semanticIndex.IndexIssues(ctx, openIssues, func(current, total int) {
				// If total is 0, all issues were already indexed
				if total == 0 {
					select {
					case semanticChan <- semanticIndexProgressMsg{
						Current: m.semanticIndex.DocCount(),
						Total:   m.semanticIndex.DocCount(),
						Done:    true,
					}:
					default:
					}
					return
				}
				// Send progress message
				select {
				case semanticChan <- semanticIndexProgressMsg{
					Current: current,
					Total:   total,
					Done:    false,
				}:
				default:
					// Channel full, skip
				}
			})

			if err != nil {
				log.Printf("startSemanticIndexing: Error indexing: %v", err)
			}

			log.Printf("startSemanticIndexing: Indexed %d new issues", indexed)
			// Send completion via semantic channel
			select {
			case semanticChan <- semanticIndexProgressMsg{
				Current: m.semanticIndex.DocCount(),
				Total:   m.semanticIndex.DocCount(),
				Done:    true,
			}:
			default:
			}
		}()

		// Return progress message to set isEmbedding flag
		return semanticIndexProgressMsg{
			Current: 0,
			Total:   len(openIssues),
			Done:    false,
		}
	}
}

// createIssueList creates a new issue list
func (m *Model) createIssueList(issues []GitHubIssue) list.Model {
	items := make([]list.Item, len(issues))
	for i, issue := range issues {
		items[i] = IssueItem{issue: issue}
	}
	// Use actual dimensions if available, otherwise defaults
	width := m.width
	height := m.height
	if width == 0 {
		width = defaultWidth
	}
	if height == 0 {
		height = defaultHeight
	}
	l := list.New(items, list.NewDefaultDelegate(), width, height-5)
	l.SetStatusBarItemName("issue", "issues")
	l.SetShowTitle(false) // Repo already shown in header
	return l
}

// createResultsList creates a new duplicates results list
func (m *Model) createResultsList(duplicates []DuplicateResult) list.Model {
	items := make([]list.Item, len(duplicates))
	for i, d := range duplicates {
		items[i] = DuplicateItem{result: d}
	}
	// Use actual dimensions if available, otherwise defaults
	width := m.width
	height := m.height
	if width == 0 {
		width = defaultWidth
	}
	if height == 0 {
		height = defaultHeight
	}
	l := list.New(items, list.NewDefaultDelegate(), width, height-5)
	l.SetStatusBarItemName("duplicate", "duplicates")
	if m.selectedIssue != nil {
		l.Title = fmt.Sprintf("Possible duplicates for #%d: %s",
			m.selectedIssue.Number, m.selectedIssue.Title)
	}
	return l
}

// initExpandedViewport initializes the viewport for the expanded duplicate view
func (m *Model) initExpandedViewport() {
	// Calculate panel width (same logic as in duplicatesView)
	totalWidth := m.width - 4
	if totalWidth < 60 {
		totalWidth = 60
	}
	rightWidth := totalWidth * 58 / 100

	// Calculate viewport height (account for panel header, border, and action hints)
	viewportHeight := m.height - 12
	if viewportHeight < 5 {
		viewportHeight = 5
	}

	// Build the content
	m.expandedDuplicateContent = m.buildExpandedDuplicateContent(rightWidth - 4) // Account for panel padding

	// Initialize viewport
	m.expandedViewport = viewport.New(rightWidth-4, viewportHeight)
	m.expandedViewport.SetContent(m.expandedDuplicateContent)
}

// initSourceIssueViewport initializes the viewport for the source issue panel (left pane)
func (m *Model) initSourceIssueViewport() {
	if m.selectedIssue == nil {
		return
	}

	// Calculate panel width (same logic as in duplicatesView)
	totalWidth := m.width - 4
	if totalWidth < 60 {
		totalWidth = 60
	}
	leftWidth := totalWidth * 40 / 100

	// Calculate viewport height dynamically
	// Layout: header(3) + status(2) + panel_border(2) + panel_title(2) + action_hints(2) = 11
	// But we want the panel to use as much space as possible
	viewportHeight := m.height - 11
	if viewportHeight < 10 {
		viewportHeight = 10
	}

	// Build the content
	m.sourceIssueContent = m.buildSourceIssueContent(leftWidth - 4) // Account for panel padding

	// Initialize viewport
	m.sourceIssueViewport = viewport.New(leftWidth-4, viewportHeight)
	m.sourceIssueViewport.SetContent(m.sourceIssueContent)
}

// buildSourceIssueContent generates the full content for the source issue panel
func (m *Model) buildSourceIssueContent(width int) string {
	if m.selectedIssue == nil {
		return ""
	}

	issue := m.selectedIssue
	var content strings.Builder

	// Issue title (full, wrapped)
	issueTitle := wrapText(issue.Title, width)
	content.WriteString(lipgloss.NewStyle().Bold(true).Render(issueTitle))
	content.WriteString("\n\n")

	// State badge
	if issue.State == "open" || issue.State == "OPEN" {
		content.WriteString(openLabelStyle.Render("● OPEN"))
	} else {
		content.WriteString(closedLabelStyle.Render("✗ CLOSED"))
	}
	content.WriteString("\n\n")

	// Labels (show all)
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

	// Metadata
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

	// Full body (rendered as markdown)
	content.WriteString(metaStyle.Render("Description:"))
	content.WriteString("\n")
	if issue.Body != "" {
		bodyRendered := m.renderMarkdown(issue.Body, width)
		content.WriteString(bodyRendered)
	} else {
		content.WriteString(metaStyle.Render("(No description)"))
	}

	// Comments section
	if issue.Comments != "" {
		content.WriteString("\n\n")
		content.WriteString(metaStyle.Render(fmt.Sprintf("Comments (%d):", issue.CommentCount)))
		content.WriteString("\n")
		commentsRendered := m.renderMarkdown(issue.Comments, width)
		content.WriteString(commentsRendered)
	}

	return content.String()
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		return m, tea.Quit
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Handle global keys first
		model, cmd := m.handleKeyMsg(msg)
		if model != nil {
			// Key was handled by handleKeyMsg
			return model, cmd
		}
		// If handleKeyMsg returned nil, the key wasn't handled - pass to screen-specific handlers

		// Pass key to screen-specific list components
		switch m.currentScreen {
		case selectIssueScreen:
			var cmd tea.Cmd
			m.issueList, cmd = m.issueList.Update(msg)
			return m, cmd
		case showDuplicatesScreen:
			// If left panel is focused, pass keys to source issue viewport
			if m.leftPanelFocused {
				var cmd tea.Cmd
				m.sourceIssueViewport, cmd = m.sourceIssueViewport.Update(msg)
				return m, cmd
			}
			// If viewing expanded duplicate, pass keys to expanded viewport for scrolling
			if m.expandedDuplicate != nil {
				var cmd tea.Cmd
				m.expandedViewport, cmd = m.expandedViewport.Update(msg)
				return m, cmd
			}
			// Otherwise pass to results list
			var cmd tea.Cmd
			m.resultsList, cmd = m.resultsList.Update(msg)
			return m, cmd
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case progressTickMsg:
		cmds := []tea.Cmd{m.progressTick()}

		// Check progress channel
		select {
		case pMsg := <-m.progressChan:
			log.Printf("Progress: %d/%d, done=%v", pMsg.Indexed, pMsg.Total, pMsg.Done)
			prevProgress := m.indexProgress
			m.indexProgress = pMsg.Indexed
			m.indexTotal = pMsg.Total
			m.isIndexing = !pMsg.Done
			m.hasData = m.indexer != nil && m.indexer.DocCount() > 0

			// Switch to issue list screen once we have data
			if m.currentScreen == loadingScreen && m.hasData {
				m.currentScreen = selectIssueScreen
				// Initialize the issue list from cache (first load, force update)
				m.loadIssuesFromCache()
				m.refreshIssueListForced()
				log.Printf("Switching to issue list: %d issues indexed", m.indexer.DocCount())
			}

			// Real-time list updates: refresh every 100 new issues during indexing
			if m.isIndexing && m.currentScreen == selectIssueScreen {
				// Update list every 100 issues or on first batch
				if prevProgress == 0 || (m.indexProgress-prevProgress >= 100) || (m.indexProgress%500 == 0) {
					m.loadIssuesFromCache()
					m.refreshIssueList()
					log.Printf("Real-time update: %d issues now in list", len(m.allIssues))
				}
			}

			if pMsg.Err != nil {
				m.err = pMsg.Err
			}

			if pMsg.Done {
				m.isIndexing = false
				// Refresh counts and list after indexing completes
				m.loadIssuesFromCache()
				m.refreshIssueList()
				m.setSuccessMessage(fmt.Sprintf("Indexing complete: %d issues", m.indexProgress))
				log.Printf("Indexing complete: %d issues", m.indexProgress)
			}
		default:
			// No progress message ready
		}

		// Check refresh channel
		select {
		case rMsg := <-m.refreshChan:
			prevProgress := m.refreshProgress
			m.refreshProgress = rMsg.Progress
			m.refreshTotal = rMsg.Total
			m.refreshNew = rMsg.NewIssues
			m.refreshUpdated = rMsg.UpdatedIssues
			m.isRefreshing = !rMsg.Done

			// Real-time list updates during refresh: update every 50 new/updated issues
			if m.isRefreshing && m.currentScreen == selectIssueScreen {
				if prevProgress == 0 || (m.refreshProgress-prevProgress >= 50) {
					m.loadIssuesFromCache()
					m.refreshIssueList()
					log.Printf("Real-time refresh update: %d new, %d updated", rMsg.NewIssues, rMsg.UpdatedIssues)
				}
			}

			if rMsg.Done {
				// Refresh counts and issue list after refresh completes
				m.loadIssuesFromCache()
				m.refreshIssueList()
				m.setSuccessMessage(fmt.Sprintf("Refresh complete: %d new, %d updated",
					rMsg.NewIssues, rMsg.UpdatedIssues))
			}
			if rMsg.Err != nil {
				m.setErrorMessage(fmt.Sprintf("Refresh error: %v", rMsg.Err))
			}
		default:
			// No refresh message ready
		}

		// Check rate limit channel
		select {
		case rlMsg := <-m.rateLimitChan:
			waitSecs := int(rlMsg.WaitTime.Seconds())
			m.setWarningMessage(fmt.Sprintf("Rate limited! Waiting %ds... (attempt %d/%d)",
				waitSecs, rlMsg.Attempt, rlMsg.MaxRetry))
			log.Printf("Rate limit notification: waiting %v, attempt %d/%d",
				rlMsg.WaitTime, rlMsg.Attempt, rlMsg.MaxRetry)
		default:
			// No rate limit message
		}

		// Check semantic indexing channel
		select {
		case sMsg := <-m.semanticChan:
			log.Printf("Semantic progress: %d/%d, done=%v", sMsg.Current, sMsg.Total, sMsg.Done)
			m.semanticProgress = sMsg.Current
			m.semanticTotal = sMsg.Total
			m.isEmbedding = !sMsg.Done

			if sMsg.Done {
				m.isEmbedding = false
				m.setSuccessMessage(fmt.Sprintf("Semantic search ready (%d embeddings)", sMsg.Current))
				log.Printf("Semantic indexing complete: %d embeddings", sMsg.Current)
			}
		default:
			// No semantic message ready
		}

		return m, tea.Batch(cmds...)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Always resize lists if they've been initialized
		if m.issueListInitialized {
			m.issueList.SetSize(msg.Width, msg.Height-5)
		}
		if m.currentScreen == showDuplicatesScreen {
			m.resultsList.SetSize(msg.Width/2, msg.Height-8) // Half width for split panel
			// Reinitialize viewports to handle new dimensions
			m.initSourceIssueViewport()
			if m.expandedDuplicate != nil {
				m.initExpandedViewport()
			}
		}
		return m, nil

	case cacheReadyMsg:
		// Set indexer references synchronously in Update() to avoid data races
		log.Println("Update: Received cacheReadyMsg, setting indexer references")
		m.indexer = msg.indexer
		m.bgIndexer = msg.bgIndexer
		m.hasData = true
		m.currentScreen = selectIssueScreen
		m.loadIssuesFromCache()
		m.refreshIssueListForced()
		log.Println("Update: Indexer set, processing follow-up message")

		// Start semantic indexing if enabled and we have open issues
		var semanticCmd tea.Cmd
		if m.semanticIndex != nil && m.openCount > 0 {
			log.Printf("Update: Starting semantic indexing of %d open issues", m.openCount)
			semanticCmd = m.startSemanticIndexing()
		}

		// Process the follow-up message
		if msg.nextMsg != nil {
			_, cmd := m.Update(msg.nextMsg)
			if semanticCmd != nil {
				return m, tea.Batch(cmd, semanticCmd)
			}
			return m, cmd
		}
		if semanticCmd != nil {
			return m, semanticCmd
		}
		return m, nil

	case startFullIndexMsg:
		log.Println("Update: Received startFullIndexMsg, starting full index...")
		return m, m.startFullIndex()

	case indexerCreatedMsg:
		// Set indexer references synchronously in Update() to avoid data races
		log.Println("Update: Received indexerCreatedMsg, setting indexer references")
		m.indexer = msg.indexer
		m.bgIndexer = msg.bgIndexer
		m.isIndexing = true
		m.currentScreen = loadingScreen
		log.Println("Update: Indexer set, screen set to loading")
		return m, nil

	case resumeFullIndexMsg:
		// Resume incomplete indexing - show cached data while continuing to index
		log.Println("Update: Received resumeFullIndexMsg, loading cache and resuming index...")
		m.loadIssuesFromCache()
		m.refreshIssueListForced()
		return m, m.resumeFullIndex()

	case indexingStartedMsg:
		// Background indexing has started (from resume)
		log.Println("Update: Received indexingStartedMsg, setting isIndexing flag")
		m.isIndexing = true
		return m, nil

	case indexErrorMsg:
		m.err = msg.Err
		return m, tea.Quit

	case recentIssuesMsg:
		// Refresh issue list from cache with current filter (initial load, force update)
		if m.currentScreen != showDuplicatesScreen {
			m.loadIssuesFromCache()
			m.refreshIssueListForced()
		}
		return m, nil

	case duplicatesMsg:
		m.duplicates = msg.duplicates
		m.resultsList = m.createResultsList(msg.duplicates)
		m.currentScreen = showDuplicatesScreen
		m.leftPanelFocused = false  // Start with right panel (duplicates list) focused
		m.sidebarVisible = true     // Sidebar visible by default
		m.initSourceIssueViewport() // Initialize source issue viewport
		return m, nil

	case duplicatesErrorMsg:
		m.setErrorMessage(fmt.Sprintf("Search failed: %v", msg.Err))
		m.currentScreen = selectIssueScreen
		return m, nil

	case refreshRequestMsg:
		return m.handleRefreshRequest(msg)

	case refreshErrorMsg:
		m.isRefreshing = false
		m.setErrorMessage(fmt.Sprintf("Refresh error: %v", msg.Err))
		return m, nil

	case statusMessageMsg:
		m.setStatusMessage(msg.Message)
		return m, nil

	case semanticIndexProgressMsg:
		log.Printf("Update: Semantic index progress %d/%d", msg.Current, msg.Total)
		m.semanticProgress = msg.Current
		m.semanticTotal = msg.Total
		m.isEmbedding = !msg.Done
		if msg.Done {
			m.setSuccessMessage(fmt.Sprintf("Semantic search ready (%d embeddings)", msg.Current))
		}
		return m, nil

	case semanticIndexReadyMsg:
		log.Printf("Update: Semantic index ready with provider %s", msg.Provider)
		m.semanticIndex = msg.Index
		m.semanticProvider = msg.Index.ProviderName()
		m.isEmbedding = false
		m.setSuccessMessage(fmt.Sprintf("Semantic search ready (%s)", m.semanticProvider))
		return m, nil

	case semanticIndexErrorMsg:
		log.Printf("Update: Semantic index error: %v", msg.Err)
		m.semanticEnabled = false
		m.isEmbedding = false
		m.setWarningMessage(fmt.Sprintf("Semantic search unavailable: %v", msg.Err))
		return m, nil
	}

	// Handle screen-specific updates
	switch m.currentScreen {
	case selectIssueScreen:
		var cmd tea.Cmd
		m.issueList, cmd = m.issueList.Update(msg)
		return m, cmd

	case showDuplicatesScreen:
		var cmd tea.Cmd
		m.resultsList, cmd = m.resultsList.Update(msg)
		return m, cmd
	}

	return m, nil
}

// handleKeyMsg handles global key presses
// Returns (nil, nil) if the key was not handled and should be passed to screen-specific handlers
func (m *Model) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Check if list is in filtering mode (user is typing in filter box)
	// In this case, only handle special keys; let all other keys go to the filter input
	isFiltering := (m.currentScreen == selectIssueScreen && m.issueListInitialized &&
		m.issueList.FilterState() == list.Filtering)

	if isFiltering {
		// Only handle keys that should work during filtering
		switch key {
		case "ctrl+c":
			return m, tea.Quit
		case "esc", "enter":
			// Let the list handle these to exit/confirm filter
			return nil, nil
		default:
			// All other keys go to filter input
			return nil, nil
		}
	}

	// Handle issue number input mode (# key was pressed)
	if m.isEnteringIssueNumber {
		switch key {
		case "esc":
			// Cancel input and restore full list
			m.isEnteringIssueNumber = false
			m.issueNumberInput = ""
			m.refreshIssueListForced() // Restore full list
			return m, nil
		case "enter":
			// Open the currently selected issue (find duplicates)
			m.isEnteringIssueNumber = false
			m.issueNumberInput = ""

			if item, ok := m.issueList.SelectedItem().(IssueItem); ok {
				m.selectedIssue = &item.issue
				m.refreshIssueListForced() // Restore full list before switching screens
				m.currentScreen = loadingScreen
				return m, tea.Batch(
					m.spinner.Tick,
					m.findDuplicates(item.issue),
				)
			}

			// No issue selected (empty list) - restore and show message
			m.refreshIssueListForced()
			m.setWarningMessage("No matching issue found")
			return m, nil

		case "backspace":
			if len(m.issueNumberInput) > 0 {
				m.issueNumberInput = m.issueNumberInput[:len(m.issueNumberInput)-1]
				m.filterIssuesByNumber(m.issueNumberInput)
			} else {
				m.refreshIssueListForced() // Restore full list if input is empty
			}
			return m, nil
		case "ctrl+v":
			// Paste from clipboard - extract digits from pasted content
			if pasted, err := clipboard.ReadAll(); err == nil && pasted != "" {
				digits := extractDigits(pasted)
				if digits != "" {
					m.issueNumberInput += digits
					m.filterIssuesByNumber(m.issueNumberInput)
				}
			}
			return m, nil
		case "ctrl+c":
			return m, tea.Quit
		default:
			// Handle pasted text or typed digits
			// When pasting via terminal (cmd+v on macOS), text comes as a multi-char key event
			if len(key) > 1 {
				// Multi-character input - likely a paste, extract digits
				digits := extractDigits(key)
				if digits != "" {
					m.issueNumberInput += digits
					m.filterIssuesByNumber(m.issueNumberInput)
				}
			} else if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
				// Single digit typed
				m.issueNumberInput += key
				m.filterIssuesByNumber(m.issueNumberInput)
			}
			return m, nil
		}
	}

	// Help screen toggle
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

	// Handle help screen - any key exits
	if m.currentScreen == helpScreen {
		m.currentScreen = selectIssueScreen
		m.showHelpScreen = false
		return m, nil
	}

	// Handle gg sequence (go to top)
	if key == "g" {
		if m.lastKey == "g" && time.Since(m.lastKeyTime) < 500*time.Millisecond {
			// gg - go to top
			m.lastKey = ""
			if m.currentScreen == selectIssueScreen {
				m.issueList.Select(0)
				// Apply pending updates when returning to top
				if m.hasPendingUpdate {
					m.loadIssuesFromCache()
					m.refreshIssueListForced()
				}
			} else if m.currentScreen == showDuplicatesScreen {
				m.resultsList.Select(0)
			}
			return m, nil
		}
		// First g pressed, wait for second
		m.lastKey = "g"
		m.lastKeyTime = time.Now()
		return m, nil
	}

	// Reset gg sequence on other keys
	m.lastKey = ""

	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit

	case "#":
		// Start issue number input mode
		if m.currentScreen == selectIssueScreen {
			m.isEnteringIssueNumber = true
			m.issueNumberInput = ""
			return m, nil
		}
		return m, nil

	case "tab":
		// In duplicates screen: switch focus between left and right panels
		if m.currentScreen == showDuplicatesScreen {
			m.leftPanelFocused = !m.leftPanelFocused
			if m.leftPanelFocused {
				m.setStatusMessage("Focus: Source Issue (left panel)")
			} else {
				m.setStatusMessage("Focus: Duplicates (right panel)")
			}
			return m, nil
		}
		// In issue selection screen: cycle filter mode
		if m.currentScreen == selectIssueScreen {
			m.filterMode = m.filterMode.Next()
			m.refreshIssueListForced() // User explicitly changed view, force update
			m.setStatusMessage(fmt.Sprintf("Filter: %s", m.filterMode.String()))
		}
		return m, nil

	case "b":
		// Toggle sidebar visibility in duplicates screen
		if m.currentScreen == showDuplicatesScreen {
			m.sidebarVisible = !m.sidebarVisible
			if m.sidebarVisible {
				m.setStatusMessage("Sidebar visible")
				// If sidebar becomes visible and was focused, keep focus
			} else {
				m.setStatusMessage("Sidebar hidden")
				// If sidebar is hidden, ensure focus is on duplicates
				m.leftPanelFocused = false
			}
			return m, nil
		}
		return m, nil

	case "G":
		// Go to bottom
		if m.currentScreen == selectIssueScreen {
			m.issueList.Select(len(m.issueList.Items()) - 1)
		} else if m.currentScreen == showDuplicatesScreen {
			m.resultsList.Select(len(m.resultsList.Items()) - 1)
		}
		return m, nil

	case "ctrl+g":
		// Toggle between top and bottom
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
		// Page down (half screen)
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
		// Page up (half screen)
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
		// Open in browser
		if m.currentScreen == selectIssueScreen || m.currentScreen == showDuplicatesScreen {
			return m, m.openInBrowser()
		}
		return m, nil

	case "y":
		// Copy URL to clipboard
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
		// Mark selected duplicate as duplicate (add label)
		if m.currentScreen == showDuplicatesScreen {
			return m, m.markAsDuplicate()
		}
		return m, nil

	case "C":
		// Add comment linking to source issue
		if m.currentScreen == showDuplicatesScreen {
			return m, m.addDuplicateComment()
		}
		return m, nil

	case "x":
		// Close the selected duplicate issue
		if m.currentScreen == showDuplicatesScreen {
			return m, m.closeSelectedIssue()
		}
		return m, nil

	case "esc":
		if m.currentScreen == showDuplicatesScreen {
			// If viewing expanded duplicate, go back to list
			if m.expandedDuplicate != nil {
				m.expandedDuplicate = nil
				return m, nil
			}
			// Otherwise, go back to issue selection
			m.currentScreen = selectIssueScreen
			m.selectedIssue = nil
			m.expandedDuplicate = nil // Clear just in case
			// Apply any pending updates when returning to issue list
			if m.hasPendingUpdate {
				m.loadIssuesFromCache()
				m.refreshIssueListForced()
			}
			return m, nil
		}
		// On select issue screen, apply pending updates if filter is not active
		if m.currentScreen == selectIssueScreen && m.hasPendingUpdate {
			// Let the list handle esc first (to clear filter), then check if we should update
			// We'll apply updates after filter is cleared
			if m.issueList.FilterState() == list.Unfiltered {
				m.loadIssuesFromCache()
				m.refreshIssueListForced()
				return m, nil
			}
		}
		// Let esc pass through to list component (for filter clearing)
		return nil, nil

	case "enter":
		if m.currentScreen == selectIssueScreen {
			if item, ok := m.issueList.SelectedItem().(IssueItem); ok {
				m.selectedIssue = &item.issue
				m.currentScreen = loadingScreen
				return m, tea.Batch(
					m.spinner.Tick,
					m.findDuplicates(item.issue),
				)
			}
		} else if m.currentScreen == showDuplicatesScreen {
			// Toggle expanded view for selected duplicate
			if m.expandedDuplicate != nil {
				// Already expanded, collapse back to list
				m.expandedDuplicate = nil
				m.expandedDuplicateContent = ""
			} else if len(m.duplicates) > 0 {
				// Expand the selected duplicate
				idx := m.resultsList.Index()
				if idx >= 0 && idx < len(m.duplicates) {
					m.expandedDuplicate = &m.duplicates[idx]
					// Initialize viewport for scrolling
					m.initExpandedViewport()
				}
			}
			return m, nil
		}
		return m, nil
	}

	// Key not handled - return nil to signal caller to pass to screen-specific handlers
	return nil, nil
}

// handleRefreshRequest handles a refresh request
func (m *Model) handleRefreshRequest(msg refreshRequestMsg) (tea.Model, tea.Cmd) {
	m.isRefreshing = true
	return m, m.startRefresh(msg.FullRefresh)
}

// startRefresh starts a background refresh
func (m *Model) startRefresh(fullRefresh bool) tea.Cmd {
	return func() tea.Msg {
		if m.bgIndexer == nil {
			return refreshErrorMsg{Err: fmt.Errorf("indexer not initialized")}
		}

		// Capture references for use in goroutine
		bgIndexer := m.bgIndexer
		refreshChan := m.refreshChan

		var since time.Time
		if !fullRefresh {
			since = time.Now().Add(-24 * time.Hour)
		}

		bgProgressChan, err := bgIndexer.StartRefresh(since)
		if err != nil {
			return refreshErrorMsg{Err: err}
		}

		// Forward progress updates to our channel
		// Note: We use the captured refreshChan reference which is safe
		go func() {
			for p := range bgProgressChan {
				msg := refreshProgressMsg{
					Progress:      p.Progress,
					Total:         p.Total,
					NewIssues:     p.NewIssues,
					UpdatedIssues: p.UpdatedIssues,
					Done:          p.Done,
					Err:           p.Err,
				}
				select {
				case refreshChan <- msg:
				default:
					// Channel full, skip
				}
			}
		}()

		// Return a message to trigger the first tick check
		return progressTickMsg{}
	}
}

// clearCache clears the cache and rebuilds
func (m *Model) clearCache() tea.Cmd {
	return func() tea.Msg {
		if m.indexer != nil {
			m.indexer.Close()
		}

		if err := m.cache.Clear(); err != nil {
			m.setStatusMessage(fmt.Sprintf("Error clearing cache: %v", err))
			return nil
		}

		m.setStatusMessage("Cache cleared, rebuilding...")
		m.hasData = false
		m.issueListInitialized = false

		return m.startFullIndex()
	}
}

// findDuplicates finds duplicates for an issue
func (m *Model) findDuplicates(issue GitHubIssue) tea.Cmd {
	return func() tea.Msg {
		if m.indexer == nil {
			return duplicatesErrorMsg{Err: fmt.Errorf("indexer not initialized")}
		}

		// Get keyword-based results from Bleve
		keywordResults, err := m.indexer.FindDuplicates(issue, 20)
		if err != nil {
			return duplicatesErrorMsg{Err: fmt.Errorf("finding duplicates: %w", err)}
		}

		// If semantic search is enabled and available, do hybrid search
		if m.semanticIndex != nil {
			ctx := context.Background()
			hybridResults, err := HybridSearch(ctx, issue, keywordResults, m.semanticIndex, 20)
			if err != nil {
				log.Printf("Hybrid search failed, using keyword only: %v", err)
				// Fall back to keyword results
				return duplicatesMsg{duplicates: keywordResults}
			}
			return duplicatesMsg{duplicates: hybridResults}
		}

		return duplicatesMsg{duplicates: keywordResults}
	}
}

// setStatusMessage sets a status message
func (m *Model) setStatusMessage(msg string) {
	m.statusMessage = msg
	m.statusMessageTime = time.Now()
	m.statusMessageType = ""
}

// setSuccessMessage sets a success status message (green)
func (m *Model) setSuccessMessage(msg string) {
	m.statusMessage = msg
	m.statusMessageTime = time.Now()
	m.statusMessageType = "success"
}

// setWarningMessage sets a warning status message (yellow)
func (m *Model) setWarningMessage(msg string) {
	m.statusMessage = msg
	m.statusMessageTime = time.Now()
	m.statusMessageType = "warning"
}

// setErrorMessage sets an error status message (red)
func (m *Model) setErrorMessage(msg string) {
	m.statusMessage = msg
	m.statusMessageTime = time.Now()
	m.statusMessageType = "error"
}

// View renders the UI
func (m *Model) View() string {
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
	}

	return ""
}

// loadingView shows the loading screen
func (m *Model) loadingView() string {
	var content strings.Builder

	content.WriteString(headerStyle.Render("gh-ddupes"))
	content.WriteString("\n\n")

	if m.isIndexing {
		if m.indexTotal > 0 {
			percent := float64(m.indexProgress) / float64(m.indexTotal) * 100
			content.WriteString(fmt.Sprintf("%s Indexing: %d/%d issues (%.1f%%)\n",
				m.spinner.View(), m.indexProgress, m.indexTotal, percent))
		} else {
			content.WriteString(fmt.Sprintf("%s Indexing: %d issues...\n",
				m.spinner.View(), m.indexProgress))
		}
	} else if m.isRefreshing {
		content.WriteString(fmt.Sprintf("%s Refreshing open issues...", m.spinner.View()))
	} else {
		content.WriteString(fmt.Sprintf("%s Loading...", m.spinner.View()))
	}

	content.WriteString("\n")
	content.WriteString(statusStyle.Render(m.statusBar()))

	return lipgloss.NewStyle().
		Margin(1, 2).
		Render(content.String())
}

// issueListView shows the issue selection list
func (m *Model) issueListView() string {
	var content strings.Builder

	// Header with repo name
	content.WriteString(headerStyle.Render(fmt.Sprintf("gh-ddupes • %s/%s", m.owner, m.repo)))
	content.WriteString("\n")
	content.WriteString(statusStyle.Render(m.statusBar()))
	content.WriteString("\n")

	// Show issue number input prompt if active
	if m.isEnteringIssueNumber {
		inputStyle := lipgloss.NewStyle().
			Foreground(th.FocusBorder).
			Bold(true)
		content.WriteString(inputStyle.Render(fmt.Sprintf("Go to issue: #%s_", m.issueNumberInput)))
		content.WriteString("\n")
	}

	// Check if we have items in the list
	if len(m.issueList.Items()) > 0 {
		content.WriteString(m.issueList.View())
	} else if m.isIndexing || m.isRefreshing {
		// Still loading - show spinner
		if m.indexTotal > 0 {
			content.WriteString(fmt.Sprintf("\n%s Loading: %d/%d issues...\n",
				m.spinner.View(), m.indexProgress, m.indexTotal))
		} else {
			content.WriteString(fmt.Sprintf("\n%s Loading issues...\n", m.spinner.View()))
		}
	} else {
		// No issues and not loading
		content.WriteString(errorStyle.Render(
			fmt.Sprintf("No %s issues found for %s/%s", m.filterMode.String(), m.owner, m.repo)))
	}

	return lipgloss.NewStyle().
		Margin(0, 2).
		Render(content.String())
}

// duplicatesView shows duplicate results with split panel layout
func (m *Model) duplicatesView() string {
	var content strings.Builder

	// Header
	content.WriteString(headerStyle.Render("gh-ddupes - Duplicate Finder"))
	content.WriteString("\n")
	content.WriteString(statusStyle.Render(m.statusBar()))
	content.WriteString("\n")

	if m.selectedIssue == nil {
		content.WriteString(errorStyle.Render("No issue selected"))
		return content.String()
	}

	// Calculate panel widths based on sidebar visibility
	totalWidth := m.width - 4 // Account for margins
	if totalWidth < 60 {
		totalWidth = 60
	}

	var panels string
	if m.sidebarVisible {
		// Split layout: 40% left, 58% right (2% gap)
		leftWidth := totalWidth * 40 / 100
		rightWidth := totalWidth * 58 / 100

		// Build left panel (source issue details)
		leftPanel := m.renderSourceIssuePanel(leftWidth)

		// Build right panel - either expanded duplicate or list
		var rightPanel string
		if m.expandedDuplicate != nil {
			rightPanel = m.renderExpandedDuplicatePanel(rightWidth)
		} else {
			rightPanel = m.renderDuplicatesPanel(rightWidth)
		}

		// Join panels horizontally
		panels = lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, "  ", rightPanel)
	} else {
		// Full width for duplicates panel
		rightWidth := totalWidth

		// Build right panel - either expanded duplicate or list
		if m.expandedDuplicate != nil {
			panels = m.renderExpandedDuplicatePanel(rightWidth)
		} else {
			panels = m.renderDuplicatesPanel(rightWidth)
		}
	}
	content.WriteString(panels)

	// Action hints at the bottom (different hints based on expanded state and sidebar)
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

	return lipgloss.NewStyle().
		Margin(0, 1).
		Render(content.String())
}

// renderSourceIssuePanel renders the left panel with source issue details (scrollable)
func (m *Model) renderSourceIssuePanel(width int) string {
	if m.selectedIssue == nil {
		return ""
	}

	issue := m.selectedIssue
	var panel strings.Builder

	// Title with focus indicator
	focusIndicator := ""
	if m.leftPanelFocused {
		focusIndicator = " ◀"
	}

	// Show scroll indicator if content is scrollable
	scrollInfo := ""
	if m.sourceIssueViewport.TotalLineCount() > m.sourceIssueViewport.VisibleLineCount() {
		scrollPercent := m.sourceIssueViewport.ScrollPercent() * 100
		scrollInfo = metaStyle.Render(fmt.Sprintf(" [%.0f%%]", scrollPercent))
	}

	title := panelTitleStyle.Render(fmt.Sprintf("Source Issue #%d", issue.Number))
	panel.WriteString(title)
	panel.WriteString(scrollInfo)
	panel.WriteString(focusIndicator)
	panel.WriteString("\n")

	// Add the scrollable viewport content
	panel.WriteString(m.sourceIssueViewport.View())

	// Calculate panel height to fill available space
	panelHeight := m.height - 8 // header(3) + status(2) + action_hints(2) + margin(1)
	if panelHeight < 10 {
		panelHeight = 10
	}

	// Apply panel border with explicit height
	return panelBorderStyle.Width(width).Height(panelHeight).Render(panel.String())
}

// renderDuplicatesPanel renders the right panel with duplicate candidates
func (m *Model) renderDuplicatesPanel(width int) string {
	var content strings.Builder

	// Title with count and focus indicator
	focusIndicator := ""
	if !m.leftPanelFocused {
		focusIndicator = " ◀"
	}
	title := panelTitleStyle.Render(fmt.Sprintf("Potential Duplicates (%d)", len(m.duplicates)))
	content.WriteString(title)
	content.WriteString(focusIndicator)
	content.WriteString("\n")

	if len(m.duplicates) == 0 {
		content.WriteString(metaStyle.Render("No potential duplicates found."))
		return panelBorderStyle.Width(width).Render(content.String())
	}

	// Calculate how many items we can display
	// Each item takes about 3-4 lines (number/score, title, optional labels, blank line)
	panelHeight := m.height - 8 // header(3) + status(2) + action_hints(2) + margin(1)
	if panelHeight < 10 {
		panelHeight = 10
	}
	itemHeight := 4 // Average lines per item
	visibleCount := panelHeight / itemHeight
	if visibleCount < 3 {
		visibleCount = 3
	}
	if visibleCount > len(m.duplicates) {
		visibleCount = len(m.duplicates)
	}

	// Calculate visible window based on selection
	selectedIdx := m.resultsList.Index()
	startIdx := 0
	endIdx := visibleCount

	// Adjust window to keep selection visible
	if selectedIdx >= endIdx {
		// Selection is below visible area - scroll down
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

	// Show scroll indicator if not at top
	if startIdx > 0 {
		content.WriteString(metaStyle.Render(fmt.Sprintf("  ↑ %d more above", startIdx)))
		content.WriteString("\n")
	}

	// Render visible duplicates
	for i := startIdx; i < endIdx; i++ {
		dup := m.duplicates[i]

		// Selection indicator
		isSelected := i == selectedIdx
		prefix := "  "
		if isSelected {
			prefix = "▸ "
		}

		// Issue number and similarity
		simScore := dup.Score
		var simStyle lipgloss.Style
		if simScore > 0.7 {
			simStyle = similarityHighStyle
		} else if simScore > 0.4 {
			simStyle = similarityMedStyle
		} else {
			simStyle = similarityLowStyle
		}

		// State icon
		stateIcon := "●"
		if dup.Issue.State == "closed" || dup.Issue.State == "CLOSED" {
			stateIcon = "✗"
		}

		// Build the line
		line := fmt.Sprintf("%s%s #%d", prefix, stateIcon, dup.Issue.Number)
		content.WriteString(line)
		content.WriteString(" ")
		content.WriteString(simStyle.Render(dup.MatchScore))
		content.WriteString("\n")

		// Title (truncated)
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

		// Labels (condensed) - only show for selected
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

	// Show scroll indicator if not at bottom
	remaining := len(m.duplicates) - endIdx
	if remaining > 0 {
		content.WriteString("\n")
		content.WriteString(metaStyle.Render(fmt.Sprintf("  ↓ %d more below", remaining)))
	}

	// Use consistent panel height (panelHeight already calculated above)
	return panelBorderStyle.Width(width).Height(panelHeight).Render(content.String())
}

// renderExpandedDuplicatePanel renders a detailed view of the selected duplicate with scrolling
func (m *Model) renderExpandedDuplicatePanel(width int) string {
	if m.expandedDuplicate == nil {
		return ""
	}

	// Use the viewport's view which contains the scrollable content
	viewportContent := m.expandedViewport.View()

	// Calculate available height for viewport (panel height minus border/padding)
	panelHeight := m.height - 10 // Account for header, status bar, action hints, etc.
	if panelHeight < 10 {
		panelHeight = 10
	}

	// Show scroll indicator if content is scrollable
	scrollInfo := ""
	if m.expandedViewport.TotalLineCount() > m.expandedViewport.VisibleLineCount() {
		scrollPercent := m.expandedViewport.ScrollPercent() * 100
		scrollInfo = metaStyle.Render(fmt.Sprintf(" [%.0f%%]", scrollPercent))
	}

	// Build the panel with header
	var panel strings.Builder
	dup := m.expandedDuplicate

	// Focus indicator (expanded view is always on right side)
	focusIndicator := ""
	if !m.leftPanelFocused {
		focusIndicator = " ◀"
	}

	// Title with similarity score
	var simStyle lipgloss.Style
	if dup.Score > 0.7 {
		simStyle = similarityHighStyle
	} else if dup.Score > 0.4 {
		simStyle = similarityMedStyle
	} else {
		simStyle = similarityLowStyle
	}

	title := panelTitleStyle.Render(fmt.Sprintf("Duplicate #%d", dup.Issue.Number))
	panel.WriteString(title)
	panel.WriteString("  ")
	panel.WriteString(simStyle.Render(dup.MatchScore))
	panel.WriteString(scrollInfo)
	panel.WriteString(focusIndicator)
	panel.WriteString("\n")

	// Add the scrollable viewport content
	panel.WriteString(viewportContent)

	// Apply panel border
	return panelBorderStyle.Width(width).Render(panel.String())
}

// buildExpandedDuplicateContent generates the full content for the expanded duplicate view
func (m *Model) buildExpandedDuplicateContent(width int) string {
	if m.expandedDuplicate == nil {
		return ""
	}

	dup := m.expandedDuplicate
	issue := &dup.Issue
	var content strings.Builder

	// Issue title (full, wrapped)
	issueTitle := wrapText(issue.Title, width-4)
	content.WriteString(lipgloss.NewStyle().Bold(true).Render(issueTitle))
	content.WriteString("\n\n")

	// State badge
	if issue.State == "open" || issue.State == "OPEN" {
		content.WriteString(openLabelStyle.Render("● OPEN"))
	} else {
		content.WriteString(closedLabelStyle.Render("✗ CLOSED"))
	}
	content.WriteString("\n\n")

	// Labels (show all)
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

	// Metadata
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

	// Full body (rendered as markdown)
	content.WriteString(metaStyle.Render("Description:"))
	content.WriteString("\n")
	if issue.Body != "" {
		bodyRendered := m.renderMarkdown(issue.Body, width-4)
		content.WriteString(bodyRendered)
	} else {
		content.WriteString(metaStyle.Render("(No description)"))
	}

	// Comments section
	if issue.Comments != "" {
		content.WriteString("\n\n")
		content.WriteString(metaStyle.Render(fmt.Sprintf("Comments (%d):", issue.CommentCount)))
		content.WriteString("\n")
		commentsRendered := m.renderMarkdown(issue.Comments, width-4)
		content.WriteString(commentsRendered)
	}

	return content.String()
}

// wrapText wraps text to the specified width
func wrapText(text string, width int) string {
	if width <= 0 {
		return text
	}

	var result strings.Builder
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if i > 0 {
			result.WriteString("\n")
		}

		// Simple word wrapping
		words := strings.Fields(line)
		lineLen := 0
		for j, word := range words {
			wordLen := len(word)
			if lineLen+wordLen+1 > width && lineLen > 0 {
				result.WriteString("\n")
				lineLen = 0
			}
			if j > 0 && lineLen > 0 {
				result.WriteString(" ")
				lineLen++
			}
			result.WriteString(word)
			lineLen += wordLen
		}
	}

	return result.String()
}

// getMarkdownRenderer returns a cached markdown renderer, creating or updating it if needed.
// The renderer is cached and reused as long as the width doesn't change significantly.
func (m *Model) getMarkdownRenderer(width int) *glamour.TermRenderer {
	// Ensure minimum width for glamour
	if width < 20 {
		width = 20
	}

	// Reuse cached renderer if width is close enough (within 10 chars)
	// This avoids recreating the renderer for minor width changes
	if m.mdRenderer != nil && abs(m.mdRendererWidth-width) < 10 {
		return m.mdRenderer
	}

	// Create new renderer with the specified width
	r, err := glamour.NewTermRenderer(
		glamour.WithAutoStyle(),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		log.Printf("getMarkdownRenderer: failed to create renderer: %v", err)
		return nil
	}

	// Cache the renderer
	m.mdRenderer = r
	m.mdRendererWidth = width
	return r
}

// renderMarkdown renders markdown content using the cached glamour renderer.
// Falls back to plain text wrapping if glamour fails.
func (m *Model) renderMarkdown(content string, width int) string {
	if content == "" {
		return ""
	}

	r := m.getMarkdownRenderer(width)
	if r == nil {
		// Fall back to plain text wrapping
		return wrapText(content, width)
	}

	rendered, err := r.Render(content)
	if err != nil {
		// Fall back to plain text wrapping
		return wrapText(content, width)
	}

	// Trim trailing whitespace that glamour adds
	return strings.TrimSpace(rendered)
}

// abs returns the absolute value of an integer
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// extractDigits extracts all digits from a string.
// Handles common formats like "#123", "123", "issue #123", URLs with issue numbers, etc.
func extractDigits(s string) string {
	var digits strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	return digits.String()
}

// helpView shows the help screen
func (m *Model) helpView() string {
	var content strings.Builder

	content.WriteString(headerStyle.Render("gh-ddupes - Keybindings"))
	content.WriteString("\n\n")

	bindings := []struct {
		Key    string
		Action string
	}{
		{"Navigation", ""},
		{"↑/↓ or j/k", "Navigate list"},
		{"gg", "Go to top"},
		{"G", "Go to bottom"},
		{"ctrl+g", "Toggle top/bottom"},
		{"ctrl+d", "Page down"},
		{"ctrl+u", "Page up"},
		{"#", "Jump to issue by number (paste supported)"},
		{"", ""},
		{"Filtering", ""},
		{"Tab", "Cycle filter (all/open/closed)"},
		{"/", "Search/filter issues"},
		{"", ""},
		{"Actions", ""},
		{"Enter", "Find duplicates / Expand duplicate details"},
		{"o", "Open issue in browser"},
		{"y", "Copy issue URL to clipboard"},
		{"", ""},
		{"Duplicate Actions (in duplicates view)", ""},
		{"Tab", "Switch focus between left/right panels"},
		{"b", "Toggle sidebar (source issue panel)"},
		{"Enter", "Expand/collapse duplicate details"},
		{"↑/↓ or j/k", "Scroll in focused panel"},
		{"d", "Mark selected as duplicate (add label)"},
		{"C", "Add comment linking to source issue"},
		{"x", "Close selected duplicate issue"},
		{"", ""},
		{"Refresh", ""},
		{"r", "Refresh open issues (background)"},
		{"R", "Full refresh of all issues (background)"},
		{"c", "Clear cache and rebuild"},
		{"", ""},
		{"Other", ""},
		{"esc", "Go back / Cancel selection"},
		{"?", "Show this help"},
		{"q / ctrl+c", "Quit"},
	}

	for _, b := range bindings {
		if b.Key == "" && b.Action == "" {
			content.WriteString("\n")
		} else if b.Action == "" {
			// Section header
			content.WriteString(fmt.Sprintf("  %s\n", lipgloss.NewStyle().Bold(true).Render(b.Key)))
		} else {
			content.WriteString(fmt.Sprintf("    %-15s  %s\n", b.Key, b.Action))
		}
	}

	content.WriteString("\n")
	content.WriteString(statusStyle.Render(m.statusBar()))

	return helpStyle.Render(content.String())
}

// statusBar returns the status bar content
func (m *Model) statusBar() string {
	var parts []string

	// Always show repo info first
	parts = append(parts, fmt.Sprintf("%s/%s", m.owner, m.repo))

	// Show issue counts with current filter highlighted
	if m.openCount > 0 || m.closedCount > 0 {
		countStr := fmt.Sprintf("%s open · %s closed",
			formatNumber(m.openCount), formatNumber(m.closedCount))
		if m.filterMode == FilterOpen {
			countStr = fmt.Sprintf("[%s open] · %s closed",
				formatNumber(m.openCount), formatNumber(m.closedCount))
		} else if m.filterMode == FilterClosed {
			countStr = fmt.Sprintf("%s open · [%s closed]",
				formatNumber(m.openCount), formatNumber(m.closedCount))
		} else if m.filterMode == FilterAll {
			countStr = fmt.Sprintf("[%s open · %s closed]",
				formatNumber(m.openCount), formatNumber(m.closedCount))
		}
		parts = append(parts, countStr)
	}

	// Show loading/indexing progress
	if m.isIndexing {
		if m.indexTotal > 0 {
			parts = append(parts, fmt.Sprintf("%s Loading: %d/%d",
				m.spinner.View(), m.indexProgress, m.indexTotal))
		} else {
			parts = append(parts, fmt.Sprintf("%s Loading: %d issues",
				m.spinner.View(), m.indexProgress))
		}
	}

	// Show pending update indicator
	if m.hasPendingUpdate && !m.isIndexing && !m.isRefreshing {
		parts = append(parts, toastWarningStyle.Render("New issues available (Esc to refresh)"))
	}

	// Show refresh progress
	if m.isRefreshing {
		if m.refreshTotal > 0 {
			parts = append(parts, fmt.Sprintf("%s Refreshing: %d/%d",
				m.spinner.View(), m.refreshProgress, m.refreshTotal))
		} else {
			parts = append(parts, fmt.Sprintf("%s Refreshing...",
				m.spinner.View()))
		}
	}

	// Show semantic search status
	if m.semanticEnabled && m.semanticProvider != "" {
		if m.isEmbedding {
			if m.semanticTotal > 0 {
				parts = append(parts, fmt.Sprintf("%s Embedding: %d/%d",
					m.spinner.View(), m.semanticProgress, m.semanticTotal))
			} else {
				parts = append(parts, fmt.Sprintf("%s Embedding...", m.spinner.View()))
			}
		} else {
			// Show provider name when ready
			semanticStyle := lipgloss.NewStyle().Foreground(th.SuccessText)
			parts = append(parts, semanticStyle.Render(fmt.Sprintf("⚡%s", m.semanticProvider)))
		}
	}

	// Show last refresh time (only if cache is complete and has valid timestamp)
	if m.cache != nil && m.cache.Exists() && m.cache.IsComplete() && !m.isRefreshing && !m.isIndexing {
		age := m.cache.LastRefreshAge()
		if age > 0 && age < 365*24*time.Hour { // Sanity check: less than a year
			parts = append(parts, fmt.Sprintf("Cache: %s ago", humanizeDuration(age)))
		}
	}

	// Show status message if recent (with styling based on type)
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

	// Add help hint
	parts = append(parts, "?:help")

	return strings.Join(parts, " | ")
}

// formatNumber formats a number with commas for readability
func formatNumber(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return fmt.Sprintf("%d,%03d", n/1000, n%1000)
}

// humanizeDuration returns a human-readable duration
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
