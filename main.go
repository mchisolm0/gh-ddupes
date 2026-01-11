package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/repository"
)

// GitHubIssue represents a document in our index
type GitHubIssue struct {
	Number   int      `json:"number"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Labels   []string `json:"labels"`
	State    string   `json:"state"`
	Comments string   `json:"comments"`
}

// CreateIndexMapping sets up field weights: title > labels > body/comments
func CreateIndexMapping() mapping.IndexMapping {
	issueMapping := bleve.NewDocumentMapping()

	// Title: high boost, keyword analyzer for exact-ish matching
	titleField := bleve.NewTextFieldMapping()
	titleField.Analyzer = "keyword"
	issueMapping.AddFieldMappingsAt("title", titleField)

	// Labels: medium boost
	labelsField := bleve.NewTextFieldMapping()
	labelsField.Analyzer = "standard"
	issueMapping.AddFieldMappingsAt("labels", labelsField)

	// Body & Comments: standard full-text
	bodyField := bleve.NewTextFieldMapping()
	bodyField.Analyzer = "standard"
	issueMapping.AddFieldMappingsAt("body", bodyField)
	issueMapping.AddFieldMappingsAt("comments", bodyField)

	// Store and index number and state for filtering
	issueMapping.AddFieldMappingsAt("number", bleve.NewNumericFieldMapping())
	stateField := bleve.NewKeywordFieldMapping()
	stateField.Index = true
	issueMapping.AddFieldMappingsAt("state", stateField)

	indexMapping := bleve.NewIndexMapping()
	indexMapping.AddDocumentMapping("issue", issueMapping)
	indexMapping.DefaultAnalyzer = "standard"

	return indexMapping
}

// BuildIndex creates or opens a Bleve index for the repo
func BuildIndex(owner, repo string) (bleve.Index, error) {
	indexPath := filepath.Join(os.TempDir(), fmt.Sprintf("gh-dupes-%s-%s.bleve", owner, repo))
	log.Printf("Index path: %s", indexPath)

	// Try to open existing index
	if index, err := bleve.Open(indexPath); err == nil {
		log.Println("Using existing index")
		return index, nil
	}
	log.Println("Creating new index...")

	// Create new index
	os.RemoveAll(indexPath) // Clean slate

	mapping := CreateIndexMapping()
	index, err := bleve.New(indexPath, mapping)
	if err != nil {
		return nil, fmt.Errorf("creating index: %w", err)
	}

	log.Println("Fetching issues from GitHub API...")
	// Use a request timeout to avoid hanging indefinitely on slow or stalled
	// network calls. The default REST client has no timeout which can cause
	// the TUI to appear to spin forever if a request blocks.
	client, err := api.NewRESTClient(api.ClientOptions{Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}

	page := 1
	perPage := 100
	batch := index.NewBatch()
	batchSize := 0

	for {
		var apiIssues []struct {
			Number   int    `json:"number"`
			Title    string `json:"title"`
			Body     string `json:"body"`
			State    string `json:"state"`
			Comments int    `json:"comments"`
			Labels   []struct {
				Name string `json:"name"`
			} `json:"labels"`
		}

		endpoint := fmt.Sprintf("repos/%s/%s/issues?page=%d&per_page=%d&state=all", owner, repo, page, perPage)
		log.Printf("Fetching: %s", endpoint)
		resp, err := client.Request("GET", endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("fetching issues: %w", err)
		}

		if err := json.NewDecoder(resp.Body).Decode(&apiIssues); err != nil {
			return nil, err
		}
		resp.Body.Close()

		log.Printf("Got %d issues on page %d", len(apiIssues), page)

		if len(apiIssues) == 0 {
			break
		}

		for _, apiIssue := range apiIssues {
			// Convert labels
			labels := make([]string, len(apiIssue.Labels))
			for i, l := range apiIssue.Labels {
				labels[i] = l.Name
			}

			issue := GitHubIssue{
				Number: apiIssue.Number,
				Title:  apiIssue.Title,
				Body:   apiIssue.Body,
				Labels: labels,
				State:  apiIssue.State,
			}

			// Fetch comments if they exist
			if apiIssue.Comments > 0 {
				log.Printf("Fetching comments for issue #%d...", apiIssue.Number)
				var comments []struct{ Body string }
				commentsEndpoint := fmt.Sprintf("repos/%s/%s/issues/%d/comments?per_page=100", owner, repo, apiIssue.Number)
				if resp, err := client.Request("GET", commentsEndpoint, nil); err == nil {
					json.NewDecoder(resp.Body).Decode(&comments)
					resp.Body.Close()

					bodies := make([]string, len(comments))
					for i, c := range comments {
						bodies[i] = c.Body
					}
					issue.Comments = strings.Join(bodies, "\n\n---\n\n")
				}
			}

			// Use issue number as document ID (string)
			batch.Index(fmt.Sprintf("%d", issue.Number), issue)
			batchSize++

			// Flush batch every 500 docs
			if batchSize >= 500 {
				log.Printf("Flushing batch (size: %d)...", batchSize)
				if err := index.Batch(batch); err != nil {
					return nil, err
				}
				batch = index.NewBatch()
				batchSize = 0
			}
		}

		page++
	}

	// Flush remaining
	if batchSize > 0 {
		log.Printf("Flushing final batch (size: %d)...", batchSize)
		if err := index.Batch(batch); err != nil {
			return nil, err
		}
	}
	docCount, err := index.DocCount()
	if err != nil {
		log.Printf("Warning: could not get doc count: %v", err)
	} else {
		log.Printf("Indexed %d issues", docCount)
	}
	return index, nil
}

// DuplicateResult wraps a potential duplicate with similarity info
type DuplicateResult struct {
	Issue      GitHubIssue
	Score      float64
	MatchScore string // Formatted similarity percentage
}

// FindDuplicates finds issues similar to the given issue number
func FindDuplicates(index bleve.Index, issueNumber string, limit int) ([]DuplicateResult, error) {
	// MoreLikeThis query using query string syntax
	// Boost title (3x) and labels (2x) at query time
	mltQueryStr := fmt.Sprintf("_id:%s~1", issueNumber)
	mltQuery := bleve.NewQueryStringQuery(mltQueryStr)

	searchReq := bleve.NewSearchRequest(mltQuery)
	searchReq.Size = limit
	searchReq.Fields = []string{"*"}

	results, err := index.Search(searchReq)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	var duplicates []DuplicateResult
	maxScore := results.MaxScore

	for _, hit := range results.Hits {
		// Skip the source issue itself
		if hit.ID == issueNumber {
			continue
		}

		issue := GitHubIssue{
			Number: int(hit.Fields["number"].(float64)),
			Title:  hit.Fields["title"].(string),
			Body:   hit.Fields["body"].(string),
			State:  hit.Fields["state"].(string),
		}

		// Reconstruct labels
		if labels, ok := hit.Fields["labels"].([]interface{}); ok {
			for _, l := range labels {
				issue.Labels = append(issue.Labels, l.(string))
			}
		}

		// Calculate normalized similarity score (0-100%)
		similarity := 0.0
		if maxScore > 0 {
			similarity = (hit.Score / maxScore) * 100
		}

		duplicates = append(duplicates, DuplicateResult{
			Issue:      issue,
			Score:      hit.Score,
			MatchScore: fmt.Sprintf("%.1f%%", similarity),
		})
	}

	return duplicates, nil
}

// UI Types
type screen int

const (
	loadingScreen screen = iota
	selectIssueScreen
	showDuplicatesScreen
)

type model struct {
	currentScreen screen
	index         bleve.Index
	owner         string
	repo          string

	// Issue selection
	issueList list.Model

	// Duplicates view
	selectedIssue *GitHubIssue
	duplicates    []DuplicateResult
	resultsList   list.Model

	// UI state
	spinner spinner.Model
	err     error
}

// issueItem for selection list
type issueItem struct {
	issue GitHubIssue
}

func (i issueItem) Title() string {
	labels := ""
	if len(i.issue.Labels) > 0 {
		labels = fmt.Sprintf(" [%s]", strings.Join(i.issue.Labels, ", "))
	}
	return fmt.Sprintf("#%d - %s%s", i.issue.Number, i.issue.Title, labels)
}

func (i issueItem) Description() string {
	preview := i.issue.Body
	if len(preview) > 120 {
		preview = preview[:120] + "..."
	}
	return preview
}

func (i issueItem) FilterValue() string {
	return i.issue.Title
}

// duplicateItem for results list
type duplicateItem struct {
	result DuplicateResult
}

func (d duplicateItem) Title() string {
	return fmt.Sprintf("#%d - %s (Similarity: %s)",
		d.result.Issue.Number,
		d.result.Issue.Title,
		d.result.MatchScore)
}

func (d duplicateItem) Description() string {
	labels := ""
	if len(d.result.Issue.Labels) > 0 {
		labels = fmt.Sprintf("Labels: %s | ", strings.Join(d.result.Issue.Labels, ", "))
	}
	preview := d.result.Issue.Body
	if len(preview) > 100 {
		preview = preview[:100] + "..."
	}
	return fmt.Sprintf("%sState: %s\n%s", labels, d.result.Issue.State, preview)
}

func (d duplicateItem) FilterValue() string {
	return d.result.Issue.Title
}

// Messages
type (
	indexLoadedMsg  struct{ index bleve.Index }
	recentIssuesMsg struct{ items []list.Item }
	duplicatesMsg   struct{ duplicates []DuplicateResult }
)

func NewModel() (*model, tea.Cmd) {
	// Get current repo from git context
	repo, err := repository.Current()
	if err != nil {
		return nil, func() tea.Msg { return fmt.Errorf("not in a git repo: %w", err) }
	}

	m := &model{
		owner:         repo.Owner,
		repo:          repo.Name,
		currentScreen: loadingScreen,
		spinner:       spinner.New(spinner.WithSpinner(spinner.Dot)),
	}

	return m, m.loadIndex()
}

func (m *model) loadIndex() tea.Cmd {
	return func() tea.Msg {
		idx, err := BuildIndex(m.owner, m.repo)
		if err != nil {
			return err
		}
		return indexLoadedMsg{index: idx}
	}
}

func (m *model) loadRecentIssues() tea.Cmd {
	return func() tea.Msg {
		log.Println("loadRecentIssues: Starting search...")

		// Use MatchAllQuery instead of QueryStringQuery which may fail on unindexed fields
		query := bleve.NewMatchAllQuery()
		search := bleve.NewSearchRequest(query)
		search.Size = 100 // Get more to filter from
		search.Fields = []string{"*"}

		log.Println("loadRecentIssues: Executing search...")
		results, err := m.index.Search(search)
		if err != nil {
			log.Printf("loadRecentIssues: Search error: %v", err)
			return err
		}

		log.Printf("loadRecentIssues: Got %d hits", len(results.Hits))

		// Filter to only open issues and sort by number descending
		var openIssues []GitHubIssue
		for _, hit := range results.Hits {
			issue := GitHubIssue{
				Number: int(hit.Fields["number"].(float64)),
				Title:  hit.Fields["title"].(string),
				Body:   hit.Fields["body"].(string),
				State:  hit.Fields["state"].(string),
			}
			if labels, ok := hit.Fields["labels"].([]interface{}); ok {
				for _, l := range labels {
					issue.Labels = append(issue.Labels, l.(string))
				}
			}
			if issue.State == "open" {
				openIssues = append(openIssues, issue)
			}
		}

		// Sort by number descending (newest first)
		sort.Slice(openIssues, func(i, j int) bool {
			return openIssues[i].Number > openIssues[j].Number
		})

		// Limit to 50
		if len(openIssues) > 50 {
			openIssues = openIssues[:50]
		}

		items := make([]list.Item, len(openIssues))
		for i, issue := range openIssues {
			items[i] = issueItem{issue: issue}
		}

		log.Printf("loadRecentIssues: Created %d items for list", len(items))

		m.issueList = list.New(items, list.NewDefaultDelegate(), 80, 30)
		// Set an explicit status bar name so empty-state messages are meaningful
		// (e.g. "No issues" rather than "No .").
		m.issueList.SetStatusBarItemName("issue", "issues")
		m.issueList.Title = fmt.Sprintf("Select an issue from %s/%s", m.owner, m.repo)

		log.Println("loadRecentIssues: Sending recentIssuesMsg")
		return recentIssuesMsg{}
	}
}

func (m *model) findDuplicates(issueNumber int) tea.Cmd {
	return func() tea.Msg {
		dups, err := FindDuplicates(m.index, fmt.Sprintf("%d", issueNumber), 20)
		if err != nil {
			return err
		}
		return duplicatesMsg{duplicates: dups}
	}
}

func (m model) Init() tea.Cmd {
	// Start spinner ticking and begin loading the index immediately so
	// the loading screen advances and the index build begins when the
	// TUI starts.
	return tea.Batch(m.spinner.Tick, m.loadIndex())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		}

	case error:
		m.err = msg
		return m, tea.Quit

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case indexLoadedMsg:
		m.index = msg.index
		return m, m.loadRecentIssues()

	case recentIssuesMsg:
		m.currentScreen = selectIssueScreen
		return m, nil

	case duplicatesMsg:
		m.duplicates = msg.duplicates
		items := make([]list.Item, len(m.duplicates))
		for i, d := range m.duplicates {
			items[i] = duplicateItem{result: d}
		}
		m.resultsList = list.New(items, list.NewDefaultDelegate(), 80, 30)
		// Make empty-state text meaningful for duplicates lists as well.
		m.resultsList.SetStatusBarItemName("duplicate", "duplicates")
		m.resultsList.Title = fmt.Sprintf("Possible duplicates for #%d: %s",
			m.selectedIssue.Number, m.selectedIssue.Title)
		m.currentScreen = showDuplicatesScreen
		return m, nil
	}

	// Handle screen-specific updates
	switch m.currentScreen {
	case selectIssueScreen:
		var cmd tea.Cmd
		m.issueList, cmd = m.issueList.Update(msg)

		// Check for selection
		if key, ok := msg.(tea.KeyMsg); ok && key.String() == "enter" {
			if item, ok := m.issueList.SelectedItem().(issueItem); ok {
				m.selectedIssue = &item.issue
				m.currentScreen = loadingScreen
				return m, tea.Batch(m.spinner.Tick, m.findDuplicates(item.issue.Number))
			}
		}
		return m, cmd

	case showDuplicatesScreen:
		var cmd tea.Cmd
		m.resultsList, cmd = m.resultsList.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m model) View() string {
	if m.err != nil {
		return fmt.Sprintf("Error: %v\n", m.err)
	}

	switch m.currentScreen {
	case loadingScreen:
		return fmt.Sprintf("\n%s Loading issues and building index...\n", m.spinner.View())

	case selectIssueScreen:
		// If there are no open issues indexed yet, show a clearer message
		// instead of the generic list empty-state (which could render as
		// \"No .\" if the item name were empty).
		if len(m.issueList.VisibleItems()) == 0 {
			return lipgloss.NewStyle().
				Margin(1, 2).
				Render(fmt.Sprintf("No open issues found for %s/%s", m.owner, m.repo))
		}
		return lipgloss.NewStyle().
			Margin(1, 2).
			Render(m.issueList.View())

	case showDuplicatesScreen:
		if len(m.duplicates) == 0 {
			return lipgloss.NewStyle().
				Margin(1, 2).
				Render(fmt.Sprintf("No duplicates found for #%d", m.selectedIssue.Number))
		}

		// Show selected issue header + results
		header := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("12")).
			Margin(1, 2, 0, 2).
			Render(fmt.Sprintf("Selected Issue: #%d - %s\n",
				m.selectedIssue.Number, m.selectedIssue.Title))

		return header + lipgloss.NewStyle().
			Margin(0, 2).
			Render(m.resultsList.View())
	}

	return ""
}

func main() {
	// Enable debug logging
	logFile, _ := os.Create("/tmp/gh-dupes.log")
	defer logFile.Close()
	log.SetOutput(logFile)

	m, cmd := NewModel()
	if m == nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", cmd())
		os.Exit(1)
	}

	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
