package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
	"github.com/blevesearch/bleve/v2/search/query"
)

// Text preprocessing regular expressions (compiled once for performance)
var (
	// HTML/XML tags: <tag>, </tag>, <tag attr="value">
	htmlTagRegex = regexp.MustCompile(`<[^>]+>`)
	// Markdown images: ![alt](url)
	markdownImageRegex = regexp.MustCompile(`!\[[^\]]*\]\([^)]+\)`)
	// Markdown links: [text](url) - extract text, remove URL
	markdownLinkRegex = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	// URLs: http(s)://...
	urlRegex = regexp.MustCompile(`https?://[^\s\)]+`)
	// Code blocks: ```...``` (multiline)
	codeBlockRegex = regexp.MustCompile("(?s)```[^`]*```")
	// Inline code: `...`
	inlineCodeRegex = regexp.MustCompile("`[^`]+`")
	// Multiple whitespace
	multiSpaceRegex = regexp.MustCompile(`\s+`)
	// Tag terms extraction: <think>, </think>, [THINK], etc.
	tagTermRegex = regexp.MustCompile(`</?(\w+)>|\[(\w+)\]`)
)

// preprocessText cleans text for better duplicate matching
// Removes HTML tags, URLs, code blocks, and normalizes whitespace
func preprocessText(text string) string {
	// Remove code blocks first (they can contain other patterns)
	text = codeBlockRegex.ReplaceAllString(text, " ")
	text = inlineCodeRegex.ReplaceAllString(text, " ")

	// Remove markdown images
	text = markdownImageRegex.ReplaceAllString(text, " ")

	// Convert markdown links to just text
	text = markdownLinkRegex.ReplaceAllString(text, "$1")

	// Remove URLs
	text = urlRegex.ReplaceAllString(text, " ")

	// Remove HTML tags (but extract terms first - done separately)
	text = htmlTagRegex.ReplaceAllString(text, " ")

	// Normalize whitespace
	text = multiSpaceRegex.ReplaceAllString(text, " ")
	text = strings.TrimSpace(text)

	return text
}

// extractTagTerms extracts meaningful terms from HTML-like tags
// Examples: <think> -> "think", </thinking> -> "thinking", [THINK] -> "think"
func extractTagTerms(text string) []string {
	matches := tagTermRegex.FindAllStringSubmatch(text, -1)
	seen := make(map[string]bool)
	var terms []string

	for _, match := range matches {
		// match[1] is from <tag> pattern, match[2] is from [TAG] pattern
		term := match[1]
		if term == "" {
			term = match[2]
		}
		if term != "" {
			term = strings.ToLower(term)
			if !seen[term] {
				seen[term] = true
				terms = append(terms, term)
			}
		}
	}

	return terms
}

// labelMatchScore calculates similarity between two sets of labels
// Returns a score from 0.0 to 1.0+ based on matches
func labelMatchScore(sourceLabels, targetLabels []string) float64 {
	if len(sourceLabels) == 0 || len(targetLabels) == 0 {
		return 0.0
	}

	score := 0.0
	for _, source := range sourceLabels {
		sourceLower := strings.ToLower(source)
		for _, target := range targetLabels {
			targetLower := strings.ToLower(target)

			if sourceLower == targetLower {
				score += 1.0 // Exact match
			} else if isHierarchicalMatch(sourceLower, targetLower) {
				score += 0.7 // Hierarchical match (e.g., "area:ai" matches "area:ai/lmstudio")
			} else if sharePrefix(sourceLower, targetLower) {
				score += 0.3 // Same category prefix (e.g., "area:ai" and "area:editor")
			}
		}
	}

	// Normalize by the number of source labels
	return score / float64(len(sourceLabels))
}

// isHierarchicalMatch checks if labels are hierarchically related
// "area:ai/lmstudio" matches "area:ai" (child matches parent)
// "area:ai" matches "area:ai/lmstudio" (parent matches child)
func isHierarchicalMatch(a, b string) bool {
	return strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// sharePrefix checks if two labels share a common category prefix
// "area:ai" and "area:editor" both have "area:" prefix
func sharePrefix(a, b string) bool {
	// Find the colon prefix
	aIdx := strings.Index(a, ":")
	bIdx := strings.Index(b, ":")

	if aIdx == -1 || bIdx == -1 {
		return false
	}

	return a[:aIdx] == b[:bIdx]
}

// Indexer manages the Bleve search index
type Indexer struct {
	index     bleve.Index
	indexPath string
	owner     string
	repo      string
	mu        sync.RWMutex
	docCount  int
	isOpen    bool
}

// NewIndexer creates a new indexer for the given repo
func NewIndexer(owner, repo, indexPath string) (*Indexer, error) {
	// Ensure parent directory exists
	if err := os.MkdirAll(filepath.Dir(indexPath), 0755); err != nil {
		return nil, fmt.Errorf("creating index directory: %w", err)
	}

	indexer := &Indexer{
		owner:     owner,
		repo:      repo,
		indexPath: indexPath,
	}

	// Try to open existing index
	if _, err := os.Stat(indexPath); err == nil {
		log.Printf("Opening existing index: %s", indexPath)
		index, err := bleve.Open(indexPath)
		if err == nil {
			indexer.index = index
			indexer.isOpen = true
			docCount, _ := index.DocCount()
			indexer.docCount = int(docCount)
			return indexer, nil
		}
		log.Printf("Could not open existing index: %v, creating new one", err)
	}

	// Create new index
	log.Printf("Creating new index: %s", indexPath)
	mapping := CreateIndexMapping()
	index, err := bleve.New(indexPath, mapping)
	if err != nil {
		return nil, fmt.Errorf("creating index: %w", err)
	}

	indexer.index = index
	indexer.isOpen = true
	indexer.docCount = 0
	return indexer, nil
}

// CreateIndexMapping sets up field weights: title > labels > body/comments
func CreateIndexMapping() mapping.IndexMapping {
	issueMapping := bleve.NewDocumentMapping()

	// Title: standard analyzer for tokenized matching (not keyword which treats entire title as one token)
	titleField := bleve.NewTextFieldMapping()
	titleField.Analyzer = "standard"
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

// Index indexes a batch of issues
func (i *Indexer) Index(issues []GitHubIssue) error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if !i.isOpen {
		return fmt.Errorf("index is not open")
	}

	batch := i.index.NewBatch()
	batchSize := 0

	for _, issue := range issues {
		docID := fmt.Sprintf("%d", issue.Number)
		if err := batch.Index(docID, issue); err != nil {
			return fmt.Errorf("indexing issue #%d: %w", issue.Number, err)
		}
		batchSize++

		// Flush batch every 500 docs
		if batchSize >= 500 {
			if err := i.index.Batch(batch); err != nil {
				return fmt.Errorf("flushing batch: %w", err)
			}
			batch = i.index.NewBatch()
			batchSize = 0
		}
	}

	// Flush remaining
	if batchSize > 0 {
		if err := i.index.Batch(batch); err != nil {
			return fmt.Errorf("flushing final batch: %w", err)
		}
	}

	i.docCount += len(issues)
	log.Printf("Indexed %d issues (total: %d)", len(issues), i.docCount)
	return nil
}

// IndexSingle indexes a single issue
func (i *Indexer) IndexSingle(issue GitHubIssue) error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if !i.isOpen {
		return fmt.Errorf("index is not open")
	}

	docID := fmt.Sprintf("%d", issue.Number)
	if err := i.index.Index(docID, issue); err != nil {
		return fmt.Errorf("indexing issue #%d: %w", issue.Number, err)
	}

	i.docCount++
	return nil
}

// UpdateSingle updates a single issue in the index
func (i *Indexer) UpdateSingle(issue GitHubIssue) error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if !i.isOpen {
		return fmt.Errorf("index is not open")
	}

	docID := fmt.Sprintf("%d", issue.Number)
	batch := i.index.NewBatch()
	batch.Delete(docID) // Remove old version
	if err := batch.Index(docID, issue); err != nil {
		return fmt.Errorf("updating issue #%d: %w", issue.Number, err)
	}
	if err := i.index.Batch(batch); err != nil {
		return fmt.Errorf("batching update for issue #%d: %w", issue.Number, err)
	}

	return nil
}

// DocCount returns the number of indexed documents
func (i *Indexer) DocCount() int {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.docCount
}

// FindDuplicates finds issues similar to the given source issue
// Uses improved scoring with:
// - Preprocessed text (no HTML, URLs, code blocks)
// - Tag term extraction (<think> -> "think")
// - Label matching with hierarchical support
// - State bonus (closed issues rank higher as likely canonical references)
func (i *Indexer) FindDuplicates(source GitHubIssue, limit int) ([]DuplicateResult, error) {
	i.mu.RLock()
	defer i.mu.RUnlock()

	if !i.isOpen {
		return nil, fmt.Errorf("index is not open")
	}

	sourceID := fmt.Sprintf("%d", source.Number)

	// Preprocess title and body for better matching
	titleText := preprocessText(source.Title)
	bodyText := preprocessText(source.Body)

	// Extract meaningful terms from tags like <think>, [THINKING], etc.
	tagTerms := extractTagTerms(source.Title + " " + source.Body)

	// Build queries with proper boosting
	var queries []query.Query

	// Title query (highest weight - 3x boost)
	if titleText != "" {
		titleQuery := bleve.NewMatchQuery(titleText)
		titleQuery.SetField("title")
		titleQuery.SetBoost(3.0)
		queries = append(queries, titleQuery)
	}

	// Body query (standard weight)
	if bodyText != "" {
		bodyQuery := bleve.NewMatchQuery(bodyText)
		bodyQuery.SetField("body")
		bodyQuery.SetBoost(1.0)
		queries = append(queries, bodyQuery)
	}

	// Tag terms query (high weight - extracted terms like "think", "thinking")
	if len(tagTerms) > 0 {
		tagQuery := bleve.NewMatchQuery(strings.Join(tagTerms, " "))
		tagQuery.SetBoost(2.0)
		queries = append(queries, tagQuery)
	}

	// Label query (medium-high weight)
	if len(source.Labels) > 0 {
		labelQuery := bleve.NewMatchQuery(strings.Join(source.LabelNames(), " "))
		labelQuery.SetField("labels")
		labelQuery.SetBoost(1.5)
		queries = append(queries, labelQuery)
	}

	// Combine with disjunction (OR) - scoring rewards multiple field matches
	if len(queries) == 0 {
		return nil, fmt.Errorf("no searchable content in source issue")
	}
	disjunction := bleve.NewDisjunctionQuery(queries...)

	searchReq := bleve.NewSearchRequest(disjunction)
	searchReq.Size = limit * 2 // Fetch more to allow for re-ranking
	searchReq.Fields = []string{"*"}

	results, err := i.index.Search(searchReq)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	// Collect candidates with enhanced scoring
	type scoredResult struct {
		issue      GitHubIssue
		textScore  float64
		labelScore float64
		stateBonus float64
		finalScore float64
	}

	var candidates []scoredResult

	for _, hit := range results.Hits {
		// Skip the source issue itself
		if hit.ID == sourceID {
			continue
		}

		// Safely extract fields with type checking
		number := 0
		if n, ok := hit.Fields["number"].(float64); ok {
			number = int(n)
		}

		title := ""
		if t, ok := hit.Fields["title"].(string); ok {
			title = t
		}

		body := ""
		if b, ok := hit.Fields["body"].(string); ok {
			body = b
		}

		state := ""
		if s, ok := hit.Fields["state"].(string); ok {
			state = s
		}

		issue := GitHubIssue{
			Number: number,
			Title:  title,
			Body:   body,
			State:  state,
		}

		// Reconstruct labels (note: colors not available from Bleve index)
		if labels, ok := hit.Fields["labels"].([]interface{}); ok {
			for _, l := range labels {
				if labelStr, ok := l.(string); ok {
					issue.Labels = append(issue.Labels, Label{Name: labelStr})
				}
			}
		}

		// Calculate enhanced scoring
		textScore := hit.Score

		// Label matching score (hierarchical support)
		labelScore := labelMatchScore(source.LabelNames(), issue.LabelNames())

		// State bonus: closed issues get boost (likely canonical/resolved references)
		stateBonus := 0.0
		if strings.ToLower(state) == "closed" {
			stateBonus = 0.1 // 10% proportional bonus
		}

		// Combined score:
		// - 60% from text similarity (Bleve score)
		// - 30% from label matching
		// - 10% state bonus (proportional to text score)
		finalScore := (textScore * 0.7) + (labelScore * textScore * 0.2) + (stateBonus * textScore)

		candidates = append(candidates, scoredResult{
			issue:      issue,
			textScore:  textScore,
			labelScore: labelScore,
			stateBonus: stateBonus,
			finalScore: finalScore,
		})
	}

	// Sort by final score (descending)
	for i := 0; i < len(candidates)-1; i++ {
		for j := i + 1; j < len(candidates); j++ {
			if candidates[j].finalScore > candidates[i].finalScore {
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
		}
	}

	// Find max score for normalization
	maxScore := 0.0
	for _, c := range candidates {
		if c.finalScore > maxScore {
			maxScore = c.finalScore
		}
	}

	// Build final results
	var duplicates []DuplicateResult
	for _, c := range candidates {
		// Calculate normalized similarity score (0-100%)
		similarity := 0.0
		if maxScore > 0 {
			similarity = (c.finalScore / maxScore) * 100
		}

		duplicates = append(duplicates, DuplicateResult{
			Issue:      c.issue,
			Score:      c.finalScore,
			MatchScore: fmt.Sprintf("%.1f%%", similarity),
		})

		// Limit results
		if len(duplicates) >= limit {
			break
		}
	}

	return duplicates, nil
}

// SearchAll returns all indexed issues (for populating the list)
func (i *Indexer) SearchAll(limit int) ([]GitHubIssue, error) {
	i.mu.RLock()
	defer i.mu.RUnlock()

	if !i.isOpen {
		return nil, fmt.Errorf("index is not open")
	}

	query := bleve.NewMatchAllQuery()
	search := bleve.NewSearchRequest(query)
	search.Size = limit
	search.Fields = []string{"*"}

	results, err := i.index.Search(search)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	var issues []GitHubIssue
	for _, hit := range results.Hits {
		// Safely extract fields with type checking to avoid panics
		number := 0
		if n, ok := hit.Fields["number"].(float64); ok {
			number = int(n)
		}

		title := ""
		if t, ok := hit.Fields["title"].(string); ok {
			title = t
		}

		body := ""
		if b, ok := hit.Fields["body"].(string); ok {
			body = b
		}

		state := ""
		if s, ok := hit.Fields["state"].(string); ok {
			state = s
		}

		issue := GitHubIssue{
			Number: number,
			Title:  title,
			Body:   body,
			State:  state,
		}

		if labels, ok := hit.Fields["labels"].([]interface{}); ok {
			for _, l := range labels {
				if labelStr, ok := l.(string); ok {
					issue.Labels = append(issue.Labels, Label{Name: labelStr})
				}
			}
		}
		issues = append(issues, issue)
	}

	return issues, nil
}

// SearchOpenIssues returns only open issues
func (i *Indexer) SearchOpenIssues(limit int) ([]GitHubIssue, error) {
	i.mu.RLock()
	defer i.mu.RUnlock()

	if !i.isOpen {
		return nil, fmt.Errorf("index is not open")
	}

	// More efficient query that filters for open issues in Bleve
	query := bleve.NewTermQuery("open")
	query.SetField("state")

	search := bleve.NewSearchRequest(query)
	search.Size = limit
	search.Fields = []string{"*"}
	search.SortBy([]string{"-number"}) // Higher number = newer issue

	results, err := i.index.Search(search)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	var issues []GitHubIssue
	for _, hit := range results.Hits {
		// Safely extract fields with type checking to avoid panics
		number := 0
		if n, ok := hit.Fields["number"].(float64); ok {
			number = int(n)
		}

		title := ""
		if t, ok := hit.Fields["title"].(string); ok {
			title = t
		}

		body := ""
		if b, ok := hit.Fields["body"].(string); ok {
			body = b
		}

		state := ""
		if s, ok := hit.Fields["state"].(string); ok {
			state = s
		}

		issue := GitHubIssue{
			Number: number,
			Title:  title,
			Body:   body,
			State:  state,
		}

		if labels, ok := hit.Fields["labels"].([]interface{}); ok {
			for _, l := range labels {
				if labelStr, ok := l.(string); ok {
					issue.Labels = append(issue.Labels, Label{Name: labelStr})
				}
			}
		}
		issues = append(issues, issue)
	}

	return issues, nil
}

// Close closes the index
func (i *Indexer) Close() error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if i.isOpen && i.index != nil {
		i.isOpen = false
		return i.index.Close()
	}
	return nil
}

// BackgroundIndexer handles progressive background indexing
type BackgroundIndexer struct {
	indexer    *Indexer
	client     *GitHubClient
	cache      *CacheManager
	batchSize  int
	progress   ProgressTracker
	wg         sync.WaitGroup
	cancelChan chan struct{}
	doneChan   chan struct{}
	mu         sync.RWMutex
	isRunning  bool
	cancelled  bool // protects against double-close of cancelChan
}

// ProgressTracker tracks indexing progress
type ProgressTracker struct {
	mu            sync.RWMutex
	Indexed       int
	Total         int
	NewIssues     int
	UpdatedIssues int
	IsComplete    bool
	LastUpdate    time.Time
}

// ProgressSnapshot is a point-in-time copy of progress without the mutex
type ProgressSnapshot struct {
	Indexed       int
	Total         int
	NewIssues     int
	UpdatedIssues int
	IsComplete    bool
	LastUpdate    time.Time
}

// NewBackgroundIndexer creates a new background indexer
func NewBackgroundIndexer(indexer *Indexer, client *GitHubClient, cache *CacheManager) *BackgroundIndexer {
	return &BackgroundIndexer{
		indexer:    indexer,
		client:     client,
		cache:      cache,
		batchSize:  100,
		cancelChan: make(chan struct{}),
		doneChan:   make(chan struct{}),
	}
}

// Progress returns a snapshot of the current progress
func (bi *BackgroundIndexer) Progress() ProgressSnapshot {
	bi.progress.mu.RLock()
	defer bi.progress.mu.RUnlock()
	return ProgressSnapshot{
		Indexed:       bi.progress.Indexed,
		Total:         bi.progress.Total,
		NewIssues:     bi.progress.NewIssues,
		UpdatedIssues: bi.progress.UpdatedIssues,
		IsComplete:    bi.progress.IsComplete,
		LastUpdate:    bi.progress.LastUpdate,
	}
}

// StartFullIndex starts a full background indexing of all issues
func (bi *BackgroundIndexer) StartFullIndex() (<-chan indexProgressMsg, error) {
	return bi.ResumeFullIndex("", 0)
}

// ResumeFullIndex resumes indexing from a saved cursor position
// If cursor is empty, starts from the beginning
func (bi *BackgroundIndexer) ResumeFullIndex(cursor string, startCount int) (<-chan indexProgressMsg, error) {
	log.Printf("BackgroundIndexer.ResumeFullIndex: Starting with cursor=%q, startCount=%d", cursor, startCount)
	bi.mu.Lock()
	if bi.isRunning {
		bi.mu.Unlock()
		log.Println("BackgroundIndexer.ResumeFullIndex: Already running")
		return nil, fmt.Errorf("indexing already in progress")
	}
	bi.isRunning = true
	// Reset cancel state for new operation
	if bi.cancelled {
		bi.cancelChan = make(chan struct{})
		bi.cancelled = false
	}
	bi.mu.Unlock()

	progressChan := make(chan indexProgressMsg, 10)

	// Initialize progress (resume from startCount if resuming)
	bi.progress.mu.Lock()
	bi.progress.Indexed = startCount
	bi.progress.Total = 0
	bi.progress.NewIssues = 0
	bi.progress.UpdatedIssues = 0
	bi.progress.IsComplete = false
	bi.progress.mu.Unlock()

	bi.wg.Add(1)
	go bi.runFullIndexFromCursor(progressChan, cursor, startCount)

	log.Println("BackgroundIndexer.ResumeFullIndex: Goroutine started, returning channel")
	return progressChan, nil
}

// runFullIndexFromCursor runs the full indexing goroutine, optionally resuming from a cursor
func (bi *BackgroundIndexer) runFullIndexFromCursor(progressChan chan<- indexProgressMsg, startCursor string, startCount int) {
	log.Printf("runFullIndexFromCursor: Starting goroutine with cursor=%q, startCount=%d", startCursor, startCount)
	defer bi.wg.Done()
	defer close(progressChan)
	defer func() {
		bi.mu.Lock()
		bi.isRunning = false
		bi.mu.Unlock()
		log.Println("runFullIndexFromCursor: Goroutine finished")
	}()

	// Get total issue count first
	log.Println("runFullIndexFromCursor: Getting issue count...")
	total, err := bi.client.GetIssueCount(bi.indexer.owner, bi.indexer.repo)
	if err != nil {
		log.Printf("runFullIndexFromCursor: Error getting issue count: %v", err)
		total = -1
	} else {
		log.Printf("runFullIndexFromCursor: Total issues: %d", total)
	}

	// Update progress with total
	bi.progress.mu.Lock()
	bi.progress.Total = total
	bi.progress.mu.Unlock()

	// Save total to metadata immediately (so we can detect incomplete indexing on restart)
	if total > 0 {
		metadata, _ := bi.cache.GetMetadata()
		if metadata == nil {
			metadata = &CacheMetadata{}
		}
		metadata.TotalIssues = total
		metadata.IsComplete = false // Mark as incomplete until finished
		bi.cache.SaveMetadata(metadata)
	}

	// If resuming, send initial progress update so UI shows current state
	if startCount > 0 {
		progressChan <- indexProgressMsg{
			Indexed: startCount,
			Total:   total,
			Done:    false,
		}
		log.Printf("runFullIndexFromCursor: Resuming from %d/%d issues", startCount, total)
	}

	cursor := startCursor
	first := bi.batchSize
	pageCount := startCount

	for {
		select {
		case <-bi.cancelChan:
			log.Println("Full indexing cancelled")
			return
		default:
		}

		// Fetch a page of issues
		log.Printf("runFullIndexFromCursor: Fetching page with cursor=%q, first=%d", cursor, first)
		response, err := bi.client.FetchIssues(bi.indexer.owner, bi.indexer.repo, cursor, first)
		if err != nil {
			log.Printf("runFullIndexFromCursor: Error fetching issues: %v", err)
			progressChan <- indexProgressMsg{Err: err}
			return
		}
		log.Printf("runFullIndexFromCursor: Got %d issues", len(response.Repository.Issues.Nodes))

		// Convert to internal format
		issues := make([]GitHubIssue, 0, len(response.Repository.Issues.Nodes))
		newCount := 0
		updatedCount := 0

		for _, gqlIssue := range response.Repository.Issues.Nodes {
			issue := ConvertToGitHubIssue(gqlIssue)
			issues = append(issues, issue)

			// Track new vs updated for first full index (simplified)
			pageCount++
			if pageCount <= total {
				newCount++
			}
		}

		// Index the batch
		if err := bi.indexer.Index(issues); err != nil {
			log.Printf("Error indexing batch: %v", err)
			progressChan <- indexProgressMsg{Err: err}
			return
		}

		// Save to cache using new BoltDB API (directly stores GitHubIssue)
		if err := bi.cache.UpdateIssues(issues); err != nil {
			log.Printf("Warning: Could not save to cache: %v", err)
		}

		// Update progress
		bi.progress.mu.Lock()
		bi.progress.Indexed += len(issues)
		bi.progress.NewIssues = newCount
		bi.progress.UpdatedIssues = updatedCount
		bi.progress.LastUpdate = time.Now()
		// Capture values while holding lock to avoid data race
		currentIndexed := bi.progress.Indexed
		currentTotal := bi.progress.Total
		bi.progress.mu.Unlock()

		// Get next cursor before sending progress
		nextCursor := response.Repository.Issues.PageInfo.EndCursor
		hasMore := response.Repository.Issues.PageInfo.HasNextPage

		// Save progress to metadata (for resume capability)
		metadata, _ := bi.cache.GetMetadata()
		if metadata == nil {
			metadata = &CacheMetadata{}
		}
		metadata.IndexedIssues = currentIndexed
		metadata.LastCursor = nextCursor // Save cursor for potential resume
		bi.cache.SaveMetadata(metadata)

		// Send progress update
		progressChan <- indexProgressMsg{
			Indexed: currentIndexed,
			Total:   currentTotal,
			Done:    !hasMore,
		}

		// Check if done
		if !hasMore {
			// Update cache metadata - mark as complete
			metadata.LastFullRefresh = time.Now()
			metadata.LastOpenRefresh = time.Now()
			metadata.TotalIssues = currentIndexed
			metadata.IsComplete = true // Mark indexing as complete
			metadata.LastCursor = ""   // Clear cursor since we're done
			bi.cache.SaveMetadata(metadata)

			bi.progress.mu.Lock()
			bi.progress.IsComplete = true
			bi.progress.mu.Unlock()

			log.Printf("Full indexing complete: %d issues", currentIndexed)
			return
		}

		// Move to next page
		cursor = nextCursor
	}
}

// StartRefresh starts a background refresh of open issues
func (bi *BackgroundIndexer) StartRefresh(since time.Time) (<-chan refreshProgressMsg, error) {
	bi.mu.Lock()
	if bi.isRunning {
		bi.mu.Unlock()
		return nil, fmt.Errorf("indexing already in progress")
	}
	bi.isRunning = true
	// Reset cancel state for new operation
	if bi.cancelled {
		bi.cancelChan = make(chan struct{})
		bi.cancelled = false
	}
	bi.mu.Unlock()

	progressChan := make(chan refreshProgressMsg, 10)

	// Reset progress
	bi.progress.mu.Lock()
	bi.progress.Indexed = 0
	bi.progress.NewIssues = 0
	bi.progress.UpdatedIssues = 0
	bi.progress.IsComplete = false
	bi.progress.mu.Unlock()

	bi.wg.Add(1)
	go bi.runRefresh(progressChan, since)

	return progressChan, nil
}

// runRefresh runs the refresh goroutine
func (bi *BackgroundIndexer) runRefresh(progressChan chan<- refreshProgressMsg, since time.Time) {
	defer bi.wg.Done()
	defer close(progressChan)
	defer func() {
		bi.mu.Lock()
		bi.isRunning = false
		bi.mu.Unlock()
	}()

	// First, get the total count of issues to be refreshed
	countResponse, err := bi.client.FetchOpenIssuesSince(bi.indexer.owner, bi.indexer.repo, "", 0, since)
	if err != nil {
		log.Printf("Error fetching refresh count: %v", err)
		progressChan <- refreshProgressMsg{Err: err}
		return
	}
	totalToRefresh := countResponse.Repository.Issues.TotalCount
	log.Printf("Total issues to refresh: %d", totalToRefresh)

	bi.progress.mu.Lock()
	bi.progress.Total = totalToRefresh
	bi.progress.mu.Unlock()

	// If there's nothing to refresh, we're done.
	if totalToRefresh == 0 {
		bi.progress.mu.Lock()
		bi.progress.IsComplete = true
		bi.progress.mu.Unlock()
		progressChan <- refreshProgressMsg{
			Progress: 0,
			Total:    0,
			Done:     true,
		}
		log.Println("Refresh complete: no new issues")
		return
	}

	cursor := ""
	first := bi.batchSize
	totalNewIssues := 0
	totalUpdatedIssues := 0

	for {
		select {
		case <-bi.cancelChan:
			log.Println("Refresh cancelled")
			return
		default:
		}

		// Fetch open issues updated since the given time
		response, err := bi.client.FetchOpenIssuesSince(bi.indexer.owner, bi.indexer.repo, cursor, first, since)
		if err != nil {
			log.Printf("Error fetching updated issues: %v", err)
			progressChan <- refreshProgressMsg{Err: err}
			return
		}

		if len(response.Repository.Issues.Nodes) == 0 {
			// This case should ideally not be hit if totalToRefresh > 0, but as a safeguard:
			bi.progress.mu.Lock()
			bi.progress.IsComplete = true
			indexed := bi.progress.Indexed
			bi.progress.mu.Unlock()
			progressChan <- refreshProgressMsg{
				Progress:      indexed,
				Total:         totalToRefresh,
				NewIssues:     totalNewIssues,
				UpdatedIssues: totalUpdatedIssues,
				Done:          true,
			}
			return
		}

		// Track issues for this page only
		var pageNewIssues []GitHubIssue
		var pageUpdatedIssues []GitHubIssue

		for _, gqlIssue := range response.Repository.Issues.Nodes {
			issue := ConvertToGitHubIssue(gqlIssue)

			// Check if issue exists in index to determine if it's new or an update
			docID := fmt.Sprintf("%d", issue.Number)
			doc, _ := bi.indexer.index.Document(docID)

			if doc != nil { // Issue exists, update it
				pageUpdatedIssues = append(pageUpdatedIssues, issue)
				if err := bi.indexer.UpdateSingle(issue); err != nil {
					log.Printf("Warning: Could not update issue #%d in index: %v", issue.Number, err)
				}
			} else { // New issue, index it
				pageNewIssues = append(pageNewIssues, issue)
				if err := bi.indexer.IndexSingle(issue); err != nil {
					log.Printf("Warning: Could not index new issue #%d: %v", issue.Number, err)
				}
			}
		}

		// Save only this page's updates and new issues to cache
		if len(pageUpdatedIssues) > 0 {
			if err := bi.cache.UpdateIssues(pageUpdatedIssues); err != nil {
				log.Printf("Warning: Could not update cache for updated issues: %v", err)
			}
		}
		if len(pageNewIssues) > 0 {
			if err := bi.cache.UpdateIssues(pageNewIssues); err != nil {
				log.Printf("Warning: Could not update cache for new issues: %v", err)
			}
		}

		// Accumulate totals for progress reporting
		totalNewIssues += len(pageNewIssues)
		totalUpdatedIssues += len(pageUpdatedIssues)

		// Update progress
		bi.progress.mu.Lock()
		bi.progress.Indexed += len(response.Repository.Issues.Nodes)
		bi.progress.NewIssues = totalNewIssues
		bi.progress.UpdatedIssues = totalUpdatedIssues
		bi.progress.LastUpdate = time.Now()
		currentIndexed := bi.progress.Indexed
		bi.progress.mu.Unlock()

		// Send progress update
		progressChan <- refreshProgressMsg{
			Progress:      currentIndexed,
			Total:         totalToRefresh,
			NewIssues:     totalNewIssues,
			UpdatedIssues: totalUpdatedIssues,
			Done:          !response.Repository.Issues.PageInfo.HasNextPage,
		}

		// Check if done
		if !response.Repository.Issues.PageInfo.HasNextPage {
			// Update cache metadata
			metadata, _ := bi.cache.GetMetadata()
			if metadata == nil {
				metadata = &CacheMetadata{}
			}
			metadata.LastOpenRefresh = time.Now()
			bi.cache.SaveMetadata(metadata)

			bi.progress.mu.Lock()
			bi.progress.IsComplete = true
			bi.progress.mu.Unlock()

			log.Printf("Refresh complete: %d new, %d updated", totalNewIssues, totalUpdatedIssues)
			return
		}

		// Move to next page
		cursor = response.Repository.Issues.PageInfo.EndCursor
	}
}

// Cancel cancels any running background operation
func (bi *BackgroundIndexer) Cancel() {
	bi.mu.Lock()
	if !bi.cancelled {
		bi.cancelled = true
		close(bi.cancelChan)
	}
	bi.mu.Unlock()
	bi.wg.Wait()
}

// Wait waits for background operations to complete
func (bi *BackgroundIndexer) Wait() {
	bi.wg.Wait()
}

// IsRunning returns true if background indexing is in progress
func (bi *BackgroundIndexer) IsRunning() bool {
	bi.mu.RLock()
	defer bi.mu.RUnlock()
	return bi.isRunning
}
