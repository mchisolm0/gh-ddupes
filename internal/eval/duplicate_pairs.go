package eval

import (
	"context"
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/app"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

type IssueSummary struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
	State  string `json:"state,omitempty"`
}

type DuplicatePair struct {
	Canonical IssueSummary `json:"canonical"`
	Duplicate IssueSummary `json:"duplicate"`
}

var duplicatePattern = regexp.MustCompile(`(?i)(?:duplicate|duplicates)\s+(?:of\s+)?#?(\d+)`)

type PairMiner struct {
	source app.IssueSource
}

func NewPairMiner(source app.IssueSource) *PairMiner {
	return &PairMiner{source: source}
}

func (m *PairMiner) Mine(ctx context.Context, repo domain.RepoRef, scanLimit int) ([]DuplicatePair, error) {
	if scanLimit <= 0 {
		scanLimit = 1000
	}

	cursor := ""
	scanned := 0
	issueMap := make(map[int]domain.Issue)
	duplicates := make(map[int]map[int]struct{})

	for scanned < scanLimit {
		page, err := m.source.FetchIssues(ctx, repo, cursor, 100)
		if err != nil {
			return nil, err
		}
		if len(page.Issues) == 0 {
			break
		}

		for _, issue := range page.Issues {
			scanned++
			if scanned > scanLimit {
				break
			}
			if issue.IsOpen() {
				continue
			}
			issueMap[issue.Number] = issue
			recordDuplicateRefs(duplicates, issue.Number, issue.Body)
			recordDuplicateRefs(duplicates, issue.Number, issue.Comments)
		}

		if !page.HasNextPage {
			break
		}
		cursor = page.NextCursor
	}

	pairs := make([]DuplicatePair, 0)
	for canonicalNumber, duplicateNumbers := range duplicates {
		canonical, ok := issueMap[canonicalNumber]
		if !ok {
			continue
		}
		for duplicateNumber := range duplicateNumbers {
			duplicate, ok := issueMap[duplicateNumber]
			if !ok {
				continue
			}
			pairs = append(pairs, DuplicatePair{
				Canonical: summarizeIssue(canonical),
				Duplicate: summarizeIssue(duplicate),
			})
		}
	}

	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].Canonical.Number == pairs[j].Canonical.Number {
			return pairs[i].Duplicate.Number < pairs[j].Duplicate.Number
		}
		return pairs[i].Canonical.Number < pairs[j].Canonical.Number
	})

	return pairs, nil
}

func SamplePairs(pairs []DuplicatePair, size int, seed int64) []DuplicatePair {
	if size <= 0 || size >= len(pairs) {
		return pairs
	}
	if seed == 0 {
		seed = time.Now().UnixNano()
	}

	random := rand.New(rand.NewSource(seed))
	indexes := random.Perm(len(pairs))[:size]
	sample := make([]DuplicatePair, 0, size)
	for _, idx := range indexes {
		sample = append(sample, pairs[idx])
	}

	sort.Slice(sample, func(i, j int) bool {
		if sample[i].Canonical.Number == sample[j].Canonical.Number {
			return sample[i].Duplicate.Number < sample[j].Duplicate.Number
		}
		return sample[i].Canonical.Number < sample[j].Canonical.Number
	})

	return sample
}

func summarizeIssue(issue domain.Issue) IssueSummary {
	return IssueSummary{
		Number: issue.Number,
		Title:  issue.Title,
		Body:   issue.Body,
		State:  issue.State,
	}
}

func recordDuplicateRefs(result map[int]map[int]struct{}, issueNumber int, text string) {
	for _, match := range duplicatePattern.FindAllStringSubmatch(text, -1) {
		if len(match) < 2 {
			continue
		}
		var canonicalNumber int
		_, err := fmt.Sscanf(match[1], "%d", &canonicalNumber)
		if err != nil || canonicalNumber == 0 || canonicalNumber == issueNumber {
			continue
		}
		if _, ok := result[canonicalNumber]; !ok {
			result[canonicalNumber] = make(map[int]struct{})
		}
		result[canonicalNumber][issueNumber] = struct{}{}
	}
}
