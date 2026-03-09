package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

type fakeIssueSource struct {
	issueCount        int
	fetchIssuesPages  []*domain.IssuePage
	fetchOpenPages    []*domain.IssuePage
	fetchIssuesCalls  int
	fetchOpenCalls    int
	rateLimitCallback func(time.Duration, int, int)
}

func (f *fakeIssueSource) FetchIssues(_ context.Context, _ domain.RepoRef, _ string, _ int) (*domain.IssuePage, error) {
	if f.fetchIssuesCalls >= len(f.fetchIssuesPages) {
		return &domain.IssuePage{}, nil
	}
	page := f.fetchIssuesPages[f.fetchIssuesCalls]
	f.fetchIssuesCalls++
	return page, nil
}

func (f *fakeIssueSource) FetchOpenIssuesSince(_ context.Context, _ domain.RepoRef, _ string, _ int, _ time.Time) (*domain.IssuePage, error) {
	if f.fetchOpenCalls >= len(f.fetchOpenPages) {
		return &domain.IssuePage{}, nil
	}
	page := f.fetchOpenPages[f.fetchOpenCalls]
	f.fetchOpenCalls++
	return page, nil
}

func (f *fakeIssueSource) GetIssueCount(_ context.Context, _ domain.RepoRef) (int, error) {
	return f.issueCount, nil
}

func (f *fakeIssueSource) SetRateLimitCallback(callback func(time.Duration, int, int)) {
	f.rateLimitCallback = callback
}

type fakeIssueActions struct {
	addLabelErr   error
	addCommentErr error
	closeErr      error
}

func (f *fakeIssueActions) AddLabelToIssue(_ context.Context, _ domain.RepoRef, _ int, _ string) error {
	return f.addLabelErr
}

func (f *fakeIssueActions) AddCommentToIssue(_ context.Context, _ domain.RepoRef, _ int, _ string) error {
	return f.addCommentErr
}

func (f *fakeIssueActions) CloseIssue(_ context.Context, _ domain.RepoRef, _ int) error {
	return f.closeErr
}

type fakeStore struct {
	exists         bool
	complete       bool
	stale          bool
	clearCalled    bool
	lastRefreshAge time.Duration
	metadata       *domain.CacheMetadata
	issues         []domain.Issue
	issueByNumber  map[int]domain.Issue
	resumeCursor   string
	resumeIndexed  int
	resumeTotal    int
}

func (f *fakeStore) Path() string      { return "/tmp" }
func (f *fakeStore) IndexPath() string { return "/tmp/index.bleve" }
func (f *fakeStore) Close() error      { return nil }
func (f *fakeStore) Clear() error {
	f.clearCalled = true
	f.issues = nil
	f.issueByNumber = map[int]domain.Issue{}
	return nil
}
func (f *fakeStore) GetMetadata() (*domain.CacheMetadata, error) { return f.metadata, nil }
func (f *fakeStore) SaveMetadata(metadata *domain.CacheMetadata) error {
	copy := *metadata
	f.metadata = &copy
	return nil
}
func (f *fakeStore) GetIssue(number int) (*domain.Issue, error) {
	if issue, ok := f.issueByNumber[number]; ok {
		copy := issue
		return &copy, nil
	}
	return nil, nil
}
func (f *fakeStore) GetIssues() ([]domain.Issue, error) {
	return append([]domain.Issue(nil), f.issues...), nil
}
func (f *fakeStore) GetOpenIssues() ([]domain.Issue, error)   { return nil, nil }
func (f *fakeStore) GetClosedIssues() ([]domain.Issue, error) { return nil, nil }
func (f *fakeStore) UpdateIssues(issues []domain.Issue) error {
	if f.issueByNumber == nil {
		f.issueByNumber = map[int]domain.Issue{}
	}
	for _, issue := range issues {
		f.issueByNumber[issue.Number] = issue
	}

	ordered := make([]domain.Issue, 0, len(f.issueByNumber))
	for _, issue := range f.issueByNumber {
		ordered = append(ordered, issue)
	}
	f.issues = ordered
	return nil
}
func (f *fakeStore) DeleteIssue(number int) error {
	delete(f.issueByNumber, number)
	return nil
}
func (f *fakeStore) IssueCount() (open int, closed int, err error) { return 0, 0, nil }
func (f *fakeStore) TotalIssueCount() int                          { return len(f.issues) }
func (f *fakeStore) IsStale(_ time.Duration) bool                  { return f.stale }
func (f *fakeStore) LastRefreshAge() time.Duration                 { return f.lastRefreshAge }
func (f *fakeStore) Exists() bool                                  { return f.exists }
func (f *fakeStore) GetIssueCount() int                            { return len(f.issues) }
func (f *fakeStore) IsComplete() bool                              { return f.complete }
func (f *fakeStore) GetResumeCursor() (string, int, int) {
	return f.resumeCursor, f.resumeIndexed, f.resumeTotal
}

type fakeKeywordIndex struct {
	indexedBatches [][]domain.Issue
	singleIndexed  []domain.Issue
	updatedSingles []domain.Issue
	duplicates     []domain.DuplicateMatch
}

func (f *fakeKeywordIndex) Index(issues []domain.Issue) error {
	f.indexedBatches = append(f.indexedBatches, append([]domain.Issue(nil), issues...))
	return nil
}
func (f *fakeKeywordIndex) IndexSingle(issue domain.Issue) error {
	f.singleIndexed = append(f.singleIndexed, issue)
	return nil
}
func (f *fakeKeywordIndex) UpdateSingle(issue domain.Issue) error {
	f.updatedSingles = append(f.updatedSingles, issue)
	return nil
}
func (f *fakeKeywordIndex) FindDuplicates(_ domain.Issue, _ int) ([]domain.DuplicateMatch, error) {
	return f.duplicates, nil
}
func (f *fakeKeywordIndex) SearchAll(_ int) ([]domain.Issue, error)        { return nil, nil }
func (f *fakeKeywordIndex) SearchOpenIssues(_ int) ([]domain.Issue, error) { return nil, nil }
func (f *fakeKeywordIndex) DocCount() int                                  { return len(f.indexedBatches) }
func (f *fakeKeywordIndex) Close() error                                   { return nil }

type fakeSemanticIndex struct {
	provider string
	results  []domain.SemanticMatch
}

func (f *fakeSemanticIndex) ProviderName() string                           { return f.provider }
func (f *fakeSemanticIndex) IndexIssue(context.Context, domain.Issue) error { return nil }
func (f *fakeSemanticIndex) IndexIssues(_ context.Context, issues []domain.Issue, progressFn func(int, int)) (int, error) {
	if progressFn != nil {
		progressFn(len(issues), len(issues))
	}
	return len(issues), nil
}
func (f *fakeSemanticIndex) Query(context.Context, string, int) ([]domain.SemanticMatch, error) {
	return f.results, nil
}
func (f *fakeSemanticIndex) DocCount() int { return len(f.results) }
func (f *fakeSemanticIndex) Close() error  { return nil }

func collectEvents(ch <-chan Event) []Event {
	var events []Event
	for event := range ch {
		events = append(events, event)
	}
	return events
}

func TestServiceStartupNoCacheIndexesIssues(t *testing.T) {
	repo := domain.RepoRef{Owner: "acme", Name: "widgets"}
	store := &fakeStore{issueByNumber: map[int]domain.Issue{}}
	source := &fakeIssueSource{
		issueCount: 2,
		fetchIssuesPages: []*domain.IssuePage{
			{
				TotalCount:  2,
				HasNextPage: false,
				Issues: []domain.Issue{
					{Number: 1, Title: "First", State: "OPEN"},
					{Number: 2, Title: "Second", State: "CLOSED"},
				},
			},
		},
	}
	keyword := &fakeKeywordIndex{}

	service := NewService(repo, Options{NoCache: true}, source, &fakeIssueActions{}, store, keyword, nil)
	events := collectEvents(service.Startup())

	if !store.clearCalled {
		t.Fatal("expected cache to be cleared when NoCache is set")
	}
	if len(keyword.indexedBatches) != 1 {
		t.Fatalf("expected one keyword indexing batch, got %d", len(keyword.indexedBatches))
	}
	if store.metadata == nil || !store.metadata.IsComplete {
		t.Fatal("expected startup to persist complete metadata")
	}

	foundIndexDone := false
	for _, event := range events {
		if msg, ok := event.(IndexProgress); ok && msg.Done && msg.Indexed == 2 {
			foundIndexDone = true
		}
	}
	if !foundIndexDone {
		t.Fatal("expected final index progress event")
	}
}

func TestServiceStartupResumesIncompleteCache(t *testing.T) {
	repo := domain.RepoRef{Owner: "acme", Name: "widgets"}
	store := &fakeStore{
		exists:        true,
		complete:      false,
		resumeCursor:  "cursor-1",
		resumeIndexed: 5,
		issueByNumber: map[int]domain.Issue{},
	}
	source := &fakeIssueSource{
		issueCount: 6,
		fetchIssuesPages: []*domain.IssuePage{
			{
				TotalCount:  6,
				HasNextPage: false,
				Issues:      []domain.Issue{{Number: 6, Title: "Resume", State: "OPEN"}},
			},
		},
	}
	keyword := &fakeKeywordIndex{}

	service := NewService(repo, Options{}, source, &fakeIssueActions{}, store, keyword, nil)
	events := collectEvents(service.Startup())

	if len(keyword.indexedBatches) != 1 || len(keyword.indexedBatches[0]) != 1 {
		t.Fatalf("expected resumed indexing of one issue, got %#v", keyword.indexedBatches)
	}

	firstProgress, ok := events[1].(IndexProgress)
	if !ok || firstProgress.Indexed != 5 {
		t.Fatalf("expected resumed progress event, got %#v", events)
	}
}

func TestServiceFindDuplicatesKeywordOnly(t *testing.T) {
	repo := domain.RepoRef{Owner: "acme", Name: "widgets"}
	match := domain.DuplicateMatch{
		Issue:      domain.Issue{Number: 2, Title: "Possible duplicate"},
		Score:      0.8,
		MatchScore: "80.0%",
	}
	keyword := &fakeKeywordIndex{duplicates: []domain.DuplicateMatch{match}}
	store := &fakeStore{issueByNumber: map[int]domain.Issue{}}

	service := NewService(repo, Options{}, &fakeIssueSource{}, &fakeIssueActions{}, store, keyword, nil)
	events := collectEvents(service.FindDuplicates(domain.Issue{Number: 1, Title: "Source"}, 10))

	if len(events) != 1 {
		t.Fatalf("expected one event, got %d", len(events))
	}
	result, ok := events[0].(DuplicatesFound)
	if !ok {
		t.Fatalf("expected DuplicatesFound, got %T", events[0])
	}
	if len(result.Duplicates) != 1 || result.Duplicates[0].Issue.Number != 2 {
		t.Fatalf("unexpected duplicates result: %#v", result.Duplicates)
	}
}

func TestServiceAddDuplicateCommentFailure(t *testing.T) {
	repo := domain.RepoRef{Owner: "acme", Name: "widgets"}
	store := &fakeStore{issueByNumber: map[int]domain.Issue{}}
	actions := &fakeIssueActions{addCommentErr: errors.New("boom")}

	service := NewService(repo, Options{}, &fakeIssueSource{}, actions, store, &fakeKeywordIndex{}, nil)
	events := collectEvents(service.AddDuplicateComment(99, 42))

	if len(events) != 1 {
		t.Fatalf("expected one event, got %d", len(events))
	}
	if failed, ok := events[0].(Failed); !ok || failed.Operation != "add duplicate comment" {
		t.Fatalf("expected add duplicate comment failure, got %#v", events[0])
	}
}
