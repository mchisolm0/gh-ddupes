package keyword

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
	bleveSearch "github.com/blevesearch/bleve/v2/search"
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

const (
	titleQueryBoost = 3.0
	bodyQueryBoost  = 1.0
	tagQueryBoost   = 2.0
	labelQueryBoost = 1.5

	textScoreWeight  = 0.7
	labelScoreWeight = 0.2
	closedStateBonus = 0.1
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

type scoredCandidate struct {
	issue      domain.Issue
	finalScore float64
}

type indexedIssue struct {
	Number     int      `json:"number"`
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	LabelNames []string `json:"label_names"`
	State      string   `json:"state"`
	Comments   string   `json:"comments"`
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

	// Label names: medium boost
	labelsField := bleve.NewTextFieldMapping()
	labelsField.Analyzer = "standard"
	issueMapping.AddFieldMappingsAt("label_names", labelsField)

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
		if err := batch.Index(docID, newIndexedIssue(issue)); err != nil {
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
	if err := i.index.Index(docID, newIndexedIssue(issue)); err != nil {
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
	if err := batch.Index(docID, newIndexedIssue(issue)); err != nil {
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

	queries, err := buildDuplicateQueries(source)
	if err != nil {
		return nil, err
	}
	disjunction := bleve.NewDisjunctionQuery(queries...)

	searchReq := bleve.NewSearchRequest(disjunction)
	searchReq.Size = limit * 2 // Fetch more to allow for re-ranking
	searchReq.Fields = []string{"*"}

	results, err := i.index.Search(searchReq)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	var candidates []scoredCandidate

	for _, hit := range results.Hits {
		if hit.ID == sourceID {
			continue
		}

		issue := decodeHit(hit)
		candidates = append(candidates, scoredCandidate{
			issue:      issue,
			finalScore: scoreCandidate(source, issue, hit.Score),
		})
	}

	sortScoredCandidates(candidates)
	return normalizeMatches(candidates, limit), nil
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
		issues = append(issues, decodeHit(hit))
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
		issues = append(issues, decodeHit(hit))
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

func buildDuplicateQueries(source domain.Issue) ([]query.Query, error) {
	titleText := preprocessText(source.Title)
	bodyText := preprocessText(source.Body)
	tagTerms := extractTagTerms(source.Title + " " + source.Body)

	var queries []query.Query

	if titleText != "" {
		titleQuery := bleve.NewMatchQuery(titleText)
		titleQuery.SetField("title")
		titleQuery.SetBoost(titleQueryBoost)
		queries = append(queries, titleQuery)
	}

	if bodyText != "" {
		bodyQuery := bleve.NewMatchQuery(bodyText)
		bodyQuery.SetField("body")
		bodyQuery.SetBoost(bodyQueryBoost)
		queries = append(queries, bodyQuery)
	}

	if len(tagTerms) > 0 {
		tagQuery := bleve.NewMatchQuery(strings.Join(tagTerms, " "))
		tagQuery.SetBoost(tagQueryBoost)
		queries = append(queries, tagQuery)
	}

	if len(source.Labels) > 0 {
		labelQuery := bleve.NewMatchQuery(strings.Join(source.LabelNames(), " "))
		labelQuery.SetField("label_names")
		labelQuery.SetBoost(labelQueryBoost)
		queries = append(queries, labelQuery)
	}

	if len(queries) == 0 {
		return nil, fmt.Errorf("no searchable content in source issue")
	}

	return queries, nil
}

func decodeHit(hit *bleveSearch.DocumentMatch) domain.Issue {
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

	comments := ""
	if c, ok := hit.Fields["comments"].(string); ok {
		comments = c
	}

	issue := domain.Issue{
		Number:   number,
		Title:    title,
		Body:     body,
		State:    state,
		Comments: comments,
	}

	appendLabels(&issue, hit.Fields["label_names"])

	return issue
}

func scoreCandidate(source, candidate domain.Issue, textScore float64) float64 {
	labelScore := labelMatchScore(source.LabelNames(), candidate.LabelNames())
	stateBonus := 0.0
	if strings.ToLower(candidate.State) == "closed" {
		stateBonus = closedStateBonus
	}

	return (textScore * textScoreWeight) + (labelScore * textScore * labelScoreWeight) + (stateBonus * textScore)
}

func sortScoredCandidates(candidates []scoredCandidate) {
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].finalScore > candidates[j].finalScore
	})
}

func normalizeMatches(candidates []scoredCandidate, limit int) []domain.DuplicateMatch {
	maxScore := 0.0
	for _, candidate := range candidates {
		if candidate.finalScore > maxScore {
			maxScore = candidate.finalScore
		}
	}

	capHint := len(candidates)
	if limit < capHint {
		capHint = limit
	}
	duplicates := make([]domain.DuplicateMatch, 0, capHint)
	for _, candidate := range candidates {
		similarity := 0.0
		if maxScore > 0 {
			similarity = (candidate.finalScore / maxScore) * 100
		}

		duplicates = append(duplicates, domain.DuplicateMatch{
			Issue:      candidate.issue,
			Score:      candidate.finalScore,
			MatchScore: fmt.Sprintf("%.1f%%", similarity),
		})
		if len(duplicates) >= limit {
			break
		}
	}

	return duplicates
}

func appendLabels(issue *domain.Issue, raw any) {
	switch labels := raw.(type) {
	case string:
		issue.Labels = append(issue.Labels, domain.Label{Name: labels})
	case []string:
		for _, label := range labels {
			issue.Labels = append(issue.Labels, domain.Label{Name: label})
		}
	case []interface{}:
		for _, label := range labels {
			if labelStr, ok := label.(string); ok {
				issue.Labels = append(issue.Labels, domain.Label{Name: labelStr})
			}
		}
	}
}

func newIndexedIssue(issue domain.Issue) indexedIssue {
	return indexedIssue{
		Number:     issue.Number,
		Title:      issue.Title,
		Body:       issue.Body,
		LabelNames: issue.LabelNames(),
		State:      issue.State,
		Comments:   issue.Comments,
	}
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
