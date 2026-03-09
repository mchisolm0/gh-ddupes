package app

import (
	"context"
	"fmt"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

func (s *Service) Startup() <-chan Event {
	ch := make(chan Event, 32)

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer close(ch)
		s.configureRateLimitCallback(ch)

		if s.options.NoCache {
			if err := s.store.Clear(); err != nil {
				ch <- Failed{Operation: "clear cache", Err: err}
				return
			}
		}

		if s.store.Exists() {
			s.emitIssuesLoaded(ch, true, true)

			switch {
			case s.options.FullRefresh:
				s.runRefresh(context.Background(), ch, true)
			case s.options.Refresh:
				s.runRefresh(context.Background(), ch, false)
			case !s.store.IsComplete():
				cursor, indexedCount, _ := s.store.GetResumeCursor()
				s.runFullIndex(context.Background(), ch, cursor, indexedCount)
			case s.store.IsStale(defaultRefreshMaxAge * time.Hour):
				s.runRefresh(context.Background(), ch, false)
			default:
				s.runSemanticIndexing(context.Background(), ch)
			}
			return
		}

		s.runFullIndex(context.Background(), ch, "", 0)
	}()

	return ch
}

func (s *Service) emitIssuesLoaded(ch chan<- Event, fromCache bool, hasMore bool) {
	issues, err := s.store.GetIssues()
	if err != nil {
		ch <- Failed{Operation: "load issues", Err: err}
		return
	}

	openCount := 0
	closedCount := 0
	for _, issue := range issues {
		if issue.IsOpen() {
			openCount++
		} else {
			closedCount++
		}
	}

	ch <- IssuesLoaded{
		Issues:        issues,
		OpenCount:     openCount,
		ClosedCount:   closedCount,
		FromCache:     fromCache,
		HasMoreComing: hasMore,
	}
}

func (s *Service) runFullIndex(ctx context.Context, ch chan<- Event, cursor string, startCount int) {
	total, err := s.source.GetIssueCount(ctx, s.repo)
	if err != nil {
		ch <- WarningRaised{Message: fmt.Sprintf("could not fetch issue count: %v", err)}
		total = -1
	}

	metadata, _ := s.store.GetMetadata()
	if metadata == nil {
		metadata = &domain.CacheMetadata{}
	}
	if total > 0 {
		metadata.TotalIssues = total
	}
	metadata.IsComplete = false
	if saveErr := s.store.SaveMetadata(metadata); saveErr != nil {
		ch <- WarningRaised{Message: fmt.Sprintf("could not save cache metadata: %v", saveErr)}
	}

	if startCount > 0 {
		ch <- IndexProgress{Indexed: startCount, Total: total, Done: false}
	}

	indexed := startCount
	currentCursor := cursor
	emittedSnapshot := startCount > 0

	for {
		page, err := s.source.FetchIssues(ctx, s.repo, currentCursor, defaultPageSize)
		if err != nil {
			ch <- Failed{Operation: "full index", Err: err}
			return
		}
		if len(page.Issues) == 0 {
			break
		}

		if err := s.keyword.Index(page.Issues); err != nil {
			ch <- Failed{Operation: "index issues", Err: err}
			return
		}
		if err := s.store.UpdateIssues(page.Issues); err != nil {
			ch <- WarningRaised{Message: fmt.Sprintf("could not save issue batch: %v", err)}
		}

		indexed += len(page.Issues)
		metadata.IndexedIssues = indexed
		metadata.LastCursor = page.NextCursor
		if saveErr := s.store.SaveMetadata(metadata); saveErr != nil {
			ch <- WarningRaised{Message: fmt.Sprintf("could not save index progress: %v", saveErr)}
		}

		if !emittedSnapshot || indexed%indexListRefreshBatch == 0 || !page.HasNextPage {
			s.emitIssuesLoaded(ch, false, page.HasNextPage)
			emittedSnapshot = true
		}
		ch <- IndexProgress{Indexed: indexed, Total: total, Done: !page.HasNextPage}

		if !page.HasNextPage {
			metadata.LastFullRefresh = time.Now()
			metadata.LastOpenRefresh = metadata.LastFullRefresh
			metadata.TotalIssues = indexed
			metadata.IndexedIssues = indexed
			metadata.IsComplete = true
			metadata.LastCursor = ""
			if saveErr := s.store.SaveMetadata(metadata); saveErr != nil {
				ch <- WarningRaised{Message: fmt.Sprintf("could not finalize cache metadata: %v", saveErr)}
			}
			s.runSemanticIndexing(ctx, ch)
			return
		}

		currentCursor = page.NextCursor
	}
}

func (s *Service) runSemanticIndexing(ctx context.Context, ch chan<- Event) {
	if s.semantic == nil {
		return
	}

	issues, err := s.store.GetIssues()
	if err != nil {
		ch <- WarningRaised{Message: fmt.Sprintf("semantic indexing unavailable: %v", err)}
		return
	}

	openIssues := make([]domain.Issue, 0, len(issues))
	for _, issue := range issues {
		if issue.IsOpen() {
			openIssues = append(openIssues, issue)
		}
	}

	if len(openIssues) == 0 {
		ch <- SemanticProgress{Current: 0, Total: 0, Done: true, Provider: s.semantic.ProviderName()}
		return
	}

	_, err = s.semantic.IndexIssues(ctx, openIssues, func(current, total int) {
		ch <- SemanticProgress{
			Current:  current,
			Total:    total,
			Done:     false,
			Provider: s.semantic.ProviderName(),
		}
	})
	if err != nil {
		ch <- WarningRaised{Message: fmt.Sprintf("semantic search unavailable: %v", err)}
		return
	}

	ch <- SemanticProgress{
		Current:  s.semantic.DocCount(),
		Total:    s.semantic.DocCount(),
		Done:     true,
		Provider: s.semantic.ProviderName(),
	}
}
