package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// CacheDir is the base directory for all gh-ddupes caches
const CacheDir = "gh-ddupes"

// CacheVersion is used to invalidate cache when the schema changes
const CacheVersion = 1

// CacheMetadata holds metadata about the cached data
type CacheMetadata struct {
	Owner           string    `json:"owner"`
	Repo            string    `json:"repo"`
	LastFullRefresh time.Time `json:"last_full_refresh"`
	LastOpenRefresh time.Time `json:"last_open_refresh"`
	TotalIssues     int       `json:"total_issues"`
	IndexedIssues   int       `json:"indexed_issues"`
	Version         int       `json:"version"`
}

// CachedIssue represents a cached GitHub issue
type CachedIssue struct {
	Number   int      `json:"number"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Labels   []string `json:"labels"`
	State    string   `json:"state"`
	Comments string   `json:"comments"`
}

// CacheData represents the full cached data for a repo
type CacheData struct {
	Metadata CacheMetadata `json:"metadata"`
	Issues   []CachedIssue `json:"issues"`
}

// CacheManager handles all cache operations
type CacheManager struct {
	owner string
	repo  string
	dir   string
}

// NewCacheManager creates a new cache manager for the given owner/repo
func NewCacheManager(owner, repo string) (*CacheManager, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		// Fallback to temp directory if no cache dir available
		cacheDir = os.TempDir()
	}

	dir := filepath.Join(cacheDir, CacheDir, fmt.Sprintf("%s-%s", owner, repo))

	// Create directory if it doesn't exist
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("creating cache directory: %w", err)
	}

	return &CacheManager{
		owner: owner,
		repo:  repo,
		dir:   dir,
	}, nil
}

// Path returns the cache directory path
func (cm *CacheManager) Path() string {
	return cm.dir
}

// MetadataPath returns the path to the metadata file
func (cm *CacheManager) MetadataPath() string {
	return filepath.Join(cm.dir, "metadata.json")
}

// IssuesPath returns the path to the issues data file
func (cm *CacheManager) IssuesPath() string {
	return filepath.Join(cm.dir, "issues.json")
}

// IndexPath returns the path to the Bleve index
func (cm *CacheManager) IndexPath() string {
	return filepath.Join(cm.dir, "index.bleve")
}

// GetMetadata loads the cache metadata
func (cm *CacheManager) GetMetadata() (*CacheMetadata, error) {
	data, err := os.ReadFile(cm.MetadataPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // No cache exists
		}
		return nil, fmt.Errorf("reading metadata: %w", err)
	}

	var metadata CacheMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return nil, fmt.Errorf("parsing metadata: %w", err)
	}

	// Check cache version
	if metadata.Version != CacheVersion {
		return nil, nil // Cache is outdated
	}

	return &metadata, nil
}

// SaveMetadata saves the cache metadata
func (cm *CacheManager) SaveMetadata(metadata *CacheMetadata) error {
	metadata.Owner = cm.owner
	metadata.Repo = cm.repo
	metadata.Version = CacheVersion

	data, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling metadata: %w", err)
	}

	if err := os.WriteFile(cm.MetadataPath(), data, 0644); err != nil {
		return fmt.Errorf("writing metadata: %w", err)
	}

	return nil
}

// GetIssues loads cached issues
func (cm *CacheManager) GetIssues() ([]CachedIssue, error) {
	data, err := os.ReadFile(cm.IssuesPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // No cache exists
		}
		return nil, fmt.Errorf("reading issues: %w", err)
	}

	var issues []CachedIssue
	if err := json.Unmarshal(data, &issues); err != nil {
		return nil, fmt.Errorf("parsing issues: %w", err)
	}

	return issues, nil
}

// SaveIssues saves issues to the cache
func (cm *CacheManager) SaveIssues(issues []CachedIssue) error {
	data, err := json.MarshalIndent(issues, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling issues: %w", err)
	}

	if err := os.WriteFile(cm.IssuesPath(), data, 0644); err != nil {
		return fmt.Errorf("writing issues: %w", err)
	}

	return nil
}

// AppendIssues appends new issues to the cache (for incremental updates)
func (cm *CacheManager) AppendIssues(issues []CachedIssue) error {
	// Load existing issues
	existing, err := cm.GetIssues()
	if err != nil {
		return err
	}

	// Create a map of existing issues by number for quick lookup
	existingMap := make(map[int]CachedIssue)
	for _, issue := range existing {
		existingMap[issue.Number] = issue
	}

	// Merge new issues
	for _, issue := range issues {
		existingMap[issue.Number] = issue
	}

	// Convert back to slice
	allIssues := make([]CachedIssue, 0, len(existingMap))
	for _, issue := range existingMap {
		allIssues = append(allIssues, issue)
	}

	return cm.SaveIssues(allIssues)
}

// UpdateIssues updates specific issues in the cache
func (cm *CacheManager) UpdateIssues(updates []CachedIssue) error {
	existing, err := cm.GetIssues()
	if err != nil {
		return err
	}

	// Create a map of existing issues
	existingMap := make(map[int]CachedIssue)
	for _, issue := range existing {
		existingMap[issue.Number] = issue
	}

	// Apply updates
	for _, issue := range updates {
		existingMap[issue.Number] = issue
	}

	// Convert back to slice
	allIssues := make([]CachedIssue, 0, len(existingMap))
	for _, issue := range existingMap {
		allIssues = append(allIssues, issue)
	}

	return cm.SaveIssues(allIssues)
}

// IsStale returns true if the cache is older than the given duration
func (cm *CacheManager) IsStale(maxAge time.Duration) bool {
	metadata, err := cm.GetMetadata()
	if err != nil || metadata == nil {
		return true // No cache or error reading it
	}

	return time.Since(metadata.LastOpenRefresh) > maxAge
}

// LastRefreshAge returns the time since the last open issue refresh
func (cm *CacheManager) LastRefreshAge() time.Duration {
	metadata, err := cm.GetMetadata()
	if err != nil || metadata == nil {
		return time.Duration(0)
	}

	return time.Since(metadata.LastOpenRefresh)
}

// Exists returns true if a cache exists for this repo
func (cm *CacheManager) Exists() bool {
	_, err := os.Stat(cm.MetadataPath())
	return err == nil
}

// Clear removes the cache for this repo
func (cm *CacheManager) Clear() error {
	// Remove metadata file
	if err := os.Remove(cm.MetadataPath()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing metadata: %w", err)
	}

	// Remove issues file
	if err := os.Remove(cm.IssuesPath()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing issues: %w", err)
	}

	return nil
}

// IssueCount returns the number of cached issues
func (cm *CacheManager) IssueCount() int {
	metadata, err := cm.GetMetadata()
	if err != nil || metadata == nil {
		return 0
	}

	return metadata.TotalIssues
}

// GetIssueCount returns the total issue count from metadata
func (cm *CacheManager) GetIssueCount() int {
	metadata, err := cm.GetMetadata()
	if err != nil || metadata == nil {
		return 0
	}

	return metadata.TotalIssues
}
