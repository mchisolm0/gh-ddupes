package keyword

import (
	"path/filepath"
	"testing"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
	"github.com/mchisolm0/gh-ddupes/internal/eval"
)

func TestRankingFixtureExpectedDuplicatesRankHighly(t *testing.T) {
	const searchLimit = 30

	fixture, err := eval.LoadRankingFixture(filepath.Join("..", "..", "..", "..", "testdata", "ranking", "zed-industries-zed.json"))
	if err != nil {
		t.Fatalf("failed to load ranking fixture: %v", err)
	}

	index, err := NewIndex(fixture.Repo.Owner, fixture.Repo.Name, filepath.Join(t.TempDir(), "index.bleve"))
	if err != nil {
		t.Fatalf("failed to create keyword index: %v", err)
	}
	defer func() {
		if closeErr := index.Close(); closeErr != nil {
			t.Fatalf("failed to close keyword index: %v", closeErr)
		}
	}()

	if err := index.Index(fixture.FixtureIssues()); err != nil {
		t.Fatalf("failed to index fixture issues: %v", err)
	}

	for _, current := range fixture.Cases {
		t.Run(current.Name, func(t *testing.T) {
			source, ok := fixture.IssueByNumber(current.SourceNumber)
			if !ok {
				t.Fatalf("missing source issue #%d", current.SourceNumber)
			}

			results, err := index.FindDuplicates(source, searchLimit)
			if err != nil {
				t.Fatalf("FindDuplicates() error = %v", err)
			}

			expectedRank, found := findRank(results, current.ExpectedNumber)
			if !found {
				t.Fatalf("expected issue #%d not found in top results %v", current.ExpectedNumber, topNumbers(results, searchLimit))
			}
			if expectedRank > current.MaxRank {
				t.Fatalf("expected issue #%d ranked %d, want <= %d. top results: %v", current.ExpectedNumber, expectedRank, current.MaxRank, topNumbers(results, searchLimit))
			}

			if rank, found := findRank(results, current.SourceNumber); found {
				t.Fatalf("source issue #%d should not appear in its own results, found at rank %d", current.SourceNumber, rank)
			}

			for _, negative := range current.NegativeControls {
				negativeRank, found := findRank(results, negative)
				if !found {
					continue
				}
				if negativeRank <= current.MaxRank && negativeRank < expectedRank {
					t.Fatalf("negative control issue #%d ranked %d ahead of expected issue #%d ranked %d. top results: %v", negative, negativeRank, current.ExpectedNumber, expectedRank, topNumbers(results, searchLimit))
				}
			}

			canonicalNumber := current.ExpectedNumber
			if current.CanonicalNumber != 0 {
				canonicalNumber = current.CanonicalNumber
			}
			if canonicalNumber != current.ExpectedNumber {
				canonicalRank, found := findRank(results, canonicalNumber)
				if !found {
					t.Fatalf("canonical issue #%d not found in top results %v", canonicalNumber, topNumbers(results, searchLimit))
				}
				t.Logf("canonical issue #%d ranked %d for source #%d", canonicalNumber, canonicalRank, current.SourceNumber)
			}
		})
	}
}

func findRank(results []domain.DuplicateMatch, number int) (rank int, found bool) {
	for idx, result := range results {
		if result.Issue.Number == number {
			return idx + 1, true
		}
	}
	return 0, false
}

func topNumbers(results []domain.DuplicateMatch, n int) []int {
	if n > len(results) {
		n = len(results)
	}
	numbers := make([]int, 0, n)
	for _, result := range results[:n] {
		numbers = append(numbers, result.Issue.Number)
	}
	return numbers
}
