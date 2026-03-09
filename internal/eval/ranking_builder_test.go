package eval

import (
	"context"
	"testing"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

type fakeDuplicateSearchClient struct {
	page   *ClosedDuplicateIssuePage
	issues map[int]IssueRecord
}

func (f *fakeDuplicateSearchClient) SearchClosedDuplicateIssues(_ context.Context, _ domain.RepoRef, _ int, _ string) (*ClosedDuplicateIssuePage, error) {
	return f.page, nil
}

func (f *fakeDuplicateSearchClient) GetIssueDetails(_ context.Context, _ domain.RepoRef, number int) (*IssueRecord, error) {
	issue := f.issues[number]
	return &issue, nil
}

func TestRankingFixtureBuilderFiltersInvalidDuplicateCandidates(t *testing.T) {
	client := &fakeDuplicateSearchClient{
		page: &ClosedDuplicateIssuePage{
			Issues: []ClosedDuplicateIssue{
				{
					Source:      IssueRecord{Number: 101, Title: "File tree misses created files", State: "CLOSED"},
					StateReason: "DUPLICATE",
					DuplicateOf: &DuplicateTarget{Type: "Issue", Number: 201, Title: "Filesystem updates are not reflected"},
				},
				{
					Source:      IssueRecord{Number: 102, Title: "Missing duplicate target", State: "CLOSED"},
					StateReason: "DUPLICATE",
				},
				{
					Source:      IssueRecord{Number: 103, Title: "Duplicate of a pull request", State: "CLOSED"},
					StateReason: "DUPLICATE",
					DuplicateOf: &DuplicateTarget{Type: "PullRequest", Number: 999, Title: "Fix something"},
				},
				{
					Source:      IssueRecord{Number: 104, Title: "Closed for another reason", State: "CLOSED"},
					StateReason: "COMPLETED",
					DuplicateOf: &DuplicateTarget{Type: "Issue", Number: 204, Title: "Not a duplicate"},
				},
				{
					Source:      IssueRecord{Number: 105, Title: "Terminal text bug on resize", State: "CLOSED"},
					StateReason: "DUPLICATE",
					DuplicateOf: &DuplicateTarget{Type: "Issue", Number: 205, Title: "Terminal overwrites text when resized"},
				},
				{
					Source:      IssueRecord{Number: 106, Title: "Unsaved buffer lost when switching project", State: "CLOSED"},
					StateReason: "DUPLICATE",
					DuplicateOf: &DuplicateTarget{Type: "Issue", Number: 206, Title: "Workspace restore should be non-destructive"},
				},
				{
					Source:      IssueRecord{Number: 107, Title: "Large repos consume too much memory", State: "CLOSED"},
					StateReason: "DUPLICATE",
					DuplicateOf: &DuplicateTarget{Type: "Issue", Number: 207, Title: "Opening home directory uses too much CPU"},
				},
			},
		},
		issues: map[int]IssueRecord{
			201: {Number: 201, Title: "Filesystem updates are not reflected", State: "OPEN"},
			205: {Number: 205, Title: "Terminal overwrites text when resized", State: "OPEN"},
			206: {Number: 206, Title: "Workspace restore should be non-destructive", State: "OPEN"},
			207: {Number: 207, Title: "Opening home directory uses too much CPU", State: "OPEN"},
		},
	}

	builder := NewRankingFixtureBuilder(client)
	fixture, err := builder.Build(context.Background(), domain.RepoRef{Owner: "zed-industries", Name: "zed"}, BuildRankingFixtureOptions{
		SampleSize:  4,
		Seed:        1,
		SearchFirst: 7,
		SeedPairs: []DuplicateSeed{
			{SourceNumber: 101, ExpectedNumber: 201},
			{SourceNumber: 105, ExpectedNumber: 205},
			{SourceNumber: 106, ExpectedNumber: 206},
			{SourceNumber: 107, ExpectedNumber: 207},
		},
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	if len(fixture.Cases) != 4 {
		t.Fatalf("expected 4 ranking cases, got %d", len(fixture.Cases))
	}

	gotSources := make(map[int]struct{}, len(fixture.Cases))
	for _, current := range fixture.Cases {
		gotSources[current.SourceNumber] = struct{}{}
		if current.ExpectedNumber == 0 {
			t.Fatalf("case %#v missing expected number", current)
		}
	}

	validSources := []int{101, 105, 106, 107}
	for _, number := range validSources {
		if _, ok := gotSources[number]; !ok {
			t.Fatalf("expected valid source issue #%d to be selected", number)
		}
	}

	invalidSources := []int{102, 103, 104}
	for _, number := range invalidSources {
		if _, ok := gotSources[number]; ok {
			t.Fatalf("did not expect invalid source issue #%d to be selected", number)
		}
	}
}
