package semantic

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
	"github.com/mchisolm0/gh-ddupes/internal/eval"
)

func TestLoadDuplicatePairsFixture(t *testing.T) {
	pairs, err := eval.LoadPairsFixture(filepath.Join("..", "..", "..", "..", "testdata", "duplicate_pairs", "zed-industries-zed.json"))
	if err != nil {
		t.Fatalf("failed to load fixture: %v", err)
	}
	if len(pairs) == 0 {
		t.Fatal("expected duplicate pairs fixture to contain data")
	}
}

func TestEmbeddingModelWithMockData(t *testing.T) {
	if os.Getenv("GH_DDUPES_OLLAMA_MODEL") == "" {
		os.Setenv("GH_DDUPES_OLLAMA_MODEL", "qwen3-embedding:0.6b")
		defer os.Unsetenv("GH_DDUPES_OLLAMA_MODEL")
	}

	cacheDir := filepath.Join(os.TempDir(), "gh-ddupes-semantic-test")
	config := SemanticConfig{
		Enabled:     true,
		OllamaURL:   getTestOllamaURL(),
		OllamaModel: os.Getenv("GH_DDUPES_OLLAMA_MODEL"),
	}

	index, err := NewIndex(cacheDir, config)
	if err != nil {
		t.Skipf("Skipping semantic integration test: %v", err)
	}
	if index == nil {
		t.Skip("Skipping semantic integration test: provider unavailable")
	}
	defer index.Close()

	mockIssues := []domain.Issue{
		{
			Number:    1,
			Title:     "Application crashes on startup with null pointer exception",
			Body:      "When I try to start the application, it immediately crashes with a null pointer exception in the main module. This happens on both Windows and Linux.",
			State:     "open",
			Labels:    []domain.Label{{Name: "bug"}, {Name: "crash"}},
			Author:    "user1",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			Number:    2,
			Title:     "Null pointer in main module during startup",
			Body:      "I get a null pointer exception when launching the app. The stack trace points to the main module initialization code.",
			State:     "open",
			Labels:    []domain.Label{{Name: "bug"}},
			Author:    "user2",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			Number:    3,
			Title:     "Feature request: dark mode support",
			Body:      "Please add dark mode to the application. It would be great to have a dark theme option in settings.",
			State:     "open",
			Labels:    []domain.Label{{Name: "feature"}},
			Author:    "user3",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
	}

	ctx := context.Background()
	for _, issue := range mockIssues {
		if err := index.IndexIssue(ctx, issue); err != nil {
			t.Fatalf("failed to index issue %d: %v", issue.Number, err)
		}
	}

	results, err := index.Query(ctx, "startup crash null pointer main module", len(mockIssues))
	if err != nil {
		t.Fatalf("failed to query semantic index: %v", err)
	}

	if len(results) == 0 {
		t.Fatal("expected semantic results")
	}
}

func TestFixtureDrivenIssueSet(t *testing.T) {
	pairs, err := eval.LoadPairsFixture(filepath.Join("..", "..", "..", "..", "testdata", "duplicate_pairs", "zed-industries-zed.json"))
	if err != nil {
		t.Fatalf("failed to load fixture: %v", err)
	}

	seen := make(map[int]struct{})
	for _, pair := range pairs {
		seen[pair.Canonical.Number] = struct{}{}
		seen[pair.Duplicate.Number] = struct{}{}
	}
	if len(seen) < 4 {
		t.Fatalf("expected fixture to cover multiple issue ids, got %d", len(seen))
	}
}

func getTestOllamaURL() string {
	url := os.Getenv("GH_DDUPES_OLLAMA_URL")
	if url == "" {
		return DefaultOllamaURL
	}
	return url
}
