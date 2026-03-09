package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
	bolt "go.etcd.io/bbolt"
)

type GitHubIssue = domain.Issue
type Label = domain.Label

// newTestCacheManagerWithDir creates a CacheManager in a specific test directory
func newTestCacheManagerWithDir(t *testing.T, dir string) (*CacheManager, func()) {
	t.Helper()

	// Clean up any existing test data
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("Failed to create test cache dir: %v", err)
	}

	dbPath := filepath.Join(dir, "cache.db")
	indexPath := filepath.Join(dir, "index.bleve")

	db, err := bolt.Open(dbPath, 0600, &bolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}

	// Initialize buckets
	err = db.Update(func(tx *bolt.Tx) error {
		if _, err := tx.CreateBucketIfNotExists(metadataBucket); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists(issuesBucket); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		db.Close()
		t.Fatalf("Failed to initialize buckets: %v", err)
	}

	cm := &CacheManager{
		db:        db,
		owner:     "test-owner",
		repo:      "test-repo",
		dir:       dir,
		indexPath: indexPath,
	}

	cleanup := func() {
		cm.Close()
		os.RemoveAll(dir)
	}

	return cm, cleanup
}

// newTestCacheManager creates a CacheManager in a unique test directory
func newTestCacheManager(t *testing.T) (*CacheManager, func()) {
	t.Helper()
	dir := filepath.Join(os.TempDir(), "gh-ddupes-test", t.Name())
	return newTestCacheManagerWithDir(t, dir)
}

func TestCacheManager_NewAndExists(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	// Initially, cache should not "exist" (no issues or metadata)
	if cm.Exists() {
		t.Error("Expected new cache to not exist (no issues)")
	}

	// Store an issue and metadata (as the app does)
	issues := []GitHubIssue{
		{
			Number: 1,
			Title:  "Test Issue",
			Body:   "Test body",
			State:  "open",
		},
	}
	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	// Save metadata (as the app does when indexing)
	metadata := &CacheMetadata{
		TotalIssues: 1,
	}
	if err := cm.SaveMetadata(metadata); err != nil {
		t.Fatalf("Failed to save metadata: %v", err)
	}

	// Now cache should exist (has both metadata and issues)
	if !cm.Exists() {
		t.Error("Expected cache to exist after storing issues and metadata")
	}
}

func TestCacheManager_UpdateAndGetIssues(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	now := time.Now()
	issues := []GitHubIssue{
		{
			Number:       1,
			Title:        "First Issue",
			Body:         "First body",
			Labels:       []Label{{Name: "bug", Color: "d73a4a"}, {Name: "high-priority", Color: "b60205"}},
			State:        "open",
			Comments:     "Comment 1",
			Author:       "user1",
			CreatedAt:    now.Add(-24 * time.Hour),
			UpdatedAt:    now,
			CommentCount: 1,
		},
		{
			Number:       2,
			Title:        "Second Issue",
			Body:         "Second body",
			Labels:       []Label{{Name: "feature", Color: "0e8a16"}},
			State:        "closed",
			Comments:     "Comment 2\n---\nComment 3",
			Author:       "user2",
			CreatedAt:    now.Add(-48 * time.Hour),
			UpdatedAt:    now.Add(-24 * time.Hour),
			CommentCount: 2,
		},
	}

	// Store issues
	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	// Retrieve all issues
	retrieved, err := cm.GetIssues()
	if err != nil {
		t.Fatalf("Failed to get issues: %v", err)
	}

	if len(retrieved) != 2 {
		t.Errorf("Expected 2 issues, got %d", len(retrieved))
	}

	// Verify first issue (issues are sorted by key, so #1 should be first)
	found := false
	for _, issue := range retrieved {
		if issue.Number == 1 {
			found = true
			if issue.Title != "First Issue" {
				t.Errorf("Expected title 'First Issue', got '%s'", issue.Title)
			}
			if len(issue.Labels) != 2 {
				t.Errorf("Expected 2 labels, got %d", len(issue.Labels))
			}
			if issue.State != "open" {
				t.Errorf("Expected state 'open', got '%s'", issue.State)
			}
			if issue.Author != "user1" {
				t.Errorf("Expected author 'user1', got '%s'", issue.Author)
			}
			if issue.CommentCount != 1 {
				t.Errorf("Expected comment count 1, got %d", issue.CommentCount)
			}
		}
	}
	if !found {
		t.Error("Issue #1 not found in retrieved issues")
	}
}

func TestCacheManager_GetIssue(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	issues := []GitHubIssue{
		{Number: 1, Title: "Issue One", State: "open"},
		{Number: 2, Title: "Issue Two", State: "closed"},
		{Number: 3, Title: "Issue Three", State: "open"},
	}

	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	// Get specific issue
	issue, err := cm.GetIssue(2)
	if err != nil {
		t.Fatalf("Failed to get issue: %v", err)
	}

	if issue == nil {
		t.Fatal("Expected to find issue #2, got nil")
	}

	if issue.Title != "Issue Two" {
		t.Errorf("Expected title 'Issue Two', got '%s'", issue.Title)
	}

	// Get non-existent issue
	missing, err := cm.GetIssue(999)
	if err != nil {
		t.Fatalf("Unexpected error for missing issue: %v", err)
	}
	if missing != nil {
		t.Error("Expected nil for non-existent issue")
	}
}

func TestCacheManager_GetOpenAndClosedIssues(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	issues := []GitHubIssue{
		{Number: 1, Title: "Open 1", State: "open"},
		{Number: 2, Title: "Closed 1", State: "closed"},
		{Number: 3, Title: "Open 2", State: "open"},
		{Number: 4, Title: "Closed 2", State: "closed"},
		{Number: 5, Title: "Open 3", State: "OPEN"}, // Test case insensitivity
	}

	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	// Get open issues
	openIssues, err := cm.GetOpenIssues()
	if err != nil {
		t.Fatalf("Failed to get open issues: %v", err)
	}

	if len(openIssues) != 3 {
		t.Errorf("Expected 3 open issues, got %d", len(openIssues))
	}

	// Get closed issues
	closedIssues, err := cm.GetClosedIssues()
	if err != nil {
		t.Fatalf("Failed to get closed issues: %v", err)
	}

	if len(closedIssues) != 2 {
		t.Errorf("Expected 2 closed issues, got %d", len(closedIssues))
	}
}

func TestCacheManager_IssueCount(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	issues := []GitHubIssue{
		{Number: 1, State: "open"},
		{Number: 2, State: "closed"},
		{Number: 3, State: "open"},
		{Number: 4, State: "closed"},
		{Number: 5, State: "open"},
	}

	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	open, closed, err := cm.IssueCount()
	if err != nil {
		t.Fatalf("Failed to get issue count: %v", err)
	}

	if open != 3 {
		t.Errorf("Expected 3 open issues, got %d", open)
	}
	if closed != 2 {
		t.Errorf("Expected 2 closed issues, got %d", closed)
	}

	// Test total count
	total := cm.TotalIssueCount()
	if total != 5 {
		t.Errorf("Expected 5 total issues, got %d", total)
	}
}

func TestCacheManager_DeleteIssue(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	issues := []GitHubIssue{
		{Number: 1, Title: "Issue One"},
		{Number: 2, Title: "Issue Two"},
		{Number: 3, Title: "Issue Three"},
	}

	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	// Delete issue #2
	if err := cm.DeleteIssue(2); err != nil {
		t.Fatalf("Failed to delete issue: %v", err)
	}

	// Verify deletion
	issue, _ := cm.GetIssue(2)
	if issue != nil {
		t.Error("Expected issue #2 to be deleted")
	}

	// Verify other issues still exist
	remaining, _ := cm.GetIssues()
	if len(remaining) != 2 {
		t.Errorf("Expected 2 remaining issues, got %d", len(remaining))
	}
}

func TestCacheManager_UpsertBehavior(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	// Create initial issue
	issues := []GitHubIssue{
		{Number: 1, Title: "Original Title", State: "open"},
	}
	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	// Update with same number but different title
	updates := []GitHubIssue{
		{Number: 1, Title: "Updated Title", State: "closed"},
	}
	if err := cm.UpdateIssues(updates); err != nil {
		t.Fatalf("Failed to upsert issues: %v", err)
	}

	// Verify the update
	issue, _ := cm.GetIssue(1)
	if issue.Title != "Updated Title" {
		t.Errorf("Expected 'Updated Title', got '%s'", issue.Title)
	}
	if issue.State != "closed" {
		t.Errorf("Expected state 'closed', got '%s'", issue.State)
	}

	// Verify only one issue exists
	total := cm.TotalIssueCount()
	if total != 1 {
		t.Errorf("Expected 1 issue after upsert, got %d", total)
	}
}

func TestCacheManager_Metadata(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	now := time.Now()
	metadata := &CacheMetadata{
		LastFullRefresh: now.Add(-24 * time.Hour),
		LastOpenRefresh: now,
		OpenCount:       10,
		ClosedCount:     5,
		TotalIssues:     15,
		IndexedIssues:   15,
	}

	if err := cm.SaveMetadata(metadata); err != nil {
		t.Fatalf("Failed to save metadata: %v", err)
	}

	// Retrieve metadata
	retrieved, err := cm.GetMetadata()
	if err != nil {
		t.Fatalf("Failed to get metadata: %v", err)
	}

	if retrieved == nil {
		t.Fatal("Expected metadata, got nil")
	}

	if retrieved.OpenCount != 10 {
		t.Errorf("Expected open count 10, got %d", retrieved.OpenCount)
	}
	if retrieved.ClosedCount != 5 {
		t.Errorf("Expected closed count 5, got %d", retrieved.ClosedCount)
	}
	if retrieved.TotalIssues != 15 {
		t.Errorf("Expected total issues 15, got %d", retrieved.TotalIssues)
	}

	// Check version is set
	if retrieved.Version != CacheVersion {
		t.Errorf("Expected version %d, got %d", CacheVersion, retrieved.Version)
	}

	// Check owner/repo are set
	if retrieved.Owner != "test-owner" {
		t.Errorf("Expected owner 'test-owner', got '%s'", retrieved.Owner)
	}
	if retrieved.Repo != "test-repo" {
		t.Errorf("Expected repo 'test-repo', got '%s'", retrieved.Repo)
	}
}

func TestCacheManager_IsStale(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	// Without metadata, cache is considered stale
	if !cm.IsStale(24 * time.Hour) {
		t.Error("Expected cache without metadata to be stale")
	}

	// Save metadata with recent refresh
	metadata := &CacheMetadata{
		LastOpenRefresh: time.Now(),
	}
	if err := cm.SaveMetadata(metadata); err != nil {
		t.Fatalf("Failed to save metadata: %v", err)
	}

	// Cache should not be stale
	if cm.IsStale(24 * time.Hour) {
		t.Error("Expected recently refreshed cache to not be stale")
	}

	// Update with old refresh time
	metadata.LastOpenRefresh = time.Now().Add(-48 * time.Hour)
	if err := cm.SaveMetadata(metadata); err != nil {
		t.Fatalf("Failed to update metadata: %v", err)
	}

	// Cache should be stale
	if !cm.IsStale(24 * time.Hour) {
		t.Error("Expected cache with old refresh to be stale")
	}
}

func TestCacheManager_Clear(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	// Add some data
	issues := []GitHubIssue{
		{Number: 1, Title: "Issue"},
	}
	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	metadata := &CacheMetadata{TotalIssues: 1}
	if err := cm.SaveMetadata(metadata); err != nil {
		t.Fatalf("Failed to save metadata: %v", err)
	}

	// Verify data exists
	if cm.TotalIssueCount() != 1 {
		t.Error("Expected 1 issue before clear")
	}

	// Clear cache
	if err := cm.Clear(); err != nil {
		t.Fatalf("Failed to clear cache: %v", err)
	}

	// Verify data is cleared
	if cm.TotalIssueCount() != 0 {
		t.Error("Expected 0 issues after clear")
	}

	// Metadata should also be cleared
	retrieved, _ := cm.GetMetadata()
	if retrieved != nil {
		t.Error("Expected nil metadata after clear")
	}
}

func TestCacheManager_LastRefreshAge(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	// Without metadata, age should be 0
	age := cm.LastRefreshAge()
	if age != 0 {
		t.Errorf("Expected age 0 without metadata, got %v", age)
	}

	// Save metadata with refresh time
	refreshTime := time.Now().Add(-2 * time.Hour)
	metadata := &CacheMetadata{
		LastOpenRefresh: refreshTime,
	}
	if err := cm.SaveMetadata(metadata); err != nil {
		t.Fatalf("Failed to save metadata: %v", err)
	}

	// Check age is approximately 2 hours
	age = cm.LastRefreshAge()
	if age < time.Hour || age > 3*time.Hour {
		t.Errorf("Expected age around 2 hours, got %v", age)
	}
}

func TestCacheManager_BigEndianKeyOrdering(t *testing.T) {
	cm, cleanup := newTestCacheManager(t)
	defer cleanup()

	// Insert issues in random order
	issues := []GitHubIssue{
		{Number: 100, Title: "Issue 100"},
		{Number: 1, Title: "Issue 1"},
		{Number: 50, Title: "Issue 50"},
		{Number: 10000, Title: "Issue 10000"},
	}

	if err := cm.UpdateIssues(issues); err != nil {
		t.Fatalf("Failed to update issues: %v", err)
	}

	// Retrieve issues - they should be in numeric order due to BigEndian keys
	retrieved, err := cm.GetIssues()
	if err != nil {
		t.Fatalf("Failed to get issues: %v", err)
	}

	expectedOrder := []int{1, 50, 100, 10000}
	for i, issue := range retrieved {
		if issue.Number != expectedOrder[i] {
			t.Errorf("Expected issue #%d at position %d, got #%d", expectedOrder[i], i, issue.Number)
		}
	}
}
