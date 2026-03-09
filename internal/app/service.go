package app

import (
	"fmt"
	"sync"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

const (
	defaultPageSize       = 100
	defaultRefreshMaxAge  = 24
	indexListRefreshBatch = 100
	refreshListBatch      = 50
)

type Service struct {
	repo     domain.RepoRef
	options  Options
	source   IssueSource
	actions  IssueActions
	store    IssueStore
	keyword  KeywordIndex
	semantic SemanticIndex

	mu        sync.Mutex
	isRunning bool
	wg        sync.WaitGroup
}

func NewService(
	repo domain.RepoRef,
	options Options,
	source IssueSource,
	actions IssueActions,
	store IssueStore,
	keyword KeywordIndex,
	semantic SemanticIndex,
) *Service {
	return &Service{
		repo:     repo,
		options:  options,
		source:   source,
		actions:  actions,
		store:    store,
		keyword:  keyword,
		semantic: semantic,
	}
}

func (s *Service) Repo() domain.RepoRef {
	return s.repo
}

func (s *Service) SemanticProviderName() string {
	if s.semantic == nil {
		return ""
	}
	return s.semantic.ProviderName()
}

func (s *Service) LastRefreshAge() time.Duration {
	if s.store == nil {
		return 0
	}
	return s.store.LastRefreshAge()
}

func (s *Service) HasCompleteCache() bool {
	if s.store == nil {
		return false
	}
	return s.store.Exists() && s.store.IsComplete()
}

func (s *Service) Close() error {
	s.wg.Wait()

	var firstErr error
	if s.keyword != nil {
		if err := s.keyword.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if s.semantic != nil {
		if err := s.semantic.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if s.store != nil {
		if err := s.store.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *Service) configureRateLimitCallback(ch chan<- Event) {
	aware, ok := s.source.(RateLimitAware)
	if !ok {
		return
	}
	aware.SetRateLimitCallback(func(waitTime time.Duration, attempt, maxRetries int) {
		ch <- WarningRaised{
			Message: fmt.Sprintf("Rate limited, waiting %s (attempt %d/%d)", waitTime.Round(time.Second), attempt, maxRetries),
		}
	})
}

func (s *Service) beginOperation() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isRunning {
		return false
	}
	s.isRunning = true
	return true
}

func (s *Service) endOperation() {
	s.mu.Lock()
	s.isRunning = false
	s.mu.Unlock()
}
