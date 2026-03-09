package eval

import (
	"context"
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

var titleTokenPattern = regexp.MustCompile(`[a-z0-9]+`)

type DuplicateSeed struct {
	SourceNumber   int
	ExpectedNumber int
}

type RankingCaseOverride struct {
	ExpectedNumber  int
	CanonicalNumber int
}

var DefaultDuplicateSeeds = []DuplicateSeed{
	{SourceNumber: 44779, ExpectedNumber: 38109},
	{SourceNumber: 48155, ExpectedNumber: 35780},
	{SourceNumber: 49461, ExpectedNumber: 7371},
	{SourceNumber: 47316, ExpectedNumber: 40018},
}

var DefaultCaseOverrides = map[int]RankingCaseOverride{
	49461: {ExpectedNumber: 15098, CanonicalNumber: 7371},
	48590: {ExpectedNumber: 34000, CanonicalNumber: 29970},
}

type BuildRankingFixtureOptions struct {
	SampleSize    int
	Seed          int64
	SearchFirst   int
	SeedPairs     []DuplicateSeed
	CaseOverrides map[int]RankingCaseOverride
}

type DuplicateSearchClient interface {
	SearchClosedDuplicateIssues(ctx context.Context, repo domain.RepoRef, first int, after string) (*ClosedDuplicateIssuePage, error)
	GetIssueDetails(ctx context.Context, repo domain.RepoRef, number int) (*IssueRecord, error)
}

type ClosedDuplicateIssuePage struct {
	Issues      []ClosedDuplicateIssue
	HasNextPage bool
	EndCursor   string
}

type ClosedDuplicateIssue struct {
	Source      IssueRecord
	StateReason string
	DuplicateOf *DuplicateTarget
}

type DuplicateTarget struct {
	Type   string
	Number int
	Title  string
}

type RankingFixtureBuilder struct {
	client DuplicateSearchClient
}

type rankingCandidate struct {
	Source    IssueRecord
	Expected  IssueRecord
	Canonical IssueRecord
}

func NewRankingFixtureBuilder(client DuplicateSearchClient) *RankingFixtureBuilder {
	return &RankingFixtureBuilder{client: client}
}

func (b *RankingFixtureBuilder) Build(ctx context.Context, repo domain.RepoRef, options BuildRankingFixtureOptions) (*RankingFixture, error) {
	if b.client == nil {
		return nil, fmt.Errorf("duplicate search client is nil")
	}

	options = normalizeBuildOptions(options)

	rawCandidates, err := b.collectCandidates(ctx, repo, options.SearchFirst)
	if err != nil {
		return nil, err
	}
	if len(rawCandidates) == 0 {
		return nil, fmt.Errorf("no duplicate ranking candidates found for %s/%s", repo.Owner, repo.Name)
	}

	expectedIssues, err := b.loadExpectedIssues(ctx, repo, rawCandidates)
	if err != nil {
		return nil, err
	}

	candidates := make([]rankingCandidate, 0, len(rawCandidates))
	for _, raw := range rawCandidates {
		expected, ok := expectedIssues[raw.DuplicateOf.Number]
		if !ok {
			continue
		}
		candidates = append(candidates, rankingCandidate{
			Source:    raw.Source,
			Expected:  expected,
			Canonical: expected,
		})
	}

	candidates, err = b.injectSeedCandidates(ctx, repo, candidates, options.SeedPairs)
	if err != nil {
		return nil, err
	}
	candidates, err = b.applyCaseOverrides(ctx, repo, candidates, options.CaseOverrides)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no fully materialized ranking candidates found for %s/%s", repo.Owner, repo.Name)
	}

	selected := curateRankingCandidates(candidates, options)
	if len(selected) == 0 {
		return nil, fmt.Errorf("no ranking candidates selected for %s/%s", repo.Owner, repo.Name)
	}

	fixture := &RankingFixture{
		Repo: RepoFixture{
			Owner: repo.Owner,
			Name:  repo.Name,
		},
		Issues: buildFixtureIssues(selected),
		Cases:  buildRankingCases(selected),
	}

	negativeControls, err := assignNegativeControls(fixture.Issues, fixture.Cases, options.Seed)
	if err != nil {
		return nil, err
	}
	for idx := range fixture.Cases {
		fixture.Cases[idx].NegativeControls = negativeControls[fixture.Cases[idx].SourceNumber]
	}

	fixture.Normalize()
	if err := ValidateRankingFixture(fixture); err != nil {
		return nil, err
	}

	return fixture, nil
}

func normalizeBuildOptions(options BuildRankingFixtureOptions) BuildRankingFixtureOptions {
	if options.SampleSize <= 0 {
		options.SampleSize = 12
	}
	if options.SearchFirst <= 0 {
		options.SearchFirst = 100
	}
	if options.Seed == 0 {
		options.Seed = 1
	}
	if len(options.SeedPairs) == 0 {
		options.SeedPairs = append([]DuplicateSeed(nil), DefaultDuplicateSeeds...)
	}
	if len(options.CaseOverrides) == 0 {
		options.CaseOverrides = make(map[int]RankingCaseOverride, len(DefaultCaseOverrides))
		for sourceNumber, override := range DefaultCaseOverrides {
			options.CaseOverrides[sourceNumber] = override
		}
	}
	return options
}

func (b *RankingFixtureBuilder) collectCandidates(ctx context.Context, repo domain.RepoRef, searchFirst int) ([]ClosedDuplicateIssue, error) {
	pageSize := 25
	if searchFirst < pageSize {
		pageSize = searchFirst
	}

	collected := make([]ClosedDuplicateIssue, 0, searchFirst)
	cursor := ""
	for len(collected) < searchFirst {
		first := pageSize
		remaining := searchFirst - len(collected)
		if remaining < first {
			first = remaining
		}

		page, err := b.client.SearchClosedDuplicateIssues(ctx, repo, first, cursor)
		if err != nil {
			return nil, fmt.Errorf("searching closed duplicate issues: %w", err)
		}

		collected = append(collected, filterClosedDuplicateIssues(page.Issues)...)
		if !page.HasNextPage || page.EndCursor == "" {
			break
		}
		cursor = page.EndCursor
	}

	seen := make(map[int]struct{}, len(collected))
	deduped := make([]ClosedDuplicateIssue, 0, len(collected))
	for _, candidate := range collected {
		if _, ok := seen[candidate.Source.Number]; ok {
			continue
		}
		seen[candidate.Source.Number] = struct{}{}
		deduped = append(deduped, candidate)
	}

	return deduped, nil
}

func (b *RankingFixtureBuilder) loadExpectedIssues(ctx context.Context, repo domain.RepoRef, candidates []ClosedDuplicateIssue) (map[int]IssueRecord, error) {
	issues := make(map[int]IssueRecord)
	for _, candidate := range candidates {
		if candidate.DuplicateOf == nil || candidate.DuplicateOf.Number == 0 {
			continue
		}
		if _, ok := issues[candidate.DuplicateOf.Number]; ok {
			continue
		}

		record, err := b.client.GetIssueDetails(ctx, repo, candidate.DuplicateOf.Number)
		if err != nil {
			return nil, fmt.Errorf("fetching canonical issue #%d: %w", candidate.DuplicateOf.Number, err)
		}
		issues[candidate.DuplicateOf.Number] = *record
	}
	return issues, nil
}

func (b *RankingFixtureBuilder) injectSeedCandidates(ctx context.Context, repo domain.RepoRef, candidates []rankingCandidate, seeds []DuplicateSeed) ([]rankingCandidate, error) {
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		seen[seedKey(candidate.Source.Number, candidate.Expected.Number)] = struct{}{}
	}

	for _, seed := range seeds {
		key := seedKey(seed.SourceNumber, seed.ExpectedNumber)
		if _, ok := seen[key]; ok {
			continue
		}

		source, err := b.client.GetIssueDetails(ctx, repo, seed.SourceNumber)
		if err != nil {
			return nil, fmt.Errorf("fetching seeded source issue #%d: %w", seed.SourceNumber, err)
		}
		expected, err := b.client.GetIssueDetails(ctx, repo, seed.ExpectedNumber)
		if err != nil {
			return nil, fmt.Errorf("fetching seeded canonical issue #%d: %w", seed.ExpectedNumber, err)
		}

		candidates = append(candidates, rankingCandidate{
			Source:    normalizeIssueRecord(*source),
			Expected:  normalizeIssueRecord(*expected),
			Canonical: normalizeIssueRecord(*expected),
		})
		seen[key] = struct{}{}
	}

	return candidates, nil
}

func (b *RankingFixtureBuilder) applyCaseOverrides(ctx context.Context, repo domain.RepoRef, candidates []rankingCandidate, overrides map[int]RankingCaseOverride) ([]rankingCandidate, error) {
	if len(overrides) == 0 {
		return candidates, nil
	}

	cache := make(map[int]IssueRecord)
	for idx := range candidates {
		override, ok := overrides[candidates[idx].Source.Number]
		if !ok {
			continue
		}

		expected, err := b.loadIssueRecord(ctx, repo, override.ExpectedNumber, cache)
		if err != nil {
			return nil, fmt.Errorf("fetching override expected issue #%d: %w", override.ExpectedNumber, err)
		}
		candidates[idx].Expected = expected

		canonicalNumber := override.CanonicalNumber
		if canonicalNumber == 0 {
			canonicalNumber = override.ExpectedNumber
		}
		canonical, err := b.loadIssueRecord(ctx, repo, canonicalNumber, cache)
		if err != nil {
			return nil, fmt.Errorf("fetching override canonical issue #%d: %w", canonicalNumber, err)
		}
		candidates[idx].Canonical = canonical
	}

	return candidates, nil
}

func (b *RankingFixtureBuilder) loadIssueRecord(ctx context.Context, repo domain.RepoRef, number int, cache map[int]IssueRecord) (IssueRecord, error) {
	if record, ok := cache[number]; ok {
		return record, nil
	}

	record, err := b.client.GetIssueDetails(ctx, repo, number)
	if err != nil {
		return IssueRecord{}, err
	}
	normalized := normalizeIssueRecord(*record)
	cache[number] = normalized
	return normalized, nil
}

func filterClosedDuplicateIssues(issues []ClosedDuplicateIssue) []ClosedDuplicateIssue {
	filtered := make([]ClosedDuplicateIssue, 0, len(issues))
	for _, issue := range issues {
		if !strings.EqualFold(issue.StateReason, "DUPLICATE") {
			continue
		}
		if issue.DuplicateOf == nil {
			continue
		}
		if issue.DuplicateOf.Type != "Issue" {
			continue
		}
		if issue.DuplicateOf.Number <= 0 || issue.Source.Number <= 0 {
			continue
		}
		filtered = append(filtered, issue)
	}
	return filtered
}

func curateRankingCandidates(candidates []rankingCandidate, options BuildRankingFixtureOptions) []rankingCandidate {
	if len(candidates) == 0 {
		return nil
	}

	bySeed := make(map[string]rankingCandidate, len(candidates))
	for _, candidate := range candidates {
		bySeed[seedKey(candidate.Source.Number, candidate.Expected.Number)] = candidate
	}

	selected := make([]rankingCandidate, 0, min(options.SampleSize, len(candidates)))
	selectedSources := make(map[int]struct{})
	canonicalCounts := make(map[int]int)

	for _, seed := range options.SeedPairs {
		candidate, ok := bySeed[seedKey(seed.SourceNumber, seed.ExpectedNumber)]
		if !ok {
			continue
		}
		if canonicalCounts[candidate.Expected.Number] >= 2 {
			continue
		}
		selected = append(selected, candidate)
		selectedSources[candidate.Source.Number] = struct{}{}
		canonicalCounts[candidate.Expected.Number]++
		if len(selected) >= options.SampleSize {
			return selected
		}
	}

	remaining := make([]rankingCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if _, ok := selectedSources[candidate.Source.Number]; ok {
			continue
		}
		remaining = append(remaining, candidate)
	}

	random := rand.New(rand.NewSource(options.Seed))
	order := random.Perm(len(remaining))
	ordered := make([]rankingCandidate, 0, len(remaining))
	for _, idx := range order {
		ordered = append(ordered, remaining[idx])
	}

	for len(selected) < options.SampleSize {
		bestIdx := -1
		bestScore := -1
		for idx, candidate := range ordered {
			if candidate.Source.Number == 0 {
				continue
			}
			if canonicalCounts[candidate.Expected.Number] >= 2 {
				continue
			}

			score := candidateNoveltyScore(candidate, selected)
			if score > bestScore {
				bestScore = score
				bestIdx = idx
			}
		}
		if bestIdx == -1 {
			break
		}

		chosen := ordered[bestIdx]
		selected = append(selected, chosen)
		canonicalCounts[chosen.Expected.Number]++
		ordered[bestIdx].Source.Number = 0
	}

	return selected
}

func buildFixtureIssues(candidates []rankingCandidate) []IssueRecord {
	issueMap := make(map[int]IssueRecord, len(candidates)*2)
	for _, candidate := range candidates {
		issueMap[candidate.Source.Number] = normalizeIssueRecord(candidate.Source)
		issueMap[candidate.Expected.Number] = normalizeIssueRecord(candidate.Expected)
		issueMap[candidate.Canonical.Number] = normalizeIssueRecord(candidate.Canonical)
	}

	numbers := make([]int, 0, len(issueMap))
	for number := range issueMap {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)

	issues := make([]IssueRecord, 0, len(numbers))
	for _, number := range numbers {
		issues = append(issues, issueMap[number])
	}

	return issues
}

func buildRankingCases(candidates []rankingCandidate) []RankingCase {
	cases := make([]RankingCase, 0, len(candidates))
	for _, candidate := range candidates {
		current := RankingCase{
			Name:           fmt.Sprintf("#%d -> #%d", candidate.Source.Number, candidate.Expected.Number),
			SourceNumber:   candidate.Source.Number,
			ExpectedNumber: candidate.Expected.Number,
			MaxRank:        DefaultMaxRank,
		}
		if candidate.Canonical.Number != 0 && candidate.Canonical.Number != candidate.Expected.Number {
			current.CanonicalNumber = candidate.Canonical.Number
			current.Name = fmt.Sprintf("#%d -> #%d (canonical #%d)", candidate.Source.Number, candidate.Expected.Number, candidate.Canonical.Number)
		}
		cases = append(cases, current)
	}
	return cases
}

func assignNegativeControls(issues []IssueRecord, cases []RankingCase, seed int64) (map[int][]int, error) {
	issueMap := make(map[int]IssueRecord, len(issues))
	clusterByIssue := make(map[int]int)
	for _, issue := range issues {
		issueMap[issue.Number] = issue
	}
	for _, current := range cases {
		clusterID := current.ExpectedNumber
		if current.CanonicalNumber != 0 {
			clusterID = current.CanonicalNumber
			clusterByIssue[current.CanonicalNumber] = clusterID
		}
		clusterByIssue[current.SourceNumber] = clusterID
		clusterByIssue[current.ExpectedNumber] = clusterID
	}

	controls := make(map[int][]int, len(cases))
	for _, current := range cases {
		source := issueMap[current.SourceNumber]
		candidates := make([]IssueRecord, 0, len(issues))
		clusterID := current.ExpectedNumber
		if current.CanonicalNumber != 0 {
			clusterID = current.CanonicalNumber
		}
		for _, issue := range issues {
			if issue.Number == current.SourceNumber || issue.Number == current.ExpectedNumber {
				continue
			}
			if current.CanonicalNumber != 0 && issue.Number == current.CanonicalNumber {
				continue
			}
			if clusterByIssue[issue.Number] == clusterID {
				continue
			}
			candidates = append(candidates, issue)
		}
		if len(candidates) < 2 {
			return nil, fmt.Errorf("not enough unrelated issues to assign negative controls for source #%d", current.SourceNumber)
		}

		random := rand.New(rand.NewSource(seed + int64(current.SourceNumber)))
		random.Shuffle(len(candidates), func(i, j int) {
			candidates[i], candidates[j] = candidates[j], candidates[i]
		})

		sort.SliceStable(candidates, func(i, j int) bool {
			overlapI := titleTokenOverlap(source.Title, candidates[i].Title)
			overlapJ := titleTokenOverlap(source.Title, candidates[j].Title)
			if overlapI != overlapJ {
				return overlapI < overlapJ
			}
			return candidates[i].Number < candidates[j].Number
		})

		controls[current.SourceNumber] = []int{candidates[0].Number, candidates[1].Number}
		slices.Sort(controls[current.SourceNumber])
	}

	return controls, nil
}

func candidateNoveltyScore(candidate rankingCandidate, selected []rankingCandidate) int {
	seenTokens := make(map[string]struct{})
	seenLabels := make(map[string]struct{})
	for _, current := range selected {
		for _, token := range candidateTokens(current) {
			seenTokens[token] = struct{}{}
		}
		for _, label := range candidateLabels(current) {
			seenLabels[label] = struct{}{}
		}
	}

	score := 0
	for _, token := range candidateTokens(candidate) {
		if _, ok := seenTokens[token]; ok {
			continue
		}
		score += 2
	}
	for _, label := range candidateLabels(candidate) {
		if _, ok := seenLabels[label]; ok {
			continue
		}
		score++
	}
	return score
}

func candidateTokens(candidate rankingCandidate) []string {
	tokens := append(tokenizeTitle(candidate.Source.Title), tokenizeTitle(candidate.Expected.Title)...)
	if candidate.Canonical.Number != 0 && candidate.Canonical.Number != candidate.Expected.Number {
		tokens = append(tokens, tokenizeTitle(candidate.Canonical.Title)...)
	}
	return uniqueStrings(tokens)
}

func candidateLabels(candidate rankingCandidate) []string {
	labels := append(append([]string{}, candidate.Source.Labels...), candidate.Expected.Labels...)
	if candidate.Canonical.Number != 0 && candidate.Canonical.Number != candidate.Expected.Number {
		labels = append(labels, candidate.Canonical.Labels...)
	}
	return uniqueStrings(labels)
}

func titleTokenOverlap(a, b string) int {
	tokensA := make(map[string]struct{})
	for _, token := range tokenizeTitle(a) {
		tokensA[token] = struct{}{}
	}

	overlap := 0
	for _, token := range tokenizeTitle(b) {
		if _, ok := tokensA[token]; ok {
			overlap++
		}
	}
	return overlap
}

func tokenizeTitle(title string) []string {
	matches := titleTokenPattern.FindAllString(strings.ToLower(title), -1)
	filtered := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) < 3 {
			continue
		}
		filtered = append(filtered, match)
	}
	return uniqueStrings(filtered)
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func normalizeIssueRecord(record IssueRecord) IssueRecord {
	record.Title = strings.TrimSpace(record.Title)
	record.Body = strings.TrimSpace(record.Body)
	record.Comments = strings.TrimSpace(record.Comments)
	record.State = strings.TrimSpace(record.State)
	record.Labels = uniqueStrings(record.Labels)
	slices.Sort(record.Labels)
	return record
}

func seedKey(sourceNumber, expectedNumber int) string {
	return fmt.Sprintf("%d:%d", sourceNumber, expectedNumber)
}

type GitHubDuplicateSearchClient struct {
	client *api.GraphQLClient
}

func NewGitHubDuplicateSearchClient() (*GitHubDuplicateSearchClient, error) {
	client, err := api.NewGraphQLClient(api.ClientOptions{})
	if err != nil {
		return nil, fmt.Errorf("creating GitHub GraphQL client: %w", err)
	}
	return &GitHubDuplicateSearchClient{client: client}, nil
}

func (c *GitHubDuplicateSearchClient) SearchClosedDuplicateIssues(ctx context.Context, repo domain.RepoRef, first int, after string) (*ClosedDuplicateIssuePage, error) {
	var response duplicateSearchResponse
	variables := map[string]any{
		"query": fmt.Sprintf("repo:%s/%s is:issue is:closed reason:duplicate", repo.Owner, repo.Name),
		"first": first,
		"after": after,
	}

	if err := c.client.DoWithContext(ctx, duplicateSearchQuery, variables, &response); err != nil {
		return nil, err
	}

	page := &ClosedDuplicateIssuePage{
		HasNextPage: response.Search.PageInfo.HasNextPage,
		EndCursor:   response.Search.PageInfo.EndCursor,
		Issues:      make([]ClosedDuplicateIssue, 0, len(response.Search.Nodes)),
	}

	for _, node := range response.Search.Nodes {
		issue := ClosedDuplicateIssue{
			Source: IssueRecord{
				Number:   node.Number,
				Title:    node.Title,
				Body:     node.Body,
				Comments: joinCommentBodies(node.Comments.Nodes),
				State:    node.State,
				Labels:   extractLabelNames(node.Labels.Nodes),
			},
			StateReason: node.StateReason,
		}

		for _, timelineNode := range node.TimelineItems.Nodes {
			if !strings.EqualFold(timelineNode.StateReason, "DUPLICATE") || timelineNode.DuplicateOf == nil {
				continue
			}
			target := timelineNode.DuplicateOf
			issue.DuplicateOf = &DuplicateTarget{
				Type:   target.TypeName,
				Number: target.Number,
				Title:  target.Title,
			}
			break
		}

		page.Issues = append(page.Issues, normalizeClosedDuplicateIssue(issue))
	}

	return page, nil
}

func (c *GitHubDuplicateSearchClient) GetIssueDetails(ctx context.Context, repo domain.RepoRef, number int) (*IssueRecord, error) {
	var response issueDetailsResponse
	variables := map[string]any{
		"owner":  repo.Owner,
		"name":   repo.Name,
		"number": number,
	}

	if err := c.client.DoWithContext(ctx, issueDetailsQuery, variables, &response); err != nil {
		return nil, err
	}

	issue := response.Repository.Issue
	record := normalizeIssueRecord(IssueRecord{
		Number:   issue.Number,
		Title:    issue.Title,
		Body:     issue.Body,
		Comments: joinCommentBodies(issue.Comments.Nodes),
		State:    issue.State,
		Labels:   extractLabelNames(issue.Labels.Nodes),
	})
	return &record, nil
}

func normalizeClosedDuplicateIssue(issue ClosedDuplicateIssue) ClosedDuplicateIssue {
	issue.Source = normalizeIssueRecord(issue.Source)
	issue.StateReason = strings.TrimSpace(issue.StateReason)
	if issue.DuplicateOf != nil {
		issue.DuplicateOf.Type = strings.TrimSpace(issue.DuplicateOf.Type)
		issue.DuplicateOf.Title = strings.TrimSpace(issue.DuplicateOf.Title)
	}
	return issue
}

func extractLabelNames(labels []struct{ Name string }) []string {
	names := make([]string, 0, len(labels))
	for _, label := range labels {
		names = append(names, label.Name)
	}
	return names
}

func joinCommentBodies(comments []struct{ Body string }) string {
	parts := make([]string, 0, len(comments))
	for _, comment := range comments {
		body := strings.TrimSpace(comment.Body)
		if body == "" {
			continue
		}
		parts = append(parts, body)
	}
	return strings.Join(parts, "\n\n")
}

const duplicateSearchQuery = `
query SearchClosedDuplicateIssues($query: String!, $first: Int!, $after: String) {
  search(query: $query, type: ISSUE, first: $first, after: $after) {
    pageInfo {
      hasNextPage
      endCursor
    }
    nodes {
      ... on Issue {
        number
        title
        body
        state
        stateReason
        labels(first: 20) {
          nodes {
            name
          }
        }
        comments(first: 50) {
          nodes {
            body
          }
        }
        timelineItems(last: 5, itemTypes: [CLOSED_EVENT]) {
          nodes {
            ... on ClosedEvent {
              stateReason
              duplicateOf {
                __typename
                ... on Issue {
                  number
                  title
                }
                ... on PullRequest {
                  number
                  title
                }
              }
            }
          }
        }
      }
    }
  }
}
`

const issueDetailsQuery = `
query GetIssueDetails($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    issue(number: $number) {
      number
      title
      body
      state
      labels(first: 20) {
        nodes {
          name
        }
      }
      comments(first: 50) {
        nodes {
          body
        }
      }
    }
  }
}
`

type duplicateSearchResponse struct {
	Search struct {
		PageInfo struct {
			HasNextPage bool
			EndCursor   string
		}
		Nodes []struct {
			Number      int
			Title       string
			Body        string
			State       string
			StateReason string
			Labels      struct {
				Nodes []struct {
					Name string
				}
			}
			Comments struct {
				Nodes []struct {
					Body string
				}
			}
			TimelineItems struct {
				Nodes []struct {
					StateReason string
					DuplicateOf *struct {
						TypeName string `json:"__typename"`
						Number   int
						Title    string
					}
				}
			}
		}
	}
}

type issueDetailsResponse struct {
	Repository struct {
		Issue struct {
			Number int
			Title  string
			Body   string
			State  string
			Labels struct {
				Nodes []struct {
					Name string
				}
			}
			Comments struct {
				Nodes []struct {
					Body string
				}
			}
		}
	}
}
