package keyword

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
	"github.com/blevesearch/bleve/v2/search/query"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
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

// NewIndex creates a new Bleve-backed keyword index for the given repo.
func NewIndex(owner, repo, indexPath string) (*Indexer, error) {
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

func NewIndexer(owner, repo, indexPath string) (*Indexer, error) {
	return NewIndex(owner, repo, indexPath)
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
func (i *Indexer) Index(issues []domain.Issue) error {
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
func (i *Indexer) IndexSingle(issue domain.Issue) error {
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
func (i *Indexer) UpdateSingle(issue domain.Issue) error {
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
func (i *Indexer) FindDuplicates(source domain.Issue, limit int) ([]domain.DuplicateMatch, error) {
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
		issue      domain.Issue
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

		issue := domain.Issue{
			Number: number,
			Title:  title,
			Body:   body,
			State:  state,
		}

		// Reconstruct labels (note: colors not available from Bleve index)
		if labels, ok := hit.Fields["labels"].([]interface{}); ok {
			for _, l := range labels {
				if labelStr, ok := l.(string); ok {
					issue.Labels = append(issue.Labels, domain.Label{Name: labelStr})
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
	var duplicates []domain.DuplicateMatch
	for _, c := range candidates {
		// Calculate normalized similarity score (0-100%)
		similarity := 0.0
		if maxScore > 0 {
			similarity = (c.finalScore / maxScore) * 100
		}

		duplicates = append(duplicates, domain.DuplicateMatch{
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
func (i *Indexer) SearchAll(limit int) ([]domain.Issue, error) {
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

	var issues []domain.Issue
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

		issue := domain.Issue{
			Number: number,
			Title:  title,
			Body:   body,
			State:  state,
		}

		if labels, ok := hit.Fields["labels"].([]interface{}); ok {
			for _, l := range labels {
				if labelStr, ok := l.(string); ok {
					issue.Labels = append(issue.Labels, domain.Label{Name: labelStr})
				}
			}
		}
		issues = append(issues, issue)
	}

	return issues, nil
}

// SearchOpenIssues returns only open issues
func (i *Indexer) SearchOpenIssues(limit int) ([]domain.Issue, error) {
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

	var issues []domain.Issue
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

		issue := domain.Issue{
			Number: number,
			Title:  title,
			Body:   body,
			State:  state,
		}

		if labels, ok := hit.Fields["labels"].([]interface{}); ok {
			for _, l := range labels {
				if labelStr, ok := l.(string); ok {
					issue.Labels = append(issue.Labels, domain.Label{Name: labelStr})
				}
			}
		}
		issues = append(issues, issue)
	}

	return issues, nil
}

func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for idx := 1; idx < len(strs); idx++ {
		result += sep + strs[idx]
	}
	return result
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
