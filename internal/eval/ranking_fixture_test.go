package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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
	for _, current := range fixture.Cases {
		if current.MaxRank <= 0 {
			t.Fatalf("expected positive MaxRank for case %q, got %d", current.Name, current.MaxRank)
		}
	}
}

func TestLoadRankingFixtureNormalizesMaxRank(t *testing.T) {
	fixture := validRankingFixture()
	fixture.Cases[0].MaxRank = 0
	fixture.Cases[0].NegativeControls = []int{6, 4}

	path := filepath.Join(t.TempDir(), "fixture.json")
	data, err := json.MarshalIndent(fixture, "", "  ")
	if err != nil {
		t.Fatalf("failed to encode fixture: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0644); err != nil {
		t.Fatalf("failed to write fixture: %v", err)
	}

	loaded, err := LoadRankingFixture(path)
	if err != nil {
		t.Fatalf("LoadRankingFixture() error = %v", err)
	}
	if loaded.Cases[0].MaxRank != DefaultMaxRank {
		t.Fatalf("expected MaxRank to default to %d, got %d", DefaultMaxRank, loaded.Cases[0].MaxRank)
	}
	if !slices.Equal(loaded.Cases[0].NegativeControls, []int{4, 6}) {
		t.Fatalf("expected sorted negative controls, got %v", loaded.Cases[0].NegativeControls)
	}
}

func TestSaveRankingFixtureNormalizesCloneWithoutMutatingInput(t *testing.T) {
	fixture := validRankingFixture()
	fixture.Cases[0].MaxRank = 0
	fixture.Cases[0].NegativeControls = []int{6, 4}

	path := filepath.Join(t.TempDir(), "fixture.json")
	if err := SaveRankingFixture(path, fixture); err != nil {
		t.Fatalf("SaveRankingFixture() error = %v", err)
	}

	if fixture.Cases[0].MaxRank != 0 {
		t.Fatalf("expected input MaxRank to remain 0, got %d", fixture.Cases[0].MaxRank)
	}
	if !slices.Equal(fixture.Cases[0].NegativeControls, []int{6, 4}) {
		t.Fatalf("expected input negative controls to remain unchanged, got %v", fixture.Cases[0].NegativeControls)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved fixture: %v", err)
	}

	var saved RankingFixture
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("failed to parse saved fixture: %v", err)
	}
	if saved.Cases[0].MaxRank != DefaultMaxRank {
		t.Fatalf("expected saved MaxRank to default to %d, got %d", DefaultMaxRank, saved.Cases[0].MaxRank)
	}
	if !slices.Equal(saved.Cases[0].NegativeControls, []int{4, 6}) {
		t.Fatalf("expected saved negative controls to be sorted, got %v", saved.Cases[0].NegativeControls)
	}
}

func TestNormalizeRankingFixture(t *testing.T) {
	fixture := validRankingFixture()
	fixture.Cases[0].MaxRank = 0
	fixture.Cases[0].NegativeControls = []int{6, 4}

	fixture.Normalize()

	if fixture.Cases[0].MaxRank != DefaultMaxRank {
		t.Fatalf("expected MaxRank to default to %d, got %d", DefaultMaxRank, fixture.Cases[0].MaxRank)
	}
	if !slices.Equal(fixture.Cases[0].NegativeControls, []int{4, 6}) {
		t.Fatalf("expected sorted negative controls, got %v", fixture.Cases[0].NegativeControls)
	}
}

func TestValidateRankingFixture(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*RankingFixture)
		wantErr string
	}{
		{
			name: "rejects unset max rank",
			mutate: func(f *RankingFixture) {
				f.Cases[0].MaxRank = 0
			},
			wantErr: "positive MaxRank",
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
			fixture := validRankingFixture()
			tt.mutate(fixture)

			err := ValidateRankingFixture(fixture)
			if tt.wantErr == "" && err != nil {
				t.Fatalf("ValidateRankingFixture() error = %v", err)
			}
			if tt.wantErr != "" && err == nil {
				t.Fatalf("expected error containing %q", tt.wantErr)
			}
			if err != nil && !contains(err.Error(), tt.wantErr) {
				got := err.Error()
				t.Fatalf("error %q does not contain %q", got, tt.wantErr)
			}
			if tt.name == "rejects unset max rank" && fixture.Cases[0].MaxRank != 0 {
				t.Fatalf("expected ValidateRankingFixture to leave MaxRank unchanged, got %d", fixture.Cases[0].MaxRank)
			}
		})
	}
}

func validRankingFixture() *RankingFixture {
	return &RankingFixture{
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
			{Name: "one", SourceNumber: 1, ExpectedNumber: 2, MaxRank: DefaultMaxRank, NegativeControls: []int{4, 6}},
			{Name: "two", SourceNumber: 3, ExpectedNumber: 4, MaxRank: DefaultMaxRank, NegativeControls: []int{2, 6}},
			{Name: "three", SourceNumber: 5, ExpectedNumber: 6, MaxRank: DefaultMaxRank, NegativeControls: []int{2, 4}},
			{Name: "four", SourceNumber: 7, ExpectedNumber: 8, MaxRank: DefaultMaxRank, NegativeControls: []int{2, 4}},
		},
	}
}

func contains(value, want string) bool {
	return strings.Contains(value, want)
}
