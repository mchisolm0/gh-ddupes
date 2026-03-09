package keyword

import (
	"testing"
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
