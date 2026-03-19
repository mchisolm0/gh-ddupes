package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

const DefaultMaxRank = 5

type RankingFixture struct {
	Repo   RepoFixture   `json:"repo"`
	Issues []IssueRecord `json:"issues"`
	Cases  []RankingCase `json:"cases"`
}

type RepoFixture struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

type IssueRecord struct {
	Number   int      `json:"number"`
	Title    string   `json:"title"`
	Body     string   `json:"body,omitempty"`
	Comments string   `json:"comments,omitempty"`
	State    string   `json:"state,omitempty"`
	Labels   []string `json:"labels,omitempty"`
}

type RankingCase struct {
	Name             string `json:"name"`
	SourceNumber     int    `json:"source_number"`
	ExpectedNumber   int    `json:"expected_number"`
	CanonicalNumber  int    `json:"canonical_number,omitempty"`
	MaxRank          int    `json:"max_rank,omitempty"`
	NegativeControls []int  `json:"negative_controls,omitempty"`
}

// LoadRankingFixture reads a ranking fixture, applies defaults via Normalize,
// and validates the normalized result before returning it.
func LoadRankingFixture(path string) (*RankingFixture, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading ranking fixture: %w", err)
	}

	var fixture RankingFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		return nil, fmt.Errorf("parsing ranking fixture: %w", err)
	}

	fixture.Normalize()
	if err := ValidateRankingFixture(&fixture); err != nil {
		return nil, err
	}

	return &fixture, nil
}

// SaveRankingFixture normalizes and validates a cloned fixture before writing
// it, leaving the caller's input unmodified.
func SaveRankingFixture(path string, fixture *RankingFixture) error {
	normalized := fixture.clone()
	normalized.Normalize()
	if err := ValidateRankingFixture(normalized); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating ranking fixture directory: %w", err)
	}

	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding ranking fixture: %w", err)
	}

	if err := os.WriteFile(path, append(data, '\n'), 0644); err != nil {
		return fmt.Errorf("writing ranking fixture: %w", err)
	}

	return nil
}

// ValidateRankingFixture checks that a ranking fixture is well-formed without
// mutating it. Call Normalize before validation to apply defaults such as
// DefaultMaxRank.
func ValidateRankingFixture(fixture *RankingFixture) error {
	if fixture == nil {
		return fmt.Errorf("ranking fixture is nil")
	}
	if strings.TrimSpace(fixture.Repo.Owner) == "" || strings.TrimSpace(fixture.Repo.Name) == "" {
		return fmt.Errorf("ranking fixture repo owner/name must be set")
	}
	if len(fixture.Cases) < 4 {
		return fmt.Errorf("ranking fixture must contain at least 4 cases")
	}

	seenIssues := make(map[int]struct{}, len(fixture.Issues))
	for _, issue := range fixture.Issues {
		if issue.Number <= 0 {
			return fmt.Errorf("ranking fixture issue number must be positive")
		}
		if _, ok := seenIssues[issue.Number]; ok {
			return fmt.Errorf("ranking fixture contains duplicate issue #%d", issue.Number)
		}
		seenIssues[issue.Number] = struct{}{}
	}

	for idx := range fixture.Cases {
		current := &fixture.Cases[idx]
		if current.MaxRank <= 0 {
			return fmt.Errorf("ranking case %q must include a positive MaxRank; call Normalize() to apply DefaultMaxRank", current.Name)
		}
		if current.SourceNumber <= 0 || current.ExpectedNumber <= 0 {
			return fmt.Errorf("ranking case %q must include source and expected issue numbers", current.Name)
		}
		if current.SourceNumber == current.ExpectedNumber {
			return fmt.Errorf("ranking case %q cannot reference the same source and expected issue", current.Name)
		}
		if _, ok := seenIssues[current.SourceNumber]; !ok {
			return fmt.Errorf("ranking case %q references missing source issue #%d", current.Name, current.SourceNumber)
		}
		if _, ok := seenIssues[current.ExpectedNumber]; !ok {
			return fmt.Errorf("ranking case %q references missing expected issue #%d", current.Name, current.ExpectedNumber)
		}
		if current.CanonicalNumber != 0 {
			if current.CanonicalNumber == current.SourceNumber {
				return fmt.Errorf("ranking case %q canonical issue cannot equal source issue", current.Name)
			}
			if _, ok := seenIssues[current.CanonicalNumber]; !ok {
				return fmt.Errorf("ranking case %q references missing canonical issue #%d", current.Name, current.CanonicalNumber)
			}
		}
		if len(current.NegativeControls) != 2 {
			return fmt.Errorf("ranking case %q must include exactly 2 negative controls", current.Name)
		}

		seenNegatives := make(map[int]struct{}, len(current.NegativeControls))
		for _, negative := range current.NegativeControls {
			if _, ok := seenIssues[negative]; !ok {
				return fmt.Errorf("ranking case %q references missing negative control issue #%d", current.Name, negative)
			}
			if negative == current.SourceNumber || negative == current.ExpectedNumber {
				return fmt.Errorf("ranking case %q negative control #%d cannot equal source or expected issue", current.Name, negative)
			}
			if _, ok := seenNegatives[negative]; ok {
				return fmt.Errorf("ranking case %q contains duplicate negative control #%d", current.Name, negative)
			}
			seenNegatives[negative] = struct{}{}
		}
	}

	return nil
}

func (f *RankingFixture) FixtureIssues() []domain.Issue {
	issues := make([]domain.Issue, 0, len(f.Issues))
	for _, record := range f.Issues {
		issues = append(issues, record.toDomainIssue())
	}
	return issues
}

func (f *RankingFixture) IssueByNumber(number int) (domain.Issue, bool) {
	for _, record := range f.Issues {
		if record.Number == number {
			return record.toDomainIssue(), true
		}
	}
	return domain.Issue{}, false
}

// Normalize applies default values and canonical ordering to ranking fixture
// cases before validation or serialization.
func (f *RankingFixture) Normalize() {
	if f == nil {
		return
	}

	for idx := range f.Cases {
		if f.Cases[idx].MaxRank <= 0 {
			f.Cases[idx].MaxRank = DefaultMaxRank
		}
		slices.Sort(f.Cases[idx].NegativeControls)
	}
}

func (f *RankingFixture) clone() *RankingFixture {
	if f == nil {
		return nil
	}

	cloned := &RankingFixture{
		Repo: f.Repo,
	}
	cloned.Issues = make([]IssueRecord, len(f.Issues))
	for idx, issue := range f.Issues {
		copyIssue := issue
		copyIssue.Labels = append([]string(nil), issue.Labels...)
		cloned.Issues[idx] = copyIssue
	}
	cloned.Cases = make([]RankingCase, len(f.Cases))
	for idx, current := range f.Cases {
		copyCase := current
		copyCase.NegativeControls = append([]int(nil), current.NegativeControls...)
		cloned.Cases[idx] = copyCase
	}

	return cloned
}

func (r IssueRecord) toDomainIssue() domain.Issue {
	labels := make([]domain.Label, 0, len(r.Labels))
	for _, label := range r.Labels {
		labels = append(labels, domain.Label{Name: label})
	}
	return domain.Issue{
		Number:   r.Number,
		Title:    r.Title,
		Body:     r.Body,
		Comments: r.Comments,
		State:    r.State,
		Labels:   labels,
	}
}
