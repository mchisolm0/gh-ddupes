package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
)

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

// FindDuplicates finds issues similar to the given issue number
func (i *Indexer) FindDuplicates(issueNumber string, limit int) ([]DuplicateResult, error) {
	i.mu.RLock()
	defer i.mu.RUnlock()

	if !i.isOpen {
		return nil, fmt.Errorf("index is not open")
	}

	// MoreLikeThis query using query string syntax
	mltQueryStr := fmt.Sprintf("_id:%s~1", issueNumber)
	mltQuery := bleve.NewQueryStringQuery(mltQueryStr)

	searchReq := bleve.NewSearchRequest(mltQuery)
	searchReq.Size = limit
	searchReq.Fields = []string{"*"}

	results, err := i.index.Search(searchReq)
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
		// The query ensures we only get open issues, so no need to check state here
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
	log.Println("BackgroundIndexer.StartFullIndex: Starting...")
	bi.mu.Lock()
	if bi.isRunning {
		bi.mu.Unlock()
		log.Println("BackgroundIndexer.StartFullIndex: Already running")
		return nil, fmt.Errorf("indexing already in progress")
	}
	bi.isRunning = true
	bi.mu.Unlock()

	progressChan := make(chan indexProgressMsg, 10)

	// Reset progress
	bi.progress.mu.Lock()
	bi.progress.Indexed = 0
	bi.progress.Total = 0
	bi.progress.NewIssues = 0
	bi.progress.UpdatedIssues = 0
	bi.progress.IsComplete = false
	bi.progress.mu.Unlock()

	bi.wg.Add(1)
	go bi.runFullIndex(progressChan)

	log.Println("BackgroundIndexer.StartFullIndex: Goroutine started, returning channel")
	return progressChan, nil
}

// runFullIndex runs the full indexing goroutine
func (bi *BackgroundIndexer) runFullIndex(progressChan chan<- indexProgressMsg) {
	log.Println("runFullIndex: Starting goroutine...")
	defer bi.wg.Done()
	defer close(progressChan)
	defer func() {
		bi.mu.Lock()
		bi.isRunning = false
		bi.mu.Unlock()
		log.Println("runFullIndex: Goroutine finished")
	}()

	// Get total issue count first
	log.Println("runFullIndex: Getting issue count...")
	total, err := bi.client.GetIssueCount(bi.indexer.owner, bi.indexer.repo)
	if err != nil {
		log.Printf("runFullIndex: Error getting issue count: %v", err)
		total = -1
	} else {
		log.Printf("runFullIndex: Total issues: %d", total)
	}

	// Update progress with total
	bi.progress.mu.Lock()
	bi.progress.Total = total
	bi.progress.mu.Unlock()

	cursor := ""
	first := bi.batchSize
	pageCount := 0

	for {
		select {
		case <-bi.cancelChan:
			log.Println("Full indexing cancelled")
			return
		default:
		}

		// Fetch a page of issues
		log.Printf("runFullIndex: Fetching page with cursor=%q, first=%d", cursor, first)
		response, err := bi.client.FetchIssues(bi.indexer.owner, bi.indexer.repo, cursor, first)
		if err != nil {
			log.Printf("runFullIndex: Error fetching issues: %v", err)
			progressChan <- indexProgressMsg{Err: err}
			return
		}
		log.Printf("runFullIndex: Got %d issues", len(response.Repository.Issues.Nodes))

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

		// Save to cache (append mode)
		cachedIssues := make([]CachedIssue, len(issues))
		for i, issue := range issues {
			cachedIssues[i] = CachedIssue{
				Number:   issue.Number,
				Title:    issue.Title,
				Body:     issue.Body,
				Labels:   issue.Labels,
				State:    issue.State,
				Comments: issue.Comments,
			}
		}
		if err := bi.cache.AppendIssues(cachedIssues); err != nil {
			log.Printf("Warning: Could not save to cache: %v", err)
		}

		// Update progress
		bi.progress.mu.Lock()
		bi.progress.Indexed += len(issues)
		bi.progress.NewIssues = newCount
		bi.progress.UpdatedIssues = updatedCount
		bi.progress.LastUpdate = time.Now()
		bi.progress.mu.Unlock()

		// Send progress update
		progressChan <- indexProgressMsg{
			Indexed: bi.progress.Indexed,
			Total:   bi.progress.Total,
			Done:    !response.Repository.Issues.PageInfo.HasNextPage,
		}

		// Check if done
		if !response.Repository.Issues.PageInfo.HasNextPage {
			// Update cache metadata
			metadata, _ := bi.cache.GetMetadata()
			if metadata == nil {
				metadata = &CacheMetadata{}
			}
			metadata.LastFullRefresh = time.Now()
			metadata.LastOpenRefresh = time.Now()
			metadata.TotalIssues = bi.progress.Indexed
			metadata.IndexedIssues = bi.progress.Indexed
			bi.cache.SaveMetadata(metadata)

			bi.progress.mu.Lock()
			bi.progress.IsComplete = true
			bi.progress.mu.Unlock()

			log.Printf("Full indexing complete: %d issues", bi.progress.Indexed)
			return
		}

		// Move to next page
		cursor = response.Repository.Issues.PageInfo.EndCursor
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
	var newIssues []CachedIssue
	var updatedIssues []CachedIssue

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
			bi.progress.mu.Unlock()
			progressChan <- refreshProgressMsg{
				Progress:      bi.progress.Indexed,
				Total:         totalToRefresh,
				NewIssues:     len(newIssues),
				UpdatedIssues: len(updatedIssues),
				Done:          true,
			}
			return
		}

		for _, gqlIssue := range response.Repository.Issues.Nodes {
			issue := ConvertToGitHubIssue(gqlIssue)
			cachedIssue := CachedIssue{
				Number:   issue.Number,
				Title:    issue.Title,
				Body:     issue.Body,
				Labels:   issue.Labels,
				State:    issue.State,
				Comments: issue.Comments,
			}

			// Check if issue exists in index to determine if it's new or an update
			docID := fmt.Sprintf("%d", issue.Number)
			doc, _ := bi.indexer.index.Document(docID)

			if doc != nil { // Issue exists, update it
				updatedIssues = append(updatedIssues, cachedIssue)
				if err := bi.indexer.UpdateSingle(issue); err != nil {
					log.Printf("Warning: Could not update issue #%d in index: %v", issue.Number, err)
				}
			} else { // New issue, index it
				newIssues = append(newIssues, cachedIssue)
				if err := bi.indexer.IndexSingle(issue); err != nil {
					log.Printf("Warning: Could not index new issue #%d: %v", issue.Number, err)
				}
			}
		}

		// Save updates and new issues to cache
		if len(updatedIssues) > 0 {
			if err := bi.cache.UpdateIssues(updatedIssues); err != nil {
				log.Printf("Warning: Could not update cache for updated issues: %v", err)
			}
		}
		if len(newIssues) > 0 {
			if err := bi.cache.AppendIssues(newIssues); err != nil {
				log.Printf("Warning: Could not update cache for new issues: %v", err)
			}
		}

		// Update progress
		bi.progress.mu.Lock()
		bi.progress.Indexed += len(response.Repository.Issues.Nodes)
		bi.progress.NewIssues = len(newIssues)
		bi.progress.UpdatedIssues = len(updatedIssues)
		bi.progress.LastUpdate = time.Now()
		bi.progress.mu.Unlock()

		// Send progress update
		progressChan <- refreshProgressMsg{
			Progress:      bi.progress.Indexed,
			Total:         totalToRefresh,
			NewIssues:     len(newIssues),
			UpdatedIssues: len(updatedIssues),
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

			log.Printf("Refresh complete: %d new, %d updated", len(newIssues), len(updatedIssues))
			return
		}

		// Move to next page
		cursor = response.Repository.Issues.PageInfo.EndCursor
	}
}

// Cancel cancels any running background operation
func (bi *BackgroundIndexer) Cancel() {
	close(bi.cancelChan)
	bi.wg.Wait()
	bi.cancelChan = make(chan struct{})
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
