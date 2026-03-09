package app

import (
	"context"
	"fmt"
	"sort"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

const (
	keywordWeight  = 0.4
	semanticWeight = 0.6
)

func (s *Service) FindDuplicates(issue domain.Issue, limit int) <-chan Event {
	ch := make(chan Event, 4)

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer close(ch)
		s.configureRateLimitCallback(ch)

		keywordResults, err := s.keyword.FindDuplicates(issue, limit)
		if err != nil {
			ch <- Failed{Operation: "find duplicates", Err: err}
			return
		}

		results := keywordResults
		if s.semantic != nil {
			if hybridResults, hybridErr := s.hybridSearch(context.Background(), issue, keywordResults, limit); hybridErr == nil {
				results = hybridResults
			}
		}

		ch <- DuplicatesFound{Source: issue, Duplicates: results}
	}()

	return ch
}

func (s *Service) hybridSearch(
	ctx context.Context,
	source domain.Issue,
	keywordResults []domain.DuplicateMatch,
	limit int,
) ([]domain.DuplicateMatch, error) {
	queryText := source.Title + "\n" + source.Body
	semanticResults, err := s.semantic.Query(ctx, queryText, limit*2)
	if err != nil {
		return nil, err
	}

	keywordScores := make(map[int]float64, len(keywordResults))
	keywordIssues := make(map[int]domain.Issue, len(keywordResults))
	maxKeywordScore := 0.0
	for _, result := range keywordResults {
		keywordScores[result.Issue.Number] = result.Score
		keywordIssues[result.Issue.Number] = result.Issue
		if result.Score > maxKeywordScore {
			maxKeywordScore = result.Score
		}
	}

	semanticScores := make(map[int]float64, len(semanticResults))
	for _, result := range semanticResults {
		semanticScores[result.IssueNumber] = float64(result.Score)
	}

	type merged struct {
		Issue domain.Issue
		Score float64
	}

	allIssues := make(map[int]struct{})
	for issueNumber := range keywordScores {
		allIssues[issueNumber] = struct{}{}
	}
	for issueNumber := range semanticScores {
		allIssues[issueNumber] = struct{}{}
	}

	results := make([]merged, 0, len(allIssues))
	for issueNumber := range allIssues {
		if issueNumber == source.Number {
			continue
		}

		normalizedKeyword := 0.0
		if maxKeywordScore > 0 {
			normalizedKeyword = keywordScores[issueNumber] / maxKeywordScore
		}
		combinedScore := (keywordWeight * normalizedKeyword) + (semanticWeight * semanticScores[issueNumber])

		issue, ok := keywordIssues[issueNumber]
		if !ok {
			storedIssue, getErr := s.store.GetIssue(issueNumber)
			if getErr == nil && storedIssue != nil {
				issue = *storedIssue
			} else {
				issue = domain.Issue{Number: issueNumber}
			}
		}

		results = append(results, merged{Issue: issue, Score: combinedScore})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	maxCombined := 0.0
	if len(results) > 0 {
		maxCombined = results[0].Score
	}

	matches := make([]domain.DuplicateMatch, 0, limit)
	for _, result := range results {
		matchScore := "0.0%"
		if maxCombined > 0 {
			matchScore = formatPercent(result.Score / maxCombined * 100)
		}
		matches = append(matches, domain.DuplicateMatch{
			Issue:      result.Issue,
			Score:      result.Score,
			MatchScore: matchScore,
		})
		if len(matches) >= limit {
			break
		}
	}

	return matches, nil
}

func formatPercent(value float64) string {
	return fmt.Sprintf("%.1f%%", value)
}
