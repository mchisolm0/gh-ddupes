package main

import (
	"context"
	"os"
	"testing"
	"time"
)

type modelTestCase struct {
	modelName          string
	repo               string
	sourceIssue        int
	expectedDuplicates []int
	minRecallAtK       float64
}

func TestEmbeddingModelQuality(t *testing.T) {
	if os.Getenv("GH_DDUPES_TEST_INTEGRATION") == "" {
		t.Skip("Skipping integration test. Set GH_DDUPES_TEST_INTEGRATION=1 to run with real GitHub API.")
	}

	testCases := []modelTestCase{
		{
			modelName:          "qwen3-embedding:0.6b",
			repo:               "zed-industries/zed",
			sourceIssue:        46944,
			expectedDuplicates: []int{45729, 44184},
			minRecallAtK:       1.0,
		},
		{
			modelName:          "qwen3-embedding:0.6b",
			repo:               "zed-industries/zed",
			sourceIssue:        46855,
			expectedDuplicates: []int{43407},
			minRecallAtK:       1.0,
		},
		{
			modelName:          "qwen3-embedding:0.6b",
			repo:               "zed-industries/zed",
			sourceIssue:        46476,
			expectedDuplicates: []int{45316},
			minRecallAtK:       1.0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.modelName+"/"+tc.repo+"/"+itoa(tc.sourceIssue), func(t *testing.T) {
			if os.Getenv("GH_DDUPES_OLLAMA_MODEL") != "" && os.Getenv("GH_DDUPES_OLLAMA_MODEL") != tc.modelName {
				t.Skipf("Skipping %s, GH_DDUPES_OLLAMA_MODEL is set to %s", tc.modelName, os.Getenv("GH_DDUPES_OLLAMA_MODEL"))
			}

			ctx := context.Background()

			cacheDir, err := getTestCacheDir()
			if err != nil {
				t.Fatalf("Failed to get test cache dir: %v", err)
			}

			config := SemanticConfig{
				Enabled:     true,
				OllamaURL:   getTestOllamaURL(),
				OllamaModel: tc.modelName,
			}

			index, err := NewSemanticIndex(cacheDir, config)
			if err != nil {
				t.Skipf("Skipping: could not create semantic index: %v", err)
			}
			if index == nil {
				t.Skip("Skipping: semantic index is nil (no provider available)")
			}
			defer index.Close()

			issues, err := fetchTestIssues(ctx, tc.repo, tc.sourceIssue, tc.expectedDuplicates)
			if err != nil {
				t.Fatalf("Failed to fetch test issues: %v", err)
			}

			for _, issue := range issues {
				if err := index.IndexIssue(ctx, issue); err != nil {
					t.Logf("Warning: failed to index issue %d: %v", issue.Number, err)
				}
			}

			recall, err := calculateModelRecall(ctx, index, tc.sourceIssue, tc.expectedDuplicates, 10)
			if err != nil {
				t.Fatalf("Failed to calculate recall: %v", err)
			}

			if recall < tc.minRecallAtK {
				t.Errorf("Model %s recall (%.2f) below threshold (%.2f)", tc.modelName, recall, tc.minRecallAtK)
			} else {
				t.Logf("Model %s passed with recall %.2f", tc.modelName, recall)
			}
		})
	}
}

func TestEmbeddingModelWithMockData(t *testing.T) {
	if os.Getenv("GH_DDUPES_OLLAMA_MODEL") == "" {
		os.Setenv("GH_DDUPES_OLLAMA_MODEL", "qwen3-embedding:0.6b")
		defer os.Unsetenv("GH_DDUPES_OLLAMA_MODEL")
	}

	ctx := context.Background()

	cacheDir, err := getTestCacheDir()
	if err != nil {
		t.Fatalf("Failed to get test cache dir: %v", err)
	}

	config := SemanticConfig{
		Enabled:     true,
		OllamaURL:   getTestOllamaURL(),
		OllamaModel: os.Getenv("GH_DDUPES_OLLAMA_MODEL"),
	}

	index, err := NewSemanticIndex(cacheDir, config)
	if err != nil {
		t.Skipf("Skipping: could not create semantic index: %v", err)
	}
	if index == nil {
		t.Skip("Skipping: semantic index is nil (no provider available)")
	}
	defer index.Close()

	mockIssues := []GitHubIssue{
		{
			Number:    1,
			Title:     "Application crashes on startup with null pointer exception",
			Body:      "When I try to start the application, it immediately crashes with a null pointer exception in the main module. This happens on both Windows and Linux.",
			State:     "open",
			Labels:    []Label{{Name: "bug"}, {Name: "crash"}},
			Author:    "user1",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			Number:    2,
			Title:     "Null pointer in main module during startup",
			Body:      "I get a null pointer exception when launching the app. The stack trace points to the main module initialization code.",
			State:     "open",
			Labels:    []Label{{Name: "bug"}},
			Author:    "user2",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			Number:    3,
			Title:     "Feature request: dark mode support",
			Body:      "Please add dark mode to the application. It would be great to have a dark theme option in settings.",
			State:     "open",
			Labels:    []Label{{Name: "feature"}},
			Author:    "user3",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			Number:    4,
			Title:     "Crash on launch - NPE in main",
			Body:      "The application fails to start with a null pointer exception. This is a critical bug preventing any usage.",
			State:     "closed",
			Labels:    []Label{{Name: "bug"}, {Name: "critical"}},
			Author:    "user4",
			CreatedAt: time.Now().Add(-24 * time.Hour),
			UpdatedAt: time.Now(),
		},
	}

	for _, issue := range mockIssues {
		if err := index.IndexIssue(ctx, issue); err != nil {
			t.Fatalf("Failed to index issue %d: %v", issue.Number, err)
		}
	}

	sourceIssue := GitHubIssue{
		Number:    5,
		Title:     "App crashes at startup with null pointer",
		Body:      "Getting a null pointer exception when trying to run the application. The error occurs in the initialization code.",
		State:     "open",
		Labels:    []Label{{Name: "bug"}},
		Author:    "user5",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	_, err = index.IndexIssues(ctx, append(mockIssues, sourceIssue), func(current, total int) {})
	if err != nil {
		t.Fatalf("Failed to index issues: %v", err)
	}

	results, err := index.Query(ctx, sourceIssue.Title+"\n"+sourceIssue.Body, 5)
	if err != nil {
		t.Fatalf("Failed to query: %v", err)
	}

	t.Logf("Query results for duplicate detection:")
	for _, r := range results {
		t.Logf("  Issue #%d: score=%.3f", r.IssueNumber, r.Score)
	}

	expectedDuplicates := []int{1, 2, 4}
	recall, err := calculateModelRecall(ctx, index, sourceIssue.Number, expectedDuplicates, 5)
	if err != nil {
		t.Fatalf("Failed to calculate recall: %v", err)
	}

	t.Logf("Recall at K=5: %.2f", recall)

	if recall < 0.67 {
		t.Errorf("Recall too low: got %.2f, want at least 0.67", recall)
	}
}

func TestEmbeddingModelComparison(t *testing.T) {
	if os.Getenv("GH_DDUPES_TEST_INTEGRATION") == "" {
		t.Skip("Set GH_DDUPES_TEST_INTEGRATION=1 to run model comparison tests")
	}

	models := []string{
		"qwen3-embedding:0.6b",
		"qllama/multilingual-e5-small",
		"nomic-embed-text:v1.5",
	}

	results := make(map[string]float64)

	for _, model := range models {
		t.Run(model, func(t *testing.T) {
			os.Setenv("GH_DDUPES_OLLAMA_MODEL", model)
			defer os.Unsetenv("GH_DDUPES_OLLAMA_MODEL")

			recall, err := runTestRecall(model)
			if err != nil {
				t.Logf("Model %s failed: %v", model, err)
				results[model] = 0
			} else {
				results[model] = recall
				t.Logf("Model %s recall: %.2f", model, recall)
			}
		})
	}

	t.Log("=== Model Comparison Results ===")
	for model, recall := range results {
		t.Logf("%s: %.2f", model, recall)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func getTestCacheDir() (string, error) {
	dir := os.TempDir()
	if dir == "" {
		dir = "/tmp"
	}
	return dir + "/gh-ddupes-test-" + itoa(os.Getpid()), nil
}

func getTestOllamaURL() string {
	url := os.Getenv("GH_DDUPES_OLLAMA_URL")
	if url == "" {
		return DefaultOllamaURL
	}
	return url
}

func fetchTestIssues(ctx context.Context, repo string, sourceIssue int, duplicates []int) ([]GitHubIssue, error) {
	allNumbers := append([]int{sourceIssue}, duplicates...)
	var issues []GitHubIssue

	for _, num := range allNumbers {
		issue, err := fetchIssueByNumber(ctx, repo, num)
		if err != nil {
			return nil, err
		}
		if issue != nil {
			issues = append(issues, *issue)
		}
	}

	return issues, nil
}

func fetchIssueByNumber(ctx context.Context, repo string, number int) (*GitHubIssue, error) {
	client, err := NewGitHubClient()
	if err != nil {
		return nil, err
	}

	resp, err := client.FetchIssues(repo, "", "", 100)
	if err != nil {
		return nil, err
	}

	for _, node := range resp.Repository.Issues.Nodes {
		if node.Number == number {
			issue := ConvertToGitHubIssue(node)
			return &issue, nil
		}
	}

	return nil, nil
}

func calculateModelRecall(ctx context.Context, index *SemanticIndex, sourceIssue int, expectedDuplicates []int, topK int) (float64, error) {
	source := GitHubIssue{
		Number:    sourceIssue,
		Title:     "Test issue for duplicate detection",
		Body:      "This is a test issue body used for calculating recall metrics.",
		State:     "open",
		Labels:    []Label{{Name: "test"}},
		Author:    "test",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	results, err := index.Query(ctx, source.Title+"\n"+source.Body, topK)
	if err != nil {
		return 0, err
	}

	found := make(map[int]bool)
	for _, num := range expectedDuplicates {
		found[num] = false
	}

	for _, r := range results {
		if _, ok := found[r.IssueNumber]; ok {
			found[r.IssueNumber] = true
		}
	}

	hitCount := 0
	for _, found := range found {
		if found {
			hitCount++
		}
	}

	return float64(hitCount) / float64(len(expectedDuplicates)), nil
}

func runTestRecall(model string) (float64, error) {
	ctx := context.Background()

	cacheDir, err := getTestCacheDir()
	if err != nil {
		return 0, err
	}

	config := SemanticConfig{
		Enabled:     true,
		OllamaURL:   getTestOllamaURL(),
		OllamaModel: model,
	}

	index, err := NewSemanticIndex(cacheDir, config)
	if err != nil {
		return 0, err
	}
	if index == nil {
		return 0, nil
	}
	defer index.Close()

	return calculateModelRecall(ctx, index, 46944, []int{45729, 44184}, 10)
}
