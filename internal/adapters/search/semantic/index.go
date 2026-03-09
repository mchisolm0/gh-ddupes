package semantic

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
	"github.com/philippgille/chromem-go"
)

// Semantic search configuration
const (
	// Default Ollama URL
	DefaultOllamaURL = "http://localhost:11434/api"

	// Embedding models
	OllamaEmbeddingModel = "qwen3-embedding:0.6b"
	OpenAIEmbeddingModel = chromem.EmbeddingModelOpenAI3Small

	// Collection name for issues
	IssuesCollectionName = "issues"

	// Hybrid search weights
	KeywordWeight  = 0.4
	SemanticWeight = 0.6
)

// EmbeddingProvider represents the type of embedding provider
type EmbeddingProvider string

const (
	ProviderNone   EmbeddingProvider = "none"
	ProviderOllama EmbeddingProvider = "ollama"
	ProviderOpenAI EmbeddingProvider = "openai"
)

// SemanticConfig holds configuration for semantic search
type SemanticConfig struct {
	Enabled       bool
	OllamaURL     string
	OpenAIAPIKey  string
	ForceProvider string
	OllamaModel   string
}

// GetSemanticConfig loads semantic search configuration from environment
func GetSemanticConfig(enabled bool) SemanticConfig {
	config := SemanticConfig{
		Enabled:       enabled,
		OllamaURL:     os.Getenv("GH_DDUPES_OLLAMA_URL"),
		OpenAIAPIKey:  os.Getenv("OPENAI_API_KEY"),
		ForceProvider: os.Getenv("GH_DDUPES_EMBEDDING_PROVIDER"),
		OllamaModel:   os.Getenv("GH_DDUPES_OLLAMA_MODEL"),
	}

	// Also check GH_DDUPES_OPENAI_KEY as alternative
	if config.OpenAIAPIKey == "" {
		config.OpenAIAPIKey = os.Getenv("GH_DDUPES_OPENAI_KEY")
	}

	// Default Ollama URL
	if config.OllamaURL == "" {
		config.OllamaURL = DefaultOllamaURL
	}

	return config
}

// SemanticIndex manages the vector database for semantic search
type SemanticIndex struct {
	db         *chromem.DB
	collection *chromem.Collection
	provider   EmbeddingProvider
	config     SemanticConfig
	dbPath     string
	modelName  string
	mu         sync.RWMutex
	isOpen     bool
}

// NewSemanticIndex creates a new semantic index
// Returns nil if semantic search is disabled or no provider is available
func NewSemanticIndex(cacheDir string, config SemanticConfig) (*SemanticIndex, error) {
	if !config.Enabled {
		return nil, nil
	}

	// Detect embedding provider
	provider, embedFunc := detectEmbeddingProvider(config)
	if provider == ProviderNone {
		log.Println("Semantic search enabled but no embedding provider available")
		log.Println("Install Ollama or set OPENAI_API_KEY environment variable")
		return nil, fmt.Errorf("no embedding provider available (install Ollama or set OPENAI_API_KEY)")
	}

	log.Printf("Using embedding provider: %s", provider)

	// Create database path
	dbPath := filepath.Join(cacheDir, "semantic")

	// Create persistent database
	db, err := chromem.NewPersistentDB(dbPath, false)
	if err != nil {
		return nil, fmt.Errorf("creating semantic database: %w", err)
	}

	// Get or create collection with embedding function
	collection, err := db.GetOrCreateCollection(IssuesCollectionName, nil, embedFunc)
	if err != nil {
		return nil, fmt.Errorf("creating issues collection: %w", err)
	}

	log.Printf("Semantic index loaded: collection has %d documents", collection.Count())

	modelName := config.OllamaModel
	if modelName == "" {
		modelName = OllamaEmbeddingModel
	}

	return &SemanticIndex{
		db:         db,
		collection: collection,
		provider:   provider,
		config:     config,
		dbPath:     dbPath,
		modelName:  modelName,
		isOpen:     true,
	}, nil
}

func NewIndex(cacheDir string, config SemanticConfig) (*SemanticIndex, error) {
	return NewSemanticIndex(cacheDir, config)
}

// detectEmbeddingProvider checks available providers and returns the best one
func detectEmbeddingProvider(config SemanticConfig) (EmbeddingProvider, chromem.EmbeddingFunc) {
	log.Printf("detectEmbeddingProvider: ForceProvider=%q, HasOpenAIKey=%v, OllamaURL=%s, OllamaModel=%q",
		config.ForceProvider, config.OpenAIAPIKey != "", config.OllamaURL, config.OllamaModel)

	modelName := config.OllamaModel
	if modelName == "" {
		modelName = OllamaEmbeddingModel
	}

	// Check if a specific provider is forced
	if config.ForceProvider != "" {
		switch config.ForceProvider {
		case "openai":
			if config.OpenAIAPIKey != "" {
				log.Println("Using OpenAI API for embeddings (forced)")
				embedFunc := chromem.NewEmbeddingFuncOpenAI(config.OpenAIAPIKey, OpenAIEmbeddingModel)
				return ProviderOpenAI, embedFunc
			}
			log.Println("OpenAI forced but no API key set - failing")
			return ProviderNone, nil
		case "ollama":
			if isOllamaAvailable(config.OllamaURL) {
				log.Printf("Using Ollama for embeddings (forced) at %s with model %s", config.OllamaURL, modelName)
				embedFunc := chromem.NewEmbeddingFuncOllama(modelName, config.OllamaURL)
				return ProviderOllama, embedFunc
			}
			log.Println("Ollama forced but not available - failing")
			return ProviderNone, nil
		default:
			log.Printf("Unknown provider %q, using auto-detection", config.ForceProvider)
		}
	}

	// Auto-detect: Try Ollama first (free, local)
	if isOllamaAvailable(config.OllamaURL) {
		log.Printf("Ollama detected at %s using model %s", config.OllamaURL, modelName)
		embedFunc := chromem.NewEmbeddingFuncOllama(modelName, config.OllamaURL)
		return ProviderOllama, embedFunc
	}

	// Try OpenAI (requires API key)
	if config.OpenAIAPIKey != "" {
		log.Println("Using OpenAI API for embeddings")
		embedFunc := chromem.NewEmbeddingFuncOpenAI(config.OpenAIAPIKey, OpenAIEmbeddingModel)
		return ProviderOpenAI, embedFunc
	}

	return ProviderNone, nil
}

// isOllamaAvailable checks if Ollama is running and accessible
func isOllamaAvailable(baseURL string) bool {
	// Ollama health check endpoint
	// The API endpoint is like http://localhost:11434/api but we need to check the root
	healthURL := baseURL
	if len(baseURL) > 4 && baseURL[len(baseURL)-4:] == "/api" {
		healthURL = baseURL[:len(baseURL)-4]
	}

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(healthURL)
	if err != nil {
		log.Printf("Ollama not available: %v", err)
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == http.StatusOK
}

// Provider returns the current embedding provider
func (si *SemanticIndex) Provider() EmbeddingProvider {
	return si.provider
}

// ProviderName returns a human-readable provider name
func (si *SemanticIndex) ProviderName() string {
	switch si.provider {
	case ProviderOllama:
		return "Ollama"
	case ProviderOpenAI:
		return "OpenAI"
	default:
		return "None"
	}
}

// ModelName returns the current embedding model name
func (si *SemanticIndex) ModelName() string {
	return si.modelName
}

// IndexIssue adds or updates a single issue in the semantic index
func (si *SemanticIndex) IndexIssue(ctx context.Context, issue domain.Issue) error {
	si.mu.Lock()
	defer si.mu.Unlock()

	if !si.isOpen {
		return fmt.Errorf("semantic index is not open")
	}

	// Create document content for embedding
	// Combine title and body for better semantic understanding
	content := fmt.Sprintf("%s\n\n%s", issue.Title, truncateForEmbedding(issue.Body, si.modelName))

	// Create metadata
	metadata := map[string]string{
		"number": fmt.Sprintf("%d", issue.Number),
		"title":  issue.Title,
		"state":  issue.State,
	}
	if len(issue.Labels) > 0 {
		metadata["labels"] = joinStrings(issue.LabelNames(), ",")
	}

	// Create document
	doc := chromem.Document{
		ID:       fmt.Sprintf("%d", issue.Number),
		Content:  content,
		Metadata: metadata,
	}

	// Add to collection (upserts if exists)
	err := si.collection.AddDocument(ctx, doc)
	if err != nil {
		return fmt.Errorf("adding document to semantic index: %w", err)
	}

	return nil
}

// IndexIssues adds or updates multiple issues in the semantic index
// Only indexes open issues that don't already exist to reduce embedding costs
// Returns the number of successfully indexed issues
func (si *SemanticIndex) IndexIssues(ctx context.Context, issues []domain.Issue, progressFn func(current, total int)) (int, error) {
	si.mu.Lock()
	defer si.mu.Unlock()

	if !si.isOpen {
		return 0, fmt.Errorf("semantic index is not open")
	}

	// Filter to only open issues that aren't already indexed
	var toIndex []domain.Issue
	for _, issue := range issues {
		if issue.State != "open" && issue.State != "OPEN" {
			continue
		}
		// Check if already indexed
		docID := fmt.Sprintf("%d", issue.Number)
		if _, err := si.collection.GetByID(ctx, docID); err == nil {
			// Document already exists, skip
			continue
		}
		toIndex = append(toIndex, issue)
	}

	if len(toIndex) == 0 {
		log.Printf("IndexIssues: All %d open issues already indexed", len(issues))
		if progressFn != nil {
			progressFn(0, 0)
		}
		return 0, nil
	}

	log.Printf("IndexIssues: %d new issues to index (skipped %d existing)", len(toIndex), len(issues)-len(toIndex))

	// Create documents
	docs := make([]chromem.Document, 0, len(toIndex))
	for _, issue := range toIndex {
		content := fmt.Sprintf("%s\n\n%s", issue.Title, truncateForEmbedding(issue.Body, si.modelName))

		metadata := map[string]string{
			"number": fmt.Sprintf("%d", issue.Number),
			"title":  issue.Title,
			"state":  issue.State,
		}
		if len(issue.Labels) > 0 {
			metadata["labels"] = joinStrings(issue.LabelNames(), ",")
		}

		docs = append(docs, chromem.Document{
			ID:       fmt.Sprintf("%d", issue.Number),
			Content:  content,
			Metadata: metadata,
		})
	}

	// Add documents in batches to allow progress reporting
	batchSize := 50
	indexed := 0

	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}

		batch := docs[i:end]
		err := si.collection.AddDocuments(ctx, batch, runtime.NumCPU())
		if err != nil {
			log.Printf("Error indexing batch %d-%d: %v", i, end, err)
			// Continue with next batch
		} else {
			indexed += len(batch)
		}

		if progressFn != nil {
			progressFn(indexed, len(docs))
		}
	}

	return indexed, nil
}

// Query searches for similar issues using semantic similarity
func (si *SemanticIndex) Query(ctx context.Context, text string, limit int) ([]domain.SemanticMatch, error) {
	si.mu.RLock()
	defer si.mu.RUnlock()

	if !si.isOpen {
		return nil, fmt.Errorf("semantic index is not open")
	}

	// Query the collection
	results, err := si.collection.Query(ctx, text, limit, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("semantic query failed: %w", err)
	}

	// Convert to our result type
	var semanticResults []domain.SemanticMatch
	for _, r := range results {
		number := 0
		if n, ok := r.Metadata["number"]; ok {
			fmt.Sscanf(n, "%d", &number)
		}

		semanticResults = append(semanticResults, domain.SemanticMatch{
			IssueNumber: number,
			Score:       r.Similarity, // chromem-go returns similarity score (0-1)
		})
	}

	return semanticResults, nil
}

// DocCount returns the number of documents in the semantic index
func (si *SemanticIndex) DocCount() int {
	si.mu.RLock()
	defer si.mu.RUnlock()

	if !si.isOpen || si.collection == nil {
		return 0
	}

	return si.collection.Count()
}

// Close closes the semantic index
func (si *SemanticIndex) Close() error {
	si.mu.Lock()
	defer si.mu.Unlock()

	si.isOpen = false
	// chromem-go doesn't have an explicit close method
	// Data is persisted automatically
	return nil
}

// HybridSearchResult combines keyword and semantic search results
type HybridSearchResult struct {
	Issue         domain.Issue
	KeywordScore  float64
	SemanticScore float64
	CombinedScore float64
	MatchScore    string // Formatted percentage
}

// HybridSearch combines keyword (Bleve) and semantic (chromem-go) search results
func HybridSearch(
	ctx context.Context,
	source domain.Issue,
	keywordResults []domain.DuplicateMatch,
	semanticIndex *SemanticIndex,
	limit int,
) ([]domain.DuplicateMatch, error) {
	// If semantic index is not available, return keyword results as-is
	if semanticIndex == nil {
		return keywordResults, nil
	}

	// Get semantic results
	queryText := source.Title + "\n" + source.Body
	semanticResults, err := semanticIndex.Query(ctx, queryText, limit*2)
	if err != nil {
		log.Printf("Semantic search failed, using keyword only: %v", err)
		return keywordResults, nil
	}

	// Build maps for merging
	keywordScores := make(map[int]float64)
	keywordIssues := make(map[int]domain.Issue)
	var maxKeywordScore float64

	for _, r := range keywordResults {
		keywordScores[r.Issue.Number] = r.Score
		keywordIssues[r.Issue.Number] = r.Issue
		if r.Score > maxKeywordScore {
			maxKeywordScore = r.Score
		}
	}

	semanticScores := make(map[int]float64)
	for _, r := range semanticResults {
		semanticScores[r.IssueNumber] = float64(r.Score)
	}

	// Collect all unique issue numbers
	allIssues := make(map[int]bool)
	for num := range keywordScores {
		allIssues[num] = true
	}
	for num := range semanticScores {
		allIssues[num] = true
	}

	// Calculate combined scores
	var hybridResults []HybridSearchResult
	for issueNum := range allIssues {
		// Skip the source issue
		if issueNum == source.Number {
			continue
		}

		keywordScore := keywordScores[issueNum]
		semanticScore := semanticScores[issueNum]

		// Normalize keyword score (0-1)
		normalizedKeyword := 0.0
		if maxKeywordScore > 0 {
			normalizedKeyword = keywordScore / maxKeywordScore
		}

		// Combined score (semantic is already 0-1)
		combinedScore := (KeywordWeight * normalizedKeyword) + (SemanticWeight * semanticScore)

		// Get issue data (prefer keyword results as they have full data)
		issue, ok := keywordIssues[issueNum]
		if !ok {
			// Issue only in semantic results - we need to fetch it
			// For now, create minimal issue
			issue = domain.Issue{Number: issueNum}
		}

		hybridResults = append(hybridResults, HybridSearchResult{
			Issue:         issue,
			KeywordScore:  normalizedKeyword,
			SemanticScore: semanticScore,
			CombinedScore: combinedScore,
		})
	}

	// Sort by combined score (descending)
	sort.Slice(hybridResults, func(i, j int) bool {
		return hybridResults[i].CombinedScore > hybridResults[j].CombinedScore
	})

	// Find max combined score for percentage display
	maxCombined := 0.0
	if len(hybridResults) > 0 {
		maxCombined = hybridResults[0].CombinedScore
	}

	// Convert to DuplicateResult format
	var results []domain.DuplicateMatch
	for i, hr := range hybridResults {
		if i >= limit {
			break
		}

		// Calculate percentage relative to top result
		percentage := 0.0
		if maxCombined > 0 {
			percentage = (hr.CombinedScore / maxCombined) * 100
		}

		results = append(results, domain.DuplicateMatch{
			Issue:      hr.Issue,
			Score:      hr.CombinedScore,
			MatchScore: fmt.Sprintf("%.1f%%", percentage),
		})
	}

	return results, nil
}

// truncateForEmbedding truncates text to fit within embedding model token limits.
// Different models have different context windows, so we use model-aware limits.
const defaultMaxEmbeddingChars = 1800

func maxCharsForModel(modelName string) int {
	switch {
	case strings.Contains(modelName, "qwen3-embedding"):
		return 100000
	case strings.Contains(modelName, "nomic-embed-text"):
		return 28000
	default:
		return defaultMaxEmbeddingChars
	}
}

func truncateForEmbedding(text string, modelName string) string {
	maxChars := maxCharsForModel(modelName)
	if len(text) <= maxChars {
		return text
	}
	// Truncate at a word boundary if possible
	truncated := text[:maxChars]
	if lastSpace := findLastSpace(truncated); lastSpace > maxChars-500 {
		truncated = truncated[:lastSpace]
	}
	return truncated + "..."
}

func findLastSpace(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == ' ' || s[i] == '\n' {
			return i
		}
	}
	return -1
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
