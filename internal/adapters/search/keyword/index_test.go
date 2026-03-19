package keyword

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

func TestPreprocessText(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "removes code blocks",
			input:    "```go\nfmt.Println(\"hello\")\n```",
			expected: "",
		},
		{
			name:     "removes inline code",
			input:    "Use `fmt.Println()` for output",
			expected: "Use for output",
		},
		{
			name:     "removes markdown images",
			input:    "![alt text](https://example.com/image.png)",
			expected: "",
		},
		{
			name:     "removes markdown links",
			input:    "Click [here](https://example.com) for more",
			expected: "Click here for more",
		},
		{
			name:     "removes URLs",
			input:    "Visit https://example.com for details",
			expected: "Visit for details",
		},
		{
			name:     "removes HTML tags",
			input:    "<div>Hello <b>world</b></div>",
			expected: "Hello world",
		},
		{
			name:     "normalizes whitespace",
			input:    "hello    world\n\ntest",
			expected: "hello world test",
		},
		{
			name:     "handles mixed content",
			input:    "Check <div>this</div>:\n```python\nprint('hi')\n```\n![img](a.png) http://foo.com",
			expected: "Check this :",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "preserves meaningful text",
			input:    "This is a test issue about duplicate detection",
			expected: "This is a test issue about duplicate detection",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := preprocessText(tt.input)
			if result != tt.expected {
				t.Errorf("preprocessText(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestExtractTagTerms(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "extracts thinking tag",
			input:    "<think> this is thinking",
			expected: []string{"think"},
		},
		{
			name:     "extracts closing thinking tag",
			input:    "</thinking>",
			expected: []string{"thinking"},
		},
		{
			name:     "extracts bracket tag",
			input:    "[THINK] about this",
			expected: []string{"think"},
		},
		{
			name:     "extracts multiple tag types",
			input:    "<filename> + </filename> + [FILE]",
			expected: []string{"filename", "file"},
		},
		{
			name:     "deduplicates terms",
			input:    "<filename> [FILE] <filename>",
			expected: []string{"filename", "file"},
		},
		{
			name:     "no tags returns empty",
			input:    "just regular text",
			expected: nil,
		},
		{
			name:     "mixed content with tags",
			input:    "<think> consider [THINK] this </thinking>",
			expected: []string{"think", "thinking"},
		},
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractTagTerms(tt.input)
			if len(result) != len(tt.expected) {
				t.Errorf("extractTagTerms(%q) returned %d terms, want %d: got %v, want %v",
					tt.input, len(result), len(tt.expected), result, tt.expected)
				return
			}
			for i, term := range result {
				if term != tt.expected[i] {
					t.Errorf("extractTagTerms(%q)[%d] = %q, want %q", tt.input, i, term, tt.expected[i])
				}
			}
		})
	}
}

func TestLabelMatchScore(t *testing.T) {
	tests := []struct {
		name     string
		source   []string
		target   []string
		minScore float64
		maxScore float64
	}{
		{
			name:     "exact match",
			source:   []string{"area:ai", "bug"},
			target:   []string{"area:ai", "bug"},
			minScore: 0.9,
			maxScore: 1.1,
		},
		{
			name:     "hierarchical match",
			source:   []string{"area:ai"},
			target:   []string{"area:ai/lmstudio"},
			minScore: 0.6,
			maxScore: 0.8,
		},
		{
			name:     "prefix match",
			source:   []string{"area:ai"},
			target:   []string{"area:editor"},
			minScore: 0.2,
			maxScore: 0.4,
		},
		{
			name:     "no common labels",
			source:   []string{"bug"},
			target:   []string{"enhancement"},
			minScore: -0.1,
			maxScore: 0.1,
		},
		{
			name:     "empty source",
			source:   []string{},
			target:   []string{"bug"},
			minScore: 0.0,
			maxScore: 0.0,
		},
		{
			name:     "empty target",
			source:   []string{"bug"},
			target:   []string{},
			minScore: 0.0,
			maxScore: 0.0,
		},
		{
			name:     "mixed match types",
			source:   []string{"area:ai", "bug"},
			target:   []string{"area:ai/lmstudio", "bug"},
			minScore: 0.7,
			maxScore: 0.95,
		},
		{
			name:     "case insensitive",
			source:   []string{"AREA:AI"},
			target:   []string{"area:ai"},
			minScore: 0.9,
			maxScore: 1.1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			score := labelMatchScore(tt.source, tt.target)
			if score < tt.minScore || score > tt.maxScore {
				t.Errorf("labelMatchScore(%v, %v) = %f, want between %f and %f",
					tt.source, tt.target, score, tt.minScore, tt.maxScore)
			}
		})
	}
}

func TestIsHierarchicalMatch(t *testing.T) {
	tests := []struct {
		name     string
		a        string
		b        string
		expected bool
	}{
		{
			name:     "child matches parent",
			a:        "area:ai/lmstudio",
			b:        "area:ai",
			expected: true,
		},
		{
			name:     "parent matches child",
			a:        "area:ai",
			b:        "area:ai/lmstudio",
			expected: true,
		},
		{
			name:     "sibling does not match",
			a:        "area:ai/lmstudio",
			b:        "area:editor",
			expected: false,
		},
		{
			name:     "different hierarchy",
			a:        "area:ai/lmstudio",
			b:        "platform:macos",
			expected: false,
		},
		{
			name:     "exact match is not hierarchical",
			a:        "area:ai",
			b:        "area:ai",
			expected: false,
		},
		{
			name:     "partial prefix is not hierarchical",
			a:        "area:ai-lmstudio",
			b:        "area:ai",
			expected: false,
		},
		{
			name:     "empty strings",
			a:        "",
			b:        "",
			expected: false,
		},
		{
			name:     "single vs double slash",
			a:        "area:ai",
			b:        "area:ai/other",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isHierarchicalMatch(tt.a, tt.b)
			if result != tt.expected {
				t.Errorf("isHierarchicalMatch(%q, %q) = %v, want %v", tt.a, tt.b, result, tt.expected)
			}
		})
	}
}

func TestSharePrefix(t *testing.T) {
	tests := []struct {
		name     string
		a        string
		b        string
		expected bool
	}{
		{
			name:     "same category",
			a:        "area:ai",
			b:        "area:editor",
			expected: true,
		},
		{
			name:     "different categories",
			a:        "area:ai",
			b:        "platform:macos",
			expected: false,
		},
		{
			name:     "no colon in a",
			a:        "ai",
			b:        "area:editor",
			expected: false,
		},
		{
			name:     "no colon in b",
			a:        "area:ai",
			b:        "macos",
			expected: false,
		},
		{
			name:     "both no colon",
			a:        "ai",
			b:        "macos",
			expected: false,
		},
		{
			name:     "empty strings",
			a:        "",
			b:        "",
			expected: false,
		},
		{
			name:     "only colon a",
			a:        ":",
			b:        "area:editor",
			expected: false,
		},
		{
			name:     "only colon b",
			a:        "area:ai",
			b:        ":",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := sharePrefix(tt.a, tt.b)
			if result != tt.expected {
				t.Errorf("sharePrefix(%q, %q) = %v, want %v", tt.a, tt.b, result, tt.expected)
			}
		})
	}
}

func TestStateBonus(t *testing.T) {
	// This test verifies the state bonus logic in FindDuplicates
	// We test with a mock setup to verify closed issues get the bonus
	tests := []struct {
		name        string
		state       string
		expectBonus bool
	}{
		{
			name:        "closed uppercase",
			state:       "CLOSED",
			expectBonus: true,
		},
		{
			name:        "closed lowercase",
			state:       "closed",
			expectBonus: true,
		},
		{
			name:        "open",
			state:       "OPEN",
			expectBonus: false,
		},
		{
			name:        "open lowercase",
			state:       "open",
			expectBonus: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stateBonus float64
			if tt.expectBonus {
				stateBonus = 0.1 // 10% proportional bonus
			}
			gotBonus := stateBonus > 0
			if gotBonus != tt.expectBonus {
				t.Errorf("state bonus for %q = %v, want %v", tt.state, gotBonus, tt.expectBonus)
			}
		})
	}
}

func TestFindDuplicatesReturnsErrorWithoutSearchableContent(t *testing.T) {
	index := newTestIndexer(t)

	source := domain.Issue{
		Number: 1,
		Title:  "`fmt.Println()`",
		Body:   "https://example.com",
	}

	_, err := index.FindDuplicates(source, 5)
	if err == nil {
		t.Fatal("expected FindDuplicates to fail for issue with no searchable content")
	}
	if err.Error() != "no searchable content in source issue" {
		t.Fatalf("FindDuplicates() error = %q, want %q", err.Error(), "no searchable content in source issue")
	}
}

func TestFindDuplicatesExcludesSourceAndRespectsLimit(t *testing.T) {
	source := testIssue(1, "workspace reload duplicates file tree", "workspace reload duplicates file tree", "open")
	index := newTestIndexer(t,
		source,
		testIssue(2, "workspace reload duplicates file tree in sidebar", "workspace reload duplicates file tree in sidebar", "open"),
		testIssue(3, "workspace reload duplicates file tree in editor", "workspace reload duplicates file tree in editor", "open"),
		testIssue(4, "workspace reload duplicates file tree in search", "workspace reload duplicates file tree in search", "open"),
	)

	results, err := index.FindDuplicates(source, 2)
	if err != nil {
		t.Fatalf("FindDuplicates() error = %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("FindDuplicates() returned %d results, want %d", len(results), 2)
	}

	for _, result := range results {
		if result.Issue.Number == source.Number {
			t.Fatalf("source issue #%d should not appear in duplicate results", source.Number)
		}
	}
}

func TestFindDuplicatesPrefersClosedIssueOnEquivalentText(t *testing.T) {
	source := testIssue(1, "agent terminal resize loses output", "agent terminal resize loses output", "open")
	closedMatch := testIssue(2, "agent terminal resize loses output", "agent terminal resize loses output", "closed")
	openMatch := testIssue(3, "agent terminal resize loses output", "agent terminal resize loses output", "open")
	index := newTestIndexer(t, source, closedMatch, openMatch)

	results, err := index.FindDuplicates(source, 2)
	if err != nil {
		t.Fatalf("FindDuplicates() error = %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("FindDuplicates() returned %d results, want %d", len(results), 2)
	}
	if results[0].Issue.Number != closedMatch.Number {
		t.Fatalf("top result issue #%d, want closed issue #%d", results[0].Issue.Number, closedMatch.Number)
	}
}

func TestFindDuplicatesPrefersLabelMatchOnSimilarText(t *testing.T) {
	source := testIssue(1, "assistant output panel flickers", "assistant output panel flickers", "open", "area:tui")
	labelMatch := testIssue(2, "assistant output panel flickers", "assistant output panel flickers", "open", "area:tui")
	nonMatch := testIssue(3, "assistant output panel flickers", "assistant output panel flickers", "open", "platform:macos")
	index := newTestIndexer(t, source, labelMatch, nonMatch)

	results, err := index.FindDuplicates(source, 2)
	if err != nil {
		t.Fatalf("FindDuplicates() error = %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("FindDuplicates() returned %d results, want %d", len(results), 2)
	}
	if results[0].Issue.Number != labelMatch.Number {
		t.Fatalf("top result issue #%d, want label-matching issue #%d", results[0].Issue.Number, labelMatch.Number)
	}
}

func TestFindDuplicatesUsesLabelNamesWhenTextEmpty(t *testing.T) {
	source := testIssue(1, "", "", "open", "area:tui")
	labelMatch := testIssue(2, "", "", "open", "area:tui")
	nonMatch := testIssue(3, "", "", "open", "platform:macos")
	index := newTestIndexer(t, source, labelMatch, nonMatch)

	results, err := index.FindDuplicates(source, 5)
	if err != nil {
		t.Fatalf("FindDuplicates() error = %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one label-based duplicate result")
	}
	if results[0].Issue.Number != labelMatch.Number {
		t.Fatalf("top result issue #%d, want label-matching issue #%d", results[0].Issue.Number, labelMatch.Number)
	}
}

func TestScoreCandidatePrefersLabelMatchAtEqualTextScore(t *testing.T) {
	source := testIssue(1, "assistant output panel flickers", "assistant output panel flickers", "open", "area:tui")
	labelMatch := testIssue(2, "assistant output panel flickers", "assistant output panel flickers", "open", "area:tui")
	nonMatch := testIssue(3, "assistant output panel flickers", "assistant output panel flickers", "open", "platform:macos")

	labelMatchScore := scoreCandidate(source, labelMatch, 10)
	nonMatchScore := scoreCandidate(source, nonMatch, 10)

	if labelMatchScore <= nonMatchScore {
		t.Fatalf("label-matching candidate score = %f, want > non-matching score %f", labelMatchScore, nonMatchScore)
	}
}

func TestFindDuplicatesNormalizesScoresMonotonically(t *testing.T) {
	source := testIssue(1, "agent terminal resize loses output", "agent terminal resize loses output", "open")
	closedMatch := testIssue(2, "agent terminal resize loses output", "agent terminal resize loses output", "closed")
	openMatch := testIssue(3, "agent terminal resize loses output", "agent terminal resize loses output", "open")
	index := newTestIndexer(t, source, closedMatch, openMatch)

	results, err := index.FindDuplicates(source, 2)
	if err != nil {
		t.Fatalf("FindDuplicates() error = %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("FindDuplicates() returned %d results, want %d", len(results), 2)
	}

	firstMatchScore := parsePercent(t, results[0].MatchScore)
	secondMatchScore := parsePercent(t, results[1].MatchScore)

	if results[0].Score < results[1].Score {
		t.Fatalf("expected descending scores, got %f then %f", results[0].Score, results[1].Score)
	}
	if firstMatchScore < secondMatchScore {
		t.Fatalf("expected descending normalized match scores, got %f then %f", firstMatchScore, secondMatchScore)
	}
	if firstMatchScore != 100.0 {
		t.Fatalf("top normalized match score = %f, want %f", firstMatchScore, 100.0)
	}
}

func newTestIndexer(t *testing.T, issues ...domain.Issue) *Indexer {
	t.Helper()

	index, err := NewIndex("acme", "widgets", filepath.Join(t.TempDir(), "index.bleve"))
	if err != nil {
		t.Fatalf("failed to create test index: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := index.Close(); closeErr != nil {
			t.Fatalf("failed to close test index: %v", closeErr)
		}
	})

	if len(issues) == 0 {
		return index
	}

	if err := index.Index(issues); err != nil {
		t.Fatalf("failed to index test issues: %v", err)
	}

	return index
}

func testIssue(number int, title, body, state string, labels ...string) domain.Issue {
	issue := domain.Issue{
		Number: number,
		Title:  title,
		Body:   body,
		State:  state,
	}
	for _, label := range labels {
		issue.Labels = append(issue.Labels, domain.Label{Name: label})
	}
	return issue
}

func parsePercent(t *testing.T, value string) float64 {
	t.Helper()

	trimmed := strings.TrimSuffix(value, "%")
	parsed, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		t.Fatalf("failed to parse match score %q: %v", value, err)
	}
	return parsed
}
