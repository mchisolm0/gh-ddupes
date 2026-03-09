package app

import (
	"context"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

type IssueSource interface {
	FetchIssues(ctx context.Context, repo domain.RepoRef, cursor string, first int) (*domain.IssuePage, error)
	FetchOpenIssuesSince(ctx context.Context, repo domain.RepoRef, cursor string, first int, since time.Time) (*domain.IssuePage, error)
	GetIssueCount(ctx context.Context, repo domain.RepoRef) (int, error)
}

type IssueActions interface {
	AddLabelToIssue(ctx context.Context, repo domain.RepoRef, issueNumber int, labelName string) error
	AddCommentToIssue(ctx context.Context, repo domain.RepoRef, issueNumber int, body string) error
	CloseIssue(ctx context.Context, repo domain.RepoRef, issueNumber int) error
}

type IssueStore interface {
	Path() string
	IndexPath() string
	Close() error
	Clear() error
	GetMetadata() (*domain.CacheMetadata, error)
	SaveMetadata(metadata *domain.CacheMetadata) error
	GetIssue(number int) (*domain.Issue, error)
	GetIssues() ([]domain.Issue, error)
	GetOpenIssues() ([]domain.Issue, error)
	GetClosedIssues() ([]domain.Issue, error)
	UpdateIssues(issues []domain.Issue) error
	DeleteIssue(number int) error
	IssueCount() (open int, closed int, err error)
	TotalIssueCount() int
	IsStale(maxAge time.Duration) bool
	LastRefreshAge() time.Duration
	Exists() bool
	GetIssueCount() int
	IsComplete() bool
	GetResumeCursor() (cursor string, indexedCount int, total int)
}

type KeywordIndex interface {
	Index(issues []domain.Issue) error
	IndexSingle(issue domain.Issue) error
	UpdateSingle(issue domain.Issue) error
	FindDuplicates(source domain.Issue, limit int) ([]domain.DuplicateMatch, error)
	SearchAll(limit int) ([]domain.Issue, error)
	SearchOpenIssues(limit int) ([]domain.Issue, error)
	DocCount() int
	Close() error
}

type SemanticIndex interface {
	ProviderName() string
	IndexIssue(ctx context.Context, issue domain.Issue) error
	IndexIssues(ctx context.Context, issues []domain.Issue, progressFn func(current, total int)) (int, error)
	Query(ctx context.Context, text string, limit int) ([]domain.SemanticMatch, error)
	DocCount() int
	Close() error
}

type RateLimitAware interface {
	SetRateLimitCallback(func(waitTime time.Duration, attempt, maxRetries int))
}
