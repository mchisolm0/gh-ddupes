package eval

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRankingFixture(t *testing.T) {
	fixture, err := LoadRankingFixture(filepath.Join("..", "..", "testdata", "ranking", "zed-industries-zed.json"))
	if err != nil {
		t.Fatalf("failed to load ranking fixture: %v", err)
	}

	if fixture.Repo.Owner != "zed-industries" || fixture.Repo.Name != "zed" {
		t.Fatalf("unexpected repo fixture: %#v", fixture.Repo)
	}
	if len(fixture.Cases) < 4 {
		t.Fatalf("expected at least 4 ranking cases, got %d", len(fixture.Cases))
	}
	if len(fixture.Issues) == 0 {
		t.Fatal("expected ranking fixture issues")
	}
}

func TestValidateRankingFixture(t *testing.T) {
	base := &RankingFixture{
		Repo: RepoFixture{Owner: "zed-industries", Name: "zed"},
		Issues: []IssueRecord{
			{Number: 1, Title: "Source one", State: "CLOSED"},
			{Number: 2, Title: "Canonical one", State: "OPEN"},
			{Number: 3, Title: "Source two", State: "CLOSED"},
			{Number: 4, Title: "Canonical two", State: "OPEN"},
			{Number: 5, Title: "Source three", State: "CLOSED"},
			{Number: 6, Title: "Canonical three", State: "OPEN"},
			{Number: 7, Title: "Source four", State: "CLOSED"},
			{Number: 8, Title: "Canonical four", State: "OPEN"},
		},
		Cases: []RankingCase{
			{Name: "one", SourceNumber: 1, ExpectedNumber: 2, NegativeControls: []int{4, 6}},
			{Name: "two", SourceNumber: 3, ExpectedNumber: 4, NegativeControls: []int{2, 6}},
			{Name: "three", SourceNumber: 5, ExpectedNumber: 6, NegativeControls: []int{2, 4}},
			{Name: "four", SourceNumber: 7, ExpectedNumber: 8, NegativeControls: []int{2, 4}},
		},
	}

	tests := []struct {
		name    string
		mutate  func(*RankingFixture)
		wantErr string
	}{
		{
			name: "defaults max rank",
			mutate: func(f *RankingFixture) {
				f.Cases[0].MaxRank = 0
			},
		},
		{
			name: "rejects empty repo",
			mutate: func(f *RankingFixture) {
				f.Repo.Owner = ""
			},
			wantErr: "repo owner/name",
		},
		{
			name: "rejects duplicate issues",
			mutate: func(f *RankingFixture) {
				f.Issues = append(f.Issues, IssueRecord{Number: 1, Title: "duplicate"})
			},
			wantErr: "duplicate issue",
		},
		{
			name: "rejects missing expected issue",
			mutate: func(f *RankingFixture) {
				f.Cases[0].ExpectedNumber = 99
			},
			wantErr: "missing expected issue",
		},
		{
			name: "rejects identical source and expected",
			mutate: func(f *RankingFixture) {
				f.Cases[0].ExpectedNumber = 1
			},
			wantErr: "same source and expected",
		},
		{
			name: "rejects invalid negative control",
			mutate: func(f *RankingFixture) {
				f.Cases[0].NegativeControls = []int{2, 4}
			},
			wantErr: "cannot equal source or expected",
		},
		{
			name: "rejects missing negative control issue",
			mutate: func(f *RankingFixture) {
				f.Cases[0].NegativeControls = []int{4, 99}
			},
			wantErr: "missing negative control issue",
		},
		{
			name: "rejects wrong negative control count",
			mutate: func(f *RankingFixture) {
				f.Cases[0].NegativeControls = []int{4}
			},
			wantErr: "exactly 2 negative controls",
		},
		{
			name: "rejects missing canonical issue",
			mutate: func(f *RankingFixture) {
				f.Cases[0].CanonicalNumber = 99
			},
			wantErr: "missing canonical issue",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := cloneRankingFixture(base)
			tt.mutate(fixture)

			err := ValidateRankingFixture(fixture)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateRankingFixture() error = %v", err)
				}
				if fixture.Cases[0].MaxRank != DefaultMaxRank {
					t.Fatalf("expected MaxRank to default to %d, got %d", DefaultMaxRank, fixture.Cases[0].MaxRank)
				}
				return
			}

			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErr)
			}
			if got := err.Error(); !contains(got, tt.wantErr) {
				t.Fatalf("error %q does not contain %q", got, tt.wantErr)
			}
		})
	}
}

func cloneRankingFixture(source *RankingFixture) *RankingFixture {
	fixture := &RankingFixture{
		Repo: source.Repo,
	}
	fixture.Issues = append([]IssueRecord(nil), source.Issues...)
	fixture.Cases = make([]RankingCase, len(source.Cases))
	for idx, current := range source.Cases {
		copyCase := current
		copyCase.NegativeControls = append([]int(nil), current.NegativeControls...)
		fixture.Cases[idx] = copyCase
	}
	return fixture
}

func contains(value, want string) bool {
	return strings.Contains(value, want)
}
