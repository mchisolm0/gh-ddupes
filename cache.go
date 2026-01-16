package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	bolt "go.etcd.io/bbolt"
)

// CacheDir is the base directory for all gh-ddupes caches
const CacheDir = "gh-ddupes"

// CacheVersion is used to invalidate cache when the schema changes
// Increment this when the cache schema changes to force a rebuild
const CacheVersion = 2

// Bucket names
var (
	metadataBucket = []byte("metadata")
	issuesBucket   = []byte("issues")
)

// Metadata key
var metaKey = []byte("meta")

// CacheMetadata holds metadata about the cached data
type CacheMetadata struct {
	Owner           string    `json:"owner"`
	Repo            string    `json:"repo"`
	LastFullRefresh time.Time `json:"last_full_refresh"`
	LastOpenRefresh time.Time `json:"last_open_refresh"`
	OpenCount       int       `json:"open_count"`
	ClosedCount     int       `json:"closed_count"`
	TotalIssues     int       `json:"total_issues"`
	IndexedIssues   int       `json:"indexed_issues"`
	IsComplete      bool      `json:"is_complete"` // True if full indexing completed successfully
	LastCursor      string    `json:"last_cursor"` // GraphQL cursor for resuming incomplete indexing
	Version         int       `json:"version"`
}

// CachedIssue represents a cached GitHub issue (kept for compatibility during transition)
type CachedIssue struct {
	Number   int      `json:"number"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Labels   []string `json:"labels"`
	State    string   `json:"state"`
	Comments string   `json:"comments"`
}

// CacheData represents the full cached data for a repo (kept for compatibility)
type CacheData struct {
	Metadata CacheMetadata `json:"metadata"`
	Issues   []CachedIssue `json:"issues"`
}

// CacheManager handles all cache operations using BoltDB
type CacheManager struct {
	db        *bolt.DB
	owner     string
	repo      string
	dir       string
	indexPath string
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

	dbPath := filepath.Join(dir, "cache.db")
	indexPath := filepath.Join(dir, "index.bleve")

	// Check if we need to migrate from old cache format or clear stale cache
	needsClear := false

	// Check for old JSON cache files (migration path: just clear them)
	oldMetadataPath := filepath.Join(dir, "metadata.json")
	oldIssuesPath := filepath.Join(dir, "issues.json")
	if _, err := os.Stat(oldMetadataPath); err == nil {
		os.Remove(oldMetadataPath)
		os.Remove(oldIssuesPath)
		needsClear = true
	}

	// Open or create the database
	db, err := bolt.Open(dbPath, 0600, &bolt.Options{Timeout: 3 * time.Second})
	if err != nil {
		// Check if this is a timeout error (likely another instance running)
		if err.Error() == "timeout" {
			return nil, fmt.Errorf("database is locked - another gh-ddupes instance is likely running.\n\nTo fix this:\n  1. Close the other gh-ddupes window, or\n  2. Run: pkill -f gh-ddupes")
		}
		return nil, fmt.Errorf("opening cache database: %w", err)
	}

	cm := &CacheManager{
		db:        db,
		owner:     owner,
		repo:      repo,
		dir:       dir,
		indexPath: indexPath,
	}

	// Initialize buckets
	err = db.Update(func(tx *bolt.Tx) error {
		if _, err := tx.CreateBucketIfNotExists(metadataBucket); err != nil {
			return fmt.Errorf("creating metadata bucket: %w", err)
		}
		if _, err := tx.CreateBucketIfNotExists(issuesBucket); err != nil {
			return fmt.Errorf("creating issues bucket: %w", err)
		}
		return nil
	})
	if err != nil {
		db.Close()
		return nil, err
	}

	// Check cache version and clear if outdated
	meta, err := cm.GetMetadata()
	if err == nil && meta != nil && meta.Version != CacheVersion {
		needsClear = true
	}

	if needsClear {
		if err := cm.clearData(); err != nil {
			db.Close()
			return nil, fmt.Errorf("clearing stale cache: %w", err)
		}
	}

	return cm, nil
}

// Close closes the database connection
func (cm *CacheManager) Close() error {
	if cm.db != nil {
		return cm.db.Close()
	}
	return nil
}

// Path returns the cache directory path
func (cm *CacheManager) Path() string {
	return cm.dir
}

// DBPath returns the path to the BoltDB file
func (cm *CacheManager) DBPath() string {
	return filepath.Join(cm.dir, "cache.db")
}

// IndexPath returns the path to the Bleve index
func (cm *CacheManager) IndexPath() string {
	return cm.indexPath
}

// itob converts an int to a big-endian byte slice for BoltDB keys
// BigEndian encoding allows BoltDB to sort keys numerically
func itob(v int) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, uint64(v))
	return b
}

// btoi converts a big-endian byte slice back to an int
func btoi(b []byte) int {
	return int(binary.BigEndian.Uint64(b))
}

// GetMetadata loads the cache metadata
func (cm *CacheManager) GetMetadata() (*CacheMetadata, error) {
	var metadata *CacheMetadata

	err := cm.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(metadataBucket)
		if b == nil {
			return nil
		}

		data := b.Get(metaKey)
		if data == nil {
			return nil
		}

		metadata = &CacheMetadata{}
		if err := json.Unmarshal(data, metadata); err != nil {
			return fmt.Errorf("parsing metadata: %w", err)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	// Check cache version
	if metadata != nil && metadata.Version != CacheVersion {
		return nil, nil // Cache is outdated
	}

	return metadata, nil
}

// SaveMetadata saves the cache metadata
func (cm *CacheManager) SaveMetadata(metadata *CacheMetadata) error {
	metadata.Owner = cm.owner
	metadata.Repo = cm.repo
	metadata.Version = CacheVersion

	return cm.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(metadataBucket)
		if b == nil {
			return fmt.Errorf("metadata bucket not found")
		}

		data, err := json.Marshal(metadata)
		if err != nil {
			return fmt.Errorf("marshaling metadata: %w", err)
		}

		return b.Put(metaKey, data)
	})
}

// GetIssue retrieves a single issue by number
func (cm *CacheManager) GetIssue(number int) (*GitHubIssue, error) {
	var issue *GitHubIssue

	err := cm.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(issuesBucket)
		if b == nil {
			return nil
		}

		data := b.Get(itob(number))
		if data == nil {
			return nil
		}

		issue = &GitHubIssue{}
		if err := json.Unmarshal(data, issue); err != nil {
			return fmt.Errorf("parsing issue %d: %w", number, err)
		}

		return nil
	})

	return issue, err
}

// GetIssues loads all cached issues
func (cm *CacheManager) GetIssues() ([]GitHubIssue, error) {
	var issues []GitHubIssue

	err := cm.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(issuesBucket)
		if b == nil {
			return nil
		}

		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var issue GitHubIssue
			if err := json.Unmarshal(v, &issue); err != nil {
				continue // Skip corrupted entries
			}
			issues = append(issues, issue)
		}

		return nil
	})

	return issues, err
}

// GetOpenIssues returns only open issues
func (cm *CacheManager) GetOpenIssues() ([]GitHubIssue, error) {
	var issues []GitHubIssue

	err := cm.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(issuesBucket)
		if b == nil {
			return nil
		}

		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var issue GitHubIssue
			if err := json.Unmarshal(v, &issue); err != nil {
				continue
			}
			if issue.State == "open" || issue.State == "OPEN" {
				issues = append(issues, issue)
			}
		}

		return nil
	})

	return issues, err
}

// GetClosedIssues returns only closed issues
func (cm *CacheManager) GetClosedIssues() ([]GitHubIssue, error) {
	var issues []GitHubIssue

	err := cm.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(issuesBucket)
		if b == nil {
			return nil
		}

		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var issue GitHubIssue
			if err := json.Unmarshal(v, &issue); err != nil {
				continue
			}
			if issue.State == "closed" || issue.State == "CLOSED" {
				issues = append(issues, issue)
			}
		}

		return nil
	})

	return issues, err
}

// UpdateIssues upserts a batch of issues (replaces SaveIssues, AppendIssues, UpdateIssues)
func (cm *CacheManager) UpdateIssues(issues []GitHubIssue) error {
	return cm.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(issuesBucket)
		if b == nil {
			return fmt.Errorf("issues bucket not found")
		}

		for _, issue := range issues {
			data, err := json.Marshal(issue)
			if err != nil {
				return fmt.Errorf("marshaling issue %d: %w", issue.Number, err)
			}

			if err := b.Put(itob(issue.Number), data); err != nil {
				return fmt.Errorf("storing issue %d: %w", issue.Number, err)
			}
		}

		return nil
	})
}

// DeleteIssue removes an issue from the cache
func (cm *CacheManager) DeleteIssue(number int) error {
	return cm.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(issuesBucket)
		if b == nil {
			return nil
		}
		return b.Delete(itob(number))
	})
}

// IssueCount returns the count of open and closed issues
func (cm *CacheManager) IssueCount() (open int, closed int, err error) {
	err = cm.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(issuesBucket)
		if b == nil {
			return nil
		}

		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var issue GitHubIssue
			if err := json.Unmarshal(v, &issue); err != nil {
				continue
			}
			if issue.State == "open" || issue.State == "OPEN" {
				open++
			} else {
				closed++
			}
		}

		return nil
	})

	return open, closed, err
}

// TotalIssueCount returns the total number of cached issues
func (cm *CacheManager) TotalIssueCount() int {
	var count int

	cm.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(issuesBucket)
		if b == nil {
			return nil
		}
		count = b.Stats().KeyN
		return nil
	})

	return count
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

// Exists returns true if a cache exists and has data
func (cm *CacheManager) Exists() bool {
	metadata, err := cm.GetMetadata()
	if err != nil || metadata == nil {
		return false
	}

	return cm.TotalIssueCount() > 0
}

// clearData clears all data from the cache buckets (used for version migrations)
func (cm *CacheManager) clearData() error {
	return cm.db.Update(func(tx *bolt.Tx) error {
		// Delete and recreate issues bucket
		if err := tx.DeleteBucket(issuesBucket); err != nil && err != bolt.ErrBucketNotFound {
			return err
		}
		if _, err := tx.CreateBucket(issuesBucket); err != nil {
			return err
		}

		// Delete and recreate metadata bucket
		if err := tx.DeleteBucket(metadataBucket); err != nil && err != bolt.ErrBucketNotFound {
			return err
		}
		if _, err := tx.CreateBucket(metadataBucket); err != nil {
			return err
		}

		return nil
	})
}

// Clear removes the cache for this repo
func (cm *CacheManager) Clear() error {
	// Clear the data
	if err := cm.clearData(); err != nil {
		return fmt.Errorf("clearing cache data: %w", err)
	}

	// Remove the Bleve index directory
	if err := os.RemoveAll(cm.indexPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing index: %w", err)
	}

	return nil
}

// GetIssueCount returns the total issue count from metadata (for backwards compatibility)
func (cm *CacheManager) GetIssueCount() int {
	metadata, err := cm.GetMetadata()
	if err != nil || metadata == nil {
		return 0
	}

	return metadata.TotalIssues
}

// IsComplete returns true if the cache has been fully indexed
func (cm *CacheManager) IsComplete() bool {
	metadata, err := cm.GetMetadata()
	if err != nil || metadata == nil {
		return false
	}
	return metadata.IsComplete
}

// GetResumeCursor returns the cursor and indexed count for resuming incomplete indexing
func (cm *CacheManager) GetResumeCursor() (cursor string, indexedCount int, total int) {
	metadata, err := cm.GetMetadata()
	if err != nil || metadata == nil {
		return "", 0, 0
	}
	return metadata.LastCursor, metadata.IndexedIssues, metadata.TotalIssues
}

// SaveIssues saves issues to the cache (backwards compatibility wrapper)
func (cm *CacheManager) SaveIssues(issues []CachedIssue) error {
	// Convert CachedIssue to GitHubIssue
	ghIssues := make([]GitHubIssue, len(issues))
	for i, ci := range issues {
		ghIssues[i] = GitHubIssue{
			Number:   ci.Number,
			Title:    ci.Title,
			Body:     ci.Body,
			Labels:   ci.Labels,
			State:    ci.State,
			Comments: ci.Comments,
		}
	}
	return cm.UpdateIssues(ghIssues)
}

// AppendIssues appends new issues to the cache (backwards compatibility wrapper)
func (cm *CacheManager) AppendIssues(issues []CachedIssue) error {
	return cm.SaveIssues(issues)
}

// MetadataPath returns the path to the metadata file (for backwards compatibility)
// Note: This returns the DB path since we no longer use separate JSON files
func (cm *CacheManager) MetadataPath() string {
	return cm.DBPath()
}

// IssuesPath returns the path to the issues data file (for backwards compatibility)
// Note: This returns the DB path since we no longer use separate JSON files
func (cm *CacheManager) IssuesPath() string {
	return cm.DBPath()
}
